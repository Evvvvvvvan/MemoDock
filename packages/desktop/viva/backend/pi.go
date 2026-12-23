package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Pi的默认目录按项目分层，显式指定的sessionDir则直接存放会话。
func piDirectory(home string) (string, bool) {
	agent := filepath.Join(home, ".pi", "agent")
	absolute := func(path string) string {
		if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
			return filepath.Join(home, path[2:])
		}
		if filepath.IsAbs(path) {
			return filepath.Clean(path)
		}
		return ""
	}
	if dir := absolute(os.Getenv("PI_CODING_AGENT_DIR")); dir != "" {
		agent = dir
	}
	custom := os.Getenv("PI_CODING_AGENT_SESSION_DIR")
	if custom == "" {
		var config struct {
			SessionDir string `json:"sessionDir"`
		}
		if data, err := os.ReadFile(filepath.Join(agent, "settings.json")); err == nil && json.Unmarshal(data, &config) == nil {
			custom = config.SessionDir
		}
	}
	if dir := absolute(custom); dir != "" {
		return dir, true
	}
	return filepath.Join(agent, "sessions"), false
}

func piInstalled(home, agent string) bool {
	if _, err := exec.LookPath(agent); err == nil {
		return true
	}
	for _, dir := range []string{filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin"} {
		if collectRegular(filepath.Join(dir, agent)) {
			return true
		}
	}
	return false
}

// 会话中的工具、压缩和改名事件也可成为父节点。沿当前叶子回溯，避免把互斥分支拼成同一段问答。
func (c *collectChat) pi(data []byte) error {
	var head, leaf string
	nodes := map[string]M{}
	firstChild := map[string]string{}
	legacy, slot := false, false
	c.lines(data, func(row M, index int) {
		if c.bad {
			return
		}
		if head == "" {
			if c.agent == "omp" && !slot && row["type"] == "title" {
				c.title, slot = str(row["title"]), true
				return
			}
			if row["type"] != "session" || str(row["id"]) == "" || integer(row["version"]) > 3 {
				c.bad = true
				return
			}
			head = str(row["id"])
			c.id, c.cwd = head, str(row["cwd"])
			c.archive = archiveMetadata(row)
			c.title = pickText(c.title, row["title"])
			c.stamp(collectTime(row["timestamp"]))
			legacy = integer(row["version"]) < 2
			return
		}
		id := str(row["id"])
		if legacy {
			id, row["parentId"] = fmt.Sprint(index), leaf
		}
		parent := str(row["parentId"])
		if id == "" || nodes[id] != nil || parent != "" && nodes[parent] == nil {
			c.bad = true
			return
		}
		if firstChild[parent] == "" {
			firstChild[parent] = id
		}
		if row["type"] == "session_info" {
			c.title = str(row["name"])
		} else if row["type"] == "title_change" {
			c.title = str(row["title"])
		}
		// 只保留分支关系和问答，不让大型工具回包常驻内存。
		msg := obj(row["message"])
		if row["type"] == "model_change" {
			row = M{"parentId": parent, "modelId": pickText(row["modelId"], row["model"])}
		} else if row["type"] != "message" || msg["role"] != "user" && msg["role"] != "assistant" {
			row = M{"parentId": parent}
		}
		nodes[id], leaf = row, id
	})
	if c.bad || head == "" {
		return errLogGap
	}
	var path []string
	for id := leaf; id != ""; id = str(nodes[id]["parentId"]) {
		path = append(path, id)
	}
	slices.Reverse(path)
	for _, id := range path {
		row := nodes[id]
		// 同一文件可以从任意父节点重新作答。以分叉处的第一条新记录区分归档，续写该分支时标识不变。
		if firstChild[str(row["parentId"])] != id {
			c.id = head + "/branch/" + id
		}
		msg := obj(row["message"])
		role := str(msg["role"])
		if msg == nil {
			c.model = pickText(row["modelId"], c.model)
			continue
		}
		stamp := pickText(collectTime(row["timestamp"]), collectTime(msg["timestamp"]))
		c.stamp(stamp)
		body, thoughts := collectBlocks(msg["content"])
		var media collectMedia
		for _, block := range maps(msg["content"]) {
			if block["type"] == "image" {
				media.inline(collectFilename(str(block["filename"])), str(block["mimeType"]), str(block["data"]))
			}
		}
		text := strings.Join(body, "\n")
		if len(media.files) > 0 && text == "" {
			text = media.placeholder()
		}
		if text == "" {
			continue
		}
		if model := str(msg["model"]); model != "" && msg["provider"] != "memodock" {
			c.model = model
		}
		entry := collectMessage(id, role, text, strings.Join(thoughts, "\n\n"), stamp)
		if len(media.files) > 0 {
			entry["attachments"] = media.files
		}
		c.messages = append(c.messages, entry)
	}
	return nil
}

