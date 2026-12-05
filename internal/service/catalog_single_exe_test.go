package service

import (
	"os"
	"path/filepath"
	"testing"

	"datamanager/internal/catalog"
)

func TestSingleExeInstallerValidation(t *testing.T) {
	tmp := t.TempDir()
	badHTML := filepath.Join(tmp, "bad.exe")
	_ = os.WriteFile(badHTML, []byte("<!doctype html><html>error</html>"), 0o644)
	if err := installSingleExe(badHTML, filepath.Join(tmp, "out"), "minio.exe"); err == nil {
		t.Fatal("expected installSingleExe to reject non-MZ HTML file")
	}

	validPE := filepath.Join(tmp, "good.exe")
	_ = os.WriteFile(validPE, []byte("MZ\x90\x00dummy-pe-binary"), 0o644)
	targetDir := filepath.Join(tmp, "minio-2025")
	if err := installSingleExe(validPE, targetDir, "minio.exe"); err != nil {
		t.Fatalf("installSingleExe failed on valid MZ file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "minio.exe")); err != nil {
		t.Fatalf("expected minio.exe in targetDir: %v", err)
	}

	if !isSingleExePackage(catalog.Item{
		Engine: "minio",
		URLs:   []string{"https://sourceforge.net/projects/minio.mirror/files/x/minio.exe/download"},
	}) {
		t.Fatal("expected .exe/download URL to be detected as single exe package")
	}
}
