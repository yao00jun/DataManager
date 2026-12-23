package downloader

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func createTestZip(t *testing.T, zipPath string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadAndExtractSafeStripTopDir(t *testing.T) {
	tmp := t.TempDir()
	srcZip := filepath.Join(tmp, "source.zip")
	createTestZip(t, srcZip, map[string]string{
		"mysql-8.4.13.1-winx64/bin/mysqld.exe": "binary-placeholder",
		"mysql-8.4.13.1-winx64/README.txt":     "hello",
	})

	zipBytes, err := os.ReadFile(srcZip)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(zipBytes)
	expectedHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	destZip := filepath.Join(tmp, "downloads", "mysql.zip")
	client := NewHTTPClient(config.ProxyConfig{Mode: "direct"}, 0)
	if err := DownloadWithFallback(
		context.Background(),
		client,
		[]string{srv.URL + "/bad-first-still-ok"},
		destZip,
		int64(len(zipBytes)),
		expectedHex,
		nil,
	); err != nil {
		t.Fatalf("DownloadWithFallback failed: %v", err)
	}

	targetDir := filepath.Join(tmp, "custom", "mysql-8.4")
	if err := ExtractZipSafe(context.Background(), destZip, targetDir, true); err != nil {
		t.Fatalf("ExtractZipSafe failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(targetDir, "bin", "mysqld.exe")); err != nil {
		t.Fatalf("expected stripped top dir so bin/mysqld.exe sits directly under targetDir: %v", err)
	}
}

func TestExtractZipBlocksZipSlipAndNonEmptyTarget(t *testing.T) {
	tmp := t.TempDir()
	evilZip := filepath.Join(tmp, "evil.zip")
	createTestZip(t, evilZip, map[string]string{
		"../../escaped.txt": "pwn",
	})

	targetDir := filepath.Join(tmp, "target")
	err := ExtractZipSafe(context.Background(), evilZip, targetDir, false)
	if err == nil || !strings.Contains(err.Error(), "ZipSlip") {
		t.Fatalf("expected ZipSlip rejection, got %v", err)
	}

	// Non-empty target folder must also be rejected before extraction.
	nonEmpty := filepath.Join(tmp, "occupied")
	if err := os.MkdirAll(nonEmpty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonEmpty, "keep.txt"), []byte("important"), 0o644); err != nil {
		t.Fatal(err)
	}
	okZip := filepath.Join(tmp, "ok.zip")
	createTestZip(t, okZip, map[string]string{"redis-server.exe": "ok"})
	if err := ExtractZipSafe(context.Background(), okZip, nonEmpty, true); err == nil {
		t.Fatal("expected non-empty target rejection")
	}
}

func TestExtractZipFlattensApacheLoungeLayout(t *testing.T) {
	tmp := t.TempDir()
	apacheZip := filepath.Join(tmp, "httpd.zip")
	createTestZip(t, apacheZip, map[string]string{
		"-- Win64 VS18 --":           "",
		"ReadMe.txt":                 "apache lounge readme",
		"Apache24/bin/httpd.exe":     "MZ-httpd",
		"Apache24/conf/httpd.conf":   "Define SRVROOT \"c:/Apache24\"",
		"Apache24/htdocs/index.html": "<html>It works</html>",
	})

	targetDir := filepath.Join(tmp, "services", "apache-2.4.71")
	if err := ExtractZipSafe(context.Background(), apacheZip, targetDir, true); err != nil {
		t.Fatalf("ExtractZipSafe failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "bin", "httpd.exe")); err != nil {
		t.Fatalf("expected Apache24/bin/httpd.exe promoted to targetDir/bin/httpd.exe: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "conf", "httpd.conf")); err != nil {
		t.Fatalf("expected Apache24/conf/httpd.conf promoted to targetDir/conf/httpd.conf: %v", err)
	}
}
