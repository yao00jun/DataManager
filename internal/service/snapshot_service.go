package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
	"datamanager/internal/process"
)

// CloneInstanceRequest configures cloning an existing managed instance.
type CloneInstanceRequest struct {
	SourceInstanceID string `json:"sourceInstanceId"`
	NewName          string `json:"newName"`
	NewPort          int    `json:"newPort"`
	WithData         bool   `json:"withData"`
	TargetParentDir  string `json:"targetParentDir"`
}

// InstanceSnapshot describes a saved baseline DataDir snapshot for quick rollback.
type InstanceSnapshot struct {
	ID         string `json:"id"`
	InstanceID string `json:"instanceId"`
	Label      string `json:"label"`
	FileName   string `json:"fileName"`
	FilePath   string `json:"filePath"`
	SizeBytes  int64  `json:"sizeBytes"`
	CreatedAt  string `json:"createdAt"`
}

// CloneInstance duplicates an existing instance's runtime binaries/config (and optionally DataDir) onto a free port.
func (s *InstanceService) CloneInstance(req CloneInstanceRequest) (config.InstanceView, error) {
	src, ok := s.store.GetByID(req.SourceInstanceID)
	if !ok {
		return config.InstanceView{}, fmt.Errorf("未找到源实例: %s", req.SourceInstanceID)
	}

	if req.WithData && s.procMgr != nil && s.procMgr.Snapshot(src.ID).Status != process.StatusStopped {
		return config.InstanceView{}, fmt.Errorf("带数据完整克隆前，请先停止源实例「%s」", src.Name)
	}

	srcResolved := adapter.ResolveInstance(s.paths, src)
	if !dirExists(srcResolved.ResolvedInstallPath) {
		return config.InstanceView{}, fmt.Errorf("源实例安装目录不存在: %s", srcResolved.ResolvedInstallPath)
	}

	newName := strings.TrimSpace(req.NewName)
	if newName == "" {
		newName = src.Name + " (副本)"
	}

	usedPorts := make(map[int]bool)
	for _, item := range s.store.List() {
		usedPorts[item.Port] = true
		if item.Engine == "tomcat" {
			if f, fErr := adapter.ReadFormConfig(s.resolveInstance(item)); fErr == nil && f.ShutdownPort > 0 {
				usedPorts[f.ShutdownPort] = true
			}
		}
	}

	newPort := req.NewPort
	if newPort <= 0 || newPort > 65535 {
		picked, err := pickNextAvailablePort(src.Port+1, usedPorts)
		if err != nil {
			return config.InstanceView{}, err
		}
		newPort = picked
	}
	usedPorts[newPort] = true

	parentDir := strings.TrimSpace(req.TargetParentDir)
	if parentDir == "" {
		if st := s.settingsStore.Get(); st.DefaultInstallDir != "" {
			parentDir = config.ResolvePath(s.paths.AppRoot, st.DefaultInstallDir)
		} else {
			parentDir = s.paths.DefaultServicesDir
		}
	} else {
		parentDir = config.ResolvePath(s.paths.AppRoot, parentDir)
	}
	if err := config.EnsureDir(parentDir); err != nil {
		return config.InstanceView{}, err
	}

	slug := fmt.Sprintf("%s-%d-%d", src.Engine, newPort, time.Now().Unix()%10000)
	dstInstall := filepath.Join(parentDir, slug)
	if _, err := os.Stat(dstInstall); err == nil {
		dstInstall = filepath.Join(parentDir, fmt.Sprintf("%s-%d", slug, time.Now().UnixNano()%1000))
	}

	skipAbs := ""
	if !req.WithData {
		skipAbs = filepath.Clean(srcResolved.ResolvedDataPath)
	}
	if err := copyDirectoryFiltered(srcResolved.ResolvedInstallPath, dstInstall, skipAbs); err != nil {
		_ = os.RemoveAll(dstInstall)
		return config.InstanceView{}, fmt.Errorf("复制安装目录失败: %w", err)
	}

	dataRel := "data"
	if isSubPath(srcResolved.ResolvedInstallPath, srcResolved.ResolvedDataPath) {
		if r, rErr := filepath.Rel(srcResolved.ResolvedInstallPath, srcResolved.ResolvedDataPath); rErr == nil {
			dataRel = r
		}
	}
	dstData := filepath.Join(dstInstall, dataRel)
	if req.WithData && !isSubPath(srcResolved.ResolvedInstallPath, srcResolved.ResolvedDataPath) {
		if err := copyDirectoryFiltered(srcResolved.ResolvedDataPath, dstData, ""); err != nil {
			_ = os.RemoveAll(dstInstall)
			return config.InstanceView{}, fmt.Errorf("复制独立数据目录失败: %w", err)
		}
	} else if !req.WithData {
		if err := config.EnsureDir(dstData); err != nil {
			_ = os.RemoveAll(dstInstall)
			return config.InstanceView{}, err
		}
	}

	// Preserve relative config & log filenames inside dstInstall
	cfgRel := filepath.Base(srcResolved.ResolvedConfigPath)
	if isSubPath(srcResolved.ResolvedInstallPath, srcResolved.ResolvedConfigPath) {
		if r, rErr := filepath.Rel(srcResolved.ResolvedInstallPath, srcResolved.ResolvedConfigPath); rErr == nil {
			cfgRel = r
		}
	}
	dstConfig := filepath.Join(dstInstall, cfgRel)

	logRel := filepath.Join("logs", src.Engine+".log")
	if isSubPath(srcResolved.ResolvedInstallPath, srcResolved.ResolvedLogPath) {
		if r, rErr := filepath.Rel(srcResolved.ResolvedInstallPath, srcResolved.ResolvedLogPath); rErr == nil {
			logRel = r
		}
	}
	dstLog := filepath.Join(dstInstall, logRel)
	_ = config.EnsureDir(filepath.Dir(dstLog))

	newID := "inst_" + randomShortHex()
	cloned := config.ServiceInstance{
		ID:              newID,
		Name:            newName,
		Engine:          src.Engine,
		Version:         src.Version,
		Source:          "imported",
		InstallPath:     dstInstall,
		DataPath:        dstData,
		ConfigPath:      dstConfig,
		LogPath:         dstLog,
		Port:            newPort,
		BindAddress:     src.BindAddress,
		DefaultUser:     src.DefaultUser,
		DefaultPassword: src.DefaultPassword,
		Initialized:     req.WithData && src.Initialized,
	}

	dstResolved := adapter.ResolveInstance(s.paths, cloned)
	if adp, err := adapter.GetAdapter(cloned.Engine); err == nil {
		if form, fErr := adapter.ReadFormConfig(srcResolved); fErr == nil {
			form.Port = newPort
			if cloned.Engine == "minio" {
				form.ConsolePort = newPort + 1
			}
			if cloned.Engine == "tomcat" {
				baseShutdown := form.ShutdownPort
				if baseShutdown <= 0 {
					baseShutdown = 8005
				}
				usedPorts[baseShutdown] = true
				if shPort, sErr := pickNextAvailablePort(baseShutdown+1, usedPorts); sErr == nil {
					form.ShutdownPort = shPort
					usedPorts[shPort] = true
				}
			}
			if wErr := adapter.WriteFormConfig(dstResolved, form); wErr != nil {
				_ = os.RemoveAll(dstInstall)
				return config.InstanceView{}, fmt.Errorf("写入克隆配置失败: %w", wErr)
			}
		}
		if pErr := adp.PrepareConfigBeforeStart(dstResolved); pErr != nil {
			_ = os.RemoveAll(dstInstall)
			return config.InstanceView{}, fmt.Errorf("初始化克隆实例配置失败: %w", pErr)
		}
	}

	added, err := s.store.Add(cloned)
	if err != nil {
		_ = os.RemoveAll(dstInstall)
		return config.InstanceView{}, err
	}
	s.notifyListChanged()
	return s.toView(added), nil
}

