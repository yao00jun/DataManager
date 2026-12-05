package service

import (
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	"datamanager/internal/config"
	"datamanager/internal/process"
)

// InstanceMetrics represents live CPU, memory, and uptime metrics for one running service instance.
type InstanceMetrics struct {
	InstanceID    string  `json:"instanceId"`
	Name          string  `json:"name"`
	Engine        string  `json:"engine"`
	Version       string  `json:"version"`
	Port          int     `json:"port"`
	PID           int     `json:"pid"`
	ProcessCount  int     `json:"processCount"`
	Status        string  `json:"status"`
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryMB      float64 `json:"memoryMb"`
	PrivateMB     float64 `json:"privateMb"`
	MemoryShare   float64 `json:"memoryShare"` // Share (%) relative to host total physical memory
	UptimeSeconds int64   `json:"uptimeSeconds"`
	UptimeText    string  `json:"uptimeText"`
}

// MetricsSnapshot summarizes host, DataManager self, and all running service metrics.
type MetricsSnapshot struct {
	SampledAt               string            `json:"sampledAt"`
	SelfPID                 int               `json:"selfPid"`
	SelfMemoryMB            float64           `json:"selfMemoryMb"`
	SelfCPUPercent          float64           `json:"selfCpuPercent"`
	SystemMemoryTotalMB     float64           `json:"systemMemoryTotalMb"`
	SystemMemoryUsedMB      float64           `json:"systemMemoryUsedMb"`
	SystemMemoryUsedPercent float64           `json:"systemMemoryUsedPercent"`
	TotalServicesMemoryMB   float64           `json:"totalServicesMemoryMb"`
	TotalServicesCPUPercent float64           `json:"totalServicesCpuPercent"`
	RunningCount            int               `json:"runningCount"`
	Instances               []InstanceMetrics `json:"instances"`
}

// MetricsService provides on-demand lightweight process resource snapshots to the UI.
type MetricsService struct {
	instStore *config.InstancesStore
	procMgr   *process.ProcessManager
	sampler   *process.ResourceSampler
}

// NewMetricsService creates a MetricsService.
func NewMetricsService(instStore *config.InstancesStore, procMgr *process.ProcessManager) *MetricsService {
	return &MetricsService{
		instStore: instStore,
		procMgr:   procMgr,
		sampler:   process.NewResourceSampler(),
	}
}

// SampleMetrics captures current memory, CPU delta, and uptime for active instances and DataManager itself.
func (s *MetricsService) SampleMetrics() MetricsSnapshot {
	now := time.Now()
	sysMem := process.QuerySystemMemory()
	selfPID := os.Getpid()
	selfUsage, _ := s.sampler.SamplePIDs("self", []int{selfPID})

	snap := MetricsSnapshot{
		SampledAt:               now.Format("15:04:05"),
		SelfPID:                 selfPID,
		SelfMemoryMB:            selfUsage.MemoryMB,
		SelfCPUPercent:          selfUsage.CPUPercent,
		SystemMemoryTotalMB:     sysMem.TotalMB,
		SystemMemoryUsedMB:      sysMem.UsedMB,
		SystemMemoryUsedPercent: sysMem.UsedPercent,
		Instances:               make([]InstanceMetrics, 0),
	}

	if s.instStore == nil || s.procMgr == nil {
		return snap
	}

	keepKeys := map[string]bool{"self": true}
	var sumMem, sumCPU float64

	for _, inst := range s.instStore.List() {
		st := s.procMgr.Snapshot(inst.ID)
		if st.Status != process.StatusRunning && st.Status != process.StatusStarting {
			continue
		}
		pids := s.procMgr.SnapshotInstancePIDs(inst.ID)
		if len(pids) == 0 && st.PID > 0 {
			pids = []int{st.PID}
		}
		cacheKey := "inst:" + inst.ID
		keepKeys[cacheKey] = true

		usage, ok := s.sampler.SamplePIDs(cacheKey, pids)
		if !ok {
			usage = process.ProcessResourceUsage{PID: st.PID, ProcessCount: 1}
		}

		uptimeSec, uptimeText := computeUptime(st.StartedAt, now)
		share := 0.0
		if sysMem.TotalMB > 0 && usage.MemoryMB > 0 {
			share = math.Round((usage.MemoryMB/sysMem.TotalMB*100)*10) / 10
		}

		item := InstanceMetrics{
			InstanceID:    inst.ID,
			Name:          inst.Name,
			Engine:        inst.Engine,
			Version:       inst.Version,
			Port:          inst.Port,
			PID:           st.PID,
			ProcessCount:  usage.ProcessCount,
			Status:        st.Status,
			CPUPercent:    usage.CPUPercent,
			MemoryMB:      usage.MemoryMB,
			PrivateMB:     usage.PrivateMB,
			MemoryShare:   share,
			UptimeSeconds: uptimeSec,
			UptimeText:    uptimeText,
		}
		snap.Instances = append(snap.Instances, item)
		sumMem += usage.MemoryMB
		sumCPU += usage.CPUPercent
	}

	s.sampler.PruneExcept(keepKeys)

	sort.Slice(snap.Instances, func(i, j int) bool {
		if snap.Instances[i].MemoryMB == snap.Instances[j].MemoryMB {
			return snap.Instances[i].Name < snap.Instances[j].Name
		}
		return snap.Instances[i].MemoryMB > snap.Instances[j].MemoryMB
	})

	snap.RunningCount = len(snap.Instances)
	snap.TotalServicesMemoryMB = math.Round(sumMem*10) / 10
	snap.TotalServicesCPUPercent = math.Round(math.Min(100.0, sumCPU)*10) / 10
	return snap
}

func computeUptime(startedAtRFC string, now time.Time) (int64, string) {
	if startedAtRFC == "" {
		return 0, "启动中"
	}
	started, err := time.Parse(time.RFC3339, startedAtRFC)
	if err != nil {
		return 0, "-"
	}
	dur := now.Sub(started)
	if dur < 0 {
		dur = 0
	}
	secs := int64(dur.Seconds())
	if secs < 60 {
		return secs, fmt.Sprintf("%ds", secs)
	}
	mins := secs / 60
	remSec := secs % 60
	if mins < 60 {
		return secs, fmt.Sprintf("%dm%ds", mins, remSec)
	}
	hours := mins / 60
	remMin := mins % 60
	if hours < 24 {
		return secs, fmt.Sprintf("%dh%dm", hours, remMin)
	}
	days := hours / 24
	remHr := hours % 24
	return secs, fmt.Sprintf("%dd%dh", days, remHr)
}
