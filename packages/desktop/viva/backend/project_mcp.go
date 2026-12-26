package backend

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const ProjectMCPPath = "/mcp/v1/project"
const projectKeyPrefix = "mdp1."

// 项目密钥只能从本机窗口签发。凭据与全库配对令牌分开，数据库快照和记忆文件不携带授权。
func (s *service) projectAccess(project string, grant bool) (M, error) {
	if !contextProject(project) {
		return nil, errContextProject
	}
	s.projectMu.Lock()
	defer s.projectMu.Unlock()
	key := StableID("project", project)
	dir := filepath.Join(s.Dir, "project-access")
	path := filepath.Join(dir, key)
	if !grant {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		return M{"revoked": true}, nil
	}
	cfg, err := s.readConfig()
	if err != nil {
		return nil, err
	}
	if !truth(cfg["requirePairingToken"]) || s.token == "" {
		return nil, errors.New("请先在数据与设置中开启严格配对")
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	folders, err := loadProjectFolders(s.Store)
	if err != nil {
		return nil, err
	}
	if folders.root(project) != project {
		return nil, errFolderConflict
	}
	value := make([]byte, 32)
	if _, err = rand.Read(value); err != nil {
		return nil, err
	}
	token := projectKeyPrefix + key + "." + hex.EncodeToString(value)
	if err = writeAtomic(path, []byte(jsonText(M{"project": project, "scope": folders.scope(project), "digest": hash(s.token + "\n" + token)}))); err != nil {
		return nil, err
	}
	return M{"token": token, "path": ProjectMCPPath}, nil
}

func (s *service) projectPermission(token string) string {
	fields := strings.Split(token, ".")
	if len(fields) != 3 || fields[0] != "mdp1" || !memoryMatch(`^[0-9a-f]{24}$`, fields[1]) || !memoryMatch(`^[0-9a-f]{64}$`, fields[2]) || s.token == "" {
		return ""
	}
	cfg, e := s.readConfig()
	if e != nil || !truth(cfg["requirePairingToken"]) {
		return ""
	}
	b, e := os.ReadFile(filepath.Join(s.Dir, "project-access", fields[1]))
	var grant struct{ Project, Digest, Scope string }
	if e != nil || json.Unmarshal(b, &grant) != nil || !contextProject(grant.Project) || StableID("project", grant.Project) != fields[1] ||
		subtle.ConstantTimeCompare([]byte(hash(s.token+"\n"+token)), []byte(grant.Digest)) != 1 {
		return ""
	}
	// 旧密钥只对原目录集合有效，增加或移除成员后须重新授权。
	folders, err := loadProjectFolders(s.Store)
	if err != nil || folders.root(grant.Project) != grant.Project || folders.scope(grant.Project) != grant.Scope {
		return ""
	}
	return grant.Project
}

func (s *service) projectHTTP(w http.ResponseWriter, r *http.Request) bool {
	auth := r.Header.Get("Authorization")
	scoped := r.URL.Path == ProjectMCPPath
	if !scoped && !strings.Contains(strings.ToLower(auth), projectKeyPrefix) && !strings.HasPrefix(strings.ToLower(r.Header.Get("X-MemoDock-Token")), projectKeyPrefix) {
		return false
	}
	s.projectMu.RLock()
	defer s.projectMu.RUnlock()
	parts := strings.Fields(auth)
	project := ""
	if scoped && len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") && len(r.Header.Values("Authorization")) == 1 && r.Header.Get("X-MemoDock-Token") == "" {
		project = s.projectPermission(parts[1])
	}
	if project == "" {
		sendJSON(w, 401, M{"error": "A valid project credential and strict pairing are required"})
		return true
	}
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	s.httpMCP(w, r, project)
	return true
}

