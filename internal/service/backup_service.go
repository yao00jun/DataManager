package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
	"datamanager/internal/process"
)

// BackupRecord describes a generated or discovered SQL / RDB / Zip backup file.
type BackupRecord struct {
	FileName  string `json:"fileName"`
	FilePath  string `json:"filePath"`
	SizeBytes int64  `json:"sizeBytes"`
	ModTime   string `json:"modTime"`
	Kind      string `json:"kind"` // "sql" | "sql.gz" | "rdb" | "zip"
}

// ExportMySQLRequest defines UI parameters for exporting a MySQL backup.
type ExportMySQLRequest struct {
	InstanceID   string   `json:"instanceId"`
	Databases    []string `json:"databases"`
	SchemaOnly   bool     `json:"schemaOnly"`
	CompressGzip bool     `json:"compressGzip"`
	Password     string   `json:"password"`
	OutputDir    string   `json:"outputDir"`
}

// RestoreMySQLRequest defines UI parameters for restoring a SQL dump into MySQL.
type RestoreMySQLRequest struct {
	InstanceID string `json:"instanceId"`
	FilePath   string `json:"filePath"`
	TargetDB   string `json:"targetDb"`
	Password   string `json:"password"`
}

// BackupService exposes SQL dump/restore, Redis RDB snapshot, data zip snapshot, and scheduled retention to the UI.
type BackupService struct {
	paths         config.AppPaths
	instStore     *config.InstancesStore
	settingsStore *config.SettingsStore
	procMgr       *process.ProcessManager
	policyStore   *config.BackupPoliciesStore
	mu            sync.RWMutex
	allowedDirs   map[string]bool
}

// NewBackupService creates a BackupService.
func NewBackupService(
	paths config.AppPaths,
	instStore *config.InstancesStore,
	settingsStore *config.SettingsStore,
	procMgr *process.ProcessManager,
) *BackupService {
	return &BackupService{
		paths:         paths,
		instStore:     instStore,
		settingsStore: settingsStore,
		procMgr:       procMgr,
		allowedDirs:   make(map[string]bool),
	}
}

// DefaultBackupDir returns the resolved absolute backup directory path.
func (s *BackupService) DefaultBackupDir() string {
	st := s.settingsStore.Get()
	if st.DefaultBackupDir == "" {
		return filepath.Join(s.paths.AppRoot, "backups")
	}
	return config.ResolvePath(s.paths.AppRoot, st.DefaultBackupDir)
}

// ListMySQLDatabases enumerates user and system databases on a running SQL instance (mysql/mariadb/postgresql).
func (s *BackupService) ListMySQLDatabases(instanceID string, password string) (adapter.MySQLDatabasesResult, error) {
	inst, resolved, err := s.requireRunningEngine(instanceID, "mysql", "mariadb", "postgresql")
	if err != nil {
		return adapter.MySQLDatabasesResult{}, err
	}
	effectivePass := resolveEffectivePassword(password, inst)
	if inst.Engine == "postgresql" {
		return adapter.ListPostgresDatabases(context.Background(), resolved, effectivePass)
	}
	return adapter.ListMySQLDatabases(context.Background(), resolved, effectivePass)
}

