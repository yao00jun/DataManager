package winutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectAndResolveJDKHome(t *testing.T) {
	tmp := t.TempDir()
	fakeJDK := filepath.Join(tmp, "jdk-21.0.4")
	if err := os.MkdirAll(filepath.Join(fakeJDK, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeJDK, "bin", "java.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeJDK, "release"), []byte("JAVA_VERSION=\"21.0.4\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	resolved, err := ResolveEffectiveJavaHome(fakeJDK)
	if err != nil {
		t.Fatalf("ResolveEffectiveJavaHome failed: %v", err)
	}
	if resolved != fakeJDK {
		t.Fatalf("expected %s, got %s", fakeJDK, resolved)
	}

	list := DetectJDKs(fakeJDK)
	if len(list) == 0 || list[0].Home != fakeJDK || list[0].Version != "21.0.4" || list[0].Source != "configured" {
		t.Fatalf("expected configured fakeJDK first with version 21.0.4, got %+v", list)
	}

	if _, err := ResolveEffectiveJavaHome(filepath.Join(tmp, "nonexistent-jdk")); err == nil {
		t.Fatal("expected error for invalid configured JDK directory")
	}
}