// CreateSnapshot captures a baseline zip snapshot of an instance's DataPath for future instant rollback.
func (s *InstanceService) CreateSnapshot(instanceID string, label string) (InstanceSnapshot, error) {
	inst, ok := s.store.GetByID(instanceID)
	if !ok {
		return InstanceSnapshot{}, fmt.Errorf("未找到指定实例: %s", instanceID)
	}
	if s.procMgr != nil && s.procMgr.Snapshot(instanceID).Status != process.StatusStopped {
		return InstanceSnapshot{}, fmt.Errorf("创建数据基线快照前请先停止「%s」，确保落盘数据完整一致", inst.Name)
	}

	resolved := adapter.ResolveInstance(s.paths, inst)
	if !dirExists(resolved.ResolvedDataPath) {
		return InstanceSnapshot{}, fmt.Errorf("数据目录不存在（可能尚未初始化）: %s", resolved.ResolvedDataPath)
	}

	snapDir := s.snapshotDirFor(inst.ID)
	if err := config.EnsureDir(snapDir); err != nil {
		return InstanceSnapshot{}, err
	}

	cleanLabel := strings.TrimSpace(label)
	if cleanLabel == "" {
		cleanLabel = "基线快照 " + time.Now().Format("01-02 15:04")
	}

	snapID := "snap_" + time.Now().Format("20060102_150405") + "_" + randomShortHex()[:4]
	fileName := snapID + ".zip"
	zipPath := filepath.Join(snapDir, fileName)

	size, err := adapter.ZipDirectory(resolved.ResolvedDataPath, zipPath)
	if err != nil {
		return InstanceSnapshot{}, err
	}

	snap := InstanceSnapshot{
		ID:         snapID,
		InstanceID: inst.ID,
		Label:      cleanLabel,
		FileName:   fileName,
		FilePath:   zipPath,
		SizeBytes:  size,
		CreatedAt:  time.Now().Format("2006-01-02 15:04:05"),
	}

	list := s.readSnapshotIndex(inst.ID)
	list = append([]InstanceSnapshot{snap}, list...)
	if err := s.writeSnapshotIndex(inst.ID, list); err != nil {
		_ = os.Remove(zipPath)
		return InstanceSnapshot{}, err
	}
	return snap, nil
}

