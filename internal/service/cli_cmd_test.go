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

func TestRedisCLIUsesEnvAuthAndSafeDeleteGuard(t *testing.T) {
	tmpRoot := t.TempDir()
	redisDir := filepath.Join(tmpRoot, "services", "redis-7.4")
	if err := os.MkdirAll(redisDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(redisDir, "redis-cli.exe"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(redisDir, "redis-server.exe"), []byte("x"), 0o644)
	cfgPath := filepath.Join(redisDir, "redis.windows.conf")
	_ = os.WriteFile(cfgPath, []byte("port 6379\nrequirepass p&calc|whoami\n"), 0o644)

	inst := config.ServiceInstance{
		ID:          "r1",
		Engine:      "redis",
		Port:        6379,
		InstallPath: redisDir,
		ConfigPath:  cfgPath,
	}
	resolved := adapter.ResolvedInstance{
		ServiceInstance:     inst,
		ResolvedInstallPath: redisDir,
		ResolvedConfigPath:  cfgPath,
		ExePath:             filepath.Join(redisDir, "redis-server.exe"),
	}

	workDir, args, err := resolveClientCLIArgs(inst, resolved)
	if err != nil {
		t.Fatalf("resolveClientCLIArgs redis failed: %v", err)
	}
	for _, a := range args {
		if a == "-a" || strings.Contains(a, "calc") {
			t.Fatalf("redis CLI args must not include plaintext password: %v", args)
		}
	}
	extraEnv := resolveClientCLIExtraEnv(inst, resolved)
	if len(extraEnv) != 1 || extraEnv[0] != "REDISCLI_AUTH=p&calc|whoami" {
		t.Fatalf("expected REDISCLI_AUTH env, got %v", extraEnv)
	}
	cmd := buildWindowsClientCLICmdWithEnv(workDir, args, extraEnv)
	if strings.Contains(cmd.SysProcAttr.CmdLine, "calc") {
		t.Fatalf("CmdLine must not contain password: %s", cmd.SysProcAttr.CmdLine)
	}

	// Ancestor of appRoot must be rejected by ensureSafeDeleteDir.
	appRoot := filepath.Join(tmpRoot, "nested", "DataManager")
	_ = os.MkdirAll(appRoot, 0o755)
	if err := ensureSafeDeleteDir(appRoot, filepath.Dir(appRoot)); err == nil {
		t.Fatal("expected ensureSafeDeleteDir to reject ancestor of appRoot")
	}
	if err := ensureSafeDeleteDir(appRoot, `services\redis-7.4`); err == nil {
		t.Fatal("expected ensureSafeDeleteDir to reject relative path")
	}
	if err := ensureSafeDeleteDir(appRoot, redisDir); err != nil {
		t.Fatalf("expected valid instance dir allowed, got %v", err)
	}
}
