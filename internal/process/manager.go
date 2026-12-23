package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
)

const (
	StatusStopped  = "stopped"
	StatusStarting = "starting"
	StatusRunning  = "running"
	StatusStopping = "stopping"
	StatusError    = "error"
)

// RuntimeState holds live execution state of one instance.
type RuntimeState struct {
	InstanceID string `json:"instanceId"`
	Status     string `json:"status"`
	PID        int    `json:"pid"`
	StartedAt  string `json:"startedAt"`
	LastError  string `json:"lastError"`
}

type managedProc struct {
	state      RuntimeState
	dataDir    string
	pidFile    string
	cmd        *exec.Cmd
	job        *JobHandle
	exitCh     chan struct{}
	exitErr    error
	stdoutPipe io.WriteCloser
	stderrPipe io.WriteCloser
}

// ProcessManager coordinates start, graceful stop, crash detection, and Windows Job Objects.
type ProcessManager struct {
	mu            sync.RWMutex
	procs         map[string]*managedProc
	logHub        *LogHub
	emitStatusFn  func(RuntimeState)
	onStateChange func()
}

// NewProcessManager constructs a ProcessManager backed by logHub.
func NewProcessManager(logHub *LogHub, emitStatusFn func(RuntimeState), onStateChange func()) *ProcessManager {
	return &ProcessManager{
		procs:         make(map[string]*managedProc),
		logHub:        logHub,
		emitStatusFn:  emitStatusFn,
		onStateChange: onStateChange,
	}
}

// SetCallbacks updates event emitters after Wails runtime initialization.
func (m *ProcessManager) SetCallbacks(emitStatusFn func(RuntimeState), onStateChange func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.emitStatusFn = emitStatusFn
	m.onStateChange = onStateChange
}

// Snapshot returns current runtime state for an instance.
func (m *ProcessManager) Snapshot(id string) RuntimeState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if p, ok := m.procs[id]; ok {
		return p.state
	}
	return RuntimeState{InstanceID: id, Status: StatusStopped}
}

// RunningCount returns how many instances are currently starting, running, or stopping.
func (m *ProcessManager) RunningCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	count := 0
	for _, p := range m.procs {
		if p.state.Status == StatusRunning || p.state.Status == StatusStarting || p.state.Status == StatusStopping {
			count++
		}
	}
	return count
}

