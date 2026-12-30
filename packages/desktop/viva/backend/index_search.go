package backend

import (
	"slices"
	"strings"
	"unicode"
)

var storeEscape = strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")

func storeLike(value string) string { return "%" + storeEscape.Replace(value) + "%" }

// 无可索引词时按整段原文查找，避免把符号当成通配符或空查询。
const literalMessage = `(m.content GLOB ? OR m.thinking GLOB ? OR EXISTS (
	SELECT 1 FROM attachments a WHERE a.message_id=m.id AND a.filename GLOB ?))`

const literalConversation = `(c.title GLOB ? OR EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(c.tags_json) THEN c.tags_json END) WHERE value GLOB ?)
			OR EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id=c.id AND ` + literalMessage + `))`

func needsCasePattern(q string) bool {
	return strings.IndexFunc(q, func(r rune) bool {
		return r > unicode.MaxASCII && unicode.ToUpper(r) != unicode.ToLower(r)
	}) >= 0
}

func literalFilter(clause, q string) (string, string) {
	if needsCasePattern(q) {
		return clause, literalPattern(q)
	}
	return strings.ReplaceAll(clause, "GLOB ?", `LIKE ? ESCAPE '\'`), storeLike(q)
}

// SQLite的lower仅转换ASCII。字符组同时匹配大小写，输入里的通配符只按原字符处理。
func literalPattern(q string) string {
	var pattern strings.Builder
	pattern.WriteByte('*')
	for _, r := range q {
		lower, upper := unicode.ToLower(r), unicode.ToUpper(r)
		switch {
		case r == '*' || r == '?' || r == '[':
			pattern.WriteString("[" + string(r) + "]")
		case lower != upper:
			pattern.WriteString("[" + string(lower) + string(upper) + "]")
		default:
			pattern.WriteRune(r)
		}
	}
	pattern.WriteByte('*')
	return pattern.String()
}

func useLiteralSearch(q string) bool {
	lower := indexLower(q)
	// 单独搜索 C++、C# 等名称时，去掉运算符会误命中所有以 C 开头的单词。
	if len(strings.Fields(q)) == 1 {
		// 分词器不收录的字母不能从单词中间丢掉。
		if strings.ContainsAny(q, "+#") || strings.IndexFunc(q, func(r rune) bool {
			return r > unicode.MaxASCII && !indexHan(r) && (unicode.IsLetter(r) || unicode.IsMark(r) || unicode.Is(unicode.So, r))
		}) >= 0 {
			return true
		}
		// 文件名中的点和连字符需一起匹配，不能把分散在正文中的词拼成附件命中。
		if dot := strings.LastIndexByte(lower, '.'); dot > 0 {
			ext := lower[dot+1:]
			if len(ext) > 0 && ext[0] >= 'a' && safeStoreExt.MatchString(ext) {
				return true
			}
		}
		// 文件名里的长编号也会被索引跳过，需按完整文件名查找。
		if len(lower) > 64 {
			for _, part := range indexParts.FindAllString(lower, -1) {
				if len(part) > 64 && indexLatin(part[0]) {
					return true
				}
			}
		}
	}
	// 标识符可以带下划线，但SQLite的unicode61不会为单独的下划线建词。
	return q != "" && !indexParts.MatchString(strings.ReplaceAll(lower, "_", ""))
}

// 组合搜索保留每个原文条件，普通词继续用全文索引。纯符号短语按完整输入匹配。
func splitSearch(text string) (string, []string) {
	if useLiteralSearch(text) {
		return "", []string{text}
	}
	var words, literals []string
	for _, word := range strings.Fields(text) {
		if useLiteralSearch(word) {
			literals = append(literals, word)
		} else {
			words = append(words, word)
		}
	}
	return strings.Join(words, " "), storeUnique(literals)
}

type archiveQuery struct {
	from  string
	where []string
	args  []any
}

func (q *archiveQuery) add(condition string, args ...any) {
	q.where = append(q.where, condition)
	q.args = append(q.args, args...)
}

func (q *archiveQuery) search(text string) string {
	words, literals := splitSearch(text)
	for _, term := range literals {
		clause, pattern := literalFilter(literalConversation, term)
		q.add(clause, pattern, pattern, pattern, pattern, pattern)
	}
	if words == "" {
		return ""
	}
	q.from = "search_fts f JOIN conversations c ON c.id=f.conversation_id"
	q.add("search_fts MATCH ?", BuildFtsMatchQuery(words))
	return "bm25(search_fts, 0.0, 10.0, 2.0, 4.0) ASC, "
}

