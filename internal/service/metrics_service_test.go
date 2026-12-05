package service

import (
	"path/filepath"
	"testing"
	"time"

	"datamanager/internal/config"
	"datamanager/internal/process"
)

func TestMetricsServiceSampleAndUptime(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := config.AppPaths{
		AppRoot:            tmpRoot,
		DataDir:            filepath.Join(tmpRoot, "data"),
		DownloadsDir:       filepath.Join(tmpRoot, "downloads"),
		DefaultServicesDir: filepath.Join(tmpRoot, "services"),
	}
	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	procMgr := process.NewProcessManager(process.NewLogHub(nil), nil, nil)
	svc := NewMetricsService(instStore, procMgr)

	snap := svc.SampleMetrics()
	if snap.SelfPID <= 0 || snap.SelfMemoryMB <= 0 || snap.SystemMemoryTotalMB <= 0 {
		t.Fatalf("unexpected self/system metrics snapshot: %+v", snap)
	}
	if snap.RunningCount != 0 || len(snap.Instances) != 0 {
		t.Fatalf("expected 0 running instances, got %+v", snap)
	}

	now := time.Now()
	if sec, text := computeUptime(now.Add(-95*time.Second).Format(time.RFC3339), now); sec < 90 || text != "1m35s" {
		t.Fatalf("unexpected uptime result: sec=%d text=%q", sec, text)
	}
}
