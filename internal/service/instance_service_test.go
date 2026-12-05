package service

import (
	"os"
	"path/filepath"
	"testing"

	"datamanager/internal/config"
	"datamanager/internal/process"
)

func TestSettingsAndInstanceServiceFlow(t *testing.T) {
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
	instancesStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	logHub := process.NewLogHub(nil)
	procMgr := process.NewProcessManager(logHub, nil, nil)
	settingsSvc := NewSettingsService(paths, settingsStore)
	instSvc := NewInstanceService(paths, instancesStore, settingsStore, procMgr, nil)

	// 1. Update global default install path to an external location.
	cur := settingsSvc.GetSettings().Settings
	cur.DefaultInstallDir = `D:\ExternalServices`
	savedSettings, err := settingsSvc.SaveSettings(cur)
	if err != nil {
		t.Fatal(err)
	}
	if savedSettings.IsDefaultInstallPortable {
		t.Fatalf("expected external path not to be marked relative portable")
	}

	// 2. Prepare a mock portable Redis directory inside AppRoot/services.
	redisDir := filepath.Join(paths.DefaultServicesDir, "redis-7.4.1")
	if err := os.MkdirAll(redisDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(redisDir, "redis-server.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Import with a custom external DataDir.
	customData := filepath.Join(t.TempDir(), "custom-redis-data")
	imported, err := instSvc.ImportLocalInstance(ImportLocalRequest{
		DirPath:         redisDir,
		PreferredEngine: "auto",
		Name:            "本地缓存 Redis",
		Port:            6381,
		BindAddress:     "127.0.0.1",
		CustomDataPath:  customData,
	})
	if err != nil {
		t.Fatalf("ImportLocalInstance failed: %v", err)
	}
	if !imported.IsPortableRelative {
		t.Fatalf("expected install inside AppRoot to be portable relative, got %q", imported.InstallPath)
	}
	if imported.ResolvedDataPath != customData {
		t.Fatalf("expected custom DataPath %q, got %q", customData, imported.ResolvedDataPath)
	}
	if !imported.ExeExists {
		t.Fatal("expected ExeExists true")
	}

	// 4. Update alias and port.
	updated, err := instSvc.UpdateInstance(UpdateInstanceRequest{
		ID:          imported.ID,
		Name:        "测试 Redis",
		Port:        6382,
		BindAddress: "0.0.0.0",
		DataPath:    customData,
	})
	if err != nil {
		t.Fatalf("UpdateInstance failed: %v", err)
	}
	if updated.Name != "测试 Redis" || updated.Port != 6382 || updated.BindAddress != "0.0.0.0" {
		t.Fatalf("unexpected updated instance: %+v", updated)
	}

	// 5. Remove record without deleting local files.
	if err := instSvc.RemoveInstance(imported.ID, false); err != nil {
		t.Fatalf("RemoveInstance failed: %v", err)
	}
	if len(instSvc.ListInstances()) != 0 {
		t.Fatal("expected empty instance list after remove")
	}
	if _, statErr := os.Stat(redisDir); statErr != nil {
		t.Fatalf("expected local files preserved when deleteFiles=false, got %v", statErr)
	}
}
