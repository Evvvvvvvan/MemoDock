package backend

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed recall-skill.md
var recallSkill string

const skillName = "memodock-recall"
const blockStart = "# >>> memodock-mcp-start >>>"
const blockEnd = "# <<< memodock-mcp-end <<<"

var clientPaths = map[string][2]string{
	"antigravity":      {".gemini/config/mcp_config.json", ".gemini/config"},
	"codex":            {".codex/config.toml", ".codex"},
	"claude_code":      {".claude.json", ".claude"},
	"claude":           {"Claude/claude_desktop_config.json", ".claude"},
	"cursor":           {".cursor/mcp.json", ".cursor"},
	"deepseek_harness": {".dsh/cordis.patch.yml", ".dsh"},
	"workbuddy":        {".workbuddy/mcp.json", ".workbuddy"},
	"zcode":            {".agents/mcp.json", ".agents"},
}

func formatted(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}
func configObject(entry M) M  { return M{"mcpServers": M{"memodock": entry}} }
func httpObject(url string) M { return configObject(M{"type": "http", "url": url}) }
func dshBlock(url, exe, dir string, args ...string) string {
	rows := []string{blockStart, "- insert:", "    - id: memodock", `      name: "@deepseek-ai/dsh-mcp-client"`, "      config:", "        serverName: memodock"}
	if url != "" {
		rows = append(rows, "        transport: streamable-http", "        url: "+jsonText(url))
	} else {
		rows = append(rows, "        transport: stdio", "        command: "+jsonText(exe), "        args:")
		for _, arg := range args {
			rows = append(rows, "          - "+jsonText(arg))
		}
		rows = append(rows, "        env:", "          MEMODOCK_DATA_DIR: "+jsonText(dir))
	}
	return strings.Join(append(rows, blockEnd), "\n")
}

var projectArgs = []string{"--project", ".", "stdio"}

func (s *service) projectConfig() M {
	return configObject(M{"command": s.exe, "args": projectArgs, "env": M{"MEMODOCK_DATA_DIR": s.Dir}})
}

func (s *service) mcpConfig(transport string) M {
	home, err := os.UserHomeDir()
	if err != nil {
		return M{"error": err.Error()}
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return M{"error": err.Error()}
	}
	base := fmt.Sprintf("http://127.0.0.1:%d/mcp", s.port)
	args := []string{"--stdio"}
	env := M{"MEMODOCK_DATA_DIR": s.Dir}
	stdio := configObject(M{"command": s.exe, "args": args, "env": env})
	toml := "[mcp_servers.memodock]\ncommand = " + jsonText(s.exe) + "\nargs = [\"--stdio\"]\n\n[mcp_servers.memodock.env]\nMEMODOCK_DATA_DIR = " + jsonText(s.Dir)
	httpToml := "[mcp_servers.memodock]\nurl = " + jsonText(base+"/codex")
	yaml := dshBlock(base+"/deepseek-harness", "", "")
	clients := M{}
	for id, paths := range clientPaths {
		path := filepath.Join(home, paths[0])
		skill := filepath.Join(home, paths[1], "skills", skillName, "SKILL.md")
		name := platformName(id)
		def := "http"
		if id == "claude" {
			path = filepath.Join(configDir, paths[0])
			name = "Claude Desktop"
			def = "stdio"
		}
		url := base + "/" + strings.ReplaceAll(id, "_", "-")
		format := "json"
		var web, local, scoped any = httpObject(url), stdio, s.projectConfig()
		switch id {
		case "codex":
			web, local, format = httpToml, toml, "toml"
			scoped = strings.Replace(toml, jsonText(args), jsonText(projectArgs), 1)
		case "deepseek_harness":
			web, local, format = yaml, dshBlock("", s.exe, s.Dir, args...), "yaml"
			scoped = dshBlock("", s.exe, s.Dir, projectArgs...)
		}
		cfg := web
		if transport == "project" {
			cfg = scoped
		} else if transport == "stdio" || transport != "http" && def == "stdio" {
			cfg = local
		}
		raw, e := os.ReadFile(path)
		installed := false
		if e == nil {
			_, installed, _ = mergeClient(string(raw), format, nil)
		}
		_, skillErr := os.Stat(skill)
		clients[id] = M{"id": id, "name": name, "configPath": path, "skillPath": skill, "format": format, "exists": e == nil, "installed": installed, "skillInstalled": skillErr == nil, "defaultTransport": def, "httpUrl": url, "httpConfig": web, "stdioConfig": local, "projectConfig": scoped, "config": cfg}
	}
	if transport != "stdio" && transport != "project" {
		transport = "http"
	}
	_, err = os.Stat(s.exe)
	return M{"mcpEntryPath": s.exe, "dataDir": s.Dir, "exists": err == nil, "transport": transport, "httpBaseUrl": base, "command": s.exe, "args": args, "env": env, "runtimeKind": "go", "standardJson": formatted(stdio), "codexToml": toml, "httpStandardJson": formatted(httpObject(base)), "httpCodexToml": httpToml, "dshYaml": yaml, "skillName": skillName, "clients": clients}
}

var tomlRoot = regexp.MustCompile(`^\s*\[\s*mcp_servers\.(memodock|"memodock")(?:\.[^\]]+)?\s*\]\s*(?:#.*)?$`)
var otherTable = regexp.MustCompile(`^\s*\[\[?[^\]\r\n]+\]\]?\s*(?:#.*)?$`)
var dshItem = regexp.MustCompile(`^-\s+id:\s*["']?memodock["']?\s*(?:#.*)?$`)
var emptyRoot = regexp.MustCompile(`^\[\s*\]\s*(?:#.*)?$`)

