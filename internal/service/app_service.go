package service

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"datamanager/internal/config"
	"datamanager/internal/winutil"
)

// AppInfo describes runtime metadata exposed to the frontend dashboard.
type AppInfo struct {
	AppName            string `json:"appName"`
	Version            string `json:"version"`
	AppRoot            string `json:"appRoot"`
	ExecutablePath     string `json:"executablePath"`
	DataDir            string `json:"dataDir"`
	DefaultServicesDir string `json:"defaultServicesDir"`
	GoVersion          string `json:"goVersion"`
	OS                 string `json:"os"`
	Arch               string `json:"arch"`
	IsDevMode          bool   `json:"isDevMode"`
}

// AppService exposes core application metadata, native dialogs, and window actions to the frontend.
type AppService struct {
	version    string
	paths      config.AppPaths
	controller *AppController
}

// NewAppService creates an AppService bound to the shared AppController.
func NewAppService(version string, controller *AppController) *AppService {
	return &AppService{
		version:    version,
		paths:      config.ResolveAppPaths(),
		controller: controller,
	}
}

// GetAppInfo returns portable paths and runtime environment metadata.
func (s *AppService) GetAppInfo() AppInfo {
	return AppInfo{
		AppName:            "DataManager",
		Version:            s.version,
		AppRoot:            s.paths.AppRoot,
		ExecutablePath:     s.paths.ExecutablePath,
		DataDir:            s.paths.DataDir,
		DefaultServicesDir: s.paths.DefaultServicesDir,
		GoVersion:          runtime.Version(),
		OS:                 runtime.GOOS,
		Arch:               runtime.GOARCH,
		IsDevMode:          s.paths.IsDevMode,
	}
}

// SelectDirectory opens the native OS directory picker dialog.
func (s *AppService) SelectDirectory(title string, defaultDir string) (string, error) {
	if s.controller == nil || s.controller.app == nil {
		return "", fmt.Errorf("application runtime not ready")
	}

	if title == "" {
		title = "选择目录"
	}

	dialog := s.controller.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true)

	if s.controller.mainWindow != nil {
		dialog.AttachToWindow(s.controller.mainWindow)
	}

	if defaultDir != "" {
		cleaned := filepath.Clean(defaultDir)
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			dialog.SetDirectory(cleaned)
		}
	}

	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return selected, nil
}

// SelectBackupFile opens the native OS file picker for .sql or .sql.gz files.
func (s *AppService) SelectBackupFile(title string, defaultDir string) (string, error) {
	if s.controller == nil || s.controller.app == nil {
		return "", fmt.Errorf("application runtime not ready")
	}
	if title == "" {
		title = "选择要导入的 SQL 备份文件"
	}

	dialog := s.controller.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("SQL 备份文件 (*.sql, *.sql.gz)", "*.sql;*.gz").
		AddFilter("全部文件 (*.*)", "*.*")

	if s.controller.mainWindow != nil {
		dialog.AttachToWindow(s.controller.mainWindow)
	}
	if defaultDir != "" {
		cleaned := filepath.Clean(defaultDir)
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			dialog.SetDirectory(cleaned)
		}
	}
	return dialog.PromptForSingleSelection()
}

// SelectExecutableFile opens a native OS file picker for choosing external .exe tools.
func (s *AppService) SelectExecutableFile(title string, defaultDir string) (string, error) {
	if s.controller == nil || s.controller.app == nil {
		return "", fmt.Errorf("application runtime not ready")
	}
	if title == "" {
		title = "选择客户端程序 (.exe)"
	}

	dialog := s.controller.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("可执行程序 (*.exe)", "*.exe").
		AddFilter("全部文件 (*.*)", "*.*")

	if s.controller.mainWindow != nil {
		dialog.AttachToWindow(s.controller.mainWindow)
	}
	if defaultDir != "" {
		cleaned := filepath.Clean(defaultDir)
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			dialog.SetDirectory(cleaned)
		}
	}
	return dialog.PromptForSingleSelection()
}

// OpenDirectory opens the given directory in Windows File Explorer.
func (s *AppService) OpenDirectory(dirPath string) error {
	if dirPath == "" {
		dirPath = s.paths.AppRoot
	}
	cleaned := filepath.Clean(dirPath)
	if _, err := os.Stat(cleaned); err != nil {
		return fmt.Errorf("目录不存在: %s", cleaned)
	}

	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", cleaned).Start()
	}
	return fmt.Errorf("unsupported OS: %s", runtime.GOOS)
}

// HideToTray hides the primary window into the Windows system tray.
func (s *AppService) HideToTray() {
	if s.controller != nil {
		s.controller.HideToTray()
	}
}

// QuitApp triggers a clean exit of the application.
func (s *AppService) QuitApp() {
	if s.controller != nil {
		s.controller.Quit()
	}
}

// CheckEnvironment inspects VC++ runtime DLLs and WebView2 availability on Windows.
func (s *AppService) CheckEnvironment() winutil.EnvCheckResult {
	return winutil.CheckEnvironment()
}

// DetectJavaJDKs scans local Windows JDK/JRE installations merged with Settings.JavaHome.
func (s *AppService) DetectJavaJDKs(configuredJavaHome string) []winutil.JDKInfo {
	return winutil.DetectJDKs(configuredJavaHome)
}

// OpenExternalURL opens a trusted http/https URL in the default Windows browser.
func (s *AppService) OpenExternalURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("无效的 URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("仅允许在浏览器中打开 http/https 链接")
	}
	if s.controller != nil && s.controller.app != nil {
		return s.controller.app.Browser.OpenURL(parsed.String())
	}
	return fmt.Errorf("application runtime not ready")
}
