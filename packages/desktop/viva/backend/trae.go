package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"memodock/desktop/internal/filelock"
)

const TraeHookFlag = "--memodock-trae-hook"

var errTraeHooks = errors.New("无法安全更新 Trae CN 的 hooks.json，原配置已保留")
var traeEvents = []string{"UserPromptSubmit", "Stop"}

func traePaths() (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	dir := filepath.Join(home, ".trae-cn")
	return filepath.Join(dir, "hooks.json"), filepath.Join(dir, "memodock"), nil
}

func traeCommand(exe string) string {
	if runtime.GOOS == "windows" {
		return "& '" + strings.ReplaceAll(exe, "'", "''") + "' " + TraeHookFlag
	}
	return "'" + strings.ReplaceAll(exe, "'", "'\\''") + "' " + TraeHookFlag
}

// 只管理本程序的两个独立命令组。其他工具的命令、筛选和未知配置原样保留。
func traeHookConfig(exe string, enable *bool) (bool, error) {
	configMu.Lock()
	defer configMu.Unlock()
	path, dir, err := traePaths()
	if err != nil {
		return false, err
	}
	if dir, e := os.Lstat(filepath.Dir(path)); e == nil && !dir.IsDir() || e != nil && !os.IsNotExist(e) {
		return false, errTraeHooks
	}
	config, raw, err := readTraeConfig(path)
	if err != nil {
		return false, err
	}
	if version, ok := config["version"]; ok && version != json.Number("1") {
		return false, errTraeHooks
	}
	if _, ok := config["hooks"]; !ok {
		config["hooks"] = M{}
	}
	hooks := obj(config["hooks"])
	if hooks == nil {
		return false, errTraeHooks
	}
	cmd := traeCommand(exe)
	active := 0
	changed := false
	for _, event := range traeEvents {
		groups := array(hooks[event])
		if _, ok := hooks[event]; ok && groups == nil {
			return false, errTraeHooks
		}
		retained := []any{}
		found := false
		for _, item := range groups {
			group := obj(item)
			handlers := array(group["hooks"])
			if len(handlers) == 1 && obj(handlers[0])["type"] == "command" && obj(handlers[0])["command"] == cmd {
				if !found {
					active++
				}
				if enable != nil && (!*enable || found) {
					changed = true
					found = true
					continue
				}
				found = true
			}
			retained = append(retained, item)
		}
		if enable != nil && *enable && !found {
			retained = append(retained, M{"hooks": []M{{"type": "command", "command": cmd, "timeout": 10}}})
			changed = true
		}
		if len(retained) > 0 {
			hooks[event] = retained
		} else if found {
			delete(hooks, event)
		}
	}
	// 首次启用时由桌面端准备目录，沙箱中的命令只需要该目录本身的写权限。
	if enable != nil && *enable {
		if err := ensureTraeDirectory(dir); err != nil {
			return false, err
		}
	}
	if enable == nil || !changed {
		return active == len(traeEvents), nil
	}
	if _, ok := config["version"]; !ok {
		config["version"] = 1
	}
	if err := saveTraeConfig(path, config, raw); err != nil {
		return false, err
	}
	return *enable, nil
}

func readTraeConfig(path string) (M, []byte, error) {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return M{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 2<<20 {
		return nil, nil, errTraeHooks
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	// Windows 编辑器可能保留 UTF-8 签名，备份和并发检查仍使用原始字节。
	body := bytes.TrimPrefix(raw, []byte("\ufeff"))
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var config M
	if !utf8.Valid(body) || !json.Valid(body) || decoder.Decode(&config) != nil || config == nil {
		return nil, nil, errTraeHooks
	}
	return config, raw, nil
}

func saveTraeConfig(path string, config M, raw []byte) error {
	next, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if raw == nil || bytes.HasSuffix(raw, []byte("\n")) {
		next = append(next, '\n')
	}
	if bytes.Contains(raw, []byte("\r\n")) {
		next = bytes.ReplaceAll(next, []byte("\n"), []byte("\r\n"))
	}
	if len(next) > 2<<20 {
		return errTraeHooks
	}
	if raw == nil {
		return publishSession(path, next)
	}
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() {
		return errTraeHooks
	}
	backup := path + ".memodock-" + hash(string(raw))[:12] + ".bak"
	if err := publishSession(backup, raw); err != nil {
		old, e := os.ReadFile(backup)
		if !os.IsExist(err) || e != nil || !bytes.Equal(old, raw) {
			return errTraeHooks
		}
	}
	if check, e := os.ReadFile(path); e != nil || !bytes.Equal(check, raw) {
		return errTraeHooks
	}
	return writeAtomic(path, next)
}

func ensureTraeDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("Trae CN 收录目录不是普通目录")
	}
	return nil
}

type traeEvent struct {
	Session string `json:"session_id"`
	Event   string `json:"hook_event_name"`
	Cwd     string `json:"cwd"`
	Prompt  string `json:"prompt"`
	Reply   string `json:"last_assistant_message"`
}

