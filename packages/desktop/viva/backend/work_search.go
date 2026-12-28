package backend

import (
	"context"
	"errors"
	"strings"
)

// 各来源单独取候选和限额，防止长对话挤掉已确认记忆。只把通过项目检查的片段交给模型。
func (r *Memory) workSearch(ctx context.Context, project string, input M) (M, error) {
	q := safeQuestion(str(input["query"]))
	source, platform, kind := str(input["source"]), str(input["platform"]), str(input["kind"])
	if !contextProject(project) || q == "" || source != "" && source != "memory" && source != "conversation" && source != "knowledge" {
		return nil, errors.New("请检查项目和查询条件，移除敏感信息，问题限512字")
	}
	limit := memoryLimit(input["limit"], 5, 1, 20)
	semantic := r.embeddingEnabled(project)
	var docs []memoryDoc
	var chatStart int
	err := r.store.View(func(tx *Store) error {
		scope, e := readRelayScope(tx, M{"project": project}, true)
		if e != nil {
			return e
		}
		if source == "" || source == "memory" {
			confirmed, e := scope.confirmed(ctx, tx, "", len(scope.marks)+1, nil, true)
			if e != nil {
				return e
			}
			for _, item := range confirmed {
				if platform != "" && item["platform"] != platform || kind != "" && item["kind"] != kind {
					continue
				}
				item["source"] = "memory"
				item["text"] = item["summary"]
				delete(item, "summary")
				name := platformName(str(item["platform"]))
				docs = append(docs, memoryDoc{row: item, text: str(item["text"]), confirmed: true, category: memoryLabels[str(item["kind"])] + " " + name, source: name})
			}
		}
		chatStart = len(docs)
		if (source == "" || source == "conversation") && kind == "" {
			chats, e := scope.chatMatches(ctx, tx, q, platform, semantic)
			if e != nil {
				return e
			}
			docs = append(docs, chats...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var scores []float64
	fallback := false
	if len(docs) > 0 && semantic {
		// 向量服务单次最多处理160条，记忆与原文交替取样，避免大项目挤掉所有对话。
		var inputs []string
		var indices []int
		for i := 0; len(inputs) < min(160, len(docs)); i++ {
			if i < chatStart {
				inputs = append(inputs, docs[i].text)
				indices = append(indices, i)
			}
			if j := chatStart + i; j < len(docs) && len(inputs) < 160 {
				inputs = append(inputs, docs[j].text)
				indices = append(indices, j)
			}
		}
		similar, e := r.similarities(ctx, project, q, inputs, false)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fallback = e != nil
		if !fallback {
			scores = make([]float64, len(docs))
			for i, value := range similar {
				index := indices[i]
				scores[index] = value
				docs[index].row["similarity"] = value
			}
		}
	}
	buckets := map[string][]M{"memory": {}, "conversation": {}, "knowledge": {}}
	if (source == "" || source == "knowledge") && platform == "" && kind == "" {
		matches, offline, e := r.findKnowledge(ctx, project, q, false, input["rerank"] == true)
		if e != nil {
			return nil, e
		}
		buckets["knowledge"] = matches
		fallback = fallback || offline
	}
	for _, d := range rankMemory(docs, q, scores) {
		key := str(d.row["source"])
		if len(buckets[key]) < limit {
			buckets[key] = append(buckets[key], d.row)
		}
	}
	total := 0
	for _, doc := range docs {
		total += EstimateTokens(doc.text)
	}
	for _, item := range buckets["knowledge"] {
		total += EstimateTokens(str(item["text"]))
	}
	items := []M{}
	for i := 0; i < limit; i++ {
		for _, k := range []string{"memory", "knowledge", "conversation"} {
			if i < len(buckets[k]) {
				item := buckets[k][i]
				item["number"] = len(items) + 1
				items = append(items, item)
			}
		}
	}
	if semantic || input["rerank"] == true {
		if err := r.store.checkWorkSources(project, q, items); err != nil {
			return nil, err
		}
	}
	return M{"items": items, "quality": matchQuality(q, items), "fallback": fallback, "candidateTokens": total}, nil
}

// 等待模型或团队服务期间不持有读事务。返回前只核对本次引用，任一来源失效就丢弃整组编号和回答。
func (s *Store) checkWorkSources(project, q string, items []M) error {
	if len(items) == 0 {
		return nil
	}
	return s.View(func(tx *Store) error {
		scope, err := readRelayScope(tx, M{"project": project}, true)
		if err != nil {
			return err
		}
		for _, item := range items {
			switch item["source"] {
			case "knowledge":
				row, err := tx.One("SELECT d.name FROM work_documents d WHERE "+localKnowledgeScope+" AND d.id=?", project, scope.ids, item["documentId"])
				if err != nil {
					return err
				}
				if row == nil || row["name"] != item["name"] {
					return errContextStale
				}
			case "conversation", "memory":
				id := str(item["conversationId"])
				row, err := tx.One(memoryOriginal+" WHERE c.id=? AND m.seq=?", id, item["seq"])
				if err != nil {
					return err
				}
				if row == nil || scope.scope[id] == nil || scope.scope[id]["platform"] != item["platform"] {
					return errContextStale
				}
				mark := scope.byStamp[memoryStamp(row)]
				if truth(mark["retiredBy"]) {
					return errContextStale
				}
				if item["source"] == "memory" {
					text, _ := maskSecrets(str(mark["summary"]))
					if mark["kind"] != item["kind"] || text != item["text"] {
						return errContextStale
					}
				} else if row["role"] != item["role"] || truth(scope.scope[id]["imported"]) || workExcerpt(memorySafe(str(row["content"]), scope.project, nil), q) != item["text"] {
					return errContextStale
				}
			}
		}
		return nil
	})
}

func (scope *relayScope) chatMatches(ctx context.Context, tx *Store, q, platform string, semantic bool) ([]memoryDoc, error) {
	parts := memoryTerms(q)
	terms := append([]string{strings.ToLower(q)}, parts.terms...)
	for _, group := range parts.groups {
		terms = append(terms, group...)
	}
	terms = memoryUnique(terms)
	args := []any{scope.ids}
	sql := `SELECT m.id,m.conversation_id conversationId,m.role,m.seq,m.content,m.thinking,m.created_at createdAt,c.platform
		FROM messages m JOIN conversations c ON m.conversation_id=c.id
		WHERE c.id IN (SELECT value FROM json_each(?)) AND c.external_id NOT LIKE 'memodock-exchange-%'
		AND m.role IN ('user','assistant') AND length(CAST(m.content AS BLOB))<=32000`
	if platform != "" {
		sql += " AND c.platform=?"
		args = append(args, platform)
	}
	var docs []memoryDoc
	seen := map[string]bool{}
	read := func(where string, params ...any) error {
		return tx.eachRow(sql+where+" ORDER BY m.created_at DESC,m.seq DESC,m.id", append(args, params...), func(row M) (bool, error) {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			id := str(row["id"])
			if seen[id] || truth(scope.byStamp[memoryStamp(row)]["retiredBy"]) {
				return false, nil
			}
			seen[id] = true
			text := memorySafe(str(row["content"]), scope.project, nil)
			if text == "" || blockedText(text) {
				return false, nil
			}
			item := pick(row, "conversationId", "role", "seq", "createdAt", "platform")
			item["source"] = "conversation"
			item["text"] = workExcerpt(text, q)
			name := platformName(str(row["platform"]))
			docs = append(docs, memoryDoc{row: item, text: str(item["text"]), source: name, category: name, conversation: str(row["conversationId"]), seq: integer(row["seq"]), role: str(row["role"])})
			return len(docs) >= 160, nil
		})
	}
	if err := read(" AND instr(lower(m.content),?)", strings.ToLower(q)); err != nil {
		return nil, err
	}
	if len(docs) < 160 && len(terms) > 1 {
		if err := read(" AND EXISTS (SELECT 1 FROM json_each(?) WHERE instr(lower(m.content),value))", jsonText(terms[1:min(len(terms), 40)])); err != nil {
			return nil, err
		}
	}
	if len(docs) < 160 && semantic {
		if err := read(""); err != nil {
			return nil, err
		}
	}
	return docs, nil
}

func workExcerpt(text, q string) string {
	if memoryLen(text) <= 1200 {
		return text
	}
	terms := memoryTerms(q).terms
	lower := strings.ToLower(text)
	for _, term := range append([]string{strings.ToLower(q)}, terms...) {
		if i := strings.Index(lower, term); i >= 0 {
			start := max(0, len([]rune(lower[:i]))-250)
			return storeClip(string([]rune(text)[start:]), 1200)
		}
	}
	return storeClip(text, 1200)
}

// 只标记词面覆盖明显不足的候选。命中不表示模型采纳或答案正确。
func matchQuality(q string, items []M) string {
	if len(items) == 0 {
		return "empty"
	}
	terms := memoryTerms(q).terms
	for _, item := range items {
		body := strings.ToLower(str(item["text"]))
		if strings.Contains(body, strings.ToLower(q)) {
			return "hit"
		}
		n := 0
		for _, term := range terms {
			if strings.Contains(body, term) {
				n++
			}
		}
		if n > 0 && n*5 >= 3*len(terms) || num(item["similarity"]) >= .65 {
			return "hit"
		}
	}
	return "weak"
}
