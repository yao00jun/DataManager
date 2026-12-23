package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"datamanager/internal/config"
	"datamanager/internal/downloader"
)

// Item describes one downloadable portable package in the software catalog.
type Item struct {
	ID            string   `json:"id"`
	Engine        string   `json:"engine"`
	Version       string   `json:"version"`
	DisplayName   string   `json:"displayName"`
	Description   string   `json:"description"`
	Arch          string   `json:"arch"`
	SizeBytes     int64    `json:"sizeBytes"`
	SHA256        string   `json:"sha256"`
	URLs          []string `json:"urls"`
	DefaultPort   int      `json:"defaultPort"`
	StripTopDir   bool     `json:"stripTopDir"`
	PackageFormat string   `json:"packageFormat,omitempty"` // "zip" (default) | "exe"
	BinaryName    string   `json:"binaryName,omitempty"`    // target filename when PackageFormat == "exe"
	Recommended   bool     `json:"recommended"`
}

// Store manages the software catalog with embedded defaults and optional remote refresh cache.
type Store struct {
	mu           sync.RWMutex
	cachePath    string
	defaultItems []Item
	items        []Item
}

// NewStore loads catalog_cache.json if present, otherwise falls back to embedded defaultJSON.
func NewStore(paths config.AppPaths, defaultJSON []byte) (*Store, error) {
	var defaults []Item
	if err := json.Unmarshal(defaultJSON, &defaults); err != nil {
		return nil, fmt.Errorf("parse embedded catalog: %w", err)
	}

	s := &Store{
		cachePath:    filepath.Join(paths.DataDir, "catalog_cache.json"),
		defaultItems: defaults,
		items:        append([]Item{}, defaults...),
	}

	var cached []Item
	if err := config.ReadJSONFile(s.cachePath, &cached); err == nil && len(cached) > 0 {
		s.items = mergeBuiltinCatalog(cached, defaults)
	} else if !errors.Is(err, os.ErrNotExist) && err == nil && len(cached) == 0 {
		s.items = append([]Item{}, defaults...)
	}

	return s, nil
}

// mergeBuiltinCatalog preserves cached items while appending any newly added built-in defaults.
func mergeBuiltinCatalog(cached, defaults []Item) []Item {
	seen := make(map[string]bool, len(cached))
	out := make([]Item, 0, len(cached)+len(defaults))
	for _, item := range cached {
		seen[item.ID] = true
		out = append(out, item)
	}
	for _, def := range defaults {
		if !seen[def.ID] {
			out = append(out, def)
		}
	}
	return out
}

// List returns all catalog items.
func (s *Store) List() []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Item, len(s.items))
	copy(out, s.items)
	return out
}

// FindByID looks up one catalog item by ID.
func (s *Store) FindByID(id string) (Item, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, item := range s.items {
		if item.ID == id {
			return item, true
		}
	}
	return Item{}, false
}

// Refresh fetches an updated catalog JSON from remoteURL if provided, or resets to embedded defaults.
func (s *Store) Refresh(ctx context.Context, remoteURL string, proxyCfg config.ProxyConfig) ([]Item, error) {
	if remoteURL == "" {
		snapshot := append([]Item{}, s.defaultItems...)
		s.mu.Lock()
		s.items = snapshot
		s.mu.Unlock()
		_ = config.WriteJSONAtomic(s.cachePath, snapshot)
		return s.List(), nil
	}

	client := downloader.NewHTTPClient(proxyCfg, 20*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remoteURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "DataManager-Portable/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("拉取软件清单失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("拉取软件清单返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}

	var next []Item
	if err := json.Unmarshal(body, &next); err != nil {
		return nil, fmt.Errorf("清单 JSON 格式无效: %w", err)
	}
	if len(next) == 0 {
		return nil, fmt.Errorf("远端清单为空")
	}

	s.mu.Lock()
	s.items = next
	s.mu.Unlock()
	_ = config.WriteJSONAtomic(s.cachePath, next)

	return s.List(), nil
}
