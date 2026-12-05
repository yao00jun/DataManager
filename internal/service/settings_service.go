package service

import (
	"datamanager/internal/config"
)

// SettingsView enriches persisted settings with resolved absolute paths and validation hints.
type SettingsView struct {
	config.Settings
	ResolvedDefaultInstallDir string                `json:"resolvedDefaultInstallDir"`
	IsDefaultInstallPortable  bool                  `json:"isDefaultInstallPortable"`
	ResolvedDefaultBackupDir  string                `json:"resolvedDefaultBackupDir"`
	PathValidation            config.PathValidation `json:"pathValidation"`
}

// SettingsService exposes global portable preferences to the frontend.
type SettingsService struct {
	paths config.AppPaths
	store *config.SettingsStore
}

// NewSettingsService creates a SettingsService backed by SettingsStore.
func NewSettingsService(paths config.AppPaths, store *config.SettingsStore) *SettingsService {
	return &SettingsService{
		paths: paths,
		store: store,
	}
}

// GetSettings returns current persisted settings along with resolved path metadata.
func (s *SettingsService) GetSettings() SettingsView {
	return s.toView(s.store.Get())
}

// SaveSettings validates and atomically persists updated global settings.
func (s *SettingsService) SaveSettings(next config.Settings) (SettingsView, error) {
	saved, err := s.store.Save(next)
	if err != nil {
		return s.toView(s.store.Get()), err
	}
	return s.toView(saved), nil
}

// ResetSettings restores default portable preferences.
func (s *SettingsService) ResetSettings() (SettingsView, error) {
	saved, err := s.store.Reset()
	if err != nil {
		return s.toView(s.store.Get()), err
	}
	return s.toView(saved), nil
}

// ValidateDirectory validates writability, disk space, and character risks for a directory path.
func (s *SettingsService) ValidateDirectory(rawPath string) config.PathValidation {
	return config.ValidatePath(s.paths.AppRoot, rawPath)
}

func (s *SettingsService) toView(st config.Settings) SettingsView {
	resolved := config.ResolvePath(s.paths.AppRoot, st.DefaultInstallDir)
	resolvedBackup := config.ResolvePath(s.paths.AppRoot, st.DefaultBackupDir)
	return SettingsView{
		Settings:                  st,
		ResolvedDefaultInstallDir: resolved,
		IsDefaultInstallPortable:  config.IsPortableRelative(st.DefaultInstallDir),
		ResolvedDefaultBackupDir:  resolvedBackup,
		PathValidation:            config.ValidatePath(s.paths.AppRoot, resolved),
	}
}
