package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestMySQLAndRedisFormAndRawConfigRoundTrip(t *testing.T) {
	root := t.TempDir()

	// MySQL round trip
	mysqlDir := filepath.Join(root, "mysql")
	_ = os.MkdirAll(filepath.Join(mysqlDir, "bin"), 0o755)
	mysqlInst := ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			ID:          "m1",
			Engine:      "mysql",
			Port:        3306,
			BindAddress: "127.0.0.1",
		},
		ResolvedInstallPath: mysqlDir,
		ResolvedDataPath:    filepath.Join(mysqlDir, "data"),
		ResolvedConfigPath:  filepath.Join(mysqlDir, "my.ini"),
		ResolvedLogPath:     filepath.Join(mysqlDir, "logs", "error.log"),
		PidFilePath:         filepath.Join(root, "data", "pids", "m1.pid"),
	}

	form, err := ReadFormConfig(mysqlInst)
	if err != nil {
		t.Fatalf("ReadFormConfig mysql failed: %v", err)
	}
	form.Port = 3310
	form.MaxConnections = 500
	form.InnodbBufferPoolSize = "512M"
	if err := WriteFormConfig(mysqlInst, form); err != nil {
		t.Fatalf("WriteFormConfig mysql failed: %v", err)
	}
	form2, err := ReadFormConfig(mysqlInst)
	if err != nil {
		t.Fatal(err)
	}
	if form2.Port != 3310 || form2.MaxConnections != 500 || form2.InnodbBufferPoolSize != "512M" {
		t.Fatalf("unexpected MySQL form after save: %+v", form2)
	}

	// Invalid INI syntax must be rejected by SaveRawConfig.
	if _, _, err := SaveRawConfig(mysqlInst, "[mysqld\nbroken"); err == nil {
		t.Fatal("expected invalid INI syntax error")
	}

	// Redis round trip
	redisDir := filepath.Join(root, "redis")
	_ = os.MkdirAll(redisDir, 0o755)
	redisInst := ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			ID:          "r1",
			Engine:      "redis",
			Port:        6379,
			BindAddress: "127.0.0.1",
		},
		ResolvedInstallPath: redisDir,
		ResolvedDataPath:    filepath.Join(redisDir, "data"),
		ResolvedConfigPath:  filepath.Join(redisDir, "redis.windows.conf"),
		ResolvedLogPath:     filepath.Join(redisDir, "logs", "redis.log"),
	}

	rForm, err := ReadFormConfig(redisInst)
	if err != nil {
		t.Fatalf("ReadFormConfig redis failed: %v", err)
	}
	rForm.Port = 6388
	rForm.RequirePass = "myPass123"
	rForm.AppendOnly = true
	rForm.MaxMemory = "256mb"
	if err := WriteFormConfig(redisInst, rForm); err != nil {
		t.Fatalf("WriteFormConfig redis failed: %v", err)
	}

	rForm2, err := ReadFormConfig(redisInst)
	if err != nil {
		t.Fatal(err)
	}
	if rForm2.Port != 6388 || rForm2.RequirePass != "myPass123" || !rForm2.AppendOnly || rForm2.MaxMemory != "256mb" {
		t.Fatalf("unexpected Redis form after save: %+v", rForm2)
	}

	raw, err := ReadRawConfig(redisInst)
	if err != nil || !strings.Contains(raw, "requirepass myPass123") {
		t.Fatalf("unexpected raw redis config: %v\n%s", err, raw)
	}
}
