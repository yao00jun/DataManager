package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/sys/windows"
)

// PathValidation summarizes write permission, free space, and compatibility checks for a target directory.
type PathValidation struct {
	InputPath    string   `json:"inputPath"`
	ResolvedPath string   `json:"resolvedPath"`
	Exists       bool     `json:"exists"`
	Writable     bool     `json:"writable"`
	FreeBytes    uint64   `json:"freeBytes"`
	FreeGB       float64  `json:"freeGB"`
	HasSpaces    bool     `json:"hasSpaces"`
	HasNonASCII  bool     `json:"hasNonASCII"`
	Warnings     []string `json:"warnings"`
	Error        string   `json:"error"`
}

// EnsureDir creates a directory and all missing parents.
func EnsureDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("directory path cannot be empty")
	}
	return os.MkdirAll(filepath.Clean(dir), 0o755)
}

// WriteFileAtomic writes data to a temp file in the same directory, syncs it, and atomically renames it.
func WriteFileAtomic(filePath string, data []byte, perm os.FileMode) error {
	cleaned := filepath.Clean(filePath)
	dir := filepath.Dir(cleaned)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, cleaned); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}

// ReadJSONFile reads and unmarshals a JSON file into out.
func ReadJSONFile[T any](filePath string, out *T) error {
	data, err := os.ReadFile(filepath.Clean(filePath))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// WriteJSONAtomic marshals val with indentation and writes it atomically.
func WriteJSONAtomic[T any](filePath string, val T) error {
	data, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	data = append(data, '\n')
	return WriteFileAtomic(filePath, data, 0o644)
}

// NormalizeStoragePath converts targetPath into a relative path if it is inside appRoot,
// or keeps it as a cleaned absolute path when stored elsewhere (e.g., another drive).
func NormalizeStoragePath(appRoot, targetPath string) (string, error) {
	trimmedTarget := strings.TrimSpace(targetPath)
	if trimmedTarget == "" {
		return "", nil
	}

	absRoot, err := filepath.Abs(filepath.Clean(appRoot))
	if err != nil {
		return "", fmt.Errorf("resolve appRoot: %w", err)
	}

	var absTarget string
	if filepath.IsAbs(trimmedTarget) {
		absTarget = filepath.Clean(trimmedTarget)
	} else {
		absTarget, err = filepath.Abs(filepath.Join(absRoot, trimmedTarget))
		if err != nil {
			return "", fmt.Errorf("resolve targetPath: %w", err)
		}
	}

	if strings.EqualFold(absTarget, absRoot) {
		return ".", nil
	}

	prefix := absRoot
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}

	if len(absTarget) > len(prefix) && strings.EqualFold(absTarget[:len(prefix)], prefix) {
		return absTarget[len(prefix):], nil
	}

	return absTarget, nil
}

// ResolvePath resolves a stored path (relative to appRoot or absolute) into a cleaned absolute path.
func ResolvePath(appRoot, storedPath string) string {
	trimmed := strings.TrimSpace(storedPath)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	return filepath.Clean(filepath.Join(appRoot, trimmed))
}

// IsPortableRelative reports whether storedPath is stored relative to AppRoot.
func IsPortableRelative(storedPath string) bool {
	trimmed := strings.TrimSpace(storedPath)
	return trimmed != "" && !filepath.IsAbs(trimmed)
}

// ValidatePath checks directory existence, write access, free disk space, and path character risks.
func ValidatePath(appRoot, rawPath string) PathValidation {
	res := PathValidation{
		InputPath: rawPath,
		Warnings:  []string{},
	}

	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		res.Error = "路径不能为空"
		return res
	}

	resolved := ResolvePath(appRoot, trimmed)
	absResolved, err := filepath.Abs(resolved)
	if err == nil {
		resolved = absResolved
	}
	res.ResolvedPath = resolved

	if strings.ContainsRune(resolved, ' ') {
		res.HasSpaces = true
		res.Warnings = append(res.Warnings, "路径包含空格，配置文件将自动转义引号，但部分老旧工具链可能对空格支持不佳")
	}
	for _, r := range resolved {
		if r > unicode.MaxASCII {
			res.HasNonASCII = true
			res.Warnings = append(res.Warnings, "路径包含中文或非 ASCII 字符，部分老版本 MySQL（如 5.7）可能不兼容中文目录")
			break
		}
	}

	if info, statErr := os.Stat(resolved); statErr == nil {
		if !info.IsDir() {
			res.Error = "目标路径已存在且不是文件夹"
			return res
		}
		res.Exists = true
	}

	probeDir := findNearestExistingDir(resolved)
	if probeDir == "" {
		res.Error = "无法找到可用的磁盘路径或盘符不存在"
		return res
	}

	if testFile, err := os.CreateTemp(probeDir, ".dm_write_test_*"); err == nil {
		name := testFile.Name()
		_ = testFile.Close()
		_ = os.Remove(name)
		res.Writable = true
	} else {
		res.Error = fmt.Sprintf("目录不可写（可能缺少权限）: %v", err)
	}

	if freeBytes, err := getDiskFreeBytes(probeDir); err == nil {
		res.FreeBytes = freeBytes
		res.FreeGB = float64(freeBytes) / (1024 * 1024 * 1024)
		if res.FreeGB < 1.0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("所在磁盘可用空间仅剩 %.2f GB，安装大型数据库可能空间不足", res.FreeGB))
		}
	}

	return res
}

func findNearestExistingDir(target string) string {
	curr := filepath.Clean(target)
	for {
		if info, err := os.Stat(curr); err == nil && info.IsDir() {
			return curr
		}
		parent := filepath.Dir(curr)
		if parent == curr {
			return ""
		}
		curr = parent
	}
}

func getDiskFreeBytes(dirPath string) (uint64, error) {
	ptr, err := windows.UTF16PtrFromString(dirPath)
	if err != nil {
		return 0, err
	}
	var freeBytesAvailable uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeBytesAvailable, nil, nil); err != nil {
		return 0, err
	}
	return freeBytesAvailable, nil
}