// Start launches an instance with port probing, optional initialization, Job Object tracking, and readiness polling.
func (m *ProcessManager) Start(
	ctx context.Context,
	inst adapter.ResolvedInstance,
	adp adapter.ServiceAdapter,
	checkPort bool,
) (initializedNow bool, err error) {
	m.mu.Lock()
	if existing, ok := m.procs[inst.ID]; ok {
		switch existing.state.Status {
		case StatusRunning, StatusStarting, StatusStopping:
			m.mu.Unlock()
			return false, fmt.Errorf("实例 %s 当前状态为 %s，无法重复启动", inst.Name, existing.state.Status)
		}
	}

	for id, other := range m.procs {
		if id != inst.ID &&
			(other.state.Status == StatusRunning || other.state.Status == StatusStarting) &&
			strings.EqualFold(filepath.Clean(other.dataDir), filepath.Clean(inst.ResolvedDataPath)) {
			m.mu.Unlock()
			return false, fmt.Errorf("数据目录 %s 正被另一运行中的实例占用", inst.ResolvedDataPath)
		}
	}

	entry := &managedProc{
		state: RuntimeState{
			InstanceID: inst.ID,
			Status:     StatusStarting,
		},
		dataDir: inst.ResolvedDataPath,
		pidFile: inst.PidFilePath,
	}
	m.procs[inst.ID] = entry
	initState := entry.state
	m.mu.Unlock()

	m.emitStatus(initState)
	m.notifyChange()

	fail := func(cause error) (bool, error) {
		m.logHub.Append(inst.ID, "manager", "error", cause.Error())
		m.mu.Lock()
		entry.state.Status = StatusError
		entry.state.PID = 0
		entry.state.StartedAt = ""
		entry.state.LastError = cause.Error()
		st := entry.state
		m.mu.Unlock()
		m.emitStatus(st)
		m.notifyChange()
		return initializedNow, cause
	}

	m.logHub.Append(inst.ID, "manager", "info", fmt.Sprintf("准备启动 %s（端口 %d，目录 %s）", inst.Name, inst.Port, inst.ResolvedInstallPath))

	if checkPort {
		pc := CheckPort(inst.BindAddress, inst.Port)
		if pc.InUse {
			if pc.OwnerPID > 0 && pc.OwnerName != "" {
				return fail(fmt.Errorf("端口 %d 已被进程 %s (PID: %d) 占用，请先停止占用进程或修改端口", inst.Port, pc.OwnerName, pc.OwnerPID))
			}
			return fail(fmt.Errorf("端口 %d 已被占用，请更换空闲端口后再试", inst.Port))
		}
	}

	changed, initErr := adp.EnsureInitialized(ctx, inst, func(level, msg string) {
		m.logHub.Append(inst.ID, "manager", level, msg)
	})
	if changed {
		initializedNow = true
	}
	if initErr != nil {
		return fail(initErr)
	}

	if err := adp.PrepareConfigBeforeStart(inst); err != nil {
		return fail(fmt.Errorf("准备配置文件失败: %w", err))
	}

	cmd, err := adp.BuildStartCmd(inst)
	if err != nil {
		return fail(err)
	}

	m.mu.RLock()
	stillStarting := entry.state.Status == StatusStarting
	m.mu.RUnlock()
	if !stillStarting {
		return initializedNow, fmt.Errorf("启动已被中止")
	}

	stdoutWriter := m.logHub.NewStreamWriter(inst.ID, "service")
	stderrWriter := m.logHub.NewStreamWriter(inst.ID, "service")
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter

	m.logHub.StartTail(inst.ID, inst.ResolvedLogPath)

	if err := cmd.Start(); err != nil {
		_ = stdoutWriter.Close()
		_ = stderrWriter.Close()
		m.logHub.StopTail(inst.ID)
		return fail(fmt.Errorf("拉起进程失败: %w", err))
	}

	pid := cmd.Process.Pid
	job, jobErr := CreateKillOnCloseJob()
	if jobErr != nil {
		m.logHub.Append(inst.ID, "manager", "warn", fmt.Sprintf("创建 Windows Job Object 失败（将仅使用普通进程控制）: %v", jobErr))
	} else if assignErr := job.AssignPID(pid); assignErr != nil {
		m.logHub.Append(inst.ID, "manager", "warn", fmt.Sprintf("绑定 Job Object 失败: %v", assignErr))
		_ = job.Close()
		job = nil
	}

	_ = config.WriteFileAtomic(inst.PidFilePath, []byte(strconv.Itoa(pid)), 0o644)

	exitCh := make(chan struct{})
	m.mu.Lock()
	entry.cmd = cmd
	entry.job = job
	entry.exitCh = exitCh
	entry.stdoutPipe = stdoutWriter
	entry.stderrPipe = stderrWriter
	entry.state.PID = pid
	m.mu.Unlock()

	m.logHub.Append(inst.ID, "manager", "info", fmt.Sprintf("进程已拉起 (PID: %d)，等待服务就绪...", pid))

	// Monitor child exit asynchronously.
	go func() {
		waitErr := cmd.Wait()
		_ = stdoutWriter.Close()
		_ = stderrWriter.Close()
		_ = os.Remove(inst.PidFilePath)

		m.mu.Lock()
		entry.exitErr = waitErr
		prevStatus := entry.state.Status
		if entry.job != nil {
			_ = entry.job.Close()
			entry.job = nil
		}
		entry.cmd = nil
		entry.state.PID = 0
		entry.state.StartedAt = ""
		if prevStatus == StatusStopping {
			entry.state.Status = StatusStopped
			entry.state.LastError = ""
		} else if prevStatus == StatusRunning || prevStatus == StatusStarting {
			if waitErr != nil {
				entry.state.Status = StatusError
				entry.state.LastError = fmt.Sprintf("服务进程意外退出: %v", waitErr)
			} else {
				entry.state.Status = StatusStopped
			}
		}
		st := entry.state
		m.mu.Unlock()

		close(exitCh)
		m.logHub.StopTail(inst.ID)
		if prevStatus == StatusRunning && st.Status == StatusError {
			m.logHub.Append(inst.ID, "manager", "error", st.LastError)
		} else if prevStatus == StatusStopping {
			m.logHub.Append(inst.ID, "manager", "info", fmt.Sprintf("%s 已停止", inst.Name))
		}
		m.emitStatus(st)
		m.notifyChange()
	}()

	// Wait until ready or early exit.
	readyTimeout := 30 * time.Second
	deadline := time.NewTimer(readyTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-exitCh:
			m.mu.RLock()
			wErr := entry.exitErr
			curStatus := entry.state.Status
			m.mu.RUnlock()
			if curStatus == StatusStopping || curStatus == StatusStopped {
				return initializedNow, fmt.Errorf("服务在启动过程中已被停止")
			}
			recent := m.logHub.LastLines(inst.ID, 6)
			tailHint := ""
			if len(recent) > 0 {
				tailHint = "；最近日志：" + strings.Join(recent, " | ")
			}
			vcHint := ""
			if wErr != nil && (strings.Contains(wErr.Error(), "-1073741515") || strings.Contains(strings.ToLower(wErr.Error()), "c0000135")) {
				vcHint = "（检测到 DLL 缺失退出码，可能缺少 VC++ 运行库，请前往“设置中心 → 环境自检”安装）"
			}
			return fail(fmt.Errorf("服务启动后立即退出 (%w)%s%s", wErr, vcHint, tailHint))

		case <-ctx.Done():
			_ = m.Stop(context.Background(), inst, adp)
			return fail(ctx.Err())

		case <-deadline.C:
			_ = m.Stop(context.Background(), inst, adp)
			return fail(fmt.Errorf("等待服务在端口 %d 就绪超时（30s），请检查日志排查配置或运行库", inst.Port))

		case <-ticker.C:
			if err := adp.CheckReady(ctx, inst); err == nil {
				m.mu.Lock()
				if entry.state.Status != StatusStarting {
					m.mu.Unlock()
					return initializedNow, fmt.Errorf("服务在就绪前已被停止")
				}
				entry.state.Status = StatusRunning
				entry.state.StartedAt = time.Now().Format(time.RFC3339)
				entry.state.LastError = ""
				st := entry.state
				m.mu.Unlock()

				m.logHub.Append(inst.ID, "manager", "info", fmt.Sprintf("%s 启动成功，正在监听 %s:%d (PID: %d)", inst.Name, inst.BindAddress, inst.Port, pid))
				m.emitStatus(st)
				m.notifyChange()
				return initializedNow, nil
			}
		}
	}
}

