package adapter

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"

	"datamanager/internal/config"
	"gopkg.in/ini.v1"
)

// FormConfig exposes common editable settings for supported engines in the Config Drawer.
type FormConfig struct {
	Engine      string `json:"engine"`
	Port        int    `json:"port"`
	BindAddress string `json:"bindAddress"`

	// MySQL / MariaDB fields
	CharacterSetServer   string `json:"characterSetServer"`
	MaxConnections       int    `json:"maxConnections"`
	InnodbBufferPoolSize string `json:"innodbBufferPoolSize"`

	// PostgreSQL fields
	SharedBuffers string `json:"sharedBuffers"`

	// Redis fields
	RequirePass string `json:"requirePass"`
	AppendOnly  bool   `json:"appendOnly"`
	MaxMemory   string `json:"maxMemory"`

	// MinIO fields
	ConsolePort  int    `json:"consolePort"`
	RootUser     string `json:"rootUser"`
	RootPassword string `json:"rootPassword"`

	// Tomcat fields
	ShutdownPort int `json:"shutdownPort"`
}

// ReadFormConfig ensures a config file exists and reads key parameters into FormConfig.
func ReadFormConfig(inst ResolvedInstance) (FormConfig, error) {
	adp, err := GetAdapter(inst.Engine)
	if err != nil {
		return FormConfig{}, err
	}
	if !fileExists(inst.ResolvedConfigPath) {
		if prepErr := adp.PrepareConfigBeforeStart(inst); prepErr != nil {
			return FormConfig{}, prepErr
		}
	}

	form := FormConfig{
		Engine:      inst.Engine,
		Port:        inst.Port,
		BindAddress: inst.BindAddress,
	}
	if form.BindAddress == "" {
		form.BindAddress = "127.0.0.1"
	}

	switch inst.Engine {
	case "mysql", "mariadb":
		cfg, err := ini.LoadSources(ini.LoadOptions{
			AllowBooleanKeys:         true,
			IgnoreInlineComment:      true,
			SpaceBeforeInlineComment: true,
		}, inst.ResolvedConfigPath)
		if err != nil {
			return FormConfig{}, fmt.Errorf("读取 my.ini 失败: %w", err)
		}
		sec := cfg.Section("mysqld")
		if p, pErr := sec.Key("port").Int(); pErr == nil && p > 0 {
			form.Port = p
		}
		if b := strings.TrimSpace(sec.Key("bind-address").String()); b != "" {
			form.BindAddress = b
		}
		form.CharacterSetServer = sec.Key("character-set-server").MustString("utf8mb4")
		form.MaxConnections = sec.Key("max_connections").MustInt(200)
		form.InnodbBufferPoolSize = sec.Key("innodb_buffer_pool_size").MustString("128M")
		return form, nil

	case "postgresql":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return FormConfig{}, fmt.Errorf("读取 postgresql.conf 失败: %w", err)
		}
		form.MaxConnections = 100
		form.SharedBuffers = "128MB"
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			eq := strings.IndexByte(trimmed, '=')
			if eq <= 0 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
			v := strings.Trim(strings.TrimSpace(strings.SplitN(trimmed[eq+1:], "#", 2)[0]), `'"`)
			switch k {
			case "port":
				if p, convErr := strconv.Atoi(v); convErr == nil && p > 0 {
					form.Port = p
				}
			case "listen_addresses":
				form.BindAddress = v
			case "max_connections":
				if mc, convErr := strconv.Atoi(v); convErr == nil && mc > 0 {
					form.MaxConnections = mc
				}
			case "shared_buffers":
				form.SharedBuffers = v
			}
		}
		return form, nil

	case "mongodb":
		p, b, _, _ := parseMongoConfigHints(inst.ResolvedConfigPath)
		if p > 0 {
			form.Port = p
		}
		if b != "" {
			form.BindAddress = b
		}
		return form, nil

	case "minio":
		envMap := readMinIOEnv(inst.ResolvedConfigPath)
		if addr := envMap["MINIO_ADDRESS"]; addr != "" {
			if p := parsePortFromAddr(addr, 0); p > 0 {
				form.Port = p
			}
			if idx := strings.LastIndex(addr, ":"); idx > 0 {
				form.BindAddress = strings.TrimSpace(addr[:idx])
			}
		}
		form.ConsolePort = parsePortFromAddr(envMap["MINIO_CONSOLE_ADDRESS"], 9001)
		form.RootUser = envMap["MINIO_ROOT_USER"]
		if form.RootUser == "" {
			form.RootUser = "minioadmin"
		}
		form.RootPassword = envMap["MINIO_ROOT_PASSWORD"]
		if form.RootPassword == "" {
			form.RootPassword = "minioadmin"
		}
		return form, nil

	case "redis":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return FormConfig{}, fmt.Errorf("读取 Redis 配置文件失败: %w", err)
		}
		form.AppendOnly = false
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			fields := strings.Fields(trimmed)
			if len(fields) < 2 {
				continue
			}
			key := strings.ToLower(fields[0])
			val := strings.Trim(strings.Join(fields[1:], " "), `"'`)
			switch key {
			case "port":
				if p, convErr := strconv.Atoi(val); convErr == nil && p > 0 {
					form.Port = p
				}
			case "bind":
				form.BindAddress = fields[1]
			case "requirepass":
				form.RequirePass = val
			case "appendonly":
				form.AppendOnly = strings.EqualFold(val, "yes")
			case "maxmemory":
				form.MaxMemory = val
			}
		}
		return form, nil

	case "nginx":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return FormConfig{}, fmt.Errorf("读取 nginx.conf 失败: %w", err)
		}
		if p, b := ParseNginxConfHints(string(raw)); p > 0 {
			form.Port = p
			if b != "" {
				form.BindAddress = b
			}
		}
		return form, nil

	case "apache":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return FormConfig{}, fmt.Errorf("读取 httpd.conf 失败: %w", err)
		}
		if p, b := ParseApacheConfHints(string(raw)); p > 0 {
			form.Port = p
			if b != "" {
				form.BindAddress = b
			}
		}
		return form, nil

	case "tomcat":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return FormConfig{}, fmt.Errorf("读取 server.xml 失败: %w", err)
		}
		hp, sp := ParseTomcatServerXMLPorts(string(raw))
		if hp > 0 {
			form.Port = hp
		}
		if sp > 0 {
			form.ShutdownPort = sp
		} else {
			form.ShutdownPort = 8005
		}
		return form, nil

	default:
		return FormConfig{}, fmt.Errorf("不支持的引擎: %s", inst.Engine)
	}
}

