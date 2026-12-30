package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var errLogGap = errors.New("日志疑似缺行、序号不连续或尾帧未写完")
var collectMeta = regexp.MustCompile(`(?is)<ADDITIONAL_METADATA>.*?</ADDITIONAL_METADATA>|<USER_SETTINGS_CHANGE>.*?</USER_SETTINGS_CHANGE>|<SYSTEM_MESSAGE>.*?</SYSTEM_MESSAGE>|</?USER_REQUEST>|\x{FFFC}`)
var collectHidden = regexp.MustCompile(`(?is)<EPHEMERAL_MESSAGE>.*?</EPHEMERAL_MESSAGE>|<HOOK_OUTPUT>.*?</HOOK_OUTPUT>`)
var collectReminder = regexp.MustCompile(`(?is)<system-reminder>.*?</system-reminder>`)
var workBuddyPrefix = regexp.MustCompile(`(?is)^\s*<system-reminder(?:\s+[^>]*)?>.*?</system-reminder\s*>`)
var workBuddyTag = regexp.MustCompile(`(?i)^<system-reminder(?:\s|>|$)`)
var workBuddyQuery = regexp.MustCompile(`(?i)^<(?:user_query|query)(?:\s+[^>]*)?>`)
var workBuddyQueryEnd = regexp.MustCompile(`(?i)</(?:user_query|query)\s*>`)
var collectClaudeHidden = regexp.MustCompile(`(?is)<local-command-caveat>.*?</local-command-caveat>|<task-notification>.*?</task-notification>`)
var collectBrowser = regexp.MustCompile(`(?is)<in-app-browser-context[^>]*>.*?</in-app-browser-context>`)
var collectRequest = regexp.MustCompile(`(?ms)^## My request:[ \t]*\r?\n(.*)$`)

const collectAbs = `(?:/|[A-Za-z]:[\\/])`

var collectRoot = regexp.MustCompile("(?m)^项目根路径[：:][ \\t]*`(" + collectAbs + "[^`\\r\\n]+)`[ \\t]*\\r?$")
var collectWorkspace = regexp.MustCompile("(?im)^(?:active workspace|Workspace Path|workspace root)[ \\t]*(?:is|:)[ \\t]*(?:[`\"](" + collectAbs + "[^\"`\\r\\n]+)[`\"]|(" + collectAbs + "[^\\s`\"<>]+))[ \\t]*\\r?$")

func pickText(values ...any) string {
	for _, v := range values {
		if x := str(v); x != "" {
			return x
		}
	}
	return ""
}
func pickValue(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}
func collectID(fields ...any) string {
	for _, v := range fields {
		switch n := v.(type) {
		case string:
			if n != "" {
				return n
			}
		case float64:
			return strconv.FormatFloat(n, 'f', -1, 64)
		case int, int64, json.Number:
			return fmt.Sprint(n)
		}
	}
	return ""
}
func collectTime(v any) string {
	switch x := v.(type) {
	case string:
		for _, format := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02"} {
			if t, e := time.Parse(format, strings.TrimSpace(x)); e == nil {
				return iso(t)
			}
		}
	case float64, int64, int, json.Number:
		n := num(x)
		if n <= 0 {
			return ""
		}
		if n <= 1e12 {
			n *= 1000
		}
		if n < 253402300800000 {
			return iso(time.UnixMilli(int64(n)))
		}
	}
	return ""
}
func collectTitle(raw, fallback string) string {
	raw = collectReminder.ReplaceAllString(collectMeta.ReplaceAllString(raw, ""), "")
	raw = strings.Join(strings.Fields(raw), " ")
	if raw == "" {
		return fallback
	}
	if r := []rune(raw); len(r) > 90 {
		return string(r[:90]) + "…"
	}
	return raw
}
func collectText(v any) string {
	if text, ok := v.(string); ok {
		return text
	}
	var chunks []string
	for _, item := range array(v) {
		m := obj(item)
		text := pickText(item, m["text"], m["content"])
		if strings.TrimSpace(text) != "" {
			chunks = append(chunks, text)
		}
	}
	return strings.Join(chunks, "\n")
}
func collectBlocks(raw any) (body, thought []string) {
	list := array(raw)
	if str(raw) != "" {
		list = []any{raw}
	}
	for _, v := range list {
		b := obj(v)
		switch strings.ToLower(str(b["type"])) {
		case "reasoning", "thinking":
			if t := strings.TrimSpace(pickText(b["text"], b["thinking"], b["content"])); t != "" {
				thought = append(thought, t)
			}
		case "", "text", "input_text", "output_text":
			if t := strings.TrimSpace(pickText(v, b["text"], b["content"])); t != "" {
				body = append(body, t)
			}
		}
	}
	return
}
func collectMessage(id, role, body, thought, ts string) M {
	m := M{"externalId": id, "role": role, "content": body}
	if ts != "" {
		m["createdAt"] = ts
	}
	if thought != "" {
		m["thinking"] = thought
	}
	return m
}