// ExportMySQL runs mysqldump/mariadb-dump/pg_dump on a running SQL instance into <outputDir>/<engine-version>.
func (s *BackupService) ExportMySQL(req ExportMySQLRequest) (BackupRecord, error) {
	inst, resolved, err := s.requireRunningEngine(req.InstanceID, "mysql", "mariadb", "postgresql")
	if err != nil {
		return BackupRecord{}, err
	}

	outDir := s.resolveInstanceBackupDir(req.OutputDir, inst)

	stamp := time.Now().Format("20060102_150405")
	scopeTag := "all_dbs"
	if len(req.Databases) == 1 {
		scopeTag = sanitizeFilePart(req.Databases[0])
	} else if len(req.Databases) > 1 {
		scopeTag = fmt.Sprintf("%d_dbs", len(req.Databases))
	}
	if req.SchemaOnly {
		scopeTag += "_schema"
	}

	ext := ".sql"
	kind := "sql"
	if req.CompressGzip {
		ext = ".sql.gz"
		kind = "sql.gz"
	}

	verTag := sanitizeVersionPart(inst.Version)
	prefix := fmt.Sprintf("%s_%d", inst.Engine, inst.Port)
	if verTag != "" {
		prefix = fmt.Sprintf("%s_%s_%d", inst.Engine, verTag, inst.Port)
	}
	fileName := fmt.Sprintf("%s_%s_%s%s", prefix, scopeTag, stamp, ext)
	outPath := filepath.Join(outDir, fileName)

	dumpOpts := adapter.DumpMySQLOptions{
		Databases:    req.Databases,
		SchemaOnly:   req.SchemaOnly,
		CompressGzip: req.CompressGzip,
		Password:     resolveEffectivePassword(req.Password, inst),
		OutputPath:   outPath,
	}
	var size int64
	if inst.Engine == "postgresql" {
		size, err = adapter.DumpPostgres(context.Background(), resolved, dumpOpts)
	} else {
		size, err = adapter.DumpMySQL(context.Background(), resolved, dumpOpts)
	}
	if err != nil {
		return BackupRecord{}, err
	}

	return BackupRecord{
		FileName:  fileName,
		FilePath:  outPath,
		SizeBytes: size,
		ModTime:   time.Now().Format("2006-01-02 15:04:05"),
		Kind:      kind,
	}, nil
}

// RestoreMySQL imports a .sql or .sql.gz file into a running SQL instance (mysql/mariadb/postgresql).
func (s *BackupService) RestoreMySQL(req RestoreMySQLRequest) error {
	inst, resolved, err := s.requireRunningEngine(req.InstanceID, "mysql", "mariadb", "postgresql")
	if err != nil {
		return err
	}
	opts := adapter.RestoreMySQLOptions{
		FilePath: req.FilePath,
		TargetDB: req.TargetDB,
		Password: resolveEffectivePassword(req.Password, inst),
	}
	if inst.Engine == "postgresql" {
		return adapter.RestorePostgres(context.Background(), resolved, opts)
	}
	return adapter.RestoreMySQL(context.Background(), resolved, opts)
}

// BackupRedis triggers BGSAVE on a running Redis instance and copies the RDB snapshot into <outputDir>/<engine-version>.
func (s *BackupService) BackupRedis(instanceID string, outputDir string) (BackupRecord, error) {
	inst, resolved, err := s.requireRunningEngine(instanceID, "redis")
	if err != nil {
		return BackupRecord{}, err
	}

	outDir := s.resolveInstanceBackupDir(outputDir, inst)

	verTag := sanitizeVersionPart(inst.Version)
	prefix := fmt.Sprintf("redis_%d", inst.Port)
	if verTag != "" {
		prefix = fmt.Sprintf("redis_%s_%d", verTag, inst.Port)
	}
	fileName := fmt.Sprintf("%s_%s.rdb", prefix, time.Now().Format("20060102_150405"))
	outPath := filepath.Join(outDir, fileName)

	size, err := adapter.BackupRedisRDB(context.Background(), resolved, outPath)
	if err != nil {
		return BackupRecord{}, err
	}

	return BackupRecord{
		FileName:  fileName,
		FilePath:  outPath,
		SizeBytes: size,
		ModTime:   time.Now().Format("2006-01-02 15:04:05"),
		Kind:      "rdb",
	}, nil
}

// InstanceBackupScopeName returns the isolated subdirectory name for an instance (e.g. "mysql-8.4.13.1").
func (s *BackupService) InstanceBackupScopeName(instanceID string) string {
	if s.instStore == nil || strings.TrimSpace(instanceID) == "" {
		return ""
	}
	inst, ok := s.instStore.GetByID(instanceID)
	if !ok {
		return ""
	}
	return s.instanceScopeDirName(inst)
}

