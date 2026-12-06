package winutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildClientLaunchArgs(t *testing.T) {
	args, ok := BuildClientLaunchArgs("dbeaver", "mysql", "127.0.0.1", 3306, "root", "pw", "")
	if !ok || len(args) != 2 || args[0] != "-con" || !strings.Contains(args[1], "driver=mysql8|host=127.0.0.1|port=3306|user=root|password=pw") {
		t.Fatalf("unexpected dbeaver args: %v (ok=%v)", args, ok)
	}

	heidiArgs, ok := BuildClientLaunchArgs("heidisql", "postgresql", "127.0.0.1", 5432, "postgres", "", "")
	if !ok || len(heidiArgs) < 4 || heidiArgs[0] != "-n=3" {
		t.Fatalf("unexpected heidisql args: %v (ok=%v)", heidiArgs, ok)
	}

	compassArgs, ok := BuildClientLaunchArgs("compass", "mongodb", "127.0.0.1", 27017, "", "", "mongodb://127.0.0.1:27017/app")
	if !ok || len(compassArgs) != 1 || compassArgs[0] != "mongodb://127.0.0.1:27017/app" {
		t.Fatalf("unexpected compass args: %v (ok=%v)", compassArgs, ok)
	}

	if _, ok := BuildClientLaunchArgs("navicat", "mysql", "127.0.0.1", 3306, "root", "", ""); ok {
		t.Fatalf("navicat should report usedArgs=false")
	}
}

func TestDetectExternalClientsConfiguredOverride(t *testing.T) {
	tmp := t.TempDir()
	fakeNavicat := filepath.Join(tmp, "navicat.exe")
	if err := os.WriteFile(fakeNavicat, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	list := DetectExternalClients(map[string]string{
		"navicat": fakeNavicat,
	})
	found := false
	for _, item := range list {
		if item.ID == "navicat" {
			found = true
			if !item.Available || item.EffectivePath != fakeNavicat {
				t.Fatalf("expected configured navicat available at %s, got %+v", fakeNavicat, item)
			}
		}
	}
	if !found {
		t.Fatalf("navicat missing from detected list")
	}
}