// WriteFormConfig updates key directives while preserving other user-defined configuration lines.
func WriteFormConfig(inst ResolvedInstance, form FormConfig) error {
	adp, err := GetAdapter(inst.Engine)
	if err != nil {
		return err
	}
	if !fileExists(inst.ResolvedConfigPath) {
		if prepErr := adp.PrepareConfigBeforeStart(inst); prepErr != nil {
			return prepErr
		}
	}

	if form.Port <= 0 || form.Port > 65535 {
		return fmt.Errorf("端口号必须在 1~65535 之间")
	}
	bindAddr := strings.TrimSpace(form.BindAddress)
	if bindAddr == "" {
		bindAddr = "127.0.0.1"
	}

	switch inst.Engine {
	case "mysql", "mariadb":
		cfg, err := ini.LoadSources(ini.LoadOptions{
			AllowBooleanKeys:         true,
			IgnoreInlineComment:      true,
			SpaceBeforeInlineComment: true,
		}, inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("解析 my.ini 失败: %w", err)
		}
		sec := cfg.Section("mysqld")
		sec.Key("port").SetValue(strconv.Itoa(form.Port))
		sec.Key("bind-address").SetValue(bindAddr)
		if cs := strings.TrimSpace(form.CharacterSetServer); cs != "" {
			sec.Key("character-set-server").SetValue(cs)
		}
		if form.MaxConnections > 0 {
			sec.Key("max_connections").SetValue(strconv.Itoa(form.MaxConnections))
		}
		if bp := strings.TrimSpace(form.InnodbBufferPoolSize); bp != "" {
			sec.Key("innodb_buffer_pool_size").SetValue(bp)
		}
		cfg.Section("client").Key("port").SetValue(strconv.Itoa(form.Port))

		var buf bytes.Buffer
		if _, err := cfg.WriteTo(&buf); err != nil {
			return err
		}
		return config.WriteFileAtomic(inst.ResolvedConfigPath, buf.Bytes(), 0o644)

	case "postgresql":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 postgresql.conf 失败: %w", err)
		}
		updates := map[string]string{
			"port":             strconv.Itoa(form.Port),
			"listen_addresses": quotePGValue(bindAddr),
		}
		if form.MaxConnections > 0 {
			updates["max_connections"] = strconv.Itoa(form.MaxConnections)
		}
		if sb := strings.TrimSpace(form.SharedBuffers); sb != "" {
			updates["shared_buffers"] = sb
		}
		return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(upsertPGConfKeys(string(raw), updates)), 0o644)

	case "mongodb":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 mongod.cfg 失败: %w", err)
		}
		updated := upsertMongoYAML(string(raw), map[string]map[string]string{
			"net": {
				"port":   strconv.Itoa(form.Port),
				"bindIp": bindAddr,
			},
		})
		return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)

	case "minio":
		consolePort := form.ConsolePort
		if consolePort <= 0 || consolePort > 65535 || consolePort == form.Port {
			consolePort = form.Port + 1
		}
		rootUser := strings.TrimSpace(form.RootUser)
		if rootUser == "" {
			rootUser = "minioadmin"
		}
		rootPass := strings.TrimSpace(form.RootPassword)
		if rootPass == "" {
			rootPass = "minioadmin"
		}
		return writeMinIOEnvFile(inst.ResolvedConfigPath, bindAddr, form.Port, consolePort, rootUser, rootPass)

	case "redis":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 Redis 配置文件失败: %w", err)
		}

		aofVal := "no"
		if form.AppendOnly {
			aofVal = "yes"
		}

		updates := map[string]string{
			"port":       strconv.Itoa(form.Port),
			"bind":       bindAddr,
			"appendonly": aofVal,
		}
		pass := strings.TrimSpace(form.RequirePass)
		maxMem := strings.TrimSpace(form.MaxMemory)

		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		seen := make(map[string]bool)
		out := make([]string, 0, len(lines)+4)

		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				out = append(out, line)
				continue
			}
			fields := strings.Fields(trimmed)
			if len(fields) == 0 {
				out = append(out, line)
				continue
			}
			key := strings.ToLower(fields[0])
			if newVal, ok := updates[key]; ok {
				if !seen[key] {
					out = append(out, fmt.Sprintf("%s %s", key, newVal))
					seen[key] = true
				}
				continue
			}
			if key == "requirepass" {
				if pass != "" && !seen["requirepass"] {
					out = append(out, fmt.Sprintf("requirepass %s", pass))
					seen["requirepass"] = true
				}
				continue
			}
			if key == "maxmemory" {
				if maxMem != "" && !seen["maxmemory"] {
					out = append(out, fmt.Sprintf("maxmemory %s", maxMem))
					seen["maxmemory"] = true
				}
				continue
			}
			out = append(out, line)
		}

		for _, k := range []string{"port", "bind", "appendonly"} {
			if !seen[k] {
				out = append(out, fmt.Sprintf("%s %s", k, updates[k]))
			}
		}
		if pass != "" && !seen["requirepass"] {
			out = append(out, fmt.Sprintf("requirepass %s", pass))
		}
		if maxMem != "" && !seen["maxmemory"] {
			out = append(out, fmt.Sprintf("maxmemory %s", maxMem))
		}

		content := strings.Join(out, "\r\n")
		if !strings.HasSuffix(content, "\r\n") {
			content += "\r\n"
		}
		return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(content), 0o644)

	case "nginx":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 nginx.conf 失败: %w", err)
		}
		updated := UpdateNginxMainServerConf(string(raw), bindAddr, form.Port, inst.ResolvedDataPath)
		return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)

	case "apache":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 httpd.conf 失败: %w", err)
		}
		updated := UpdateApacheHttpdConf(string(raw), inst.ResolvedInstallPath, inst.ResolvedDataPath, bindAddr, form.Port)
		return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)

	case "tomcat":
		raw, err := os.ReadFile(inst.ResolvedConfigPath)
		if err != nil {
			return fmt.Errorf("读取 server.xml 失败: %w", err)
		}
		shut := form.ShutdownPort
		if shut <= 0 || shut > 65535 || shut == form.Port {
			shut = 8005
			if shut == form.Port {
				shut = form.Port + 1000
			}
		}
		updated := UpdateTomcatServerXML(string(raw), form.Port, shut, bindAddr)
		return config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(updated), 0o644)

	default:
		return fmt.Errorf("不支持的引擎: %s", inst.Engine)
	}
}

