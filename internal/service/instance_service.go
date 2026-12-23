package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
	"datamanager/internal/process"
	"datamanager/internal/winutil"
)

// ImportLocalRequest defines user-confirmed options when importing an existing portable folder.
type ImportLocalRequest struct {
	DirPath         string `json:"dirPath"`
	PreferredEngine string `json:"preferredEngine"` // "auto" | "mysql" | "redis"
	Name            string `json:"name"`
	Port            int    `json:"port"`
	BindAddress     string `json:"bindAddress"`
	CustomDataPath  string `json:"customDataPath"`
}

// UpdateInstanceRequest defines editable instance metadata.
type UpdateInstanceRequest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Port        int    `json:"port"`
	BindAddress string `json:"bindAddress"`
	DataPath    string `json:"dataPath"`
}

// InstanceConfigBundle holds both form and raw representations of an instance's config file.
type InstanceConfigBundle struct {
	ConfigPath string             `json:"configPath"`
	Form       adapter.FormConfig `json:"form"`
	Raw        string             `json:"raw"`
	IsRunning  bool               `json:"isRunning"`
}

// InstanceService manages registered portable MySQL and Redis instances and their lifecycles.
type InstanceService struct {
	paths          config.AppPaths
	store          *config.InstancesStore
	settingsStore  *config.SettingsStore
	procMgr        *process.ProcessManager
	onListChanged  func()
	beforeStopHook func(instanceID string)
}

// AttachBeforeStopHook registers an internal hook called before stopping a running instance (e.g. backupOnStop).
func AttachBeforeStopHook(s *InstanceService, fn func(instanceID string)) {
	if s != nil {
		s.beforeStopHook = fn
	}
}

// NewInstanceService creates an InstanceService backed by InstancesStore and ProcessManager.
func NewInstanceService(
	paths config.AppPaths,
	store *config.InstancesStore,
	settingsStore *config.SettingsStore,
	procMgr *process.ProcessManager,
	onListChanged func(),
) *InstanceService {
	return &InstanceService{
		paths:         paths,
		store:         store,
		settingsStore: settingsStore,
		procMgr:       procMgr,
		onListChanged: onListChanged,
	}
}

// ListInstances returns all registered instances with runtime-resolved paths and live status.
func (s *InstanceService) ListInstances() []config.InstanceView {
	items := s.store.List()
	views := make([]config.InstanceView, 0, len(items))
	for _, item := range items {
		views = append(views, s.toView(item))
	}
	return views
}

// RunningCount returns how many instances are currently active.
func (s *InstanceService) RunningCount() int {
	if s.procMgr == nil {
		return 0
	}
	return s.procMgr.RunningCount()
}

// CheckPort checks whether a port is currently occupied and returns owner PID/process info.
func (s *InstanceService) CheckPort(bindAddr string, port int) process.PortCheckResult {
	return process.CheckPort(bindAddr, port)
}

// InspectLocalDirectory previews a local folder before importing it as an instance.
func (s *InstanceService) InspectLocalDirectory(dirPath string, preferredEngine string) (adapter.DetectedInstall, error) {
	return adapter.InspectLocalDirectory(s.paths.AppRoot, dirPath, preferredEngine)
}

