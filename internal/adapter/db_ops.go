package adapter

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamanager/internal/config"
	"golang.org/x/sys/windows"
)

var validDBNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_$-]{1,63}$`)

// PasswordResetResult reports outcome of resetting an instance's admin credentials.
type PasswordResetResult struct {
	User         string `json:"user"`
	Password     string `json:"password"`
	AppliedLive  bool   `json:"appliedLive"`
	NeedsRestart bool   `json:"needsRestart"`
	Message      string `json:"message"`
}

// ConnectionSnippets provides copy-ready connection details in multiple developer formats.
type ConnectionSnippets struct {
	Engine   string `json:"engine"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	URI      string `json:"uri"`
	JDBC     string `json:"jdbc"`
	Env      string `json:"env"`
	CLI      string `json:"cli"`
}

// ValidateDatabaseName ensures database identifiers contain only safe characters.
func ValidateDatabaseName(name string) error {
	trimmed := strings.TrimSpace(name)
	if !validDBNamePattern.MatchString(trimmed) {
		return fmt.Errorf("数据库名称仅允许字母、数字、下划线、短横线或 $，且长度在 1~63 之间")
	}
	return nil
}

// IsProtectedSystemDatabase checks whether dropping the named database must be refused.
func IsProtectedSystemDatabase(engine, name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch engine {
	case "postgresql":
		return lower == "postgres" || lower == "template0" || lower == "template1"
	case "mysql", "mariadb":
		return lower == "information_schema" ||
			lower == "performance_schema" ||
			lower == "mysql" ||
			lower == "sys"
	default:
		return false
	}
}

func resolveAllowedMySQLCharset(charset string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "utf8mb3", "utf8":
		return "utf8mb3", "utf8mb3_general_ci"
	case "latin1":
		return "latin1", "latin1_swedish_ci"
	default:
		return "utf8mb4", "utf8mb4_unicode_ci"
	}
}

func resolveAllowedPGCharset(charset string) string {
	switch strings.ToUpper(strings.TrimSpace(charset)) {
	case "SQL_ASCII":
		return "SQL_ASCII"
	case "LATIN1":
		return "LATIN1"
	default:
		return "UTF8"
	}
}

func escapeSQLSingleQuote(val string) string {
	return strings.ReplaceAll(val, "'", "''")
}

func escapeMySQLStringLiteral(val string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `''`).Replace(val)
}

// CreateDatabase creates a user database on a running MySQL, MariaDB, or PostgreSQL instance.
func CreateDatabase(ctx context.Context, inst ResolvedInstance, dbName, charset, password string) error {
	trimmed := strings.TrimSpace(dbName)
	if err := ValidateDatabaseName(trimmed); err != nil {
		return err
	}

	switch inst.Engine {
	case "mysql", "mariadb":
		cs, col := resolveAllowedMySQLCharset(charset)
		stmt := fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET %s COLLATE %s;", trimmed, cs, col)
		return execMySQLStatement(ctx, inst, inst.Port, password, stmt)
	case "postgresql":
		enc := resolveAllowedPGCharset(charset)
		stmt := fmt.Sprintf(`CREATE DATABASE "%s" WITH ENCODING '%s';`, trimmed, enc)
		return execPostgresStatement(ctx, inst, inst.Port, password, stmt)
	default:
		return fmt.Errorf("引擎 %s 不支持 SQL 建库操作", inst.Engine)
	}
}

// DropDatabase drops a non-system database on a running MySQL, MariaDB, or PostgreSQL instance.
func DropDatabase(ctx context.Context, inst ResolvedInstance, dbName, password string) error {
	trimmed := strings.TrimSpace(dbName)
	if err := ValidateDatabaseName(trimmed); err != nil {
		return err
	}
	if IsProtectedSystemDatabase(inst.Engine, trimmed) {
		return fmt.Errorf("系统内置数据库 %s 受保护，禁止删除", trimmed)
	}

	switch inst.Engine {
	case "mysql", "mariadb":
		stmt := fmt.Sprintf("DROP DATABASE `%s`;", trimmed)
		return execMySQLStatement(ctx, inst, inst.Port, password, stmt)
	case "postgresql":
		stmt := fmt.Sprintf(`DROP DATABASE "%s";`, trimmed)
		return execPostgresStatement(ctx, inst, inst.Port, password, stmt)
	default:
		return fmt.Errorf("引擎 %s 不支持 SQL 删库操作", inst.Engine)
	}
}

