package config

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const CurrentSettingsSchemaVersion = 1

// ProxyConfig configures outbound HTTP downloads.
type ProxyConfig struct {
	Mode      string `json:"mode"`      // "system" | "direct" | "custom"
	CustomURL string `json:"customUrl"` // e.g. "http://127.0.0.1:7890"
}

// Settings represents persisted global preferences stored in data/settings.json.
type Settings struct {
	SchemaVersion            int               `json:"schemaVersion"`
	DefaultInstallDir        string            `json:"defaultInstallDir"`
	DefaultBackupDir         string            `json:"defaultBackupDir"`
	CloseBehavior            string            `json:"closeBehavior"` // "ask" | "minimize_tray" | "stop_and_quit"
	Theme                    string            `json:"theme"`         // "auto" | "fluent-dark" | "fluent-light" | "islands-dark" | "islands-light" | "islands-darcula" | "tokyo-night" | "catppuccin-mocha" | "catppuccin-latte" | "nord" | "emerald-dark"
	ThemeAccent              string            `json:"themeAccent"`   // optional "#RRGGBB", empty = preset default
	ThemeRadius              string            `json:"themeRadius"`   // "sharp" | "islands" | "soft"
	ThemeDensity             string            `json:"themeDensity"`  // "compact" | "comfortable"
	ExternalClients          map[string]string `json:"externalClients,omitempty"`
	JavaHome                 string            `json:"javaHome,omitempty"`
	Proxy                    ProxyConfig       `json:"proxy"`
	CatalogSourceURL         string            `json:"catalogSourceUrl"`
	AutoCheckPortBeforeStart bool              `json:"autoCheckPortBeforeStart"`
}

// DefaultSettings returns portable defaults matching SPEC.md.
func DefaultSettings() Settings {
	return Settings{
		SchemaVersion:     CurrentSettingsSchemaVersion,
		DefaultInstallDir: "services",
		DefaultBackupDir:  "backups",
		CloseBehavior:     "ask",
		Theme:             "fluent-dark",
		ThemeAccent:       "",
		ThemeRadius:       "islands",
		ThemeDensity:      "comfortable",
		Proxy: ProxyConfig{
			Mode:      "system",
			CustomURL: "",
		},
		CatalogSourceURL:         "",
		AutoCheckPortBeforeStart: true,
	}
}

// SettingsStore manages thread-safe loading and atomic persistence of settings.json.
type SettingsStore struct {
	mu       sync.RWMutex
	paths    AppPaths
	filePath string
	current  Settings
}

// NewSettingsStore initializes a SettingsStore and loads or creates data/settings.json.
func NewSettingsStore(paths AppPaths) (*SettingsStore, error) {
	store := &SettingsStore{
		paths:    paths,
		filePath: filepath.Join(paths.DataDir, "settings.json"),
		current:  DefaultSettings(),
	}
	if err := store.loadOrInit(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *SettingsStore) loadOrInit() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := EnsureDir(s.paths.DataDir); err != nil {
		return err
	}

	var loaded Settings
	err := ReadJSONFile(s.filePath, &loaded)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.current = DefaultSettings()
			return WriteJSONAtomic(s.filePath, s.current)
		}
		return err
	}

	s.current = sanitizeSettings(s.paths.AppRoot, loaded)
	return nil
}

func cloneSettings(in Settings) Settings {
	out := in
	if in.ExternalClients != nil {
		out.ExternalClients = maps.Clone(in.ExternalClients)
	}
	return out
}

// Get returns a copy of current settings.
func (s *SettingsStore) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSettings(s.current)
}

// ResolvedDefaultInstallDir returns the absolute path of DefaultInstallDir.
func (s *SettingsStore) ResolvedDefaultInstallDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return ResolvePath(s.paths.AppRoot, s.current.DefaultInstallDir)
}

// Save validates, normalizes, and atomically persists settings.
func (s *SettingsStore) Save(next Settings) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sanitized := sanitizeSettings(s.paths.AppRoot, next)
	if err := WriteJSONAtomic(s.filePath, sanitized); err != nil {
		return s.current, err
	}
	s.current = sanitized
	return cloneSettings(s.current), nil
}

// Reset restores default settings and writes them atomically.
func (s *SettingsStore) Reset() (Settings, error) {
	return s.Save(DefaultSettings())
}

func sanitizeSettings(appRoot string, in Settings) Settings {
	def := DefaultSettings()
	out := in
	out.SchemaVersion = CurrentSettingsSchemaVersion

	if out.DefaultInstallDir == "" {
		out.DefaultInstallDir = def.DefaultInstallDir
	} else if norm, err := NormalizeStoragePath(appRoot, out.DefaultInstallDir); err == nil && norm != "" {
		out.DefaultInstallDir = norm
	}

	if out.DefaultBackupDir == "" {
		out.DefaultBackupDir = def.DefaultBackupDir
	} else if norm, err := NormalizeStoragePath(appRoot, out.DefaultBackupDir); err == nil && norm != "" {
		out.DefaultBackupDir = norm
	}

	switch out.CloseBehavior {
	case "ask", "minimize_tray", "stop_and_quit":
	default:
		out.CloseBehavior = def.CloseBehavior
	}

	switch out.Theme {
	case "auto", "fluent-dark", "fluent-light", "islands-dark", "islands-light", "islands-darcula",
		"tokyo-night", "catppuccin-mocha", "catppuccin-latte", "nord", "emerald-dark":
	case "dark":
		out.Theme = "fluent-dark"
	case "light":
		out.Theme = "fluent-light"
	default:
		out.Theme = def.Theme
	}

	out.ThemeAccent = sanitizeHexColor(out.ThemeAccent)

	switch out.ThemeRadius {
	case "sharp", "islands", "soft":
	default:
		out.ThemeRadius = def.ThemeRadius
	}

	switch out.ThemeDensity {
	case "compact", "comfortable":
	default:
		out.ThemeDensity = def.ThemeDensity
	}

	switch out.Proxy.Mode {
	case "system", "direct", "custom":
	default:
		out.Proxy.Mode = def.Proxy.Mode
	}

	out.JavaHome = strings.TrimSpace(out.JavaHome)

	if out.ExternalClients != nil {
		cleaned := make(map[string]string, len(out.ExternalClients))
		for k, v := range out.ExternalClients {
			kk := strings.TrimSpace(k)
			vv := strings.TrimSpace(v)
			if kk != "" && vv != "" {
				cleaned[kk] = vv
			}
		}
		out.ExternalClients = cleaned
	}

	return out
}

func sanitizeHexColor(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return ""
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return ""
		}
	}
	return strings.ToUpper(s)
}
