package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestPrependPathEnvAndShellSnippets(t *testing.T) {
	base := []string{
		"SystemRoot=C:\\Windows",
		`Path=C:\Windows\System32;C:\Tools`,
		"TEMP=C:\\Temp",
	}
	dir1 := `E:\测试 目录\mysql-8.4\bin`
	dir2 := `E:\测试 目录\redis-7.4`

	env := prependPathEnv(base, []string{dir1, dir2, dir1})
	foundPath := ""
	pathCount := 0
	for _, entry := range env {
		if strings.HasPrefix(strings.ToUpper(entry), "PATH=") {
			pathCount++
			foundPath = entry
		}
	}
	if pathCount != 1 {
		t.Fatalf("expected exactly 1 PATH entry, got %d (%v)", pathCount, env)
	}
	wantPrefix := "Path=" + filepath.Clean(dir1) + string(os.PathListSeparator) + filepath.Clean(dir2) + string(os.PathListSeparator)
	if !strings.HasPrefix(foundPath, wantPrefix) {
		t.Fatalf("expected PATH to start with %q, got %q", wantPrefix, foundPath)
	}

	ps := buildShellPathSnippet([]string{dir1, `E:\O'Reilly\bin`}, "powershell")
	if !strings.Contains(ps, "$env:Path = '") || !strings.Contains(ps, `O''Reilly\bin`) {
		t.Fatalf("unexpected PowerShell snippet: %s", ps)
	}

	cmdSnippet := buildShellPathSnippet([]string{dir1, dir2}, "cmd")
	if !strings.HasPrefix(cmdSnippet, `set "PATH=`) || !strings.HasSuffix(cmdSnippet, `;%PATH%"`) {
		t.Fatalf("unexpected CMD snippet: %s", cmdSnippet)
	}
}

func TestBuildEnvTerminalCmdSetsEnvAndWorkDir(t *testing.T) {
	tmpRoot := t.TempDir()
	workDir := filepath.Join(tmpRoot, "my project")
	toolDir := filepath.Join(tmpRoot, "mysql-5.7", "bin")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cmdPS := buildEnvTerminalCmd(workDir, []string{toolDir}, "powershell", "项目A", []string{"MySQL 5.7 (:3306)"})
	if cmdPS.Dir != workDir {
		t.Fatalf("expected powershell Dir=%q, got %q", workDir, cmdPS.Dir)
	}
	if cmdPS.SysProcAttr == nil || !strings.Contains(cmdPS.SysProcAttr.CmdLine, "powershell.exe -NoLogo -NoExit -EncodedCommand ") {
		t.Fatalf("unexpected powershell CmdLine: %+v", cmdPS.SysProcAttr)
	}

	cmdWin := buildEnvTerminalCmd(workDir, []string{toolDir}, "cmd", "项目A & B", []string{"MySQL 5.7 (经典)"})
	if cmdWin.Dir != workDir {
		t.Fatalf("expected cmd Dir=%q, got %q", workDir, cmdWin.Dir)
	}
	if cmdWin.SysProcAttr == nil || !strings.Contains(cmdWin.SysProcAttr.CmdLine, `cmd.exe /V:ON /K "echo !DM_ENV_BANNER!"`) {
		t.Fatalf("unexpected cmd CmdLine: %+v", cmdWin.SysProcAttr)
	}
	hasBanner := false
	hasInjectedPath := false
	for _, kv := range cmdWin.Env {
		if strings.HasPrefix(kv, "DM_ENV_BANNER=") {
			hasBanner = true
		}
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") && strings.Contains(kv, toolDir) {
			hasInjectedPath = true
		}
	}
	if !hasBanner || !hasInjectedPath {
		t.Fatalf("expected DM_ENV_BANNER and injected toolDir in cmd.Env (banner=%v path=%v)", hasBanner, hasInjectedPath)
	}
}

func TestResolveInstanceToolDir(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := config.AppPaths{AppRoot: tmpRoot}
	mysqlBin := filepath.Join(tmpRoot, "services", "mysql-8.4", "bin")
	if err := os.MkdirAll(mysqlBin, 0o755); err != nil {
		t.Fatal(err)
	}

	inst := config.ServiceInstance{
		ID:          "m8",
		Engine:      "mysql",
		InstallPath: `services\mysql-8.4`,
	}
	got, err := resolveInstanceToolDir(paths, inst)
	if err != nil {
		t.Fatalf("resolveInstanceToolDir failed: %v", err)
	}
	if got != mysqlBin {
		t.Fatalf("expected %q, got %q", mysqlBin, got)
	}
}
