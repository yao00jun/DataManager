package service

import (
	"os"
	"path/filepath"
	"testing"

	"datamanager/internal/config"
)

func TestCloneInstanceAndBaselineSnapshotRoundTrip(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := config.AppPaths{
		AppRoot:            tmpRoot,
		DataDir:            filepath.Join(tmpRoot, "data"),
		DownloadsDir:       filepath.Join(tmpRoot, "downloads"),
		DefaultServicesDir: filepath.Join(tmpRoot, "services"),
	}

	settingsStore, err := config.NewSettingsStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	srcDir := filepath.Join(paths.DefaultServicesDir, "redis-src")
	srcData := filepath.Join(srcDir, "data")
	_ = os.MkdirAll(srcData, 0o755)
	_ = os.WriteFile(filepath.Join(srcDir, "redis-server.exe"), []byte("dummy-exe"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "redis.conf"), []byte("port 16379\nbind 127.0.0.1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcData, "dump.rdb"), []byte("seed-data-v1"), 0o644)

	instSvc := NewInstanceService(paths, instStore, settingsStore, nil, nil)
	srcInst, err := instStore.Add(config.ServiceInstance{
		ID:          "inst_src",
		Name:        "Redis Seed",
		Engine:      "redis",
		Version:     "7.4.7",
		InstallPath: srcDir,
		DataPath:    srcData,
		ConfigPath:  filepath.Join(srcDir, "redis.conf"),
		LogPath:     filepath.Join(srcDir, "logs", "redis.log"),
		Port:        16379,
		BindAddress: "127.0.0.1",
		Initialized: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1) Snapshot creation and restore after mutation
	snap, err := instSvc.CreateSnapshot(srcInst.ID, "种子基线")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if snap.Label != "种子基线" || snap.SizeBytes <= 0 {
		t.Fatalf("unexpected snapshot metadata: %+v", snap)
	}

	_ = os.WriteFile(filepath.Join(srcData, "dump.rdb"), []byte("dirty-test-data"), 0o644)
	if err := instSvc.RestoreSnapshot(srcInst.ID, snap.ID); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	restored, _ := os.ReadFile(filepath.Join(srcData, "dump.rdb"))
	if string(restored) != "seed-data-v1" {
		t.Fatalf("expected restored seed-data-v1, got %q", string(restored))
	}

	// 2) Clone without data
	cloneEmpty, err := instSvc.CloneInstance(CloneInstanceRequest{
		SourceInstanceID: srcInst.ID,
		NewName:          "Redis Clean Clone",
		NewPort:          16388,
		WithData:         false,
	})
	if err != nil {
		t.Fatalf("CloneInstance (empty): %v", err)
	}
	if cloneEmpty.Port != 16388 || cloneEmpty.Initialized {
		t.Fatalf("unexpected empty clone: port=%d init=%v", cloneEmpty.Port, cloneEmpty.Initialized)
	}
	if _, err := os.Stat(filepath.Join(cloneEmpty.ResolvedDataPath, "dump.rdb")); !os.IsNotExist(err) {
		t.Fatalf("empty clone should not copy dump.rdb")
	}

	// 3) Clone with data + auto-port
	cloneWithData, err := instSvc.CloneInstance(CloneInstanceRequest{
		SourceInstanceID: srcInst.ID,
		NewName:          "Redis Full Clone",
		WithData:         true,
	})
	if err != nil {
		t.Fatalf("CloneInstance (withData): %v", err)
	}
	if cloneWithData.Port == srcInst.Port || cloneWithData.Port == 16388 {
		t.Fatalf("expected auto-assigned non-conflicting port, got %d", cloneWithData.Port)
	}
	clonedRDB, err := os.ReadFile(filepath.Join(cloneWithData.ResolvedDataPath, "dump.rdb"))
	if err != nil || string(clonedRDB) != "seed-data-v1" {
		t.Fatalf("expected cloned data seed-data-v1, got %q (err=%v)", string(clonedRDB), err)
	}
}
