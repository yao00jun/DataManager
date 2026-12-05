package adapter

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamanager/internal/config"
	"golang.org/x/sys/windows"
)

// DumpMySQLOptions controls mysqldump execution and output formatting.
type DumpMySQLOptions struct {
	Databases    []string
	SchemaOnly   bool
	CompressGzip bool
	Password     string
	OutputPath   string
}

// RestoreMySQLOptions controls SQL import execution.
type RestoreMySQLOptions struct {
	FilePath string
	TargetDB string
	Password string
}

// MySQLDatabasesResult separates user databases from built-in system databases.
type MySQLDatabasesResult struct {
	UserDatabases   []string `json:"userDatabases"`
	SystemDatabases []string `json:"systemDatabases"`
}

// ListMySQLDatabases returns user and system databases from a running MySQL instance.
func ListMySQLDatabases(ctx context.Context, inst ResolvedInstance, password string) (MySQLDatabasesResult, error) {
	result := MySQLDatabasesResult{
		UserDatabases:   make([]string, 0),
		SystemDatabases: make([]string, 0),
	}

	mysqlExe := filepath.Join(inst.ResolvedInstallPath, "bin", "mysql.exe")
	if !fileExists(mysqlExe) {
		return result, fmt.Errorf("未找到 mysql.exe: %s", mysqlExe)
	}

	extraFile, cleanup, err := createTempMySQLAuthFile(password)
	if err != nil {
		return result, err
	}
	defer cleanup()

	qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		qCtx,
		mysqlExe,
		"--defaults-extra-file="+extraFile,
		"--protocol=TCP",
		"-h", resolveMySQLHost(inst.BindAddress),
		"-P", strconv.Itoa(inst.Port),
		"-u", "root",
		"-N", "-B",
		"-e", "SHOW DATABASES;",
	)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		errDetail := strings.TrimSpace(stderrBuf.String())
		if errDetail == "" {
			errDetail = strings.TrimSpace(stdoutBuf.String())
		}
		return result, fmt.Errorf("查询数据库列表失败: %v (%s)", err, errDetail)
	}

	systemDBSet := map[string]bool{
		"information_schema": true,
		"performance_schema": true,
		"mysql":              true,
		"sys":                true,
	}

	scanner := bufio.NewScanner(bytes.NewReader(stdoutBuf.Bytes()))
	for scanner.Scan() {
		name := strings.TrimSpace(scanner.Text())
		if name == "" {
			continue
		}
		if systemDBSet[strings.ToLower(name)] {
			result.SystemDatabases = append(result.SystemDatabases, name)
			continue
		}
		result.UserDatabases = append(result.UserDatabases, name)
	}
	return result, nil
}

// DumpMySQL exports selected or all user databases via mysqldump into a .sql or .sql.gz file atomically.
func DumpMySQL(ctx context.Context, inst ResolvedInstance, opts DumpMySQLOptions) (int64, error) {
	dumpExe := filepath.Join(inst.ResolvedInstallPath, "bin", "mysqldump.exe")
	if !fileExists(dumpExe) {
		return 0, fmt.Errorf("未找到 mysqldump.exe: %s", dumpExe)
	}
	if strings.TrimSpace(opts.OutputPath) == "" {
		return 0, fmt.Errorf("导出文件路径不能为空")
	}

	extraFile, cleanup, err := createTempMySQLAuthFile(opts.Password)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	args := []string{
		"--defaults-extra-file=" + extraFile,
		"--protocol=TCP",
		"-h", resolveMySQLHost(inst.BindAddress),
		"-P", strconv.Itoa(inst.Port),
		"-u", "root",
		"--single-transaction",
		"--routines",
		"--triggers",
		"--events",
		"--default-character-set=utf8mb4",
	}
	if opts.SchemaOnly {
		args = append(args, "--no-data")
	}
	if len(opts.Databases) > 0 {
		args = append(args, "--databases")
		args = append(args, opts.Databases...)
	} else {
		args = append(args, "--all-databases")
	}

	outPath := filepath.Clean(opts.OutputPath)
	if err := config.EnsureDir(filepath.Dir(outPath)); err != nil {
		return 0, err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(outPath), ".dm-dump-*.tmp")
	if err != nil {
		return 0, err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		_ = tmpFile.Close()
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	dumpCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(dumpCtx, dumpExe, args...)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if opts.CompressGzip {
		gz := gzip.NewWriter(tmpFile)
		cmd.Stdout = gz
		runErr := cmd.Run()
		gzErr := gz.Close()
		if runErr != nil {
			return 0, fmt.Errorf("mysqldump 导出失败: %v (%s)", runErr, strings.TrimSpace(stderrBuf.String()))
		}
		if gzErr != nil {
			return 0, fmt.Errorf("gzip 压缩写入失败: %w", gzErr)
		}
	} else {
		cmd.Stdout = tmpFile
		if runErr := cmd.Run(); runErr != nil {
			return 0, fmt.Errorf("mysqldump 导出失败: %v (%s)", runErr, strings.TrimSpace(stderrBuf.String()))
		}
	}

	if err := tmpFile.Sync(); err != nil {
		return 0, err
	}
	info, err := tmpFile.Stat()
	if err != nil {
		return 0, err
	}
	if err := tmpFile.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return 0, err
	}
	cleanupTmp = false
	return info.Size(), nil
}

