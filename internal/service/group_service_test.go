package service

import (
	"os"
	"path/filepath"
	"testing"

	"datamanager/internal/config"
	"datamanager/internal/process"
)

func TestGroupServiceCRUDAndPersistence(t *testing.T) {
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
	groupsStore, err := config.NewGroupsStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	logHub := process.NewLogHub(nil)
	procMgr := process.NewProcessManager(logHub, nil, nil)
	instSvc := NewInstanceService(paths, instStore, settingsStore, procMgr, nil)
	grpSvc := NewGroupService(groupsStore, instStore, instSvc, procMgr, nil)

	r1Dir := filepath.Join(paths.DefaultServicesDir, "redis-a")
	r2Dir := filepath.Join(paths.DefaultServicesDir, "redis-b")
	_ = os.MkdirAll(r1Dir, 0o755)
	_ = os.MkdirAll(r2Dir, 0o755)
	_ = os.WriteFile(filepath.Join(r1Dir, "redis-server.exe"), []byte("dummy"), 0o644)
	_ = os.WriteFile(filepath.Join(r2Dir, "redis-server.exe"), []byte("dummy"), 0o644)

	v1, err := instSvc.ImportLocalInstance(ImportLocalRequest{DirPath: r1Dir, PreferredEngine: "redis", Name: "Redis A", Port: 16379})
	if err != nil {
		t.Fatal(err)
	}
	v2, err := instSvc.ImportLocalInstance(ImportLocalRequest{DirPath: r2Dir, PreferredEngine: "redis", Name: "Redis B", Port: 16380})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := grpSvc.SaveGroup(SaveGroupRequest{
		Name:          "电商测试组",
		Description:   "A + B 组合",
		InstanceIDs:   []string{v1.ID, v2.ID},
		StopConflicts: true,
	})
	if err != nil {
		t.Fatalf("SaveGroup failed: %v", err)
	}
	if saved.TotalCount != 2 || !saved.StopConflicts {
		t.Fatalf("unexpected group view: %+v", saved)
	}

	reloaded, err := config.NewGroupsStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.List()) != 1 {
		t.Fatalf("expected 1 persisted group, got %d", len(reloaded.List()))
	}

	if err := grpSvc.DeleteGroup(saved.ID); err != nil {
		t.Fatalf("DeleteGroup failed: %v", err)
	}
	if len(grpSvc.ListGroups()) != 0 {
		t.Fatal("expected 0 groups after delete")
	}
}
