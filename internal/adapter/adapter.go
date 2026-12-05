package adapter

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"datamanager/internal/config"
)

// ResolvedInstance holds an instance record along with all runtime-resolved absolute paths.
type ResolvedInstance struct {
	config.ServiceInstance
	ResolvedInstallPath string
	ResolvedDataPath    string
	ResolvedConfigPath  string
	ResolvedLogPath     string
	PidFilePath         string
	ExePath             string
}

// ResolveInstance converts a persisted ServiceInstance into a ResolvedInstance using appPaths.
func ResolveInstance(paths config.AppPaths, inst config.ServiceInstance) ResolvedInstance {
	installDir := config.ResolvePath(paths.AppRoot, inst.InstallPath)
	exePath := ""
	switch inst.Engine {
	case "mysql":
		exePath = filepath.Join(installDir, "bin", "mysqld.exe")
	case "redis":
		if _, foundExe, ok := findRedisExe(installDir); ok {
			exePath = foundExe
		} else {
			exePath = filepath.Join(installDir, "redis-server.exe")
		}
	}

	return ResolvedInstance{
		ServiceInstance:     inst,
		ResolvedInstallPath: installDir,
		ResolvedDataPath:    config.ResolvePath(paths.AppRoot, inst.DataPath),
		ResolvedConfigPath:  config.ResolvePath(paths.AppRoot, inst.ConfigPath),
		ResolvedLogPath:     config.ResolvePath(paths.AppRoot, inst.LogPath),
		PidFilePath:         filepath.Join(paths.DataDir, "pids", inst.ID+".pid"),
		ExePath:             exePath,
	}
}

// ServiceAdapter defines lifecycle operations for a portable database or cache engine.
type ServiceAdapter interface {
	Engine() string
	EnsureInitialized(ctx context.Context, inst ResolvedInstance, logFn func(level, msg string)) (changed bool, err error)
	PrepareConfigBeforeStart(inst ResolvedInstance) error
	BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error)
	CheckReady(ctx context.Context, inst ResolvedInstance) error
	GracefulStop(ctx context.Context, inst ResolvedInstance, pid int, logFn func(level, msg string)) error
	StopTimeout() time.Duration
	ConnectionString(inst ResolvedInstance) string
}

// GetAdapter returns the ServiceAdapter matching the given engine name.
func GetAdapter(engine string) (ServiceAdapter, error) {
	switch engine {
	case "mysql":
		return &MySQLAdapter{}, nil
	case "redis":
		return &RedisAdapter{}, nil
	default:
		return nil, fmt.Errorf("暂不支持的服务引擎: %s", engine)
	}
}
