package adapter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestInspectLocalDirectoryFourNewEngines(t *testing.T) {
	root := t.TempDir()

	// 1. MariaDB
	mariaDir := filepath.Join(root, "mariadb-11.4.5")
	_ = os.MkdirAll(filepath.Join(mariaDir, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mariaDir, "bin", "mariadbd.exe"), []byte("dummy"), 0o644)
	detMaria, err := InspectLocalDirectory(root, mariaDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory mariadb failed: %v", err)
	}
	if detMaria.Engine != "mariadb" || detMaria.SuggestedPort != 3306 || detMaria.Version != "11.4.5" {
		t.Fatalf("unexpected mariadb detection: %+v", detMaria)
	}

	// 2. PostgreSQL
	pgDir := filepath.Join(root, "postgresql-17.4")
	_ = os.MkdirAll(filepath.Join(pgDir, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(pgDir, "bin", "postgres.exe"), []byte("dummy"), 0o644)
	detPG, err := InspectLocalDirectory(root, pgDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory postgres failed: %v", err)
	}
	if detPG.Engine != "postgresql" || detPG.SuggestedPort != 5432 || detPG.Version != "17.4" {
		t.Fatalf("unexpected postgres detection: %+v", detPG)
	}

	// 3. MongoDB
	mongoDir := filepath.Join(root, "mongodb-8.0.4")
	_ = os.MkdirAll(filepath.Join(mongoDir, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mongoDir, "bin", "mongod.exe"), []byte("dummy"), 0o644)
	detMongo, err := InspectLocalDirectory(root, mongoDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory mongodb failed: %v", err)
	}
	if detMongo.Engine != "mongodb" || detMongo.SuggestedPort != 27017 || detMongo.Version != "8.0.4" {
		t.Fatalf("unexpected mongodb detection: %+v", detMongo)
	}

	// 4. MinIO
	minioDir := filepath.Join(root, "minio-2025.09.07")
	_ = os.MkdirAll(minioDir, 0o755)
	_ = os.WriteFile(filepath.Join(minioDir, "minio.exe"), []byte("dummy"), 0o644)
	detMinIO, err := InspectLocalDirectory(root, minioDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory minio failed: %v", err)
	}
	if detMinIO.Engine != "minio" || detMinIO.SuggestedPort != 9000 {
		t.Fatalf("unexpected minio detection: %+v", detMinIO)
	}
}

func TestPostgresMongoMinioMariaDBConfigAndStartCmd(t *testing.T) {
	root := t.TempDir()
	paths := config.AppPaths{
		AppRoot: root,
		DataDir: filepath.Join(root, "data"),
	}

	// PostgreSQL
	pgDir := filepath.Join(root, "pg")
	_ = os.MkdirAll(filepath.Join(pgDir, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(pgDir, "bin", "postgres.exe"), []byte("dummy"), 0o644)
	pgData := filepath.Join(pgDir, "data")
	_ = os.MkdirAll(pgData, 0o755)
	_ = os.WriteFile(filepath.Join(pgData, "PG_VERSION"), []byte("17"), 0o644)
	_ = os.WriteFile(filepath.Join(pgData, "pg_hba.conf"), []byte("local all all trust\n"), 0o644)

	pgInst := ResolveInstance(paths, config.ServiceInstance{
		ID:          "pg1",
		Engine:      "postgresql",
		InstallPath: pgDir,
		DataPath:    pgData,
		ConfigPath:  filepath.Join(pgDir, "postgresql.conf"),
		LogPath:     filepath.Join(pgDir, "logs", "postgresql.log"),
		Port:        5433,
		BindAddress: "127.0.0.1",
	})
	pgAdp, _ := GetAdapter("postgresql")
	if err := pgAdp.PrepareConfigBeforeStart(pgInst); err != nil {
		t.Fatalf("pg PrepareConfigBeforeStart failed: %v", err)
	}
	pgForm, err := ReadFormConfig(pgInst)
	if err != nil || pgForm.Port != 5433 || pgForm.MaxConnections != 100 {
		t.Fatalf("unexpected pgForm: %+v err=%v", pgForm, err)
	}
	pgForm.MaxConnections = 250
	pgForm.SharedBuffers = "256MB"
	if err := WriteFormConfig(pgInst, pgForm); err != nil {
		t.Fatalf("pg WriteFormConfig failed: %v", err)
	}
	rawPG, _ := os.ReadFile(pgInst.ResolvedConfigPath)
	if !strings.Contains(string(rawPG), "max_connections = 250") || !strings.Contains(string(rawPG), "shared_buffers = 256MB") {
		t.Fatalf("postgresql.conf missing updated settings:\n%s", string(rawPG))
	}

	// MongoDB
	mongoDir := filepath.Join(root, "mongo")
	_ = os.MkdirAll(filepath.Join(mongoDir, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mongoDir, "bin", "mongod.exe"), []byte("dummy"), 0o644)
	mongoInst := ResolveInstance(paths, config.ServiceInstance{
		ID:          "mg1",
		Engine:      "mongodb",
		InstallPath: mongoDir,
		DataPath:    filepath.Join(mongoDir, "data"),
		ConfigPath:  filepath.Join(mongoDir, "mongod.cfg"),
		LogPath:     filepath.Join(mongoDir, "logs", "mongod.log"),
		Port:        27018,
		BindAddress: "127.0.0.1",
	})
	mongoAdp, _ := GetAdapter("mongodb")
	if err := mongoAdp.PrepareConfigBeforeStart(mongoInst); err != nil {
		t.Fatalf("mongo PrepareConfigBeforeStart failed: %v", err)
	}
	rawMongo, _ := os.ReadFile(mongoInst.ResolvedConfigPath)
	if !strings.Contains(string(rawMongo), "port: 27018") || !strings.Contains(string(rawMongo), "dbPath:") {
		t.Fatalf("unexpected mongod.cfg:\n%s", string(rawMongo))
	}

	// MinIO + mock HTTP health check
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/minio/health/live" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	parsedURL, _ := url.Parse(srv.URL)
	srvPort, _ := strconv.Atoi(parsedURL.Port())

	minioDir := filepath.Join(root, "minio")
	_ = os.MkdirAll(minioDir, 0o755)
	_ = os.WriteFile(filepath.Join(minioDir, "minio.exe"), []byte("dummy"), 0o644)
	minioInst := ResolveInstance(paths, config.ServiceInstance{
		ID:          "s3_1",
		Engine:      "minio",
		InstallPath: minioDir,
		DataPath:    filepath.Join(minioDir, "data"),
		ConfigPath:  filepath.Join(minioDir, "minio.env"),
		LogPath:     filepath.Join(minioDir, "logs", "minio.log"),
		Port:        srvPort,
		BindAddress: "127.0.0.1",
	})
	minioAdp, _ := GetAdapter("minio")
	if err := minioAdp.PrepareConfigBeforeStart(minioInst); err != nil {
		t.Fatalf("minio PrepareConfigBeforeStart failed: %v", err)
	}
	if err := minioAdp.CheckReady(context.Background(), minioInst); err != nil {
		t.Fatalf("minio CheckReady failed against mock health server: %v", err)
	}
	minioCmd, err := minioAdp.BuildStartCmd(minioInst)
	if err != nil {
		t.Fatalf("minio BuildStartCmd failed: %v", err)
	}
	hasRootUser := false
	for _, kv := range minioCmd.Env {
		if kv == "MINIO_ROOT_USER=minioadmin" {
			hasRootUser = true
		}
	}
	if !hasRootUser {
		t.Fatal("expected MINIO_ROOT_USER in minioCmd.Env")
	}
	if got := minioAdp.ConnectionString(minioInst); !strings.HasPrefix(got, "http://127.0.0.1:") || strings.Contains(got, "控制台") {
		t.Fatalf("expected clean S3 API endpoint ConnectionString, got %q", got)
	}
	if cURL := MinIOConsoleURL(minioInst); cURL != "http://127.0.0.1:9001" {
		t.Fatalf("expected console URL http://127.0.0.1:9001, got %q", cURL)
	}

	// MariaDB
	mariaAdp, _ := GetAdapter("mariadb")
	if !strings.HasPrefix(mariaAdp.ConnectionString(ResolvedInstance{ServiceInstance: config.ServiceInstance{Port: 3307}}), "mariadb://") {
		t.Fatal("expected mariadb:// connection string")
	}
}