func (q *archiveQuery) dates(params M) {
	if v := str(params["from"]); v != "" {
		q.add("c.updated_at>=?", v)
	}
	if v := str(params["to"]); v != "" {
		q.add("c.updated_at<=?", v)
	}
}

func (q *archiveQuery) clause() string {
	expr := " FROM " + q.from
	if len(q.where) > 0 {
		expr += " WHERE " + strings.Join(q.where, " AND ")
	}
	return expr
}

// 计数、结果与摘要在同一视图内读取，避免同步跨越翻页检查时出现总数与列表不一致。
func (q *archiveQuery) run(tx *Store, projection, order string, limit, offset int) (M, error) {
	expr := q.clause()
	total, err := tx.One("SELECT COUNT(*) AS cnt"+expr, q.args...)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query("SELECT "+projection+expr+" ORDER BY "+order+" LIMIT ? OFFSET ?", append(q.args, min(200, max(1, limit)), max(0, offset))...)
	if err != nil {
		return nil, err
	}
	return M{"total": integer(total["cnt"]), "items": rows}, nil
}

// 桌面滚动条需要完整的结果顺序，正文摘要和附件信息只读取视口附近的记录。
// 后续用同一批标识取行，避免同步插入新记录后按旧下标取到重复内容。
func (q *archiveQuery) window(tx *Store, params M, column, order, projection, source string) (M, error) {
	limit := min(200, max(1, integer(params["window"])))
	ids := texts(params["ids"])
	result := M{}
	if len(ids) == 0 {
		keys, err := tx.Query("SELECT "+column+q.clause()+" ORDER BY "+order, q.args...)
		if err != nil {
			return nil, err
		}
		ids = make([]string, len(keys))
		for i, row := range keys {
			ids[i] = str(row["id"])
		}
		index := slices.Index(ids, str(params["anchor"]))
		if index < 0 {
			index = integer(params["index"])
		}
		start := max(0, min(index-limit/3, len(ids)-limit))
		result["ids"], result["total"], result["offset"] = ids, len(ids), start
		ids = ids[start:min(len(ids), start+limit)]
	}
	rows, err := tx.Query("SELECT "+projection+" FROM json_each(?) picked JOIN "+source+" ORDER BY picked.key", jsonText(ids[:min(len(ids), limit)]))
	if err != nil {
		return nil, err
	}
	result["items"] = rows
	return result, nil
}

func (s *Store) Search(params M) (M, error) {
	return s.queryConversations(params, false)
}

// 原目录优先，缺少原目录的对话使用手动关联。列表筛选不改变项目记忆的授权范围。
const conversationProjectSQL = "COALESCE(NULLIF(c.workspace_cwd,''),(SELECT project FROM relay_links WHERE conversation_id=c.id),'')"

func (s *Store) queryConversations(params M, desktop bool) (M, error) {
	q := archiveQuery{from: "conversations c"}
	projection, order := conversationColumns, "c.updated_at DESC,c.rowid ASC"
	raw := strings.TrimSpace(str(params["q"]))
	var groups [][]string
	if raw != "" {
		order = q.search(raw) + order
		groups = snippetGroups(raw)
	}
	if platform := str(params["platform"]); platform != "" && platform != "all" {
		q.add("c.platform=?", platform)
	}
	if project, ok := params["workspaceCwd"].(string); desktop && ok {
		q.add(conversationProjectSQL+"=?", project)
	}
	switch status := str(params["sourceArchive"]); status {
	case "", "all":
	case "archived", "active", "unknown":
		q.add(sourceArchiveSQL+"=?", status)
	default:
		return nil, bad("来源归档状态无效 / sourceArchive must be all, archived, active or unknown")
	}
	if truth(params["starred"]) {
		q.add("c.starred=1")
	}
	if tag := strings.TrimSpace(str(params["tag"])); tag != "" {
		q.add(`c.tags_json LIKE ? ESCAPE '\'`, storeLike(jsonText(tag)))
	}
	q.dates(params)
	limit := 50
	if params["limit"] != nil {
		limit = integer(params["limit"])
	}
	var result M
	err := s.View(func(tx *Store) error {
		var page M
		var err error
		if desktop {
			page, err = q.window(tx, params, "c.id", order, projection, "conversations c ON c.id=picked.value")
		} else {
			page, err = q.run(tx, projection, order, limit, integer(params["offset"]))
		}
		if err != nil {
			return err
		}
		rows := maps(page["items"])
		// 列表可以滚离当前会话。只补取该会话的摘要，内容未变时避免反复加载整段消息。
		if selected := str(params["selected"]); desktop && selected != "" {
			at := slices.Index(texts(page["ids"]), selected)
			start := integer(page["offset"])
			if at >= 0 && (at < start || at >= start+len(rows)) {
				row, err := tx.One("SELECT "+conversationColumns+" FROM conversations c WHERE c.id=?", selected)
				if err != nil {
					return err
				}
				page["selected"] = storeSummary(row)
			}
		}
		for i, row := range rows {
			item := storeSummary(row)
			item["snippet"] = item["preview"]
			item["matchedField"] = "none"
			if len(groups) > 0 {
				if err := tx.bestSnippet(item, raw, groups); err != nil {
					return err
				}
			}
			rows[i] = item
		}
		result = page
		return nil
	})
	return result, err
}

