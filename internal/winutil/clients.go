package winutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ExternalClientInfo describes an external desktop database/cache GUI tool detected or configured on Windows.
type ExternalClientInfo struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Category        string   `json:"category"` // "sql" | "redis" | "mongo"
	Engines         []string `json:"engines"`
	DetectedPath    string   `json:"detectedPath"`
	ConfiguredPath  string   `json:"configuredPath"`
	EffectivePath   string   `json:"effectivePath"`
	Available       bool     `json:"available"`
	SupportsConnArg bool     `json:"supportsConnArg"`
}

type clientSpec struct {
	id              string
	name            string
	category        string
	engines         []string
	exeNames        []string
	subDirs         []string
	supportsConnArg bool
}

var knownClients = []clientSpec{
	{
		id:              "dbeaver",
		name:            "DBeaver",
		category:        "sql",
		engines:         []string{"mysql", "mariadb", "postgresql", "mongodb"},
		exeNames:        []string{"dbeaver.exe"},
		subDirs:         []string{"DBeaver", "dbeaver"},
		supportsConnArg: true,
	},
	{
		id:              "heidisql",
		name:            "HeidiSQL",
		category:        "sql",
		engines:         []string{"mysql", "mariadb", "postgresql"},
		exeNames:        []string{"heidisql.exe"},
		subDirs:         []string{"HeidiSQL"},
		supportsConnArg: true,
	},
	{
		id:       "navicat",
		name:     "Navicat Premium / MySQL",
		category: "sql",
		engines:  []string{"mysql", "mariadb", "postgresql", "mongodb", "redis"},
		exeNames: []string{"navicat.exe"},
		subDirs:  []string{"PremiumSoft\\Navicat Premium 17", "PremiumSoft\\Navicat Premium 16", "PremiumSoft\\Navicat Premium 15", "PremiumSoft\\Navicat for MySQL"},
	},
	{
		id:       "datagrip",
		name:     "JetBrains DataGrip",
		category: "sql",
		engines:  []string{"mysql", "mariadb", "postgresql", "mongodb", "redis"},
		exeNames: []string{"datagrip64.exe", "datagrip.exe"},
		subDirs:  []string{"JetBrains\\DataGrip", "JetBrains\\Toolbox\\apps\\datagrip\\bin"},
	},
	{
		id:       "redisinsight",
		name:     "Redis Insight",
		category: "redis",
		engines:  []string{"redis"},
		exeNames: []string{"Redis Insight.exe", "RedisInsight.exe"},
		subDirs:  []string{"Redis Insight", "RedisInsight"},
	},
	{
		id:       "ardm",
		name:     "Another Redis Desktop Manager",
		category: "redis",
		engines:  []string{"redis"},
		exeNames: []string{"Another Redis Desktop Manager.exe"},
		subDirs:  []string{"Another Redis Desktop Manager"},
	},
	{
		id:              "compass",
		name:            "MongoDB Compass",
		category:        "mongo",
		engines:         []string{"mongodb"},
		exeNames:        []string{"MongoDBCompass.exe"},
		subDirs:         []string{"MongoDBCompass"},
		supportsConnArg: true,
	},
}

// DetectExternalClients scans common Windows installation paths and merges configured custom paths.
func DetectExternalClients(configured map[string]string) []ExternalClientInfo {
	roots := collectSearchRoots()
	out := make([]ExternalClientInfo, 0, len(knownClients))

	for _, spec := range knownClients {
		detected := findClientExe(spec, roots)
		cfgPath := ""
		if configured != nil {
			cfgPath = strings.TrimSpace(configured[spec.id])
		}
		effective := cfgPath
		if effective == "" {
			effective = detected
		}
		avail := false
		if effective != "" {
			if st, err := os.Stat(effective); err == nil && !st.IsDir() {
				avail = true
			}
		}

		out = append(out, ExternalClientInfo{
			ID:              spec.id,
			Name:            spec.name,
			Category:        spec.category,
			Engines:         append([]string(nil), spec.engines...),
			DetectedPath:    detected,
			ConfiguredPath:  cfgPath,
			EffectivePath:   effective,
			Available:       avail,
			SupportsConnArg: spec.supportsConnArg,
		})
	}
	return out
}

// BuildClientLaunchArgs returns CLI arguments for clients supporting direct connection launch.
func BuildClientLaunchArgs(
	clientID string,
	engine string,
	host string,
	port int,
	user string,
	password string,
	uri string,
) (args []string, usedArgs bool) {
	switch clientID {
	case "dbeaver":
		if strings.ContainsAny(host+user+password, "|\r\n") {
			return nil, false
		}
		driver := engine
		if engine == "mysql" {
			driver = "mysql8"
		}
		parts := []string{
			fmt.Sprintf("driver=%s", driver),
			fmt.Sprintf("host=%s", host),
			fmt.Sprintf("port=%d", port),
		}
		if user != "" {
			parts = append(parts, "user="+user)
		}
		if password != "" {
			parts = append(parts, "password="+password)
		}
		parts = append(parts, "openConsole=true")
		return []string{"-con", strings.Join(parts, "|")}, true

	case "heidisql":
		if engine != "mysql" && engine != "mariadb" && engine != "postgresql" {
			return nil, false
		}
		netType := "0"
		if engine == "postgresql" {
			netType = "3"
		}
		args := []string{
			"-n=" + netType,
			"-h=" + host,
			fmt.Sprintf("-P=%d", port),
		}
		if user != "" {
			args = append(args, "-u="+user)
		}
		if password != "" {
			args = append(args, "-p="+password)
		}
		return args, true

	case "compass":
		if engine == "mongodb" && uri != "" {
			return []string{uri}, true
		}
		return nil, false

	default:
		return nil, false
	}
}

// LaunchExternalClient starts the GUI client process detached from DataManager.
func LaunchExternalClient(exePath string, args []string) error {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return fmt.Errorf("未设置客户端可执行文件路径")
	}
	cleaned := filepath.Clean(trimmed)
	st, err := os.Stat(cleaned)
	if err != nil {
		return fmt.Errorf("客户端程序不存在 (%s): %w", cleaned, err)
	}
	if st.IsDir() {
		return fmt.Errorf("客户端路径是目录而非可执行程序: %s", cleaned)
	}
	cmd := exec.Command(cleaned, args...)
	cmd.Dir = filepath.Dir(cleaned)
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func collectSearchRoots() []string {
	var roots []string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if val := strings.TrimSpace(os.Getenv(env)); val != "" {
			roots = append(roots, val)
			roots = append(roots, filepath.Join(val, "Programs"))
		}
	}
	if home := strings.TrimSpace(os.Getenv("USERPROFILE")); home != "" {
		roots = append(roots, filepath.Join(home, "scoop", "apps"))
	}
	return roots
}

func findClientExe(spec clientSpec, roots []string) string {
	for _, exe := range spec.exeNames {
		if p, err := exec.LookPath(exe); err == nil {
			return p
		}
	}
	for _, root := range roots {
		for _, sub := range spec.subDirs {
			for _, exe := range spec.exeNames {
				candidate := filepath.Join(root, sub, exe)
				if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
					return candidate
				}
				// Also check scoop current/bin layout
				scoopCur := filepath.Join(root, sub, "current", exe)
				if st, err := os.Stat(scoopCur); err == nil && !st.IsDir() {
					return scoopCur
				}
			}
		}
	}
	return ""
}
