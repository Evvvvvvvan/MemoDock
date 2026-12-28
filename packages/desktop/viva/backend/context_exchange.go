package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const exchangeFormat = "memodock.memory.v1"
const exchangeLimit = 4 << 20

type memoryFile struct {
	Format    string        `json:"format"`
	ProjectID string        `json:"projectId"`
	Items     []ContextItem `json:"items"`
}

func (r *Memory) ExportContext(ctx context.Context, project string) (memoryFile, error) {
	f := memoryFile{Format: exchangeFormat, ProjectID: StableID("project", project), Items: []ContextItem{}}
	if !contextProject(project) {
		return f, errContextProject
	}
	err := r.store.View(func(tx *Store) error {
		mem := NewMemory(tx)
		b, err := mem.ProjectContext(ctx, project, "")
		if err != nil {
			return err
		}
		// 导出全部有效的已确认摘要和当前自动项，不导出其他项目分享的偏好、路径及原文。
		confirmed, err := mem.confirmed(ctx, project, "", int(^uint(0)>>1), nil, true)
		if err != nil {
			return err
		}
		for _, row := range confirmed {
			text := str(row["summary"])
			item := ContextItem{Summary: text, Level: "confirmed", Kind: str(row["kind"]), Platform: str(row["platform"]), ConversationID: str(row["conversationId"]), Seq: integer(row["seq"]), At: str(row["changedAt"])}
			item.ID = StableID("export", jsonText(item))
			f.Items = append(f.Items, item)
		}
		for _, v := range b.Items {
			if v.Level == "automatic" {
				f.Items = append(f.Items, v)
			}
		}
		if len(jsonText(f))+1 > exchangeLimit {
			return errors.New("记忆文件超过4 MiB，请使用数据库快照")
		}
		return nil
	})
	return f, err
}

var errMemoryFile = errors.New("请检查记忆文件的版本、条目与敏感信息")

func (r *Memory) ImportContext(project string, raw []byte) (M, error) {
	if !contextProject(project) {
		return nil, errContextProject
	}
	if len(raw) > exchangeLimit {
		return nil, errMemoryFile
	}
	var f memoryFile
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&f) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errMemoryFile
	}
	entries, err := f.entries()
	if err != nil {
		return nil, err
	}
	return r.importContext(project, f.ProjectID, entries)
}

func (f memoryFile) entries() ([]ContextItem, error) {
	if f.Format != exchangeFormat || !memoryMatch(`^[0-9a-f]{24}$`, f.ProjectID) || f.Items == nil {
		return nil, errMemoryFile
	}
	entries := []ContextItem{}
	seen := map[string]bool{}
	for _, v := range f.Items {
		v.Summary = strings.TrimSpace(v.Summary)
		_, err := time.Parse(time.RFC3339Nano, v.At)
		_, masked := maskSecrets(v.Summary)
		if err != nil || masked != 0 || v.Summary == "" || memoryLen(v.Summary) > 2000 || blockedText(v.Summary) || v.Kind == "note" || memoryLabels[v.Kind] == "" ||
			(v.Level != "confirmed" && v.Level != "automatic") || v.Seq < 0 || !memoryMatch(`^[a-f0-9]{24}$`, v.ConversationID) ||
			!memoryMatch(`^[a-f0-9]{24}$`, v.ID) || !memoryMatch(`^[a-zA-Z0-9_-]{1,48}$`, v.Platform) || v.Shared || v.Saved {
			return nil, errMemoryFile
		}
		key := v.Kind + "\n" + v.Summary
		if !seen[key] {
			entries = append(entries, v)
			seen[key] = true
		}
	}
	return entries, nil
}

func (r *Memory) importContext(project, sourceID string, entries []ContextItem) (M, error) {
	count, skipped := 0, 0
	err := r.store.Transaction(func(tx *Store) error {
		scope, e := readRelayScope(tx, M{"project": project}, true)
		if e != nil {
			return e
		}
		left := 100 - len(scope.proposals)
		// 按外部来源和内容去重。重复导入不覆盖本机修改，也不重新送审已忽略的建议。
		batch := []M{}
		accepted := []ContextItem{}
		for _, item := range entries {
			key := hash(jsonText([]any{project, sourceID, item.ConversationID, item.Seq, item.Kind, item.Summary}))
			row, e := tx.One(`SELECT 1 FROM messages m JOIN conversations c ON m.conversation_id=c.id
				WHERE c.platform='custom' AND c.workspace_cwd=? AND c.external_id LIKE 'memodock-exchange-%' AND m.external_id=? LIMIT 1`, project, key)
			if e != nil {
				return e
			}
			if row != nil {
				skipped++
				continue
			}
			if len(batch) >= left {
				continue
			}
			source := fmt.Sprintf("%s\n\n%s · %s · %s #%d", item.Summary, sourceID, item.Platform, item.ConversationID, item.Seq)
			// 本机仓库学习保留实际证据，审核时不能用模型摘要充当来源。外部交换文件不携带内部原文。
			if item.Platform == "git" && item.source != "" {
				source = item.source
			}
			batch = append(batch, M{"externalId": key, "role": "assistant", "content": source, "createdAt": item.At})
			accepted = append(accepted, item)
		}
		if len(batch) == 0 {
			return nil
		}
		id := "memodock-exchange-" + hash(jsonText(batch))
		created, e := tx.Upsert(M{"platform": "custom", "workspaceCwd": project, "title": fmt.Sprintf("MemoDock · %s · %d", sourceID[:8], len(batch)), "externalId": id, "messages": batch, "sourceKind": "import"})
		if e != nil {
			return e
		}
		if !truth(created["created"]) {
			return errors.New("导入记录已发生变化")
		}
		mem := NewMemory(tx)
		for i, item := range accepted {
			if _, e = mem.ProposeProjectMemory(M{"project": project, "conversationId": created["id"], "seq": i, "kind": item.Kind, "summary": item.Summary}); e != nil {
				return e
			}
			count++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return M{"pending": count, "duplicates": skipped, "remaining": len(entries) - count - skipped}, nil
}
