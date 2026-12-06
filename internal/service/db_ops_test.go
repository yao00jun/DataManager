package service

import (
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestGetConnectionSnippetsAndGroupEnv(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := config.AppPaths{
		AppRoot:            tmpRoot,
		DataDir:            filepath.Join(tmpRoot, "data"),
		DownloadsDir:       filepath.Join(tmpRoot, "downloads"),
		DefaultServicesDir: filepath.Join(tmpRoot, "services"),
	}

	settingsStore, err := config.NewSettingsStore(paths)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatalf("NewInstancesStore: %v", err)
	}
	groupStore, err := config.NewGroupsStore(paths)
	if err != nil {
		t.Fatalf("NewGroupsStore: %v", err)
	}

	mysqlInst, err := instStore.Add(config.ServiceInstance{
		ID:              "inst_mysql",
		Name:            "MySQL 8.4",
		Engine:          "mysql",
		Version:         "8.4.3",
		InstallPath:     filepath.Join(tmpRoot, "services", "mysql"),
		DataPath:        filepath.Join(tmpRoot, "services", "mysql", "data"),
		ConfigPath:      filepath.Join(tmpRoot, "services", "mysql", "my.ini"),
		LogPath:         filepath.Join(tmpRoot, "services", "mysql", "err.log"),
		Port:            3306,
		BindAddress:     "127.0.0.1",
		DefaultUser:     "root",
		DefaultPassword: "secret",
	})
	if err != nil {
		t.Fatalf("Add mysqlInst: %v", err)
	}

	redisInst, err := instStore.Add(config.ServiceInstance{
		ID:          "inst_redis",
		Name:        "Redis 7.4",
		Engine:      "redis",
		Version:     "7.4.7",
		InstallPath: filepath.Join(tmpRoot, "services", "redis"),
		DataPath:    filepath.Join(tmpRoot, "services", "redis", "data"),
		ConfigPath:  filepath.Join(tmpRoot, "services", "redis", "redis.conf"),
		LogPath:     filepath.Join(tmpRoot, "services", "redis", "redis.log"),
		Port:        6379,
		BindAddress: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Add redisInst: %v", err)
	}

	instSvc := NewInstanceService(paths, instStore, settingsStore, nil, nil)
	snip, err := instSvc.GetConnectionSnippets(mysqlInst.ID, "blog_db")
	if err != nil {
		t.Fatalf("GetConnectionSnippets: %v", err)
	}
	if !strings.Contains(snip.URI, "mysql://root:secret@127.0.0.1:3306/blog_db") {
		t.Fatalf("unexpected snippet URI: %s", snip.URI)
	}

	grpSvc := NewGroupService(groupStore, instStore, instSvc, nil, nil)
	grp, err := grpSvc.SaveGroup(SaveGroupRequest{
		Name:        "商城后端",
		InstanceIDs: []string{mysqlInst.ID, redisInst.ID},
	})
	if err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}

	envBlock, err := grpSvc.BuildGroupEnvSnippet(grp.ID)
	if err != nil {
		t.Fatalf("BuildGroupEnvSnippet: %v", err)
	}
	if !strings.Contains(envBlock, "DATABASE_URL=mysql://root:secret@127.0.0.1:3306/app_db") {
		t.Fatalf("missing DATABASE_URL in group env:\n%s", envBlock)
	}
	if !strings.Contains(envBlock, "REDIS_URL=redis://127.0.0.1:6379/0") {
		t.Fatalf("missing REDIS_URL in group env:\n%s", envBlock)
	}
}
