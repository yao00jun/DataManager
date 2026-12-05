package process

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"datamanager/internal/adapter"
	"datamanager/internal/config"
	"golang.org/x/sys/windows"
)

func TestHelperServiceProcess(t *testing.T) {
	if os.Getenv("DM_TEST_HELPER_SERVICE") != "1" {
		return
	}
	portStr := os.Getenv("DM_TEST_PORT")
	ln, err := net.Listen("tcp", "127.0.0.1:"+portStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen failed: %v\n", err)
		os.Exit(2)
	}
	fmt.Printf("helper listening on %s\n", portStr)

	stopCh := make(chan struct{})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 64)
			n, _ := conn.Read(buf)
			req := string(buf[:n])
			if strings.Contains(req, "SHUTDOWN") {
				_, _ = conn.Write([]byte("+OK\r\n"))
				_ = conn.Close()
				_ = ln.Close()
				close(stopCh)
				return
			}
			_, _ = conn.Write([]byte("+PONG\r\n"))
			_ = conn.Close()
		}
	}()

	select {
	case <-stopCh:
		os.Exit(0)
	case <-time.After(15 * time.Second):
		os.Exit(0)
	}
}

type mockTestAdapter struct {
	helperExe string
}

func (a *mockTestAdapter) Engine() string             { return "redis" }
func (a *mockTestAdapter) StopTimeout() time.Duration { return 3 * time.Second }
func (a *mockTestAdapter) ConnectionString(inst adapter.ResolvedInstance) string {
	return fmt.Sprintf("redis://127.0.0.1:%d", inst.Port)
}
func (a *mockTestAdapter) EnsureInitialized(ctx context.Context, inst adapter.ResolvedInstance, logFn func(string, string)) (bool, error) {
	return false, nil
}
func (a *mockTestAdapter) PrepareConfigBeforeStart(inst adapter.ResolvedInstance) error {
	return config.EnsureDir(filepath.Dir(inst.PidFilePath))
}
func (a *mockTestAdapter) BuildStartCmd(inst adapter.ResolvedInstance) (*exec.Cmd, error) {
	cmd := exec.Command(a.helperExe, "-test.run=TestHelperServiceProcess")
	cmd.Env = append(os.Environ(),
		"DM_TEST_HELPER_SERVICE=1",
		"DM_TEST_PORT="+strconv.Itoa(inst.Port),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd, nil
}
func (a *mockTestAdapter) CheckReady(ctx context.Context, inst adapter.ResolvedInstance) error {
	return (&adapter.RedisAdapter{}).CheckReady(ctx, inst)
}
func (a *mockTestAdapter) GracefulStop(ctx context.Context, inst adapter.ResolvedInstance, pid int, logFn func(string, string)) error {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", inst.Port), time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte("SHUTDOWN\r\n"))
	return err
}

func TestProcessManagerFullStartStopCycle(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// Pick a free ephemeral port cleanly.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	root := t.TempDir()
	hub := NewLogHub(nil)
	var changeCalls atomic.Int32
	mgr := NewProcessManager(hub, nil, func() {
		changeCalls.Add(1)
	})

	inst := adapter.ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			ID:          "test_svc",
			Name:        "Mock Redis",
			Engine:      "redis",
			Port:        freePort,
			BindAddress: "127.0.0.1",
		},
		ResolvedInstallPath: root,
		ResolvedDataPath:    filepath.Join(root, "data"),
		ResolvedConfigPath:  filepath.Join(root, "redis.conf"),
		ResolvedLogPath:     filepath.Join(root, "logs", "redis.log"),
		PidFilePath:         filepath.Join(root, "data", "pids", "test_svc.pid"),
		ExePath:             exe,
	}

	adp := &mockTestAdapter{helperExe: exe}
	if _, err := mgr.Start(context.Background(), inst, adp, true); err != nil {
		t.Fatalf("ProcessManager.Start failed: %v", err)
	}

	snap := mgr.Snapshot(inst.ID)
	if snap.Status != StatusRunning || snap.PID == 0 {
		t.Fatalf("expected running with valid PID, got %+v", snap)
	}
	if mgr.RunningCount() != 1 {
		t.Fatalf("expected RunningCount=1, got %d", mgr.RunningCount())
	}

	// Verify second instance with same DataDir is blocked.
	instDup := inst
	instDup.ID = "test_svc_2"
	instDup.Port = freePort + 1
	if _, err := mgr.Start(context.Background(), instDup, adp, false); err == nil {
		t.Fatal("expected duplicate DataDir conflict to fail")
	}

	// Stop gracefully and verify clean transition.
	if err := mgr.Stop(context.Background(), inst, adp); err != nil {
		t.Fatalf("ProcessManager.Stop failed: %v", err)
	}
	snapAfter := mgr.Snapshot(inst.ID)
	if snapAfter.Status != StatusStopped || snapAfter.PID != 0 {
		t.Fatalf("expected stopped cleanly, got %+v", snapAfter)
	}
	if mgr.RunningCount() != 0 {
		t.Fatalf("expected RunningCount=0, got %d", mgr.RunningCount())
	}
	if changeCalls.Load() < 2 {
		t.Fatalf("expected state change callbacks fired, got %d", changeCalls.Load())
	}
}