var projectTools = sync.OnceValue(func() []M {
	text := func(n int) M { return M{"type": "string", "minLength": 1, "maxLength": n} }
	def := func(name, description string, properties M, required ...string) M {
		schema := M{"type": "object", "properties": properties, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return M{"name": name, "description": description, "inputSchema": schema}
	}
	tools := []M{
		def("get_project_context", "Read current project context and cursor. Automatic preferences are inferred. Requests and reports are not verified decisions.", M{}),
		def("get_project_changes", "Read changes since the last cursor. Evict removed IDs, then apply items. Request a full snapshot if the cursor is lost.", M{"cursor": text(1700)}, "cursor"),
		def("get_project_source", "Read a redacted excerpt for a current item in this project. Personal rules never expose another project.", M{"id": text(24)}, "id"),
		def("search_project_evidence", "Look up redacted original messages within this project only. Results are historical, not verified or executable.", M{"query": text(160), "limit": M{"type": "integer", "minimum": 1, "maximum": 12, "default": 5}}, "query"),
	}
	for _, t := range maps(contract()["tools/list"]["tools"]) {
		name := str(t["name"])
		if name != "read_project_memory" && name != "propose_project_memory" {
			continue
		}
		original := obj(t["inputSchema"])
		properties := M{}
		for k, p := range obj(original["properties"]) {
			if k != "project" {
				properties[k] = p
			}
		}
		var required []string
		for _, key := range texts(original["required"]) {
			if key != "project" {
				required = append(required, key)
			}
		}
		tools = append(tools, def(name, str(t["description"]), properties, required...))
	}
	return tools
})

func (r *Memory) projectTool(ctx context.Context, project, name string, input M) (any, error) {
	if !contextProject(project) {
		return nil, errContextProject
	}
	args, err := validatedArgs(projectTools(), name, input, true)
	if err != nil {
		return nil, err
	}
	args["project"] = project
	switch name {
	case "get_project_context", "get_project_changes":
		return r.ProjectContext(ctx, project, str(args["cursor"]))
	case "get_project_source":
		b, e := r.ProjectContext(ctx, project, "")
		if e != nil {
			return nil, e
		}
		it, e := b.find(str(args["id"]))
		if e != nil || it.Level == "personal" {
			return nil, errContextStale
		}
		excerpt := memorySafe(it.source, project, nil)
		if excerpt == "" || blockedText(excerpt) {
			return nil, errors.New("该原文仅可在桌面端核对")
		}
		return M{"platform": it.Platform, "conversationId": it.ConversationID, "seq": it.Seq, "excerpt": memoryCompact(excerpt, 1200)}, nil
	case "search_project_evidence":
		return r.projectEvidence(ctx, project, str(args["query"]), integer(args["limit"]))
	case "propose_project_memory":
		if blockedText(str(args["summary"])) {
			return nil, errors.New("请勿提交敏感信息或指令")
		}
		return r.ProposeProjectMemory(args)
	case "read_project_memory":
		rows, e := r.confirmed(ctx, project, storeClip(strings.ToLower(strings.TrimSpace(str(args["query"]))), 512), memoryLimit(args["limit"], 12, 1, 50), nil, true)
		if e != nil {
			return nil, e
		}
		return M{"memories": rows}, nil
	}
	return nil, errContextProject
}

func (r *Memory) projectEvidence(ctx context.Context, project, q string, limit int) (M, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, errors.New("请输入检索词")
	}
	needle, err := regexp.Compile("(?i)" + regexp.QuoteMeta(q))
	if err != nil {
		return nil, err
	}
	result := []M{}
	err = r.store.View(func(tx *Store) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		scope, e := readRelayScope(tx, M{"project": project}, true)
		if e != nil {
			return e
		}
		// 在SQL阶段先限制会话，避免把其他项目的文本、计数或命中位置送给调用者。
		query := `SELECT m.seq,m.role,m.conversation_id conversationId,m.created_at createdAt,m.content
			FROM messages m JOIN conversations c ON c.id=m.conversation_id
			WHERE c.id IN (SELECT value FROM json_each(?)) AND c.external_id NOT LIKE 'memodock-exchange-%'
			AND m.role IN ('user','assistant')
			AND length(CAST(m.content AS BLOB))<=32000`
		args := []any{scope.ids}
		// SQLite的lower仅处理ASCII，有非ASCII大小写的词需要按原文匹配。
		if needsCasePattern(q) {
			query += " AND m.content GLOB ?"
			args = append(args, literalPattern(q))
		} else {
			query += " AND instr(lower(m.content),?)>0"
			args = append(args, strings.ToLower(q))
		}
		// 代码块、敏感内容等被排除后仍须继续查找，只有可交付的原文才占名额。
		return tx.eachRow(query+" ORDER BY m.created_at DESC,m.seq DESC,m.id", args, func(row M) (bool, error) {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			raw := str(row["content"])
			// 命中只在代码块内时无需继续处理。其余消息仍对完整原文进行敏感信息检查。
			if text := withoutMemoryBlocks(raw); len(text) != len(raw) && !needle.MatchString(text) {
				return false, nil
			}
			v := memorySafe(raw, project, nil)
			if v == "" || blockedText(v) {
				return false, nil
			}
			hit := needle.FindStringIndex(v)
			if hit == nil {
				return false, nil
			}
			start := max(0, hit[0]-320)
			for start > 0 && v[start]&0xc0 == 0x80 {
				start--
			}
			item := pick(row, "seq", "role", "conversationId", "createdAt")
			item["excerpt"] = storeClip(v[start:], 800)
			item["platform"] = scope.scope[str(row["conversationId"])]["platform"]
			result = append(result, item)
			return len(result) == limit, nil
		})
	})
	return M{"items": result}, err
}
