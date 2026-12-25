package backend

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (s *service) api(w http.ResponseWriter, r *http.Request, route string, body M, data []byte) (any, error) {
	q := r.URL.Query()
	switch route {
	case "GET /api/entitlements":
		return entitlements, nil
	case "GET /api/recall/activity":
		limit := 50
		if q.Get("limit") != "" {
			limit = integer(q.Get("limit"))
		}
		items, err := s.memory.Activity(limit)
		return M{"items": items}, err
	case "GET /api/platforms":
		return M{"platforms": platformList}, nil
	case "GET /api/tags":
		tags, err := s.Tags()
		return M{"tags": tags}, err
	case "GET /api/stats":
		stats, err := s.Stats()
		s.syncMu.Lock()
		defer s.syncMu.Unlock()
		return M{"stats": stats, "lastSync": s.lastSync}, err
	case "GET /api/diagnose":
		return s.Diagnose()
	case "POST /api/cleanup-orphans":
		res, err := s.Cleanup()
		if err == nil {
			res["ok"] = true
		}
		return res, err
	case "GET /api/agents/status":
		agents, err := s.Detect()
		return M{"agents": agents}, err
	case "GET /api/config":
		return M{"config": s.Config()}, nil
	case "PATCH /api/config":
		cfg, err := s.configure(body)
		return M{"config": cfg}, err
	case "GET /api/conversations", "GET /api/search":
		return s.Search(queryParams(q))
	case "POST /api/conversations/upsert":
		if err := s.images(r.Context(), body); err != nil {
			return nil, err
		}
		res, err := s.Upsert(body)
		if err != nil {
			return nil, err
		}
		s.broadcast(M{"type": "conversation_upserted", "conversationId": res["id"], "platform": body["platform"]})
		res["ok"] = true
		return res, nil
	case "POST /api/conversations/batch":
		if array(body["ids"]) == nil {
			return nil, bad("ids must be an array of conversation IDs")
		}
		ids := []string{}
		for _, id := range texts(body["ids"]) {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
		action, tag := str(body["action"]), strings.TrimSpace(str(body["tag"]))
		event := "conversation_upserted"
		switch action {
		case "delete":
			event = "conversation_deleted"
		case "star", "unstar":
		case "addTag":
			if tag == "" {
				return nil, bad("tag is required for addTag action")
			}
		default:
			return nil, bad("Invalid action; expected delete, star, unstar, or addTag")
		}
		n, err := s.Batch(action, ids, tag)
		if err == nil && n > 0 {
			s.broadcast(M{"type": event, "ids": ids})
		}
		return M{"ok": true, "action": action, "affected": n, "ids": ids}, err
	case "GET /api/attachments":
		return s.Attachments(queryParams(q))
	case "POST /api/sync/agents":
		a := strings.TrimSpace(str(body["agent"]))
		if body["agent"] != nil && body["agent"] != "" && !IsLocalAgent(a) {
			return nil, bad("不支持的本地Agent标识：" + a)
		}
		rescan, valid := body["rescan"].(bool)
		if body["rescan"] != nil && !valid || rescan && a == "" {
			return nil, bad("重扫需指定单个来源和布尔值 / Specify one agent and a boolean rescan flag")
		}
		summary, err := s.runAgentSync(a, rescan)
		return M{"summary": summary}, err
	case "POST /api/import":
		name, err := url.PathUnescape(r.Header.Get("X-MemoDock-Filename"))
		if name == "" || err != nil {
			name = "upload.json"
		}
		format := strings.ToLower(r.Header.Get("X-MemoDock-Format"))
		switch format {
		case "chatgpt", "claude", "deepseek", "gemini", "alma", "alma-link", "memodock":
		default:
			format = "auto"
		}
		summary, err := s.Import(name, format, data)
		if count := integer(summary["imported"]) + integer(summary["updated"]); count > 0 {
			s.broadcast(M{"type": "sync_completed", "totalSynced": count})
		}
		return M{"summary": summary}, err
	case "POST /api/export/zip":
		return nil, s.zip(w, r, body)
	case "POST /api/backup":
		backup, err := s.Backup()
		return M{"backup": backup}, err
	case "GET /api/backups":
		all, err := s.Backups()
		return M{"backups": all}, err
	case "POST /api/backups/restore":
		name := strings.TrimSpace(str(body["filename"]))
		if name == "" {
			return nil, bad("filename is required")
		}
		res, err := s.withSyncLock(func() (M, error) {
			return s.Restore(name)
		})
		if err != nil {
			if strings.HasPrefix(err.Error(), "未找到备份文件") {
				return nil, inputError{404, err.Error()}
			}
			return nil, bad(err.Error())
		}
		s.memory.Reset()
		s.broadcast(M{"type": "backup_restored", "restoredFrom": res["restoredFrom"]})
		return res, nil
	case "POST /api/rebuild-index":
		n, err := s.RebuildIndex()
		return M{"indexedConversations": n}, err
	case "POST /api/mcp/test-search":
		return s.mcpSearch(body)
	case "GET /api/mcp-config":
		return s.mcpConfig(q.Get("transport")), nil
	case "POST /api/mcp/install", "POST /api/mcp/uninstall":
		res, err := s.install(body, route == "POST /api/mcp/uninstall")
		if err != nil {
			return nil, bad(err.Error())
		}
		return res, nil
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/api/attachments/"); ok && r.Method == "GET" && !strings.Contains(id, "/") {
		return nil, s.file(w, r, id)
	}
	if suffix, ok := strings.CutPrefix(r.URL.Path, "/api/conversations/"); ok && suffix != "" {
		id, sub, _ := strings.Cut(suffix, "/")
		return s.conversationRoute(w, r.Method+" "+sub, id, body, q)
	}
	return nil, inputError{404, "Not found"}
}

func (s *service) conversationRoute(w http.ResponseWriter, route, id string, patch M, q url.Values) (any, error) {
	missing := inputError{404, "Conversation not found"}
	ev := M{"type": "conversation_upserted", "conversationId": id}
	switch route {
	case "DELETE ":
		ok, err := s.Delete(id)
		if !ok && err == nil {
			sendJSON(w, 404, M{"ok": false})
			return nil, nil
		}
		if ok {
			s.broadcast(M{"type": "conversation_deleted", "conversationId": id})
		}
		return M{"ok": ok}, err
	case "PATCH ", "PATCH tags":
		if route == "PATCH tags" {
			patch = M{"tags": texts(patch["tags"])}
		}
		if v, ok := patch["title"]; ok && strings.TrimSpace(str(v)) == "" {
			return nil, bad("title must be a non-empty string")
		}
		if v, ok := patch["starred"]; ok {
			if _, valid := v.(bool); !valid {
				return nil, bad("starred must be a boolean")
			}
		}
		if v, ok := patch["tags"]; ok && array(v) == nil {
			return nil, bad("tags must be an array of strings")
		}
		updated, err := s.Update(id, patch)
		if err != nil {
			return nil, err
		}
		if updated == nil {
			return nil, missing
		}
		ev["platform"] = updated["platform"]
		s.broadcast(ev)
		if route == "PATCH tags" {
			return M{"id": id, "tags": updated["tags"]}, nil
		}
		return M{"ok": true, "conversation": updated}, nil
	case "POST star":
		starred, err := s.ToggleStar(id)
		if err != nil {
			return nil, err
		}
		if starred == nil {
			return nil, missing
		}
		s.broadcast(ev)
		return M{"id": id, "starred": *starred}, nil
	case "GET matches":
		found, err := s.One("SELECT 1 FROM conversations WHERE id=?", id)
		if err != nil {
			return nil, err
		}
		if found == nil {
			return nil, missing
		}
		seqs, err := s.Matches(id, q.Get("q"))
		return M{"id": id, "q": q.Get("q"), "seqs": seqs}, err
	case "GET ", "GET continue-prompt", "GET markdown":
		conv, err := s.Conversation(id)
		if err != nil {
			return nil, err
		}
		if conv == nil {
			return nil, missing
		}
		switch route {
		case "GET markdown":
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+url.PathEscape(str(conv["title"]))+`.md"`)
			io.WriteString(w, ExportMarkdown(conv))
			return nil, nil
		case "GET continue-prompt":
			var selected []int
			for _, v := range strings.Split(q.Get("seqs"), ",") {
				if i, e := strconv.Atoi(strings.TrimSpace(v)); e == nil && i >= 0 {
					selected = append(selected, i)
				}
			}
			opts := M{"maxMessages": integer(q.Get("maxMessages")), "userGoal": q.Get("goal")}
			if len(selected) > 0 {
				opts["selected"] = selected
			}
			return M{"prompt": continuation(conv, opts)["prompt"]}, nil
		default:
			return M{"conversation": conv}, nil
		}
	}
	return nil, inputError{404, "Not found"}
}