// ResetAdminPassword resets the admin/root password for supported engines cleanly.
func ResetAdminPassword(
	ctx context.Context,
	inst ResolvedInstance,
	isRunning bool,
	oldPassword string,
	newPassword string,
) (PasswordResetResult, error) {
	switch inst.Engine {
	case "mysql", "mariadb":
		if isRunning {
			if err := applyMySQLRootPassword(ctx, inst, inst.Port, oldPassword, newPassword, false); err != nil {
				return PasswordResetResult{}, err
			}
			return PasswordResetResult{
				User:        "root",
				Password:    newPassword,
				AppliedLive: true,
				Message:     "已在线重置 root 密码并立即生效",
			}, nil
		}
		if err := resetMySQLRootPasswordOffline(ctx, inst, newPassword); err != nil {
			return PasswordResetResult{}, err
		}
		return PasswordResetResult{
			User:        "root",
			Password:    newPassword,
			AppliedLive: false,
			Message:     "已通过离线安全模式重置 root 密码，下次启动即可使用新密码",
		}, nil

	case "postgresql":
		if isRunning {
			stmt := fmt.Sprintf("ALTER USER postgres WITH PASSWORD '%s';", escapeSQLSingleQuote(newPassword))
			if newPassword == "" {
				stmt = "ALTER USER postgres WITH PASSWORD NULL;"
			}
			if err := execPostgresStatement(ctx, inst, inst.Port, oldPassword, stmt); err != nil {
				return PasswordResetResult{}, err
			}
			return PasswordResetResult{
				User:        "postgres",
				Password:    newPassword,
				AppliedLive: true,
				Message:     "已在线更新 postgres 用户密码",
			}, nil
		}
		if err := resetPostgresPasswordOffline(ctx, inst, newPassword); err != nil {
			return PasswordResetResult{}, err
		}
		return PasswordResetResult{
			User:        "postgres",
			Password:    newPassword,
			AppliedLive: false,
			Message:     "已离线更新 postgres 用户密码，下次启动即可使用新密码",
		}, nil

	case "redis":
		form, err := ReadFormConfig(inst)
		if err != nil {
			return PasswordResetResult{}, err
		}
		form.RequirePass = strings.TrimSpace(newPassword)
		if err := WriteFormConfig(inst, form); err != nil {
			return PasswordResetResult{}, err
		}
		appliedLive := false
		if isRunning {
			if err := setRedisRuntimePassword(resolveMySQLHost(inst.BindAddress), inst.Port, oldPassword, form.RequirePass); err != nil {
				return PasswordResetResult{
					User:         "default",
					Password:     form.RequirePass,
					AppliedLive:  false,
					NeedsRestart: true,
					Message:      fmt.Sprintf("已写入 redis.conf，但在线热更新失败（%v），重启 Redis 后生效", err),
				}, nil
			}
			appliedLive = true
		}
		msg := "已写入 redis.conf"
		if appliedLive {
			msg = "已同步写入 redis.conf 并在线热更新密码"
		}
		return PasswordResetResult{
			User:        "default",
			Password:    form.RequirePass,
			AppliedLive: appliedLive,
			Message:     msg,
		}, nil

	case "minio":
		trimmed := strings.TrimSpace(newPassword)
		if len(trimmed) < 8 {
			return PasswordResetResult{}, fmt.Errorf("MinIO 管理员密码至少需要 8 位字符")
		}
		form, err := ReadFormConfig(inst)
		if err != nil {
			return PasswordResetResult{}, err
		}
		form.RootPassword = trimmed
		if err := WriteFormConfig(inst, form); err != nil {
			return PasswordResetResult{}, err
		}
		user := form.RootUser
		if user == "" {
			user = "minioadmin"
		}
		msg := "已更新 minio.env 密码，下次启动生效"
		if isRunning {
			msg = "已更新 minio.env 密码，请重启 MinIO 实例使其生效"
		}
		return PasswordResetResult{
			User:         user,
			Password:     trimmed,
			AppliedLive:  false,
			NeedsRestart: isRunning,
			Message:      msg,
		}, nil

	default:
		return PasswordResetResult{}, fmt.Errorf("引擎 %s 暂不支持自动改密（本地默认免密运行）", inst.Engine)
	}
}