// ImportLocalInstance validates, registers, and persists an existing local MySQL/Redis folder.
func (s *InstanceService) ImportLocalInstance(req ImportLocalRequest) (config.InstanceView, error) {
	detected, err := adapter.InspectLocalDirectory(s.paths.AppRoot, req.DirPath, req.PreferredEngine)
	if err != nil {
		return config.InstanceView{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = detected.SuggestedName
	}

	port := req.Port
	if port <= 0 || port > 65535 {
		port = detected.SuggestedPort
	}

	bindAddr := strings.TrimSpace(req.BindAddress)
	if bindAddr == "" {
		bindAddr = "127.0.0.1"
	}

	dataPath := strings.TrimSpace(req.CustomDataPath)
	if dataPath == "" {
		dataPath = detected.SuggestedDataPath
	} else {
		dataPath = config.ResolvePath(s.paths.AppRoot, dataPath)
	}

	inst := config.ServiceInstance{
		ID:          newInstanceID(detected.Engine),
		Name:        name,
		Engine:      detected.Engine,
		Version:     detected.Version,
		Source:      "imported",
		InstallPath: detected.InstallDir,
		DataPath:    dataPath,
		ConfigPath:  detected.SuggestedConfigPath,
		LogPath:     detected.SuggestedLogPath,
		Port:        port,
		BindAddress: bindAddr,
		Initialized: detected.Initialized,
		CreatedAt:   time.Now().Format(time.RFC3339),
	}

	saved, err := s.store.Add(inst)
	if err != nil {
		return config.InstanceView{}, err
	}
	s.notifyListChanged()
	return s.toView(saved), nil
}

// UpdateInstance updates alias, port, bind address, or custom data path for an existing instance.
func (s *InstanceService) UpdateInstance(req UpdateInstanceRequest) (config.InstanceView, error) {
	existing, ok := s.store.GetByID(req.ID)
	if !ok {
		return config.InstanceView{}, fmt.Errorf("未找到指定实例: %s", req.ID)
	}

	if s.procMgr != nil {
		st := s.procMgr.Snapshot(existing.ID)
		if st.Status == process.StatusRunning || st.Status == process.StatusStarting {
			return config.InstanceView{}, fmt.Errorf("请先停止 %s 再修改基础路径或端口", existing.Name)
		}
	}

	if name := strings.TrimSpace(req.Name); name != "" {
		existing.Name = name
	}
	if req.Port > 0 && req.Port <= 65535 {
		existing.Port = req.Port
	}
	if bind := strings.TrimSpace(req.BindAddress); bind != "" {
		existing.BindAddress = bind
	}
	if dp := strings.TrimSpace(req.DataPath); dp != "" {
		existing.DataPath = config.ResolvePath(s.paths.AppRoot, dp)
	}

	saved, err := s.store.Update(existing)
	if err != nil {
		return config.InstanceView{}, err
	}
	s.notifyListChanged()
	return s.toView(saved), nil
}

// StartInstance initializes (if needed), updates portable config paths, and starts the service.
func (s *InstanceService) StartInstance(id string) (config.InstanceView, error) {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return config.InstanceView{}, fmt.Errorf("未找到指定实例: %s", id)
	}
	adp, err := adapter.GetAdapter(existing.Engine)
	if err != nil {
		return s.toView(existing), err
	}

	resolved := s.resolveInstance(existing)
	checkPort := true
	if s.settingsStore != nil {
		checkPort = s.settingsStore.Get().AutoCheckPortBeforeStart
	}

	initializedNow, startErr := s.procMgr.Start(context.Background(), resolved, adp, checkPort)
	if initializedNow {
		existing.Initialized = true
		if updated, uErr := s.store.Update(existing); uErr == nil {
			existing = updated
		}
	}
	return s.toView(existing), startErr
}

// StopInstance gracefully stops a running service instance.
func (s *InstanceService) StopInstance(id string) (config.InstanceView, error) {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return config.InstanceView{}, fmt.Errorf("未找到指定实例: %s", id)
	}
	adp, err := adapter.GetAdapter(existing.Engine)
	if err != nil {
		return s.toView(existing), err
	}

	resolved := s.resolveInstance(existing)
	if s.beforeStopHook != nil && s.procMgr != nil && s.procMgr.Snapshot(id).Status == process.StatusRunning {
		s.beforeStopHook(id)
	}
	stopErr := s.procMgr.Stop(context.Background(), resolved, adp)
	return s.toView(existing), stopErr
}

// RestartInstance gracefully stops and starts an instance.
func (s *InstanceService) RestartInstance(id string) (config.InstanceView, error) {
	if _, err := s.StopInstance(id); err != nil {
		return config.InstanceView{}, err
	}
	return s.StartInstance(id)
}

// StopAllInstances gracefully stops all running instances before quitting.
func (s *InstanceService) StopAllInstances() {
	if s.procMgr == nil {
		return
	}
	s.procMgr.StopAll(context.Background(), func(id string) (adapter.ResolvedInstance, adapter.ServiceAdapter, bool) {
		inst, ok := s.store.GetByID(id)
		if !ok {
			return adapter.ResolvedInstance{}, nil, false
		}
		adp, err := adapter.GetAdapter(inst.Engine)
		if err != nil {
			return adapter.ResolvedInstance{}, nil, false
		}
		return s.resolveInstance(inst), adp, true
	})
}

