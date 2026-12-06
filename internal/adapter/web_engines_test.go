package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamanager/internal/config"
)

func TestInspectWebServersAndConfigRewrites(t *testing.T) {
	root := t.TempDir()

	// 1. Nginx
	nginxDir := filepath.Join(root, "nginx-1.28.3")
	_ = os.MkdirAll(filepath.Join(nginxDir, "conf"), 0o755)
	_ = os.WriteFile(filepath.Join(nginxDir, "nginx.exe"), []byte("MZ"), 0o644)
	_ = os.WriteFile(filepath.Join(nginxDir, "conf", "nginx.conf"), []byte(defaultNginxConf("127.0.0.1", 8081, filepath.Join(nginxDir, "html"))), 0o644)

	detNginx, err := InspectLocalDirectory(root, nginxDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory nginx: %v", err)
	}
	if detNginx.Engine != "nginx" || detNginx.SuggestedPort != 8081 {
		t.Fatalf("unexpected nginx detection: %+v", detNginx)
	}

	updatedNginx := UpdateNginxMainServerConf(
		"server {\n    listen 80;\n    location / {\n        root html;\n    }\n}\n",
		"127.0.0.1",
		9090,
		`D:\Web Sites\demo\html`,
	)
	if !strings.Contains(updatedNginx, "listen       127.0.0.1:9090;") {
		t.Fatalf("expected updated listen directive, got:\n%s", updatedNginx)
	}
	if !strings.Contains(updatedNginx, `root   "D:/Web Sites/demo/html";`) {
		t.Fatalf("expected forward-slash quoted root, got:\n%s", updatedNginx)
	}

	// 2. Apache HTTP Server (including nested Apache24 folder)
	apacheOuter := filepath.Join(root, "apache-2.4.71")
	apacheDir := filepath.Join(apacheOuter, "Apache24")
	_ = os.MkdirAll(filepath.Join(apacheDir, "bin"), 0o755)
	_ = os.MkdirAll(filepath.Join(apacheDir, "conf"), 0o755)
	_ = os.WriteFile(filepath.Join(apacheDir, "bin", "httpd.exe"), []byte("MZ"), 0o644)
	_ = os.WriteFile(filepath.Join(apacheDir, "conf", "httpd.conf"), []byte("Define SRVROOT \"c:/Apache24\"\nListen 80\nDocumentRoot \"${SRVROOT}/htdocs\"\n<Directory \"${SRVROOT}/htdocs\">\n</Directory>\n"), 0o644)

	detApache, err := InspectLocalDirectory(root, apacheOuter, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory apache: %v", err)
	}
	if detApache.Engine != "apache" || detApache.SuggestedPort != 80 {
		t.Fatalf("unexpected apache detection: %+v", detApache)
	}

	rawConf, _ := os.ReadFile(detApache.SuggestedConfigPath)
	rewrittenApache := UpdateApacheHttpdConf(string(rawConf), apacheDir, filepath.Join(apacheDir, "htdocs"), "127.0.0.1", 8088)
	if !strings.Contains(rewrittenApache, "Define SRVROOT \""+filepath.ToSlash(apacheDir)+"\"") {
		t.Fatalf("expected SRVROOT rewritten, got:\n%s", rewrittenApache)
	}
	if !strings.Contains(rewrittenApache, "Listen 127.0.0.1:8088") {
		t.Fatalf("expected Listen rewritten, got:\n%s", rewrittenApache)
	}

	// 3. Tomcat
	tomcatDir := filepath.Join(root, "apache-tomcat-10.1.62")
	_ = os.MkdirAll(filepath.Join(tomcatDir, "bin"), 0o755)
	_ = os.MkdirAll(filepath.Join(tomcatDir, "conf"), 0o755)
	_ = os.WriteFile(filepath.Join(tomcatDir, "bin", "catalina.bat"), []byte("@echo off"), 0o644)
	_ = os.WriteFile(filepath.Join(tomcatDir, "RELEASE-NOTES"), []byte("Apache Tomcat Version 10.1.62\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tomcatDir, "conf", "server.xml"), []byte(`<?xml version="1.0"?>
<Server port="8005" shutdown="SHUTDOWN">
  <Service name="Catalina">
    <Connector port="8080" protocol="HTTP/1.1" connectionTimeout="20000" redirectPort="8443" />
    <Connector protocol="AJP/1.3" port="8009" redirectPort="8443" />
  </Service>
</Server>`), 0o644)

	detTomcat, err := InspectLocalDirectory(root, tomcatDir, "auto")
	if err != nil {
		t.Fatalf("InspectLocalDirectory tomcat: %v", err)
	}
	if detTomcat.Engine != "tomcat" || detTomcat.Version != "10.1.62" || detTomcat.SuggestedPort != 8080 {
		t.Fatalf("unexpected tomcat detection: %+v", detTomcat)
	}

	rawXML, _ := os.ReadFile(detTomcat.SuggestedConfigPath)
	rewrittenXML := UpdateTomcatServerXML(string(rawXML), 8090, 8105, "127.0.0.1")
	hp, sp := ParseTomcatServerXMLPorts(rewrittenXML)
	if hp != 8090 || sp != 8105 {
		t.Fatalf("expected updated Tomcat ports 8090/8105, got %d/%d", hp, sp)
	}

	// 4. Connection snippet & adapter lookup checks
	for _, eng := range []string{"nginx", "apache", "tomcat"} {
		if _, err := GetAdapter(eng); err != nil {
			t.Fatalf("GetAdapter(%s) failed: %v", eng, err)
		}
		snip := BuildConnectionSnippets(ResolvedInstance{
			ServiceInstance: config.ServiceInstance{Engine: eng, BindAddress: "0.0.0.0", Port: 8080},
		}, FormConfig{}, "")
		if snip.URI != "http://127.0.0.1:8080" || !strings.Contains(snip.Env, "_URL=http://127.0.0.1:8080") {
			t.Fatalf("unexpected snippet for %s: %+v", eng, snip)
		}
	}
}