type collectChat struct {
	folders                                         []string
	agent, path, id, model, cwd, title, first, last string
	allowedBrain                                    string
	archive                                         string
	messages                                        []M
	bad                                             bool
}

func (c *collectChat) stamp(ts string) {
	if ts != "" {
		if c.first == "" {
			c.first = ts
		}
		c.last = ts
	}
}
func (c *collectChat) firstUser() string {
	var first string
	for _, m := range c.messages {
		if m["role"] != "user" {
			continue
		}
		text := str(m["content"])
		if first == "" {
			first = text
		}
		if c.agent != "codex" || !strings.HasPrefix(text, "Q: ") {
			return text
		}
	}
	return first
}

// WorkBuddy会把带属性的系统提示拼在问题之前。只提取用于展示的标题，保留原始消息。
func workBuddyText(raw string) string {
	text := strings.TrimSpace(raw)
	for {
		end := workBuddyPrefix.FindStringIndex(text)
		if end == nil {
			if workBuddyTag.MatchString(text) {
				return ""
			}
			return text
		}
		text = strings.TrimSpace(text[end[1]:])
	}
}

func workBuddyTitle(title string, messages []M) string {
	plain := func(raw string) string {
		text := workBuddyText(raw)
		if start := workBuddyQuery.FindStringIndex(text); start != nil {
			text = text[start[1]:]
			if end := workBuddyQueryEnd.FindStringIndex(text); end != nil {
				text = text[:end[0]]
			}
		}
		return strings.TrimSpace(text)
	}
	if name := plain(title); name != "" {
		return name
	}
	for _, msg := range messages {
		if msg["role"] == "user" {
			if text := plain(str(msg["content"])); text != "" {
				return text
			}
		}
	}
	return ""
}

// 只有与旧版首问自动生成的标题一致时才回填，用户手写的同名标签或示例代码必须保留。
func workBuddyStaleTitle(title string, messages []M) bool {
	if workBuddyTag.MatchString(title) {
		return true
	}
	if workBuddyQuery.MatchString(title) {
		for _, msg := range messages {
			if msg["role"] == "user" {
				if old := workBuddyText(str(msg["content"])); old != "" {
					return title == collectTitle(old, "")
				}
			}
		}
	}
	return false
}

func workBuddyWrapped(text string) bool {
	return workBuddyTag.MatchString(text) || workBuddyQuery.MatchString(text)
}

func workBuddyPreview(messages []M) string {
	for _, msg := range messages {
		body := str(msg["content"])
		if msg["role"] == "assistant" && body != "" && !workBuddyWrapped(body) {
			return storeClip(storeNorm(body), 180)
		}
	}
	return storeClip(storeNorm(workBuddyTitle("", messages)), 180)
}

func (c *collectChat) record(st fs.FileInfo, mtime float64) M {
	title := pickText(c.title, c.firstUser(), c.messages[0]["content"])
	if c.agent == "workbuddy" {
		title = workBuddyTitle(c.title, c.messages)
	}
	fallback := platformName(c.agent) + " " + c.id[:min(8, len(c.id))]
	return M{"workspaceFolders": c.folders, "platform": c.agent, "externalId": c.id, "title": collectTitle(title, fallback), "workspaceCwd": c.cwd, "model": c.model,
		"createdAt": pickText(c.first, collectBirth(st)), "updatedAt": pickText(c.last, iso(st.ModTime())),
		"sourcePath": c.path, "sourceMtimeMs": mtime, "sourceArchive": pickText(c.archive, "unknown"), "sourceKind": "agent_collector", "parseHadBadLines": c.bad, "messages": c.messages}
}
func (c *collectChat) lines(data []byte, visit func(M, int)) {
	visitCollectLines(c, bytes.SplitSeq(data, []byte("\n")), visit)
}

