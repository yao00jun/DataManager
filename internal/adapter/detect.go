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
	mysqlVerRegex    = regexp.MustCompile(`(?i)\bVer\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
	mariadbVerRegex  = regexp.MustCompile(`(?i)\b([0-9]+\.[0-9]+\.[0-9]+)-MariaDB`)
	postgresVerRegex = regexp.MustCompile(`(?i)\bPostgreSQL\)\s*([0-9]+(?:\.[0-9]+)?)`)
	mongoVerRegex    = regexp.MustCompile(`(?i)\bdb version\s+v?([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
	minioVerRegex    = regexp.MustCompile(`(?i)\b(RELEASE\.[0-9TZ-]+)`)
	redisVerRegex    = regexp.MustCompile(`(?i)\bv=([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
)

// InspectLocalDirectory inspects a user-picked folder and detects any supported portable engine layout.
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
		switch {
		case isMariaDBInstall(cleaned):
			engine = "mariadb"
		case func() bool { _, ok := findMySQLInstallRoot(cleaned); return ok }():
			engine = "mysql"
		case func() bool { _, ok := findPostgresInstallRoot(cleaned); return ok }():
			engine = "postgresql"
		case func() bool { _, _, ok := findMongoExe(cleaned); return ok }():
			engine = "mongodb"
		case func() bool { _, _, ok := findRedisExe(cleaned); return ok }():
			engine = "redis"
		case func() bool { _, _, ok := findMinIOExe(cleaned); return ok }():
			engine = "minio"
		case func() bool { _, _, ok := findNginxExe(cleaned); return ok }():
			engine = "nginx"
		case func() bool { _, _, ok := findApacheRoot(cleaned); return ok }():
			engine = "apache"
		case func() bool { _, _, ok := findTomcatRoot(cleaned); return ok }():
			engine = "tomcat"
		default:
			return DetectedInstall{}, fmt.Errorf("未在该目录中识别到 MySQL / MariaDB / PostgreSQL / MongoDB / Redis / MinIO / Nginx / Apache / Tomcat 主程序")
		}
	}

	switch engine {
	case "mysql":
		return inspectMySQL(appRoot, cleaned)
	case "mariadb":
		return inspectMariaDB(appRoot, cleaned)
	case "postgresql":
		return inspectPostgres(appRoot, cleaned)
	case "mongodb":
		return inspectMongoDB(appRoot, cleaned)
	case "redis":
		return inspectRedis(appRoot, cleaned)
	case "minio":
		return inspectMinIO(appRoot, cleaned)
	case "nginx":
		return inspectNginx(appRoot, cleaned)
	case "apache":
		return inspectApache(appRoot, cleaned)
	case "tomcat":
		return inspectTomcat(appRoot, cleaned)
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

func isMariaDBInstall(dir string) bool {
	if root, exe, ok := findMariaDBExe(dir); ok {
		if strings.EqualFold(filepath.Base(exe), "mariadbd.exe") ||
			fileExists(filepath.Join(root, "bin", "mariadb-install-db.exe")) ||
			strings.Contains(strings.ToLower(filepath.Base(root)), "mariadb") {
			return true
		}
		out := probeCommandOutput(exe, []string{"--version"})
		return strings.Contains(strings.ToLower(out), "mariadb")
	}
	return false
}

func findMariaDBExe(dir string) (installRoot string, exePath string, ok bool) {
	checkRoot := func(r string) (string, bool) {
		for _, candidate := range []string{
			filepath.Join(r, "bin", "mariadbd.exe"),
			filepath.Join(r, "bin", "mysqld.exe"),
		} {
			if fileExists(candidate) {
				return candidate, true
			}
		}
		return "", false
	}
	if exe, found := checkRoot(dir); found {
		return dir, exe, true
	}
	if strings.EqualFold(filepath.Base(dir), "bin") {
		parent := filepath.Dir(dir)
		if exe, found := checkRoot(parent); found {
			return parent, exe, true
		}
	}
	return "", "", false
}

func findPostgresInstallRoot(dir string) (string, bool) {
	if fileExists(filepath.Join(dir, "bin", "postgres.exe")) {
		return dir, true
	}
	if strings.EqualFold(filepath.Base(dir), "bin") && fileExists(filepath.Join(dir, "postgres.exe")) {
		return filepath.Dir(dir), true
	}
	return "", false
}

func findMongoExe(dir string) (installRoot string, exePath string, ok bool) {
	inBin := filepath.Join(dir, "bin", "mongod.exe")
	if fileExists(inBin) {
		return dir, inBin, true
	}
	direct := filepath.Join(dir, "mongod.exe")
	if fileExists(direct) {
		return dir, direct, true
	}
	if strings.EqualFold(filepath.Base(dir), "bin") && fileExists(direct) {
		return filepath.Dir(dir), direct, true
	}
	return "", "", false
}

func inspectMariaDB(appRoot, dir string) (DetectedInstall, error) {
	root, exePath, ok := findMariaDBExe(dir)
	if !ok {
		return DetectedInstall{}, fmt.Errorf("未在目录中找到 MariaDB 主程序（bin\\mariadbd.exe 或 bin\\mysqld.exe）: %s", dir)
	}
	version := probeCommandVersion(exePath, []string{"--version"}, mariadbVerRegex)
	if version == "" {
		version = probeCommandVersion(exePath, []string{"--version"}, mysqlVerRegex)
	}
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := findFirstExisting(filepath.Join(root, "my.ini"), filepath.Join(root, "my.cnf"))
	if cfgPath == "" {
		cfgPath = filepath.Join(root, "my.ini")
	}

	port := 3306
	dataPath := filepath.Join(root, "data")
	logPath := filepath.Join(root, "logs", "error.log")
	if fileExists(cfgPath) {
		parsedPort, parsedData, parsedLog := parseMySQLConfigHints(cfgPath)
		if parsedPort > 0 {
			port = parsedPort
		}
		if parsedData != "" {
			dataPath = resolveHintPath(root, parsedData)
		}
		if parsedLog != "" {
			logPath = resolveHintPath(root, parsedLog)
		}
	}

	initialized := dirExists(filepath.Join(dataPath, "mysql")) || fileExists(filepath.Join(dataPath, "ibdata1"))
	name := "MariaDB"
	if version != "" && version != "unknown" {
		name = "MariaDB " + version
	} else {
		name = "MariaDB (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "mariadb",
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

func inspectPostgres(appRoot, dir string) (DetectedInstall, error) {
	root, ok := findPostgresInstallRoot(dir)
	if !ok {
		return DetectedInstall{}, fmt.Errorf("未在目录中找到 PostgreSQL 主程序（bin\\postgres.exe）: %s", dir)
	}
	exePath := filepath.Join(root, "bin", "postgres.exe")
	version := probeCommandVersion(exePath, []string{"--version"}, postgresVerRegex)
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	dataPath := filepath.Join(root, "data")
	cfgPath := findFirstExisting(
		filepath.Join(root, "postgresql.conf"),
		filepath.Join(dataPath, "postgresql.conf"),
	)
	if cfgPath == "" {
		cfgPath = filepath.Join(root, "postgresql.conf")
	}
	logPath := filepath.Join(root, "logs", "postgresql.log")

	port := 5432
	if fileExists(cfgPath) {
		if raw, err := os.ReadFile(cfgPath); err == nil {
			for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "#") {
					continue
				}
				if eq := strings.IndexByte(trimmed, '='); eq > 0 {
					k := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
					v := strings.TrimSpace(strings.SplitN(trimmed[eq+1:], "#", 2)[0])
					if k == "port" {
						if p, convErr := strconv.Atoi(strings.Trim(v, `'"`)); convErr == nil && p > 0 && p <= 65535 {
							port = p
						}
					}
				}
			}
		}
	}

	initialized := fileExists(filepath.Join(dataPath, "PG_VERSION"))
	name := "PostgreSQL"
	if version != "" && version != "unknown" {
		name = "PostgreSQL " + version
	} else {
		name = "PostgreSQL (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "postgresql",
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

func inspectMongoDB(appRoot, dir string) (DetectedInstall, error) {
	root, exePath, ok := findMongoExe(dir)
	if !ok {
		return DetectedInstall{}, fmt.Errorf("未在目录中找到 MongoDB 主程序（bin\\mongod.exe）: %s", dir)
	}
	version := probeCommandVersion(exePath, []string{"--version"}, mongoVerRegex)
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := findFirstExisting(
		filepath.Join(root, "mongod.cfg"),
		filepath.Join(root, "bin", "mongod.cfg"),
		filepath.Join(root, "mongod.conf"),
	)
	if cfgPath == "" {
		cfgPath = filepath.Join(root, "mongod.cfg")
	}

	port := 27017
	dataPath := filepath.Join(root, "data")
	logPath := filepath.Join(root, "logs", "mongod.log")
	if fileExists(cfgPath) {
		if parsedPort, _, parsedData, parsedLog := parseMongoConfigHints(cfgPath); parsedPort > 0 || parsedData != "" || parsedLog != "" {
			if parsedPort > 0 {
				port = parsedPort
			}
			if parsedData != "" {
				dataPath = resolveHintPath(root, parsedData)
			}
			if parsedLog != "" {
				logPath = resolveHintPath(root, parsedLog)
			}
		}
	}

	name := "MongoDB"
	if version != "" && version != "unknown" {
		name = "MongoDB " + version
	} else {
		name = "MongoDB (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "mongodb",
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

func inspectMinIO(appRoot, dir string) (DetectedInstall, error) {
	root, exePath, ok := findMinIOExe(dir)
	if !ok {
		return DetectedInstall{}, fmt.Errorf("未在目录中找到 MinIO 主程序（minio.exe）: %s", dir)
	}
	version := probeCommandVersion(exePath, []string{"--version"}, minioVerRegex)
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := filepath.Join(root, "minio.env")
	port := 9000
	if fileExists(cfgPath) {
		envMap := readMinIOEnv(cfgPath)
		if p := parsePortFromAddr(envMap["MINIO_ADDRESS"], 0); p > 0 {
			port = p
		}
	}
	dataPath := filepath.Join(root, "data")
	logPath := filepath.Join(root, "logs", "minio.log")

	name := "MinIO"
	if version != "" && version != "unknown" {
		name = "MinIO " + version
	} else {
		name = "MinIO (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "minio",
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
	case "mariadb":
		_, _, ok := findMariaDBExe(resolvedInstallDir)
		return ok
	case "postgresql":
		_, ok := findPostgresInstallRoot(resolvedInstallDir)
		return ok
	case "mongodb":
		_, _, ok := findMongoExe(resolvedInstallDir)
		return ok
	case "minio":
		_, _, ok := findMinIOExe(resolvedInstallDir)
		return ok
	case "redis":
		_, _, ok := findRedisExe(resolvedInstallDir)
		return ok
	case "nginx":
		_, _, ok := findNginxExe(resolvedInstallDir)
		return ok
	case "apache":
		_, _, ok := findApacheRoot(resolvedInstallDir)
		return ok
	case "tomcat":
		_, _, ok := findTomcatRoot(resolvedInstallDir)
		return ok
	default:
		return false
	}
}

func probeCommandOutput(exePath string, args []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, exePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, _ := cmd.CombinedOutput()
	return string(out)
}

func parseMongoConfigHints(cfgPath string) (port int, bindIp, dbPath, logPath string) {
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return 0, "", "", ""
	}
	curSec := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent == 0 && strings.HasSuffix(trimmed, ":") {
			curSec = strings.TrimSuffix(trimmed, ":")
			continue
		}
		if curSec == "" || indent == 0 {
			continue
		}
		parts := strings.SplitN(trimmed, ":", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		switch curSec + "." + k {
		case "net.port":
			if p, convErr := strconv.Atoi(v); convErr == nil && p > 0 && p <= 65535 {
				port = p
			}
		case "net.bindIp":
			bindIp = v
		case "storage.dbPath":
			dbPath = v
		case "systemLog.path":
			logPath = v
		}
	}
	return port, bindIp, dbPath, logPath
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