var entitlements = M{"account": nil, "plan": "free_all_access", "planLabel": "全功能解锁免费版 · 100%本地运行", "billingEnabled": false, "localOnly": true,
	"capabilities": M{"unlimitedHistory": true, "crossSessionRecall": true, "streamableHttpMcp": true, "stdioMcp": true, "allPlatformsSync": true, "losslessBackupExport": true, "thinkingIndexing": true, "pairingSecurity": true},
	"upgradeHint":  "当前阶段全部核心功能免费开放，后期支持可选账号登录与加密云同步扩展。"}

var platformList = []M{platforms["chatgpt"], platforms["claude"], platforms["gemini"], platforms["deepseek"], platforms["kimi"], platforms["doubao"], platforms["qwen"], platforms["yuanbao"], platforms["grok"], platforms["perplexity"], platforms["aistudio"], platforms["poe"], platforms["coze"], platforms["chatglm"], platforms["google_ai_mode"], platforms["antigravity"], platforms["codex"], platforms["claude_code"], platforms["gemini_cli"], platforms["cursor"], platforms["opencode"], platforms["deepseek_harness"], platforms["workbuddy"], platforms["zcode"], platforms["qwen_work"], platforms["hermes"], platforms["pi"], platforms["omp"], platforms["trae_cn"], platforms["grok_bot"], platforms["custom"]}

func Platforms() []M { return platformList }
