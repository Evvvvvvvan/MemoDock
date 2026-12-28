package backend

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// 协议描述由旧版服务的发现响应固定，工具参数校验和客户端发现共用同一份定义。
//
//go:embed mcp.json
var schema []byte
var contract = sync.OnceValue(func() map[string]M {
	var meta map[string]M
	if err := json.Unmarshal(schema, &meta); err != nil {
		panic(err)
	}
	obj(meta["initialize"]["serverInfo"])["version"] = version
	return meta
})

func toolArgs(name string, input M) (M, error) {
	return validatedArgs(maps(contract()["tools/list"]["tools"]), name, input, false)
}

func validatedArgs(tools []M, name string, input M, strict bool) (M, error) {
	var def M
	for _, tool := range tools {
		if tool["name"] == name {
			def = obj(tool["inputSchema"])
			break
		}
	}
	if def == nil {
		return nil, errors.New("未找到工具 " + name)
	}
	args := M{}
	if strict {
		for k := range input {
			if obj(def["properties"])[k] == nil {
				return nil, errors.New("项目模式不接受该参数")
			}
		}
	}
	for k, v := range obj(def["properties"]) {
		rule := obj(v)
		value, ok := input[k]
		if !ok {
			if d, ok := rule["default"]; ok {
				args[k] = d
			}
			continue
		}
		if k == "summary" {
			value = strings.TrimSpace(str(value))
		}
		valid := false
		switch rule["type"] {
		case "string":
			x, ok := value.(string)
			valid = ok && memoryLen(x) >= integer(rule["minLength"]) && (rule["maxLength"] == nil || memoryLen(x) <= integer(rule["maxLength"])) && (rule["enum"] == nil || slices.Contains(texts(rule["enum"]), x))
		case "integer", "number":
			x, ok := value.(float64)
			valid = ok && x == float64(int(x)) && (rule["minimum"] == nil || x >= num(rule["minimum"])) && (rule["maximum"] == nil || x <= num(rule["maximum"]))
		case "boolean":
			_, valid = value.(bool)
		case "array":
			x, ok := value.([]any)
			valid = ok && len(texts(x)) == len(x) && (rule["maxItems"] == nil || len(x) <= integer(rule["maxItems"]))
		}
		if !valid {
			return nil, errors.New("参数无效 " + k)
		}
		args[k] = value
	}
	for _, k := range texts(def["required"]) {
		if args[k] == nil {
			return nil, errors.New("缺少参数 " + k)
		}
	}
	if _, ok := args["platforms"]; ok {
		var p []string
		for _, a := range texts(args["platforms"]) {
			if a = strings.TrimSpace(a); platforms[a] != nil {
				p = append(p, a)
			}
		}
		if len(p) == 0 {
			delete(args, "platforms")
		} else {
			args["platforms"] = p
		}
	}
	return args, nil
}
func pick(src M, keys ...string) M {
	out := M{}
	for _, k := range keys {
		if v, ok := src[k]; ok && v != nil {
			out[k] = v
		}
	}
	return out
}
func (s *service) mcpSearch(args M) (M, error) {
	if truth(args["syncFirst"]) {
		if _, err := s.syncAgents(""); err != nil {
			fmt.Fprintln(os.Stderr, "同步未完成，继续检索已有归档", err)
		}
	}
	q := str(args["query"])
	if args["query"] == nil {
		q = str(args["q"])
	}
	list, err := s.Search(M{"q": q, "platform": str(args["platform"]), "limit": memoryLimit(args["limit"], 10, 1, 50), "starred": truth(args["starredOnly"])})
	if err != nil {
		return nil, err
	}
	items := []M{}
	for _, row := range maps(list["items"]) {
		item := pick(row, "id", "title", "updatedAt", "messageCount")
		item["platform"] = platformName(str(row["platform"]))
		if args["starredOnly"] != nil {
			item["preview"] = row["preview"]
		} else {
			item["platformId"] = row["platform"]
			for _, k := range []string{"matchedField", "snippet", "url", "workspaceCwd"} {
				if truth(row[k]) {
					item[k] = row[k]
				}
			}
		}
		items = append(items, item)
	}
	return M{"total": list["total"], "items": items}, nil
}
func (s *service) tool(ctx context.Context, name, caller string, args M, commit *func(bool)) (any, error) {
	switch name {
	case "recall":
		args["callerId"] = caller
		result, done, err := s.recall(ctx, args)
		*commit = done
		return result["formattedText"], err
	case "list_conversations":
		return s.Discovery(args)
	case "search_conversations", "list_recent_conversations":
		return s.mcpSearch(args)
	case "get_conversation", "get_continuation_context":
		id := str(args["conversationId"])
		c, err := s.Conversation(id)
		if err != nil {
			return nil, err
		}
		if c == nil {
			return nil, errors.New("未找到ID为 " + id + " 的对话")
		}
		if name == "get_continuation_context" {
			return continuation(c, args)["prompt"], nil
		}
		out := pick(c, "id", "title", "url", "model", "workspaceCwd")
		out["platform"] = platformName(str(c["platform"]))
		all := maps(c["messages"])
		out["totalMessages"] = len(all)
		start := integer(args["startIndex"])
		lo := min(len(all), start)
		messages := []M{}
		for _, msg := range all[lo:min(len(all), lo+integer(args["maxMessages"]))] {
			entry := pick(msg, "seq", "role", "createdAt", "content")
			if truth(args["includeThinking"]) && truth(msg["thinking"]) {
				entry["thinking"] = msg["thinking"]
			}
			attachments := []M{}
			for _, a := range maps(msg["attachments"]) {
				attachments = append(attachments, pick(a, "id", "filename", "mimeType", "localPath"))
			}
			entry["attachments"] = attachments
			messages = append(messages, entry)
		}
		out["messages"] = messages
		out["returnedRange"] = []int{start, start + len(messages) - 1}
		return out, nil
	case "search_attachments":
		res, err := s.Attachments(M{"q": args["query"], "limit": args["limit"]})
		return M{"count": len(array(res["items"])), "items": res["items"]}, err
	case "sync_and_stats":
		var summary M
		var err error
		if truth(args["runSync"]) {
			summary, err = s.syncAgents("")
			if err != nil {
				return nil, err
			}
		}
		stats, err := s.Stats()
		return M{"syncSummary": summary, "stats": stats}, err
	case "read_project_memory":
		return s.memory.ReadProjectMemory(ctx, args)
	case "propose_project_memory":
		return s.memory.ProposeProjectMemory(args)
	}
	return nil, errors.New("未找到工具")
}
func (s *service) mcpPrompt(args M) (string, error) {
	id, q := strings.TrimSpace(str(args["conversationId"])), strings.TrimSpace(str(args["query"]))
	var others []M
	if id == "" {
		limit := 1
		if q != "" {
			limit = 4
		}
		list, err := s.Search(M{"q": q, "platform": str(args["platform"]), "limit": limit})
		if err != nil {
			return "", err
		}
		rows := maps(list["items"])
		if len(rows) == 0 {
			if q == "" {
				return "MemoDock统一记忆库当前暂无历史对话。请先通过浏览器扩展同步网页对话、导入导出包，或执行本地Agent同步。", nil
			}
			return "在MemoDock统一记忆库中未检索到与“" + q + "”相关的历史对话。请尝试使用 `recall` 搭配同义词，或调用 `sync_and_stats` 先同步最新本地Agent记录。", nil
		}
		id = str(rows[0]["id"])
		others = rows[1:]
	}
	conv, err := s.Conversation(id)
	if err != nil {
		return "", err
	}
	if conv == nil {
		return "在MemoDock统一记忆库中未找到ID为 `" + id + "` 的历史对话。你可以先调用 `recall`、`search_conversations` 或 `list_recent_conversations` 获取可用对话ID。", nil
	}
	text := str(continuation(conv, M{"maxMessages": memoryLimit(args["maxMessages"], 12, 2, 40), "userGoal": args["userGoal"]})["prompt"])
	if len(others) > 0 {
		text += "\n### 其他相关历史对话参考\n如需进一步补充背景，可用 `get_conversation` 读取：\n"
		for _, m := range others {
			text += fmt.Sprintf("- [%s] %s（ID: `%s`，更新于 %s）\n", platformName(str(m["platform"])), m["title"], m["id"], m["updatedAt"])
		}
	}
	return text, nil
}
func (s *service) resource() (M, error) {
	stats, err := s.Stats()
	if err != nil {
		return nil, err
	}
	diagnose, err := s.Diagnose()
	if err != nil {
		return nil, err
	}
	tags, err := s.Tags()
	if err != nil {
		return nil, err
	}
	agents, err := s.Detect()
	if err != nil {
		return nil, err
	}
	return M{"stats": stats, "diagnose": diagnose, "topTags": tags[:min(20, len(tags))], "localAgents": agents}, nil
}

