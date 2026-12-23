package winutil

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const VCRedistX64URL = "https://aka.ms/vs/17/release/vc_redist.x64.exe"

// EnvCheckResult summarizes Windows runtime dependencies for DataManager and MySQL.
type EnvCheckResult struct {
	SystemDir       string   `json:"systemDir"`
	VCRuntimeOK     bool     `json:"vcRuntimeOk"`
	MissingDLLs     []string `json:"missingDlls"`
	VCDownloadURL   string   `json:"vcDownloadUrl"`
	WebView2OK      bool     `json:"webView2Ok"`
	WebView2Version string   `json:"webView2Version"`
}

// CheckEnvironment inspects System32 VC++ x64 DLLs and WebView2 Runtime registry keys.
func CheckEnvironment() EnvCheckResult {
	sysDir, err := windows.GetSystemDirectory()
	if err != nil || sysDir == "" {
		sysDir = `C:\Windows\System32`
	}

	requiredDLLs := []string{
		"vcruntime140.dll",
		"vcruntime140_1.dll",
		"msvcp140.dll",
	}
	missing := make([]string, 0)
	for _, dll := range requiredDLLs {
		full := filepath.Join(sysDir, dll)
		ptr, ptrErr := windows.UTF16PtrFromString(full)
		if ptrErr != nil {
			missing = append(missing, dll)
			continue
		}
		if _, statErr := windows.GetFileAttributes(ptr); statErr != nil {
			missing = append(missing, dll)
		}
	}

	wvOK, wvVer := detectWebView2Version()
	return EnvCheckResult{
		SystemDir:       sysDir,
		VCRuntimeOK:     len(missing) == 0,
		MissingDLLs:     missing,
		VCDownloadURL:   VCRedistX64URL,
		WebView2OK:      wvOK,
		WebView2Version: wvVer,
	}
}

func detectWebView2Version() (bool, string) {
	const webview2GUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	candidates := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webview2GUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webview2GUID},
		{registry.CURRENT_USER, `Software\Microsoft\EdgeUpdate\Clients\` + webview2GUID},
	}

	for _, c := range candidates {
		k, err := registry.OpenKey(c.root, c.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		ver, _, valErr := k.GetStringValue("pv")
		_ = k.Close()
		if valErr == nil && strings.TrimSpace(ver) != "" && ver != "0.0.0.0" {
			return true, strings.TrimSpace(ver)
		}
	}
	return false, ""
}
