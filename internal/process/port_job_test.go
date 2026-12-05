package process

import (
	"net"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestCheckPortDetectsCurrentProcessListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	res := CheckPort("127.0.0.1", tcpAddr.Port)
	if !res.InUse {
		t.Fatalf("expected port %d to be detected as in use", tcpAddr.Port)
	}
	if res.OwnerPID != os.Getpid() {
		t.Fatalf("expected OwnerPID=%d, got %d (name=%q)", os.Getpid(), res.OwnerPID, res.OwnerName)
	}
	if res.OwnerName == "" {
		t.Fatalf("expected non-empty OwnerName")
	}
}

func TestJobObjectKillsChildProcessOnTerminate(t *testing.T) {
	job, err := CreateKillOnCloseJob()
	if err != nil {
		t.Fatalf("CreateKillOnCloseJob failed: %v", err)
	}

	cmd := exec.Command("cmd.exe", "/c", "ping -n 30 127.0.0.1 > nul")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		_ = job.Close()
		t.Fatalf("start child cmd failed: %v", err)
	}

	if err := job.AssignPID(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = job.Close()
		t.Fatalf("AssignPID failed: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	if err := job.TerminateAndClose(1); err != nil {
		t.Fatalf("TerminateAndClose failed: %v", err)
	}

	select {
	case <-done:
		// Child process terminated cleanly by Job Object.
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("timed out waiting for Job Object to kill child process")
	}
}
