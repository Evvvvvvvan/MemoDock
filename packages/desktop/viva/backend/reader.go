package backend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

func (s *service) documentPreview(name, encoded string) (M, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".txt" && ext != ".md" {
		return nil, errors.New("请选择 .md 或 .txt 文档")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if len(data) > 2<<20 {
		return nil, errors.New("文档超过 2 MiB，请拆分后导入")
	}
	if err != nil || !utf8.Valid(data) {
		return nil, errors.New("文档无法按 UTF-8 读取，请转换编码后重试")
	}
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(string(data), "\ufeff"))
	if strings.ContainsRune(text, 0) {
		return nil, errors.New("文档包含二进制内容，请选择 UTF-8 文本")
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("文档没有可导入的正文")
	}
	id := "document-sha256-" + hash(text)
	prior, err := s.One("SELECT id,title FROM conversations WHERE platform='custom' AND external_id=?", id)
	if err != nil {
		return nil, err
	}
	if prior != nil {
		return M{"existing": prior["id"], "title": prior["title"]}, nil
	}
	format := "纯文本"
	if ext == ".md" {
		format = "Markdown"
	}
	var messages []M
	for units := utf16.Encode([]rune(text)); len(units) > 0; {
		end := min(4096, len(units))
		if end < len(units) {
			for i := end - 1; i > 2048; i-- {
				if units[i] == '\n' {
					end = i + 1
					break
				}
			}
			if utf16.IsSurrogate(rune(units[end-1])) && units[end-1] < 0xdc00 {
				end--
			}
		}
		part := string(utf16.Decode(units[:end]))
		units = units[end:]
		length, run := 3, 0
		for _, c := range part {
			if c == '~' {
				run++
				length = max(length, run+1)
			} else {
				run = 0
			}
		}
		fence := strings.Repeat("~", length)
		n := len(messages) + 1
		messages = append(messages, M{"externalId": fmt.Sprintf("part-%d", n), "role": "assistant", "content": fmt.Sprintf("本地文档 · 第 %d 段\n\n%stext\n%s\n%s", n, fence, part, fence)})
	}
	conv := M{"externalId": id, "platform": "custom", "title": name, "tags": []string{"本地文档"}, "messages": messages}
	return M{"text": text, "format": format, "archive": M{"format": "memodock-backup", "conversations": []M{conv}}}, nil
}

func excerptTurn(text string, limit int, marker string) string {
	if memoryLen(text) <= limit {
		return text
	}
	n := limit - memoryLen(marker)
	if n <= 0 {
		return "…"
	}
	units := utf16.Encode([]rune(text))
	head, tail := (n+1)/2, len(units)-n/2
	if units[head-1] >= 0xd800 && units[head-1] < 0xdc00 {
		head--
	}
	if tail < len(units) && units[tail] >= 0xdc00 && units[tail] < 0xe000 {
		tail++
	}
	return string(utf16.Decode(units[:head])) + marker + string(utf16.Decode(units[tail:]))
}

