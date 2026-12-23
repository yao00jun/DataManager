package cli

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamanager/internal/config"
	"datamanager/internal/service"
)

// ControlDeps bundles existing service instances hosted inside the running GUI application.
type ControlDeps struct {
	Instances *service.InstanceService
	Groups    *service.GroupService
	Backups   *service.BackupService
}

type controlInfo struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

type cliHTTPRequest struct {
	Args []string `json:"args"`
}

type cliHTTPResponse struct {
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

// ControlServer exposes a localhost-only authenticated control endpoint for `datamanager.exe cli ...`.
type ControlServer struct {
	infoPath string
	server   *http.Server
	listener net.Listener
}

// StartControlServer starts the local loopback CLI bridge and writes data/control.json.
func StartControlServer(paths config.AppPaths, deps ControlDeps) (*ControlServer, error) {
	if err := config.EnsureDir(paths.DataDir); err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, fmt.Errorf("failed to resolve control TCP address")
	}

	tokenBytes := make([]byte, 16)
	if _, rErr := rand.Read(tokenBytes); rErr != nil {
		_ = ln.Close()
		return nil, rErr
	}
	token := hex.EncodeToString(tokenBytes)

	mux := http.NewServeMux()
	mux.HandleFunc("/cli", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-DM-Token")), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req cliHTTPRequest
		if decErr := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); decErr != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		code, out := ExecuteCommand(req.Args, deps, true)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cliHTTPResponse{
			ExitCode: code,
			Output:   out,
		})
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	infoPath := filepath.Join(paths.DataDir, "control.json")
	info := controlInfo{
		PID:   os.Getpid(),
		Port:  tcpAddr.Port,
		Token: token,
	}
	if err := config.WriteJSONAtomic(infoPath, info); err != nil {
		_ = ln.Close()
		return nil, err
	}

	go func() {
		_ = srv.Serve(ln)
	}()

	return &ControlServer{
		infoPath: infoPath,
		server:   srv,
		listener: ln,
	}, nil
}

// Close shuts down the control endpoint and cleans up data/control.json.
func (c *ControlServer) Close() {
	if c == nil {
		return
	}
	_ = c.server.Close()
	_ = os.Remove(c.infoPath)
}

// RunCLI runs `datamanager.exe cli <subcommand> [args...]` from a terminal.
func RunCLI(paths config.AppPaths, args []string) int {
	attachParentConsoleIfNeeded()

	// Fast path for help
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(cliUsageText())
		return 0
	}

	// Forward to running GUI process if control.json is alive
	if code, out, forwarded := tryForwardToRunningGUI(paths, args); forwarded {
		fmt.Print(out)
		return code
	}

	// Fallback: offline read-only commands directly from stores
	settingsStore, err := config.NewSettingsStore(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取设置失败: %v\n", err)
		return 1
	}
	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取实例列表失败: %v\n", err)
		return 1
	}
	groupStore, err := config.NewGroupsStore(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取服务组失败: %v\n", err)
		return 1
	}

	instSvc := service.NewInstanceService(paths, instStore, settingsStore, nil, nil)
	groupSvc := service.NewGroupService(groupStore, instStore, instSvc, nil, nil)
	backupSvc := service.NewBackupService(paths, instStore, settingsStore, nil)
	if policyStore, pErr := config.NewBackupPoliciesStore(paths); pErr == nil {
		service.AttachPolicyStore(backupSvc, policyStore)
	}

	code, out := ExecuteCommand(args, ControlDeps{
		Instances: instSvc,
		Groups:    groupSvc,
		Backups:   backupSvc,
	}, false)
	fmt.Print(out)
	return code
}

func tryForwardToRunningGUI(paths config.AppPaths, args []string) (int, string, bool) {
	infoPath := filepath.Join(paths.DataDir, "control.json")
	var info controlInfo
	if err := config.ReadJSONFile(infoPath, &info); err != nil || info.Port <= 0 || info.Token == "" {
		return 0, "", false
	}

	payload, err := json.Marshal(cliHTTPRequest{Args: args})
	if err != nil {
		return 1, fmt.Sprintf("构造 CLI 请求失败: %v\n", err), true
	}
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/cli", info.Port), bytes.NewReader(payload))
	if err != nil {
		return 0, "", false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-DM-Token", info.Token)

	timeout := 60 * time.Second
	if len(args) > 0 && (args[0] == "backup" || args[0] == "up") {
		timeout = 15 * time.Minute
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return 1, fmt.Sprintf("主程序执行命令超时（请勿重复触发）: %v\n", err), true
		}
		return 0, "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return 1, fmt.Sprintf("主程序控制桥返回 HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body))), true
	}
	var out cliHTTPResponse
	if decErr := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&out); decErr != nil {
		return 1, fmt.Sprintf("解析主程序响应失败: %v\n", decErr), true
	}
	return out.ExitCode, out.Output, true
}

