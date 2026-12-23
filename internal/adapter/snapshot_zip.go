package adapter

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamanager/internal/config"
)

// ZipDirectory archives all files inside srcDir atomically into dstZipPath.
func ZipDirectory(srcDir string, dstZipPath string) (int64, error) {
	cleanedSrc := filepath.Clean(strings.TrimSpace(srcDir))
	cleanedDst := filepath.Clean(strings.TrimSpace(dstZipPath))
	if cleanedSrc == "" || cleanedDst == "" {
		return 0, fmt.Errorf("源目录或目标归档路径不能为空")
	}

	info, err := os.Stat(cleanedSrc)
	if err != nil {
		return 0, fmt.Errorf("读取数据目录失败: %w", err)
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("源路径不是有效目录: %s", cleanedSrc)
	}

	if err := config.EnsureDir(filepath.Dir(cleanedDst)); err != nil {
		return 0, err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(cleanedDst), ".dm-zip-*.tmp")
	if err != nil {
		return 0, err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		_ = tmpFile.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmpFile)
	walkErr := filepath.WalkDir(cleanedSrc, func(path string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if path == cleanedSrc {
			return nil
		}
		nameLower := strings.ToLower(d.Name())
		if nameLower == "mongod.lock" || strings.HasSuffix(nameLower, ".tmp") {
			return nil
		}

		rel, err := filepath.Rel(cleanedSrc, path)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)

		fi, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			_, err := zw.Create(slashRel + "/")
			return err
		}

		hdr, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		hdr.Name = slashRel
		hdr.Method = zip.Deflate

		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, f)
		_ = f.Close()
		return copyErr
	})
	if walkErr != nil {
		_ = zw.Close()
		return 0, fmt.Errorf("打包目录失败: %w", walkErr)
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	if err := tmpFile.Sync(); err != nil {
		return 0, err
	}
	if err := tmpFile.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, cleanedDst); err != nil {
		return 0, err
	}
	cleanup = false

	finalInfo, err := os.Stat(cleanedDst)
	if err != nil {
		return 0, err
	}
	return finalInfo.Size(), nil
}

// RestoreDirectoryFromZip extracts a zip snapshot into dstDir with ZipSlip protection and rollback safety.
func RestoreDirectoryFromZip(zipPath string, dstDir string) error {
	cleanedZip := filepath.Clean(strings.TrimSpace(zipPath))
	cleanedDst := filepath.Clean(strings.TrimSpace(dstDir))
	if cleanedZip == "" || cleanedDst == "" {
		return fmt.Errorf("备份文件或目标目录不能为空")
	}

	zr, err := zip.OpenReader(cleanedZip)
	if err != nil {
		return fmt.Errorf("打开归档备份失败: %w", err)
	}
	defer zr.Close()

	parentDir := filepath.Dir(cleanedDst)
	if err := config.EnsureDir(parentDir); err != nil {
		return err
	}

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	stagingDir := filepath.Join(parentDir, ".dm-restore-stage-"+stamp)
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return err
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	prefix := stagingDir + string(os.PathSeparator)
	const maxRestoreBytes int64 = 8 << 30 // 8 GiB cap
	var totalWritten int64
	for _, entry := range zr.File {
		if entry.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝还原包含符号链接的快照条目: %s", entry.Name)
		}
		rel := filepath.FromSlash(strings.TrimLeft(entry.Name, "/\\"))
		if rel == "" || rel == "." {
			continue
		}
		target := filepath.Clean(filepath.Join(stagingDir, rel))
		if target != stagingDir && !strings.HasPrefix(target, prefix) {
			return fmt.Errorf("检测到非法归档路径（ZipSlip 防护）: %s", entry.Name)
		}

		if entry.FileInfo().IsDir() || strings.HasSuffix(entry.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		remaining := maxRestoreBytes - totalWritten
		if remaining <= 0 {
			return fmt.Errorf("快照归档解压体积超出安全上限（8 GiB）")
		}
		rc, err := entry.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if n > remaining {
			return fmt.Errorf("快照归档解压体积超出安全上限（8 GiB）")
		}
		if closeErr != nil {
			return closeErr
		}
		totalWritten += n
	}

	rollbackDir := filepath.Join(parentDir, ".dm-restore-prev-"+stamp)
	hadOld := false
	if _, statErr := os.Stat(cleanedDst); statErr == nil {
		if err := os.Rename(cleanedDst, rollbackDir); err != nil {
			return fmt.Errorf("替换旧数据目录失败（可能仍有文件被占用）: %w", err)
		}
		hadOld = true
	}

	if err := os.Rename(stagingDir, cleanedDst); err != nil {
		if hadOld {
			_ = os.Rename(rollbackDir, cleanedDst)
		}
		return fmt.Errorf("切换还原数据目录失败: %w", err)
	}
	cleanupStaging = false

	if hadOld {
		_ = os.RemoveAll(rollbackDir)
	}
	return nil
}