// 钩子只接收官方事件的正文，按会话追加到本机专用目录，不向宿主返回任何决策或提示词。
func CaptureTrae(exe string, input io.Reader) error {
	var event traeEvent
	raw, err := io.ReadAll(io.LimitReader(input, 8<<20+1))
	if err != nil || len(raw) > 8<<20 || json.Unmarshal(bytes.TrimPrefix(raw, []byte("\ufeff")), &event) != nil || strings.TrimSpace(event.Session) == "" {
		return errors.New("无效的 Trae CN 事件")
	}
	var role, text string
	switch event.Event {
	case "UserPromptSubmit":
		role, text = "user", event.Prompt
	case "Stop":
		role, text = "assistant", event.Reply
	default:
		return nil
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	enabled, err := traeHookConfig(exe, nil)
	if err != nil || !enabled {
		return err
	}
	_, dir, err := traePaths()
	if err != nil {
		return err
	}
	if err := ensureTraeDirectory(dir); err != nil {
		return err
	}
	path := filepath.Join(dir, hash(event.Session)+".jsonl")
	file, e := filelock.Open(path)
	if e != nil {
		return e
	}
	defer file.Close()
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return errTraeHooks
	}
	for attempt := 0; ; attempt++ {
		if ok, err := filelock.Try(file); err != nil {
			return err
		} else if ok {
			break
		}
		if attempt >= 100 {
			return errors.New("Trae CN 事件文件忙")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := file.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	return json.NewEncoder(file).Encode(M{"id": importUUID(), "role": role, "content": text, "cwd": event.Cwd, "timestamp": now()})
}

func traeFiles(root string) ([]string, error) {
	for _, path := range []string{filepath.Dir(root), root} {
		if st, err := os.Lstat(path); os.IsNotExist(err) {
			return nil, nil
		} else if err != nil {
			return nil, err
		} else if !st.IsDir() {
			return nil, errors.New("Trae CN 收录目录不是普通目录")
		}
	}
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".") {
			switch strings.ToLower(filepath.Ext(entry.Name())) {
			case ".md", ".jsonl":
				files = append(files, filepath.Join(root, entry.Name()))
			}
		}
	}
	return files, nil
}

func (c *collectChat) trae(raw []byte) error {
	if strings.EqualFold(filepath.Ext(c.path), ".md") {
		return c.chatMarkdown(raw)
	}
	c.lines(raw, func(row M, i int) {
		role := str(row["role"])
		if role != "user" && role != "assistant" {
			return
		}
		text := str(row["content"])
		if strings.TrimSpace(text) == "" {
			return
		}
		t := collectTime(row["timestamp"])
		c.stamp(t)
		c.cwd = pickText(c.cwd, row["cwd"])
		c.messages = append(c.messages, collectMessage(collectID(row["id"], i), role, text, "", t))
	})
	if c.bad {
		return errLogGap
	}
	return nil
}

const chatRolePattern = `(?i)^\s*(?:#{1,6}\s+|\*\*|\[)?(user|you|human|用户|我|提问|assistant|ai|%s|智能助手|助手|回答)(?:\*\*|\])?\s*(?:[:：]\s*(?:\*\*\s*)?(.*))?$`

var traeRole = regexp.MustCompile(fmt.Sprintf(chatRolePattern, "trae(?: cn| ai)?|builder|solo"))
var doubaoRole = regexp.MustCompile(fmt.Sprintf(chatRolePattern, "豆包|doubao|豆包说"))

// Markdown代码块中的角色示例属于正文，不能在这里拆成新消息。
func (c *collectChat) chatMarkdown(raw []byte) error {
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		if c.agent == "doubao" {
			return errors.New("文档包含二进制内容，请选择 UTF-8 文本")
		}
		return errors.New("请使用 UTF-8 格式的 Trae CN 导出文件")
	}
	text := strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n"))
	if text == "" {
		if c.agent == "doubao" {
			return errors.New("没有可读的问答正文")
		}
		return errors.New("Trae CN 导出文件为空")
	}
	prefix, roles := "trae-md-", traeRole
	if c.agent == "doubao" {
		prefix, roles = "doubao-desktop-", doubaoRole
	}
	c.id = prefix + hash(text)
	var body []string
	role, fence := "", ""
	flush := func() {
		if content := strings.TrimSpace(strings.Join(body, "\n")); role != "" && content != "" {
			c.messages = append(c.messages, collectMessage(fmt.Sprint(len(c.messages)), role, content, "", ""))
		}
		body = nil
	}
	for _, line := range strings.Split(text, "\n") {
		marker := strings.TrimSpace(line)
		if fence != "" {
			body = append(body, line)
			if strings.HasPrefix(marker, fence) && strings.Trim(marker, string(fence[0])) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(marker, "```") || strings.HasPrefix(marker, "~~~") {
			fence = marker[:len(marker)-len(strings.TrimLeft(marker, string(marker[0])))]
		}
		if match := roles.FindStringSubmatch(line); match != nil {
			// 复制的内容可能从半轮开始，首个角色标签之前的原文也要保留。
			if c.agent == "doubao" && role == "" {
				if intro := strings.TrimSpace(strings.Join(body, "\n")); intro != "" && intro != "# "+c.title {
					role = "assistant"
				}
			}
			flush()
			role = "assistant"
			switch strings.ToLower(match[1]) {
			case "user", "you", "human", "用户", "我", "提问":
				role = "user"
			}
			if match[2] != "" {
				body = append(body, match[2])
			}
		} else {
			if role == "" && c.title == "" && strings.HasPrefix(marker, "# ") {
				c.title = strings.TrimSpace(marker[2:])
			}
			body = append(body, line)
		}
	}
	flush()
	if len(c.messages) == 0 {
		c.title = pickText(c.title, filepath.Base(c.path))
		c.messages = []M{collectMessage("document", "assistant", text, "", "")}
	}
	return nil
}