func indexTerms(text string) ([]string, []string) {
	terms := strings.Fields(indexLower(text))
	var parts []string
	for _, word := range terms {
		tokens := indexParts.FindAllString(word, -1)
		if len(tokens) == 0 || useLiteralSearch(word) {
			parts = append(parts, word)
		} else {
			parts = append(parts, tokens...)
		}
	}
	return terms, storeUnique(parts)
}

func containsIndex(text string, needles []string, all bool) bool {
	for _, term := range needles {
		if strings.Contains(text, term) != all {
			return !all
		}
	}
	return all
}

// 单词查询只取一次。组合查询先找完整短语和同条消息中的全部词，最后一组允许任一分词命中。
func snippetGroups(q string) [][]string {
	if useLiteralSearch(q) {
		return [][]string{{indexLower(q)}}
	}
	terms, parts := indexTerms(q)
	needles := storeUnique(append(slices.Clone(terms), parts...))
	if len(needles) == 1 {
		return [][]string{needles}
	}
	groups := [][]string{{indexLower(q)}}
	if len(terms) > 1 {
		groups = append(groups, terms)
	}
	if len(parts) > 1 && !slices.Equal(parts, terms) {
		groups = append(groups, parts)
	}
	return append(groups, needles)
}

func (s *Store) bestSnippet(item M, q string, groups [][]string) error {
	set := func(text, field string) {
		if text != "" {
			item["snippet"] = text
		}
		item["matchedField"] = field
	}
	for i, terms := range groups {
		needles := terms[:min(8, len(terms))]
		join := " AND "
		if i == len(groups)-1 {
			join = " OR "
		}
		msgArgs := []any{item["id"]}
		fileArgs := []any{item["id"]}
		match := `(instr(lower(content),?) OR instr(lower(thinking),?))`
		fileMatch := `instr(lower(filename),?)`
		glob := needsCasePattern(q)
		if glob {
			match, fileMatch = "(content GLOB ? OR thinking GLOB ?)", "filename GLOB ?"
		}
		for _, needle := range needles {
			if glob {
				needle = literalPattern(needle)
			}
			msgArgs = append(msgArgs, needle, needle)
			fileArgs = append(fileArgs, needle)
		}
		hit, err := s.One("SELECT content,thinking FROM messages WHERE conversation_id=? AND ("+
			strings.Repeat(match+join, len(needles)-1)+match+") ORDER BY seq LIMIT 1", msgArgs...)
		if err != nil {
			return err
		}
		if hit != nil {
			text := str(hit["content"])
			if !containsIndex(indexLower(text), needles, false) {
				text = str(hit["thinking"])
			}
			if text != "" {
				set(ExtractHighlightSnippet(text, q, 180), "content")
				return nil
			}
		}
		if integer(item["attachmentCount"]) > 0 {
			hit, err = s.One("SELECT filename FROM attachments WHERE conversation_id=? AND ("+
				strings.Repeat(fileMatch+join, len(needles)-1)+fileMatch+") LIMIT 1", fileArgs...)
			if err != nil {
				return err
			}
			if name := str(hit["filename"]); name != "" {
				set("附件命中："+name, "attachment")
				return nil
			}
		}
	}
	preview, title := str(item["preview"]), str(item["title"])
	terms := groups[len(groups)-1]
	if containsIndex(indexLower(title), terms, false) {
		if preview != "" {
			title += " · " + preview
		}
		set(ExtractHighlightSnippet(title, q, 180), "title")
	} else {
		set(storeClip(preview, 160), "none")
	}
	return nil
}