// BuildConnectionSnippets generates URI, JDBC, .env, and CLI strings for an instance.
func BuildConnectionSnippets(inst ResolvedInstance, form FormConfig, dbName string) ConnectionSnippets {
	host := resolveMySQLHost(inst.BindAddress)
	port := inst.Port
	user := strings.TrimSpace(inst.DefaultUser)
	pass := inst.DefaultPassword
	db := strings.TrimSpace(dbName)

	switch inst.Engine {
	case "mysql", "mariadb":
		if user == "" {
			user = "root"
		}
		if db == "" {
			db = "app_db"
		}
		authPart := url.User(user).String()
		if pass != "" {
			authPart = url.UserPassword(user, pass).String()
		}
		scheme := "mysql"
		jdbcDriver := "mysql"
		cliExe := "mysql"
		if inst.Engine == "mariadb" {
			jdbcDriver = "mariadb"
			cliExe = "mariadb"
		}
		uri := fmt.Sprintf("%s://%s@%s:%d/%s?charset=utf8mb4", scheme, authPart, host, port, db)
		jdbc := fmt.Sprintf("jdbc:%s://%s:%d/%s?useUnicode=true&characterEncoding=utf8&useSSL=false", jdbcDriver, host, port, db)
		env := strings.Join([]string{
			fmt.Sprintf("DB_CONNECTION=%s", inst.Engine),
			fmt.Sprintf("DB_HOST=%s", host),
			fmt.Sprintf("DB_PORT=%d", port),
			fmt.Sprintf("DB_DATABASE=%s", db),
			fmt.Sprintf("DB_USERNAME=%s", user),
			fmt.Sprintf("DB_PASSWORD=%s", pass),
			fmt.Sprintf("DATABASE_URL=%s", uri),
		}, "\n")
		cli := fmt.Sprintf("%s -h %s -P %d -u %s", cliExe, host, port, user)
		if pass != "" {
			cli += " -p"
		}
		return ConnectionSnippets{
			Engine: inst.Engine, Host: host, Port: port, User: user, Password: pass, Database: db,
			URI: uri, JDBC: jdbc, Env: env, CLI: cli,
		}

	case "postgresql":
		if user == "" {
			user = "postgres"
		}
		if db == "" {
			db = "postgres"
		}
		authPart := url.User(user).String()
		if pass != "" {
			authPart = url.UserPassword(user, pass).String()
		}
		uri := fmt.Sprintf("postgresql://%s@%s:%d/%s?sslmode=disable", authPart, host, port, db)
		jdbc := fmt.Sprintf("jdbc:postgresql://%s:%d/%s", host, port, db)
		env := strings.Join([]string{
			"DB_CONNECTION=pgsql",
			fmt.Sprintf("DB_HOST=%s", host),
			fmt.Sprintf("DB_PORT=%d", port),
			fmt.Sprintf("DB_DATABASE=%s", db),
			fmt.Sprintf("DB_USERNAME=%s", user),
			fmt.Sprintf("DB_PASSWORD=%s", pass),
			fmt.Sprintf("DATABASE_URL=%s", uri),
		}, "\n")
		cli := fmt.Sprintf("psql -h %s -p %d -U %s -d %s", host, port, user, db)
		return ConnectionSnippets{
			Engine: inst.Engine, Host: host, Port: port, User: user, Password: pass, Database: db,
			URI: uri, JDBC: jdbc, Env: env, CLI: cli,
		}

	case "mongodb":
		if db == "" {
			db = "app_db"
		}
		authPrefix := ""
		if user != "" && pass != "" {
			authPrefix = url.UserPassword(user, pass).String() + "@"
		}
		uri := fmt.Sprintf("mongodb://%s%s:%d/%s", authPrefix, host, port, db)
		env := strings.Join([]string{
			fmt.Sprintf("MONGO_HOST=%s", host),
			fmt.Sprintf("MONGO_PORT=%d", port),
			fmt.Sprintf("MONGO_DATABASE=%s", db),
			fmt.Sprintf("MONGO_URI=%s", uri),
		}, "\n")
		return ConnectionSnippets{
			Engine: inst.Engine, Host: host, Port: port, User: user, Password: pass, Database: db,
			URI: uri, Env: env, CLI: fmt.Sprintf("mongosh %s", uri),
		}

	case "redis":
		if pass == "" {
			pass = form.RequirePass
		}
		if user == "" {
			user = "default"
		}
		uri := fmt.Sprintf("redis://%s:%d/0", host, port)
		if pass != "" {
			uri = fmt.Sprintf("redis://:%s@%s:%d/0", url.QueryEscape(pass), host, port)
		}
		env := strings.Join([]string{
			fmt.Sprintf("REDIS_HOST=%s", host),
			fmt.Sprintf("REDIS_PORT=%d", port),
			fmt.Sprintf("REDIS_PASSWORD=%s", pass),
			fmt.Sprintf("REDIS_URL=%s", uri),
		}, "\n")
		cli := fmt.Sprintf("redis-cli -h %s -p %d", host, port)
		if pass != "" {
			cli += fmt.Sprintf(" -a %s", pass)
		}
		return ConnectionSnippets{
			Engine: inst.Engine, Host: host, Port: port, User: user, Password: pass, Database: "0",
			URI: uri, Env: env, CLI: cli,
		}

	case "minio":
		if user == "" {
			user = form.RootUser
		}
		if user == "" {
			user = "minioadmin"
		}
		if pass == "" {
			pass = form.RootPassword
		}
		if pass == "" {
			pass = "minioadmin"
		}
		consolePort := form.ConsolePort
		if consolePort <= 0 {
			consolePort = port + 1
		}
		endpoint := fmt.Sprintf("http://%s:%d", host, port)
		consoleURL := fmt.Sprintf("http://%s:%d", host, consolePort)
		env := strings.Join([]string{
			fmt.Sprintf("MINIO_ENDPOINT=%s", endpoint),
			fmt.Sprintf("MINIO_ACCESS_KEY=%s", user),
			fmt.Sprintf("MINIO_SECRET_KEY=%s", pass),
			fmt.Sprintf("MINIO_CONSOLE_URL=%s", consoleURL),
		}, "\n")
		return ConnectionSnippets{
			Engine: inst.Engine, Host: host, Port: port, User: user, Password: pass,
			URI: endpoint, Env: env, CLI: fmt.Sprintf("mc alias set local %s %s %s", endpoint, user, pass),
		}

	case "nginx", "apache", "tomcat":
		endpoint := fmt.Sprintf("http://%s:%d", host, port)
		if port == 80 {
			endpoint = fmt.Sprintf("http://%s", host)
		}
		prefix := strings.ToUpper(inst.Engine)
		env := strings.Join([]string{
			fmt.Sprintf("%s_HOST=%s", prefix, host),
			fmt.Sprintf("%s_PORT=%d", prefix, port),
			fmt.Sprintf("%s_URL=%s", prefix, endpoint),
		}, "\n")
		return ConnectionSnippets{
			Engine: inst.Engine, Host: host, Port: port,
			URI: endpoint, Env: env, CLI: endpoint,
		}

	default:
		return ConnectionSnippets{Engine: inst.Engine, Host: host, Port: port}
	}
}

