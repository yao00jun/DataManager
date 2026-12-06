package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
	"datamanager/internal/process"
)

// AttachPolicyStore attaches a BackupPoliciesStore for scheduled backups and retention cleanup.
func AttachPolicyStore(s *BackupService, ps *config.BackupPoliciesStore) {
	if s != nil {
		s.policyStore = ps
	}
}

func isZipArchiveEngine(engine string) bool {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "mongodb", "minio", "nginx", "apache", "tomcat":
		return true
	default:
		return false
	}
}

// BackupDataZip exports the DataPath of a MongoDB, MinIO, or Web server instance as a .zip archive.
func (s *BackupService) BackupDataZip(instanceID string, outputDir string) (BackupRecord, error) {
	inst, ok := s.instStore.GetByID(instanceID)
	if !ok {
		return BackupRecord{}, fmt.Errorf("未找到指定实例: %s", instanceID)
	}
	if !isZipArchiveEngine(inst.Engine) {
		return BackupRecord{}, fmt.Errorf("目录归档备份仅支持 MongoDB / MinIO / Web 服务器实例")
	}
	if inst.Engine == "mongodb" && s.procMgr != nil && s.procMgr.Snapshot(instanceID).Status == process.StatusRunning {
		return BackupRecord{}, fmt.Errorf("MongoDB 正在运行中，请先停止实例再执行冷数据归档（避免 WiredTiger 文件锁冲突）")
	}

	resolved := adapter.ResolveInstance(s.paths, inst)
	outDir := s.resolveInstanceBackupDir(outputDir, inst)
	verTag := sanitizeVersionPart(inst.Version)
	prefix := fmt.Sprintf("%s_%d", inst.Engine, inst.Port)
	if verTag != "" {
		prefix = fmt.Sprintf("%s_%s_%d", inst.Engine, verTag, inst.Port)
	}
	fileName := fmt.Sprintf("%s_%s.zip", prefix, time.Now().Format("20060102_150405"))
	outPath := filepath.Join(outDir, fileName)

	size, err := adapter.ZipDirectory(resolved.ResolvedDataPath, outPath)
	if err != nil {
		return BackupRecord{}, err
	}

	return BackupRecord{
		FileName:  fileName,
		FilePath:  outPath,
		SizeBytes: size,
		ModTime:   time.Now().Format("2006-01-02 15:04:05"),
		Kind:      "zip",
	}, nil
}

// RestoreDataZip restores a MongoDB or MinIO instance's DataPath from a .zip backup archive.
func (s *BackupService) RestoreDataZip(instanceID string, filePath string) error {
	inst, ok := s.instStore.GetByID(instanceID)
	if !ok {
		return fmt.Errorf("未找到指定实例: %s", instanceID)
	}
	if !isZipArchiveEngine(inst.Engine) {
		return fmt.Errorf("目录归档还原仅支持 MongoDB / MinIO / Web 服务器实例")
	}
	if s.procMgr != nil && s.procMgr.Snapshot(instanceID).Status != process.StatusStopped {
		return fmt.Errorf("还原数据目录前请先停止「%s」", inst.Name)
	}

	resolved := adapter.ResolveInstance(s.paths, inst)
	return adapter.RestoreDirectoryFromZip(filePath, resolved.ResolvedDataPath)
}

// GetBackupPolicy returns the scheduled backup and retention policy for an instance.
func (s *BackupService) GetBackupPolicy(instanceID string) config.BackupPolicy {
	if s.policyStore == nil {
		return config.DefaultBackupPolicy(instanceID)
	}
	return s.policyStore.Get(instanceID)
}

// SaveBackupPolicy persists the scheduled backup and retention policy for an instance.
func (s *BackupService) SaveBackupPolicy(policy config.BackupPolicy) (config.BackupPolicy, error) {
	if s.policyStore == nil {
		return policy, fmt.Errorf("备份策略存储未初始化")
	}
	existing := s.policyStore.Get(policy.InstanceID)
	if policy.LastBackupAt == "" {
		policy.LastBackupAt = existing.LastBackupAt
	}
	if policy.LastStatus == "" {
		policy.LastStatus = existing.LastStatus
	}
	if policy.LastError == "" {
		policy.LastError = existing.LastError
	}
	return s.policyStore.Save(policy)
}