func (s *Store) Matches(id, q string) ([]int, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []int{}, nil
	}
	if useLiteralSearch(q) {
		clause, pattern := literalFilter(literalMessage, q)
		rows, err := s.Query("SELECT seq FROM messages m WHERE conversation_id=? AND "+clause+" ORDER BY seq", id, pattern, pattern, pattern)
		if err != nil {
			return nil, err
		}
		seqs := make([]int, len(rows))
		for i, row := range rows {
			seqs[i] = integer(row["seq"])
		}
		return seqs, nil
	}
	terms, parts := indexTerms(q)
	rows, err := s.Query(`SELECT seq,content,thinking,
		(SELECT group_concat(a.filename,' ') FROM attachments a WHERE a.message_id=m.id) AS files
		FROM messages m WHERE conversation_id=? ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	exact, sub, partial := []int{}, []int{}, []int{}
	for _, row := range rows {
		body := indexLower(str(row["content"]) + "\n" + str(row["thinking"]) + "\n" + str(row["files"]))
		n := integer(row["seq"])
		switch {
		case containsIndex(body, terms, true):
			exact = append(exact, n)
		case containsIndex(body, parts, true):
			sub = append(sub, n)
		case containsIndex(body, terms, false) || containsIndex(body, parts, false):
			partial = append(partial, n)
		}
	}
	if len(exact) > 0 {
		return exact, nil
	}
	if len(sub) > 0 {
		return sub, nil
	}
	return partial, nil
}

func (s *Store) Attachments(params M) (M, error) {
	return s.queryAttachments(params, false)
}

func (s *Store) queryAttachments(params M, includeTitle bool) (M, error) {
	q := archiveQuery{from: "attachments a JOIN conversations c ON c.id=a.conversation_id"}
	if raw := strings.TrimSpace(str(params["q"])); raw != "" {
		filter := "a.filename GLOB ? OR a.mime_type GLOB ?"
		// 桌面附件列表同时展示来源标题。对外查询继续只匹配文件名和类型。
		if includeTitle {
			filter += " OR c.title GLOB ?"
		}
		filter, pattern := literalFilter(filter, raw)
		args := []any{pattern, pattern}
		if includeTitle {
			args = append(args, pattern)
		}
		q.add("("+filter+")", args...)
	}
	switch params["kind"] {
	case "image":
		q.add("LOWER(a.mime_type) LIKE 'image/%'")
	case "doc":
		q.add("LOWER(a.mime_type) NOT LIKE 'image/%'")
	}
	limit := integer(params["limit"])
	if limit == 0 {
		limit = 60
	}
	var result M
	err := s.View(func(tx *Store) error {
		var err error
		const projection = attachmentCols + ",c.title AS conversationTitle,c.platform"
		const order = "a.created_at DESC,a.id ASC"
		if includeTitle && params["window"] != nil {
			result, err = q.window(tx, params, "a.id", order, projection, "attachments a ON a.id=picked.value JOIN conversations c ON c.id=a.conversation_id")
		} else {
			result, err = q.run(tx, projection, order, limit, integer(params["offset"]))
		}
		return err
	})
	return result, err
}

func (s *Store) Discovery(params M) (M, error) {
	q := archiveQuery{from: "conversations c"}
	q.dates(params)
	if list := texts(params["platforms"]); len(list) > 0 {
		q.add("platform IN ("+sqlSlots(len(list))+")", array(list)...)
	}
	limit, budget := integer(params["limit"]), integer(params["maxBytes"])
	if limit == 0 {
		limit = 50
	}
	if budget == 0 {
		budget = 24000
	}
	budget = min(200000, max(1024, budget))
	var result M
	err := s.View(func(tx *Store) error {
		var err error
		result, err = q.run(tx, "id,platform,title,updated_at AS updatedAt,created_at AS createdAt,message_count AS messageCount,preview,url,workspace_cwd AS workspaceCwd", "updated_at DESC", limit, integer(params["offset"]))
		return err
	})
	if err != nil {
		return nil, err
	}
	items := []M{}
	used := 128
	rows := maps(result["items"])
	for _, r := range rows {
		r["platformName"] = platformName(str(r["platform"]))
		r["preview"] = storeClip(str(r["preview"]), 140)
		if r["url"] == "" {
			delete(r, "url")
		}
		if r["workspaceCwd"] == "" {
			delete(r, "workspaceCwd")
		}
		size := len(jsonText(r)) + 2
		if len(items) > 0 && used+size > budget {
			break
		}
		used += size
		items = append(items, r)
	}
	result["truncatedByBytes"] = len(items) < len(rows)
	result["returned"] = len(items)
	result["items"] = items
	return result, nil
}