func visitCollectLines[T any](c *collectChat, lines iter.Seq[[]byte], visit func(T, int)) {
	n := -1
	for line := range lines {
		n++
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row *T
		if json.Unmarshal(line, &row) != nil || row == nil {
			c.bad = true
			continue
		}
		visit(*row, n)
	}
}
func (c *collectChat) parse(data []byte) error {
	switch c.agent {
	case "antigravity":
		return c.antigravity(data)
	case "codex":
		c.codex(data)
	case "deepseek_harness":
		return c.dsh(data)
	case "pi", "omp":
		return c.pi(data)
	case "trae_cn":
		return c.trae(data)
	case "doubao":
		return c.chatMarkdown(data)
	case "claude_code", "workbuddy":
		c.claude(data)
	case "qwen_work":
		if strings.HasPrefix(strings.ToLower(filepath.Base(c.path)), "mcp") {
			return nil
		}
		if strings.HasSuffix(c.path, ".jsonl") {
			c.claude(data)
		} else if len(data) > 0 {
			return c.localJSON(data)
		}
	default:
		return c.localJSON(data)
	}
	if len(c.messages) == 0 && c.bad {
		return errLogGap
	}
	return nil
}

func (c *collectChat) antigravity(data []byte) error {
	c.id = filepath.Base(agConversationDir(c.path))
	c.folders = nil
	mediaLog := c.path
	fullPath := filepath.Join(filepath.Dir(c.path), "transcript_full.jsonl")
	byStep := map[string]M{}
	byIndex := map[int]M{}
	if !agChunk(c.path) && c.path != fullPath && sourceRegular(fullPath) {
		full, err := os.ReadFile(fullPath)
		if err != nil {
			return err
		}
		count := func(d []byte) int {
			total := 0
			for l := range bytes.SplitSeq(d, []byte("\n")) {
				if len(bytes.TrimSpace(l)) > 0 {
					total++
				}
			}
			return total
		}
		if count(full) >= count(data) {
			data = full
			mediaLog = fullPath
		} else {
			c.lines(full, func(m M, n int) {
				byIndex[n] = m
				if key := collectID(m["step_index"]); key != "" {
					byStep[key] = m
				}
			})
		}
	}
	mediaOnly := 0
	c.lines(data, func(row M, n int) {
		step := collectID(row["step_index"])
		if len(array(row["truncated_fields"])) > 0 || strings.Contains(str(row["content"]), "<truncated ") || strings.Contains(str(row["thinking"]), "<truncated ") {
			full := byStep[step]
			if full == nil {
				full = byIndex[n]
			}
			if step == "" || full["step_index"] == nil || collectID(full["step_index"]) == step {
				for _, k := range []string{"content", "thinking"} {
					if v, ok := full[k]; ok {
						row[k] = v
					}
				}
			}
		}
		ts := str(row["created_at"])
		c.stamp(ts)
		raw := collectText(row["content"])
		// 无步骤号的旧记录按可见文本计数，补收纯附件时保持后续消息标识稳定。
		id := "step-" + collectID(step, len(c.messages)-mediaOnly)
		switch row["type"] {
		case "SYSTEM_MESSAGE":
			// 仅接受系统明确标记的项目目录，用户引用或模型回复中的路径不能用于归属。
			c.workspaceMessage(row, raw)
		case "USER_INPUT":
			if row["source"] != "USER_EXPLICIT" {
				return
			}
			text := strings.TrimSpace(collectHidden.ReplaceAllString(collectMeta.ReplaceAllString(raw, ""), ""))
			var media collectMedia
			for _, item := range maps(row["media"]) {
				text = media.antigravityUpload(mediaLog, text, item, c.allowedBrain)
			}
			if text == "" && len(media.files) > 0 {
				text = media.placeholder()
				mediaOnly++
				if step == "" {
					id = "step-media-" + strconv.Itoa(n)
				}
			}
			if text != "" {
				msg := collectMessage(id, "user", text, "", ts)
				if len(media.files) > 0 {
					msg["attachments"] = media.files
				}
				c.messages = append(c.messages, msg)
			}
		case "PLANNER_RESPONSE":
			if row["source"] != "MODEL" {
				return
			}
			c.model = pickText(row["model"], c.model)
			if text := strings.TrimSpace(raw); text != "" {
				c.messages = append(c.messages, collectMessage(id, "assistant", text, strings.TrimSpace(collectText(row["thinking"])), ts))
			}
		}
	})
	c.setWorkspaces(c.folders)
	if c.firstUser() == "" {
		c.messages = nil
		if c.bad {
			return errLogGap
		}
	}
	return nil
}