// Stop gracefully shuts down an instance, escalating to Job Object termination on timeout.
func (m *ProcessManager) Stop(ctx context.Context, inst adapter.ResolvedInstance, adp adapter.ServiceAdapter) error {
	m.mu.Lock()
	entry, ok := m.procs[inst.ID]
	if !ok || (entry.state.Status != StatusRunning && entry.state.Status != StatusStarting) {
		m.mu.Unlock()
		return nil
	}
	entry.state.Status = StatusStopping
	pid := entry.state.PID
	exitCh := entry.exitCh
	job := entry.job
	st := entry.state
	m.mu.Unlock()

	m.emitStatus(st)
	m.notifyChange()
	m.logHub.Append(inst.ID, "manager", "info", fmt.Sprintf("正在停止 %s (PID: %d)...", inst.Name, pid))

	immediateStop := false
	if err := adp.GracefulStop(ctx, inst, pid, func(level, msg string) {
		m.logHub.Append(inst.ID, "manager", level, msg)
	}); err != nil {
		if errors.Is(err, adapter.ErrTerminateViaJob) {
			immediateStop = true
			m.logHub.Append(inst.ID, "manager", "info", fmt.Sprintf("%s 通过进程树直接安全退出", inst.Name))
		} else {
			m.logHub.Append(inst.ID, "manager", "warn", fmt.Sprintf("优雅退出请求返回警告: %v", err))
		}
	}

	timeout := adp.StopTimeout()
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	if !immediateStop && exitCh != nil {
		select {
		case <-exitCh:
			return nil
		case <-time.After(timeout):
			m.logHub.Append(inst.ID, "manager", "warn", fmt.Sprintf("优雅停机超过 %s，正在通过 Job Object 清理进程树...", timeout))
		}
	}

	if job != nil {
		_ = job.TerminateAndClose(1)
	}
	if exitCh != nil {
		select {
		case <-exitCh:
		case <-time.After(3 * time.Second):
		}
	}
	return nil
}

// StopAll gracefully stops all active instances concurrently (used on app exit).
func (m *ProcessManager) StopAll(ctx context.Context, resolveFn func(id string) (adapter.ResolvedInstance, adapter.ServiceAdapter, bool)) {
	m.mu.RLock()
	activeIDs := make([]string, 0, len(m.procs))
	for id, p := range m.procs {
		if p.state.Status == StatusRunning || p.state.Status == StatusStarting {
			activeIDs = append(activeIDs, id)
		}
	}
	m.mu.RUnlock()

	if len(activeIDs) == 0 {
		return
	}

	var wg sync.WaitGroup
	for _, id := range activeIDs {
		inst, adp, ok := resolveFn(id)
		if !ok {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.Stop(ctx, inst, adp)
		}()
	}
	wg.Wait()
}

func (m *ProcessManager) emitStatus(st RuntimeState) {
	m.mu.RLock()
	fn := m.emitStatusFn
	m.mu.RUnlock()
	if fn != nil {
		fn(st)
	}
}

func (m *ProcessManager) notifyChange() {
	m.mu.RLock()
	fn := m.onStateChange
	m.mu.RUnlock()
	if fn != nil {
		fn()
	}
}
