package adapter

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamanager/internal/config"
	"golang.org/x/sys/windows"
)

// ApacheAdapter implements ServiceAdapter for portable Windows Apache HTTP Server (httpd).
type ApacheAdapter struct{}

func (a *ApacheAdapter) Engine() string { return "apache" }

func (a *ApacheAdapter) StopTimeout() time.Duration { return 5 * time.Second }

func (a *ApacheAdapter) EnsureInitialized(ctx context.Context, inst ResolvedInstance, logFn func(level, msg string)) (bool, error) {
	changed := false
	for _, dir := range []string{
		inst.ResolvedDataPath,
		filepath.Join(inst.ResolvedInstallPath, "logs"),
		filepath.Dir(inst.ResolvedConfigPath),
		filepath.Dir(inst.ResolvedLogPath),
	} {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			changed = true
		}
		if err := config.EnsureDir(dir); err != nil {
			return changed, err
		}
	}

	idxPath := filepath.Join(inst.ResolvedDataPath, "index.html")
	if !fileExists(idxPath) {
		starter := "<!doctype html><html><head><meta charset=\"utf-8\"><title>Apache Ready</title></head><body><h1>Apache HTTP Server is running via DataManager</h1></body></html>\n"
		if err := os.WriteFile(idxPath, []byte(starter), 0o644); err == nil {
			changed = true
		}
	}
	if changed && logFn != nil {
		logFn("info", fmt.Sprintf("Apache 目录与站点根目录准备完成：%s", inst.ResolvedDataPath))
	}
	return changed, nil
}

func (a *ApacheAdapter) PrepareConfigBeforeStart(inst ResolvedInstance) error {
	if _, err := a.EnsureInitialized(context.Background(), inst, nil); err != nil {
		return err
	}

	var raw string
	if fileExists(inst.ResolvedConfigPath) {
		b, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 httpd.conf 失败: %w", err)
		}
		raw = string(b)
	} else {
		raw = defaultApacheHttpdConf(inst.ResolvedInstallPath, inst.ResolvedDataPath, inst.BindAddress, inst.Port)
	}

	updated := UpdateApacheHttpdConf(raw, inst.ResolvedInstallPath, inst.ResolvedDataPath, inst.BindAddress, inst.Port)
	return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)
}

