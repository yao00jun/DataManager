package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeAndResolvePath(t *testing.T) {
	appRoot := `E:\Portable\DataManager`

	cases := []struct {
		name         string
		target       string
		wantStored   string
		wantResolved string
		wantPortable bool
	}{
		{
			name:         "inside appRoot relative",
			target:       `services\mysql-8.4.3`,
			wantStored:   `services\mysql-8.4.3`,
			wantResolved: `E:\Portable\DataManager\services\mysql-8.4.3`,
			wantPortable: true,
		},
		{
			name:         "inside appRoot absolute mixed case",
			target:       `e:\portable\DataManager\services\Redis 7.4`,
			wantStored:   `services\Redis 7.4`,
			wantResolved: `E:\Portable\DataManager\services\Redis 7.4`,
			wantPortable: true,
		},
		{
			name:         "outside appRoot other drive",
			target:       `D:\自定义数据库\mysql-8.0`,
			wantStored:   `D:\自定义数据库\mysql-8.0`,
			wantResolved: `D:\自定义数据库\mysql-8.0`,
			wantPortable: false,
		},
		{
			name:         "prefix trap sibling folder",
			target:       `E:\Portable\DataManagerBackup\mysql`,
			wantStored:   `E:\Portable\DataManagerBackup\mysql`,
			wantResolved: `E:\Portable\DataManagerBackup\mysql`,
			wantPortable: false,
		},
		{
			name:         "equal to appRoot",
			target:       `e:\portable\datamanager`,
			wantStored:   `.`,
			wantResolved: `E:\Portable\DataManager`,
			wantPortable: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored, err := NormalizeStoragePath(appRoot, tc.target)
			if err != nil {
				t.Fatalf("NormalizeStoragePath error: %v", err)
			}
			if stored != tc.wantStored {
				t.Fatalf("got stored=%q, want %q", stored, tc.wantStored)
			}
			if IsPortableRelative(stored) != tc.wantPortable {
				t.Fatalf("got portable=%v, want %v", IsPortableRelative(stored), tc.wantPortable)
			}
			resolved := ResolvePath(appRoot, stored)
			if resolved != tc.wantResolved {
				t.Fatalf("got resolved=%q, want %q", resolved, tc.wantResolved)
			}
		})
	}
}

func TestPortableMigrationAfterMovingAppRoot(t *testing.T) {
	oldRoot := `D:\OldDrive\DataManager`
	newRoot := `F:\USB\DataManager`

	stored, err := NormalizeStoragePath(oldRoot, `D:\OldDrive\DataManager\services\redis-7`)
	if err != nil {
		t.Fatalf("NormalizeStoragePath failed: %v", err)
	}
	if stored != `services\redis-7` {
		t.Fatalf("expected relative path, got %q", stored)
	}

	migrated := ResolvePath(newRoot, stored)
	want := filepath.Join(newRoot, "services", "redis-7")
	if migrated != want {
		t.Fatalf("got migrated=%q, want %q", migrated, want)
	}
}

func TestSettingsAndInstancesAtomicRoundTrip(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := AppPaths{
		AppRoot:            tmpRoot,
		DataDir:            filepath.Join(tmpRoot, "data"),
		DownloadsDir:       filepath.Join(tmpRoot, "downloads"),
		DefaultServicesDir: filepath.Join(tmpRoot, "services"),
	}

	settingsStore, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatalf("NewSettingsStore failed: %v", err)
	}

	s := settingsStore.Get()
	if s.DefaultInstallDir != "services" {
		t.Fatalf("unexpected defaultInstallDir: %q", s.DefaultInstallDir)
	}

	s.DefaultInstallDir = `D:\CustomServices`
	s.CloseBehavior = "minimize_tray"
	saved, err := settingsStore.Save(s)
	if err != nil {
		t.Fatalf("Save settings failed: %v", err)
	}
	if saved.DefaultInstallDir != `D:\CustomServices` {
		t.Fatalf("expected custom path preserved, got %q", saved.DefaultInstallDir)
	}

	// Reload from disk to confirm persistence.
	reloadedStore, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatalf("reload SettingsStore failed: %v", err)
	}
	if reloadedStore.Get().CloseBehavior != "minimize_tray" {
		t.Fatalf("expected minimize_tray persisted")
	}

	instStore, err := NewInstancesStore(paths)
	if err != nil {
		t.Fatalf("NewInstancesStore failed: %v", err)
	}
	added, err := instStore.Add(ServiceInstance{
		ID:          "inst_1",
		Name:        "MySQL Test",
		Engine:      "mysql",
		Version:     "8.4.3",
		Source:      "imported",
		InstallPath: filepath.Join(tmpRoot, "services", "mysql-8.4.3"),
		DataPath:    `E:\CustomData\mysql`,
		ConfigPath:  filepath.Join(tmpRoot, "services", "mysql-8.4.3", "my.ini"),
		LogPath:     filepath.Join(tmpRoot, "services", "mysql-8.4.3", "logs", "error.log"),
		Port:        3306,
		BindAddress: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Add instance failed: %v", err)
	}
	if added.InstallPath != filepath.Join("services", "mysql-8.4.3") {
		t.Fatalf("expected relative installPath, got %q", added.InstallPath)
	}
	if added.DataPath != `E:\CustomData\mysql` {
		t.Fatalf("expected absolute custom DataPath, got %q", added.DataPath)
	}
}

