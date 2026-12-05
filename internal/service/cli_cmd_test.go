package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
)

func TestResolveClientCLIArgsWithSpacesAndChinesePath(t *testing.T) {
	tmpRoot := t.TempDir()
	mysqlDir := filepath.Join(tmpRoot, "测试 目录", "mysql-8.4")
	binDir := filepath.Join(mysqlDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "mysql.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	inst := config.ServiceInstance{
		ID:          "m1",
		Engine:      "mysql",
		Port:        3307,
		InstallPath: mysqlDir,
	}
	resolved := adapter.ResolvedInstance{
		ServiceInstance:     inst,
		ResolvedInstallPath: mysqlDir,
	}

	workDir, args, err := resolveClientCLIArgs(inst, resolved)
	if err != nil {
		t.Fatalf("resolveClientCLIArgs mysql failed: %v", err)
	}
	if workDir != binDir {
		t.Fatalf("expected workDir=%q, got %q", binDir, workDir)
	}
	cmd := buildWindowsClientCLICmd(workDir, args)
	if cmd.Dir != binDir {
		t.Fatalf("expected cmd.Dir=%q, got %q", binDir, cmd.Dir)
	}
	if cmd.SysProcAttr == nil || !strings.Contains(cmd.SysProcAttr.CmdLine, `start "DataManager CLI" cmd.exe /K mysql.exe`) {
		t.Fatalf("unexpected CmdLine: %+v", cmd.SysProcAttr)
	}

	termCmd := buildWindowsTerminalCmd(binDir)
	if termCmd.Dir != binDir || termCmd.SysProcAttr == nil || termCmd.SysProcAttr.CmdLine != `cmd.exe /c start "DataManager 终端" cmd.exe` {
		t.Fatalf("unexpected terminal CmdLine: %+v", termCmd.SysProcAttr)
	}
}
