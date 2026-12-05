package service

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"datamanager/internal/catalog"
	"datamanager/internal/config"
	"datamanager/internal/downloader"
)

func TestCatalogServiceInstallToCustomPath(t *testing.T) {
	// Build an in-memory mock Redis zip with a top-level wrapper folder.
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	f, err := zw.Create("Redis-7.4.7-Windows-x64-msys2/redis-server.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("mock-redis-exe")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := zipBuf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", string(rune(len(zipBytes))))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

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
	// Use direct proxy in test so local httptest.Server isn't sent to an external proxy.
	s := settingsStore.Get()
	s.Proxy.Mode = "direct"
	if _, err := settingsStore.Save(s); err != nil {
		t.Fatal(err)
	}

	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	catItems := []catalog.Item{
		{
			ID:          "redis-7.4.7-test",
			Engine:      "redis",
			Version:     "7.4.7",
			DisplayName: "Redis 7.4.7 Test",
			SizeBytes:   int64(len(zipBytes)),
			URLs:        []string{srv.URL + "/redis.zip"},
			DefaultPort: 6379,
			StripTopDir: true,
		},
	}
	catJSON, _ := json.Marshal(catItems)
	catStore, err := catalog.NewStore(paths, catJSON)
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	lastStage := ""
	catSvc := NewCatalogService(paths, catStore, settingsStore, instStore, nil, func(ev downloader.ProgressEvent) {
		mu.Lock()
		lastStage = ev.Stage
		mu.Unlock()
	})

	sug, err := catSvc.SuggestInstallPaths("redis-7.4.7-test")
	if err != nil {
		t.Fatalf("SuggestInstallPaths failed: %v", err)
	}
	if sug.DefaultPort != 6379 {
		t.Fatalf("expected port 6379, got %d", sug.DefaultPort)
	}

	customInstallDir := filepath.Join(t.TempDir(), "MyCustomRedis")
	customDataDir := filepath.Join(t.TempDir(), "SeparatedRedisData")
	taskID, err := catSvc.StartInstall(InstallPackageRequest{
		CatalogID:     "redis-7.4.7-test",
		Name:          "自定义目录 Redis",
		InstallDir:    customInstallDir,
		CustomDataDir: customDataDir,
		Port:          6388,
		BindAddress:   "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("StartInstall failed: %v", err)
	}
	if taskID == "" {
		t.Fatal("expected non-empty taskID")
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		st := lastStage
		mu.Unlock()
		if st == "completed" {
			break
		}
		if st == "failed" {
			t.Fatalf("install task failed: %+v", catSvc.ListTasks())
		}
		time.Sleep(50 * time.Millisecond)
	}

	if _, err := os.Stat(filepath.Join(customInstallDir, "redis-server.exe")); err != nil {
		t.Fatalf("expected stripped redis-server.exe in custom dir: %v", err)
	}
	list := instStore.List()
	if len(list) != 1 {
		t.Fatalf("expected 1 registered instance, got %d", len(list))
	}
	if list[0].InstallPath != customInstallDir || list[0].DataPath != customDataDir || list[0].Port != 6388 {
		t.Fatalf("unexpected registered instance paths: %+v", list[0])
	}
}