func execMySQLStatement(ctx context.Context, inst ResolvedInstance, port int, password, stmt string) error {
	mysqlExe := resolveMySQLClientExe(inst)
	if mysqlExe == "" {
		return fmt.Errorf("未找到 mysql.exe / mariadb.exe 客户端")
	}
	extraFile, cleanup, err := createTempMySQLAuthFile(password)
	if err != nil {
		return err
	}
	defer cleanup()

	qCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		qCtx,
		mysqlExe,
		"--defaults-extra-file="+extraFile,
		"--protocol=TCP",
		"-h", resolveMySQLHost(inst.BindAddress),
		"-P", strconv.Itoa(port),
		"-u", "root",
	)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.Stdin = strings.NewReader(stmt + "\n")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderrBuf.String())
		if detail == "" {
			detail = strings.TrimSpace(stdoutBuf.String())
		}
		return fmt.Errorf("执行 SQL 失败: %w (%s)", err, detail)
	}
	return nil
}

func execPostgresStatement(ctx context.Context, inst ResolvedInstance, port int, password, stmt string) error {
	psqlExe := filepath.Join(inst.ResolvedInstallPath, "bin", "psql.exe")
	if !fileExists(psqlExe) {
		return fmt.Errorf("未找到 psql.exe: %s", psqlExe)
	}

	qCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		qCtx,
		psqlExe,
		"-h", resolveMySQLHost(inst.BindAddress),
		"-p", strconv.Itoa(port),
		"-U", "postgres",
		"-d", "postgres",
		"-v", "ON_ERROR_STOP=1",
	)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.Stdin = strings.NewReader(stmt + "\n")
	if password != "" {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderrBuf.String())
		if detail == "" {
			detail = strings.TrimSpace(stdoutBuf.String())
		}
		return fmt.Errorf("执行 PostgreSQL 语句失败: %w (%s)", err, detail)
	}
	return nil
}

