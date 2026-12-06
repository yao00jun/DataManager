package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"runtime"
	"strings"
	"time"

	"datamanager/internal/config"
	"datamanager/internal/process"
)

// GroupMemberView describes one instance inside a ServiceGroup along with live status.
type GroupMemberView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Engine  string `json:"engine"`
	Version string `json:"version"`
	Port    int    `json:"port"`
	Status  string `json:"status"`
	Missing bool   `json:"missing"`
}

// ServiceGroupView enriches ServiceGroup with resolved member states and summary flags.
type ServiceGroupView struct {
	config.ServiceGroup
	ResolvedWorkDir string            `json:"resolvedWorkDir"`
	Members         []GroupMemberView `json:"members"`
	RunningCount    int               `json:"runningCount"`
	TotalCount      int               `json:"totalCount"`
	AllRunning      bool              `json:"allRunning"`
}

// SaveGroupRequest is submitted when creating or updating a project service group.
type SaveGroupRequest struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	WorkDir       string   `json:"workDir"`
	InstanceIDs   []string `json:"instanceIds"`
	StopConflicts bool     `json:"stopConflicts"`
	AutoStart     bool     `json:"autoStart"`
}

// GroupBatchResult summarizes what happened when starting or stopping a group.
type GroupBatchResult struct {
	GroupID          string   `json:"groupId"`
	GroupName        string   `json:"groupName"`
	StartedNames     []string `json:"startedNames"`
	StoppedNames     []string `json:"stoppedNames"`
	SkippedNames     []string `json:"skippedNames"`
	StoppedConflicts []string `json:"stoppedConflicts"`
}

// GroupService exposes project service group management and batch start/stop operations.
type GroupService struct {
	store         *config.GroupsStore
	instStore     *config.InstancesStore
	instService   *InstanceService
	procMgr       *process.ProcessManager
	onListChanged func()
}

// NewGroupService creates a GroupService.
func NewGroupService(
	store *config.GroupsStore,
	instStore *config.InstancesStore,
	instService *InstanceService,
	procMgr *process.ProcessManager,
	onListChanged func(),
) *GroupService {
	return &GroupService{
		store:         store,
		instStore:     instStore,
		instService:   instService,
		procMgr:       procMgr,
		onListChanged: onListChanged,
	}
}

// ListGroups returns all saved service groups with live member statuses.
func (s *GroupService) ListGroups() []ServiceGroupView {
	groups := s.store.List()
	views := make([]ServiceGroupView, 0, len(groups))
	for _, g := range groups {
		views = append(views, s.toView(g))
	}
	return views
}

// SaveGroup creates or updates a service group.
func (s *GroupService) SaveGroup(req SaveGroupRequest) (ServiceGroupView, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return ServiceGroupView{}, fmt.Errorf("服务组名称不能为空")
	}
	if len(req.InstanceIDs) == 0 {
		return ServiceGroupView{}, fmt.Errorf("请至少选择一个服务实例")
	}

	id := strings.TrimSpace(req.ID)
	createdAt := time.Now().Format(time.RFC3339)
	if id == "" {
		id = newGroupID()
	} else if existing, ok := s.store.GetByID(id); ok {
		createdAt = existing.CreatedAt
	}

	saved, err := s.store.Upsert(config.ServiceGroup{
		ID:            id,
		Name:          name,
		Description:   strings.TrimSpace(req.Description),
		WorkDir:       strings.TrimSpace(req.WorkDir),
		InstanceIDs:   req.InstanceIDs,
		StopConflicts: req.StopConflicts,
		AutoStart:     req.AutoStart,
		CreatedAt:     createdAt,
	})
	if err != nil {
		return ServiceGroupView{}, err
	}
	if s.onListChanged != nil {
		s.onListChanged()
	}
	return s.toView(saved), nil
}

// DeleteGroup removes a service group without deleting any underlying instances.
func (s *GroupService) DeleteGroup(id string) error {
	if err := s.store.Remove(id); err != nil {
		return err
	}
	if s.onListChanged != nil {
		s.onListChanged()
	}
	return nil
}