func (s *service) continueReader(opts M) (M, error) {
	conv, err := s.Conversation(str(opts["id"]))
	if err != nil {
		return nil, err
	}
	if conv == nil || conv["syncedAt"] != opts["syncedAt"] {
		return nil, errors.New("原文已变化，请刷新后重新选择")
	}
	if opts["selected"] != nil {
		wanted := map[int]bool{}
		for _, i := range array(opts["selected"]) {
			wanted[integer(i)] = true
		}
		if len(wanted) == 0 {
			return nil, errors.New("请选择有效消息")
		}
		for _, m := range maps(conv["messages"]) {
			delete(wanted, integer(m["seq"]))
		}
		if len(wanted) > 0 {
			return nil, errors.New("请选择有效消息")
		}
	}
	return continuation(conv, opts), nil
}
func continuation(conv, opts M) M {
	all := maps(conv["messages"])
	var turns []M
	label := "最近"
	if opts["selected"] != nil {
		label = "自选"
		wanted := map[int]bool{}
		for _, i := range array(opts["selected"]) {
			wanted[integer(i)] = true
		}
		for _, m := range all {
			if wanted[integer(m["seq"])] {
				turns = append(turns, m)
			}
		}
	} else {
		count := integer(opts["maxMessages"])
		if count == 0 {
			count = 12
		}
		turns = all[max(0, len(all)-min(100, max(2, count))):]
	}
	const overhead = 7
	start, budget := len(turns), 16000
	for start > 0 {
		cost := overhead + min(80, memoryLen(str(turns[start-1]["content"])))
		if cost > budget {
			break
		}
		budget -= cost
		start--
	}
	turns = turns[start:]
	// 在截取首尾前遮盖整个字段，避免截断凭据前缀后漏出后半段。
	masked := 0
	protect := func(value string) string {
		text, n := maskSecrets(value)
		masked += n
		return text
	}
	contents := make([]string, len(turns))
	lengths := make([]int, len(turns))
	for i, m := range turns {
		contents[i] = protect(str(m["content"]))
		lengths[i] = memoryLen(contents[i])
	}
	sort.Ints(lengths)
	available, limit := 16000-overhead*len(turns), 3500
	for i, n := range lengths {
		share := available / (len(turns) - i)
		if n > share {
			limit = min(limit, share)
			break
		}
		available -= n
	}
	labels := map[string]string{"user": "【用户】", "assistant": "【助手】", "system": "【系统】"}
	blocks := []string{"", "### 历史对话摘录"}
	english := truth(opts["english"])
	marker := "\n…（中间已截断）…\n"
	if english {
		labels = map[string]string{"user": "[User]", "assistant": "[Assistant]", "system": "[System]"}
		blocks[1], marker = "### Earlier messages", "\n… [excerpt] …\n"
	}
	truncated := 0
	for i, m := range turns {
		content := contents[i]
		if memoryLen(content) > limit {
			truncated++
		}
		blocks = append(blocks, labels[str(m["role"])]+"\n"+excerptTurn(content, limit, marker))
	}
	note := fmt.Sprintf("%s%d条", label, len(turns))
	if start > 0 {
		note += fmt.Sprintf("，%d条较早消息因长度限制省略", start)
	}
	if truncated > 0 {
		note += fmt.Sprintf("，%d条已截断", truncated)
	}
	if english {
		note = fmt.Sprintf("%d included, %d skipped for length, %d shortened", len(turns), start, truncated)
	}
	platform := platformName(str(conv["platform"]))
	if model := str(conv["model"]); model != "" {
		platform += " (" + model + ")"
	}
	platform = protect(platform)
	title := protect(str(conv["title"]))
	if title == "" {
		title = "未命名对话"
		if english {
			title = "Untitled chat"
		}
	}
	updated := protect(str(conv["updatedAt"]))
	if updated == "" {
		updated = now()
	}
	header := []string{"下面是我此前在另一个AI平台上的历史对话上下文（由MemoDock记忆坞整理）。请先完整理解背景、已确认结论与约束，再接着继续协助我：", "- **来源平台**：" + platform, "- **对话标题**：" + title, "- **更新时间**：" + updated}
	dirLabel, linkLabel := "- **工作目录**：", "- **原始链接**："
	count := fmt.Sprintf("- **历史轮次**：共%d条消息（以下附%s）", len(all), note)
	if english {
		header = []string{"Here is the earlier conversation from MemoDock. Use the decisions and constraints as context for my next request.", "- **Source** " + platform, "- **Chat** " + title, "- **Updated** " + updated}
		dirLabel, linkLabel = "- **Project** ", "- **Original link** "
		count = fmt.Sprintf("- **Messages** %d in total (%s)", len(all), note)
	}
	// 保留模板生成的页眉边界，桌面编辑时只替换原样保留的页眉，不匹配用户正文里的同名字段。
	privateHeader := strings.Join(header, "\n") + "\n" + count
	if !truth(opts["hideSource"]) {
		if dir := str(conv["workspaceCwd"]); dir != "" {
			header = append(header, dirLabel+"`"+protect(dir)+"`")
		}
		if link := str(conv["url"]); link != "" {
			header = append(header, linkLabel+protect(link))
		}
	}
	header = append(header, count)
	blocks[0] = strings.Join(header, "\n")
	footer := "### 接下来请继续\n请基于以上上下文回答我接下来的问题或继续推进任务（如果已明白背景，先简短确认要点即可）。"
	goalHeading := "### 接下来的目标\n"
	if english {
		footer = "### Next step\nContinue from here. If the goal is unclear, briefly confirm the key points before proceeding."
		goalHeading = "### Next goal\n"
	}
	if goal := strings.TrimSpace(str(opts["userGoal"])); goal != "" {
		footer = goalHeading + protect(goal)
	}
	result := M{"prompt": strings.Join(append(blocks, footer), "\n\n") + "\n", "included": len(turns), "omitted": start, "truncated": truncated, "masked": masked}
	if blocks[0] != privateHeader {
		result["sourceHeader"], result["privateHeader"] = blocks[0]+"\n\n", privateHeader+"\n\n"
	}
	return result
}

func (s *service) agentPreview(method, name, encoded string) (M, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > 32<<20 || !utf8.Valid(data) {
		return nil, errors.New("无法读取会话文件")
	}
	c := collectChat{agent: "trae_cn", path: filepath.Base(name)}
	label := "Trae CN"
	if method == "doubaoPreview" {
		if len(data) > 2<<20 {
			return nil, errors.New("文档超过 2 MiB，请拆分后导入")
		}
		c.agent, label = "doubao", "Doubao"
	} else if method == "piPreview" {
		c.agent, label = "pi", "Pi CLI"
		// 拖入 JSONL 时没有来源选择，omp 的固定标题行可区分两种会话。
		var first struct{ Type string }
		if line, _, _ := bytes.Cut(data, []byte("\n")); json.Unmarshal(line, &first) == nil && first.Type == "title" {
			c.agent, label = "omp", "oh-my-pi"
		}
	} else if method == "ompPreview" {
		c.agent, label = "omp", "oh-my-pi"
	}
	if err := c.parse(data); err != nil {
		return nil, err
	}
	if len(c.messages) == 0 {
		return nil, errors.New("没有可读的问答正文")
	}
	title := collectTitle(pickText(c.title, c.firstUser()), name)
	conv := M{"externalId": c.id, "platform": c.agent, "title": title, "workspaceCwd": c.cwd, "model": c.model, "messages": c.messages}
	if c.first != "" {
		conv["createdAt"] = c.first
	}
	if c.last != "" {
		conv["updatedAt"] = c.last
	}
	var preview strings.Builder
	for _, line := range c.messages {
		if preview.Len() > 12000 {
			preview.WriteString("\n…")
			break
		}
		preview.WriteString(str(line["role"]) + "\n" + storeClip(str(line["content"]), 12000) + "\n\n")
	}
	return M{"text": preview.String(), "format": fmt.Sprintf("%s · %d", label, len(c.messages)),
		"conversationId": StableID(c.agent, c.id), "archive": M{"format": "memodock-backup", "conversations": []M{conv}}}, nil
}
