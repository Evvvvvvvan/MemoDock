package backend

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf16"
)

// 召回交付只串行化同一调用方的同一轮。模型连接和桌面接力缓存分别管理。
type Memory struct {
	store      *Store
	mu         sync.Mutex
	generation uint64
	rounds     map[string]chan struct{}
	current    map[string]M
	project    string
	search     uint64
	embed      localVectors
}

func NewMemory(store *Store) *Memory {
	return &Memory{store: store, rounds: map[string]chan struct{}{}}
}
func (r *Memory) Reset() {
	r.mu.Lock()
	r.generation++
	r.search++
	r.current = nil
	r.project = ""
	r.mu.Unlock()
	r.embed.clear()
}

func memoryLen(s string) int {
	n := 0
	for _, v := range s {
		n += utf16.RuneLen(v)
	}
	return n
}
func memoryLimit(v any, fallback, low, high int) int {
	n := integer(v)
	if n == 0 {
		n = fallback
	}
	return max(low, min(high, n))
}
func memoryUnique(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		if v != "" && !seen[v] {
			out = append(out, v)
			seen[v] = true
		}
	}
	return out
}
func memoryRoot(project string) string {
	if !filepath.IsAbs(project) {
		return ""
	}
	project = filepath.Clean(project)
	if filepath.Dir(project) == project {
		return ""
	}
	return project
}
func memoryProject(row M) string {
	if root := memoryRoot(str(row["cwd"])); root != "" {
		return root
	}
	return str(row["linked"])
}
func memoryStamp(row M) string {
	return hash(memoryJSON([]any{row["conversationId"], row["id"], row["seq"], row["role"], row["content"], row["thinking"]}))
}

const memoryOriginal = `SELECT m.id,m.conversation_id conversationId,m.seq,m.role,m.content,m.thinking,c.workspace_cwd cwd,l.project linked
 FROM messages m JOIN conversations c ON c.id=m.conversation_id LEFT JOIN relay_links l ON l.conversation_id=c.id `

func (r *Memory) ProposeProjectMemory(input M) (M, error) {
	project, kind := str(input["project"]), str(input["kind"])
	if project == "" || memoryRoot(project) != project {
		return nil, errors.New("请提供完整项目目录")
	}
	summary, _ := maskSecrets(strings.TrimSpace(str(input["summary"])))
	if summary == "" || memoryLen(summary) > 2000 || memoryLabels[kind] == "" || kind == "note" || input["seq"] == nil {
		return nil, errors.New("请检查候选类型和摘要")
	}
	var id string
	err := r.store.Transaction(func(tx *Store) error {
		row, err := tx.One(memoryOriginal+"WHERE c.id=? AND m.seq=? AND m.role IN ('user','assistant')", input["conversationId"], input["seq"])
		if err != nil {
			return err
		}
		if row == nil || memoryProject(row) != project {
			return errors.New("当前项目没有可引用的原文")
		}
		stamp := memoryStamp(row)
		id = hash(memoryJSON([]string{project, stamp, kind, summary}))
		mark, err := tx.One("SELECT 1 FROM relay_marks WHERE stamp=? AND project=?", stamp, project)
		if err != nil {
			return err
		}
		if mark != nil {
			return errors.New("此原文已有标记，请在桌面端核对")
		}
		pending, err := tx.Query("SELECT p.id,p.stamp,p.kind,p.summary,c.workspace_cwd cwd,l.project linked FROM relay_proposals p JOIN conversations c ON c.id=p.conversation_id LEFT JOIN relay_links l ON c.id=l.conversation_id WHERE p.project=?", project)
		if err != nil {
			return err
		}
		count := 0
		for _, p := range pending {
			if str(p["id"]) == id || p["stamp"] == stamp && p["kind"] == kind && p["summary"] == summary {
				id = str(p["id"])
				return nil
			}
			if memoryProject(p) == project {
				count++
			}
		}
		if count >= 100 {
			return errors.New("请先在桌面端处理待审核记忆")
		}
		return tx.Exec("INSERT OR IGNORE INTO relay_proposals VALUES (?,?,?,?,?,?,?,?)", id, project, input["conversationId"], row["id"], stamp, kind, summary, now())
	})
	if err != nil {
		return nil, err
	}
	return M{"status": "pending", "id": id}, nil
}