func (e localSession) installPi() (M, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	root, flat := piSessionDirectory(home, e.target)
	if root != e.root {
		return nil, errSessionLayout
	}
	if !localTransferDirectory(root) {
		if flat || !piInstalled(home, e.target) && !localTransferDirectory(filepath.Dir(root)) {
			return nil, errSessionLayout
		}
		if err := os.MkdirAll(root, 0700); err != nil {
			return nil, err
		}
	}
	dir := root
	if !flat {
		slug := piProjectDir(e.cwd, home, e.target)
		if len(slug) > 254 {
			return nil, errSessionLayout
		}
		dir = filepath.Join(root, slug)
	}
	if err := sessionDir(root, dir); err != nil {
		return nil, err
	}
	stamp := sessionTime(e.lines[0].stamp)
	if stamp == 0 {
		stamp = time.Now().UnixMilli()
	}
	asISO := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z") }
	name := strings.NewReplacer(":", "-", ".", "-").Replace(asISO(stamp)) + "_" + e.id + ".jsonl"
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var found string
	for _, file := range files {
		if e.target == "omp" && strings.HasSuffix(file.Name(), "_"+e.id+".jsonl.gz") && !collectRegular(filepath.Join(dir, strings.TrimSuffix(file.Name(), ".gz"))) {
			return nil, errSessionMismatch
		}
		if strings.HasSuffix(file.Name(), "_"+e.id+".jsonl") {
			if found != "" || !file.Type().IsRegular() {
				return nil, errSessionMismatch
			}
			found = file.Name()
		}
	}
	if found != "" {
		name = found
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	header := M{"type": "session", "version": 3, "id": e.id, "cwd": e.cwd, "timestamp": asISO(stamp)}
	if e.target == "omp" {
		slot, err := ompTitleLine(e.title, asISO(stamp))
		if err != nil {
			return nil, err
		}
		buf.Write(slot)
		buf.WriteByte('\n')
		header["title"], header["titleSource"] = e.title, "user"
	}
	if err := enc.Encode(header); err != nil {
		return nil, err
	}
	var parent any
	for i, line := range e.lines {
		ms := sessionTime(line.stamp)
		if ms == 0 {
			ms = stamp + int64(i)
		}
		msg := M{"role": line.role, "timestamp": ms, "content": []M{{"type": "text", "text": line.text}}}
		if line.role == "assistant" {
			msg["api"], msg["provider"], msg["model"], msg["stopReason"] = "openai-completions", "memodock", "import", "stop"
			// omp 仅对合成消息跳过历史模型恢复，续聊时应沿用用户自己的默认模型。
			if e.target == "omp" {
				msg["model"] = "<synthetic>"
			}
			msg["usage"] = M{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0, "cost": M{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0}}
		}
		id := fmt.Sprintf("%08x", i+1)
		if err := enc.Encode(M{"type": "message", "id": id, "parentId": parent, "message": msg, "timestamp": asISO(ms)}); err != nil {
			return nil, err
		}
		parent = id
	}
	title := M{"type": "session_info", "id": fmt.Sprintf("%08x", len(e.lines)+1), "parentId": parent, "name": e.title, "timestamp": asISO(stamp)}
	if e.target == "omp" {
		delete(title, "name")
		title["type"], title["title"], title["source"] = "title_change", e.title, "user"
	}
	if err := enc.Encode(title); err != nil {
		return nil, err
	}
	return e.installFile(filepath.Join(dir, name), buf.Bytes(), e.lines, nil)
}
