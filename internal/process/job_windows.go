//go:build windows

package process

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// JobHandle wraps a Windows Job Object configured to kill all child processes on close.
type JobHandle struct {
	mu     sync.Mutex
	handle windows.Handle
}

// CreateKillOnCloseJob creates an unnamed Windows Job Object with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE.
func CreateKillOnCloseJob() (*JobHandle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create job object: %w", err)
	}

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE

	_, err = windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("configure job object: %w", err)
	}

	return &JobHandle{handle: h}, nil
}

// AssignPID assigns a running process (and its future child tree) to this Job Object.
func (j *JobHandle) AssignPID(pid int) error {
	if j == nil {
		return fmt.Errorf("job handle is nil")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return fmt.Errorf("job handle is nil")
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(proc)

	if err := windows.AssignProcessToJobObject(j.handle, proc); err != nil {
		return fmt.Errorf("assign process %d to job: %w", pid, err)
	}
	return nil
}

// TerminateAndClose force-terminates all processes inside the Job Object and closes the handle.
func (j *JobHandle) TerminateAndClose(exitCode uint32) error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	h := j.handle
	j.handle = 0
	termErr := windows.TerminateJobObject(h, exitCode)
	closeErr := windows.CloseHandle(h)
	if termErr != nil {
		return termErr
	}
	return closeErr
}

// Close releases the Job Object handle (triggering kill-on-close if processes remain).
func (j *JobHandle) Close() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	h := j.handle
	j.handle = 0
	return windows.CloseHandle(h)
}
