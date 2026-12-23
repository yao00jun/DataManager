package config

import (
	"os"
	"path/filepath"
	"strings"
)

// AppPaths holds the resolved runtime root and standard subdirectories for DataManager.
type AppPaths struct {
	AppRoot            string
	ExecutablePath     string
	DataDir            string
	DownloadsDir       string
	DefaultServicesDir string
	IsDevMode          bool
}

// ResolveAppPaths locates AppRoot safely for both portable binary runs and `wails3 dev` runs.
func ResolveAppPaths() AppPaths {
	exePath, err := os.Executable()
	if err != nil {
		exePath = ""
	}
	if exePath != "" {
		if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
			exePath = resolved
		}
		exePath = filepath.Clean(exePath)
	}

	appRoot := ""
	isDev := false

	if exePath != "" {
		exeDir := filepath.Dir(exePath)
		tempDir := filepath.Clean(os.TempDir())
		// Detect `go run` (temp dir) or `wails3 dev` (running from <repo>/bin/datamanager.exe).
		lowerExeDir := strings.ToLower(exeDir)
		lowerTempDir := strings.ToLower(tempDir)
		if lowerExeDir == lowerTempDir || strings.HasPrefix(lowerExeDir, lowerTempDir+string(os.PathSeparator)) {
			isDev = true
		} else if strings.EqualFold(filepath.Base(exeDir), "bin") {
			parent := filepath.Dir(exeDir)
			if _, statErr := os.Stat(filepath.Join(parent, "go.mod")); statErr == nil {
				isDev = true
				appRoot = parent
			}
		}
		if appRoot == "" && !isDev {
			appRoot = exeDir
		}
	}

	if appRoot == "" {
		if cwd, cwdErr := os.Getwd(); cwdErr == nil {
			appRoot = filepath.Clean(cwd)
		}
	}

	return AppPaths{
		AppRoot:            appRoot,
		ExecutablePath:     exePath,
		DataDir:            filepath.Join(appRoot, "data"),
		DownloadsDir:       filepath.Join(appRoot, "downloads"),
		DefaultServicesDir: filepath.Join(appRoot, "services"),
		IsDevMode:          isDev,
	}
}
