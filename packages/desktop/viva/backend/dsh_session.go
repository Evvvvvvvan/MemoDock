package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"memodock/desktop/backend/internal/zstd"
)

func dshProject(cwd string) string {
	var slug strings.Builder
	slash := false
	for _, unit := range utf16.Encode([]rune(cwd)) {
		switch c := rune(unit); {
		case c == '/' || c == '\\' || c == ':':
			if !slash {
				slug.WriteByte('-')
			}
			slash = true
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.':
			slug.WriteRune(c)
			slash = false
		default:
			fmt.Fprintf(&slug, "~%04X", unit)
			slash = false
		}
	}
	name := pickText(strings.TrimLeft(slug.String(), "-"), "root")
	return "--" + name[:min(251, len(name))] + "--"
}

// DSH 每轮只有一问一答。只合并相邻的同一角色，不把上一轮回复填到未回答的末问。
func dshLines(lines []codexText) []codexText {
	var out []codexText
	for i := 0; i < len(lines); {
		l := lines[i]
		parts := []string{l.text}
		i++
		for i < len(lines) && lines[i].role == l.role {
			parts = append(parts, lines[i].text)
			i++
		}
		l.text = strings.Join(parts, "\n\n")
		out = append(out, l)
	}
	return out
}

func (e localSession) dshData(lines []codexText) ([]byte, M, error) {
	stamp := sessionTime(lines[0].stamp)
	if stamp == 0 {
		stamp = time.Now().UnixMilli()
	}
	header := M{"type": "session", "version": 4, "id": e.id, "createdAt": stamp, "cwd": e.cwd, "isSeeded": false, "delegationDepth": 0}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(header); err != nil {
		return nil, nil, err
	}
	data := zstd.AppendRawFrame(nil, buf.Bytes())
	buf.Reset()
	seq := 0
	var lastPrompt int64
	var err error
	emit := func(kind string, payload M) {
		if err != nil {
			return
		}
		row := M{"type": kind, "time": stamp, "seq": seq, "data": payload}
		if strings.HasSuffix(kind, "/message") {
			row["surfaceOp"] = "append"
		}
		err = enc.Encode(row)
		seq++
	}
	text := func(l codexText, source M) M {
		return M{"id": importUUID(), "role": l.role, "content": []M{{"type": "text", "text": l.text}}, "source": source}
	}
	for i := 0; i < len(lines); i += 2 {
		turn := i/2 + 1
		stamp = max(stamp, sessionTime(lines[i].stamp))
		emit("turn/start", M{"turn": turn})
		emit("step/start", M{"turn": turn, "step": 1})
		if i == 0 {
			// 空系统占位由 DSH 下次续聊时填充，不能复制原客户端的系统提示和工具权限。
			head := M{"id": importUUID(), "role": "system", "content": []M{}, "source": M{"kind": "system-prompt"}}
			emit("system/message", M{"turn": 1, "step": 1, "message": head})
		}
		lastPrompt = stamp
		emit("user/message", text(lines[i], M{"kind": "user"}))
		reason := M{"kind": "completed"}
		if i+1 < len(lines) {
			stamp = max(stamp, sessionTime(lines[i+1].stamp))
			answer := text(lines[i+1], M{"kind": "model", "provider": "memodock", "model": pickText(e.conv["model"], "import")})
			emit("assistant/message", M{"turn": turn, "step": 1, "message": answer, "stream": []M{}})
		} else {
			reason = M{"kind": "error", "error": M{"code": "DEEPSEEK_EXPORT_NO_REPLY", "message": "No reply in the original conversation."}}
		}
		emit("step/end", M{"turn": turn, "step": 1})
		emit("turn/end", M{"turn": turn, "reason": reason})
		if turn == 1 {
			emit("session/title", M{"title": e.title, "messageSeqs": []int{}, "source": M{"kind": "user"}})
		}
	}
	emit("session/end-seed", M{})
	if err != nil {
		return nil, nil, err
	}
	// DSH 的冷启动列表只读投影。两个检查点都对应已提交的最后一个事件，不复制正文或运行状态。
	identity := M{"formatVersion": 4, "createdAt": header["createdAt"], "cwd": e.cwd, "isSeeded": false, "inheritedEventCount": 0}
	rows := M{
		"title":               M{"ver": 1, "seq": seq - 1, "val": e.title},
		"sessionListMetadata": M{"ver": 1, "seq": seq - 1, "val": M{"blank": false, "lastPromptAt": lastPrompt}},
	}
	cache := M{"version": 7, "record": M{"identity": identity, "rows": rows}}
	return zstd.AppendRawFrame(data, buf.Bytes()), cache, nil
}

func (e localSession) installDSH() (M, error) {
	e.id = "session-" + e.id
	lines := dshLines(e.lines)
	raw, cache, err := e.dshData(lines)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(e.root, dshProject(e.cwd), e.id, "session.v4.jsonl.zstd")
	registry := filepath.Join(filepath.Dir(e.root), "storages", "workspace.json")
	return e.installFile(path, raw, lines, func() error {
		dir := filepath.Join(filepath.Dir(registry), "session_projcache", "sessions")
		if err := sessionDir(filepath.Dir(registry), dir); err != nil {
			return err
		}
		index := filepath.Join(dir, e.id+".json")
		// 已经打开或重命名的会话以客户端自己的投影为准。
		if collectRegular(index) {
			return e.registerDSH(registry)
		}
		content := []byte(jsonText(cache))
		if err := publishSession(index, content); err != nil {
			return err
		}
		if err := e.registerDSH(registry); err != nil {
			if current, readErr := os.ReadFile(index); readErr == nil && bytes.Equal(current, content) {
				err = errors.Join(err, os.Remove(index))
			}
			return err
		}
		return nil
	})
}

func validDSHRegistry(index M) bool {
	unit, global := obj(index["unit"]), obj(index["global"])
	entries := obj(obj(index["tables"])["workspaces"])
	ids, ok := global["workspaceIds"].([]any)
	return unit["name"] == "workspace" && unit["version"] == float64(2) && global["initialized"] == true && global["pendingMutation"] == nil && entries != nil && ok && len(entries) == len(ids)
}

func (e localSession) registerDSH(path string) error {
	index, old, err := sessionIndex(path)
	if err != nil {
		return err
	}
	if !validDSHRegistry(index) {
		return errSessionLayout
	}
	global := obj(index["global"])
	entries := obj(obj(index["tables"])["workspaces"])
	ids := array(global["workspaceIds"])
	var dest M
	for _, key := range ids {
		row := obj(entries[str(key)])
		sessions, ok := row["sessionIds"].([]any)
		if !ok || str(row["path"]) == "" {
			return errSessionLayout
		}
		if sameProject(str(row["path"]), e.cwd) {
			dest = row
			if slices.Contains(sessions, any(e.id)) {
				return nil
			}
		} else if slices.Contains(sessions, any(e.id)) {
			return errSessionMismatch
		}
	}
	if dest == nil {
		key := importUUID()
		dest = M{"path": e.cwd, "title": filepath.Base(e.cwd), "createdAt": now()}
		entries[key] = dest
		global["workspaceIds"] = append([]any{key}, ids...)
	}
	dest["updatedAt"] = now()
	dest["sessionIds"] = append([]any{e.id}, array(dest["sessionIds"])...)
	if err := e.checkWriter(); err != nil {
		return err
	}
	return commitSessionIndex(path, old, index)
}
