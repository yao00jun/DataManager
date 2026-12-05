package adapter

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamanager/internal/config"
)

// DetectedInstall describes the inspection result of a local portable MySQL or Redis folder.
type DetectedInstall struct {
	Engine              string   `json:"engine"`
	Version             string   `json:"version"`
	InstallDir          string   `json:"installDir"`
	ExePath             string   `json:"exePath"`
	SuggestedName       string   `json:"suggestedName"`
	SuggestedPort       int      `json:"suggestedPort"`
	SuggestedDataPath   string   `json:"suggestedDataPath"`
	SuggestedConfigPath string   `json:"suggestedConfigPath"`
	SuggestedLogPath    string   `json:"suggestedLogPath"`
	Initialized         bool     `json:"initialized"`
	Warnings            []string `json:"warnings"`
}

var (
	mysqlVerRegex = regexp.MustCompile(`(?i)\bVer\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
	redisVerRegex = regexp.MustCompile(`(?i)\bv=([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
)

// InspectLocalDirectory inspects a user-picked folder and detects MySQL or Redis portable layout.
func InspectLocalDirectory(appRoot, dirPath, preferredEngine string) (DetectedInstall, error) {
	cleaned := filepath.Clean(strings.TrimSpace(dirPath))
	if cleaned == "" || cleaned == "." {
		return DetectedInstall{}, fmt.Errorf("请选择有效的本地软件目录")
	}
	info, err := os.Stat(cleaned)
	if err != nil || !info.IsDir() {
		return DetectedInstall{}, fmt.Errorf("所选路径不是有效文件夹: %s", cleaned)
	}

	engine := strings.ToLower(strings.TrimSpace(preferredEngine))
	if engine == "" || engine == "auto" {
		if _, ok := findMySQLInstallRoot(cleaned); ok {
			engine = "mysql"
		} else if _, _, ok := findRedisExe(cleaned); ok {
			engine = "redis"
		} else {
			return DetectedInstall{}, fmt.Errorf("未在该目录中识别到 MySQL（bin\\mysqld.exe）或 Redis（redis-server.exe）")
		}
	}

	switch engine {
	case "mysql":
		return inspectMySQL(appRoot, cleaned)
	case "redis":
		return inspectRedis(appRoot, cleaned)
	default:
		return DetectedInstall{}, fmt.Errorf("暂不支持的服务类型: %s", engine)
	}
}

func findMySQLInstallRoot(dir string) (string, bool) {
	if fileExists(filepath.Join(dir, "bin", "mysqld.exe")) {
		return dir, true
	}
	// If the user accidentally selected the `bin` folder itself, walk up one level.
	if strings.EqualFold(filepath.Base(dir), "bin") && fileExists(filepath.Join(dir, "mysqld.exe")) {
		return filepath.Dir(dir), true
	}
	return "", false
}

func findRedisExe(dir string) (installRoot string, exePath string, ok bool) {
	direct := filepath.Join(dir, "redis-server.exe")
	if fileExists(direct) {
		return dir, direct, true
	}
	inBin := filepath.Join(dir, "bin", "redis-server.exe")
	if fileExists(inBin) {
		return dir, inBin, true
	}
	if strings.EqualFold(filepath.Base(dir), "bin") && fileExists(filepath.Join(dir, "redis-server.exe")) {
		return filepath.Dir(dir), filepath.Join(dir, "redis-server.exe"), true
	}
	return "", "", false
}

func inspectMySQL(appRoot, dir string) (DetectedInstall, error) {
	root, ok := findMySQLInstallRoot(dir)
	if !ok {
		return DetectedInstall{}, fmt.Errorf("未在目录中找到 MySQL 主程序（bin\\mysqld.exe）: %s", dir)
	}
	exePath := filepath.Join(root, "bin", "mysqld.exe")
	version := probeCommandVersion(exePath, []string{"--version"}, mysqlVerRegex)
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := findFirstExisting(
		filepath.Join(root, "my.ini"),
		filepath.Join(root, "my.cnf"),
	)
	if cfgPath == "" {
		cfgPath = filepath.Join(root, "my.ini")
	}

	port := 3306
	dataPath := filepath.Join(root, "data")
	logPath := filepath.Join(root, "logs", "error.log")

	if fileExists(cfgPath) {
		if parsedPort, parsedData, parsedLog := parseMySQLConfigHints(cfgPath); parsedPort > 0 {
			port = parsedPort
			if parsedData != "" {
				dataPath = resolveHintPath(root, parsedData)
			}
			if parsedLog != "" {
				logPath = resolveHintPath(root, parsedLog)
			}
		} else {
			if parsedData != "" {
				dataPath = resolveHintPath(root, parsedData)
			}
			if parsedLog != "" {
				logPath = resolveHintPath(root, parsedLog)
			}
		}
	}

	initialized := dirExists(filepath.Join(dataPath, "mysql")) || fileExists(filepath.Join(dataPath, "ibdata1"))
	name := "MySQL"
	if version != "" && version != "unknown" {
		name = "MySQL " + version
	} else {
		name = "MySQL (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "mysql",
		Version:             version,
		InstallDir:          root,
		ExePath:             exePath,
		SuggestedName:       name,
		SuggestedPort:       port,
		SuggestedDataPath:   dataPath,
		SuggestedConfigPath: cfgPath,
		SuggestedLogPath:    logPath,
		Initialized:         initialized,
		Warnings:            pathVal.Warnings,
	}, nil
}

func inspectRedis(appRoot, dir string) (DetectedInstall, error) {
	root, exePath, ok := findRedisExe(dir)
	if !ok {
		return DetectedInstall{}, fmt.Errorf("未在目录中找到 Redis 主程序（redis-server.exe）: %s", dir)
	}
	version := probeCommandVersion(exePath, []string{"--version"}, redisVerRegex)
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := findFirstExisting(
		filepath.Join(root, "redis.windows.conf"),
		filepath.Join(root, "redis.conf"),
	)
	if cfgPath == "" {
		cfgPath = filepath.Join(root, "redis.windows.conf")
	}

	port := 6379
	dataPath := filepath.Join(root, "data")
	logPath := filepath.Join(root, "logs", "redis.log")

	if fileExists(cfgPath) {
		parsedPort, parsedDir, parsedLog := parseRedisConfigHints(cfgPath)
		if parsedPort > 0 {
			port = parsedPort
		}
		if parsedDir != "" && parsedDir != "./" && parsedDir != "." {
			dataPath = resolveHintPath(root, parsedDir)
		}
		if parsedLog != "" {
			logPath = resolveHintPath(root, parsedLog)
		}
	}

	name := "Redis"
	if version != "" && version != "unknown" {
		name = "Redis " + version
	} else {
		name = "Redis (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "redis",
		Version:             version,
		InstallDir:          root,
		ExePath:             exePath,
		SuggestedName:       name,
		SuggestedPort:       port,
		SuggestedDataPath:   dataPath,
		SuggestedConfigPath: cfgPath,
		SuggestedLogPath:    logPath,
		Initialized:         true,
		Warnings:            pathVal.Warnings,
	}, nil
}

// ExeExistsForInstance verifies whether the core executable exists in resolvedInstallDir.
func ExeExistsForInstance(engine, resolvedInstallDir string) bool {
	if resolvedInstallDir == "" {
		return false
	}
	switch engine {
	case "mysql":
		_, ok := findMySQLInstallRoot(resolvedInstallDir)
		return ok
	case "redis":
		_, _, ok := findRedisExe(resolvedInstallDir)
		return ok
	default:
		return false
	}
}

func probeCommandVersion(exePath string, args []string, re *regexp.Regexp) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, exePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if len(out) == 0 && err != nil {
		return ""
	}
	if match := re.FindStringSubmatch(string(out)); len(match) >= 2 {
		return match[1]
	}
	return ""
}

var pathVerRegex = regexp.MustCompile(`([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)

func inferVersionFromPath(dir string) string {
	base := filepath.Base(dir)
	if m := pathVerRegex.FindStringSubmatch(base); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func parseMySQLConfigHints(cfgPath string) (port int, dataDir string, logError string) {
	f, err := os.Open(cfgPath)
	if err != nil {
		return 0, "", ""
	}
	defer f.Close()

	inMysqld := false
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inMysqld = strings.EqualFold(line, "[mysqld]")
			continue
		}
		if !inMysqld {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		switch key {
		case "port":
			if p, convErr := strconv.Atoi(val); convErr == nil && p > 0 && p <= 65535 {
				port = p
			}
		case "datadir":
			dataDir = val
		case "log-error", "log_error":
			logError = val
		}
	}
	return port, dataDir, logError
}

func parseRedisConfigHints(cfgPath string) (port int, dir string, logFile string) {
	f, err := os.Open(cfgPath)
	if err != nil {
		return 0, "", ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		val := strings.Trim(strings.Join(fields[1:], " "), `"'`)
		switch key {
		case "port":
			if p, convErr := strconv.Atoi(val); convErr == nil && p > 0 && p <= 65535 {
				port = p
			}
		case "dir":
			dir = val
		case "logfile":
			if val != "" && !strings.EqualFold(val, "stdout") {
				logFile = val
			}
		}
	}
	return port, dir, logFile
}

func resolveHintPath(installRoot, hint string) string {
	cleaned := filepath.FromSlash(strings.TrimSpace(hint))
	if filepath.IsAbs(cleaned) {
		return filepath.Clean(cleaned)
	}
	return filepath.Clean(filepath.Join(installRoot, cleaned))
}

func findFirstExisting(paths ...string) string {
	for _, p := range paths {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}