func (s *InstanceService) resolveInstance(inst config.ServiceInstance) adapter.ResolvedInstance {
	resolved := adapter.ResolveInstance(s.paths, inst)
	if inst.Engine == "tomcat" && s.settingsStore != nil {
		resolved.JavaHome = s.settingsStore.Get().JavaHome
	}
	return resolved
}

func (s *InstanceService) instanceEnvToolDirs(inst config.ServiceInstance) (string, []string, error) {
	toolDir, err := resolveInstanceToolDir(s.paths, inst)
	if err != nil {
		return "", nil, err
	}
	dirs := []string{toolDir}
	if inst.Engine == "tomcat" && s.settingsStore != nil {
		if jdkHome, jErr := winutil.ResolveEffectiveJavaHome(s.settingsStore.Get().JavaHome); jErr == nil && jdkHome != "" {
			jdkBin := filepath.Join(jdkHome, "bin")
			if dirExists(jdkBin) {
				dirs = append(dirs, jdkBin)
			}
		}
	}
	return toolDir, dirs, nil
}

// RemoveInstance removes an instance record and optionally deletes its installation folder.
func (s *InstanceService) RemoveInstance(id string, deleteFiles bool) error {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return fmt.Errorf("未找到指定实例: %s", id)
	}

	if s.procMgr != nil {
		st := s.procMgr.Snapshot(id)
		if st.Status == process.StatusRunning || st.Status == process.StatusStarting || st.Status == process.StatusStopping {
			return fmt.Errorf("请先停止 %s 再移除", existing.Name)
		}
	}

	if deleteFiles {
		resolvedInstall := config.ResolvePath(s.paths.AppRoot, existing.InstallPath)
		if err := ensureSafeDeleteDir(s.paths.AppRoot, resolvedInstall); err != nil {
			return err
		}
		if err := os.RemoveAll(resolvedInstall); err != nil {
			return fmt.Errorf("删除本地文件失败: %w", err)
		}
	}

	if _, err := s.store.Remove(id); err != nil {
		return err
	}
	s.notifyListChanged()
	return nil
}

// OpenInstanceTerminal opens a Windows command prompt positioned at the instance tool directory with its PATH prepended.
func (s *InstanceService) OpenInstanceTerminal(id string) error {
	return s.OpenInstanceEnvTerminal(id, "cmd", "")
}

// GetInstanceEnvTerminalInfo returns the tool directory and ready-to-paste PATH snippets for an instance.
func (s *InstanceService) GetInstanceEnvTerminalInfo(id string) (EnvTerminalInfo, error) {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return EnvTerminalInfo{}, fmt.Errorf("未找到指定实例: %s", id)
	}
	toolDir, dirs, err := s.instanceEnvToolDirs(existing)
	if err != nil {
		return EnvTerminalInfo{}, err
	}
	return EnvTerminalInfo{
		Label:             fmt.Sprintf("%s (:%d)", existing.Name, existing.Port),
		WorkDir:           toolDir,
		ToolDirs:          dirs,
		PowerShellSnippet: buildShellPathSnippet(dirs, "powershell"),
		CMDSnippet:        buildShellPathSnippet(dirs, "cmd"),
	}, nil
}

// OpenInstanceEnvTerminal opens a CMD or PowerShell window with the instance tool directory prepended to PATH.
func (s *InstanceService) OpenInstanceEnvTerminal(id string, shell string, customWorkDir string) error {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return fmt.Errorf("未找到指定实例: %s", id)
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}

	toolDir, dirs, err := s.instanceEnvToolDirs(existing)
	if err != nil {
		return err
	}
	workDir := strings.TrimSpace(customWorkDir)
	if workDir == "" {
		workDir = toolDir
	} else {
		workDir = config.ResolvePath(s.paths.AppRoot, workDir)
		if !dirExists(workDir) {
			return fmt.Errorf("指定工作目录不存在: %s", workDir)
		}
	}

	label := fmt.Sprintf("%s (:%d)", existing.Name, existing.Port)
	cmd := buildEnvTerminalCmd(workDir, dirs, shell, existing.Name, []string{label})
	return cmd.Start()
}

