package service

import "datamanager/internal/process"

// LogService exposes buffered and live logs to the frontend Log Viewer.
type LogService struct {
	hub *process.LogHub
}

// NewLogService creates a LogService backed by LogHub.
func NewLogService(hub *process.LogHub) *LogService {
	return &LogService{hub: hub}
}

// GetLogs returns buffered log lines for a given instance ID.
func (s *LogService) GetLogs(instanceID string) []process.LogLine {
	return s.hub.GetLogs(instanceID)
}

// ClearLogs clears buffered log lines for a given instance ID.
func (s *LogService) ClearLogs(instanceID string) {
	s.hub.Clear(instanceID)
}