func TestValidatePathWarnings(t *testing.T) {
	tmpRoot := t.TempDir()
	chineseSpacePath := filepath.Join(tmpRoot, "测试 目录")
	val := ValidatePath(tmpRoot, chineseSpacePath)
	if !val.Writable {
		t.Fatalf("expected writable temp dir, got error: %s", val.Error)
	}
	if !val.HasSpaces || !val.HasNonASCII {
		t.Fatalf("expected HasSpaces and HasNonASCII true, got spaces=%v nonASCII=%v", val.HasSpaces, val.HasNonASCII)
	}
	if len(val.Warnings) < 2 {
		t.Fatalf("expected warnings for space and chinese path, got %v", val.Warnings)
	}
}

func TestSettingsThemeSanitizeAndMigration(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := AppPaths{
		AppRoot:            tmpRoot,
		DataDir:            filepath.Join(tmpRoot, "data"),
		DownloadsDir:       filepath.Join(tmpRoot, "downloads"),
		DefaultServicesDir: filepath.Join(tmpRoot, "services"),
	}

	legacyJSON := `{"schemaVersion":1,"defaultInstallDir":"services","closeBehavior":"ask","theme":"light"}`
	if err := EnsureDir(paths.DataDir); err != nil {
		t.Fatalf("EnsureDir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(paths.DataDir, "settings.json"), []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	store, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatalf("NewSettingsStore failed: %v", err)
	}
	got := store.Get()
	if got.Theme != "fluent-light" {
		t.Fatalf("expected legacy light migrated to fluent-light, got %q", got.Theme)
	}
	if got.ThemeRadius != "islands" || got.ThemeDensity != "comfortable" {
		t.Fatalf("expected default radius/density populated, got %q / %q", got.ThemeRadius, got.ThemeDensity)
	}

	got.Theme = "tokyo-night"
	got.ThemeAccent = "#7aa2f7"
	got.ThemeRadius = "soft"
	got.ThemeDensity = "compact"
	saved, err := store.Save(got)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if saved.Theme != "tokyo-night" || saved.ThemeAccent != "#7AA2F7" || saved.ThemeRadius != "soft" || saved.ThemeDensity != "compact" {
		t.Fatalf("unexpected saved theme config: %+v", saved)
	}

	got.Theme = "unknown-skin"
	got.ThemeAccent = "not-a-color"
	got.ThemeRadius = "invalid"
	got.ThemeDensity = "invalid"
	sanitized, err := store.Save(got)
	if err != nil {
		t.Fatalf("Save invalid fallback failed: %v", err)
	}
	if sanitized.Theme != "fluent-dark" || sanitized.ThemeAccent != "" || sanitized.ThemeRadius != "islands" || sanitized.ThemeDensity != "comfortable" {
		t.Fatalf("unexpected fallback sanitization: %+v", sanitized)
	}

	got.Theme = "fluent-light"
	savedFluent, err := store.Save(got)
	if err != nil {
		t.Fatalf("Save fluent-light failed: %v", err)
	}
	if savedFluent.Theme != "fluent-light" {
		t.Fatalf("expected fluent-light preserved, got %q", savedFluent.Theme)
	}
}