// OpenInstanceClientCLI opens a terminal and launches mysql.exe or redis-cli.exe connected to the instance.
func (s *InstanceService) OpenInstanceClientCLI(id string) error {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return fmt.Errorf("未找到指定实例: %s", id)
	}
	resolved := s.resolveInstance(existing)
	if runtime.GOOS != "windows" {
		return fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}

	workDir, args, err := resolveClientCLIArgs(existing, resolved)
	if err != nil {
		return err
	}
	extraEnv := resolveClientCLIExtraEnv(existing, resolved)

	cmd := buildWindowsClientCLICmdWithEnv(workDir, args, extraEnv)
	return cmd.Start()
}

// GetInstanceConfig loads both structured FormConfig and raw config file contents for the Config Drawer.
func (s *InstanceService) GetInstanceConfig(id string) (InstanceConfigBundle, error) {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return InstanceConfigBundle{}, fmt.Errorf("未找到指定实例: %s", id)
	}
	resolved := s.resolveInstance(existing)
	form, err := adapter.ReadFormConfig(resolved)
	if err != nil {
		return InstanceConfigBundle{}, err
	}
	raw, err := adapter.ReadRawConfig(resolved)
	if err != nil {
		return InstanceConfigBundle{}, err
	}
	isRunning := false
	if s.procMgr != nil {
		st := s.procMgr.Snapshot(id)
		isRunning = st.Status == process.StatusRunning || st.Status == process.StatusStarting
	}
	return InstanceConfigBundle{
		ConfigPath: resolved.ResolvedConfigPath,
		Form:       form,
		Raw:        raw,
		IsRunning:  isRunning,
	}, nil
}

// SaveInstanceFormConfig writes structured configuration changes and syncs port/bindAddress metadata.
func (s *InstanceService) SaveInstanceFormConfig(id string, form adapter.FormConfig) (config.InstanceView, error) {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return config.InstanceView{}, fmt.Errorf("未找到指定实例: %s", id)
	}
	resolved := s.resolveInstance(existing)
	if err := adapter.WriteFormConfig(resolved, form); err != nil {
		return config.InstanceView{}, err
	}

	if form.Port > 0 && form.Port <= 65535 {
		existing.Port = form.Port
	}
	if strings.TrimSpace(form.BindAddress) != "" {
		existing.BindAddress = strings.TrimSpace(form.BindAddress)
	}
	saved, err := s.store.Update(existing)
	if err != nil {
		return config.InstanceView{}, err
	}
	s.notifyListChanged()
	return s.toView(saved), nil
}

// SaveInstanceRawConfig validates and saves raw configuration text and syncs port/bindAddress metadata.
func (s *InstanceService) SaveInstanceRawConfig(id string, rawContent string) (config.InstanceView, error) {
	existing, ok := s.store.GetByID(id)
	if !ok {
		return config.InstanceView{}, fmt.Errorf("未找到指定实例: %s", id)
	}
	resolved := s.resolveInstance(existing)
	port, bindAddr, err := adapter.SaveRawConfig(resolved, rawContent)
	if err != nil {
		return config.InstanceView{}, err
	}

	if port > 0 && port <= 65535 {
		existing.Port = port
	}
	if strings.TrimSpace(bindAddr) != "" {
		existing.BindAddress = strings.TrimSpace(bindAddr)
	}
	saved, err := s.store.Update(existing)
	if err != nil {
		return config.InstanceView{}, err
	}
	s.notifyListChanged()
	return s.toView(saved), nil
}