// EffectiveBackupDir returns the resolved isolated backup directory path for an instance.
func (s *BackupService) EffectiveBackupDir(dirPath string, instanceID string) string {
	if s.instStore != nil && strings.TrimSpace(instanceID) != "" {
		if inst, ok := s.instStore.GetByID(instanceID); ok {
			return s.resolveInstanceBackupDir(dirPath, inst)
		}
	}
	return s.resolveBaseBackupDir(dirPath)
}

// ListBackups lists backup files strictly isolated per instance (software + version) when instanceID is provided.
// When instanceID is empty, it scans dirPath and its one-level subdirectories for all backup files.
func (s *BackupService) ListBackups(dirPath string, instanceID string) ([]BackupRecord, error) {
	baseDir := s.resolveBaseBackupDir(dirPath)

	scanDirs := make([]string, 0, 4)
	engineFilter := ""

	if strings.TrimSpace(instanceID) != "" && s.instStore != nil {
		inst, ok := s.instStore.GetByID(instanceID)
		if !ok {
			return []BackupRecord{}, nil
		}
		engineFilter = strings.ToLower(strings.TrimSpace(inst.Engine))
		scanDirs = append(scanDirs, s.resolveInstanceBackupDir(dirPath, inst))
	} else {
		scanDirs = append(scanDirs, baseDir)
		if entries, err := os.ReadDir(baseDir); err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					scanDirs = append(scanDirs, filepath.Join(baseDir, entry.Name()))
				}
			}
		}
	}

	records := make([]BackupRecord, 0)
	seen := make(map[string]bool)

	for _, dir := range scanDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			lower := strings.ToLower(name)
			kind := ""
			switch {
			case strings.HasSuffix(lower, ".sql.gz"):
				kind = "sql.gz"
			case strings.HasSuffix(lower, ".sql"):
				kind = "sql"
			case strings.HasSuffix(lower, ".rdb"):
				kind = "rdb"
			case strings.HasSuffix(lower, ".zip"):
				kind = "zip"
			default:
				continue
			}
			if (engineFilter == "mysql" || engineFilter == "mariadb" || engineFilter == "postgresql") && (kind == "rdb" || kind == "zip") {
				continue
			}
			if engineFilter == "redis" && kind != "rdb" {
				continue
			}
			if isZipArchiveEngine(engineFilter) && kind != "zip" {
				continue
			}

			fullPath := filepath.Clean(filepath.Join(dir, name))
			key := strings.ToLower(fullPath)
			if seen[key] {
				continue
			}
			seen[key] = true

			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			records = append(records, BackupRecord{
				FileName:  name,
				FilePath:  fullPath,
				SizeBytes: info.Size(),
				ModTime:   info.ModTime().Format("2006-01-02 15:04:05"),
				Kind:      kind,
			})
		}
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].ModTime > records[j].ModTime
	})
	return records, nil
}

func (s *BackupService) registerAllowedBackupDir(dir string) {
	resolved := evalPathFollowParent(dir)
	if resolved == "" {
		return
	}
	s.mu.Lock()
	if s.allowedDirs == nil {
		s.allowedDirs = make(map[string]bool)
	}
	s.allowedDirs[resolved] = true
	s.mu.Unlock()
}

func (s *BackupService) resolveBaseBackupDir(rawDir string) string {
	targetDir := strings.TrimSpace(rawDir)
	if targetDir == "" {
		base := s.DefaultBackupDir()
		s.registerAllowedBackupDir(base)
		return base
	}
	resolved := config.ResolvePath(s.paths.AppRoot, targetDir)
	s.registerAllowedBackupDir(resolved)
	return resolved
}

func (s *BackupService) resolveInstanceBackupDir(rawDir string, inst config.ServiceInstance) string {
	baseDir := s.resolveBaseBackupDir(rawDir)
	scope := s.instanceScopeDirName(inst)
	if scope == "" {
		return baseDir
	}
	if strings.EqualFold(filepath.Base(filepath.Clean(baseDir)), scope) {
		return baseDir
	}
	return filepath.Join(baseDir, scope)
}

