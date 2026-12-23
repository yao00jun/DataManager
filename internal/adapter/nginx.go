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

// NginxAdapter implements ServiceAdapter for portable Windows Nginx.
type NginxAdapter struct{}

func (a *NginxAdapter) Engine() string { return "nginx" }

func (a *NginxAdapter) StopTimeout() time.Duration { return 8 * time.Second }

func (a *NginxAdapter) EnsureInitialized(ctx context.Context, inst ResolvedInstance, logFn func(level, msg string)) (bool, error) {
	changed := false
	for _, dir := range []string{
		inst.ResolvedDataPath,
		filepath.Join(inst.ResolvedInstallPath, "logs"),
		filepath.Join(inst.ResolvedInstallPath, "temp"),
		filepath.Join(inst.ResolvedInstallPath, "temp", "client_body_temp"),
		filepath.Join(inst.ResolvedInstallPath, "temp", "proxy_temp"),
		filepath.Join(inst.ResolvedInstallPath, "temp", "fastcgi_temp"),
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
		starter := "<!doctype html><html><head><meta charset=\"utf-8\"><title>Nginx Ready</title></head><body><h1>Nginx is running via DataManager</h1></body></html>\n"
		if err := os.WriteFile(idxPath, []byte(starter), 0o644); err == nil {
			changed = true
		}
	}
	if changed && logFn != nil {
		logFn("info", fmt.Sprintf("Nginx 目录与默认站点准备完成：%s", inst.ResolvedDataPath))
	}
	return changed, nil
}

func (a *NginxAdapter) PrepareConfigBeforeStart(inst ResolvedInstance) error {
	if _, err := a.EnsureInitialized(context.Background(), inst, nil); err != nil {
		return err
	}

	var raw string
	if fileExists(inst.ResolvedConfigPath) {
		b, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 nginx.conf 失败: %w", err)
		}
		raw = string(b)
	} else {
		raw = defaultNginxConf(inst.BindAddress, inst.Port, inst.ResolvedDataPath)
	}

	updated := UpdateNginxMainServerConf(raw, inst.BindAddress, inst.Port, inst.ResolvedDataPath)
	return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)
}

func (a *NginxAdapter) BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error) {
	if !fileExists(inst.ExePath) {
		return nil, fmt.Errorf("未找到 Nginx 主程序: %s", inst.ExePath)
	}
	cmd := exec.Command(
		inst.ExePath,
		"-p", inst.ResolvedInstallPath,
		"-c", inst.ResolvedConfigPath,
	)
	cmd.Dir = inst.ResolvedInstallPath
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd, nil
}