func resolveClientCLIArgs(existing config.ServiceInstance, resolved adapter.ResolvedInstance) (string, []string, error) {
	switch existing.Engine {
	case "mysql":
		workDir := filepath.Join(resolved.ResolvedInstallPath, "bin")
		mysqlExe := filepath.Join(workDir, "mysql.exe")
		if _, err := os.Stat(mysqlExe); err != nil {
			return "", nil, fmt.Errorf("未找到 mysql.exe 客户端: %s", mysqlExe)
		}
		return workDir, []string{"mysql.exe", "-h", "127.0.0.1", "-P", strconv.Itoa(existing.Port), "-u", "root"}, nil
	case "mariadb":
		workDir := filepath.Join(resolved.ResolvedInstallPath, "bin")
		exeName := "mariadb.exe"
		if _, err := os.Stat(filepath.Join(workDir, exeName)); err != nil {
			if _, mErr := os.Stat(filepath.Join(workDir, "mysql.exe")); mErr == nil {
				exeName = "mysql.exe"
			} else {
				return "", nil, fmt.Errorf("未找到 mariadb.exe 或 mysql.exe 客户端")
			}
		}
		return workDir, []string{exeName, "-h", "127.0.0.1", "-P", strconv.Itoa(existing.Port), "-u", "root"}, nil
	case "postgresql":
		workDir := filepath.Join(resolved.ResolvedInstallPath, "bin")
		psqlExe := filepath.Join(workDir, "psql.exe")
		if _, err := os.Stat(psqlExe); err != nil {
			return "", nil, fmt.Errorf("未找到 psql.exe 客户端: %s", psqlExe)
		}
		return workDir, []string{"psql.exe", "-h", "127.0.0.1", "-p", strconv.Itoa(existing.Port), "-U", "postgres", "-d", "postgres"}, nil
	case "mongodb":
		workDir := filepath.Join(resolved.ResolvedInstallPath, "bin")
		if _, err := os.Stat(workDir); err != nil {
			workDir = resolved.ResolvedInstallPath
		}
		if _, err := os.Stat(filepath.Join(workDir, "mongosh.exe")); err == nil {
			return workDir, []string{"mongosh.exe", "--host", "127.0.0.1", "--port", strconv.Itoa(existing.Port)}, nil
		}
		if _, err := os.Stat(filepath.Join(workDir, "mongo.exe")); err == nil {
			return workDir, []string{"mongo.exe", "--host", "127.0.0.1", "--port", strconv.Itoa(existing.Port)}, nil
		}
		return "", nil, fmt.Errorf("MongoDB 官方包自 6.0 起不再内置 mongosh.exe，请改用「环境终端」或安装 mongosh")
	case "minio":
		workDir := filepath.Dir(resolved.ExePath)
		mcExe := filepath.Join(workDir, "mc.exe")
		if _, err := os.Stat(mcExe); err == nil {
			return workDir, []string{"mc.exe", "--help"}, nil
		}
		return "", nil, fmt.Errorf("未找到 MinIO 客户端 mc.exe，请点击卡片上的控制台地址在浏览器管理，或使用「环境终端」")
	case "redis":
		workDir := filepath.Dir(resolved.ExePath)
		cliExe := filepath.Join(workDir, "redis-cli.exe")
		if _, err := os.Stat(cliExe); err != nil {
			return "", nil, fmt.Errorf("未找到 redis-cli.exe 客户端: %s", cliExe)
		}
		args := []string{"redis-cli.exe", "-h", "127.0.0.1", "-p", strconv.Itoa(existing.Port)}
		return workDir, args, nil
	case "nginx", "apache", "tomcat":
		return "", nil, fmt.Errorf("Web 服务器无需数据库 CLI，请点击卡片上的「打开访问」在浏览器中打开，或使用「环境终端」")
	default:
		return "", nil, fmt.Errorf("不支持的引擎: %s", existing.Engine)
	}
}

func buildWindowsTerminalCmd(workDir string) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
		CmdLine:    `cmd.exe /c start "DataManager 终端" cmd.exe`,
	}
	return cmd
}

func resolveClientCLIExtraEnv(existing config.ServiceInstance, resolved adapter.ResolvedInstance) []string {
	if existing.Engine != "redis" {
		return nil
	}
	if form, err := adapter.ReadFormConfig(resolved); err == nil && form.RequirePass != "" {
		return []string{"REDISCLI_AUTH=" + form.RequirePass}
	}
	return nil
}

func buildWindowsClientCLICmd(workDir string, clientArgs []string) *exec.Cmd {
	return buildWindowsClientCLICmdWithEnv(workDir, clientArgs, nil)
}

func buildWindowsClientCLICmdWithEnv(workDir string, clientArgs []string, extraEnv []string) *exec.Cmd {
	escaped := make([]string, len(clientArgs))
	for i, a := range clientArgs {
		escaped[i] = syscall.EscapeArg(a)
	}
	cmd := exec.Command("cmd.exe")
	cmd.Dir = workDir
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
		CmdLine:    fmt.Sprintf(`cmd.exe /c start "DataManager CLI" cmd.exe /K %s`, strings.Join(escaped, " ")),
	}
	return cmd
}

