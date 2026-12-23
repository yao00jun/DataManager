package adapter

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamanager/internal/config"
	"golang.org/x/sys/windows"
	"gopkg.in/ini.v1"
)

// MySQLAdapter manages portable MySQL instances on Windows.
type MySQLAdapter struct{}

func (a *MySQLAdapter) Engine() string { return "mysql" }

func (a *MySQLAdapter) StopTimeout() time.Duration { return 15 * time.Second }

func (a *MySQLAdapter) ConnectionString(inst ResolvedInstance) string {
	host := inst.BindAddress
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("mysql://root@%s:%d", host, inst.Port)
}

func (a *MySQLAdapter) EnsureInitialized(ctx context.Context, inst ResolvedInstance, logFn func(level, msg string)) (bool, error) {
	if dirExists(filepath.Join(inst.ResolvedDataPath, "mysql")) || fileExists(filepath.Join(inst.ResolvedDataPath, "ibdata1")) {
		return false, nil
	}

	if err := a.PrepareConfigBeforeStart(inst); err != nil {
		return false, fmt.Errorf("生成初始 my.ini 失败: %w", err)
	}

	if !fileExists(inst.ExePath) {
		return false, fmt.Errorf("未找到 MySQL 主程序: %s", inst.ExePath)
	}

	if logFn != nil {
		logFn("info", fmt.Sprintf("检测到 data 目录尚未初始化，正在执行 mysqld --initialize-insecure（目录: %s）...", inst.ResolvedDataPath))
	}

	initCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		initCtx,
		inst.ExePath,
		"--defaults-file="+inst.ResolvedConfigPath,
		"--initialize-insecure",
		"--console",
	)
	cmd.Dir = inst.ResolvedInstallPath
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}

	out, err := cmd.CombinedOutput()
	if len(out) > 0 && logFn != nil {
		scanner := bufio.NewScanner(bytes.NewReader(out))
		for scanner.Scan() {
			logFn("info", scanner.Text())
		}
	}
	if err != nil {
		return false, fmt.Errorf("MySQL 初始化失败: %w", err)
	}

	if logFn != nil {
		logFn("info", fmt.Sprintf("MySQL 初始化完成！默认连接账号: root，密码为空，端口: %d", inst.Port))
	}
	return true, nil
}

func (a *MySQLAdapter) PrepareConfigBeforeStart(inst ResolvedInstance) error {
	return prepareMySQLStyleIni(inst)
}

func prepareMySQLStyleIni(inst ResolvedInstance) error {
	if err := config.EnsureDir(inst.ResolvedDataPath); err != nil {
		return err
	}
	if err := config.EnsureDir(filepath.Dir(inst.ResolvedConfigPath)); err != nil {
		return err
	}
	if err := config.EnsureDir(filepath.Dir(inst.ResolvedLogPath)); err != nil {
		return err
	}
	if err := config.EnsureDir(filepath.Dir(inst.PidFilePath)); err != nil {
		return err
	}

	var cfg *ini.File
	if fileExists(inst.ResolvedConfigPath) {
		loaded, err := ini.LoadSources(ini.LoadOptions{
			AllowBooleanKeys:         true,
			IgnoreInlineComment:      true,
			SpaceBeforeInlineComment: true,
		}, inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("解析现有 my.ini 失败: %w", err)
		}
		cfg = loaded
	} else {
		cfg = ini.Empty()
	}

	mysqldSec := cfg.Section("mysqld")
	mysqldSec.Key("basedir").SetValue(filepath.ToSlash(inst.ResolvedInstallPath))
	mysqldSec.Key("datadir").SetValue(filepath.ToSlash(inst.ResolvedDataPath))
	mysqldSec.Key("port").SetValue(strconv.Itoa(inst.Port))
	bindAddr := strings.TrimSpace(inst.BindAddress)
	if bindAddr == "" {
		bindAddr = "127.0.0.1"
	}
	mysqldSec.Key("bind-address").SetValue(bindAddr)
	mysqldSec.Key("log-error").SetValue(filepath.ToSlash(inst.ResolvedLogPath))
	mysqldSec.Key("pid-file").SetValue(filepath.ToSlash(inst.PidFilePath))

	if !mysqldSec.HasKey("character-set-server") {
		mysqldSec.Key("character-set-server").SetValue("utf8mb4")
	}
	if !mysqldSec.HasKey("max_connections") {
		mysqldSec.Key("max_connections").SetValue("200")
	}

	clientSec := cfg.Section("client")
	clientSec.Key("port").SetValue(strconv.Itoa(inst.Port))
	if !clientSec.HasKey("default-character-set") {
		clientSec.Key("default-character-set").SetValue("utf8mb4")
	}

	var buf bytes.Buffer
	if _, err := cfg.WriteTo(&buf); err != nil {
		return err
	}
	return config.WriteFileAtomic(inst.ResolvedConfigPath, buf.Bytes(), 0o644)
}

func (a *MySQLAdapter) BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error) {
	if !fileExists(inst.ExePath) {
		return nil, fmt.Errorf("未找到 MySQL 主程序: %s", inst.ExePath)
	}
	cmd := exec.Command(
		inst.ExePath,
		"--defaults-file="+inst.ResolvedConfigPath,
		"--console",
	)
	cmd.Dir = inst.ResolvedInstallPath
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd, nil
}

func (a *MySQLAdapter) CheckReady(ctx context.Context, inst ResolvedInstance) error {
	return tcpCheckReady(ctx, inst.Port)
}

func tcpCheckReady(ctx context.Context, port int) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	dialer := net.Dialer{Timeout: 400 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

func (a *MySQLAdapter) GracefulStop(ctx context.Context, inst ResolvedInstance, pid int, logFn func(level, msg string)) error {
	adminExe := filepath.Join(inst.ResolvedInstallPath, "bin", "mysqladmin.exe")
	if !fileExists(adminExe) {
		return fmt.Errorf("未找到 mysqladmin.exe，将回退到进程树终止")
	}

	stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	args := make([]string, 0, 8)
	if inst.DefaultPassword != "" {
		extraFile, cleanup, err := createTempMySQLAuthFile(inst.DefaultPassword)
		if err == nil {
			defer cleanup()
			args = append(args, "--defaults-extra-file="+extraFile)
		}
	}
	args = append(args,
		"--protocol=TCP",
		"-h", "127.0.0.1",
		"-P", strconv.Itoa(inst.Port),
		"-u", "root",
		"shutdown",
	)

	cmd := exec.CommandContext(stopCtx, adminExe, args...)
	cmd.Dir = inst.ResolvedInstallPath
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" && logFn != nil {
			logFn("warn", fmt.Sprintf("mysqladmin shutdown 未成功 (%s)，准备兜底退出", msg))
		}
		return err
	}
	if logFn != nil {
		logFn("info", "已发送 mysqladmin shutdown 优雅关闭指令")
	}
	return nil
}