func collectCodexUser(raw string) string {
	t := strings.TrimSpace(raw)
	if strings.HasPrefix(t, "# Files mentioned by the user:") {
		match := collectRequest.FindStringSubmatch(t)
		if match == nil {
			return ""
		}
		t = strings.TrimSpace(match[1])
	}
	if t == "<image>" || t == "</image>" {
		return ""
	}
	for _, prefix := range []string{"<environment_context>", "<permissions instructions>", "# AGENTS.md instructions", "<INSTRUCTIONS>", "<user_action>", "<external_codex_apps_open_page>", "<in-app-browser-context", "<turn_aborted>", "<subagent_notification>", "<collaboration_mode>", "<skills_instructions>", "<user_instructions>", "<system-reminder>", "<task-notification>", "# Files mentioned by the user:", "<image "} {
		if strings.HasPrefix(t, prefix) {
			return ""
		}
	}
	const tag = "send_user_message_question_reply"
	if strings.HasPrefix(t, "<"+tag+">") {
		inner := strings.TrimSuffix(strings.TrimPrefix(t, "<"+tag+">"), "</"+tag+">")
		var answers []M
		if json.Unmarshal([]byte(inner), &answers) != nil {
			return ""
		}
		var lines []string
		for _, a := range answers {
			ans := pickText(strings.Join(texts(a["answers"]), ", "), a["answer"], a["response"])
			if ans != "" {
				if q := strings.TrimSpace(str(a["question"])); q != "" {
					ans = "Q: " + q + "\nA: " + ans
				}
				lines = append(lines, ans)
			}
		}
		return strings.Join(lines, "\n\n")
	}
	return strings.TrimSpace(collectBrowser.ReplaceAllString(collectReminder.ReplaceAllString(t, ""), ""))
}
func (c *collectChat) codex(data []byte) bool {
	return c.codexLines(bytes.SplitSeq(data, []byte("\n")))
}

