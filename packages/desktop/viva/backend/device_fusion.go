package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const deviceLimit = 32 << 20
const deviceFormat = "memodock.device.v1"
const deviceChats = 100
const deviceMessages = 20000

var deviceInvitation = memoryRE(`(?i)MD[1234]/[^\s<>"'）)，。；、\]]+`)

var errDeviceSize = errors.New("每次最多发送100段对话、2万条消息和32 MiB内容")
var errDeviceEmpty = errors.New("请至少选择一段可发送的对话或有效记忆")
var errDeviceData = errors.New("请检查设备传输内容和版本")
var errDeviceSource = errors.New("对话不在当前项目、已接收或没有可发送的正文")

// 按允许发送的字段投影，收端自行生成归档编号和本地项目归属。
type devicePacket struct {
	Format string       `json:"format"`
	Chats  []deviceChat `json:"chats"`
	Memory memoryFile   `json:"memory"`
}

type deviceChat struct {
	Origin   string          `json:"origin"`
	Title    string          `json:"title"`
	Messages []deviceMessage `json:"messages"`
}

type deviceMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	At      string `json:"at"`
}

func (tx *Store) deviceScope(project, scope string) (*relayScope, error) {
	if !contextProject(project) {
		return nil, errContextProject
	}
	r, err := readRelayScope(tx, M{"project": project}, true)
	if err != nil {
		return nil, err
	}
	if r.project != project || r.folders.scope(project) != scope {
		return nil, errFolderConflict
	}
	return r, nil
}

