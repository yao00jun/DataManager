package adapter

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"datamanager/internal/config"
)

// ErrTerminateViaJob signals ProcessManager to immediately clean up via Job Object
// when an engine binary on Windows has no external CLI shutdown hook.
var ErrTerminateViaJob = errors.New("terminate via job object")

// ResolvedInstance holds an instance record along with all runtime-resolved absolute paths.
type ResolvedInstance struct {
	config.ServiceInstance
	ResolvedInstallPath string
	ResolvedDataPath    string
	ResolvedConfigPath  string
	ResolvedLogPath     string
	PidFilePath         string
	ExePath             string
	JavaHome            string
}

// ResolveInstance converts a persisted ServiceInstance into a ResolvedInstance using appPaths.
func ResolveInstance(paths config.AppPaths, inst config.ServiceInstance) ResolvedInstance {
	installDir := config.ResolvePath(paths.AppRoot, inst.InstallPath)
	exePath := ""
	switch inst.Engine {
	case "mysql":
		exePath = filepath.Join(installDir, "bin", "mysqld.exe")
	case "mariadb":
		if fileExists(filepath.Join(installDir, "bin", "mariadbd.exe")) {
			exePath = filepath.Join(installDir, "bin", "mariadbd.exe")
		} else {
			exePath = filepath.Join(installDir, "bin", "mysqld.exe")
		}
	case "postgresql":
		exePath = filepath.Join(installDir, "bin", "postgres.exe")
	case "mongodb":
		if fileExists(filepath.Join(installDir, "bin", "mongod.exe")) {
			exePath = filepath.Join(installDir, "bin", "mongod.exe")
		} else {
			exePath = filepath.Join(installDir, "mongod.exe")
		}
	case "minio":
		if _, foundExe, ok := findMinIOExe(installDir); ok {
			exePath = foundExe
		} else {
			exePath = filepath.Join(installDir, "minio.exe")
		}
	case "redis":
		if _, foundExe, ok := findRedisExe(installDir); ok {
			exePath = foundExe
		} else {
			exePath = filepath.Join(installDir, "redis-server.exe")
		}
	case "nginx":
		exePath = filepath.Join(installDir, "nginx.exe")
	case "apache":
		exePath = filepath.Join(installDir, "bin", "httpd.exe")
	case "tomcat":
		exePath = filepath.Join(installDir, "bin", "catalina.bat")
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
	case "mariadb":
		return &MariaDBAdapter{}, nil
	case "postgresql":
		return &PostgresAdapter{}, nil
	case "mongodb":
		return &MongoDBAdapter{}, nil
	case "minio":
		return &MinIOAdapter{}, nil
	case "redis":
		return &RedisAdapter{}, nil
	case "nginx":
		return &NginxAdapter{}, nil
	case "apache":
		return &ApacheAdapter{}, nil
	case "tomcat":
		return &TomcatAdapter{}, nil
	default:
		return nil, fmt.Errorf("暂不支持的服务引擎: %s", engine)
	}
}
