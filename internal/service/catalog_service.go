package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/catalog"
	"datamanager/internal/config"
	"datamanager/internal/downloader"
)

// CatalogItemView enriches a catalog item with local installation count.
type CatalogItemView struct {
	catalog.Item
	InstalledCount int `json:"installedCount"`
}

// InstallPathSuggestion provides default custom-path suggestions and disk checks for the install modal.
type InstallPathSuggestion struct {
	CatalogID         string                `json:"catalogId"`
	DefaultName       string                `json:"defaultName"`
	DefaultInstallDir string                `json:"defaultInstallDir"`
	DefaultDataDir    string                `json:"defaultDataDir"`
	DefaultPort       int                   `json:"defaultPort"`
	PathValidation    config.PathValidation `json:"pathValidation"`
}

// InstallPackageRequest specifies user-confirmed target paths and instance parameters.
type InstallPackageRequest struct {
	CatalogID     string `json:"catalogId"`
	Name          string `json:"name"`
	InstallDir    string `json:"installDir"`
	CustomDataDir string `json:"customDataDir"`
	Port          int    `json:"port"`
	BindAddress   string `json:"bindAddress"`
}

type activeInstallTask struct {
	progress downloader.ProgressEvent
	cancel   context.CancelFunc
}

// CatalogService handles online package discovery, custom-path installation, and cancellation.
type CatalogService struct {
	paths         config.AppPaths
	catalogStore  *catalog.Store
	settingsStore *config.SettingsStore
	instStore     *config.InstancesStore
	onListChanged func()

	mu         sync.RWMutex
	tasks      map[string]*activeInstallTask
	emitProgFn func(downloader.ProgressEvent)
}

// NewCatalogService creates a CatalogService.
func NewCatalogService(
	paths config.AppPaths,
	catalogStore *catalog.Store,
	settingsStore *config.SettingsStore,
	instStore *config.InstancesStore,
	onListChanged func(),
	emitProgFn func(downloader.ProgressEvent),
) *CatalogService {
	return &CatalogService{
		paths:         paths,
		catalogStore:  catalogStore,
		settingsStore: settingsStore,
		instStore:     instStore,
		onListChanged: onListChanged,
		emitProgFn:    emitProgFn,
		tasks:         make(map[string]*activeInstallTask),
	}
}

// MirrorProbeResult describes reachability and latency of a catalog item's download source.
type MirrorProbeResult struct {
	CatalogID   string `json:"catalogId"`
	DisplayName string `json:"displayName"`
	Engine      string `json:"engine"`
	URL         string `json:"url"`
	Reachable   bool   `json:"reachable"`
	LatencyMs   int64  `json:"latencyMs"`
	StatusCode  int    `json:"statusCode"`
	Error       string `json:"error"`
}

// ProbeCatalogMirrors concurrently measures HEAD reachability and latency across catalog entries.
func (s *CatalogService) ProbeCatalogMirrors() []MirrorProbeResult {
	items := s.catalogStore.List()
	results := make([]MirrorProbeResult, len(items))
	var clientTimeout = 4 * time.Second
	var proxyCfg config.ProxyConfig
	if s.settingsStore != nil {
		proxyCfg = s.settingsStore.Get().Proxy
	}
	client := downloader.NewHTTPClient(proxyCfg, clientTimeout)

	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		go func(idx int, it catalog.Item) {
			defer wg.Done()
			res := MirrorProbeResult{
				CatalogID:   it.ID,
				DisplayName: it.DisplayName,
				Engine:      it.Engine,
			}
			if len(it.URLs) == 0 {
				res.Error = "未配置源地址"
				results[idx] = res
				return
			}

			var lastErr string
			for _, rawURL := range it.URLs {
				res.URL = rawURL
				ctx, cancel := context.WithTimeout(context.Background(), clientTimeout)
				req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
				if err != nil {
					cancel()
					lastErr = err.Error()
					continue
				}
				req.Header.Set("User-Agent", downloader.DefaultUserAgent)
				if strings.Contains(strings.ToLower(rawURL), "apachelounge.com") {
					req.Header.Set("Referer", "https://www.apachelounge.com/download/")
				}
				start := time.Now()
				resp, err := client.Do(req)
				elapsed := time.Since(start).Milliseconds()
				cancel()
				if err != nil {
					lastErr = err.Error()
					continue
				}
				_ = resp.Body.Close()
				res.StatusCode = resp.StatusCode
				res.LatencyMs = elapsed
				if resp.StatusCode >= 200 && resp.StatusCode < 400 {
					res.Reachable = true
					res.Error = ""
					results[idx] = res
					return
				}
				lastErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
			}
			res.Error = lastErr
			results[idx] = res
		}(i, item)
	}
	wg.Wait()
	return results
}