// ExecuteCommand dispatches a CLI command against ControlDeps.
func ExecuteCommand(args []string, deps ControlDeps, liveGUI bool) (int, string) {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		return 0, cliUsageText()
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	var sb strings.Builder

	switch sub {
	case "status", "ls", "list":
		instances := deps.Instances.ListInstances()
		groups := deps.Groups.ListGroups()
		if liveGUI {
			sb.WriteString("[DataManager 运行中 · 已连接桌面控制面]\n")
		} else {
			sb.WriteString("[DataManager 离线模式 · 仅展示静态档案]\n")
		}
		sb.WriteString(fmt.Sprintf("已纳管实例 (%d):\n", len(instances)))
		for _, inst := range instances {
			sb.WriteString(fmt.Sprintf("  - %-18s | %-10s v%-8s | :%-5d | %-8s | id=%s\n",
				inst.Name, strings.ToUpper(inst.Engine), inst.Version, inst.Port, inst.Status, inst.ID))
		}
		sb.WriteString(fmt.Sprintf("\n项目服务组 (%d):\n", len(groups)))
		for _, grp := range groups {
			sb.WriteString(fmt.Sprintf("  - %-18s | %d/%d 运行中 | autoStart=%v | id=%s\n",
				grp.Name, grp.RunningCount, grp.TotalCount, grp.AutoStart, grp.ID))
		}
		return 0, sb.String()

	case "start", "stop", "restart":
		if !liveGUI {
			return 1, "DataManager 桌面主程序未运行。为确保服务受 Job Object 安全托管，请先打开 DataManager 主程序。\n"
		}
		if len(rest) == 0 {
			return 1, fmt.Sprintf("用法: datamanager.exe cli %s <实例名或ID>\n", sub)
		}
		inst, err := findInstanceByQuery(deps.Instances.ListInstances(), strings.Join(rest, " "))
		if err != nil {
			return 1, err.Error() + "\n"
		}
		switch sub {
		case "start":
			view, err := deps.Instances.StartInstance(inst.ID)
			if err != nil {
				return 1, fmt.Sprintf("启动「%s」失败: %v\n", inst.Name, err)
			}
			return 0, fmt.Sprintf("已启动「%s」(:%d, PID=%d)\n", view.Name, view.Port, view.PID)
		case "stop":
			view, err := deps.Instances.StopInstance(inst.ID)
			if err != nil {
				return 1, fmt.Sprintf("停止「%s」失败: %v\n", inst.Name, err)
			}
			return 0, fmt.Sprintf("已停止「%s」(%s)\n", view.Name, view.Status)
		case "restart":
			view, err := deps.Instances.RestartInstance(inst.ID)
			if err != nil {
				return 1, fmt.Sprintf("重启「%s」失败: %v\n", inst.Name, err)
			}
			return 0, fmt.Sprintf("已重启「%s」(:%d, PID=%d)\n", view.Name, view.Port, view.PID)
		}

	case "up", "down":
		if !liveGUI {
			return 1, "DataManager 桌面主程序未运行。为确保服务受 Job Object 安全托管，请先打开 DataManager 主程序。\n"
		}
		if len(rest) == 0 {
			return 1, fmt.Sprintf("用法: datamanager.exe cli %s <服务组名或ID>\n", sub)
		}
		grp, err := findGroupByQuery(deps.Groups.ListGroups(), strings.Join(rest, " "))
		if err != nil {
			return 1, err.Error() + "\n"
		}
		if sub == "up" {
			res, err := deps.Groups.StartGroup(grp.ID)
			if err != nil {
				return 1, fmt.Sprintf("启动服务组「%s」失败: %v\n", grp.Name, err)
			}
			return 0, fmt.Sprintf("服务组「%s」已启动（新启动 %d 项，跳过 %d 项）\n", grp.Name, len(res.StartedNames), len(res.SkippedNames))
		}
		res, err := deps.Groups.StopGroup(grp.ID)
		if err != nil {
			return 1, fmt.Sprintf("停止服务组「%s」失败: %v\n", grp.Name, err)
		}
		return 0, fmt.Sprintf("服务组「%s」已停止（已停 %d 项）\n", grp.Name, len(res.StoppedNames))

	case "env":
		if len(rest) == 0 {
			return 1, "用法: datamanager.exe cli env <实例名或服务组名>\n"
		}
		query := strings.Join(rest, " ")
		if grp, err := findGroupByQuery(deps.Groups.ListGroups(), query); err == nil {
			envStr, eErr := deps.Groups.BuildGroupEnvSnippet(grp.ID)
			if eErr != nil {
				return 1, eErr.Error() + "\n"
			}
			return 0, envStr + "\n"
		}
		if inst, err := findInstanceByQuery(deps.Instances.ListInstances(), query); err == nil {
			snip, eErr := deps.Instances.GetConnectionSnippets(inst.ID, "")
			if eErr != nil {
				return 1, eErr.Error() + "\n"
			}
			return 0, snip.Env + "\n"
		}
		return 1, fmt.Sprintf("未找到匹配「%s」的服务组或实例\n", query)

	case "backup":
		if len(rest) == 0 {
			return 1, "用法: datamanager.exe cli backup <实例名或ID>\n"
		}
		inst, err := findInstanceByQuery(deps.Instances.ListInstances(), strings.Join(rest, " "))
		if err != nil {
			return 1, err.Error() + "\n"
		}
		rec, err := deps.Backups.RunBackupNow(inst.ID, "")
		if err != nil {
			return 1, fmt.Sprintf("备份「%s」失败: %v\n", inst.Name, err)
		}
		return 0, fmt.Sprintf("备份完成: %s (%d bytes)\n", rec.FilePath, rec.SizeBytes)

	default:
		return 1, fmt.Sprintf("未知子命令: %s\n\n%s", sub, cliUsageText())
	}
	return 0, ""
}

