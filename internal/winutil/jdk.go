package winutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// JDKInfo describes a detected or user-configured Java Development Kit / JRE installation.
type JDKInfo struct {
	Home    string `json:"home"`
	JavaExe string `json:"javaExe"`
	Version string `json:"version"`
	Source  string `json:"source"` // "configured" | "env" | "path" | "scanned"
}

var releaseVerRegex = regexp.MustCompile(`(?m)^JAVA_VERSION="([^"]+)"`)

// DetectJDKs scans common Windows JDK directories along with configuredJavaHome and JAVA_HOME.
func DetectJDKs(configuredJavaHome string) []JDKInfo {
	seen := make(map[string]bool)
	results := make([]JDKInfo, 0)

	addCandidate := func(homeDir, source string) {
		cleaned := filepath.Clean(strings.TrimSpace(homeDir))
		if cleaned == "" || cleaned == "." {
			return
		}
		key := strings.ToLower(cleaned)
		if seen[key] {
			return
		}
		javaExe := filepath.Join(cleaned, "bin", "java.exe")
		st, err := os.Stat(javaExe)
		if err != nil || st.IsDir() {
			return
		}
		seen[key] = true
		ver := readJDKReleaseVersion(cleaned)
		if ver == "" {
			ver = filepath.Base(cleaned)
		}
		results = append(results, JDKInfo{
			Home:    cleaned,
			JavaExe: javaExe,
			Version: ver,
			Source:  source,
		})
	}

	if strings.TrimSpace(configuredJavaHome) != "" {
		addCandidate(configuredJavaHome, "configured")
	}
	if envHome := strings.TrimSpace(os.Getenv("JAVA_HOME")); envHome != "" {
		addCandidate(envHome, "env")
	}
	if p, err := exec.LookPath("java.exe"); err == nil {
		binDir := filepath.Dir(p)
		if strings.EqualFold(filepath.Base(binDir), "bin") {
			addCandidate(filepath.Dir(binDir), "path")
		}
	}

	var scanParents []string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if base := strings.TrimSpace(os.Getenv(env)); base != "" {
			for _, vendorDir := range []string{"Java", "Eclipse Adoptium", "Microsoft", "Amazon Corretto", "Zulu", "BellSoft", "Semeru"} {
				scanParents = append(scanParents, filepath.Join(base, vendorDir))
			}
		}
	}
	if home := strings.TrimSpace(os.Getenv("USERPROFILE")); home != "" {
		scanParents = append(scanParents, filepath.Join(home, ".jdks"))
		scoopApps := filepath.Join(home, "scoop", "apps")
		if entries, err := os.ReadDir(scoopApps); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() {
					continue
				}
				lower := strings.ToLower(ent.Name())
				if strings.Contains(lower, "jdk") || strings.Contains(lower, "temurin") || strings.Contains(lower, "corretto") || strings.Contains(lower, "zulu") || strings.Contains(lower, "java") {
					addCandidate(filepath.Join(scoopApps, ent.Name(), "current"), "scanned")
				}
			}
		}
	}

	var scannedList []JDKInfo
	for _, parent := range scanParents {
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				candidate := filepath.Join(parent, ent.Name())
				key := strings.ToLower(filepath.Clean(candidate))
				if seen[key] {
					continue
				}
				javaExe := filepath.Join(candidate, "bin", "java.exe")
				if st, sErr := os.Stat(javaExe); sErr == nil && !st.IsDir() {
					seen[key] = true
					ver := readJDKReleaseVersion(candidate)
					if ver == "" {
						ver = ent.Name()
					}
					scannedList = append(scannedList, JDKInfo{
						Home:    filepath.Clean(candidate),
						JavaExe: javaExe,
						Version: ver,
						Source:  "scanned",
					})
				}
			}
		}
	}

	sort.Slice(scannedList, func(i, j int) bool {
		return compareVersionDesc(scannedList[i].Version, scannedList[j].Version)
	})
	results = append(results, scannedList...)
	return results
}

func compareVersionDesc(a, b string) bool {
	pa := parseVersionNumbers(a)
	pb := parseVersionNumbers(b)
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		va, vb := 0, 0
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va != vb {
			return va > vb
		}
	}
	return a > b
}

func parseVersionNumbers(v string) []int {
	re := regexp.MustCompile(`\d+`)
	matches := re.FindAllString(v, 6)
	nums := make([]int, 0, len(matches))
	for _, m := range matches {
		if n, err := strconv.Atoi(m); err == nil {
			nums = append(nums, n)
		}
	}
	return nums
}

// ResolveEffectiveJavaHome picks configuredJavaHome if valid, otherwise the first detected local JDK.
func ResolveEffectiveJavaHome(configuredJavaHome string) (string, error) {
	if trimmed := strings.TrimSpace(configuredJavaHome); trimmed != "" {
		cleaned := filepath.Clean(trimmed)
		if st, err := os.Stat(filepath.Join(cleaned, "bin", "java.exe")); err == nil && !st.IsDir() {
			return cleaned, nil
		}
		return "", fmt.Errorf("已配置的 JDK 目录下未找到 bin\\java.exe: %s", cleaned)
	}

	list := DetectJDKs("")
	if len(list) > 0 {
		return list[0].Home, nil
	}
	return "", fmt.Errorf("未在本机检测到可用的 JDK/JRE（未设置 JAVA_HOME 且常见目录无 bin\\java.exe），请先安装 JDK 或在「设置中心」手动指定 JDK 目录")
}

func readJDKReleaseVersion(jdkHome string) string {
	raw, err := os.ReadFile(filepath.Join(jdkHome, "release"))
	if err != nil {
		return ""
	}
	if m := releaseVerRegex.FindSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}
