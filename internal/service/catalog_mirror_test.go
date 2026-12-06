package service

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"datamanager/internal/catalog"
	"datamanager/internal/config"
)

func TestProbeCatalogMirrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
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
	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	rawCatalog := []byte(`[{"id":"test-redis","engine":"redis","version":"7.4.7","displayName":"Redis 7.4","urls":["` + srv.URL + `"],"defaultPort":6379}]`)
	catStore, err := catalog.NewStore(paths, rawCatalog)
	if err != nil {
		t.Fatal(err)
	}

	catSvc := NewCatalogService(paths, catStore, settingsStore, instStore, nil, nil)
	res := catSvc.ProbeCatalogMirrors()
	if len(res) != 1 || !res[0].Reachable || res[0].StatusCode != 200 {
		t.Fatalf("expected reachable 200 mirror probe result, got %+v", res)
	}
}