func (s *Store) deviceExport(ctx context.Context, project, scope string, ids []string, memories bool) ([]byte, error) {
	if len(ids) > deviceChats {
		return nil, errDeviceSize
	}
	packet := devicePacket{Format: deviceFormat, Chats: []deviceChat{}, Memory: memoryFile{Format: exchangeFormat, ProjectID: StableID("project", project), Items: []ContextItem{}}}
	err := s.View(func(tx *Store) error {
		r, err := tx.deviceScope(project, scope)
		if err != nil {
			return err
		}
		if memories {
			f, err := NewMemory(tx).ExportContext(ctx, project)
			if err != nil {
				return err
			}
			// 接收后即便在本地确认，仍不把其他设备的记忆再次发回去。
			for _, item := range f.Items {
				if c := r.scope[item.ConversationID]; c != nil && !truth(c["imported"]) && !deviceInvitation.MatchString(item.Summary) {
					item.ConversationID = StableID("device-chat", item.ConversationID)
					item.ID = StableID("device-item", item.ID)
					packet.Memory.Items = append(packet.Memory.Items, item)
				}
			}
		}
		count, size := 0, 0
		for _, id := range storeUnique(ids) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if c := r.scope[id]; c == nil || truth(c["imported"]) {
				return errDeviceSource
			}
			info, err := tx.One(`SELECT title, count(*) n, sum(length(CAST(content AS BLOB))) size
				FROM conversations c JOIN messages m ON m.conversation_id=c.id WHERE c.id=? AND role IN ('user','assistant')`, id)
			if err != nil {
				return err
			}
			if integer(info["n"]) == 0 {
				return errDeviceSource
			}
			count += integer(info["n"])
			size += integer(info["size"])
			if count > deviceMessages || size > deviceLimit {
				return errDeviceSize
			}
			messages, err := tx.deviceTranscript(id, r.origins[id], integer(info["n"]))
			if err != nil {
				return err
			}
			title := deviceText(str(info["title"]), r.origins[id])
			title = strings.TrimSpace(storeClip(storeNorm(title), 200))
			chat := deviceChat{Origin: StableID("device-chat", id), Title: storeFirst(title, "MemoDock"), Messages: messages}
			packet.Chats = append(packet.Chats, chat)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(packet.Chats)+len(packet.Memory.Items) == 0 {
		return nil, errDeviceEmpty
	}
	raw, err := json.Marshal(packet)
	if err != nil {
		return nil, err
	}
	if len(raw) > deviceLimit {
		return nil, errDeviceSize
	}
	secrets, err := s.deviceSecrets()
	if err != nil {
		return nil, err
	}
	if err := secrets.check(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func deviceText(raw, folder string) string {
	raw = deviceInvitation.ReplaceAllString(raw, "〔已遮盖〕")
	body, _ := scrubMemory(raw, nil, folder, nil)
	return body
}

func (tx *Store) deviceTranscript(id, folder string, limit int) ([]deviceMessage, error) {
	rows, err := tx.Query("SELECT role,content,created_at FROM messages WHERE conversation_id=? AND role IN ('user','assistant') ORDER BY seq LIMIT ?", id, limit)
	if err != nil {
		return nil, err
	}
	messages := make([]deviceMessage, len(rows))
	for i, row := range rows {
		body := deviceText(str(row["content"]), folder)
		if strings.TrimSpace(body) == "" {
			body = "〔附件〕"
		}
		messages[i] = deviceMessage{str(row["role"]), body, collectTime(row["created_at"])}
	}
	return messages, nil
}

// 外部数据的字节数不能约束解码后的内存。大数组先按流计数，避免大量空元素撑满结构体切片。
func validDeviceArrays(raw []byte) bool {
	if bytes.Count(raw, []byte{','}) < deviceMessages {
		return true
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var arrays [6]bool
	depth, items := 0, 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return err == io.EOF
		}
		if token == json.Delim(']') || token == json.Delim('}') {
			depth--
			continue
		}
		if arrays[depth] {
			items++
			// 每条有效记忆仅固定字段和编号便超过128字节。
			if token != json.Delim('{') || items > deviceChats+deviceMessages+exchangeLimit/128 {
				return false
			}
		}
		if token == json.Delim('[') || token == json.Delim('{') {
			depth++
			if depth >= len(arrays) {
				return false
			}
			arrays[depth] = token == json.Delim('[')
		}
	}
}

func decodeDevice(raw []byte) (*devicePacket, error) {
	if len(raw) > deviceLimit {
		return nil, errDeviceSize
	}
	var p devicePacket
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !utf8.Valid(raw) || !validDeviceArrays(raw) || decoder.Decode(&p) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF || p.Format != deviceFormat || p.Chats == nil {
		return nil, errDeviceData
	}
	if len(p.Chats) > deviceChats || len(jsonText(p.Memory))+1 > exchangeLimit {
		return nil, errDeviceSize
	}
	items, err := p.Memory.entries()
	if err != nil {
		return nil, err
	}
	p.Memory.Items = items
	if len(p.Chats)+len(items) == 0 {
		return nil, errDeviceEmpty
	}
	seen := map[string]bool{}
	count := 0
	for _, chat := range p.Chats {
		count += len(chat.Messages)
		if count > deviceMessages {
			return nil, errDeviceSize
		}
		if !memoryMatch(`^[0-9a-f]{24}$`, chat.Origin) || seen[chat.Origin] || len(chat.Messages) == 0 ||
			memoryLen(chat.Title) > 200 || chat.Title == "" || storeNorm(chat.Title) != chat.Title || strings.ContainsRune(chat.Title, 0) {
			return nil, errDeviceData
		}
		seen[chat.Origin] = true
		for _, msg := range chat.Messages {
			if _, err := time.Parse(time.RFC3339Nano, msg.At); err != nil || (msg.Role != "user" && msg.Role != "assistant") ||
				strings.TrimSpace(msg.Content) == "" || strings.ContainsRune(msg.Content, 0) {
				return nil, errDeviceData
			}
		}
	}
	return &p, nil
}

func devicePreview(raw []byte) (M, error) {
	p, err := decodeDevice(raw)
	if err != nil {
		return nil, err
	}
	titles := make([]string, len(p.Chats))
	count := 0
	for i, chat := range p.Chats {
		titles[i] = chat.Title
		count += len(chat.Messages)
	}
	return M{"chats": len(titles), "messages": count, "memories": len(p.Memory.Items), "titles": titles}, nil
}

func (s *Store) deviceImport(project, scope string, raw []byte) (M, error) {
	p, err := decodeDevice(raw)
	if err != nil {
		return nil, err
	}
	result := M{"added": 0, "extended": 0, "duplicates": 0, "forks": 0, "pending": 0, "remaining": 0}
	err = s.Transaction(func(tx *Store) error {
		r, err := tx.deviceScope(project, scope)
		if err != nil {
			return err
		}
		native := map[string]string{}
		for id, c := range r.scope {
			if !truth(c["imported"]) {
				native[StableID("device-chat", id)] = id
			}
		}
		for _, chat := range p.Chats {
			// 两端可能已采集同一网页对话。仅跳过本机已完整保存的正文，不改写采集原件。
			if id := native[chat.Origin]; id != "" {
				saved, err := tx.deviceTranscript(id, r.origins[id], len(chat.Messages))
				if err != nil {
					return err
				}
				if slices.Equal(saved, chat.Messages) {
					result["duplicates"] = integer(result["duplicates"]) + 1
					continue
				}
			}
			action, err := tx.mergeDeviceChat(project, p.Memory.ProjectID, chat)
			if err != nil {
				return err
			}
			result[action] = integer(result[action]) + 1
		}
		if len(p.Memory.Items) == 0 {
			return nil
		}
		mem := NewMemory(tx)
		local, err := mem.ExportContext(context.Background(), project)
		if err != nil {
			return err
		}
		type key struct{ kind, summary string }
		known := map[key]bool{}
		for _, item := range local.Items {
			known[key{item.Kind, item.Summary}] = true
		}
		for _, row := range r.proposals {
			known[key{str(row["kind"]), str(row["summary"])}] = true
		}
		entries := slices.DeleteFunc(p.Memory.Items, func(item ContextItem) bool {
			return known[key{item.Kind, item.Summary}]
		})
		res, err := mem.importContext(project, p.Memory.ProjectID, entries)
		if err != nil {
			return err
		}
		result["duplicates"] = integer(result["duplicates"]) + len(p.Memory.Items) - len(entries) + integer(res["duplicates"])
		result["pending"], result["remaining"] = res["pending"], res["remaining"]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (tx *Store) mergeDeviceChat(project, source string, chat deviceChat) (string, error) {
	// 沿用交换前缀，避免接收的原文未经审核就进入项目自动装载和项目证据。
	prefix := "memodock-exchange-device-" + StableID(project, source) + "-" + chat.Origin + "-"
	branches, err := tx.Query(`SELECT id,external_id,title,workspace_cwd,attachment_count,source_path,url,model
		FROM conversations WHERE platform='custom' AND external_id GLOB ? ORDER BY external_id`, prefix+"*")
	if err != nil {
		return "", err
	}
	var external, title string
	used := map[string]bool{}
	longest := 0
	for _, b := range branches {
		key := str(b["external_id"])
		used[key] = true
		if b["workspace_cwd"] != project || integer(b["attachment_count"]) != 0 || b["source_path"] != "" || b["url"] != "" || b["model"] != "" {
			continue
		}
		old, err := tx.Query("SELECT role,content,created_at,thinking FROM messages WHERE conversation_id=? ORDER BY seq", b["id"])
		if err != nil {
			return "", err
		}
		common := min(len(old), len(chat.Messages))
		if common == 0 || !slices.EqualFunc(old[:common], chat.Messages[:common], func(a M, b deviceMessage) bool {
			return a["role"] == b.Role && a["content"] == b.Content && a["created_at"] == b.At && a["thinking"] == ""
		}) {
			continue
		}
		if len(chat.Messages) <= len(old) {
			return "duplicates", nil
		}
		// 群组中可能已有分叉。只有完整前缀一致的最长分支可以追加。
		if len(old) > longest {
			external, title, longest = key, str(b["title"]), len(old)
		}
	}
	action := "extended"
	if external == "" {
		action = "added"
		title = "↓ MemoDock · " + source[:8] + " · " + chat.Title
		n := 1
		for used[prefix+strconv.Itoa(n)] {
			n++
		}
		external = prefix + strconv.Itoa(n)
		if len(branches) > 0 {
			action = "forks"
			title = fmt.Sprintf("↓ MemoDock · %s · #%d · %s", source[:8], n, chat.Title)
		}
	}
	messages := make([]M, len(chat.Messages))
	for i, msg := range chat.Messages {
		messages[i] = M{"role": msg.Role, "content": msg.Content, "createdAt": msg.At}
	}
	_, err = tx.Upsert(M{"platform": "custom", "workspaceCwd": project, "externalId": external, "sourceKind": "import", "title": title, "messages": messages})
	return action, err
}