func applyMySQLRootPassword(
	ctx context.Context,
	inst ResolvedInstance,
	port int,
	authPassword string,
	newPassword string,
	skipGrantTables bool,
) error {
	mysqlExe := resolveMySQLClientExe(inst)
	if mysqlExe == "" {
		return fmt.Errorf("未找到 mysql.exe / mariadb.exe 客户端")
	}

	args := []string{}
	if !skipGrantTables {
		extraFile, cleanup, err := createTempMySQLAuthFile(authPassword)
		if err != nil {
			return err
		}
		defer cleanup()
		args = append(args, "--defaults-extra-file="+extraFile)
	}
	args = append(args,
		"--protocol=TCP",
		"-h", "127.0.0.1",
		"-P", strconv.Itoa(port),
		"-u", "root",
		"-N", "-B",
		"-e", "FLUSH PRIVILEGES; SELECT Host FROM mysql.user WHERE User='root';",
	)

	qCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	queryCmd := exec.CommandContext(qCtx, mysqlExe, args...)
	queryCmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	queryCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	var stdoutBuf, stderrBuf bytes.Buffer
	queryCmd.Stdout = &stdoutBuf
	queryCmd.Stderr = &stderrBuf

	if err := queryCmd.Run(); err != nil {
		detail := strings.TrimSpace(stderrBuf.String())
		if detail == "" {
			detail = strings.TrimSpace(stdoutBuf.String())
		}
		return fmt.Errorf("连接 %s 查询 root 账户失败: %v (%s)", inst.Engine, err, detail)
	}

	hosts := make([]string, 0)
	scanner := bufio.NewScanner(bytes.NewReader(stdoutBuf.Bytes()))
	for scanner.Scan() {
		h := strings.TrimSpace(scanner.Text())
		if h != "" {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		hosts = []string{"localhost"}
	}

	escapedPass := escapeMySQLStringLiteral(newPassword)
	var stmts []string
	if skipGrantTables {
		stmts = append(stmts, "FLUSH PRIVILEGES;")
	}
	for _, h := range hosts {
		stmts = append(stmts, fmt.Sprintf("ALTER USER 'root'@'%s' IDENTIFIED BY '%s';", escapeMySQLStringLiteral(h), escapedPass))
	}
	stmts = append(stmts, "FLUSH PRIVILEGES;")

	if skipGrantTables {
		applyCmd := exec.CommandContext(
			qCtx,
			mysqlExe,
			"--protocol=TCP",
			"-h", "127.0.0.1",
			"-P", strconv.Itoa(port),
			"-u", "root",
		)
		applyCmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
		applyCmd.Stdin = strings.NewReader(strings.Join(stmts, "\n") + "\n")
		applyCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
		var out2, err2 bytes.Buffer
		applyCmd.Stdout = &out2
		applyCmd.Stderr = &err2
		if err := applyCmd.Run(); err != nil {
			return fmt.Errorf("更新 root 密码失败: %w (%s)", err, strings.TrimSpace(err2.String()))
		}
		return nil
	}

	return execMySQLStatement(ctx, inst, port, authPassword, strings.Join(stmts, " "))
}

func resetMySQLRootPasswordOffline(ctx context.Context, inst ResolvedInstance, newPassword string) error {
	if !fileExists(inst.ExePath) {
		return fmt.Errorf("未找到服务程序: %s", inst.ExePath)
	}
	adp, err := GetAdapter(inst.Engine)
	if err != nil {
		return err
	}
	if _, err := adp.EnsureInitialized(ctx, inst, nil); err != nil {
		return err
	}
	if err := adp.PrepareConfigBeforeStart(inst); err != nil {
		return err
	}

	freePort, err := findFreeLocalPort()
	if err != nil {
		return err
	}

	tmpPid := filepath.Join(os.TempDir(), fmt.Sprintf("dm-reset-%s.pid", inst.ID))
	_ = os.Remove(tmpPid)
	defer os.Remove(tmpPid)

	cmd := exec.CommandContext(
		ctx,
		inst.ExePath,
		"--defaults-file="+inst.ResolvedConfigPath,
		"--skip-grant-tables",
		fmt.Sprintf("--port=%d", freePort),
		"--bind-address=127.0.0.1",
		"--pid-file="+tmpPid,
	)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动临时离线改密实例失败: %w", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	if err := waitLocalTCPReady(ctx, freePort, 15*time.Second); err != nil {
		return fmt.Errorf("临时 %s 实例就绪超时: %w", inst.Engine, err)
	}

	if err := applyMySQLRootPassword(ctx, inst, freePort, "", newPassword, true); err != nil {
		return err
	}

	adminExe := resolveMySQLAdminExe(inst)
	if adminExe != "" {
		stopCtx, stopCancel := context.WithTimeout(ctx, 6*time.Second)
		defer stopCancel()
		stopArgs := make([]string, 0, 8)
		if newPassword != "" {
			if extraFile, cleanup, aErr := createTempMySQLAuthFile(newPassword); aErr == nil {
				defer cleanup()
				stopArgs = append(stopArgs, "--defaults-extra-file="+extraFile)
			}
		}
		stopArgs = append(stopArgs, "--protocol=TCP", "-h", "127.0.0.1", "-P", strconv.Itoa(freePort), "-u", "root", "shutdown")
		stopCmd := exec.CommandContext(stopCtx, adminExe, stopArgs...)
		stopCmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
		stopCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
		_ = stopCmd.Run()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
	}
	return nil
}

