package config

import (
	"path/filepath"
	"testing"
)

func TestResolveAppPaths(t *testing.T) {
	paths := ResolveAppPaths()
	if paths.AppRoot == "" {
		t.Fatal("expected non-empty AppRoot")
	}
	if !filepath.IsAbs(paths.AppRoot) {
		t.Fatalf("expected absolute AppRoot, got %q", paths.AppRoot)
	}
	if paths.DataDir != filepath.Join(paths.AppRoot, "data") {
		t.Fatalf("unexpected DataDir: %q", paths.DataDir)
	}
	if paths.DefaultServicesDir != filepath.Join(paths.AppRoot, "services") {
		t.Fatalf("unexpected DefaultServicesDir: %q", paths.DefaultServicesDir)
	}
}
