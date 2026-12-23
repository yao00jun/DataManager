package process

import (
	"bufio"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

const maxLinesPerInstance = 2000

// LogLine represents a single structured log line from either DataManager or the service itself.
type LogLine struct {
	Seq        int64  `json:"seq"`
	InstanceID string `json:"instanceId"`
	Timestamp  string `json:"timestamp"`
	Source     string `json:"source"` // "manager" | "service"
	Level      string `json:"level"`  // "info" | "warn" | "error"
	Message    string `json:"message"`
}

// LogBatchPayload is pushed to the frontend via throttled `instance:log` events.
type LogBatchPayload struct {
	InstanceID string    `json:"instanceId"`
	Lines      []LogLine `json:"lines"`
}

// LogHub maintains ring-buffered logs per instance and throttled real-time log file tailing.
type LogHub struct {
	mu      sync.RWMutex
	seq     int64
	buffers map[string][]LogLine
	tails   map[string]chan struct{}
	emitFn  func(LogBatchPayload)
}

// NewLogHub creates a LogHub with an optional event emitter callback.
func NewLogHub(emitFn func(LogBatchPayload)) *LogHub {
	return &LogHub{
		buffers: make(map[string][]LogLine),
		tails:   make(map[string]chan struct{}),
		emitFn:  emitFn,
	}
}

// SetEmitter attaches or replaces the event emitter callback.
func (h *LogHub) SetEmitter(emitFn func(LogBatchPayload)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.emitFn = emitFn
}

// Append appends one log line into the instance's ring buffer and emits it.
func (h *LogHub) Append(instanceID, source, level, message string) {
	trimmed := strings.TrimRight(message, "\r\n")
	if trimmed == "" {
		return
	}

	h.mu.Lock()
	h.seq++
	line := LogLine{
		Seq:        h.seq,
		InstanceID: instanceID,
		Timestamp:  time.Now().Format("15:04:05.000"),
		Source:     source,
		Level:      level,
		Message:    trimmed,
	}
	buf := append(h.buffers[instanceID], line)
	if len(buf) > maxLinesPerInstance {
		buf = buf[len(buf)-maxLinesPerInstance:]
	}
	h.buffers[instanceID] = buf
	emit := h.emitFn
	h.mu.Unlock()

	if emit != nil {
		emit(LogBatchPayload{
			InstanceID: instanceID,
			Lines:      []LogLine{line},
		})
	}
}

// AppendBatch appends multiple lines from a service log file and emits them in one batch.
func (h *LogHub) AppendBatch(instanceID, source string, messages []string) {
	if len(messages) == 0 {
		return
	}

	lines := make([]LogLine, 0, len(messages))
	now := time.Now().Format("15:04:05.000")

	h.mu.Lock()
	buf := h.buffers[instanceID]
	for _, msg := range messages {
		trimmed := strings.TrimRight(msg, "\r\n")
		if trimmed == "" {
			continue
		}
		h.seq++
		level := inferLogLevel(trimmed)
		line := LogLine{
			Seq:        h.seq,
			InstanceID: instanceID,
			Timestamp:  now,
			Source:     source,
			Level:      level,
			Message:    trimmed,
		}
		buf = append(buf, line)
		lines = append(lines, line)
	}
	if len(buf) > maxLinesPerInstance {
		buf = buf[len(buf)-maxLinesPerInstance:]
	}
	h.buffers[instanceID] = buf
	emit := h.emitFn
	h.mu.Unlock()

	if emit != nil && len(lines) > 0 {
		emit(LogBatchPayload{
			InstanceID: instanceID,
			Lines:      lines,
		})
	}
}

// GetLogs returns a snapshot of buffered logs for an instance.
func (h *LogHub) GetLogs(instanceID string) []LogLine {
	h.mu.RLock()
	defer h.mu.RUnlock()

	src := h.buffers[instanceID]
	out := make([]LogLine, len(src))
	copy(out, src)
	return out
}

// LastLines returns up to n most recent messages (useful for crash diagnostics).
func (h *LogHub) LastLines(instanceID string, n int) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	src := h.buffers[instanceID]
	if len(src) == 0 || n <= 0 {
		return nil
	}
	start := len(src) - n
	if start < 0 {
		start = 0
	}
	out := make([]string, 0, len(src)-start)
	for _, item := range src[start:] {
		out = append(out, item.Message)
	}
	return out
}

