package downloader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamanager/internal/config"
	"golang.org/x/sys/windows/registry"
)

// DefaultUserAgent uses a standard browser User-Agent so upstream binary mirrors (e.g. Apache Lounge) allow downloads.
const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// ProgressEvent reports real-time download and extraction progress to the UI.
type ProgressEvent struct {
	TaskID      string  `json:"taskId"`
	CatalogID   string  `json:"catalogId"`
	Name        string  `json:"name"`
	InstallDir  string  `json:"installDir"`
	Stage       string  `json:"stage"` // "downloading" | "verifying" | "extracting" | "registering" | "completed" | "failed" | "cancelled"
	Downloaded  int64   `json:"downloaded"`
	TotalBytes  int64   `json:"totalBytes"`
	Percent     float64 `json:"percent"`
	SpeedBytes  int64   `json:"speedBytes"`
	Message     string  `json:"message"`
	Error       string  `json:"error"`
}

// NewHTTPClient creates an HTTP client configured according to ProxyConfig.
func NewHTTPClient(proxyCfg config.ProxyConfig, timeout time.Duration) *http.Client {
	transport := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}

	switch proxyCfg.Mode {
	case "direct":
		transport.Proxy = nil
	case "custom":
		raw := strings.TrimSpace(proxyCfg.CustomURL)
		if raw != "" {
			if !strings.Contains(raw, "://") {
				raw = "http://" + raw
			}
			if parsed, err := url.Parse(raw); err == nil {
				transport.Proxy = http.ProxyURL(parsed)
			}
		}
	default: // "system"
		if sysURL := resolveWindowsSystemProxy(); sysURL != nil {
			transport.Proxy = func(req *http.Request) (*url.URL, error) {
				if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
					return u, nil
				}
				return sysURL, nil
			}
		} else {
			transport.Proxy = http.ProxyFromEnvironment
		}
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
}

func resolveWindowsSystemProxy() *url.URL {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return nil
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return nil
	}

	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil || strings.TrimSpace(server) == "" {
		return nil
	}

	raw := strings.TrimSpace(server)
	// Handle per-protocol proxy format like "http=127.0.0.1:7890;https=127.0.0.1:7890".
	if strings.Contains(raw, "=") {
		parts := strings.Split(raw, ";")
		var fallback string
		for _, p := range parts {
			kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
			if len(kv) != 2 {
				continue
			}
			if strings.EqualFold(kv[0], "https") {
				raw = kv[1]
				break
			}
			if strings.EqualFold(kv[0], "http") || fallback == "" {
				fallback = kv[1]
			}
		}
		if strings.Contains(raw, "=") && fallback != "" {
			raw = fallback
		}
	}

	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	return parsed
}

// DownloadWithFallback streams the first succeeding URL to destPath, verifying optional SHA256.
func DownloadWithFallback(
	ctx context.Context,
	client *http.Client,
	urls []string,
	destPath string,
	expectedTotal int64,
	expectedSHA256 string,
	onProgress func(downloaded, total, speedBytes int64),
) error {
	if len(urls) == 0 {
		return fmt.Errorf("下载地址列表为空")
	}

	if err := config.EnsureDir(filepath.Dir(destPath)); err != nil {
		return err
	}

	var lastErr error
	for _, rawURL := range urls {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := downloadSingle(ctx, client, rawURL, destPath, expectedTotal, expectedSHA256, onProgress)
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return lastErr
}

func downloadSingle(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	destPath string,
	expectedTotal int64,
	expectedSHA256 string,
	onProgress func(downloaded, total, speedBytes int64),
) error {
	tmpPath := destPath + ".tmp"
	_ = os.Remove(tmpPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	if strings.Contains(strings.ToLower(rawURL), "apachelounge.com") {
		req.Header.Set("Referer", "https://www.apachelounge.com/download/")
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("连接下载源失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("下载源返回 HTTP %d", resp.StatusCode)
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); strings.Contains(ct, "text/html") {
		return fmt.Errorf("下载源返回了网页内容 (%s) 而非软件包，请检查镜像或代理配置", ct)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = expectedTotal
	}

	out, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}

	cleanupTmp := true
	defer func() {
		_ = out.Close()
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	buf := make([]byte, 64*1024)
	var downloaded int64
	lastEmit := time.Now()
	lastBytes := int64(0)

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return fmt.Errorf("写入下载文件失败: %w", writeErr)
			}
			_, _ = hasher.Write(buf[:n])
			downloaded += int64(n)

			now := time.Now()
			elapsed := now.Sub(lastEmit)
			if elapsed >= 200*time.Millisecond && onProgress != nil {
				speed := int64(float64(downloaded-lastBytes) / elapsed.Seconds())
				onProgress(downloaded, total, speed)
				lastEmit = now
				lastBytes = downloaded
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("读取网络流失败: %w", readErr)
		}
	}

	if onProgress != nil {
		onProgress(downloaded, total, 0)
	}

	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}

	if expected := strings.TrimSpace(strings.ToLower(expectedSHA256)); expected != "" {
		actual := hex.EncodeToString(hasher.Sum(nil))
		if actual != expected {
			return fmt.Errorf("SHA256 校验失败: 期望 %s，实际 %s", expected, actual)
		}
	}

	_ = os.Remove(destPath)
	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("重命名下载包失败: %w", err)
	}
	cleanupTmp = false
	return nil
}

// VerifyPEExecutable checks that a downloaded single-file Windows binary starts with the PE 'MZ' header.
func VerifyPEExecutable(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return fmt.Errorf("读取可执行文件头失败: %w", err)
	}
	if magic[0] != 'M' || magic[1] != 'Z' {
		return fmt.Errorf("下载文件不是有效的 Windows 可执行程序（缺少 MZ 文件头）")
	}
	return nil
}