func rpcError(id any, code int, msg string) M {
	return M{"jsonrpc": "2.0", "id": id, "error": M{"code": code, "message": msg}}
}
func (s *service) rpc(ctx context.Context, req M, caller, project string) (M, func(bool)) {
	method, id, params := str(req["method"]), req["id"], obj(req["params"])
	if req["jsonrpc"] != "2.0" || method == "" {
		return rpcError(nil, -32600, "Invalid Request"), nil
	}
	if id == nil {
		return nil, nil
	}
	var result M
	var done func(bool)
	switch method {
	case "initialize":
		v := str(params["protocolVersion"])
		switch v {
		case "2024-10-07", "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			v = "2025-11-25"
		}
		result = pick(contract()[method], "capabilities", "serverInfo")
		result["protocolVersion"] = v
		if project != "" {
			b, err := s.memory.ProjectContext(ctx, project, "")
			if err != nil {
				return rpcError(id, -32603, "Unable to open project context"), nil
			}
			result["instructions"] = "MemoDock project session. Re-read get_project_context after changes. " + b.Prompt()
		}
	case "ping":
		result = M{}
	case "tools/list", "prompts/list", "resources/list":
		result = contract()[method]
		if project != "" {
			switch method {
			case "tools/list":
				result = M{"tools": projectTools()}
			case "prompts/list":
				result = M{"prompts": []M{{"name": "continue_project", "description": "Resume the bound project"}}}
			case "resources/list":
				result = M{"resources": []M{{"name": "project_context", "uri": "memodock://project/context", "mimeType": "application/json"}}}
			}
		}
	case "resources/templates/list":
		result = M{"resourceTemplates": []any{}}
	case "resources/read":
		if project != "" {
			if params["uri"] != "memodock://project/context" {
				return rpcError(id, -32002, "Resource not found"), nil
			}
			b, err := s.memory.ProjectContext(ctx, project, "")
			if err != nil {
				return rpcError(id, -32603, "Unable to open project context"), nil
			}
			result = M{"contents": []M{{"uri": "memodock://project/context", "mimeType": "application/json", "text": jsonText(b)}}}
			break
		}
		if params["uri"] != "memodock://stats" {
			return rpcError(id, -32002, "Resource not found"), nil
		}
		v, err := s.resource()
		if err != nil {
			return rpcError(id, -32603, err.Error()), nil
		}
		result = M{"contents": []M{{"uri": "memodock://stats", "mimeType": "application/json", "text": jsonText(v)}}}
	case "prompts/get":
		if project != "" {
			if params["name"] != "continue_project" || len(obj(params["arguments"])) > 0 {
				return rpcError(id, -32602, "Prompt not found"), nil
			}
			b, err := s.memory.ProjectContext(ctx, project, "")
			if err != nil {
				return rpcError(id, -32603, "Unable to open project context"), nil
			}
			result = M{"messages": []M{{"role": "user", "content": M{"type": "text", "text": b.Prompt()}}}}
			break
		}
		if params["name"] != "continue_from_memory" {
			return rpcError(id, -32602, "Prompt not found"), nil
		}
		text, err := s.mcpPrompt(obj(params["arguments"]))
		if err != nil {
			return rpcError(id, -32603, err.Error()), nil
		}
		result = M{"description": "MemoDock跨AI续聊上下文包", "messages": []M{{"role": "user", "content": M{"type": "text", "text": text}}}}
	case "tools/call":
		name := str(params["name"])
		var data any
		var err error
		if project != "" {
			start := time.Now()
			data, err = s.memory.projectTool(ctx, project, name, obj(params["arguments"]))
			for _, tool := range projectTools() {
				if tool["name"] == name {
					done = s.projectReceipt(project, caller, name, obj(params["arguments"]), data, start, err)
					break
				}
			}
		} else {
			var args M
			args, err = toolArgs(name, obj(params["arguments"]))
			if err == nil {
				start := time.Now()
				data, err = s.tool(ctx, name, caller, args, &done)
				// 全库仅在工具明确指定项目时归集，保留普通召回原有的送达回执。
				if p := str(args["project"]); contextProject(p) && (name == "read_project_memory" || name == "propose_project_memory") {
					done = s.projectReceipt(p, caller, "archive."+name, args, data, start, err)
				}
			}
		}
		result = M{}
		text, ok := data.(string)
		if err != nil {
			text = err.Error()
			result["isError"] = true
		} else if !ok {
			text = jsonText(data)
		}
		result["content"] = []M{{"type": "text", "text": text}}
	default:
		return rpcError(id, -32601, "Method not found"), nil
	}
	return M{"jsonrpc": "2.0", "id": id, "result": result}, done
}