func mergeClient(raw, format string, next any) (string, bool, error) {
	if format == "json" {
		root := M{}
		if strings.TrimSpace(raw) != "" {
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.UseNumber()
			if !json.Valid([]byte(raw)) || decoder.Decode(&root) != nil || root == nil {
				return "", false, errors.New("现有JSON配置文件格式无效，已中止写入以防覆盖")
			}
		}
		servers := obj(root["mcpServers"])
		if _, ok := root["mcpServers"]; ok && servers == nil {
			return "", false, errors.New("现有mcpServers不是对象，已中止写入")
		}
		_, exists := servers["memodock"]
		if next == nil {
			if !exists {
				return raw, false, nil
			}
			delete(servers, "memodock")
		} else {
			if servers == nil {
				servers = M{}
				root["mcpServers"] = servers
			}
			servers["memodock"] = obj(obj(next)["mcpServers"])["memodock"]
		}
		return formatted(root) + "\n", exists, nil
	}
	var kept []string
	inside, skip, removed, hasEntry := false, false, false, false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trim := strings.TrimSpace(line)
		if format == "toml" {
			if tomlRoot.MatchString(line) {
				skip = true
				removed = true
				continue
			}
			if otherTable.MatchString(line) {
				skip = false
			}
			if skip {
				continue
			}
		} else {
			if trim == blockStart || trim == blockEnd {
				if inside == (trim == blockStart) {
					return "", false, errors.New("DSH配置块标记异常，已停止写入")
				}
				inside = !inside
				removed = true
				continue
			}
			if inside {
				continue
			}
			if dshItem.MatchString(line) {
				removed = true
				skip = true
				continue
			}
			if skip {
				if trim == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(trim, "#") {
					continue
				}
				skip = false
			}
			if next != nil && emptyRoot.MatchString(line) {
				line = strings.TrimSpace(line[strings.Index(line, "]")+1:])
				trim = line
			}
			if trim != "" && !strings.HasPrefix(trim, "#") {
				hasEntry = true
			}
		}
		kept = append(kept, line)
	}
	if inside {
		return "", false, errors.New("DSH配置块缺少结束标记，已停止写入")
	}
	content := strings.TrimRight(strings.Join(kept, "\n"), "\r\n \t")
	if content != "" {
		content += "\n"
	}
	if next != nil {
		if content != "" {
			content += "\n"
		}
		content += str(next) + "\n"
	} else if format == "yaml" && !hasEntry {
		content += "[]\n"
	}
	return content, removed, nil
}

func (s *service) install(body M, remove bool) (M, error) {
	s.installMu.Lock()
	defer s.installMu.Unlock()
	target := strings.ToLower(strings.TrimSpace(str(body["target"])))
	transport := strings.ToLower(strings.TrimSpace(str(body["transport"])))
	if transport != "" && transport != "stdio" && transport != "http" && transport != "project" {
		return nil, errors.New("transport仅支持 http、stdio 或 project")
	}
	clients := obj(s.mcpConfig(transport)["clients"])
	c := obj(clients[target])
	if c == nil {
		return nil, fmt.Errorf("不支持的target %q", target)
	}
	if transport == "" {
		transport = str(c["defaultTransport"])
	}
	path, skill := str(c["configPath"]), str(c["skillPath"])
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	exists := err == nil
	next := c["config"]
	if remove {
		next = nil
	}
	content, removed, err := mergeClient(string(raw), str(c["format"]), next)
	if err != nil {
		return nil, err
	}
	dry := truth(body["dryRun"])
	out := M{"ok": true, "target": target, "targetPath": path, "backupPath": nil, "skillPath": nil, "dryRun": dry, "content": content}
	want := body["installSkill"] != false
	if remove {
		out["removed"] = removed
		out["skillRemoved"] = false
		want = body["removeSkill"] != false
	} else {
		out["transport"] = transport
		out["skillInstalled"] = false
	}
	if want {
		out["skillPath"] = skill
		previous, e := os.ReadFile(skill)
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		fingerprint := hash(string(previous))
		managed := e == nil && (string(previous) == recallSkill || fingerprint == "982fa230487d6daf0f419a6ef19291350dd57723cef30911c1927d427de6ee06" || fingerprint == "306b5ec1620d5fd69c822642d0e07554aa3e2d7144abe696d8e622774d8293ad")
		if !remove && e == nil && !managed {
			return nil, errors.New("同名Skill已有其他内容，请取消同时安装Skill后重试")
		}
		if remove {
			want = managed
			for id, other := range clients {
				if id != target && obj(other)["skillPath"] == skill && truth(obj(other)["installed"]) {
					want = false
				}
			}
		}
	}
	if dry {
		return out, nil
	}
	if !remove || removed {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		if exists {
			if err := writeAtomic(path+".bak", raw); err != nil {
				return nil, err
			}
			out["backupPath"] = path + ".bak"
		}
		if err := writeAtomic(path, []byte(content)); err != nil {
			return nil, err
		}
		if written, e := os.ReadFile(path); e != nil || string(written) != content {
			return nil, errors.New("客户端配置写入校验失败")
		}
	}
	if want {
		if remove {
			if err := os.Remove(skill); err != nil {
				return nil, err
			}
			out["skillRemoved"] = true
		} else {
			if err := os.MkdirAll(filepath.Dir(skill), 0700); err != nil {
				return nil, err
			}
			if err := writeAtomic(skill, []byte(recallSkill)); err != nil {
				return nil, err
			}
			out["skillInstalled"] = true
		}
	}
	return out, nil
}