func findInstanceByQuery(list []config.InstanceView, q string) (config.InstanceView, error) {
	trimmed := strings.TrimSpace(q)
	lower := strings.ToLower(trimmed)
	for _, item := range list {
		if item.ID == trimmed || strings.EqualFold(item.Name, trimmed) {
			return item, nil
		}
	}
	var matches []config.InstanceView
	for _, item := range list {
		if strings.Contains(strings.ToLower(item.Name), lower) || strings.EqualFold(item.Engine, lower) {
			matches = append(matches, item)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return config.InstanceView{}, fmt.Errorf("关键词「%s」匹配到多个实例，请使用更精确的名称或 ID", trimmed)
	}
	return config.InstanceView{}, fmt.Errorf("未找到匹配「%s」的实例", trimmed)
}

func findGroupByQuery(list []service.ServiceGroupView, q string) (service.ServiceGroupView, error) {
	trimmed := strings.TrimSpace(q)
	lower := strings.ToLower(trimmed)
	for _, g := range list {
		if g.ID == trimmed || strings.EqualFold(g.Name, trimmed) {
			return g, nil
		}
	}
	var matches []service.ServiceGroupView
	for _, g := range list {
		if strings.Contains(strings.ToLower(g.Name), lower) {
			matches = append(matches, g)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return service.ServiceGroupView{}, fmt.Errorf("关键词「%s」匹配到多个服务组，请使用精确名称或 ID", trimmed)
	}
	return service.ServiceGroupView{}, fmt.Errorf("未找到匹配「%s」的服务组", trimmed)
}

func cliUsageText() string {
	return `DataManager CLI (dmctl) 用法:
  datamanager.exe cli status                     查看全部已纳管实例与项目服务组状态
  datamanager.exe cli start <实例名/ID>          启动指定服务实例（需主程序运行）
  datamanager.exe cli stop <实例名/ID>           停止指定服务实例（需主程序运行）
  datamanager.exe cli restart <实例名/ID>        重启指定服务实例（需主程序运行）
  datamanager.exe cli up <服务组名/ID>           一键启动项目服务组（需主程序运行）
  datamanager.exe cli down <服务组名/ID>         一键停止项目服务组（需主程序运行）
  datamanager.exe cli env <服务组或实例名>       输出可直接写入 .env 的环境变量文本
  datamanager.exe cli backup <实例名/ID>         立即执行一次实例备份并按保留策略清理
`
}
