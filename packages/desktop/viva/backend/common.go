package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type M = map[string]any

func str(v any) string { s, _ := v.(string); return s }
func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case float32:
		return float64(x)
	case json.Number:
		n, _ := x.Float64()
		return n
	case string:
		n, _ := strconv.ParseFloat(x, 64)
		return n
	case bool:
		if x {
			return 1
		}
	}
	return 0
}
func integer(v any) int { return int(num(v)) }
func truth(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return len(x) > 0
	case int, int64, float64, float32:
		return num(v) != 0
	}
	return true
}
func obj(v any) M { x, _ := v.(M); return x }
func array(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []M:
		r := make([]any, len(x))
		for i, s := range x {
			r[i] = s
		}
		return r
	case []string:
		r := make([]any, len(x))
		for i, s := range x {
			r[i] = s
		}
		return r
	case []int:
		r := make([]any, len(x))
		for i, s := range x {
			r[i] = s
		}
		return r
	}
	return nil
}
func maps(v any) []M {
	if a, ok := v.([]M); ok {
		return a
	}
	a := array(v)
	r := make([]M, 0, len(a))
	for _, i := range a {
		if m := obj(i); m != nil {
			r = append(r, m)
		}
	}
	return r
}
func texts(v any) []string {
	if a, ok := v.([]string); ok {
		return a
	}
	a := array(v)
	r := make([]string, 0, len(a))
	for _, i := range a {
		if s, ok := i.(string); ok {
			r = append(r, s)
		}
	}
	return r
}
func now() string            { return iso(time.Now()) }
func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
func hash(s string) string   { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimSuffix(b.String(), "\n")
}
func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".memodock-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	end := f.Close()
	if err != nil {
		return err
	}
	if end != nil {
		return end
	}
	return os.Rename(f.Name(), path)
}
func platformName(id string) string {
	if p := platforms[id]; p != nil {
		return str(p["name"])
	}
	return id
}

var configMu sync.Mutex

func supportsExtraSourceDirs(agent string) bool {
	return agent == "claude_code" || agent == "antigravity"
}

func mergeConfig(cfg, patch M) M {
	enabled := obj(cfg["enabledAgents"])
	for k, v := range obj(patch["enabledAgents"]) {
		enabled[k] = v
	}
	for k, v := range patch {
		if k == "extraSourceDirs" {
			current := obj(cfg[k])
			for agent, dirs := range obj(v) {
				current[agent] = cleanSourceDirs(dirs)
			}
			cfg[k] = current
		} else if k != "enabledAgents" {
			cfg[k] = v
		}
	}
	return cfg
}

func cleanSourceDirs(v any) []string {
	var values []any
	switch x := v.(type) {
	case []any:
		values = x
	case []string:
		values = make([]any, len(x))
		for i := range x {
			values[i] = x[i]
		}
	default:
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if dir, ok := value.(string); ok {
			dir = filepath.Clean(dir)
			if !seen[dir] {
				seen[dir] = true
				out = append(out, dir)
			}
		}
	}
	return out
}
func (s *Store) Config() M {
	cfg, _ := s.readConfig()
	return cfg
}

func (s *Store) readConfig() (M, error) {
	enabled := M{}
	for k, p := range platforms {
		if p["category"] == "agent" {
			enabled[k] = true
		}
	}
	cfg := M{"port": 43127, "autoSyncAgents": true, "syncIntervalSec": 60, "requirePairingToken": false, "enabledAgents": enabled, "extraSourceDirs": M{}, "theme": "system"}
	var patch M
	data, err := os.ReadFile(filepath.Join(s.Dir, "config.json"))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err == nil && json.Unmarshal(data, &patch) == nil && patch != nil && validateConfigForStore(patch, false, s.Dir) == nil {
		return mergeConfig(cfg, patch), nil
	}
	// 配置异常时不放开配对或采集权限，保留原文件供用户修复。
	cfg["autoSyncAgents"] = false
	cfg["requirePairingToken"] = true
	for k := range enabled {
		enabled[k] = false
	}
	return cfg, errors.New("无法读取config.json，已暂停同步并启用严格配对。请检查数据目录中的配置文件。")
}
func (s *Store) SaveConfig(patch M) (M, error) {
	configMu.Lock()
	defer configMu.Unlock()
	cfg, err := s.readConfig()
	if err != nil {
		return nil, err
	}
	if err := validateConfigForStore(patch, true, s.Dir); err != nil {
		return nil, err
	}
	cfg = mergeConfig(cfg, patch)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return cfg, writeAtomic(filepath.Join(s.Dir, "config.json"), data)
}