// RestoreMySQL streams a .sql or .sql.gz file into mysql.exe cleanly.
func RestoreMySQL(ctx context.Context, inst ResolvedInstance, opts RestoreMySQLOptions) error {
	mysqlExe := filepath.Join(inst.ResolvedInstallPath, "bin", "mysql.exe")
	if !fileExists(mysqlExe) {
		return fmt.Errorf("未找到 mysql.exe: %s", mysqlExe)
	}
	if !fileExists(opts.FilePath) {
		return fmt.Errorf("备份文件不存在: %s", opts.FilePath)
	}

	extraFile, cleanup, err := createTempMySQLAuthFile(opts.Password)
	if err != nil {
		return err
	}
	defer cleanup()

	targetDB := strings.TrimSpace(opts.TargetDB)
	if targetDB != "" {
		safeDB := strings.ReplaceAll(targetDB, "`", "``")
		createSQL := fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", safeDB)
		createCmd := exec.CommandContext(
			ctx,
			mysqlExe,
			"--defaults-extra-file="+extraFile,
			"--protocol=TCP",
			"-h", resolveMySQLHost(inst.BindAddress),
			"-P", strconv.Itoa(inst.Port),
			"-u", "root",
			"-e", createSQL,
		)
		createCmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
		createCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
		if out, cErr := createCmd.CombinedOutput(); cErr != nil {
			return fmt.Errorf("创建目标数据库失败: %v (%s)", cErr, strings.TrimSpace(string(out)))
		}
	}

	f, err := os.Open(opts.FilePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var reader io.Reader = f
	if strings.HasSuffix(strings.ToLower(opts.FilePath), ".gz") {
		gz, gzErr := gzip.NewReader(f)
		if gzErr != nil {
			return fmt.Errorf("解压 .gz 备份文件失败: %w", gzErr)
		}
		defer gz.Close()
		reader = gz
	}

	args := []string{
		"--defaults-extra-file=" + extraFile,
		"--protocol=TCP",
		"-h", resolveMySQLHost(inst.BindAddress),
		"-P", strconv.Itoa(inst.Port),
		"-u", "root",
		"--default-character-set=utf8mb4",
	}
	if targetDB != "" {
		args = append(args, targetDB)
	}

	restoreCtx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(restoreCtx, mysqlExe, args...)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.Stdin = reader
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("导入 SQL 失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// BackupRedisRDB triggers BGSAVE on a running Redis instance and copies the persisted RDB file to outputPath.
func BackupRedisRDB(ctx context.Context, inst ResolvedInstance, outputPath string) (int64, error) {
	pass := readRedisRequirePass(inst.ResolvedConfigPath)
	dbFile := readRedisDirective(inst.ResolvedConfigPath, "dbfilename")
	if dbFile == "" {
		dbFile = "dump.rdb"
	}

	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(inst.Port)), 2*time.Second)
	if err != nil {
		return 0, fmt.Errorf("无法连接 Redis（请确认服务正在运行）: %w", err)
	}
	defer conn.Close()

	reader := bufio.NewReader(conn)
	if pass != "" {
		if _, err := conn.Write([]byte(encodeRESP("AUTH", pass))); err != nil {
			return 0, err
		}
		line, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "+OK") {
			return 0, fmt.Errorf("Redis 密码认证失败: %s", strings.TrimSpace(line))
		}
	}

	beforeSave, err := readRedisIntReply(conn, reader, "LASTSAVE")
	if err != nil {
		return 0, err
	}

	if _, err := conn.Write([]byte(encodeRESP("BGSAVE"))); err != nil {
		return 0, err
	}
	bgsaveResp, err := reader.ReadString('\n')
	if err != nil || strings.HasPrefix(bgsaveResp, "-") {
		return 0, fmt.Errorf("Redis BGSAVE 失败: %v %s", err, strings.TrimSpace(bgsaveResp))
	}

	deadline := time.Now().Add(30 * time.Second)
	saved := false
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		curSave, lErr := readRedisIntReply(conn, reader, "LASTSAVE")
		if lErr == nil && curSave > beforeSave {
			saved = true
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !saved {
		// Even if LASTSAVE happened within the same second on fast small DBs, check file existence before failing.
		if _, statErr := os.Stat(filepath.Join(inst.ResolvedDataPath, dbFile)); statErr != nil {
			return 0, fmt.Errorf("等待 Redis BGSAVE 落盘超时")
		}
	}

	srcRDB := filepath.Join(inst.ResolvedDataPath, dbFile)
	if !fileExists(srcRDB) {
		return 0, fmt.Errorf("未找到生成的 RDB 文件: %s", srcRDB)
	}

	return copyFileAtomic(srcRDB, outputPath)
}

func readRedisIntReply(conn net.Conn, reader *bufio.Reader, cmdName string) (int64, error) {
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte(encodeRESP(cmdName))); err != nil {
		return 0, err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return 0, err
	}
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, ":") {
		return 0, fmt.Errorf("unexpected %s reply: %s", cmdName, trimmed)
	}
	return strconv.ParseInt(strings.TrimPrefix(trimmed, ":"), 10, 64)
}

