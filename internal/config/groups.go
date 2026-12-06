package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const CurrentGroupsSchemaVersion = 1

// ServiceGroup represents a named bundle of instances started/stopped together for a project.
type ServiceGroup struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	WorkDir       string   `json:"workDir"`
	InstanceIDs   []string `json:"instanceIds"`
	StopConflicts bool     `json:"stopConflicts"`
	AutoStart     bool     `json:"autoStart,omitempty"`
	CreatedAt     string   `json:"createdAt"`
}

// GroupsFile is the persisted envelope in data/groups.json.
type GroupsFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	Groups        []ServiceGroup `json:"groups"`
}

// GroupsStore manages atomic persistence of data/groups.json.
type GroupsStore struct {
	mu       sync.RWMutex
	paths    AppPaths
	filePath string
	items    []ServiceGroup
}

// NewGroupsStore loads or creates data/groups.json.
func NewGroupsStore(paths AppPaths) (*GroupsStore, error) {
	s := &GroupsStore{
		paths:    paths,
		filePath: filepath.Join(paths.DataDir, "groups.json"),
		items:    []ServiceGroup{},
	}
	if err := s.loadOrInit(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *GroupsStore) loadOrInit() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := EnsureDir(s.paths.DataDir); err != nil {
		return err
	}
	var file GroupsFile
	err := ReadJSONFile(s.filePath, &file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s.saveLocked()
		}
		return err
	}
	if file.Groups == nil {
		s.items = []ServiceGroup{}
	} else {
		s.items = file.Groups
	}
	return nil
}

func (s *GroupsStore) saveLocked() error {
	return WriteJSONAtomic(s.filePath, GroupsFile{
		SchemaVersion: CurrentGroupsSchemaVersion,
		Groups:        s.items,
	})
}

// List returns a copy of all saved groups.
func (s *GroupsStore) List() []ServiceGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]ServiceGroup, len(s.items))
	for i, g := range s.items {
		g.InstanceIDs = append([]string{}, g.InstanceIDs...)
		out[i] = g
	}
	return out
}

// GetByID finds a group by ID.
func (s *GroupsStore) GetByID(id string) (ServiceGroup, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, g := range s.items {
		if g.ID == id {
			g.InstanceIDs = append([]string{}, g.InstanceIDs...)
			return g, true
		}
	}
	return ServiceGroup{}, false
}

// Paths returns the AppPaths used by this store.
func (s *GroupsStore) Paths() AppPaths {
	return s.paths
}

// ResolveWorkDir returns the resolved working directory for a group (falling back to AppRoot when empty).
func (s *GroupsStore) ResolveWorkDir(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return s.paths.AppRoot
	}
	return ResolvePath(s.paths.AppRoot, trimmed)
}

// Upsert inserts or updates a group atomically.
func (s *GroupsStore) Upsert(g ServiceGroup) (ServiceGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	g.InstanceIDs = dedupeNonEmpty(g.InstanceIDs)
	if trimmedWork := strings.TrimSpace(g.WorkDir); trimmedWork != "" {
		g.WorkDir, _ = NormalizeStoragePath(s.paths.AppRoot, ResolvePath(s.paths.AppRoot, trimmedWork))
	} else {
		g.WorkDir = ""
	}
	if g.CreatedAt == "" {
		g.CreatedAt = time.Now().Format(time.RFC3339)
	}

	for i, existing := range s.items {
		if existing.ID == g.ID {
			prev := existing
			s.items[i] = g
			if err := s.saveLocked(); err != nil {
				s.items[i] = prev
				return ServiceGroup{}, err
			}
			return g, nil
		}
	}

	s.items = append(s.items, g)
	if err := s.saveLocked(); err != nil {
		s.items = s.items[:len(s.items)-1]
		return ServiceGroup{}, err
	}
	return g, nil
}

// Remove deletes a group by ID.
func (s *GroupsStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.items {
		if existing.ID == id {
			prev := s.items
			next := append([]ServiceGroup{}, s.items[:i]...)
			next = append(next, s.items[i+1:]...)
			s.items = next
			if err := s.saveLocked(); err != nil {
				s.items = prev
				return err
			}
			return nil
		}
	}
	return fmt.Errorf("未找到指定服务组: %s", id)
}

func dedupeNonEmpty(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