var platforms = map[string]M{
	"chatgpt":          {"id": "chatgpt", "name": "ChatGPT", "category": "web", "color": "#10a37f", "homeUrl": "https://chatgpt.com"},
	"claude":           {"id": "claude", "name": "Claude", "category": "web", "color": "#d97757", "homeUrl": "https://claude.ai"},
	"gemini":           {"id": "gemini", "name": "Gemini", "category": "web", "color": "#4285f4", "homeUrl": "https://gemini.google.com"},
	"deepseek":         {"id": "deepseek", "name": "DeepSeek", "category": "web", "color": "#4d6bfe", "homeUrl": "https://chat.deepseek.com"},
	"kimi":             {"id": "kimi", "name": "Kimi", "category": "web", "color": "#1d1d1f", "homeUrl": "https://www.kimi.com"},
	"doubao":           {"id": "doubao", "name": "豆包", "category": "web", "color": "#3b82f6", "homeUrl": "https://www.doubao.com"},
	"qwen":             {"id": "qwen", "name": "通义千问", "category": "web", "color": "#615ced", "homeUrl": "https://chat.qwen.ai"},
	"yuanbao":          {"id": "yuanbao", "name": "腾讯元宝", "category": "web", "color": "#07c160", "homeUrl": "https://yuanbao.tencent.com"},
	"grok":             {"id": "grok", "name": "Grok", "category": "web", "color": "#111827", "homeUrl": "https://grok.com"},
	"perplexity":       {"id": "perplexity", "name": "Perplexity", "category": "web", "color": "#20808d", "homeUrl": "https://www.perplexity.ai"},
	"aistudio":         {"id": "aistudio", "name": "Google AI Studio", "category": "web", "color": "#1a73e8", "homeUrl": "https://aistudio.google.com"},
	"poe":              {"id": "poe", "name": "Poe", "category": "web", "color": "#5b21b6", "homeUrl": "https://poe.com"},
	"coze":             {"id": "coze", "name": "扣子Coze", "category": "web", "color": "#4f46e5", "homeUrl": "https://www.coze.cn"},
	"chatglm":          {"id": "chatglm", "name": "智谱清言", "category": "web", "color": "#2563eb", "homeUrl": "https://chatglm.cn"},
	"google_ai_mode":   {"id": "google_ai_mode", "name": "Google AI Mode", "category": "web", "color": "#4285f4", "homeUrl": "https://www.google.com/search?udm=50"},
	"antigravity":      {"id": "antigravity", "name": "Antigravity", "category": "agent", "color": "#6366f1"},
	"codex":            {"id": "codex", "name": "Codex", "category": "agent", "color": "#0ea5e9"},
	"claude_code":      {"id": "claude_code", "name": "Claude Code", "category": "agent", "color": "#ea580c"},
	"gemini_cli":       {"id": "gemini_cli", "name": "Gemini CLI", "category": "agent", "color": "#2563eb"},
	"cursor":           {"id": "cursor", "name": "Cursor", "category": "agent", "color": "#18181b"},
	"opencode":         {"id": "opencode", "name": "OpenCode", "category": "agent", "color": "#0f766e"},
	"deepseek_harness": {"id": "deepseek_harness", "name": "DeepSeek Harness", "category": "agent", "color": "#3b82f6"},
	"workbuddy":        {"id": "workbuddy", "name": "WorkBuddy", "category": "agent", "color": "#8b5cf6"},
	"zcode":            {"id": "zcode", "name": "ZCode", "category": "agent", "color": "#14b8a6"},
	"qwen_work":        {"id": "qwen_work", "name": "千问办公", "category": "agent", "color": "#615ced"},
	"hermes":           {"id": "hermes", "name": "Hermes", "category": "agent", "color": "#45464b"},
	"pi":               {"id": "pi", "name": "Pi CLI", "category": "agent", "color": "#202124"},
	"omp":              {"id": "omp", "name": "oh-my-pi", "category": "agent", "color": "#9362f4"},
	"trae_cn":          {"id": "trae_cn", "name": "Trae CN", "category": "agent", "color": "#119657"},
	"grok_bot":         {"id": "grok_bot", "name": "Grok Bot", "category": "agent", "color": "#48738d"},
	"custom":           {"id": "custom", "name": "其他导入", "category": "other", "color": "#64748b"},
}