func (s *BackupService) instanceScopeDirName(inst config.ServiceInstance) string {
	engine := strings.ToLower(strings.TrimSpace(inst.Engine))
	if engine == "" {
		engine = "service"
	}
	ver := sanitizeVersionPart(inst.Version)
	scope := engine
	if ver != "" && !strings.EqualFold(ver, "unknown") {
		scope = engine + "-" + ver
	} else if inst.ID != "" {
		scope = engine + "-" + sanitizeFilePart(inst.ID)
	}

	// If multiple instances share the exact same engine+version, isolate them by port and ID suffix too.
	if s.instStore != nil && ver != "" && !strings.EqualFold(ver, "unknown") {
		sameVerCount := 0
		for _, item := range s.instStore.List() {
			if strings.EqualFold(item.Engine, inst.Engine) && strings.EqualFold(sanitizeVersionPart(item.Version), ver) {
				sameVerCount++
			}
		}
		if sameVerCount > 1 && inst.ID != "" {
			suffix := sanitizeFilePart(inst.ID)
			if len(suffix) > 8 {
				suffix = suffix[len(suffix)-8:]
			}
			scope = fmt.Sprintf("%s-%d-%s", scope, inst.Port, suffix)
		}
	}
	return scope
}

// DeleteBackupFile deletes a backup file strictly inside an allowed backup directory.
func (s *BackupService) DeleteBackupFile(filePath string) error {
	cleaned := filepath.Clean(strings.TrimSpace(filePath))
	if cleaned == "" || !filepath.IsAbs(cleaned) {
		return fmt.Errorf("非法的备份文件路径: %s", filePath)
	}
	lower := strings.ToLower(cleaned)
	if !strings.HasSuffix(lower, ".sql") &&
		!strings.HasSuffix(lower, ".sql.gz") &&
		!strings.HasSuffix(lower, ".rdb") &&
		!strings.HasSuffix(lower, ".zip") {
		return fmt.Errorf("仅允许删除 .sql / .sql.gz / .rdb / .zip 备份文件")
	}

	resolvedTarget := evalPathFollowParent(cleaned)
	roots := []string{
		evalPathFollowParent(s.DefaultBackupDir()),
		evalPathFollowParent(filepath.Join(s.paths.AppRoot, "backups")),
	}
	s.mu.RLock()
	for d := range s.allowedDirs {
		roots = append(roots, d)
	}
	s.mu.RUnlock()

	allowed := false
	for _, root := range roots {
		if root != "" && isSubPath(root, resolvedTarget) {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("拒绝删除备份目录之外的文件: %s", cleaned)
	}
	return os.Remove(resolvedTarget)
}

func (s *BackupService) requireRunningEngine(instanceID string, allowedEngines ...string) (config.ServiceInstance, adapter.ResolvedInstance, error) {
	inst, ok := s.instStore.GetByID(instanceID)
	if !ok {
		return config.ServiceInstance{}, adapter.ResolvedInstance{}, fmt.Errorf("未找到指定实例: %s", instanceID)
	}
	allowed := false
	for _, eng := range allowedEngines {
		if inst.Engine == eng {
			allowed = true
			break
		}
	}
	if !allowed {
		return config.ServiceInstance{}, adapter.ResolvedInstance{}, fmt.Errorf("该操作仅支持 %s 实例", strings.Join(allowedEngines, "/"))
	}
	if s.procMgr != nil {
		st := s.procMgr.Snapshot(instanceID)
		if st.Status != process.StatusRunning {
			return config.ServiceInstance{}, adapter.ResolvedInstance{}, fmt.Errorf("请先启动 %s 再执行备份或还原", inst.Name)
		}
	}
	return inst, adapter.ResolveInstance(s.paths, inst), nil
}

func sanitizeFilePart(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "db"
	}
	return res
}

func sanitizeVersionPart(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "._-")
}
