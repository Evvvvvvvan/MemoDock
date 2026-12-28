package backend

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

//go:embed workspace/*
var workAssets embed.FS

func (s *service) serveWork(w http.ResponseWriter, r *http.Request, project string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	origin := "http://" + r.Host
	if r.TLS != nil {
		origin = "https://" + r.Host
	}
	if len(r.Header.Values("Origin")) > 1 || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin {
		http.Error(w, "Forbidden origin", 403)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/work/") {
		http.NotFound(w, r)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/work/")
	if action == "mcp" && r.Method != http.MethodPost {
		h.Set("Allow", http.MethodPost)
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == "GET" {
		switch action {
		case "":
			action = "index.html"
		case "app.css", "app.js", "index.html":
		default:
			http.NotFound(w, r)
			return
		}
		data, err := workAssets.ReadFile("workspace/" + action)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", mime.TypeByExtension(filepath.Ext(action)))
		w.Write(data)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(r.Header.Values("Authorization")) != 1 || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || r.Header.Get("X-MemoDock-Token") != "" {
		sendJSON(w, 401, M{"error": "Workspace credentials required"})
		return
	}
	if action == "login" {
		s.projectMu.RLock()
		defer s.projectMu.RUnlock()
	}
	a, ok := s.workPermission(project, parts[1], action == "login")
	if !ok {
		sendJSON(w, 401, M{"error": "访问凭据已失效，请重新连接"})
		return
	}
	if r.Header.Get("X-MemoDock-Shared") != "" && !a.team() {
		sendJSON(w, 403, M{"error": errWorkDenied.Error()})
		return
	}
	if action == "login" {
		token, e := s.owner(a.Project, 8*time.Hour)
		if e != nil {
			failHTTP(w, e)
			return
		}
		sendJSON(w, 200, M{"token": token})
		return
	}
	if a.Role == "agent" && action != "mcp" {
		sendJSON(w, 403, M{"error": errWorkDenied.Error()})
		return
	}
	if (action == "upload" || action == "deliver") && a.Role != "editor" && a.Role != "owner" {
		sendJSON(w, 403, M{"error": errWorkDenied.Error()})
		return
	}
	limit := int64(1 << 20)
	if action == "mcp" {
		limit = 8 << 20
	}
	if action == "upload" {
		limit = knowledgeLimit
	}
	if action == "deliver" {
		limit = artifactLimit
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if e != nil {
		sendJSON(w, 413, M{"error": "文件或请求超出限制"})
		return
	}
	// 网络读取期间不占用项目目录锁。上传完成后再次检查撤销、到期与项目范围。
	s.projectMu.RLock()
	defer s.projectMu.RUnlock()
	if current, valid := s.workPermission(project, parts[1], false); !valid || current != a {
		sendJSON(w, 401, M{"error": "访问凭据已失效，请重新连接"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	var result any
	var receipt func(bool)
	if action == "upload" || action == "deliver" {
		name, err := url.PathUnescape(r.Header.Get("X-File-Name"))
		if err != nil || !workFilename(name) {
			sendJSON(w, 400, M{"error": "无效文件名"})
			return
		}
		if action == "upload" {
			result, e = s.indexDocument(ctx, a.Project, name, "", a.Name, body, a.team())
		} else {
			result, e = s.putArtifact(a, name, body)
		}
	} else {
		var args M
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || json.Unmarshal(body, &args) != nil || args == nil {
			sendJSON(w, 400, M{"error": "Expected JSON object"})
			return
		}
		if action == "mcp" {
			response, done := s.workRPC(ctx, a, args)
			if response == nil {
				w.WriteHeader(202)
				return
			}
			ok := sendJSON(w, 200, response)
			if done != nil {
				done(ok)
			}
			return
		}
		start := time.Now()
		result, e = s.workAction(ctx, a, action, args)
		if action == "ask" {
			if a.team() {
				args["source"] = "shared"
			} else if args["team"] != nil {
				args["source"] = "federated"
			}
			receipt = s.projectReceipt(a.Project, a.Name, "context_search", args, result, start, e)
		}
	}
	status := http.StatusOK
	if e != nil {
		status = http.StatusBadRequest
		if errors.Is(e, errWorkDenied) {
			status, e = http.StatusForbidden, errWorkDenied
		} else if a.team() {
			e = errors.New("操作未完成，请检查文件、项目和共享权限")
		}
		result = M{"error": e.Error()}
	}
	delivered := sendJSON(w, status, result)
	if receipt != nil {
		receipt(delivered)
	}
}

func (s *service) workAction(ctx context.Context, a workAccess, action string, input M) (any, error) {
	project := a.Project
	id, offset := str(input["id"]), integer(input["offset"])
	switch action {
	case "info":
		info := M{"project": filepath.Base(project), "role": a.Role, "name": a.Name, "version": version}
		if a.Role == "owner" {
			info["path"] = project
			info["embedding"] = s.memory.embeddingEnabled(project)
		}
		return info, nil
	case "documents":
		return s.documents(project, a.team(), offset)
	case "chunk":
		return s.chunk(project, id, integer(input["part"]), a.team())
	case "artifacts":
		return s.artifacts(a, offset)
	case "download":
		return s.getArtifact(a, id)
	case "ask":
		if a.team() {
			return s.workTool(ctx, a, "context_search", input)
		}
		return s.ask(ctx, project, input)
	}
	if a.Role != "owner" {
		return nil, errWorkDenied
	}
	// 共享、审核和模型授权必须是明确的布尔值，不能把字符串或缺失值当成用户选择。
	switch action {
	case "share", "enable-embedding", "extract-config":
		if _, ok := input["enabled"].(bool); !ok {
			return nil, errWorkDenied
		}
	case "review":
		if _, ok := input["approve"].(bool); !ok {
			return nil, errWorkDenied
		}
	case "model":
		if _, ok := input["start"].(bool); !ok {
			return nil, errWorkDenied
		}
	}
	switch action {
	case "gaps":
		return s.gaps(project, str(input["state"]), offset)
	case "gap":
		return s.changeGap(project, id, integer(input["revision"]), str(input["action"]), str(input["answer"]))
	case "check":
		return s.checkGap(ctx, project, id)
	case "trace":
		return s.trace(project, input)
	case "map":
		return s.memory.graph(ctx, project, input)
	case "attachments":
		return s.projectAttachments(project, offset)
	case "index":
		return s.indexAttachment(ctx, project, id)
	case "remove":
		return M{"removed": true}, s.removeDocument(project, id)
	case "embed":
		n, e := s.memory.embedDocument(ctx, project, id)
		return M{"count": n}, e
	case "enable-embedding":
		enabled := input["enabled"] == true
		return M{"enabled": enabled}, s.memory.setEmbedding(ctx, project, enabled)
	case "source":
		return s.workSource(project, id, integer(input["seq"]))
	case "extract-config":
		return s.setExtraction(project, input)
	case "extract":
		return s.extractOnce(ctx, project, false)
	case "extraction":
		return s.extractionPanel(project)
	case "review":
		e := s.Transaction(func(tx *Store) error {
			_, err := writeRelay(tx, M{"type": "review", "ids": []string{id}, "project": project, "approve": input["approve"] == true})
			return err
		})
		return M{"reviewed": e == nil}, e
	case "learn":
		return s.learnRepository(ctx, project, input)
	case "members":
		return s.workMemberList(a)
	case "invite":
		return s.grantAccess(a, input)
	case "revoke":
		return M{"revoked": true}, s.revokeAccess(a, id)
	case "share":
		stmt := "UPDATE work_documents SET shared=? WHERE project=? AND id=? AND attachment=''"
		if input["type"] == "artifact" {
			stmt = "UPDATE work_artifacts SET shared=? WHERE project=? AND id=?"
		}
		n, e := s.Changes(stmt, input["enabled"] == true, project, id)
		if e == nil && n != 1 {
			e = errContextStale
		}
		return M{"updated": n}, e
	case "promote":
		return s.promote(ctx, project, input)
	case "tasks":
		return s.Query("SELECT id,title,agent,stage,updated FROM work_tasks WHERE project=? ORDER BY updated DESC LIMIT 50 OFFSET ?", project, max(0, offset))
	case "models":
		return s.modelStatus(), nil
	case "model":
		if input["confirm"] != true {
			return nil, errWorkDenied
		}
		return M{"requested": true}, s.modelAction(str(input["name"]), input["start"] == true)
	case "task-create":
		return s.createTask(ctx, project, input)
	case "task":
		return s.task(project, id)
	case "task-action":
		return s.advanceTask(ctx, project, input)
	case "task-diff":
		return s.taskDiff(ctx, project, id)
	case "task-preview":
		task, e := s.task(project, id)
		if e != nil {
			return nil, e
		}
		return s.commitPreview(ctx, project, task)
	case "task-stop":
		return M{"stopping": true}, s.cancelTask(project, id)
	}
	return nil, errWorkDenied
}

func (s *Store) workSource(project, id string, seq int) (M, error) {
	var out M
	err := s.View(func(tx *Store) error {
		scope, e := readRelayScope(tx, M{"project": project}, true)
		if e != nil {
			return e
		}
		if scope.scope[id] == nil {
			return errContextStale
		}
		row, e := tx.One(`SELECT m.content,m.role,c.title,c.platform,m.created_at createdAt
			FROM messages m JOIN conversations c ON m.conversation_id=c.id WHERE c.id=? AND m.seq=?`, id, seq)
		if e != nil {
			return e
		}
		if row == nil {
			return errContextStale
		}
		text, _ := maskSecrets(str(row["content"]))
		row["content"] = memoryClip(text, 24000)
		out = row
		return nil
	})
	return out, err
}

func (s *Store) extractionPanel(project string) (M, error) {
	cfg, err := s.extractionSettings(project)
	if err != nil {
		return nil, err
	}
	status, err := s.One("SELECT updated,processed,proposed,reason FROM work_runs WHERE project=?", project)
	if err != nil {
		return nil, err
	}
	scope, e := readRelayScope(s, M{"project": project}, true)
	if e != nil {
		return nil, e
	}
	for _, item := range scope.proposals {
		row, err := scope.original(s, str(item["messageId"]))
		if err != nil {
			return nil, err
		}
		item["current"] = row != nil && item["stamp"] == memoryStamp(row)
		item["seq"] = row["seq"]
	}
	return M{"settings": cfg, "enabled": s.extractionCurrent(cfg), "last": status, "review": scope.proposals}, nil
}

// 明确发布为独立知识副本，后续撤销访问或移除原文不会悄悄改写已共享内容。
func (s *service) promote(ctx context.Context, project string, input M) (M, error) {
	memory, e := s.memory.confirmed(ctx, project, "", 10000, nil, true)
	if e != nil {
		return nil, e
	}
	for _, v := range memory {
		if v["conversationId"] == input["id"] && integer(v["seq"]) == integer(input["seq"]) && v["summary"] == input["text"] {
			return s.indexDocument(ctx, project, "MemoDock-"+storeClip(str(v["conversationId"]), 10)+".md", "", "memory", []byte(str(v["summary"])), true)
		}
	}
	return nil, errContextStale
}
