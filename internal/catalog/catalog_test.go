package catalog

import (
	"path/filepath"
	"testing"

	"datamanager/internal/config"
)

func TestStoreMergesNewlyAddedBuiltinItems(t *testing.T) {
	tmp := t.TempDir()
	paths := config.AppPaths{
		AppRoot: tmp,
		DataDir: filepath.Join(tmp, "data"),
	}

	oldCache := []Item{
		{ID: "mysql-8.4.13.1-winx64", Engine: "mysql", Version: "8.4.13.1"},
	}
	if err := config.WriteJSONAtomic(filepath.Join(paths.DataDir, "catalog_cache.json"), oldCache); err != nil {
		t.Fatal(err)
	}

	defaults := `[
		{"id":"mysql-8.4.13.1-winx64","engine":"mysql","version":"8.4.13.1"},
		{"id":"mysql-5.7.44-winx64","engine":"mysql","version":"5.7.44"}
	]`

	store, err := NewStore(paths, []byte(defaults))
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, ok := store.FindByID("mysql-5.7.44-winx64"); !ok {
		t.Fatal("expected newly added mysql-5.7.44-winx64 to be merged into catalog")
	}
}
