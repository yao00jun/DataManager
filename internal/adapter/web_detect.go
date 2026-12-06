package adapter

import (
	"os"
	"path/filepath"
	"regexp"

	"datamanager/internal/config"
)

var (
	nginxVerRegex  = regexp.MustCompile(`(?i)nginx/([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
	apacheVerRegex = regexp.MustCompile(`(?i)Apache/([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
	tomcatVerRegex = regexp.MustCompile(`(?i)Apache Tomcat Version\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
)

func findNginxExe(dir string) (rootDir, exePath string, ok bool) {
	if fileExists(filepath.Join(dir, "nginx.exe")) {
		return dir, filepath.Join(dir, "nginx.exe"), true
	}
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				sub := filepath.Join(dir, ent.Name())
				if fileExists(filepath.Join(sub, "nginx.exe")) {
					return sub, filepath.Join(sub, "nginx.exe"), true
				}
			}
		}
	}
	return "", "", false
}

func findApacheRoot(dir string) (rootDir, exePath string, ok bool) {
	if fileExists(filepath.Join(dir, "bin", "httpd.exe")) {
		return dir, filepath.Join(dir, "bin", "httpd.exe"), true
	}
	if fileExists(filepath.Join(dir, "Apache24", "bin", "httpd.exe")) {
		sub := filepath.Join(dir, "Apache24")
		return sub, filepath.Join(sub, "bin", "httpd.exe"), true
	}
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				sub := filepath.Join(dir, ent.Name())
				if fileExists(filepath.Join(sub, "bin", "httpd.exe")) {
					return sub, filepath.Join(sub, "bin", "httpd.exe"), true
				}
			}
		}
	}
	return "", "", false
}

func findTomcatRoot(dir string) (rootDir, batPath string, ok bool) {
	isTomcatRoot := func(cand string) bool {
		return fileExists(filepath.Join(cand, "bin", "catalina.bat")) &&
			fileExists(filepath.Join(cand, "conf", "server.xml"))
	}
	if isTomcatRoot(dir) {
		return dir, filepath.Join(dir, "bin", "catalina.bat"), true
	}
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				sub := filepath.Join(dir, ent.Name())
				if isTomcatRoot(sub) {
					return sub, filepath.Join(sub, "bin", "catalina.bat"), true
				}
			}
		}
	}
	return "", "", false
}

func inspectNginx(appRoot, dir string) (DetectedInstall, error) {
	root, exePath, ok := findNginxExe(dir)
	if !ok {
		return DetectedInstall{}, ErrEngineNotFound("未在指定目录及其子目录中找到 nginx.exe")
	}

	version := ""
	if out := probeCommandOutput(exePath, []string{"-v"}); out != "" {
		if m := nginxVerRegex.FindStringSubmatch(out); len(m) > 1 {
			version = m[1]
		}
	}
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := filepath.Join(root, "conf", "nginx.conf")
	port := 8080
	if fileExists(cfgPath) {
		if raw, err := os.ReadFile(cfgPath); err == nil {
			if p, _ := ParseNginxConfHints(string(raw)); p > 0 {
				port = p
			}
		}
	}
	dataPath := filepath.Join(root, "html")
	logPath := filepath.Join(root, "logs", "error.log")

	name := "Nginx"
	if version != "" && version != "unknown" {
		name = "Nginx " + version
	} else {
		name = "Nginx (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "nginx",
		Version:             version,
		InstallDir:          root,
		ExePath:             exePath,
		SuggestedName:       name,
		SuggestedPort:       port,
		SuggestedDataPath:   dataPath,
		SuggestedConfigPath: cfgPath,
		SuggestedLogPath:    logPath,
		Initialized:         true,
		Warnings:            pathVal.Warnings,
	}, nil
}

func inspectApache(appRoot, dir string) (DetectedInstall, error) {
	root, exePath, ok := findApacheRoot(dir)
	if !ok {
		return DetectedInstall{}, ErrEngineNotFound("未在指定目录及其子目录中找到 bin\\httpd.exe")
	}

	version := ""
	if out := probeCommandOutput(exePath, []string{"-v"}); out != "" {
		if m := apacheVerRegex.FindStringSubmatch(out); len(m) > 1 {
			version = m[1]
		}
	}
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := filepath.Join(root, "conf", "httpd.conf")
	port := 8080
	if fileExists(cfgPath) {
		if raw, err := os.ReadFile(cfgPath); err == nil {
			if p, _ := ParseApacheConfHints(string(raw)); p > 0 {
				port = p
			}
		}
	}
	dataPath := filepath.Join(root, "htdocs")
	logPath := filepath.Join(root, "logs", "error.log")

	name := "Apache HTTP"
	if version != "" && version != "unknown" {
		name = "Apache " + version
	} else {
		name = "Apache (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "apache",
		Version:             version,
		InstallDir:          root,
		ExePath:             exePath,
		SuggestedName:       name,
		SuggestedPort:       port,
		SuggestedDataPath:   dataPath,
		SuggestedConfigPath: cfgPath,
		SuggestedLogPath:    logPath,
		Initialized:         true,
		Warnings:            pathVal.Warnings,
	}, nil
}

func inspectTomcat(appRoot, dir string) (DetectedInstall, error) {
	root, batPath, ok := findTomcatRoot(dir)
	if !ok {
		return DetectedInstall{}, ErrEngineNotFound("未在指定目录及其子目录中找到 bin\\catalina.bat 与 conf\\server.xml")
	}

	version := ""
	if rawNotes, err := os.ReadFile(filepath.Join(root, "RELEASE-NOTES")); err == nil {
		if m := tomcatVerRegex.FindStringSubmatch(string(rawNotes)); len(m) > 1 {
			version = m[1]
		}
	}
	if version == "" {
		version = inferVersionFromPath(root)
	}
	if version == "" {
		version = "unknown"
	}

	cfgPath := filepath.Join(root, "conf", "server.xml")
	port := 8080
	if rawXML, err := os.ReadFile(cfgPath); err == nil {
		if hp, _ := ParseTomcatServerXMLPorts(string(rawXML)); hp > 0 {
			port = hp
		}
	}
	dataPath := filepath.Join(root, "webapps")
	logPath := filepath.Join(root, "logs", "catalina.out")

	name := "Tomcat"
	if version != "" && version != "unknown" {
		name = "Tomcat " + version
	} else {
		name = "Tomcat (" + filepath.Base(root) + ")"
	}

	pathVal := config.ValidatePath(appRoot, root)
	return DetectedInstall{
		Engine:              "tomcat",
		Version:             version,
		InstallDir:          root,
		ExePath:             batPath,
		SuggestedName:       name,
		SuggestedPort:       port,
		SuggestedDataPath:   dataPath,
		SuggestedConfigPath: cfgPath,
		SuggestedLogPath:    logPath,
		Initialized:         true,
		Warnings:            pathVal.Warnings,
	}, nil
}

func ErrEngineNotFound(msg string) error {
	return &engineNotFoundError{msg: msg}
}

type engineNotFoundError struct{ msg string }

func (e *engineNotFoundError) Error() string { return e.msg }