// ReadRawConfig ensures config exists and returns its raw text contents.
func ReadRawConfig(inst ResolvedInstance) (string, error) {
	adp, err := GetAdapter(inst.Engine)
	if err != nil {
		return "", err
	}
	if !fileExists(inst.ResolvedConfigPath) {
		if prepErr := adp.PrepareConfigBeforeStart(inst); prepErr != nil {
			return "", prepErr
		}
	}
	raw, err := os.ReadFile(inst.ResolvedConfigPath)
	if err != nil {
		return "", fmt.Errorf("读取配置文件失败: %w", err)
	}
	return string(raw), nil
}

// SaveRawConfig validates raw config text and writes it atomically, returning detected port/bind hints.
func SaveRawConfig(inst ResolvedInstance, rawContent string) (port int, bindAddr string, err error) {
	if strings.TrimSpace(rawContent) == "" {
		return 0, "", fmt.Errorf("配置文件内容不能为空")
	}

	switch inst.Engine {
	case "mysql", "mariadb":
		cfg, loadErr := ini.LoadSources(ini.LoadOptions{
			AllowBooleanKeys:         true,
			IgnoreInlineComment:      true,
			SpaceBeforeInlineComment: true,
		}, []byte(rawContent))
		if loadErr != nil {
			return 0, "", fmt.Errorf("my.ini 语法错误: %w", loadErr)
		}
		sec := cfg.Section("mysqld")
		port = sec.Key("port").MustInt(inst.Port)
		bindAddr = strings.TrimSpace(sec.Key("bind-address").String())

	case "postgresql":
		port = inst.Port
		for _, line := range strings.Split(strings.ReplaceAll(rawContent, "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if eq := strings.IndexByte(trimmed, '='); eq > 0 {
				k := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
				v := strings.Trim(strings.TrimSpace(strings.SplitN(trimmed[eq+1:], "#", 2)[0]), `'"`)
				if k == "port" {
					if p, convErr := strconv.Atoi(v); convErr == nil && p > 0 && p <= 65535 {
						port = p
					}
				} else if k == "listen_addresses" {
					bindAddr = v
				}
			}
		}

	case "mongodb":
		port = inst.Port
		curSec := ""
		for _, line := range strings.Split(strings.ReplaceAll(rawContent, "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			if indent == 0 && strings.HasSuffix(trimmed, ":") {
				curSec = strings.TrimSuffix(trimmed, ":")
				continue
			}
			if curSec == "net" && indent > 0 {
				parts := strings.SplitN(trimmed, ":", 2)
				if len(parts) == 2 {
					k := strings.TrimSpace(parts[0])
					v := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
					if k == "port" {
						if p, convErr := strconv.Atoi(v); convErr == nil && p > 0 && p <= 65535 {
							port = p
						}
					} else if k == "bindIp" {
						bindAddr = v
					}
				}
			}
		}

	case "minio":
		port = inst.Port
		for _, line := range strings.Split(strings.ReplaceAll(rawContent, "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if eq := strings.IndexByte(trimmed, '='); eq > 0 {
				k := strings.ToUpper(strings.TrimSpace(trimmed[:eq]))
				v := strings.Trim(strings.TrimSpace(trimmed[eq+1:]), `"'`)
				if k == "MINIO_ADDRESS" {
					if p := parsePortFromAddr(v, 0); p > 0 {
						port = p
					}
					if idx := strings.LastIndex(v, ":"); idx > 0 {
						bindAddr = strings.TrimSpace(v[:idx])
					}
				}
			}
		}

	case "redis":
		port = inst.Port
		for _, line := range strings.Split(strings.ReplaceAll(rawContent, "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			fields := strings.Fields(trimmed)
			if len(fields) < 2 {
				continue
			}
			key := strings.ToLower(fields[0])
			if key == "port" {
				if p, convErr := strconv.Atoi(fields[1]); convErr == nil && p > 0 && p <= 65535 {
					port = p
				}
			} else if key == "bind" {
				bindAddr = fields[1]
			}
		}

	case "nginx":
		port, bindAddr = ParseNginxConfHints(rawContent)
		if port <= 0 {
			port = inst.Port
		}

	case "apache":
		port, bindAddr = ParseApacheConfHints(rawContent)
		if port <= 0 {
			port = inst.Port
		}

	case "tomcat":
		port, _ = ParseTomcatServerXMLPorts(rawContent)
		if port <= 0 {
			port = inst.Port
		}
	default:
		return 0, "", fmt.Errorf("不支持的引擎: %s", inst.Engine)
	}

	if err := config.WriteFileAtomic(inst.ResolvedConfigPath, []byte(rawContent), 0o644); err != nil {
		return 0, "", err
	}
	return port, bindAddr, nil
}
