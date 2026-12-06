package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
	"datamanager/internal/service"
)

func TestCLIExecuteAndControlServerForwarding(t *testing.T) {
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
	groupStore, err := config.NewGroupsStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	inst, err := instStore.Add(config.ServiceInstance{
		ID:          "inst_cli_1",
		Name:        "DevRedis",
		Engine:      "redis",
		Version:     "7.4.7",
		InstallPath: filepath.Join(tmpRoot, "services", "redis"),
		DataPath:    filepath.Join(tmpRoot, "services", "redis", "data"),
		ConfigPath:  filepath.Join(tmpRoot, "services", "redis", "redis.conf"),
		LogPath:     filepath.Join(tmpRoot, "services", "redis", "redis.log"),
		Port:        16399,
		BindAddress: "127.0.0.1",
	})
	if err != nil {
		t.Fatal(err)
	}

	instSvc := service.NewInstanceService(paths, instStore, settingsStore, nil, nil)
	groupSvc := service.NewGroupService(groupStore, instStore, instSvc, nil, nil)
	backupSvc := service.NewBackupService(paths, instStore, settingsStore, nil)

	_, err = groupSvc.SaveGroup(service.SaveGroupRequest{
		Name:        "api-stack",
		InstanceIDs: []string{inst.ID},
		AutoStart:   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctrlSrv, err := StartControlServer(paths, ControlDeps{
		Instances: instSvc,
		Groups:    groupSvc,
		Backups:   backupSvc,
	})
	if err != nil {
		t.Fatalf("StartControlServer: %v", err)
	}
	defer ctrlSrv.Close()

	code, out, forwarded := tryForwardToRunningGUI(paths, []string{"status"})
	if !forwarded || code != 0 {
		t.Fatalf("expected status forwarded=true code=0, got forwarded=%v code=%d out=%s", forwarded, code, out)
	}
	if !strings.Contains(out, "DevRedis") || !strings.Contains(out, "api-stack") || !strings.Contains(out, "autoStart=true") {
		t.Fatalf("unexpected CLI status output:\n%s", out)
	}

	code, envOut, forwarded := tryForwardToRunningGUI(paths, []string{"env", "api-stack"})
	if !forwarded || code != 0 || !strings.Contains(envOut, "REDIS_URL=redis://127.0.0.1:16399/0") {
		t.Fatalf("unexpected forwarded env output: code=%d out=%s", code, envOut)
	}

	// Offline safety check for lifecycle commands
	offCode, offOut := ExecuteCommand([]string{"start", "DevRedis"}, ControlDeps{
		Instances: instSvc,
		Groups:    groupSvc,
		Backups:   backupSvc,
	}, false)
	if offCode == 0 || !strings.Contains(offOut, "未运行") {
		t.Fatalf("expected offline start blocked cleanly, got code=%d out=%s", offCode, offOut)
	}
}
