package downloader

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ExtractZipSafe extracts zipPath into targetDir safely:
// 1. Protects against ZipSlip path traversal.
// 2. Optionally strips a single shared top-level folder so binaries sit cleanly in targetDir.
// 3. Extracts into a staging directory first and atomically renames to targetDir.
func ExtractZipSafe(ctx context.Context, zipPath string, targetDir string, stripTopDir bool) error {
	cleanedTarget := filepath.Clean(targetDir)
	if err := ensureTargetReady(cleanedTarget); err != nil {
		return err
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开压缩包失败: %w", err)
	}
	defer zr.Close()

	commonTop := ""
	if stripTopDir {
		commonTop = detectCommonTopDir(zr.File)
	}

	parentDir := filepath.Dir(cleanedTarget)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return fmt.Errorf("创建目标父目录失败: %w", err)
	}

	stagingDir, err := os.MkdirTemp(parentDir, ".dm-staging-*")
	if err != nil {
		return fmt.Errorf("创建解压临时目录失败: %w", err)
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	stagingPrefix := stagingDir + string(os.PathSeparator)

	const (
		maxSingleEntryBytes  int64 = 1 << 30 // 1 GiB per file
		maxTotalExtractBytes int64 = 4 << 30 // 4 GiB total archive
	)
	var totalWritten int64

	for _, f := range zr.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝解压包含符号链接的压缩包条目: %s", f.Name)
		}

		// Normalize zip entry forward slashes and strip shared outer wrapper if applicable.
		rel := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "./")
		if commonTop != "" {
			if rel == commonTop || rel == commonTop+"/" {
				continue
			}
			rel = strings.TrimPrefix(rel, commonTop+"/")
		}
		rel = strings.Trim(rel, "/")
		if rel == "" {
			continue
		}

		destPath := filepath.Clean(filepath.Join(stagingDir, filepath.FromSlash(rel)))
		if !strings.HasPrefix(destPath, stagingPrefix) {
			return fmt.Errorf("检测到不安全的压缩包路径（ZipSlip）: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return err
		}

		remaining := maxTotalExtractBytes - totalWritten
		if remaining <= 0 {
			return fmt.Errorf("压缩包总解压体积超出安全上限（4 GiB）")
		}
		limit := maxSingleEntryBytes
		if remaining < limit {
			limit = remaining
		}
		written, err := copyZipEntryLimited(f, destPath, limit)
		if err != nil {
			return err
		}
		totalWritten += written
	}

	// Remove empty target directory placeholder if it existed before atomic rename.
	if info, statErr := os.Stat(cleanedTarget); statErr == nil && info.IsDir() {
		_ = os.Remove(cleanedTarget)
	}

	if err := os.Rename(stagingDir, cleanedTarget); err != nil {
		return fmt.Errorf("落盘到目标目录失败: %w", err)
	}
	cleanupStaging = false
	return nil
}

func ensureTargetReady(targetDir string) error {
	info, err := os.Stat(targetDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("目标路径已存在且不是文件夹: %s", targetDir)
	}
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("目标目录非空，为防止覆盖已有文件请更换其他目录: %s", targetDir)
	}
	return nil
}

func detectCommonTopDir(files []*zip.File) string {
	var top string
	allSingleTop := true
	for _, f := range files {
		clean := strings.TrimPrefix(strings.Trim(strings.ReplaceAll(f.Name, "\\", "/"), "/"), "./")
		if clean == "" {
			continue
		}
		parts := strings.Split(clean, "/")
		if len(parts) == 1 && !f.FileInfo().IsDir() {
			allSingleTop = false
			break
		}
		if top == "" {
			top = parts[0]
		} else if top != parts[0] {
			allSingleTop = false
			break
		}
	}
	if allSingleTop && top != "" {
		return top
	}

	// Apache Lounge zip packages place ReadMe/marker files at root alongside `Apache24/bin/httpd.exe`.
	// Detect a known nested server root folder so binaries flatten cleanly to targetDir/bin/httpd.exe.
	for _, f := range files {
		clean := strings.TrimPrefix(strings.Trim(strings.ReplaceAll(f.Name, "\\", "/"), "/"), "./")
		parts := strings.Split(clean, "/")
		if len(parts) == 3 &&
			strings.EqualFold(parts[1], "bin") &&
			strings.EqualFold(parts[2], "httpd.exe") {
			return parts[0]
		}
	}
	return ""
}

func copyZipEntryLimited(f *zip.File, destPath string, maxBytes int64) (int64, error) {
	src, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer src.Close()

	mode := f.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return 0, err
	}

	written, copyErr := io.Copy(dst, io.LimitReader(src, maxBytes+1))
	closeErr := dst.Close()
	if copyErr != nil {
		return written, copyErr
	}
	if written > maxBytes {
		return written, fmt.Errorf("压缩包条目体积超出安全上限: %s", f.Name)
	}
	if closeErr != nil {
		return written, closeErr
	}
	return written, nil
}