var unsafeCaller = regexp.MustCompile(`[^a-zA-Z0-9._-]`)

func (s *service) httpMCP(w http.ResponseWriter, r *http.Request, project string) {
	caller := strings.Trim(strings.TrimPrefix(r.URL.Path, "/mcp"), "/")
	if project == "" && strings.Contains(caller, "/") {
		failHTTP(w, inputError{404, "Not found"})
		return
	}
	caller = unsafeCaller.ReplaceAllString(caller, "")
	if caller == "" {
		caller = "http-mcp"
	}
	caller = caller[:min(len(caller), 64)]
	if r.Method == "DELETE" {
		w.WriteHeader(200)
		return
	}
	if r.Method == "GET" {
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			sendJSON(w, 406, rpcError(nil, -32000, "Accept text/event-stream required"))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(200)
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
		return
	}
	if r.Method != "POST" {
		failHTTP(w, inputError{405, "Method not allowed"})
		return
	}
	if !strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		sendJSON(w, 415, rpcError(nil, -32000, "Content-Type application/json required"))
		return
	}
	var req M
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, rpcError(nil, -32700, "Parse error"))
		return
	}
	out, done := s.rpc(r.Context(), req, caller, project)
	if out == nil {
		w.WriteHeader(202)
		return
	}
	ok := sendJSON(w, 200, out)
	if done != nil {
		done(ok)
	}
}
func Stdio(dir, exe string, in io.Reader, out io.Writer) error {
	return runStdio(dir, exe, "", in, out)
}

