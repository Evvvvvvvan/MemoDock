package backend

import (
	"html"
	"regexp"
	"strings"
)

var importPrompt = regexp.MustCompile(`(?i)^(?:Prompted\s+|提示了[\s：:]+|向\s*Gemini\s*提问[\s：:]*|输入了提示[\s：:]*|已提示[\s：:]*)`)
var importTags = regexp.MustCompile(`(?s)<[^>]+>`)
var importBreak = regexp.MustCompile(`(?i)<br\s*/?>`)
var importTable = regexp.MustCompile(`(?is)<table[^>]*>.*?</table>`)
var importRow = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
var importCell = regexp.MustCompile(`(?is)<t[hd][^>]*>(.*?)</t[hd]>`)
var importCode = regexp.MustCompile(`(?is)<pre([^>]*)>\s*<code([^>]*)>(.*?)</code>\s*</pre>`)
var importLang = regexp.MustCompile(`(?i)(?:language|lang)-([a-z0-9_+#.-]+)`)
var importAnchor = regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']+)["'][^>]*>(.*?)</a>`)
var importHeading = regexp.MustCompile(`(?is)<h([1-6])[^>]*>(.*?)</h[1-6]>`)
var importSpace = regexp.MustCompile(`\n{3,}`)
var importInline = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile(`(?is)<li\b[^>]*>\s*(.*?)\s*</li>`), "- $1\n"},
	{regexp.MustCompile(`(?is)<(?:b|strong)\b[^>]*>(.*?)</(?:b|strong)>`), "**$1**"},
	{regexp.MustCompile(`(?is)<(?:i|em)\b[^>]*>(.*?)</(?:i|em)>`), "*$1*"},
	{regexp.MustCompile(`(?is)<code\b[^>]*>(.*?)</code>`), "`$1`"},
	{importBreak, "\n"}, {regexp.MustCompile(`(?i)</p>`), "\n\n"}, {regexp.MustCompile(`(?i)</div>`), "\n"}, {importTags, ""},
}

func importTableText(raw string) string {
	var rows [][]string
	width := 0
	for _, row := range importRow.FindAllStringSubmatch(raw, -1) {
		var cells []string
		for _, match := range importCell.FindAllStringSubmatch(row[1], -1) {
			cell := importTags.ReplaceAllString(importBreak.ReplaceAllString(match[1], " "), "")
			cells = append(cells, strings.ReplaceAll(strings.Join(strings.Fields(cell), " "), "|", "\\|"))
		}
		if len(cells) > 0 {
			width = max(width, len(cells))
			rows = append(rows, cells)
		}
	}
	if len(rows) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\n")
	for i, row := range rows {
		for len(row) < width {
			row = append(row, "")
		}
		out.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if i == 0 {
			out.WriteString("|" + strings.Repeat(" --- |", width) + "\n")
		}
	}
	out.WriteString("\n")
	return out.String()
}

func importGeminiText(raw string) string {
	// 单独处理代码段，避免正文格式转换改变代码中的标签、缩进及实体。
	var output strings.Builder
	write := func(text string) {
		text = importTable.ReplaceAllStringFunc(text, importTableText)
		text = importAnchor.ReplaceAllStringFunc(text, func(anchor string) string {
			parts := importAnchor.FindStringSubmatch(anchor)
			href := strings.TrimSpace(parts[1])
			label := strings.Join(strings.Fields(importTags.ReplaceAllString(parts[2], "")), " ")
			lower := strings.ToLower(href)
			if label == "" || label == href {
				return href
			}
			if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
				return "[" + label + "](" + href + ")"
			}
			return label
		})
		text = importHeading.ReplaceAllStringFunc(text, func(h string) string {
			parts := importHeading.FindStringSubmatch(h)
			return "\n" + strings.Repeat("#", integer(parts[1])) + " " + strings.TrimSpace(importTags.ReplaceAllString(parts[2], "")) + "\n\n"
		})
		for _, rule := range importInline {
			text = rule.pattern.ReplaceAllString(text, rule.replacement)
		}
		output.WriteString(strings.ReplaceAll(html.UnescapeString(text), "\u00a0", " "))
	}
	last := 0
	for _, p := range importCode.FindAllStringSubmatchIndex(raw, -1) {
		write(raw[last:p[0]])
		lang := ""
		if m := importLang.FindStringSubmatch(raw[p[2]:p[5]]); m != nil {
			lang = m[1]
		}
		code := html.UnescapeString(importTags.ReplaceAllString(raw[p[6]:p[7]], ""))
		output.WriteString("\n```" + lang + "\n" + strings.TrimSuffix(code, "\n") + "\n```\n")
		last = p[1]
	}
	write(raw[last:])
	return strings.TrimSpace(importSpace.ReplaceAllString(output.String(), "\n\n"))
}

func importGeminiEntry(c M) bool {
	return strings.Contains(strings.ToLower(str(c["header"])), "gemini") || importPrompt.MatchString(str(c["title"])) || array(c["safeHtmlItem"]) != nil
}
func (s *Store) importGemini(c M) (M, error) {
	if !importGeminiEntry(c) {
		return nil, nil
	}
	prompt := strings.TrimSpace(importPrompt.ReplaceAllString(str(c["title"]), ""))
	var parts []string
	for _, v := range maps(c["safeHtmlItem"]) {
		parts = append(parts, str(v["html"]))
	}
	response := importGeminiText(strings.Join(parts, "\n"))
	ts := collectTime(c["time"])
	var messages []M
	if prompt != "" {
		messages = append(messages, collectMessage("u-0", "user", prompt, "", ts))
	}
	if response != "" {
		messages = append(messages, collectMessage("a-0", "assistant", response, "", ts))
	}
	if len(messages) == 0 {
		return nil, nil
	}
	// 同一时间的长问题可能只有末尾不同。回答更新仍属于同一个完整问题。
	key := c
	if ts != "" && prompt != "" {
		key = M{"time": ts, "prompt": prompt}
	}
	id, _ := importIdentity("gemini-takeout", "", key)
	candidates := []string{id}
	if ts != "" {
		prefix := importPrefix(prompt, 24)
		base := "gemini-takeout-" + ts + "-" + prefix
		candidates = []string{strings.TrimSpace(base)}
		if prompt != "" && prompt == prefix {
			id = base
		}
		// 早期导出键截在代理对之间时，两个读取端分别舍弃了尾字符或写入了替代字符。
		if prefix != prompt && importPrefix(prompt, 23) == prefix {
			candidates = append(candidates, base+"\uFFFD")
		}
	}
	for _, candidate := range candidates {
		prior, err := s.Query("SELECT external_id,role,content FROM messages WHERE conversation_id=? ORDER BY seq LIMIT 2", StableID("gemini", candidate))
		if err != nil {
			return nil, err
		}
		if len(prior) == 0 {
			continue
		}
		if prior[0]["role"] != messages[0]["role"] || prior[0]["content"] != messages[0]["content"] {
			if id == candidate {
				id, _ = importIdentity("gemini-takeout", "", key)
			}
			continue
		}
		id = candidate
		for i, msg := range messages {
			if i < len(prior) && prior[i]["role"] == msg["role"] {
				msg["externalId"] = prior[i]["external_id"]
			}
		}
		break
	}
	return M{"externalId": id, "platform": "gemini", "title": pickText(importPrefix(prompt, 80), "Gemini对话"),
		"url": "https://gemini.google.com/app", "model": "gemini", "createdAt": ts, "updatedAt": ts, "messages": messages}, nil
}
