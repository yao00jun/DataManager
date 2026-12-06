package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const CurrentInstancesSchemaVersion = 1

// ServiceInstance represents a persisted MySQL or Redis installation entry.
type ServiceInstance struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Engine          string `json:"engine"` // "mysql" | "mariadb" | "postgresql" | "mongodb" | "redis" | "minio"
	Version         string `json:"version"`
	Source          string `json:"source"` // "downloaded" | "imported"
	InstallPath     string `json:"installPath"`
	DataPath        string `json:"dataPath"`
	ConfigPath      string `json:"configPath"`
	LogPath         string `json:"logPath"`
	Port            int    `json:"port"`
	BindAddress     string `json:"bindAddress"`
	DefaultUser     string `json:"defaultUser,omitempty"`
	DefaultPassword string `json:"defaultPassword,omitempty"`
	Initialized     bool   `json:"initialized"`
	CreatedAt       string `json:"createdAt"`
}

// InstancesFile is the serialized envelope stored in data/instances.json.
type InstancesFile struct {
	SchemaVersion int               `json:"schemaVersion"`
	Instances     []ServiceInstance `json:"instances"`
}

// InstanceView enriches ServiceInstance with runtime-resolved paths and existence flags for the UI.
type InstanceView struct {
	ServiceInstance
	ResolvedInstallPath string `json:"resolvedInstallPath"`
	ResolvedDataPath    string `json:"resolvedDataPath"`
	ResolvedConfigPath  string `json:"resolvedConfigPath"`
	ResolvedLogPath     string `json:"resolvedLogPath"`
	IsPortableRelative  bool   `json:"isPortableRelative"`
	InstallDirExists    bool   `json:"installDirExists"`
	ExeExists           bool   `json:"exeExists"`
	Status              string `json:"status"` // "stopped" | "starting" | "running" | "stopping" | "error"
	PID                 int    `json:"pid"`
	StartedAt           string `json:"startedAt"`
	LastError           string `json:"lastError"`
	ConnectionString    string `json:"connectionString"`
	ConsoleURL          string `json:"consoleUrl,omitempty"`
}

// InstancesStore manages thread-safe CRUD and atomic persistence of data/instances.json.
type InstancesStore struct {
	mu       sync.RWMutex
	paths    AppPaths
	filePath string
	items    []ServiceInstance
}

// NewInstancesStore loads or creates data/instances.json.
func NewInstancesStore(paths AppPaths) (*InstancesStore, error) {
	store := &InstancesStore{
		paths:    paths,
		filePath: filepath.Join(paths.DataDir, "instances.json"),
		items:    []ServiceInstance{},
	}
	if err := store.loadOrInit(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *InstancesStore) loadOrInit() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := EnsureDir(s.paths.DataDir); err != nil {
		return err
	}

	var file InstancesFile
	err := ReadJSONFile(s.filePath, &file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s.saveLocked()
		}
		return err
	}

	if file.Instances == nil {
		s.items = []ServiceInstance{}
	} else {
		s.items = file.Instances
	}
	return nil
}

func (s *InstancesStore) saveLocked() error {
	return WriteJSONAtomic(s.filePath, InstancesFile{
		SchemaVersion: CurrentInstancesSchemaVersion,
		Instances:     s.items,
	})
}

// List returns all persisted instances.
func (s *InstancesStore) List() []ServiceInstance {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]ServiceInstance, len(s.items))
	copy(out, s.items)
	return out
}

// GetByID looks up a persisted instance by ID.
func (s *InstancesStore) GetByID(id string) (ServiceInstance, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, item := range s.items {
		if item.ID == id {
			return item, true
		}
	}
	return ServiceInstance{}, false
}

// Add appends a new instance, normalizing all paths against AppRoot, and persists atomically.
func (s *InstancesStore) Add(inst ServiceInstance) (ServiceInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	norm, err := s.normalizeInstance(inst)
	if err != nil {
		return ServiceInstance{}, err
	}
	if norm.CreatedAt == "" {
		norm.CreatedAt = time.Now().Format(time.RFC3339)
	}

	for _, existing := range s.items {
		if existing.ID == norm.ID {
			return ServiceInstance{}, fmt.Errorf("instance id already exists: %s", norm.ID)
		}
	}

	s.items = append(s.items, norm)
	if err := s.saveLocked(); err != nil {
		s.items = s.items[:len(s.items)-1]
		return ServiceInstance{}, err
	}
	return norm, nil
}

// Update replaces an existing instance by ID and persists atomically.
func (s *InstancesStore) Update(inst ServiceInstance) (ServiceInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	norm, err := s.normalizeInstance(inst)
	if err != nil {
		return ServiceInstance{}, err
	}

	for i, existing := range s.items {
		if existing.ID == norm.ID {
			prev := existing
			s.items[i] = norm
			if err := s.saveLocked(); err != nil {
				s.items[i] = prev
				return ServiceInstance{}, err
			}
			return norm, nil
		}
	}
	return ServiceInstance{}, fmt.Errorf("instance not found: %s", norm.ID)
}

// Remove deletes an instance from the store by ID and persists atomically.
func (s *InstancesStore) Remove(id string) (ServiceInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.items {
		if existing.ID == id {
			next := append([]ServiceInstance{}, s.items[:i]...)
			next = append(next, s.items[i+1:]...)
			prev := s.items
			s.items = next
			if err := s.saveLocked(); err != nil {
				s.items = prev
				return ServiceInstance{}, err
			}
			return existing, nil
		}
	}
	return ServiceInstance{}, fmt.Errorf("instance not found: %s", id)
}

func (s *InstancesStore) normalizeInstance(inst ServiceInstance) (ServiceInstance, error) {
	var err error
	if inst.InstallPath, err = NormalizeStoragePath(s.paths.AppRoot, inst.InstallPath); err != nil {
		return inst, err
	}
	if inst.DataPath, err = NormalizeStoragePath(s.paths.AppRoot, inst.DataPath); err != nil {
		return inst, err
	}
	if inst.ConfigPath, err = NormalizeStoragePath(s.paths.AppRoot, inst.ConfigPath); err != nil {
		return inst, err
	}
	if inst.LogPath, err = NormalizeStoragePath(s.paths.AppRoot, inst.LogPath); err != nil {
		return inst, err
	}
	return inst, nil
}
