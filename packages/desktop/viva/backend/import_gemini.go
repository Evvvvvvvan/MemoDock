package backend

import (
	"html"
	"regexp"
	"strconv"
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
func importGemini(c M, i int) M {
	if !importGeminiEntry(c) {
		return nil
	}
	prompt := strings.TrimSpace(importPrompt.ReplaceAllString(str(c["title"]), ""))
	var parts []string
	for _, v := range maps(c["safeHtmlItem"]) {
		parts = append(parts, str(v["html"]))
	}
	response := importGeminiText(strings.Join(parts, "\n"))
	ts := collectTime(c["time"])
	index := strconv.Itoa(i)
	var messages []M
	if prompt != "" {
		messages = append(messages, collectMessage("u-"+index, "user", prompt, "", ts))
	}
	if response != "" {
		messages = append(messages, collectMessage("a-"+index, "assistant", response, "", ts))
	}
	id := "gemini-takeout-" + ts + "-" + importPrefix(prompt, 24)
	if ts == "" {
		id, _ = importIdentity("gemini-takeout", "", c)
	}
	return M{"externalId": id, "platform": "gemini", "title": pickText(importPrefix(prompt, 80), "Gemini对话"),
		"url": "https://gemini.google.com/app", "model": "gemini", "createdAt": ts, "updatedAt": ts, "messages": messages}
}
