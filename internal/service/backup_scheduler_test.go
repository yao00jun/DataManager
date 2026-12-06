package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"datamanager/internal/config"
)

func TestBackupPolicyStoreAndPruneRetention(t *testing.T) {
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
	policyStore, err := config.NewBackupPoliciesStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	minioData := filepath.Join(tmpRoot, "services", "minio", "data")
	if err := os.MkdirAll(filepath.Join(minioData, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(minioData, "assets", "logo.txt"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	inst, err := instStore.Add(config.ServiceInstance{
		ID:          "inst_minio_1",
		Name:        "MinIO Local",
		Engine:      "minio",
		Version:     "2025.9.7",
		InstallPath: filepath.Join(tmpRoot, "services", "minio"),
		DataPath:    minioData,
		ConfigPath:  filepath.Join(tmpRoot, "services", "minio", "minio.env"),
		LogPath:     filepath.Join(tmpRoot, "services", "minio", "minio.log"),
		Port:        9000,
	})
	if err != nil {
		t.Fatal(err)
	}

	backupSvc := NewBackupService(paths, instStore, settingsStore, nil)
	AttachPolicyStore(backupSvc, policyStore)

	pol, err := backupSvc.SaveBackupPolicy(config.BackupPolicy{
		InstanceID:    inst.ID,
		Enabled:       true,
		IntervalHours: 6,
		BackupOnStop:  true,
		MaxKeep:       2,
	})
	if err != nil {
		t.Fatalf("SaveBackupPolicy: %v", err)
	}
	if !pol.Enabled || pol.MaxKeep != 2 {
		t.Fatalf("unexpected saved policy: %+v", pol)
	}

	outDir := backupSvc.EffectiveBackupDir("", inst.ID)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Seed 2 older dummy archives with earlier modtimes, then run one real zip backup
	f1 := filepath.Join(outDir, "minio_1.zip")
	f2 := filepath.Join(outDir, "minio_2.zip")
	if err := os.WriteFile(f1, []byte("old1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("old2"), 0o644); err != nil {
		t.Fatal(err)
	}
	t1 := time.Now().Add(-3 * time.Hour)
	t2 := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(f1, t1, t1)
	_ = os.Chtimes(f2, t2, t2)

	rec, err := backupSvc.RunBackupNow(inst.ID, "")
	if err != nil {
		t.Fatalf("RunBackupNow: %v", err)
	}
	if rec.Kind != "zip" || rec.SizeBytes <= 0 {
		t.Fatalf("unexpected zip backup record: %+v", rec)
	}

	remaining, err := backupSvc.ListBackups("", inst.ID)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	if len(remaining) != 2 {
		t.Fatalf("expected retention pruned to 2 files, got %d (%+v)", len(remaining), remaining)
	}
	if _, err := os.Stat(f1); !os.IsNotExist(err) {
		t.Fatalf("expected oldest backup f1 to be pruned")
	}

	// Mutate MinIO data and restore from latest zip
	_ = os.WriteFile(filepath.Join(minioData, "assets", "logo.txt"), []byte("corrupted"), 0o644)
	if err := backupSvc.RestoreDataZip(inst.ID, rec.FilePath); err != nil {
		t.Fatalf("RestoreDataZip: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(minioData, "assets", "logo.txt"))
	if err != nil || string(got) != "v1" {
		t.Fatalf("expected restored MinIO data v1, got %q (err=%v)", string(got), err)
	}
}