func (a *ApacheAdapter) BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error) {
	if !fileExists(inst.ExePath) {
		return nil, fmt.Errorf("未找到 Apache 主程序: %s", inst.ExePath)
	}
	_ = os.Remove(filepath.Join(inst.ResolvedInstallPath, "logs", "httpd.pid"))
	cmd := exec.Command(
		inst.ExePath,
		"-f", inst.ResolvedConfigPath,
	)
	cmd.Dir = filepath.Dir(inst.ExePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd, nil
}

func (a *ApacheAdapter) CheckReady(ctx context.Context, inst ResolvedInstance) error {
	host := resolveMySQLHost(inst.BindAddress)
	dialer := &net.Dialer{Timeout: 1200 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", host, inst.Port))
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

func (a *ApacheAdapter) GracefulStop(ctx context.Context, inst ResolvedInstance, pid int, logFn func(level, msg string)) error {
	_ = os.Remove(filepath.Join(inst.ResolvedInstallPath, "logs", "httpd.pid"))
	return ErrTerminateViaJob
}

func (a *ApacheAdapter) ConnectionString(inst ResolvedInstance) string {
	host := resolveMySQLHost(inst.BindAddress)
	if inst.Port == 80 {
		return fmt.Sprintf("http://%s", host)
	}
	return fmt.Sprintf("http://%s:%d", host, inst.Port)
}

var (
	apacheSrvRootRegex  = regexp.MustCompile(`(?im)^([ \t]*)Define\s+SRVROOT\s+"[^"]*"`)
	apacheServerRootRe  = regexp.MustCompile(`(?im)^([ \t]*)ServerRoot\s+"[^"]*"`)
	apacheListenRegex   = regexp.MustCompile(`(?im)^([ \t]*)Listen\s+[^\r\n]+`)
	apacheDocRootRegex  = regexp.MustCompile(`(?im)^([ \t]*)DocumentRoot\s+"([^"]*)"`)
	apacheDocDirBlockRe = regexp.MustCompile(`(?im)^([ \t]*)<Directory\s+"\$\{SRVROOT\}/htdocs">`)
	apacheServerNameRe  = regexp.MustCompile(`(?im)^([ \t]*)ServerName\s+[^\r\n]+`)
)

// UpdateApacheHttpdConf dynamically rewrites SRVROOT, Listen, and DocumentRoot to portable forward-slash paths.
func UpdateApacheHttpdConf(raw, installDir, dataDir, bindAddr string, port int) string {
	if port <= 0 || port > 65535 {
		port = 8080
	}
	slashInstall := filepath.ToSlash(filepath.Clean(installDir))
	slashData := filepath.ToSlash(filepath.Clean(dataDir))

	listenVal := strconv.Itoa(port)
	if b := strings.TrimSpace(bindAddr); b != "" && b != "0.0.0.0" && b != "::" {
		listenVal = fmt.Sprintf("%s:%d", b, port)
	}

	out := strings.ReplaceAll(raw, "\r\n", "\n")

	if apacheSrvRootRegex.MatchString(out) {
		out = apacheSrvRootRegex.ReplaceAllString(out, fmt.Sprintf(`${1}Define SRVROOT "%s"`, slashInstall))
	} else if apacheServerRootRe.MatchString(out) {
		out = apacheServerRootRe.ReplaceAllString(out, fmt.Sprintf(`${1}ServerRoot "%s"`, slashInstall))
	}

	replacedListen := false
	out = apacheListenRegex.ReplaceAllStringFunc(out, func(m string) string {
		if replacedListen {
			return m
		}
		replacedListen = true
		sub := apacheListenRegex.FindStringSubmatch(m)
		indent := ""
		if len(sub) > 1 {
			indent = sub[1]
		}
		return fmt.Sprintf("%sListen %s", indent, listenVal)
	})
	if !replacedListen {
		out += fmt.Sprintf("\nListen %s\n", listenVal)
	}

	var prevDocRoot string
	if m := apacheDocRootRegex.FindStringSubmatch(out); len(m) > 2 {
		prevDocRoot = m[2]
	}
	out = apacheDocRootRegex.ReplaceAllString(out, fmt.Sprintf(`${1}DocumentRoot "%s"`, slashData))

	if apacheDocDirBlockRe.MatchString(out) {
		out = apacheDocDirBlockRe.ReplaceAllString(out, fmt.Sprintf(`${1}<Directory "%s">`, slashData))
	} else if prevDocRoot != "" && prevDocRoot != slashData {
		oldDirRe := regexp.MustCompile(`(?im)^([ \t]*)<Directory\s+"` + regexp.QuoteMeta(prevDocRoot) + `">`)
		out = oldDirRe.ReplaceAllString(out, fmt.Sprintf(`${1}<Directory "%s">`, slashData))
	}

	if apacheServerNameRe.MatchString(out) {
		out = apacheServerNameRe.ReplaceAllString(out, fmt.Sprintf(`${1}ServerName localhost:%d`, port))
	}

	return out
}

// ParseApacheConfHints extracts Listen port and bind address from httpd.conf.
func ParseApacheConfHints(raw string) (port int, bindAddr string) {
	m := apacheListenRegex.FindStringSubmatch(strings.ReplaceAll(raw, "\r\n", "\n"))
	if len(m) == 0 {
		return 0, ""
	}
	trimmed := strings.TrimSpace(m[0])
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return 0, ""
	}
	target := fields[1]
	if idx := strings.LastIndex(target, ":"); idx >= 0 {
		h := strings.TrimSpace(target[:idx])
		if p, err := strconv.Atoi(strings.TrimSpace(target[idx+1:])); err == nil && p > 0 {
			return p, h
		}
	}
	if p, err := strconv.Atoi(target); err == nil && p > 0 {
		return p, "0.0.0.0"
	}
	return 0, ""
}

func defaultApacheHttpdConf(installDir, dataDir, bindAddr string, port int) string {
	if port <= 0 {
		port = 8080
	}
	slashInstall := filepath.ToSlash(filepath.Clean(installDir))
	slashData := filepath.ToSlash(filepath.Clean(dataDir))
	listenVal := strconv.Itoa(port)
	if b := strings.TrimSpace(bindAddr); b != "" && b != "0.0.0.0" && b != "::" {
		listenVal = fmt.Sprintf("%s:%d", b, port)
	}
	return fmt.Sprintf(`Define SRVROOT "%s"
ServerRoot "${SRVROOT}"
Listen %s
ServerName localhost:%d
DocumentRoot "%s"
<Directory "%s">
    Options Indexes FollowSymLinks
    AllowOverride All
    Require all granted
</Directory>
ErrorLog "logs/error.log"
`, slashInstall, listenVal, port, slashData, slashData)
}