// AutoStartGroups starts all project service groups marked with AutoStart=true on app launch.
func AutoStartGroups(s *GroupService) {
	if s == nil || s.store == nil {
		return
	}
	for _, g := range s.store.List() {
		if g.AutoStart {
			_, _ = s.StartGroup(g.ID)
		}
	}
}

// StartGroup starts all members of a group in order, optionally stopping conflicting managed instances first.
func (s *GroupService) StartGroup(id string) (GroupBatchResult, error) {
	group, ok := s.store.GetByID(id)
	if !ok {
		return GroupBatchResult{}, fmt.Errorf("未找到指定服务组: %s", id)
	}

	res := GroupBatchResult{
		GroupID:          group.ID,
		GroupName:        group.Name,
		StartedNames:     []string{},
		StoppedNames:     []string{},
		SkippedNames:     []string{},
		StoppedConflicts: []string{},
	}

	memberSet := make(map[string]bool, len(group.InstanceIDs))
	neededPorts := make(map[int]bool, len(group.InstanceIDs))
	for _, mid := range group.InstanceIDs {
		memberSet[mid] = true
		if inst, exists := s.instStore.GetByID(mid); exists {
			neededPorts[inst.Port] = true
		}
	}

	if group.StopConflicts {
		for _, other := range s.instStore.List() {
			if memberSet[other.ID] || !neededPorts[other.Port] {
				continue
			}
			st := s.procMgr.Snapshot(other.ID)
			if st.Status == process.StatusRunning || st.Status == process.StatusStarting {
				if _, stopErr := s.instService.StopInstance(other.ID); stopErr != nil {
					return res, fmt.Errorf("无法停止端口冲突的实例 %s (:%d): %w", other.Name, other.Port, stopErr)
				}
				res.StoppedConflicts = append(res.StoppedConflicts, fmt.Sprintf("%s (:%d)", other.Name, other.Port))
			}
		}
	}

	for idx, mid := range group.InstanceIDs {
		inst, exists := s.instStore.GetByID(mid)
		if !exists {
			return res, fmt.Errorf("服务组第 %d 项实例已不存在（可能已被移除）", idx+1)
		}
		st := s.procMgr.Snapshot(mid)
		if st.Status == process.StatusRunning {
			res.SkippedNames = append(res.SkippedNames, inst.Name)
			continue
		}
		if _, err := s.instService.StartInstance(mid); err != nil {
			return res, fmt.Errorf("启动组内第 %d 项「%s」失败: %w", idx+1, inst.Name, err)
		}
		res.StartedNames = append(res.StartedNames, inst.Name)
	}

	return res, nil
}

// StopGroup gracefully stops all currently running members in reverse order.
func (s *GroupService) StopGroup(id string) (GroupBatchResult, error) {
	group, ok := s.store.GetByID(id)
	if !ok {
		return GroupBatchResult{}, fmt.Errorf("未找到指定服务组: %s", id)
	}

	res := GroupBatchResult{
		GroupID:          group.ID,
		GroupName:        group.Name,
		StartedNames:     []string{},
		StoppedNames:     []string{},
		SkippedNames:     []string{},
		StoppedConflicts: []string{},
	}

	for i := len(group.InstanceIDs) - 1; i >= 0; i-- {
		mid := group.InstanceIDs[i]
		inst, exists := s.instStore.GetByID(mid)
		if !exists {
			continue
		}
		st := s.procMgr.Snapshot(mid)
		if st.Status != process.StatusRunning && st.Status != process.StatusStarting {
			res.SkippedNames = append(res.SkippedNames, inst.Name)
			continue
		}
		if _, err := s.instService.StopInstance(mid); err != nil {
			return res, fmt.Errorf("停止组内「%s」失败: %w", inst.Name, err)
		}
		res.StoppedNames = append(res.StoppedNames, inst.Name)
	}

	return res, nil
}

