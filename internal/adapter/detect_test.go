package adapter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectLocalDirectoryMySQLAndBinFallback(t *testing.T) {
	root := t.TempDir()
	mysqlDir := filepath.Join(root, "mysql-8.4.3-winx64")
	binDir := filepath.Join(mysqlDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "mysqld.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mysqlDir, "my.ini"), []byte("[mysqld]\nport=3308\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Simulate picking the `bin` folder directly; detector should normalize up to parent root.
	res, err := InspectLocalDirectory(root, binDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory failed: %v", err)
	}
	if res.Engine != "mysql" {
		t.Fatalf("expected mysql, got %s", res.Engine)
	}
	if res.InstallDir != mysqlDir {
		t.Fatalf("expected InstallDir=%q, got %q", mysqlDir, res.InstallDir)
	}
	if res.Version != "8.4.3" {
		t.Fatalf("expected inferred version 8.4.3, got %q", res.Version)
	}
	if res.SuggestedPort != 3308 {
		t.Fatalf("expected port 3308 from my.ini, got %d", res.SuggestedPort)
	}
}

func TestInspectLocalDirectoryRedis(t *testing.T) {
	root := t.TempDir()
	redisDir := filepath.Join(root, "redis-7.4.1")
	if err := os.MkdirAll(redisDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(redisDir, "redis-server.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(redisDir, "redis.windows.conf"), []byte("port 6380\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := InspectLocalDirectory(root, redisDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory failed: %v", err)
	}
	if res.Engine != "redis" {
		t.Fatalf("expected redis, got %s", res.Engine)
	}
	if res.Version != "7.4.1" {
		t.Fatalf("expected inferred version 7.4.1, got %q", res.Version)
	}
	if res.SuggestedPort != 6380 {
		t.Fatalf("expected port 6380, got %d", res.SuggestedPort)
	}
}
