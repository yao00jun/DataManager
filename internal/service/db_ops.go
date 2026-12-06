package service

import (
	"context"
	"fmt"
	"strings"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
	"datamanager/internal/process"
)

// ResetPasswordRequest defines inputs for resetting an instance's admin password.
type ResetPasswordRequest struct {
	InstanceID  string `json:"instanceId"`
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

// CreateDatabaseRequest defines inputs for creating a database on a running SQL instance.
type CreateDatabaseRequest struct {
	InstanceID string `json:"instanceId"`
	DBName     string `json:"dbName"`
	Charset    string `json:"charset"`
	Password   string `json:"password"`
}

// DropDatabaseRequest defines inputs for dropping a non-system database.
type DropDatabaseRequest struct {
	InstanceID string `json:"instanceId"`
	DBName     string `json:"dbName"`
	Password   string `json:"password"`
}

// GetConnectionSnippets builds multi-format connection info (URI / JDBC / .env / CLI) for an instance.
func (s *InstanceService) GetConnectionSnippets(instanceID string, dbName string) (adapter.ConnectionSnippets, error) {
	inst, ok := s.store.GetByID(instanceID)
	if !ok {
		return adapter.ConnectionSnippets{}, fmt.Errorf("未找到实例: %s", instanceID)
	}
	resolved := adapter.ResolveInstance(s.paths, inst)
	form, err := adapter.ReadFormConfig(resolved)
	if err != nil {
		form = adapter.FormConfig{Engine: inst.Engine, Port: inst.Port, BindAddress: inst.BindAddress}
	}
	return adapter.BuildConnectionSnippets(resolved, form, dbName), nil
}

// ResetPassword resets admin credentials for the target instance and persists updated credential metadata.
func (s *InstanceService) ResetPassword(req ResetPasswordRequest) (adapter.PasswordResetResult, error) {
	inst, ok := s.store.GetByID(req.InstanceID)
	if !ok {
		return adapter.PasswordResetResult{}, fmt.Errorf("未找到实例: %s", req.InstanceID)
	}

	resolved := adapter.ResolveInstance(s.paths, inst)
	st := process.StatusStopped
	if s.procMgr != nil {
		st = s.procMgr.Snapshot(inst.ID).Status
	}
	if st == process.StatusStarting || st == process.StatusStopping {
		return adapter.PasswordResetResult{}, fmt.Errorf("实例当前正在启停切换中，请稍后再试")
	}

	oldPass := req.OldPassword
	if oldPass == "" {
		oldPass = inst.DefaultPassword
	}

	res, err := adapter.ResetAdminPassword(
		context.Background(),
		resolved,
		st == process.StatusRunning,
		oldPass,
		req.NewPassword,
	)
	if err != nil {
		return adapter.PasswordResetResult{}, err
	}

	inst.DefaultUser = res.User
	inst.DefaultPassword = res.Password
	if inst.Engine == "mysql" || inst.Engine == "mariadb" || inst.Engine == "postgresql" {
		inst.Initialized = true
	}
	if _, updErr := s.store.Update(inst); updErr != nil {
		return res, fmt.Errorf("密码已更新，但保存实例凭据记录失败: %w", updErr)
	}
	s.notifyListChanged()
	return res, nil
}

// CreateDatabase creates a user database on a running MySQL, MariaDB, or PostgreSQL instance.
func (s *InstanceService) CreateDatabase(req CreateDatabaseRequest) error {
	inst, ok := s.store.GetByID(req.InstanceID)
	if !ok {
		return fmt.Errorf("未找到实例: %s", req.InstanceID)
	}
	if inst.Engine != "mysql" && inst.Engine != "mariadb" && inst.Engine != "postgresql" {
		return fmt.Errorf("仅支持 MySQL / MariaDB / PostgreSQL 建库")
	}
	if s.procMgr == nil || s.procMgr.Snapshot(inst.ID).Status != process.StatusRunning {
		return fmt.Errorf("请先启动实例「%s」后再执行建库", inst.Name)
	}

	pass := req.Password
	if pass == "" {
		pass = inst.DefaultPassword
	}
	resolved := adapter.ResolveInstance(s.paths, inst)
	return adapter.CreateDatabase(context.Background(), resolved, req.DBName, req.Charset, pass)
}

// DropDatabase deletes a non-system database on a running MySQL, MariaDB, or PostgreSQL instance.
func (s *InstanceService) DropDatabase(req DropDatabaseRequest) error {
	inst, ok := s.store.GetByID(req.InstanceID)
	if !ok {
		return fmt.Errorf("未找到实例: %s", req.InstanceID)
	}
	if inst.Engine != "mysql" && inst.Engine != "mariadb" && inst.Engine != "postgresql" {
		return fmt.Errorf("仅支持 MySQL / MariaDB / PostgreSQL 删库")
	}
	if s.procMgr == nil || s.procMgr.Snapshot(inst.ID).Status != process.StatusRunning {
		return fmt.Errorf("请先启动实例「%s」后再执行删库", inst.Name)
	}

	pass := req.Password
	if pass == "" {
		pass = inst.DefaultPassword
	}
	resolved := adapter.ResolveInstance(s.paths, inst)
	return adapter.DropDatabase(context.Background(), resolved, req.DBName, pass)
}

// BuildGroupEnvSnippet generates a combined .env.local snippet for all members in a project service group.
func (s *GroupService) BuildGroupEnvSnippet(groupID string) (string, error) {
	group, ok := s.store.GetByID(groupID)
	if !ok {
		return "", fmt.Errorf("未找到指定服务组: %s", groupID)
	}

	var lines []string
	lines = append(lines, fmt.Sprintf("# DataManager 服务组「%s」环境变量", group.Name))
	engineCounts := make(map[string]int)

	for _, mid := range group.InstanceIDs {
		inst, exists := s.instStore.GetByID(mid)
		if !exists {
			continue
		}
		engineCounts[inst.Engine]++
		idx := engineCounts[inst.Engine]
		suffix := ""
		if idx > 1 {
			suffix = fmt.Sprintf("_%d", idx)
		}

		var resolved adapter.ResolvedInstance
		if s.instService != nil {
			resolved = adapter.ResolveInstance(s.instService.paths, inst)
		} else {
			resolved = adapter.ResolvedInstance{ServiceInstance: inst}
		}
		form, err := adapter.ReadFormConfig(resolved)
		if err != nil {
			form = adapter.FormConfig{Engine: inst.Engine, Port: inst.Port, BindAddress: inst.BindAddress}
		}
		snip := adapter.BuildConnectionSnippets(resolved, form, "")

		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("# %s (%s %s)", inst.Name, strings.ToUpper(inst.Engine), inst.Version))
		for _, kvLine := range strings.Split(snip.Env, "\n") {
			if strings.TrimSpace(kvLine) == "" {
				continue
			}
			if suffix == "" {
				lines = append(lines, kvLine)
				continue
			}
			eqIdx := strings.IndexByte(kvLine, '=')
			if eqIdx > 0 {
				lines = append(lines, kvLine[:eqIdx]+suffix+kvLine[eqIdx:])
			} else {
				lines = append(lines, kvLine)
			}
		}
	}

	if len(engineCounts) == 0 {
		lines = append(lines, "# 当前服务组暂无有效成员实例")
	}
	return strings.Join(lines, "\n"), nil
}

func resolveEffectivePassword(explicit string, inst config.ServiceInstance) string {
	if explicit != "" {
		return explicit
	}
	return inst.DefaultPassword
}