func (c *collectChat) codexLines(lines iter.Seq[[]byte]) bool {
	var pending []string
	var fallback []M
	continuous := true
	forked := false
	imported, remaining, visible := false, 0, 0
	start := 0
	visitCollectLines(c, lines, func(row codexEvent, line int) {
		if line == 0 {
			start = integer(row.Ordinal)
			forked = row.Type == "session_meta" && (row.Payload.ForkedFromID != nil || row.Payload.MemoDockImport == true)
		}
		if row.Ordinal != float64(start+line) || (!forked && line > 0 && row.Type == "session_meta") {
			continuous = false
		}
		// 分叉日志会在自己的会话头之后保留父会话头，后者不能覆盖当前会话的ID和项目。
		if forked && line > 0 && row.Type == "session_meta" {
			return
		}
		p := row.Payload
		if line == 0 && forked {
			// 接力副本只采集在 Codex 中继续的内容，保留新线程 ID，跳过继承的来源元数据。
			if suffix, ok := strings.CutPrefix(str(p.Originator), importOrigin); ok {
				_, count, _ := strings.Cut(suffix, "-")
				remaining, _ = strconv.Atoi(count)
				imported, visible = remaining > 0, remaining
			}
		}
		if imported && line > 0 {
			// 每条导入正文后都有对应的可见事件，消费完这一对再接收新消息。
			// Codex 重存历史时可能只保留正文，两类记录须各自计数。
			if visible > 0 && row.Type == "event_msg" && (p.Type == "user_message" || p.Type == "agent_message") {
				visible--
				if visible == 0 {
					remaining = 0
				}
				return
			}
			if remaining > 0 {
				if row.Type == "response_item" && p.Type == "message" && (p.Role == "user" || p.Role == "assistant") {
					remaining--
				}
				return
			}
		}
		ts := row.Timestamp
		c.stamp(ts)
		switch row.Type {
		case "session_meta":
			c.id = pickText(p.SessionID, p.ID, c.id)
			c.cwd = pickText(p.CWD, c.cwd)
			c.model = pickText(c.model, p.Model)
		case "turn_context":
			c.cwd = pickText(c.cwd, p.CWD)
			c.model = pickText(p.Model, c.model)
		case "event_msg":
			if len(c.messages) > 0 {
				return
			}
			text := strings.TrimSpace(str(p.Message))
			role, prefix := "assistant", "ev-a-"
			if p.Type == "user_message" {
				role, prefix, text = "user", "ev-u-", collectCodexUser(text)
			} else if p.Type != "agent_message" {
				return
			}
			if text != "" {
				fallback = append(fallback, collectMessage(prefix+strconv.Itoa(len(fallback)), role, text, "", ts))
			}
		case "response_item":
			if p.Type == "reasoning" {
				for _, part := range maps(p.Summary) {
					if t := strings.TrimSpace(str(part["text"])); t != "" {
						pending = append(pending, t)
					}
				}
				return
			}
			role := p.Role
			if p.Type != "message" || role != "user" && role != "assistant" {
				return
			}
			var parts []string
			image := false
			var media collectMedia
			var imageName string
			for _, block := range maps(p.Content) {
				switch block["type"] {
				case "input_image", "image_url":
					image = true
					if role == "user" {
						raw := block["image_url"]
						media.codexImage(imageName, pickText(raw, obj(raw)["url"]))
						imageName = ""
					}
				case "input_text", "output_text", "text":
					text := strings.TrimSpace(str(block["text"]))
					if role == "user" {
						if text == "<image>" || strings.HasPrefix(text, "<image ") {
							image = true
						}
						imageName = media.codexText(text)
						text = collectCodexUser(text)
					}
					if text != "" {
						parts = append(parts, text)
					}
				}
			}
			if role == "user" && image && len(parts) == 0 {
				parts = append(parts, "[图片消息]")
			}
			if len(parts) == 0 && len(media.files) > 0 {
				parts = append(parts, media.placeholder())
			}
			if len(parts) == 0 {
				return
			}
			thought := ""
			if role == "assistant" {
				thought = strings.Join(pending, "\n\n")
			}
			pending = nil
			fallback = nil
			id := collectID(p.ID, "ord-"+collectID(row.Ordinal, len(c.messages)))
			item := collectMessage(id, role, strings.Join(parts, "\n"), thought, ts)
			if len(media.files) > 0 {
				item["attachments"] = media.files
			}
			c.messages = append(c.messages, item)
		}
	})
	if len(c.messages) == 0 {
		c.messages = fallback
	}
	return continuous
}

func (c *collectChat) claude(data []byte) {
	seen := map[string]M{}
	pending := map[string]string{}
	var summary string
	c.lines(data, func(row M, _ int) {
		c.id = pickText(row["sessionId"], c.id)
		c.cwd = pickText(c.cwd, row["cwd"])
		ts := str(row["timestamp"])
		c.stamp(ts)
		role := str(row["type"])
		if c.agent == "workbuddy" && role == "message" {
			role = str(row["role"])
			row["message"] = M{"id": row["id"], "content": row["content"]}
		}
		switch role {
		case "custom-title":
			c.title = pickText(strings.TrimSpace(str(row["customTitle"])), c.title)
			return
		case "summary":
			summary = pickText(summary, strings.TrimSpace(str(row["summary"])))
			return
		case "user", "assistant":
		default:
			return
		}
		if row["isMeta"] == true || row["isSidechain"] == true {
			return
		}
		msg := obj(row["message"])
		id := str(msg["id"])
		c.model = pickText(msg["model"], c.model)
		parts := maps(msg["content"])
		if text := str(msg["content"]); text != "" {
			parts = []M{{"type": "text", "text": text}}
		}
		var body, thought []string
		var media collectMedia
		for _, b := range parts {
			if c.agent == "claude_code" && role == "user" && (b["type"] == "image" || b["type"] == "document") {
				media.claudeBlock(b)
				continue
			}
			if b["type"] == "thinking" {
				if t := strings.TrimSpace(str(b["thinking"])); t != "" {
					thought = append(thought, t)
				}
				continue
			}
			if b["type"] != "text" && !(c.agent == "workbuddy" && (b["type"] == "input_text" || b["type"] == "output_text")) {
				continue
			}
			text := strings.TrimSpace(str(b["text"]))
			if role == "user" {
				text = strings.TrimSpace(collectClaudeHidden.ReplaceAllString(collectReminder.ReplaceAllString(text, ""), ""))
				if strings.HasPrefix(text, "<local-command") || strings.HasPrefix(text, "<command-") {
					continue
				}
			}
			if text != "" {
				body = append(body, text)
			}
		}
		content := strings.Join(body, "\n")
		if content == "" && len(media.files) > 0 {
			content = media.placeholder()
		}
		reason := strings.Join(thought, "\n")
		join := func(a, b string) string { return strings.TrimSpace(a + "\n\n" + b) }
		if role == "assistant" && id != "" {
			if prev := seen[id]; prev != nil {
				prev["content"] = join(str(prev["content"]), content)
				prev["thinking"] = join(str(prev["thinking"]), reason)
				return
			}
			reason = join(pending[id], reason)
			if content == "" {
				pending[id] = reason
				return
			}
			delete(pending, id)
		}
		if content == "" {
			return
		}
		item := collectMessage(collectID(row["uuid"], id, len(c.messages)), role, content, reason, ts)
		if len(media.files) > 0 {
			item["attachments"] = media.files
		}
		c.messages = append(c.messages, item)
		if role == "assistant" && id != "" {
			seen[id] = item
		}
	})
	c.title = pickText(c.title, summary)
	if len(c.messages) > 0 || c.agent == "claude_code" {
		return
	}
	c.lines(data, func(row M, _ int) {
		c.model = pickText(row["model"], c.model)
		c.title = pickText(c.title, row["title"])
		role := strings.ToLower(str(row["role"]))
		if role != "user" && role != "assistant" {
			return
		}
		ts := collectTime(pickValue(row["timestamp"], row["createdAt"]))
		c.stamp(ts)
		if content := strings.TrimSpace(collectText(row["content"])); content != "" {
			c.messages = append(c.messages, collectMessage(collectID(row["id"], len(c.messages)), role, content, strings.TrimSpace(pickText(row["thinking"], row["reasoning_content"])), ts))
		}
	})
}

