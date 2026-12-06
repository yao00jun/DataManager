package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/adapter"
	"datamanager/internal/catalog"
	"datamanager/internal/config"
)

func TestWebCatalogEntriesAndDefaultDataDirs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "assets", "catalog.default.json"))
	if err != nil {
		t.Fatalf("read catalog.default.json: %v", err)
	}
	var items []catalog.Item
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("parse catalog.default.json: %v", err)
	}

	wantIDs := map[string]bool{
		"nginx-1.28.3-win64":    false,
		"nginx-1.26.3-win64":    false,
		"apache-2.4.71-win64":   false,
		"tomcat-10.1.62-winx64": false,
		"tomcat-9.0.124-winx64": false,
	}
	for _, it := range items {
		if _, ok := wantIDs[it.ID]; ok {
			wantIDs[it.ID] = true
			if it.SizeBytes <= 0 || len(it.URLs) == 0 {
				t.Fatalf("invalid catalog entry %s: size=%d urls=%v", it.ID, it.SizeBytes, it.URLs)
			}
		}
	}
	for id, seen := range wantIDs {
		if !seen {
			t.Fatalf("missing web catalog entry %s", id)
		}
	}

	base := `E:\DataManager\services\demo`
	if got := defaultDataDirForEngine("nginx", base); got != filepath.Join(base, "html") {
		t.Fatalf("nginx data dir = %s", got)
	}
	if got := defaultDataDirForEngine("apache", base); got != filepath.Join(base, "htdocs") {
		t.Fatalf("apache data dir = %s", got)
	}
	if got := defaultDataDirForEngine("tomcat", base); got != filepath.Join(base, "webapps") {
		t.Fatalf("tomcat data dir = %s", got)
	}
	if got := defaultDataDirForEngine("mysql", base); got != filepath.Join(base, "data") {
		t.Fatalf("mysql data dir = %s", got)
	}
}

func TestWebToolDirsAndClientCLIGuidance(t *testing.T) {
	tmpRoot := t.TempDir()
	paths := config.AppPaths{AppRoot: tmpRoot}

	nginxRoot := filepath.Join(tmpRoot, "services", "nginx-1.28.3")
	apacheBin := filepath.Join(tmpRoot, "services", "apache-2.4.71", "bin")
	tomcatBin := filepath.Join(tmpRoot, "services", "tomcat-10.1.62", "bin")
	if err := os.MkdirAll(nginxRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nginxRoot, "nginx.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(apacheBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tomcatBin, 0o755); err != nil {
		t.Fatal(err)
	}

	if got, err := resolveInstanceToolDir(paths, config.ServiceInstance{
		Engine:      "nginx",
		InstallPath: `services\nginx-1.28.3`,
	}); err != nil || got != nginxRoot {
		t.Fatalf("nginx tool dir = %q err=%v", got, err)
	}
	if got, err := resolveInstanceToolDir(paths, config.ServiceInstance{
		Engine:      "apache",
		InstallPath: `services\apache-2.4.71`,
	}); err != nil || got != apacheBin {
		t.Fatalf("apache tool dir = %q err=%v", got, err)
	}
	if got, err := resolveInstanceToolDir(paths, config.ServiceInstance{
		Engine:      "tomcat",
		InstallPath: `services\tomcat-10.1.62`,
	}); err != nil || got != tomcatBin {
		t.Fatalf("tomcat tool dir = %q err=%v", got, err)
	}

	for _, engine := range []string{"nginx", "apache", "tomcat"} {
		_, _, err := resolveClientCLIArgs(config.ServiceInstance{Engine: engine}, adapter.ResolvedInstance{})
		if err == nil || !strings.Contains(err.Error(), "打开访问") {
			t.Fatalf("expected helpful CLI guidance for %s, got %v", engine, err)
		}
	}
}

func TestTomcatCloneOffsetsShutdownPortAndPreservesWebapps(t *testing.T) {
	tmpRoot := t.TempDir()
	dataDir := filepath.Join(tmpRoot, "data")
	paths := config.AppPaths{
		AppRoot:            tmpRoot,
		DataDir:            dataDir,
		DownloadsDir:       filepath.Join(dataDir, "downloads"),
		DefaultServicesDir: filepath.Join(tmpRoot, "services"),
	}

	srcDir := filepath.Join(paths.DefaultServicesDir, "tomcat-10.1.62")
	for _, sub := range []string{"bin", "conf", "webapps", "logs"} {
		if err := os.MkdirAll(filepath.Join(srcDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(srcDir, "bin", "catalina.bat"), []byte("@echo off\r\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "webapps", "index.html"), []byte("<h1>hello</h1>"), 0o644)
	serverXML := `<?xml version="1.0" encoding="UTF-8"?>
<Server port="8005" shutdown="SHUTDOWN">
  <Service name="Catalina">
    <Connector port="8080" protocol="HTTP/1.1" connectionTimeout="20000" redirectPort="8443" />
  </Service>
</Server>`
	_ = os.WriteFile(filepath.Join(srcDir, "conf", "server.xml"), []byte(serverXML), 0o644)

	instStore, err := config.NewInstancesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	settingsStore, err := config.NewSettingsStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	srcInst, err := instStore.Add(config.ServiceInstance{
		ID:          "inst_tc1",
		Name:        "Tomcat 10.1",
		Engine:      "tomcat",
		Version:     "10.1.62",
		Source:      "imported",
		InstallPath: `services\tomcat-10.1.62`,
		DataPath:    `services\tomcat-10.1.62\webapps`,
		ConfigPath:  `services\tomcat-10.1.62\conf\server.xml`,
		LogPath:     `services\tomcat-10.1.62\logs\catalina.out`,
		Port:        8080,
		BindAddress: "127.0.0.1",
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := NewInstanceService(paths, instStore, settingsStore, nil, nil)
	clonedView, err := svc.CloneInstance(CloneInstanceRequest{
		SourceInstanceID: srcInst.ID,
		NewName:          "Tomcat 副本",
		WithData:         true,
	})
	if err != nil {
		t.Fatalf("CloneInstance failed: %v", err)
	}
	if clonedView.Port == 8080 {
		t.Fatalf("expected cloned port != 8080")
	}
	if filepath.Base(clonedView.ResolvedDataPath) != "webapps" {
		t.Fatalf("expected cloned DataPath to stay webapps, got %s", clonedView.ResolvedDataPath)
	}

	clonedInst, ok := instStore.GetByID(clonedView.ID)
	if !ok {
		t.Fatalf("cloned instance missing from store")
	}
	form, err := adapter.ReadFormConfig(adapter.ResolveInstance(paths, clonedInst))
	if err != nil {
		t.Fatalf("ReadFormConfig(cloned): %v", err)
	}
	if form.Port != clonedView.Port {
		t.Fatalf("cloned server.xml port %d != view port %d", form.Port, clonedView.Port)
	}
	if form.ShutdownPort == 8005 || form.ShutdownPort <= 0 {
		t.Fatalf("expected cloned ShutdownPort != 8005, got %d", form.ShutdownPort)
	}
}
