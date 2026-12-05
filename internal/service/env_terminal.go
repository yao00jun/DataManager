package service

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
)

// EnvTerminalInfo describes the resolved tool paths and ready-to-paste shell snippets for an instance or group.
type EnvTerminalInfo struct {
	Label             string   `json:"label"`
	WorkDir           string   `json:"workDir"`
	ToolDirs          []string `json:"toolDirs"`
	PowerShellSnippet string   `json:"powerShellSnippet"`
	CMDSnippet        string   `json:"cmdSnippet"`
}

func resolveInstanceToolDir(paths config.AppPaths, inst config.ServiceInstance) (string, error) {
	resolved := adapter.ResolveInstance(paths, inst)
	var candidate string
	switch strings.ToLower(strings.TrimSpace(inst.Engine)) {
	case "mysql", "mariadb", "postgresql":
		binDir := filepath.Join(resolved.ResolvedInstallPath, "bin")
		if dirExists(binDir) {
			candidate = binDir
		} else {
			candidate = resolved.ResolvedInstallPath
		}
	case "mongodb":
		binDir := filepath.Join(resolved.ResolvedInstallPath, "bin")
		if dirExists(binDir) {
			candidate = binDir
		} else {
			candidate = resolved.ResolvedInstallPath
		}
	case "redis", "minio":
		exeDir := filepath.Dir(resolved.ExePath)
		if resolved.ExePath != "" && dirExists(exeDir) {
			candidate = exeDir
		} else {
			candidate = resolved.ResolvedInstallPath
		}
	default:
		candidate = resolved.ResolvedInstallPath
	}
	if !dirExists(candidate) {
		return "", fmt.Errorf("实例工具目录不存在: %s", candidate)
	}
	return filepath.Clean(candidate), nil
}

func dedupeCleanDirs(dirs []string) []string {
	seen := make(map[string]bool, len(dirs))
	out := make([]string, 0, len(dirs))
	for _, raw := range dirs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		cleaned := filepath.Clean(trimmed)
		key := strings.ToLower(cleaned)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, cleaned)
	}
	return out
}

// prependPathEnv returns a copy of baseEnv with prependDirs prepended to PATH in order.
func prependPathEnv(baseEnv []string, prependDirs []string) []string {
	cleanDirs := dedupeCleanDirs(prependDirs)
	out := make([]string, 0, len(baseEnv)+1)
	if len(cleanDirs) == 0 {
		return append(out, baseEnv...)
	}

	prefix := strings.Join(cleanDirs, string(os.PathListSeparator))
	replaced := false
	for _, kv := range baseEnv {
		eqIdx := strings.IndexByte(kv, '=')
		if eqIdx > 0 && strings.EqualFold(kv[:eqIdx], "PATH") {
			if !replaced {
				oldVal := kv[eqIdx+1:]
				if oldVal != "" {
					out = append(out, kv[:eqIdx]+"="+prefix+string(os.PathListSeparator)+oldVal)
				} else {
					out = append(out, kv[:eqIdx]+"="+prefix)
				}
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, "PATH="+prefix)
	}
	return out
}

// buildShellPathSnippet formats a temporary PATH switching command safe to paste into an existing terminal.
func buildShellPathSnippet(dirs []string, shell string) string {
	cleanDirs := dedupeCleanDirs(dirs)
	if len(cleanDirs) == 0 {
		return ""
	}
	joined := strings.Join(cleanDirs, string(os.PathListSeparator))
	if strings.EqualFold(strings.TrimSpace(shell), "powershell") {
		escaped := strings.ReplaceAll(joined, "'", "''")
		return fmt.Sprintf("$env:Path = '%s;' + $env:Path", escaped)
	}
	sanitized := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(joined)
	return fmt.Sprintf(`set "PATH=%s;%%PATH%%"`, sanitized)
}

func encodePowerShellScript(script string) string {
	runes := utf16.Encode([]rune(script))
	bytesBuf := make([]byte, len(runes)*2)
	for i, r := range runes {
		bytesBuf[i*2] = byte(r)
		bytesBuf[i*2+1] = byte(r >> 8)
	}
	return base64.StdEncoding.EncodeToString(bytesBuf)
}

func buildEnvTerminalCmd(workDir string, toolDirs []string, shell string, bannerTitle string, activeLabels []string) *exec.Cmd {
	cleanDirs := dedupeCleanDirs(toolDirs)
	if strings.TrimSpace(workDir) == "" && len(cleanDirs) > 0 {
		workDir = cleanDirs[0]
	}

	summary := bannerTitle
	if len(activeLabels) > 0 {
		summary = fmt.Sprintf("%s (%s)", bannerTitle, strings.Join(activeLabels, ", "))
	}

	cmd := exec.Command("cmd.exe")
	cmd.Dir = workDir
	baseEnv := prependPathEnv(os.Environ(), cleanDirs)

	if strings.EqualFold(strings.TrimSpace(shell), "powershell") {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Write-Host '[DataManager] 已激活临时环境: %s' -ForegroundColor Cyan\n", strings.ReplaceAll(summary, "'", "''")))
		for _, d := range cleanDirs {
			sb.WriteString(fmt.Sprintf("Write-Host '  + PATH: %s' -ForegroundColor Green\n", strings.ReplaceAll(d, "'", "''")))
		}
		sb.WriteString("Write-Host '提示: 仅当前终端窗口生效，关闭即还原系统环境。' -ForegroundColor DarkGray\n")
		encoded := encodePowerShellScript(sb.String())
		cmd.Env = baseEnv
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow: true,
			CmdLine:    fmt.Sprintf(`cmd.exe /c start "DataManager Env (PowerShell)" powershell.exe -NoLogo -NoExit -EncodedCommand %s`, encoded),
		}
		return cmd
	}

	bannerText := fmt.Sprintf("[DataManager] 已激活临时 PATH: %s（仅当前窗口生效）", summary)
	baseEnv = append(baseEnv, "DM_ENV_BANNER="+bannerText)
	cmd.Env = baseEnv
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
		CmdLine:    `cmd.exe /c start "DataManager Env (CMD)" cmd.exe /V:ON /K "echo !DM_ENV_BANNER!"`,
	}
	return cmd
}