// ListSnapshots lists saved baseline snapshots for an instance ordered newest-first.
func (s *InstanceService) ListSnapshots(instanceID string) []InstanceSnapshot {
	if strings.TrimSpace(instanceID) == "" {
		return []InstanceSnapshot{}
	}
	list := s.readSnapshotIndex(instanceID)
	valid := make([]InstanceSnapshot, 0, len(list))
	for _, item := range list {
		if _, err := os.Stat(item.FilePath); err == nil {
			valid = append(valid, item)
		}
	}
	sort.Slice(valid, func(i, j int) bool {
		return valid[i].CreatedAt > valid[j].CreatedAt
	})
	return valid
}

// RestoreSnapshot stops-checks and rolls back an instance's DataPath to a previously captured snapshot.
func (s *InstanceService) RestoreSnapshot(instanceID string, snapshotID string) error {
	inst, ok := s.store.GetByID(instanceID)
	if !ok {
		return fmt.Errorf("未找到指定实例: %s", instanceID)
	}
	if s.procMgr != nil && s.procMgr.Snapshot(instanceID).Status != process.StatusStopped {
		return fmt.Errorf("回滚快照前请先停止「%s」", inst.Name)
	}

	list := s.readSnapshotIndex(instanceID)
	var target *InstanceSnapshot
	for i := range list {
		if list[i].ID == snapshotID {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("未找到指定快照: %s", snapshotID)
	}

	resolved := adapter.ResolveInstance(s.paths, inst)
	if err := adapter.RestoreDirectoryFromZip(target.FilePath, resolved.ResolvedDataPath); err != nil {
		return err
	}
	inst.Initialized = true
	if _, err := s.store.Update(inst); err != nil {
		return fmt.Errorf("快照目录已恢复，但更新实例状态失败: %w", err)
	}
	s.notifyListChanged()
	return nil
}

// DeleteSnapshot removes a baseline snapshot archive and its metadata entry.
func (s *InstanceService) DeleteSnapshot(instanceID string, snapshotID string) error {
	list := s.readSnapshotIndex(instanceID)
	next := make([]InstanceSnapshot, 0, len(list))
	var removed *InstanceSnapshot
	for i := range list {
		if list[i].ID == snapshotID {
			removed = &list[i]
			continue
		}
		next = append(next, list[i])
	}
	if removed == nil {
		return fmt.Errorf("未找到指定快照: %s", snapshotID)
	}
	_ = os.Remove(removed.FilePath)
	return s.writeSnapshotIndex(instanceID, next)
}

func (s *InstanceService) snapshotDirFor(instanceID string) string {
	base := filepath.Join(s.paths.AppRoot, "backups")
	if s.settingsStore != nil {
		if b := strings.TrimSpace(s.settingsStore.Get().DefaultBackupDir); b != "" {
			base = config.ResolvePath(s.paths.AppRoot, b)
		}
	}
	return filepath.Join(base, "snapshots", sanitizeFilePart(instanceID))
}

func (s *InstanceService) readSnapshotIndex(instanceID string) []InstanceSnapshot {
	idxPath := filepath.Join(s.snapshotDirFor(instanceID), "snapshots.json")
	raw, err := os.ReadFile(idxPath)
	if err != nil {
		return []InstanceSnapshot{}
	}
	var list []InstanceSnapshot
	if err := json.Unmarshal(raw, &list); err != nil || list == nil {
		return []InstanceSnapshot{}
	}
	return list
}

func (s *InstanceService) writeSnapshotIndex(instanceID string, list []InstanceSnapshot) error {
	dir := s.snapshotDirFor(instanceID)
	if err := config.EnsureDir(dir); err != nil {
		return err
	}
	idxPath := filepath.Join(dir, "snapshots.json")
	return config.WriteJSONAtomic(idxPath, list)
}

func pickNextAvailablePort(startPort int, used map[int]bool) (int, error) {
	if startPort < 1024 {
		startPort = 1024
	}
	for p := startPort; p <= 65535; p++ {
		if used[p] {
			continue
		}
		chk := process.CheckPort("127.0.0.1", p)
		if !chk.InUse {
			return p, nil
		}
	}
	return 0, fmt.Errorf("未找到可用的空闲端口")
}

func isSubPath(parent, child string) bool {
	p := filepath.Clean(parent) + string(os.PathSeparator)
	c := filepath.Clean(child)
	return strings.HasPrefix(strings.ToLower(c), strings.ToLower(p))
}

func copyDirectoryFiltered(srcDir, dstDir, skipExactDir string) error {
	cleanedSrc := filepath.Clean(srcDir)
	cleanedDst := filepath.Clean(dstDir)
	cleanedSkip := ""
	if skipExactDir != "" {
		cleanedSkip = filepath.Clean(skipExactDir)
	}

	return filepath.WalkDir(cleanedSrc, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cleanedSkip != "" && strings.EqualFold(filepath.Clean(path), cleanedSkip) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		nameLower := strings.ToLower(d.Name())
		if nameLower == "mongod.lock" || strings.HasSuffix(nameLower, ".pid") {
			return nil
		}

		rel, rErr := filepath.Rel(cleanedSrc, path)
		if rErr != nil {
			return rErr
		}
		target := filepath.Join(cleanedDst, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return copySingleFile(path, target)
	})
}

func copySingleFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func randomShortHex() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