func (s *InstanceService) toView(inst config.ServiceInstance) config.InstanceView {
	resolved := s.resolveInstance(inst)

	status := process.StatusStopped
	pid := 0
	startedAt := ""
	lastError := ""
	if s.procMgr != nil {
		st := s.procMgr.Snapshot(inst.ID)
		status = st.Status
		pid = st.PID
		startedAt = st.StartedAt
		lastError = st.LastError
	}

	connStr := ""
	if adp, err := adapter.GetAdapter(inst.Engine); err == nil {
		connStr = adp.ConnectionString(resolved)
	}
	consoleURL := ""
	if inst.Engine == "minio" {
		consoleURL = adapter.MinIOConsoleURL(resolved)
	}

	return config.InstanceView{
		ServiceInstance:     inst,
		ResolvedInstallPath: resolved.ResolvedInstallPath,
		ResolvedDataPath:    resolved.ResolvedDataPath,
		ResolvedConfigPath:  resolved.ResolvedConfigPath,
		ResolvedLogPath:     resolved.ResolvedLogPath,
		IsPortableRelative:  config.IsPortableRelative(inst.InstallPath),
		InstallDirExists:    dirExists(resolved.ResolvedInstallPath),
		ExeExists:           adapter.ExeExistsForInstance(inst.Engine, resolved.ResolvedInstallPath),
		Status:              status,
		PID:                 pid,
		StartedAt:           startedAt,
		LastError:           lastError,
		ConnectionString:    connStr,
		ConsoleURL:          consoleURL,
	}
}

func (s *InstanceService) notifyListChanged() {
	if s.onListChanged != nil {
		s.onListChanged()
	}
}

func evalPathFollowParent(p string) string {
	cleaned := filepath.Clean(strings.TrimSpace(p))
	if cleaned == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(resolved)
	}
	parent := filepath.Dir(cleaned)
	if parent != cleaned {
		if resolvedParent, err := filepath.EvalSymlinks(parent); err == nil {
			return filepath.Clean(filepath.Join(resolvedParent, filepath.Base(cleaned)))
		}
	}
	return cleaned
}

func ensureSafeDeleteDir(appRoot, target string) error {
	cleaned := filepath.Clean(strings.TrimSpace(target))
	if cleaned == "" || cleaned == "." || cleaned == ".." || cleaned == string(filepath.Separator) || !filepath.IsAbs(cleaned) {
		return fmt.Errorf("拒绝删除危险或非绝对路径: %s", target)
	}
	resolvedTarget := evalPathFollowParent(cleaned)
	resolvedAppRoot := evalPathFollowParent(appRoot)

	vol := filepath.VolumeName(resolvedTarget)
	if vol != "" && (strings.EqualFold(resolvedTarget, vol) || strings.EqualFold(resolvedTarget, vol+string(filepath.Separator))) {
		return fmt.Errorf("拒绝删除磁盘根目录或共享根目录: %s", resolvedTarget)
	}
	if strings.EqualFold(resolvedTarget, resolvedAppRoot) {
		return fmt.Errorf("拒绝删除软件主目录: %s", resolvedTarget)
	}
	if resolvedAppRoot != "" && isSubPath(resolvedTarget, resolvedAppRoot) {
		return fmt.Errorf("拒绝删除软件主目录的上级祖先目录: %s", resolvedTarget)
	}

	protected := make([]string, 0, 8)
	for _, envKey := range []string{"SystemRoot", "WINDIR", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "USERPROFILE"} {
		if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
			protected = append(protected, evalPathFollowParent(val))
		}
	}
	if home := strings.TrimSpace(os.Getenv("USERPROFILE")); home != "" {
		protected = append(protected, evalPathFollowParent(filepath.Dir(home)))
	}
	for _, p := range protected {
		if p != "" && (strings.EqualFold(resolvedTarget, p) || isSubPath(resolvedTarget, p)) {
			return fmt.Errorf("拒绝删除系统或用户关键目录: %s", resolvedTarget)
		}
	}
	return nil
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func newInstanceID(engine string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("inst_%s_%d_%s", engine, time.Now().Unix(), hex.EncodeToString(b))
}