func resetPostgresPasswordOffline(ctx context.Context, inst ResolvedInstance, newPassword string) error {
	if !fileExists(inst.ExePath) {
		return fmt.Errorf("未找到 PostgreSQL 主程序: %s", inst.ExePath)
	}
	adp, err := GetAdapter("postgresql")
	if err != nil {
		return err
	}
	if _, err := adp.EnsureInitialized(ctx, inst, nil); err != nil {
		return err
	}
	if err := adp.PrepareConfigBeforeStart(inst); err != nil {
		return err
	}

	hbaPath := filepath.Join(inst.ResolvedDataPath, "pg_hba.conf")
	origHBA, readErr := os.ReadFile(hbaPath)
	if readErr == nil {
		trustHBA := "# Temporary local trust for password reset\nhost all all 127.0.0.1/32 trust\nhost all all ::1/128 trust\n"
		if writeErr := config.WriteFileAtomic(hbaPath, []byte(trustHBA), 0o644); writeErr != nil {
			return writeErr
		}
		defer func() {
			_ = config.WriteFileAtomic(hbaPath, origHBA, 0o644)
		}()
	}

	freePort, err := findFreeLocalPort()
	if err != nil {
		return err
	}

	cmd := exec.Command(
		inst.ExePath,
		"-D", inst.ResolvedDataPath,
		"-c", "config_file="+inst.ResolvedConfigPath,
		"-p", strconv.Itoa(freePort),
		"-h", "127.0.0.1",
	)
	cmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动临时 PostgreSQL 改密进程失败: %w", err)
	}
	defer func() {
		pgCtl := filepath.Join(inst.ResolvedInstallPath, "bin", "pg_ctl.exe")
		if fileExists(pgCtl) {
			stopCmd := exec.Command(pgCtl, "-D", inst.ResolvedDataPath, "-m", "fast", "-w", "stop")
			stopCmd.Dir = filepath.Join(inst.ResolvedInstallPath, "bin")
			stopCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
			_ = stopCmd.Run()
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	if err := waitLocalTCPReady(ctx, freePort, 15*time.Second); err != nil {
		return fmt.Errorf("临时 PostgreSQL 就绪超时: %w", err)
	}

	stmt := fmt.Sprintf("ALTER USER postgres WITH PASSWORD '%s';", escapeSQLSingleQuote(newPassword))
	if newPassword == "" {
		stmt = "ALTER USER postgres WITH PASSWORD NULL;"
	}
	return execPostgresStatement(ctx, inst, freePort, "", stmt)
}

func resolveMySQLAdminExe(inst ResolvedInstance) string {
	binDir := filepath.Join(inst.ResolvedInstallPath, "bin")
	if inst.Engine == "mariadb" {
		return findFirstExisting(filepath.Join(binDir, "mariadb-admin.exe"), filepath.Join(binDir, "mysqladmin.exe"))
	}
	return findFirstExisting(filepath.Join(binDir, "mysqladmin.exe"), filepath.Join(binDir, "mariadb-admin.exe"))
}

func setRedisRuntimePassword(host string, port int, oldPass, newPass string) error {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))

	reader := bufio.NewReader(conn)
	if strings.TrimSpace(oldPass) != "" {
		if _, err := fmt.Fprintf(conn, "*2\r\n$4\r\nAUTH\r\n$%d\r\n%s\r\n", len(oldPass), oldPass); err != nil {
			return err
		}
		line, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "+OK") {
			return fmt.Errorf("旧密码校验失败: %s", strings.TrimSpace(line))
		}
	}

	cmdStr := fmt.Sprintf("*4\r\n$6\r\nCONFIG\r\n$3\r\nSET\r\n$11\r\nrequirepass\r\n$%d\r\n%s\r\n", len(newPass), newPass)
	if _, err := conn.Write([]byte(cmdStr)); err != nil {
		return err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+OK") {
		return fmt.Errorf("Redis 返回错误: %s", strings.TrimSpace(line))
	}
	return nil
}

func findFreeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("无法分配空闲端口")
	}
	return addr.Port, nil
}

func waitLocalTCPReady(ctx context.Context, port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(180 * time.Millisecond)
	}
	return fmt.Errorf("端口 %d 未就绪", port)
}
