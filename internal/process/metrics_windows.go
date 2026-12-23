//go:build windows

package process

import (
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modPsapi                 = windows.NewLazySystemDLL("psapi.dll")
	procGetProcessMemoryInfo = modPsapi.NewProc("GetProcessMemoryInfo")

	modKernel32Metrics       = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalMemoryStatusEx = modKernel32Metrics.NewProc("GlobalMemoryStatusEx")
)

type processMemoryCountersEx struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
	privateUsage               uintptr
}

type memoryStatusEx struct {
	length               uint32
	memoryLoad           uint32
	totalPhys            uint64
	availPhys            uint64
	totalPageFile        uint64
	availPageFile        uint64
	totalVirtual         uint64
	availVirtual         uint64
	availExtendedVirtual uint64
}

type jobObjectBasicProcessIDList struct {
	NumberOfAssignedProcesses uint32
	NumberOfProcessIdsInList  uint32
	ProcessIdList             [64]uintptr
}

// ProcessResourceUsage holds live memory and CPU measurements for a process (or Job Object tree).
type ProcessResourceUsage struct {
	PID             int     `json:"pid"`
	ProcessCount    int     `json:"processCount"`
	WorkingSetBytes uint64  `json:"workingSetBytes"`
	PrivateBytes    uint64  `json:"privateBytes"`
	MemoryMB        float64 `json:"memoryMb"`
	PrivateMB       float64 `json:"privateMb"`
	CPUPercent      float64 `json:"cpuPercent"`
	TotalCPUTimeNs  int64   `json:"-"`
}

// SystemMemoryStats describes host physical memory totals and usage.
type SystemMemoryStats struct {
	TotalMB     float64 `json:"totalMb"`
	UsedMB      float64 `json:"usedMb"`
	UsedPercent float64 `json:"usedPercent"`
}

type cpuSamplePoint struct {
	totalCPUNs int64
	sampledAt  time.Time
}

// ResourceSampler computes per-key CPU deltas and reads Windows process/system memory cleanly.
type ResourceSampler struct {
	mu      sync.Mutex
	history map[string]cpuSamplePoint
}

// NewResourceSampler initializes a lightweight sampler.
func NewResourceSampler() *ResourceSampler {
	return &ResourceSampler{
		history: make(map[string]cpuSamplePoint),
	}
}

// SamplePIDs measures aggregated memory and CPU delta across pids under cacheKey.
func (s *ResourceSampler) SamplePIDs(cacheKey string, pids []int) (ProcessResourceUsage, bool) {
	now := time.Now()
	var totalWS uint64
	var totalPriv uint64
	var totalCPUNs int64
	aliveCount := 0
	primaryPID := 0

	seenPID := make(map[int]bool, len(pids))
	for _, pid := range pids {
		if pid <= 0 || seenPID[pid] {
			continue
		}
		seenPID[pid] = true

		ws, priv, cpuNs, ok := querySingleProcess(pid)
		if !ok {
			continue
		}
		if primaryPID == 0 {
			primaryPID = pid
		}
		aliveCount++
		totalWS += ws
		totalPriv += priv
		totalCPUNs += cpuNs
	}

	if aliveCount == 0 {
		s.Forget(cacheKey)
		return ProcessResourceUsage{}, false
	}

	cpuPct := 0.0
	s.mu.Lock()
	if prev, ok := s.history[cacheKey]; ok {
		wallNs := float64(now.Sub(prev.sampledAt).Nanoseconds())
		cpuDelta := float64(totalCPUNs - prev.totalCPUNs)
		cores := float64(runtime.NumCPU())
		if cores < 1 {
			cores = 1
		}
		if wallNs > 0 && cpuDelta >= 0 {
			cpuPct = (cpuDelta / (wallNs * cores)) * 100.0
			if cpuPct > 100.0 {
				cpuPct = 100.0
			}
			cpuPct = math.Round(cpuPct*10) / 10
		}
	}
	s.history[cacheKey] = cpuSamplePoint{
		totalCPUNs: totalCPUNs,
		sampledAt:  now,
	}
	s.mu.Unlock()

	return ProcessResourceUsage{
		PID:             primaryPID,
		ProcessCount:    aliveCount,
		WorkingSetBytes: totalWS,
		PrivateBytes:    totalPriv,
		MemoryMB:        round1(float64(totalWS) / (1024 * 1024)),
		PrivateMB:       round1(float64(totalPriv) / (1024 * 1024)),
		CPUPercent:      cpuPct,
		TotalCPUTimeNs:  totalCPUNs,
	}, true
}

