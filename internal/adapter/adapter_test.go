package adapter

import (
	"bufio"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestMySQLPrepareConfigBeforeStart(t *testing.T) {
	root := t.TempDir()
	instDir := filepath.Join(root, "services", "mysql-8.4")
	dataDir := filepath.Join(root, "custom data", "mysql")
	cfgPath := filepath.Join(instDir, "my.ini")
	logPath := filepath.Join(instDir, "logs", "error.log")

	if err := os.MkdirAll(filepath.Join(instDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Pre-existing my.ini with a boolean option and custom buffer pool setting.
	seed := "[mysqld]\nskip-name-resolve\ninnodb_buffer_pool_size=256M\nport=3306\n"
	if err := os.WriteFile(cfgPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	resolved := ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			ID:          "m1",
			Engine:      "mysql",
			Port:        3309,
			BindAddress: "127.0.0.1",
		},
		ResolvedInstallPath: instDir,
		ResolvedDataPath:    dataDir,
		ResolvedConfigPath:  cfgPath,
		ResolvedLogPath:     logPath,
		PidFilePath:         filepath.Join(root, "data", "pids", "m1.pid"),
		ExePath:             filepath.Join(instDir, "bin", "mysqld.exe"),
	}

	a := &MySQLAdapter{}
	if err := a.PrepareConfigBeforeStart(resolved); err != nil {
		t.Fatalf("PrepareConfigBeforeStart failed: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if p, d, _ := parseMySQLConfigHints(cfgPath); p != 3309 || d != filepath.ToSlash(dataDir) {
		t.Fatalf("expected port=3309 datadir=%q, got port=%d datadir=%q\n%s", filepath.ToSlash(dataDir), p, d, content)
	}
	if !strings.Contains(content, "innodb_buffer_pool_size") {
		t.Fatalf("expected existing custom setting preserved, got:\n%s", content)
	}
}

func TestRedisPrepareConfigAndRESPPing(t *testing.T) {
	root := t.TempDir()
	instDir := filepath.Join(root, "redis-7")
	dataDir := filepath.Join(root, "redis data")
	cfgPath := filepath.Join(instDir, "redis.windows.conf")
	logPath := filepath.Join(instDir, "logs", "redis.log")

	if err := os.MkdirAll(instDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("# comment\nrequirepass secret123\ndaemonize yes\nport 6379\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	resolved := ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			ID:          "r1",
			Engine:      "redis",
			Port:        6399,
			BindAddress: "127.0.0.1",
		},
		ResolvedInstallPath: instDir,
		ResolvedDataPath:    dataDir,
		ResolvedConfigPath:  cfgPath,
		ResolvedLogPath:     logPath,
	}

	a := &RedisAdapter{}
	if err := a.PrepareConfigBeforeStart(resolved); err != nil {
		t.Fatalf("PrepareConfigBeforeStart failed: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	txt := string(raw)
	if !strings.Contains(txt, "daemonize no") {
		t.Fatalf("expected daemonize forced to no, got:\n%s", txt)
	}
	if !strings.Contains(txt, "port 6399") {
		t.Fatalf("expected port 6399, got:\n%s", txt)
	}
	if !strings.Contains(txt, "requirepass secret123") {
		t.Fatalf("expected requirepass preserved, got:\n%s", txt)
	}
	if got := a.ConnectionString(resolved); got != "redis://:secret123@127.0.0.1:6399" {
		t.Fatalf("unexpected ConnectionString: %q", got)
	}

	// Mock Redis TCP server answering +PONG to RESP PING.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		_, _ = r.ReadString('\n')
		_, _ = conn.Write([]byte("+PONG\r\n"))
	}()

	resolved.Port = ln.Addr().(*net.TCPAddr).Port
	if err := a.CheckReady(context.Background(), resolved); err != nil {
		t.Fatalf("CheckReady against mock RESP failed: %v", err)
	}

	// Verify MSYS2-safe relative config argument when config resides inside installDir.
	if err := os.WriteFile(filepath.Join(instDir, "redis-server.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved.ExePath = filepath.Join(instDir, "redis-server.exe")
	cmd, err := a.BuildStartCmd(resolved)
	if err != nil {
		t.Fatalf("BuildStartCmd failed: %v", err)
	}
	if len(cmd.Args) < 2 || cmd.Args[1] != "redis.windows.conf" {
		t.Fatalf("expected relative config arg 'redis.windows.conf', got %v", cmd.Args)
	}
}
