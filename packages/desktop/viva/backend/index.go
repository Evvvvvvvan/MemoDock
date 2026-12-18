package backend

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// 与既有 JavaScript 分词对齐，带点大写 I 小写后保留分隔组合符。
func indexLower(text string) string {
	if strings.ContainsRune(text, 'İ') {
		text = strings.ReplaceAll(text, "İ", "i\u0307")
	}
	return strings.ToLower(text)
}

func indexHan(r rune) bool   { return (r >= 0x3400 && r <= 0x9fff) || (r >= 0xf900 && r <= 0xfaff) }
func indexLatin(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' }

var indexParts = regexp.MustCompile(`[\x{3400}-\x{9fff}\x{f900}-\x{faff}]+|[a-z0-9_]+`)

// 按原始顺序输出英文标识符，再按连续汉字段输出相邻二元组和段内去重单字。
// 不为每一个字分配字符串，避免长对话在生成索引时占用成倍内存。
func indexTokens(out *strings.Builder, lower string, query bool) {
	write := func(token string, latin bool) {
		if out.Len() > 0 {
			if query {
				out.WriteString(" AND ")
			} else {
				out.WriteByte(' ')
			}
		}
		if query {
			out.WriteByte('"')
		}
		out.WriteString(token)
		if query {
			out.WriteByte('"')
			if latin {
				out.WriteByte('*')
			}
		}
	}
	for i := 0; i < len(lower); {
		if !indexLatin(lower[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(lower) && indexLatin(lower[j]) {
			j++
		}
		if query || j-i <= 64 {
			write(lower[i:j], true)
		}
		i = j
	}
	seen := map[rune]bool{}
	first := true
	for i, r := range lower {
		if !indexHan(r) {
			if !first {
				clear(seen)
				first = true
			}
			continue
		}
		end := i + utf8.RuneLen(r)
		next, n := utf8.DecodeRuneInString(lower[end:])
		if indexHan(next) {
			write(lower[i:end+n], false)
		}
		if !query && !seen[r] || query && first && !indexHan(next) {
			write(lower[i:end], false)
			if !query {
				seen[r] = true
			}
		}
		first = false
	}
}

func TokenizeForFts(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	indexTokens(&out, indexLower(text), false)
	return out.String()
}

func BuildFtsMatchQuery(q string) string {
	var out strings.Builder
	for _, word := range strings.Fields(indexLower(q)) {
		indexTokens(&out, word, true)
	}
	return out.String()
}

func storeClip(text string, units int) string {
	if len(text) <= units {
		return text
	}
	for i, r := range text {
		units--
		if r > 0xffff {
			units--
		}
		if units < 0 {
			return text[:i]
		}
	}
	return text
}

func storeNorm(text string) string { return strings.Join(strings.Fields(text), " ") }

func ExtractHighlightSnippet(text, q string, limit int) string {
	if limit <= 0 {
		limit = 180
	}
	text = storeNorm(text)
	lower := indexLower(text)
	terms := strings.Fields(indexLower(q))
	pos := -1
	find := func(needle string) {
		if i := strings.Index(lower, needle); i >= 0 && (pos < 0 || i < pos) {
			pos = i
		}
	}
	for _, term := range terms {
		find(term)
	}
	if pos < 0 {
		for _, term := range terms {
			for _, sub := range indexParts.FindAllString(term, -1) {
				find(sub)
			}
		}
	}
	prefix := ""
	if pos > 0 {
		// 非 ASCII 大小写转换后字节长度可能变化，根据字符位置映射回原文。
		n := utf8.RuneCountInString(lower[:pos])
		i := 0
		for n > 0 && i < len(text) {
			_, size := utf8.DecodeRuneInString(text[i:])
			i += size
			n--
		}
		remaining := 48
		for i > 0 && remaining > 0 {
			r, size := utf8.DecodeLastRuneInString(text[:i])
			i -= size
			remaining--
			if r > 0xffff {
				remaining--
			}
		}
		if i > 0 {
			prefix = "…"
			text = text[i:]
		}
	}
	body := storeClip(text, limit)
	if len(body) < len(text) {
		body += "…"
	}
	return prefix + body
}

func (s *Store) insertIndex(id, title string, tags []string, body, names string) error {
	return s.Exec("INSERT INTO search_fts (conversation_id,title_tokens,body_tokens,attachment_tokens) VALUES (?,?,?,?)",
		id, TokenizeForFts(title+" "+strings.Join(tags, " ")), TokenizeForFts(body), TokenizeForFts(names))
}

func (s *Store) rebuildOne(id string, replace bool) error {
	row, err := s.One("SELECT title,tags_json FROM conversations WHERE id=?", id)
	if err != nil || row == nil {
		return err
	}
	messages, err := s.Query("SELECT content,thinking FROM messages WHERE conversation_id=? ORDER BY seq", id)
	if err != nil {
		return err
	}
	files, err := s.Query("SELECT filename FROM attachments WHERE conversation_id=?", id)
	if err != nil {
		return err
	}
	body := make([]string, 0, len(messages)*2)
	for _, msg := range messages {
		body = append(body, str(msg["content"]), str(msg["thinking"]))
	}
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, str(file["filename"]))
	}
	if replace {
		if err := s.Exec("DELETE FROM search_fts WHERE conversation_id=?", id); err != nil {
			return err
		}
	}
	return s.insertIndex(id, str(row["title"]), storeTags(row["tags_json"]), strings.Join(body, "\n"), strings.Join(names, " "))
}

func (s *Store) RebuildIndex() (int, error) {
	count := 0
	err := s.Transaction(func(tx *Store) error {
		ids, err := tx.Query("SELECT id FROM conversations")
		if err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM search_fts"); err != nil {
			return err
		}
		for _, row := range ids {
			if err := tx.rebuildOne(str(row["id"]), false); err != nil {
				return err
			}
		}
		count = len(ids)
		return nil
	})
	return count, err
}
