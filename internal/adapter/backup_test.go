package adapter

import (
	"bufio"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestBackupRedisRDBAgainstMockServer(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "redis", "data")
	_ = os.MkdirAll(dataDir, 0o755)
	rdbPath := filepath.Join(dataDir, "dump.rdb")
	if err := os.WriteFile(rdbPath, []byte("REDIS0011mockdata"), 0o644); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		lastSaveCalls := 0
		for {
			line, readErr := r.ReadString('\n')
			if readErr != nil {
				return
			}
			// RESP array header *N
			if strings.HasPrefix(line, "*") {
				var cmd strings.Builder
				_, _ = r.ReadString('\n') // $len
				arg, _ := r.ReadString('\n')
				cmd.WriteString(strings.ToUpper(strings.TrimSpace(arg)))
				switch cmd.String() {
				case "LASTSAVE":
					lastSaveCalls++
					if lastSaveCalls == 1 {
						_, _ = conn.Write([]byte(":100\r\n"))
					} else {
						_, _ = conn.Write([]byte(":101\r\n"))
					}
				case "BGSAVE":
					_, _ = conn.Write([]byte("+Background saving started\r\n"))
				}
			}
		}
	}()

	inst := ResolvedInstance{
		ServiceInstance: config.ServiceInstance{
			ID:     "r1",
			Engine: "redis",
			Port:   ln.Addr().(*net.TCPAddr).Port,
		},
		ResolvedDataPath:   dataDir,
		ResolvedConfigPath: filepath.Join(root, "redis", "redis.conf"),
	}

	outRDB := filepath.Join(root, "backups", "redis_snap.rdb")
	size, err := BackupRedisRDB(context.Background(), inst, outRDB)
	if err != nil {
		t.Fatalf("BackupRedisRDB failed: %v", err)
	}
	if size == 0 {
		t.Fatal("expected non-zero RDB backup size")
	}
	got, err := os.ReadFile(outRDB)
	if err != nil || string(got) != "REDIS0011mockdata" {
		t.Fatalf("unexpected RDB backup content: %v %q", err, string(got))
	}
}
