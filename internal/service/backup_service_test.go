package service

import (
	"os"
	"path/filepath"
	"testing"

	"datamanager/internal/config"
	"datamanager/internal/process"
)

func TestBackupServiceListAndDeleteGuard(t *testing.T) {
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
	procMgr := process.NewProcessManager(process.NewLogHub(nil), nil, nil)
	backupSvc := NewBackupService(paths, instStore, settingsStore, procMgr)

	mysql8Inst := config.ServiceInstance{ID: "m8", Name: "MySQL 8.4", Engine: "mysql", Version: "8.4.13.1", Port: 3306}
	mysql5Inst := config.ServiceInstance{ID: "m5", Name: "MySQL 5.7", Engine: "mysql", Version: "5.7.44", Port: 3306}
	redisInst := config.ServiceInstance{ID: "r7", Name: "Redis 7.4", Engine: "redis", Version: "7.4.7", Port: 6379}
	for _, item := range []config.ServiceInstance{mysql8Inst, mysql5Inst, redisInst} {
		if _, addErr := instStore.Add(item); addErr != nil {
			t.Fatal(addErr)
		}
	}

	defDir := backupSvc.DefaultBackupDir()
	if defDir != filepath.Join(tmpRoot, "backups") {
		t.Fatalf("unexpected default backup dir: %q", defDir)
	}
	mysql8Dir := filepath.Join(defDir, "mysql-8.4.13.1")
	mysql5Dir := filepath.Join(defDir, "mysql-5.7.44")
	redisDir := filepath.Join(defDir, "redis-7.4.7")
	for _, dir := range []string{mysql8Dir, mysql5Dir, redisDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	m8File := filepath.Join(mysql8Dir, "mysql_8.4.13.1_3306_demo.sql.gz")
	m5File := filepath.Join(mysql5Dir, "mysql_5.7.44_3306_legacy.sql")
	rdbFile := filepath.Join(redisDir, "redis_7.4.7_6379_snap.rdb")
	otherFile := filepath.Join(defDir, "notes.txt")
	for _, f := range []string{m8File, m5File, rdbFile, otherFile} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	allList, err := backupSvc.ListBackups("", "")
	if err != nil {
		t.Fatalf("ListBackups(all) failed: %v", err)
	}
	if len(allList) != 3 {
		t.Fatalf("expected 3 backup files across subdirs (ignoring notes.txt), got %d", len(allList))
	}

	m8List, err := backupSvc.ListBackups("", "m8")
	if err != nil {
		t.Fatalf("ListBackups(m8) failed: %v", err)
	}
	if len(m8List) != 1 || m8List[0].FileName != "mysql_8.4.13.1_3306_demo.sql.gz" {
		t.Fatalf("expected only MySQL 8.4 backup for m8, got %+v", m8List)
	}

	m5List, err := backupSvc.ListBackups("", "m5")
	if err != nil {
		t.Fatalf("ListBackups(m5) failed: %v", err)
	}
	if len(m5List) != 1 || m5List[0].FileName != "mysql_5.7.44_3306_legacy.sql" {
		t.Fatalf("expected only MySQL 5.7 backup for m5, got %+v", m5List)
	}

	redisList, err := backupSvc.ListBackups("", "r7")
	if err != nil {
		t.Fatalf("ListBackups(r7) failed: %v", err)
	}
	if len(redisList) != 1 || redisList[0].Kind != "rdb" {
		t.Fatalf("expected only 1 rdb file for r7, got %+v", redisList)
	}

	// Guard must refuse deleting non-backup extensions.
	if err := backupSvc.DeleteBackupFile(otherFile); err == nil {
		t.Fatal("expected DeleteBackupFile to reject .txt file")
	}
	// Guard must refuse deleting backup-like files outside managed backup roots.
	outsideZip := filepath.Join(t.TempDir(), "outside.zip")
	if err := os.WriteFile(outsideZip, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := backupSvc.DeleteBackupFile(outsideZip); err == nil {
		t.Fatal("expected DeleteBackupFile to reject file outside backup directory")
	}
	if err := backupSvc.DeleteBackupFile(m5File); err != nil {
		t.Fatalf("DeleteBackupFile failed on .sql: %v", err)
	}
}