// RunBackupNow executes a one-click backup for any of the 6 engines and prunes old backups per MaxKeep.
func (s *BackupService) RunBackupNow(instanceID string, outputDir string) (BackupRecord, error) {
	inst, ok := s.instStore.GetByID(instanceID)
	if !ok {
		return BackupRecord{}, fmt.Errorf("未找到指定实例: %s", instanceID)
	}

	var (
		rec BackupRecord
		err error
	)
	switch inst.Engine {
	case "mysql", "mariadb", "postgresql":
		rec, err = s.ExportMySQL(ExportMySQLRequest{
			InstanceID:   instanceID,
			CompressGzip: true,
			OutputDir:    outputDir,
		})
	case "redis":
		rec, err = s.BackupRedis(instanceID, outputDir)
	case "mongodb", "minio", "nginx", "apache", "tomcat":
		rec, err = s.BackupDataZip(instanceID, outputDir)
	default:
		err = fmt.Errorf("暂不支持引擎 %s 自动备份", inst.Engine)
	}

	if s.policyStore != nil {
		pol := s.policyStore.Get(instanceID)
		pol.LastBackupAt = time.Now().Format(time.RFC3339)
		if err != nil {
			pol.LastStatus = "error"
			pol.LastError = err.Error()
		} else {
			pol.LastStatus = "ok"
			pol.LastError = ""
			if pol.MaxKeep > 0 {
				_, _ = s.PruneInstanceBackups(outputDir, instanceID, pol.MaxKeep)
			}
		}
		_, _ = s.policyStore.Save(pol)
	} else if err == nil {
		// No policy store configured, skip retention update.
	}

	return rec, err
}

// PruneInstanceBackups deletes old backups beyond maxKeep for the specified instance.
func (s *BackupService) PruneInstanceBackups(dirPath string, instanceID string, maxKeep int) (int, error) {
	if maxKeep <= 0 || instanceID == "" {
		return 0, nil
	}
	records, err := s.ListBackups(dirPath, instanceID)
	if err != nil {
		return 0, err
	}
	if len(records) <= maxKeep {
		return 0, nil
	}

	removed := 0
	for _, oldRec := range records[maxKeep:] {
		if delErr := os.Remove(oldRec.FilePath); delErr == nil {
			removed++
		}
	}
	return removed, nil
}

// OnBeforeStop checks whether backupOnStop is enabled for the instance and runs an auto-backup.
func (s *BackupService) OnBeforeStop(instanceID string) {
	if s.policyStore == nil || s.instStore == nil {
		return
	}
	pol := s.policyStore.Get(instanceID)
	if !pol.BackupOnStop {
		return
	}
	inst, ok := s.instStore.GetByID(instanceID)
	if !ok {
		return
	}
	// MongoDB requires stopped state for zip snapshot; skip hot backup before stop.
	if inst.Engine == "mongodb" {
		return
	}
	_, _ = s.RunBackupNow(instanceID, "")
}

// StartBackupScheduler starts a lightweight minute-level ticker to execute due scheduled backups.
func StartBackupScheduler(ctx context.Context, s *BackupService) {
	if s == nil || s.policyStore == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.runDuePolicies(now)
			}
		}
	}()
}

func (s *BackupService) runDuePolicies(now time.Time) {
	if s.policyStore == nil || s.instStore == nil {
		return
	}
	for _, pol := range s.policyStore.List() {
		if !pol.Enabled || pol.IntervalHours <= 0 {
			continue
		}
		if pol.LastBackupAt != "" {
			if lastT, err := time.Parse(time.RFC3339, pol.LastBackupAt); err == nil {
				if now.Sub(lastT) < time.Duration(pol.IntervalHours)*time.Hour {
					continue
				}
			}
		}
		inst, ok := s.instStore.GetByID(pol.InstanceID)
		if !ok {
			continue
		}
		isRunning := s.procMgr != nil && s.procMgr.Snapshot(pol.InstanceID).Status == process.StatusRunning
		switch inst.Engine {
		case "mysql", "mariadb", "postgresql", "redis":
			if !isRunning {
				continue
			}
		case "mongodb":
			if isRunning {
				continue
			}
		}
		_, _ = s.RunBackupNow(pol.InstanceID, "")
	}
}