func (s *GroupService) toView(g config.ServiceGroup) ServiceGroupView {
	members := make([]GroupMemberView, 0, len(g.InstanceIDs))
	running := 0
	for _, mid := range g.InstanceIDs {
		inst, ok := s.instStore.GetByID(mid)
		if !ok {
			members = append(members, GroupMemberView{
				ID:      mid,
				Name:    "已移除实例",
				Missing: true,
				Status:  process.StatusStopped,
			})
			continue
		}
		status := process.StatusStopped
		if s.procMgr != nil {
			status = s.procMgr.Snapshot(mid).Status
		}
		if status == process.StatusRunning {
			running++
		}
		members = append(members, GroupMemberView{
			ID:      inst.ID,
			Name:    inst.Name,
			Engine:  inst.Engine,
			Version: inst.Version,
			Port:    inst.Port,
			Status:  status,
		})
	}

	total := len(members)
	return ServiceGroupView{
		ServiceGroup:    g,
		ResolvedWorkDir: s.store.ResolveWorkDir(g.WorkDir),
		Members:         members,
		RunningCount:    running,
		TotalCount:      total,
		AllRunning:      total > 0 && running == total,
	}
}

// GetGroupEnvTerminalInfo returns the combined tool dirs, resolved work dir, and PATH snippets for a group.
func (s *GroupService) GetGroupEnvTerminalInfo(id string) (EnvTerminalInfo, error) {
	group, ok := s.store.GetByID(id)
	if !ok {
		return EnvTerminalInfo{}, fmt.Errorf("未找到指定服务组: %s", id)
	}

	dirs, _, err := s.collectGroupToolDirs(group)
	if err != nil {
		return EnvTerminalInfo{}, err
	}
	workDir := s.store.ResolveWorkDir(group.WorkDir)
	return EnvTerminalInfo{
		Label:             group.Name,
		WorkDir:           workDir,
		ToolDirs:          dirs,
		PowerShellSnippet: buildShellPathSnippet(dirs, "powershell"),
		CMDSnippet:        buildShellPathSnippet(dirs, "cmd"),
	}, nil
}

// OpenGroupEnvTerminal opens a CMD or PowerShell terminal with all group members' tool dirs prepended to PATH.
func (s *GroupService) OpenGroupEnvTerminal(id string, shell string, customWorkDir string) error {
	group, ok := s.store.GetByID(id)
	if !ok {
		return fmt.Errorf("未找到指定服务组: %s", id)
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}

	dirs, labels, err := s.collectGroupToolDirs(group)
	if err != nil {
		return err
	}

	workDir := strings.TrimSpace(customWorkDir)
	if workDir != "" {
		workDir = config.ResolvePath(s.store.Paths().AppRoot, workDir)
	} else {
		workDir = s.store.ResolveWorkDir(group.WorkDir)
	}
	if !dirExists(workDir) {
		return fmt.Errorf("工作目录不存在: %s", workDir)
	}

	cmd := buildEnvTerminalCmd(workDir, dirs, shell, group.Name, labels)
	return cmd.Start()
}

func (s *GroupService) collectGroupToolDirs(group config.ServiceGroup) ([]string, []string, error) {
	paths := s.store.Paths()
	dirs := make([]string, 0, len(group.InstanceIDs))
	labels := make([]string, 0, len(group.InstanceIDs))

	for _, mid := range group.InstanceIDs {
		inst, exists := s.instStore.GetByID(mid)
		if !exists {
			continue
		}
		toolDir, err := resolveInstanceToolDir(paths, inst)
		if err != nil {
			return nil, nil, fmt.Errorf("成员「%s」工具目录不可用: %w", inst.Name, err)
		}
		dirs = append(dirs, toolDir)
		labels = append(labels, fmt.Sprintf("%s :%d", inst.Name, inst.Port))
	}

	dirs = dedupeCleanDirs(dirs)
	if len(dirs) == 0 {
		return nil, nil, fmt.Errorf("服务组「%s」内没有可用的成员工具目录", group.Name)
	}
	return dirs, labels, nil
}

func newGroupID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("grp_%d_%s", time.Now().Unix(), hex.EncodeToString(b))
}
