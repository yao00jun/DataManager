package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const CurrentBackupPoliciesSchemaVersion = 1

// BackupPolicy defines per-instance automatic backup schedule and retention rules.
type BackupPolicy struct {
	InstanceID    string `json:"instanceId"`
	Enabled       bool   `json:"enabled"`
	IntervalHours int    `json:"intervalHours"` // 1..168 (default 24)
	BackupOnStop  bool   `json:"backupOnStop"`
	MaxKeep       int    `json:"maxKeep"` // 0 = unlimited, >0 = keep latest N files
	LastBackupAt  string `json:"lastBackupAt"`
	LastStatus    string `json:"lastStatus"` // "" | "ok" | "error" | "skipped"
	LastError     string `json:"lastError"`
}

type backupPoliciesFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	Policies      []BackupPolicy `json:"policies"`
}

// DefaultBackupPolicy returns safe default schedule settings for an instance.
func DefaultBackupPolicy(instanceID string) BackupPolicy {
	return BackupPolicy{
		InstanceID:    strings.TrimSpace(instanceID),
		Enabled:       false,
		IntervalHours: 24,
		BackupOnStop:  false,
		MaxKeep:       5,
	}
}

// BackupPoliciesStore manages thread-safe persistence of data/backup_policies.json.
type BackupPoliciesStore struct {
	mu       sync.RWMutex
	paths    AppPaths
	filePath string
	items    map[string]BackupPolicy
}

// NewBackupPoliciesStore loads or creates data/backup_policies.json.
func NewBackupPoliciesStore(paths AppPaths) (*BackupPoliciesStore, error) {
	store := &BackupPoliciesStore{
		paths:    paths,
		filePath: filepath.Join(paths.DataDir, "backup_policies.json"),
		items:    make(map[string]BackupPolicy),
	}
	if err := store.loadOrInit(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *BackupPoliciesStore) loadOrInit() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := EnsureDir(s.paths.DataDir); err != nil {
		return err
	}

	var file backupPoliciesFile
	if err := ReadJSONFile(s.filePath, &file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s.saveLocked()
		}
		return err
	}

	for _, p := range file.Policies {
		norm := sanitizeBackupPolicy(p)
		if norm.InstanceID != "" {
			s.items[norm.InstanceID] = norm
		}
	}
	return nil
}

func (s *BackupPoliciesStore) saveLocked() error {
	list := make([]BackupPolicy, 0, len(s.items))
	for _, p := range s.items {
		list = append(list, p)
	}
	return WriteJSONAtomic(s.filePath, backupPoliciesFile{
		SchemaVersion: CurrentBackupPoliciesSchemaVersion,
		Policies:      list,
	})
}

// Get returns the configured policy for instanceID, or DefaultBackupPolicy if unset.
func (s *BackupPoliciesStore) Get(instanceID string) BackupPolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if p, ok := s.items[strings.TrimSpace(instanceID)]; ok {
		return p
	}
	return DefaultBackupPolicy(instanceID)
}

// List returns all saved backup policies.
func (s *BackupPoliciesStore) List() []BackupPolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]BackupPolicy, 0, len(s.items))
	for _, p := range s.items {
		out = append(out, p)
	}
	return out
}

// Save validates and persists a per-instance backup policy atomically.
func (s *BackupPoliciesStore) Save(in BackupPolicy) (BackupPolicy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	norm := sanitizeBackupPolicy(in)
	if norm.InstanceID == "" {
		return BackupPolicy{}, errors.New("instanceId 不能为空")
	}
	prev, hadPrev := s.items[norm.InstanceID]
	s.items[norm.InstanceID] = norm
	if err := s.saveLocked(); err != nil {
		if hadPrev {
			s.items[norm.InstanceID] = prev
		} else {
			delete(s.items, norm.InstanceID)
		}
		return BackupPolicy{}, err
	}
	return norm, nil
}

// Remove deletes a policy entry when an instance is removed.
func (s *BackupPoliciesStore) Remove(instanceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := strings.TrimSpace(instanceID)
	if _, ok := s.items[id]; !ok {
		return nil
	}
	prev := s.items[id]
	delete(s.items, id)
	if err := s.saveLocked(); err != nil {
		s.items[id] = prev
		return err
	}
	return nil
}

func sanitizeBackupPolicy(in BackupPolicy) BackupPolicy {
	out := in
	out.InstanceID = strings.TrimSpace(in.InstanceID)
	if out.IntervalHours <= 0 {
		out.IntervalHours = 24
	} else if out.IntervalHours > 168 {
		out.IntervalHours = 168
	}
	if out.MaxKeep < 0 {
		out.MaxKeep = 0
	} else if out.MaxKeep > 100 {
		out.MaxKeep = 100
	}
	return out
}
