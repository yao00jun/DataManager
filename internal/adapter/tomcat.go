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
	"datamanager/internal/winutil"
	"golang.org/x/sys/windows"
)

// TomcatAdapter implements ServiceAdapter for portable Windows Apache Tomcat.
type TomcatAdapter struct{}

func (a *TomcatAdapter) Engine() string { return "tomcat" }

func (a *TomcatAdapter) StopTimeout() time.Duration { return 10 * time.Second }

func (a *TomcatAdapter) EnsureInitialized(ctx context.Context, inst ResolvedInstance, logFn func(level, msg string)) (bool, error) {
	changed := false
	for _, dir := range []string{
		inst.ResolvedDataPath,
		filepath.Join(inst.ResolvedInstallPath, "logs"),
		filepath.Join(inst.ResolvedInstallPath, "temp"),
		filepath.Join(inst.ResolvedInstallPath, "work"),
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
	if changed && logFn != nil {
		logFn("info", fmt.Sprintf("Tomcat 运行目录已准备就绪：%s", inst.ResolvedDataPath))
	}
	return changed, nil
}

func (a *TomcatAdapter) PrepareConfigBeforeStart(inst ResolvedInstance) error {
	if _, err := a.EnsureInitialized(context.Background(), inst, nil); err != nil {
		return err
	}
	if !fileExists(inst.ResolvedConfigPath) {
		return fmt.Errorf("未找到 Tomcat server.xml 配置文件: %s", inst.ResolvedConfigPath)
	}
	raw, err := os.ReadFile(inst.ResolvedConfigPath)
	if err != nil {
		return fmt.Errorf("读取 server.xml 失败: %w", err)
	}

	_, curShut := ParseTomcatServerXMLPorts(string(raw))
	if curShut <= 0 {
		curShut = 8005
	}
	if curShut == inst.Port {
		curShut = inst.Port + 1000
		if curShut > 65535 {
			curShut = inst.Port - 1
		}
	}

	updated := UpdateTomcatServerXML(string(raw), inst.Port, curShut, inst.BindAddress)
	return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)
}

