//go:build windows

package process

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestResourceSamplerSelfAndSystemMemory(t *testing.T) {
	sys := QuerySystemMemory()
	if sys.TotalMB <= 0 || sys.UsedMB <= 0 || sys.UsedPercent <= 0 || sys.UsedPercent > 100 {
		t.Fatalf("unexpected system memory stats: %+v", sys)
	}

	sampler := NewResourceSampler()
	selfPID := os.Getpid()

	first, ok := sampler.SamplePIDs("self", []int{selfPID})
	if !ok || first.MemoryMB <= 0 || first.PID != selfPID {
		t.Fatalf("first self sample failed: ok=%v stats=%+v", ok, first)
	}

	time.Sleep(40 * time.Millisecond)
	second, ok := sampler.SamplePIDs("self", []int{selfPID})
	if !ok || second.MemoryMB <= 0 || second.CPUPercent < 0 || second.CPUPercent > 100 {
		t.Fatalf("second self sample failed: ok=%v stats=%+v", ok, second)
	}
}

func TestJobListProcessIDsAndAggregation(t *testing.T) {
	job, err := CreateKillOnCloseJob()
	if err != nil {
		t.Fatalf("CreateKillOnCloseJob failed: %v", err)
	}
	defer job.Close()

	cmd := exec.Command("cmd.exe", "/c", "ping -n 10 127.0.0.1 > nul")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start ping cmd failed: %v", err)
	}
	defer func() { _ = job.TerminateAndClose(1) }()

	if err := job.AssignPID(cmd.Process.Pid); err != nil {
		t.Fatalf("AssignPID failed: %v", err)
	}

	pids := job.ListProcessIDs()
	if len(pids) == 0 {
		t.Fatal("expected at least 1 PID inside Job Object")
	}

	sampler := NewResourceSampler()
	usage, ok := sampler.SamplePIDs("job-test", pids)
	if !ok || usage.MemoryMB <= 0 {
		t.Fatalf("SamplePIDs on job PIDs failed: ok=%v usage=%+v", ok, usage)
	}
	if usage.TotalCPUTimeNs < 0 {
		t.Fatalf("expected non-negative TotalCPUTimeNs, got %d", usage.TotalCPUTimeNs)
	}
}