func runStdio(dir, exe, project string, in io.Reader, out io.Writer) error {
	return serveStdio(dir, exe, project, in, out, false)
}

func serveStdio(dir, exe, project string, in io.Reader, out io.Writer, workspace bool) error {
	store, err := OpenStore(dir)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx := context.Background()
	s := newService(ctx, store, exe)
	caller := strings.TrimSpace(os.Getenv("MEMODOCK_CALLER_ID"))
	if caller == "" {
		caller = "stdio"
	}
	scanner := bufio.NewScanner(in)
	limit := 200 << 20
	if workspace {
		limit = 8 << 20
	}
	scanner.Buffer(make([]byte, 64<<10), limit)
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	var writes sync.Mutex
	var pending sync.WaitGroup
	var failed error
	slots := make(chan struct{}, 8)
	for scanner.Scan() {
		var req M
		parse := json.Unmarshal(scanner.Bytes(), &req)
		slots <- struct{}{}
		pending.Go(func() {
			defer func() { <-slots }()
			var res M
			var done func(bool)
			if parse != nil {
				res = rpcError(nil, -32700, "Parse error")
			} else if workspace {
				// 本机Stdio可能长期驻留，每次请求都按当前目录关联解析主项目。
				folders, err := loadProjectFolders(store)
				if err != nil {
					res = rpcError(req["id"], -32603, "Project unavailable")
				} else {
					res, done = s.workRPC(ctx, workAccess{Project: folders.root(project), Name: caller, Role: "agent"}, req)
				}
			} else {
				res, done = s.rpc(ctx, req, caller, project)
			}
			if res == nil {
				return
			}
			writes.Lock()
			if failed == nil {
				failed = encoder.Encode(res)
			}
			ok := failed == nil
			writes.Unlock()
			if done != nil {
				done(ok)
			}
		})
	}
	pending.Wait()
	return errors.Join(scanner.Err(), failed)
}