func readRedisDirective(cfgPath, key string) string {
	if !fileExists(cfgPath) {
		return ""
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 && strings.EqualFold(fields[0], key) {
			return strings.Trim(strings.Join(fields[1:], " "), `"'`)
		}
	}
	return ""
}

func copyFileAtomic(srcPath, dstPath string) (int64, error) {
	cleanedDst := filepath.Clean(dstPath)
	if err := config.EnsureDir(filepath.Dir(cleanedDst)); err != nil {
		return 0, err
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return 0, err
	}
	defer src.Close()

	tmp, err := os.CreateTemp(filepath.Dir(cleanedDst), ".dm-rdb-*.tmp")
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	n, err := io.Copy(tmp, src)
	if err != nil {
		return 0, err
	}
	if err := tmp.Sync(); err != nil {
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, cleanedDst); err != nil {
		return 0, err
	}
	cleanup = false
	return n, nil
}

func createTempMySQLAuthFile(password string) (string, func(), error) {
	f, err := os.CreateTemp("", "dm-myauth-*.cnf")
	if err != nil {
		return "", func() {}, err
	}
	path := f.Name()
	cleanup := func() { _ = os.Remove(path) }

	content := "[client]\nuser=root\n"
	if password != "" {
		content += fmt.Sprintf("password=%s\n", password)
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		cleanup()
		return "", func() {}, err
	}
	_ = f.Close()
	return path, cleanup, nil
}

func resolveMySQLHost(bindAddr string) string {
	host := strings.TrimSpace(bindAddr)
	if host == "" || host == "0.0.0.0" || host == "::" {
		return "127.0.0.1"
	}
	return host
}
