package adapter

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// MariaDBAdapter manages portable MariaDB instances on Windows.
type MariaDBAdapter struct{}

func (a *MariaDBAdapter) Engine() string { return "mariadb" }

func (a *MariaDBAdapter) StopTimeout() time.Duration { return 15 * time.Second }

func (a *MariaDBAdapter) ConnectionString(inst ResolvedInstance) string {
	host := resolveMySQLHost(inst.BindAddress)
	return fmt.Sprintf("mariadb://root@%s:%d", host, inst.Port)
}

func (a *MariaDBAdapter) EnsureInitialized(ctx context.Context, inst ResolvedInstance, logFn func(level, msg string)) (bool, error) {
	if dirExists(filepath.Join(inst.ResolvedDataPath, "mysql")) || fileExists(filepath.Join(inst.ResolvedDataPath, "ibdata1")) {
		return false, nil
	}

	// Refuse to wipe non-empty uninitialized directories automatically to prevent accidental user data loss.
	if entries, err := os.ReadDir(inst.ResolvedDataPath); err == nil && len(entries) > 0 {
		return false, fmt.Errorf("检测到 MariaDB 数据目录非空且未包含初始化标记（mysql / ibdata1），为避免误删已有文件已中止自动初始化；请先手动清空或指定空目录: %s", inst.ResolvedDataPath)
	}

	if err := a.PrepareConfigBeforeStart(inst); err != nil {
		return false, fmt.Errorf("生成初始 my.ini 失败: %w", err)
	}

	installDBExe := findFirstExisting(
		filepath.Join(inst.ResolvedInstallPath, "bin", "mariadb-install-db.exe"),
		filepath.Join(inst.ResolvedInstallPath, "bin", "mysql_install_db.exe"),
	)
	if installDBExe == "" {
		return false, fmt.Errorf("未找到 MariaDB 初始化工具（bin\\mariadb-install-db.exe）")
	}

	if logFn != nil {
		logFn("info", fmt.Sprintf("检测到 MariaDB data 目录尚未初始化，正在执行 %s...", filepath.Base(installDBExe)))
	}

	initCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		initCtx,
		installDBExe,
		"--datadir="+inst.ResolvedDataPath,
		"--port="+strconv.Itoa(inst.Port),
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
		return false, fmt.Errorf("MariaDB 初始化失败: %w", err)
	}

	// mariadb-install-db.exe creates a default my.ini inside datadir; remove it when using our managed my.ini so there is a single source of truth.
	extraIni := filepath.Join(inst.ResolvedDataPath, "my.ini")
	if !strings.EqualFold(filepath.Clean(extraIni), filepath.Clean(inst.ResolvedConfigPath)) {
		_ = os.Remove(extraIni)
	}

	if logFn != nil {
		logFn("info", fmt.Sprintf("MariaDB 初始化完成！默认连接账号: root，密码为空，端口: %d", inst.Port))
	}
	return true, nil
}

func (a *MariaDBAdapter) PrepareConfigBeforeStart(inst ResolvedInstance) error {
	return prepareMySQLStyleIni(inst)
}

func (a *MariaDBAdapter) BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error) {
	if !fileExists(inst.ExePath) {
		return nil, fmt.Errorf("未找到 MariaDB 主程序: %s", inst.ExePath)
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

func (a *MariaDBAdapter) CheckReady(ctx context.Context, inst ResolvedInstance) error {
	return tcpCheckReady(ctx, inst.Port)
}

func (a *MariaDBAdapter) GracefulStop(ctx context.Context, inst ResolvedInstance, pid int, logFn func(level, msg string)) error {
	adminExe := findFirstExisting(
		filepath.Join(inst.ResolvedInstallPath, "bin", "mariadb-admin.exe"),
		filepath.Join(inst.ResolvedInstallPath, "bin", "mysqladmin.exe"),
	)
	if adminExe == "" {
		return fmt.Errorf("未找到 mariadb-admin.exe，将回退到进程树终止")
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
			logFn("warn", fmt.Sprintf("%s shutdown 未成功 (%s)，准备兜底退出", filepath.Base(adminExe), msg))
		}
		return err
	}
	if logFn != nil {
		logFn("info", fmt.Sprintf("已发送 %s shutdown 优雅关闭指令", filepath.Base(adminExe)))
	}
	return nil
}