// ListCatalog returns all catalog items annotated with current installed counts.
func (s *CatalogService) ListCatalog() []CatalogItemView {
	items := s.catalogStore.List()
	instances := s.instStore.List()

	views := make([]CatalogItemView, 0, len(items))
	for _, item := range items {
		cnt := 0
		for _, inst := range instances {
			if inst.Engine == item.Engine && inst.Version == item.Version {
				cnt++
			}
		}
		views = append(views, CatalogItemView{
			Item:           item,
			InstalledCount: cnt,
		})
	}
	return views
}

// RefreshCatalog reloads the catalog from remote URL (if configured) or embedded defaults.
func (s *CatalogService) RefreshCatalog() ([]CatalogItemView, error) {
	st := s.settingsStore.Get()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if _, err := s.catalogStore.Refresh(ctx, st.CatalogSourceURL, st.Proxy); err != nil {
		return s.ListCatalog(), err
	}
	return s.ListCatalog(), nil
}

// SuggestInstallPaths returns suggested install/data paths under current defaultInstallDir.
func (s *CatalogService) SuggestInstallPaths(catalogID string) (InstallPathSuggestion, error) {
	item, ok := s.catalogStore.FindByID(catalogID)
	if !ok {
		return InstallPathSuggestion{}, fmt.Errorf("未找到软件包: %s", catalogID)
	}

	baseDir := s.settingsStore.ResolvedDefaultInstallDir()
	folderName := fmt.Sprintf("%s-%s", item.Engine, item.Version)
	targetInstall := filepath.Join(baseDir, folderName)

	// Avoid colliding with an already occupied folder name.
	if info, err := os.Stat(targetInstall); err == nil && info.IsDir() {
		if entries, readErr := os.ReadDir(targetInstall); readErr == nil && len(entries) > 0 {
			for idx := 2; idx <= 20; idx++ {
				cand := filepath.Join(baseDir, fmt.Sprintf("%s-%d", folderName, idx))
				if _, sErr := os.Stat(cand); os.IsNotExist(sErr) {
					targetInstall = cand
					break
				}
			}
		}
	}

	return InstallPathSuggestion{
		CatalogID:         item.ID,
		DefaultName:       item.DisplayName,
		DefaultInstallDir: targetInstall,
		DefaultDataDir:    defaultDataDirForEngine(item.Engine, targetInstall),
		DefaultPort:       item.DefaultPort,
		PathValidation:    config.ValidatePath(s.paths.AppRoot, targetInstall),
	}, nil
}

func defaultDataDirForEngine(engine, installDir string) string {
	switch engine {
	case "nginx":
		return filepath.Join(installDir, "html")
	case "apache":
		return filepath.Join(installDir, "htdocs")
	case "tomcat":
		return filepath.Join(installDir, "webapps")
	default:
		return filepath.Join(installDir, "data")
	}
}