func (c *collectChat) localJSON(data []byte) error {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("%w，JSON 未完整写入", errLogGap)
	}
	o := obj(root)
	rows := maps(root)
	c.model = str(o["model"])
	c.title = pickText(o["title"], o["name"])
	c.cwd = pickText(o["cwd"], o["workspace"])
	c.first = collectTime(pickValue(o["createdAt"], o["startTime"]))
	c.last = collectTime(pickValue(o["updatedAt"], o["lastUpdated"]))
	c.id = collectID(o["sessionId"], o["id"], c.id)
	c.archive = archiveMetadata(o)
	if len(rows) == 0 {
		rows = maps(o["messages"])
	}
	switch c.agent {
	case "gemini_cli":
		c.title = pickText(o["title"], o["summary"])
		c.cwd = pickText(o["cwd"], o["projectRoot"], o["workspace"])
		c.model = pickText(c.model, "gemini-cli")
	case "opencode":
		t := obj(o["time"])
		if archived, ok := t["archived"]; ok {
			c.archive = archiveTime(archived)
		}
		c.first = collectTime(pickValue(t["created"], o["createdAt"]))
		c.last = collectTime(pickValue(t["updated"], o["updatedAt"]))
		c.cwd = pickText(o["directory"], o["cwd"])
	case "qwen_work", "grok_bot":
		if len(rows) == 0 {
			rows = maps(pickValue(o["history"], o["turns"]))
		}
		if c.agent == "grok_bot" {
			c.id = collectID(o["sessionId"], o["id"], o["conversationId"], c.path)
			c.model = pickText(c.model, "grok")
			if len(rows) == 0 {
				rows = maps(o["responses"])
			}
		} else {
			c.model = pickText(c.model, "qwen")
		}
	}
	for i, m := range rows {
		if c.agent == "grok_bot" && obj(m["response"]) != nil {
			m = obj(m["response"])
		}
		role := strings.ToLower(pickText(m["role"], m["sender"], m["type"]))
		if c.agent == "gemini_cli" {
			role = strings.ToLower(pickText(m["type"], m["role"]))
		}
		switch role {
		case "user", "assistant":
		case "human":
			if c.agent != "qwen_work" && c.agent != "grok_bot" {
				continue
			}
			role = "user"
		case "gemini", "model", "qwen", "grok":
			if c.agent == "opencode" || role == "gemini" && c.agent != "gemini_cli" || role == "qwen" && c.agent != "qwen_work" || role == "grok" && c.agent != "grok_bot" {
				continue
			}
			role = "assistant"
		default:
			continue
		}
		content, thinking := "", ""
		ts := collectTime(pickValue(m["timestamp"], m["createdAt"], m["created_at"], m["createTime"]))
		if c.agent != "opencode" {
			c.model = pickText(m["model"], c.model)
		}
		switch c.agent {
		case "gemini_cli":
			content = collectReminder.ReplaceAllString(collectText(m["content"]), "")
			thinking = str(m["thinking"])
			if thinking == "" {
				var thoughts []string
				for _, value := range array(m["thoughts"]) {
					part := obj(value)
					text := pickText(value, part["description"], part["text"])
					if subject := str(part["subject"]); subject != "" {
						text = "**" + subject + "**\n" + text
					}
					if text = strings.TrimSpace(text); text != "" {
						thoughts = append(thoughts, text)
					}
				}
				thinking = strings.Join(thoughts, "\n\n")
			}
		case "opencode":
			content = collectText(m["content"])
			thinking = str(m["thinking"])
			ts = collectTime(pickValue(m["createdAt"], m["timestamp"]))
		default:
			raw := pickValue(m["content"], m["parts"], m["text"])
			if c.agent == "grok_bot" && raw == nil {
				raw = m["message"]
			}
			body, thought := collectBlocks(raw)
			if extra := strings.TrimSpace(pickText(m["thinking"], m["reasoning_content"], m["reasoning"])); extra != "" {
				thought = append(thought, extra)
			}
			content = strings.Join(body, "\n")
			thinking = strings.Join(thought, "\n\n")
		}
		if content = strings.TrimSpace(content); content != "" {
			c.messages = append(c.messages, collectMessage(collectID(m["id"], m["responseId"], i), role, content, strings.TrimSpace(thinking), ts))
		}
	}
	if c.agent == "opencode" && len(c.messages) == 0 {
		return c.openCodeParts()
	}
	return nil
}