// Forget removes cached CPU sample history for keys no longer active.
func (s *ResourceSampler) Forget(cacheKey string) {
	s.mu.Lock()
	delete(s.history, cacheKey)
	s.mu.Unlock()
}

// PruneExcept drops cached history entries whose keys are not in keepKeys.
func (s *ResourceSampler) PruneExcept(keepKeys map[string]bool) {
	s.mu.Lock()
	for k := range s.history {
		if !keepKeys[k] {
			delete(s.history, k)
		}
	}
	s.mu.Unlock()
}

// ListProcessIDs returns all PIDs currently assigned to this JobHandle.
func (j *JobHandle) ListProcessIDs() []int {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	var list jobObjectBasicProcessIDList
	var retLen uint32
	err := windows.QueryInformationJobObject(
		j.handle,
		windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(&list)),
		uint32(unsafe.Sizeof(list)),
		&retLen,
	)
	// ERROR_MORE_DATA is acceptable: we still read up to len(list.ProcessIdList).
	if err != nil && err != windows.ERROR_MORE_DATA {
		return nil
	}
	count := int(list.NumberOfProcessIdsInList)
	if count > len(list.ProcessIdList) {
		count = len(list.ProcessIdList)
	}
	pids := make([]int, 0, count)
	for i := 0; i < count; i++ {
		if list.ProcessIdList[i] > 0 {
			pids = append(pids, int(list.ProcessIdList[i]))
		}
	}
	return pids
}

// SnapshotInstancePIDs returns active PIDs associated with a managed instance (whole Job tree when available).
func (m *ProcessManager) SnapshotInstancePIDs(id string) []int {
	m.mu.RLock()
	entry, ok := m.procs[id]
	if !ok {
		m.mu.RUnlock()
		return nil
	}
	pid := entry.state.PID
	job := entry.job
	m.mu.RUnlock()

	if pid <= 0 {
		return nil
	}
	if job != nil {
		if jobPIDs := job.ListProcessIDs(); len(jobPIDs) > 0 {
			return jobPIDs
		}
	}
	return []int{pid}
}

// QuerySystemMemory returns host physical memory usage via GlobalMemoryStatusEx.
func QuerySystemMemory() SystemMemoryStats {
	var mem memoryStatusEx
	mem.length = uint32(unsafe.Sizeof(mem))
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem)))
	if r1 == 0 || mem.totalPhys == 0 {
		return SystemMemoryStats{}
	}
	used := uint64(0)
	if mem.totalPhys > mem.availPhys {
		used = mem.totalPhys - mem.availPhys
	}
	pct := float64(used) / float64(mem.totalPhys) * 100.0
	return SystemMemoryStats{
		TotalMB:     round1(float64(mem.totalPhys) / (1024 * 1024)),
		UsedMB:      round1(float64(used) / (1024 * 1024)),
		UsedPercent: round1(pct),
	}
}

func querySingleProcess(pid int) (workingSet uint64, privateBytes uint64, cpuNs int64, ok bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, 0, 0, false
	}
	defer windows.CloseHandle(h)

	var mem processMemoryCountersEx
	mem.cb = uint32(unsafe.Sizeof(mem))
	r1, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&mem)),
		uintptr(mem.cb),
	)
	if r1 == 0 {
		return 0, 0, 0, false
	}

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err == nil {
		cpuNs = filetimeDurationNs(kernel) + filetimeDurationNs(user)
	}

	return uint64(mem.workingSetSize), uint64(mem.privateUsage), cpuNs, true
}

func filetimeDurationNs(ft windows.Filetime) int64 {
	ticks := (uint64(ft.HighDateTime) << 32) | uint64(ft.LowDateTime)
	return int64(ticks * 100)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