func (a *NginxAdapter) CheckReady(ctx context.Context, inst ResolvedInstance) error {
	host := resolveMySQLHost(inst.BindAddress)
	dialer := &net.Dialer{Timeout: 1200 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", host, inst.Port))
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

func (a *NginxAdapter) GracefulStop(ctx context.Context, inst ResolvedInstance, pid int, logFn func(level, msg string)) error {
	if !fileExists(inst.ExePath) {
		return ErrTerminateViaJob
	}
	for _, sig := range []string{"quit", "stop"} {
		stopCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		cmd := exec.CommandContext(
			stopCtx,
			inst.ExePath,
			"-p", inst.ResolvedInstallPath,
			"-c", inst.ResolvedConfigPath,
			"-s", sig,
		)
		cmd.Dir = inst.ResolvedInstallPath
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
		}
		err := cmd.Run()
		cancel()
		if err == nil {
			if logFn != nil {
				logFn("info", fmt.Sprintf("已发送 nginx -s %s 优雅停止信号", sig))
			}
			return nil
		}
	}
	return ErrTerminateViaJob
}

func (a *NginxAdapter) ConnectionString(inst ResolvedInstance) string {
	host := resolveMySQLHost(inst.BindAddress)
	if inst.Port == 80 {
		return fmt.Sprintf("http://%s", host)
	}
	return fmt.Sprintf("http://%s:%d", host, inst.Port)
}

var (
	nginxListenRegex = regexp.MustCompile(`(?m)^([ \t]*)listen\s+[^;]+;`)
	nginxRootRegex   = regexp.MustCompile(`(?m)^([ \t]*)root\s+[^;]+;`)
)

// UpdateNginxMainServerConf updates the first server block's listen directive and root path (always UNIX slashes).
func UpdateNginxMainServerConf(raw, bindAddr string, port int, dataDir string) string {
	if port <= 0 || port > 65535 {
		port = 8080
	}
	listenVal := strconv.Itoa(port)
	trimmedBind := strings.TrimSpace(bindAddr)
	if trimmedBind != "" && trimmedBind != "0.0.0.0" && trimmedBind != "::" {
		listenVal = fmt.Sprintf("%s:%d", trimmedBind, port)
	}

	slashData := filepath.ToSlash(filepath.Clean(strings.TrimSpace(dataDir)))
	if slashData == "" || slashData == "." {
		slashData = "html"
	}

	normalized := strings.ReplaceAll(raw, "\r\n", "\n")

	replacedListen := false
	normalized = nginxListenRegex.ReplaceAllStringFunc(normalized, func(match string) string {
		if replacedListen {
			return match
		}
		replacedListen = true
		sub := nginxListenRegex.FindStringSubmatch(match)
		indent := "        "
		if len(sub) > 1 {
			indent = sub[1]
		}
		return fmt.Sprintf("%slisten       %s;", indent, listenVal)
	})

	replacedRoot := false
	normalized = nginxRootRegex.ReplaceAllStringFunc(normalized, func(match string) string {
		if replacedRoot {
			return match
		}
		replacedRoot = true
		sub := nginxRootRegex.FindStringSubmatch(match)
		indent := "            "
		if len(sub) > 1 {
			indent = sub[1]
		}
		return fmt.Sprintf("%sroot   %s;", indent, quoteNginxPathIfNeeded(slashData))
	})

	return normalized
}

func quoteNginxPathIfNeeded(p string) string {
	if strings.ContainsAny(p, " \t") {
		return `"` + p + `"`
	}
	return p
}

// ParseNginxConfHints extracts the primary listen port and bind address from nginx.conf.
func ParseNginxConfHints(raw string) (port int, bindAddr string) {
	m := nginxListenRegex.FindStringSubmatch(strings.ReplaceAll(raw, "\r\n", "\n"))
	if len(m) == 0 {
		return 0, ""
	}
	line := strings.TrimSpace(m[0])
	line = strings.TrimSuffix(strings.TrimPrefix(line, "listen"), ";")
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0, ""
	}
	target := fields[0]
	if idx := strings.LastIndex(target, ":"); idx >= 0 {
		hostPart := strings.TrimSpace(target[:idx])
		portPart := strings.TrimSpace(target[idx+1:])
		if p, err := strconv.Atoi(portPart); err == nil && p > 0 {
			return p, hostPart
		}
	}
	if p, err := strconv.Atoi(target); err == nil && p > 0 {
		return p, "0.0.0.0"
	}
	return 0, ""
}

func defaultNginxConf(bindAddr string, port int, dataDir string) string {
	if port <= 0 {
		port = 8080
	}
	listenVal := strconv.Itoa(port)
	if b := strings.TrimSpace(bindAddr); b != "" && b != "0.0.0.0" && b != "::" {
		listenVal = fmt.Sprintf("%s:%d", b, port)
	}
	slashData := filepath.ToSlash(filepath.Clean(dataDir))
	return fmt.Sprintf(`worker_processes  1;

events {
    worker_connections  1024;
}

http {
    include       mime.types;
    default_type  application/octet-stream;
    sendfile        on;
    keepalive_timeout  65;

    server {
        listen       %s;
        server_name  localhost;

        location / {
            root   %s;
            index  index.html index.htm;
        }
    }
}
`, listenVal, quoteNginxPathIfNeeded(slashData))
}