func (a *TomcatAdapter) BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error) {
	if !fileExists(inst.ExePath) {
		return nil, fmt.Errorf("未找到 Tomcat 启动脚本 bin\\catalina.bat: %s", inst.ExePath)
	}
	if strings.ContainsAny(inst.ExePath, "\r\n\x00&|<>^%\"") {
		return nil, fmt.Errorf("Tomcat 安装路径包含不安全的命令行特殊字符: %s", inst.ExePath)
	}
	javaHome, err := winutil.ResolveEffectiveJavaHome(inst.JavaHome)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("cmd.exe", "/c", inst.ExePath, "run")
	cmd.Dir = inst.ResolvedInstallPath
	cmd.Env = applyTomcatEnv(os.Environ(), javaHome, inst.ResolvedInstallPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd, nil
}

func (a *TomcatAdapter) CheckReady(ctx context.Context, inst ResolvedInstance) error {
	host := resolveMySQLHost(inst.BindAddress)
	dialer := &net.Dialer{Timeout: 1500 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", host, inst.Port))
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

func (a *TomcatAdapter) GracefulStop(ctx context.Context, inst ResolvedInstance, pid int, logFn func(level, msg string)) error {
	if raw, err := os.ReadFile(inst.ResolvedConfigPath); err == nil {
		_, shutdownPort := ParseTomcatServerXMLPorts(string(raw))
		if shutdownPort > 0 {
			conn, dErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", shutdownPort), 1500*time.Millisecond)
			if dErr == nil {
				_, _ = conn.Write([]byte("SHUTDOWN\r\n"))
				_ = conn.Close()
				if logFn != nil {
					logFn("info", fmt.Sprintf("已向 Tomcat 关闭端口 :%d 发送 SHUTDOWN 优雅停止指令", shutdownPort))
				}
				return nil
			}
		}
	}
	return ErrTerminateViaJob
}

func (a *TomcatAdapter) ConnectionString(inst ResolvedInstance) string {
	host := resolveMySQLHost(inst.BindAddress)
	if inst.Port == 80 {
		return fmt.Sprintf("http://%s", host)
	}
	return fmt.Sprintf("http://%s:%d", host, inst.Port)
}

var (
	tomcatServerTagRe    = regexp.MustCompile(`(?is)<Server\b([^>]*?)>`)
	tomcatConnectorTagRe = regexp.MustCompile(`(?is)<Connector\b([^>]*?)>`)
	xmlPortAttrRe        = regexp.MustCompile(`(?i)\bport\s*=\s*"([0-9]+)"`)
	xmlAddrAttrRe        = regexp.MustCompile(`(?i)\baddress\s*=\s*"([^"]*)"`)
)

// ParseTomcatServerXMLPorts parses the HTTP Connector port and Server shutdown port from server.xml.
func ParseTomcatServerXMLPorts(raw string) (httpPort, shutdownPort int) {
	if sm := tomcatServerTagRe.FindStringSubmatch(raw); len(sm) > 1 {
		if pm := xmlPortAttrRe.FindStringSubmatch(sm[1]); len(pm) > 1 {
			shutdownPort, _ = strconv.Atoi(pm[1])
		}
	}
	for _, cm := range tomcatConnectorTagRe.FindAllStringSubmatch(raw, -1) {
		attrs := cm[1]
		lower := strings.ToLower(attrs)
		if strings.Contains(lower, "ajp") {
			continue
		}
		if strings.Contains(lower, "http") || !strings.Contains(lower, "protocol=") {
			if pm := xmlPortAttrRe.FindStringSubmatch(attrs); len(pm) > 1 {
				httpPort, _ = strconv.Atoi(pm[1])
				break
			}
		}
	}
	return httpPort, shutdownPort
}

// UpdateTomcatServerXML updates the primary HTTP Connector port/address and Server shutdown port in server.xml.
func UpdateTomcatServerXML(raw string, httpPort, shutdownPort int, bindAddr string) string {
	out := raw
	if shutdownPort > 0 {
		out = tomcatServerTagRe.ReplaceAllStringFunc(out, func(tag string) string {
			if xmlPortAttrRe.MatchString(tag) {
				return xmlPortAttrRe.ReplaceAllString(tag, fmt.Sprintf(`port="%d"`, shutdownPort))
			}
			return tag
		})
	}

	if httpPort > 0 {
		updatedHTTP := false
		out = tomcatConnectorTagRe.ReplaceAllStringFunc(out, func(tag string) string {
			if updatedHTTP {
				return tag
			}
			lower := strings.ToLower(tag)
			if strings.Contains(lower, "ajp") {
				return tag
			}
			if !strings.Contains(lower, "http") && strings.Contains(lower, "protocol=") {
				return tag
			}
			updatedHTTP = true
			res := xmlPortAttrRe.ReplaceAllString(tag, fmt.Sprintf(`port="%d"`, httpPort))
			trimmedBind := strings.TrimSpace(bindAddr)
			if trimmedBind != "" {
				if xmlAddrAttrRe.MatchString(res) {
					res = xmlAddrAttrRe.ReplaceAllString(res, fmt.Sprintf(`address="%s"`, trimmedBind))
				} else if trimmedBind != "0.0.0.0" {
					res = strings.Replace(res, "<Connector", fmt.Sprintf(`<Connector address="%s"`, trimmedBind), 1)
				}
			}
			return res
		})
	}

	return out
}

func applyTomcatEnv(baseEnv []string, javaHome, catalinaHome string) []string {
	cleaned := make([]string, 0, len(baseEnv)+4)
	for _, entry := range baseEnv {
		upper := strings.ToUpper(entry)
		if strings.HasPrefix(upper, "JAVA_HOME=") ||
			strings.HasPrefix(upper, "JRE_HOME=") ||
			strings.HasPrefix(upper, "CATALINA_HOME=") ||
			strings.HasPrefix(upper, "CATALINA_BASE=") {
			continue
		}
		if strings.HasPrefix(upper, "PATH=") {
			val := entry[5:]
			cleaned = append(cleaned, "PATH="+filepath.Join(javaHome, "bin")+";"+val)
			continue
		}
		cleaned = append(cleaned, entry)
	}
	cleaned = append(cleaned,
		"JAVA_HOME="+javaHome,
		"CATALINA_HOME="+catalinaHome,
		"CATALINA_BASE="+catalinaHome,
	)
	return cleaned
}