// StartInstall validates target paths and starts an asynchronous download + extraction + registration task.
func (s *CatalogService) StartInstall(req InstallPackageRequest) (string, error) {
	item, ok := s.catalogStore.FindByID(req.CatalogID)
	if !ok {
		return "", fmt.Errorf("未找到软件包: %s", req.CatalogID)
	}

	rawInstall := strings.TrimSpace(req.InstallDir)
	if rawInstall == "" {
		return "", fmt.Errorf("请指定安装目录")
	}
	resolvedInstall := config.ResolvePath(s.paths.AppRoot, rawInstall)
	pathVal := config.ValidatePath(s.paths.AppRoot, resolvedInstall)
	if pathVal.Error != "" || !pathVal.Writable {
		return "", fmt.Errorf("目标安装目录不可用: %s", pathVal.Error)
	}

	if entries, err := os.ReadDir(resolvedInstall); err == nil && len(entries) > 0 {
		return "", fmt.Errorf("目标目录非空（%s），请选择一个空目录或新目录名", resolvedInstall)
	}

	if item.SizeBytes > 0 && pathVal.FreeBytes > 0 && pathVal.FreeBytes < uint64(item.SizeBytes)*3 {
		return "", fmt.Errorf("目标磁盘剩余空间不足（至少需要约 %.1f MB 用于解压）", float64(item.SizeBytes*3)/(1024*1024))
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = item.DisplayName
	}
	port := req.Port
	if port <= 0 || port > 65535 {
		port = item.DefaultPort
	}
	bindAddr := strings.TrimSpace(req.BindAddress)
	if bindAddr == "" {
		bindAddr = "127.0.0.1"
	}

	resolvedData := defaultDataDirForEngine(item.Engine, resolvedInstall)
	if customData := strings.TrimSpace(req.CustomDataDir); customData != "" {
		resolvedData = config.ResolvePath(s.paths.AppRoot, customData)
	}

	taskID := newTaskID()
	ctx, cancel := context.WithCancel(context.Background())

	initial := downloader.ProgressEvent{
		TaskID:     taskID,
		CatalogID:  item.ID,
		Name:       name,
		InstallDir: resolvedInstall,
		Stage:      "downloading",
		TotalBytes: item.SizeBytes,
		Message:    fmt.Sprintf("正在连接下载源（%s）...", item.Version),
	}

	s.mu.Lock()
	s.tasks[taskID] = &activeInstallTask{
		progress: initial,
		cancel:   cancel,
	}
	s.mu.Unlock()
	s.emitProgress(initial)

	go s.runInstallTask(ctx, cancel, taskID, item, name, resolvedInstall, resolvedData, port, bindAddr)
	return taskID, nil
}

// CancelInstall cancels an in-flight download or extraction task.
func (s *CatalogService) CancelInstall(taskID string) error {
	s.mu.RLock()
	t, ok := s.tasks[taskID]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("未找到任务: %s", taskID)
	}
	t.cancel()
	return nil
}

// ListTasks returns snapshots of tracked download/install tasks.
func (s *CatalogService) ListTasks() []downloader.ProgressEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]downloader.ProgressEvent, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t.progress)
	}
	return out
}

