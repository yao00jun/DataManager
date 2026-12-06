package adapter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZipAndRestoreDirectoryRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(filepath.Join(srcDir, "bucket1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "bucket1", "hello.txt"), []byte("minio-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "mongod.lock"), []byte("lock"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(tmp, "backups", "snap.zip")
	size, err := ZipDirectory(srcDir, zipPath)
	if err != nil {
		t.Fatalf("ZipDirectory failed: %v", err)
	}
	if size <= 0 {
		t.Fatalf("expected non-empty zip file")
	}

	// Mutate srcDir then restore back to snapshot
	if err := os.WriteFile(filepath.Join(srcDir, "bucket1", "hello.txt"), []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "extra.txt"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RestoreDirectoryFromZip(zipPath, srcDir); err != nil {
		t.Fatalf("RestoreDirectoryFromZip failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(srcDir, "bucket1", "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "minio-data" {
		t.Fatalf("expected restored content minio-data, got %q", string(got))
	}
	if _, err := os.Stat(filepath.Join(srcDir, "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected extra.txt removed after clean snapshot restore")
	}
	if _, err := os.Stat(filepath.Join(srcDir, "mongod.lock")); !os.IsNotExist(err) {
		t.Fatalf("expected mongod.lock excluded from snapshot")
	}
}
