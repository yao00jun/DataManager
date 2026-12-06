package adapter

import (
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestValidateDatabaseNameAndProtection(t *testing.T) {
	validNames := []string{"app_db", "user-service", "db$1", "test01"}
	for _, name := range validNames {
		if err := ValidateDatabaseName(name); err != nil {
			t.Fatalf("expected valid db name %q, got error: %v", name, err)
		}
	}

	invalidNames := []string{"", "bad db", "semi;drop", "quote'name", "中文库"}
	for _, name := range invalidNames {
		if err := ValidateDatabaseName(name); err == nil {
			t.Fatalf("expected error for invalid db name %q", name)
		}
	}

	if !IsProtectedSystemDatabase("mysql", "mysql") || !IsProtectedSystemDatabase("mariadb", "information_schema") {
		t.Fatalf("expected mysql/mariadb system databases protected")
	}
	if !IsProtectedSystemDatabase("postgresql", "postgres") || !IsProtectedSystemDatabase("postgresql", "template1") {
		t.Fatalf("expected postgresql system databases protected")
	}
	if IsProtectedSystemDatabase("mysql", "app_db") {
		t.Fatalf("app_db should not be protected")
	}
}

func TestBuildConnectionSnippetsAllEngines(t *testing.T) {
	mysqlSnip := BuildConnectionSnippets(ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			Engine:          "mysql",
			BindAddress:     "0.0.0.0",
			Port:            3306,
			DefaultUser:     "root",
			DefaultPassword: "p@ss#1",
		},
	}, FormConfig{}, "shop_dev")

	if mysqlSnip.Host != "127.0.0.1" {
		t.Fatalf("expected 0.0.0.0 normalized to 127.0.0.1, got %q", mysqlSnip.Host)
	}
	if !strings.Contains(mysqlSnip.URI, "mysql://root:p%40ss%231@127.0.0.1:3306/shop_dev") {
		t.Fatalf("unexpected MySQL URI: %s", mysqlSnip.URI)
	}
	if !strings.Contains(mysqlSnip.JDBC, "jdbc:mysql://127.0.0.1:3306/shop_dev") {
		t.Fatalf("unexpected JDBC: %s", mysqlSnip.JDBC)
	}
	if !strings.Contains(mysqlSnip.Env, "DB_DATABASE=shop_dev") {
		t.Fatalf("unexpected ENV: %s", mysqlSnip.Env)
	}

	pgSnip := BuildConnectionSnippets(ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			Engine:          "postgresql",
			BindAddress:     "127.0.0.1",
			Port:            5432,
			DefaultPassword: "pgsec",
		},
	}, FormConfig{}, "orders")
	if !strings.Contains(pgSnip.URI, "postgresql://postgres:pgsec@127.0.0.1:5432/orders") {
		t.Fatalf("unexpected Postgres URI: %s", pgSnip.URI)
	}

	redisSnip := BuildConnectionSnippets(ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			Engine:      "redis",
			BindAddress: "127.0.0.1",
			Port:        6379,
		},
	}, FormConfig{RequirePass: "rdpass"}, "")
	if !strings.Contains(redisSnip.URI, "redis://:rdpass@127.0.0.1:6379/0") {
		t.Fatalf("unexpected Redis URI: %s", redisSnip.URI)
	}

	minioSnip := BuildConnectionSnippets(ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			Engine:      "minio",
			BindAddress: "127.0.0.1",
			Port:        9000,
		},
	}, FormConfig{ConsolePort: 9001, RootUser: "minioadmin", RootPassword: "secret123"}, "")
	if !strings.Contains(minioSnip.Env, "MINIO_CONSOLE_URL=http://127.0.0.1:9001") {
		t.Fatalf("unexpected MinIO ENV: %s", minioSnip.Env)
	}
}