// Clear clears buffered logs for an instance.
func (h *LogHub) Clear(instanceID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.buffers, instanceID)
}

// NewStreamWriter returns an io.Writer that pushes complete lines into LogHub without deadlocking on >256KB lines.
func (h *LogHub) NewStreamWriter(instanceID, source string) io.WriteCloser {
	pr, pw := io.Pipe()
	go func() {
		defer pr.Close()
		const maxLineBytes = 16 * 1024
		reader := bufio.NewReaderSize(pr, 4096)
		var buf []byte
		truncated := false
		for {
			part, isPrefix, err := reader.ReadLine()
			if len(part) > 0 {
				if len(buf) < maxLineBytes {
					remain := maxLineBytes - len(buf)
					if len(part) <= remain {
						buf = append(buf, part...)
					} else {
						buf = append(buf, part[:remain]...)
						truncated = true
					}
				} else {
					truncated = true
				}
			}
			if !isPrefix && (len(buf) > 0 || err == nil) {
				if len(buf) > 0 || truncated {
					text := string(buf)
					if truncated {
						text += " ...[truncated]"
					}
					h.Append(instanceID, source, inferLogLevel(text), text)
				}
				buf = buf[:0]
				truncated = false
			}
			if err != nil {
				if len(buf) > 0 {
					text := string(buf)
					if truncated {
						text += " ...[truncated]"
					}
					h.Append(instanceID, source, inferLogLevel(text), text)
				}
				return
			}
		}
	}()
	return pw
}

// StartTail begins incremental tailing of logPath from its current end (or up to last 4KB if existing).
func (h *LogHub) StartTail(instanceID, logPath string) {
	if logPath == "" {
		return
	}
	stopCh := make(chan struct{})
	h.mu.Lock()
	if prev, ok := h.tails[instanceID]; ok {
		close(prev)
	}
	h.tails[instanceID] = stopCh
	h.mu.Unlock()

	go h.tailLoop(instanceID, logPath, stopCh)
}

// StopTail stops active file tailing for an instance.
func (h *LogHub) StopTail(instanceID string) {
	h.mu.Lock()
	ch, ok := h.tails[instanceID]
	if ok {
		delete(h.tails, instanceID)
	}
	h.mu.Unlock()
	if ok {
		close(ch)
	}
}

func (h *LogHub) tailLoop(instanceID, logPath string, stopCh chan struct{}) {
	var offset int64
	if info, err := os.Stat(logPath); err == nil {
		// Read from near the end so we don't flood the UI with multi-MB historical logs.
		if info.Size() > 8*1024 {
			offset = info.Size() - 8*1024
		}
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	var partial string
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			info, err := os.Stat(logPath)
			if err != nil {
				continue
			}
			if info.Size() < offset {
				offset = 0
				partial = ""
			}
			if info.Size() == offset {
				continue
			}

			f, err := os.Open(logPath)
			if err != nil {
				continue
			}
			if _, seekErr := f.Seek(offset, io.SeekStart); seekErr != nil {
				_ = f.Close()
				continue
			}
			chunk, readErr := io.ReadAll(io.LimitReader(f, 256*1024))
			_ = f.Close()
			if readErr != nil || len(chunk) == 0 {
				continue
			}
			offset += int64(len(chunk))

			text := partial + string(chunk)
			lines := strings.Split(text, "\n")
			if !strings.HasSuffix(text, "\n") {
				partial = lines[len(lines)-1]
				lines = lines[:len(lines)-1]
			} else {
				partial = ""
				lines = lines[:len(lines)-1]
			}
			h.AppendBatch(instanceID, "service", lines)
		}
	}
}

func inferLogLevel(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "[error]") || strings.Contains(lower, "error:") || strings.Contains(lower, "fatal"):
		return "error"
	case strings.Contains(lower, "[warning]") || strings.Contains(lower, "warn"):
		return "warn"
	default:
		return "info"
	}
}
