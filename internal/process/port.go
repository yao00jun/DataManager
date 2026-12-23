package process

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// PortCheckResult describes whether a TCP port is currently occupied and who holds it.
type PortCheckResult struct {
	Port         int    `json:"port"`
	InUse        bool   `json:"inUse"`
	OwnerPID     int    `json:"ownerPid"`
	OwnerName    string `json:"ownerName"`
	OwnerExePath string `json:"ownerExePath"`
}

// CheckPort probes whether a TCP port can be bound on the given address (and loopback).
func CheckPort(bindAddr string, port int) PortCheckResult {
	res := PortCheckResult{Port: port}
	if port <= 0 || port > 65535 {
		return res
	}

	hostsToTest := []string{"127.0.0.1"}
	trimmed := strings.TrimSpace(bindAddr)
	if trimmed != "" && trimmed != "127.0.0.1" {
		hostsToTest = append(hostsToTest, trimmed)
	}

	for _, host := range hostsToTest {
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			res.InUse = true
			pid := findListeningPID(port)
			if pid > 0 {
				res.OwnerPID = pid
				res.OwnerName, res.OwnerExePath = LookupProcessInfo(pid)
			}
			return res
		}
		_ = ln.Close()
	}

	return res
}

// LookupProcessInfo resolves a PID's executable path and file name via Win32 APIs.
func LookupProcessInfo(pid int) (name string, exePath string) {
	if pid <= 0 {
		return "", ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil || size == 0 {
		return "", ""
	}
	full := windows.UTF16ToString(buf[:size])
	return filepath.Base(full), full
}

func findListeningPID(port int) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "netstat", "-ano", "-p", "tcp")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return 0
	}

	suffix := ":" + strconv.Itoa(port)
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		// Expected columns: Proto, LocalAddress, ForeignAddress, State, PID
		if len(fields) < 5 {
			continue
		}
		localAddr := fields[1]
		state := strings.ToUpper(fields[3])
		if state != "LISTENING" {
			continue
		}
		if strings.HasSuffix(localAddr, suffix) {
			if pid, convErr := strconv.Atoi(fields[4]); convErr == nil && pid > 0 {
				return pid
			}
		}
	}
	return 0
}