func (r *Memory) ReadProjectMemory(ctx context.Context, input M) (M, error) {
	project := str(input["project"])
	if project == "" || memoryRoot(project) != project {
		return nil, errors.New("请提供完整项目目录")
	}
	query := strings.TrimSpace(str(input["query"]))
	weights := map[string]float64{}
	if query != "" && r.embeddingEnabled(project) {
		confirmed, err := r.confirmed(ctx, project, "", 160, nil)
		if err != nil {
			return nil, err
		}
		if len(confirmed) == 0 {
			return M{"memories": []M{}}, nil
		}
		summaries := make([]string, len(confirmed))
		for i, m := range confirmed {
			summaries[i] = str(m["summary"])
		}
		scores, err := r.similarities(ctx, project, query, summaries, false)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil {
			for i, s := range scores {
				weights[summaries[i]] = s
			}
		}
	}
	// 计算向量期间不持有快照，再次核对撤销状态、项目和原文指纹。
	records, err := r.confirmed(ctx, project, storeClip(strings.ToLower(query), 512), memoryLimit(input["limit"], 12, 1, 50), weights)
	if err != nil {
		return nil, err
	}
	return M{"memories": records}, nil
}
func (r *Memory) confirmed(ctx context.Context, project, query string, limit int, weights map[string]float64) ([]M, error) {
	out := []M{}
	err := r.store.View(func(tx *Store) error {
		rows, err := tx.Query(`SELECT a.message_id id, a.stamp,a.kind,a.summary,a.changed_at changedAt,c.platform FROM relay_marks a JOIN conversations c ON a.conversation_id=c.id
   WHERE a.project=? AND a.summary<>'' AND a.retired_by='' ORDER BY a.changed_at DESC,a.stamp`, project)
		if err != nil {
			return err
		}
		docs := make([]memoryDoc, len(rows))
		var scores []float64
		for i, row := range rows {
			source := platformName(str(row["platform"]))
			kind := str(row["kind"])
			docs[i] = memoryDoc{row: row, text: str(row["summary"]), category: memoryLabels[kind] + " " + kind + " " + source, source: source}
			if len(weights) > 0 {
				scores = append(scores, weights[docs[i].text])
			}
		}
		seen := map[string]bool{}
		for _, doc := range rankMemory(docs, query, scores) {
			if err := ctx.Err(); err != nil {
				return err
			}
			summary, _ := maskSecrets(doc.text)
			if seen[summary] {
				continue
			}
			row := doc.row
			source, err := tx.One(memoryOriginal+" WHERE m.id=?", row["id"])
			if err != nil {
				return err
			}
			if source == nil || memoryProject(source) != project || memoryStamp(source) != row["stamp"] {
				continue
			}
			seen[summary] = true
			out = append(out, M{"summary": summary, "kind": row["kind"], "conversationId": source["conversationId"], "seq": source["seq"], "platform": row["platform"], "changedAt": row["changedAt"]})
			if len(out) >= limit {
				break
			}
		}
		return nil
	})
	return out, err
}

// 与 JS JSON.stringify 的原文指纹保持一致，行分隔符不使用 Go 的脚本安全转义。
func memoryJSON(v any) string {
	s := jsonText(v)
	if !strings.Contains(s, "\\u202") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			if strings.HasPrefix(s[i:], "\\u2028") || strings.HasPrefix(s[i:], "\\u2029") {
				b.WriteRune('\u2028' + rune(s[i+5]-'8'))
				i += 5
				continue
			}
			b.WriteByte(s[i])
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