func (s *CatalogService) runInstallTask(
	ctx context.Context,
	cancel context.CancelFunc,
	taskID string,
	item catalog.Item,
	name string,
	resolvedInstall string,
	resolvedData string,
	port int,
	bindAddr string,
) {
	defer cancel()
	isExePkg := isSingleExePackage(item)
	downloadExt := ".zip"
	if isExePkg {
		downloadExt = ".exe"
	}
	dlPath := filepath.Join(s.paths.DownloadsDir, taskID+downloadExt)
	installSucceeded := false
	installTouched := false
	defer func() {
		_ = os.Remove(dlPath)
		_ = os.Remove(dlPath + ".tmp")
		if installTouched && !installSucceeded {
			_ = os.RemoveAll(resolvedInstall)
		}
	}()

	updateProgress := func(ev downloader.ProgressEvent) {
		s.mu.Lock()
		if t, ok := s.tasks[taskID]; ok {
			t.progress = ev
		}
		s.mu.Unlock()
		s.emitProgress(ev)
	}

	failTask := func(err error) {
		stage := "failed"
		msg := err.Error()
		if errors.Is(err, context.Canceled) {
			stage = "cancelled"
			msg = "已取消下载并清理临时文件"
		}
		updateProgress(downloader.ProgressEvent{
			TaskID:     taskID,
			CatalogID:  item.ID,
			Name:       name,
			InstallDir: resolvedInstall,
			Stage:      stage,
			Message:    msg,
			Error:      msg,
		})
	}

	client := downloader.NewHTTPClient(s.settingsStore.Get().Proxy, 0)
	err := downloader.DownloadWithFallback(
		ctx,
		client,
		item.URLs,
		dlPath,
		item.SizeBytes,
		item.SHA256,
		func(downloaded, total, speed int64) {
			pct := 0.0
			if total > 0 {
				pct = float64(downloaded) * 100.0 / float64(total)
				if pct > 100 {
					pct = 100
				}
			}
			dlMsg := "正在下载绿色压缩包..."
			if isExePkg {
				dlMsg = "正在下载单文件绿色可执行程序..."
			}
			updateProgress(downloader.ProgressEvent{
				TaskID:     taskID,
				CatalogID:  item.ID,
				Name:       name,
				InstallDir: resolvedInstall,
				Stage:      "downloading",
				Downloaded: downloaded,
				TotalBytes: total,
				Percent:    pct,
				SpeedBytes: speed,
				Message:    dlMsg,
			})
		},
	)
	if err != nil {
		failTask(err)
		return
	}

	if isExePkg {
		updateProgress(downloader.ProgressEvent{
			TaskID:     taskID,
			CatalogID:  item.ID,
			Name:       name,
			InstallDir: resolvedInstall,
			Stage:      "extracting",
			Percent:    100,
			Message:    "下载完成，正在校验并部署可执行文件...",
		})
		installTouched = true
		if err := installSingleExe(dlPath, resolvedInstall, resolveSingleExeFilename(item)); err != nil {
			failTask(err)
			return
		}
	} else {
		updateProgress(downloader.ProgressEvent{
			TaskID:     taskID,
			CatalogID:  item.ID,
			Name:       name,
			InstallDir: resolvedInstall,
			Stage:      "extracting",
			Percent:    100,
			Message:    "下载完成，正在安全解压到目标目录...",
		})

		installTouched = true
		if err := downloader.ExtractZipSafe(ctx, dlPath, resolvedInstall, item.StripTopDir); err != nil {
			failTask(err)
			return
		}
	}

	updateProgress(downloader.ProgressEvent{
		TaskID:     taskID,
		CatalogID:  item.ID,
		Name:       name,
		InstallDir: resolvedInstall,
		Stage:      "registering",
		Percent:    100,
		Message:    "解压完成，正在识别并注册服务实例...",
	})

	detected, err := adapter.InspectLocalDirectory(s.paths.AppRoot, resolvedInstall, item.Engine)
	if err != nil {
		failTask(fmt.Errorf("解压成功但未识别到可执行程序: %w", err))
		return
	}

	inst := config.ServiceInstance{
		ID:          newInstanceID(item.Engine),
		Name:        name,
		Engine:      item.Engine,
		Version:     item.Version,
		Source:      "downloaded",
		InstallPath: detected.InstallDir,
		DataPath:    resolvedData,
		ConfigPath:  detected.SuggestedConfigPath,
		LogPath:     detected.SuggestedLogPath,
		Port:        port,
		BindAddress: bindAddr,
		Initialized: detected.Initialized,
		CreatedAt:   time.Now().Format(time.RFC3339),
	}

	if _, err := s.instStore.Add(inst); err != nil {
		failTask(fmt.Errorf("注册实例失败: %w", err))
		return
	}
	installSucceeded = true

	if s.onListChanged != nil {
		s.onListChanged()
	}

	updateProgress(downloader.ProgressEvent{
		TaskID:     taskID,
		CatalogID:  item.ID,
		Name:       name,
		InstallDir: resolvedInstall,
		Stage:      "completed",
		Percent:    100,
		Message:    fmt.Sprintf("%s 安装完成，已加入“服务管理”", name),
	})
}

func (s *CatalogService) emitProgress(ev downloader.ProgressEvent) {
	s.mu.RLock()
	fn := s.emitProgFn
	s.mu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

func newTaskID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("dl_%d_%s", time.Now().Unix(), hex.EncodeToString(b))
}

func isSingleExePackage(item catalog.Item) bool {
	if strings.EqualFold(strings.TrimSpace(item.PackageFormat), "exe") {
		return true
	}
	for _, u := range item.URLs {
		lower := strings.ToLower(u)
		if strings.HasSuffix(lower, ".exe") || strings.Contains(lower, ".exe/download") {
			return true
		}
	}
	return false
}

func resolveSingleExeFilename(item catalog.Item) string {
	if name := strings.TrimSpace(item.BinaryName); name != "" {
		return filepath.Base(name)
	}
	if strings.EqualFold(item.Engine, "minio") {
		return "minio.exe"
	}
	return item.Engine + ".exe"
}

func installSingleExe(srcExePath string, installDir string, targetName string) error {
	if err := downloader.VerifyPEExecutable(srcExePath); err != nil {
		return err
	}
	if err := config.EnsureDir(installDir); err != nil {
		return err
	}
	src, err := os.Open(srcExePath)
	if err != nil {
		return fmt.Errorf("打开已下载二进制失败: %w", err)
	}
	defer src.Close()

	dst := filepath.Join(installDir, targetName)
	tmp, err := os.CreateTemp(installDir, ".dm-exe-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时目标文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入二进制文件失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("落盘二进制文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("部署可执行文件失败: %w", err)
	}
	cleanupTmp = false
	return nil
}