func (c *collectChat) openCodeParts() error {
	if !filepath.IsLocal(c.id) || filepath.Base(c.id) != c.id || c.id == "." {
		return errors.New("无效的 OpenCode 会话标识")
	}
	dir := filepath.Dir(c.path)
	var root string
	var messages []fs.DirEntry
	for _, candidate := range []string{filepath.Dir(filepath.Dir(dir)), filepath.Dir(dir)} {
		entries, e := os.ReadDir(filepath.Join(candidate, "message", c.id))
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		root = candidate
		messages = entries
		break
	}
	read := func(folder string, entry fs.DirEntry) M {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			return nil
		}
		raw, e := os.ReadFile(filepath.Join(folder, entry.Name()))
		var result M
		if e != nil || json.Unmarshal(raw, &result) != nil {
			c.bad = true
			return nil
		}
		return result
	}
	for _, entry := range messages {
		m := read(filepath.Join(root, "message", c.id), entry)
		role := strings.ToLower(str(m["role"]))
		if role != "user" && role != "assistant" {
			continue
		}
		id := collectID(m["id"], strings.TrimSuffix(entry.Name(), ".json"))
		if !filepath.IsLocal(id) || id == "." || filepath.Base(id) != id {
			return errors.New("无效的 OpenCode 消息标识")
		}
		ts := collectTime(pickValue(obj(m["time"])["created"], m["createdAt"]))
		if ts == "" {
			if info, e := entry.Info(); e == nil {
				ts = iso(info.ModTime())
			}
		}
		body := strings.TrimSpace(str(m["content"]))
		var thought []string
		if body == "" {
			folder := filepath.Join(root, "part", id)
			parts, e := os.ReadDir(folder)
			if e != nil && !errors.Is(e, fs.ErrNotExist) {
				return e
			}
			var blocks []M
			for _, p := range parts {
				if b := read(folder, p); b != nil {
					blocks = append(blocks, b)
				}
			}
			texts, reasons := collectBlocks(blocks)
			body = strings.Join(texts, "\n")
			thought = reasons
		}
		if body != "" {
			c.messages = append(c.messages, collectMessage(id, role, body, strings.Join(thought, "\n\n"), ts))
		}
	}
	slices.SortStableFunc(c.messages, func(a, b M) int { return strings.Compare(str(a["createdAt"]), str(b["createdAt"])) })
	if c.bad && len(c.messages) == 0 {
		return errLogGap
	}
	return nil
}
