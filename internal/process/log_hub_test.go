package process

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLogHubRingBufferAndFileTail(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "service.log")

	hub := NewLogHub(nil)
	hub.Append("inst1", "manager", "info", "starting service")
	hub.StartTail("inst1", logFile)
	defer hub.StopTail("inst1")

	if err := os.WriteFile(logFile, []byte("2026-12-05 [Note] ready\n2026-12-05 [ERROR] sample fail\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		lines := hub.GetLogs("inst1")
		if len(lines) >= 3 {
			if lines[2].Level != "error" {
				t.Fatalf("expected inferred error level, got %q", lines[2].Level)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for tailed log lines, got %d", len(hub.GetLogs("inst1")))
}
