package service

import (
	"fmt"

	"datamanager/internal/adapter"
	"datamanager/internal/winutil"
)

// ExternalClientLaunchResult summarizes opening an external desktop client for a service instance.
type ExternalClientLaunchResult struct {
	ClientName    string `json:"clientName"`
	UsedArgs      bool   `json:"usedArgs"`
	ClipboardText string `json:"clipboardText"`
	Message       string `json:"message"`
}

// DetectExternalClients scans local desktop database clients and merges saved custom paths.
func (s *InstanceService) DetectExternalClients() []winutil.ExternalClientInfo {
	var configured map[string]string
	if s.settingsStore != nil {
		configured = s.settingsStore.Get().ExternalClients
	}
	return winutil.DetectExternalClients(configured)
}

// OpenInExternalClient starts the selected external GUI client with connection params when supported.
func (s *InstanceService) OpenInExternalClient(instanceID string, clientID string) (ExternalClientLaunchResult, error) {
	inst, ok := s.store.GetByID(instanceID)
	if !ok {
		return ExternalClientLaunchResult{}, fmt.Errorf("未找到实例: %s", instanceID)
	}

	clients := s.DetectExternalClients()
	var target *winutil.ExternalClientInfo
	for i := range clients {
		if clients[i].ID == clientID {
			target = &clients[i]
			break
		}
	}
	if target == nil {
		return ExternalClientLaunchResult{}, fmt.Errorf("未知的外部客户端类型: %s", clientID)
	}
	if !target.Available || target.EffectivePath == "" {
		return ExternalClientLaunchResult{}, fmt.Errorf("未检测到 %s，请先在「设置中心」配置其 .exe 路径", target.Name)
	}

	resolved := adapter.ResolveInstance(s.paths, inst)
	form, err := adapter.ReadFormConfig(resolved)
	if err != nil {
		form = adapter.FormConfig{Engine: inst.Engine, Port: inst.Port, BindAddress: inst.BindAddress}
	}
	snip := adapter.BuildConnectionSnippets(resolved, form, "")

	args, usedArgs := winutil.BuildClientLaunchArgs(
		clientID,
		inst.Engine,
		snip.Host,
		snip.Port,
		snip.User,
		snip.Password,
		snip.URI,
	)

	if err := winutil.LaunchExternalClient(target.EffectivePath, args); err != nil {
		return ExternalClientLaunchResult{}, fmt.Errorf("启动 %s 失败: %w", target.Name, err)
	}

	msg := fmt.Sprintf("已启动 %s（URI 已复制到剪贴板，可直接新建连接粘贴）", target.Name)
	if usedArgs {
		msg = fmt.Sprintf("已启动 %s 并自动传入 %s 连接参数", target.Name, inst.Name)
	}
	return ExternalClientLaunchResult{
		ClientName:    target.Name,
		UsedArgs:      usedArgs,
		ClipboardText: snip.URI,
		Message:       msg,
	}, nil
}
