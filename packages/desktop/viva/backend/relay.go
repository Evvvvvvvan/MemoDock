package backend

import (
	"context"
	"errors"
	stdmaps "maps"
	"strings"
	"time"
)

const relaySelect = `SELECT m.id, m.conversation_id conversationId,m.seq,m.created_at createdAt,m.role,m.content,m.thinking,
(m.seq>COALESCE(cur.seq,-1)) fresh FROM messages m LEFT JOIN relay_cursor cur ON cur.project=? AND cur.conversation_id=m.conversation_id`

// 按本页原文批量读取附件名，避免每条消息单独查询一次。
func (s *relayScope) fillEntries(tx *Store, rows []M) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, str(row["id"]))
	}
	files, err := tx.Query("SELECT message_id,filename FROM attachments WHERE message_id IN (SELECT value FROM json_each(?)) ORDER BY message_id,filename", jsonText(ids))
	if err != nil {
		return err
	}
	names := map[string][]string{}
	for _, f := range files {
		id := str(f["message_id"])
		names[id] = append(names[id], str(f["filename"]))
	}
	for _, row := range rows {
		stamp := memoryStamp(row)
		mark := s.byStamp[stamp]
		row["stamp"] = stamp
		row["source"] = s.scope[str(row["conversationId"])]
		for _, key := range []string{"kind", "summary", "retiredBy", "changedAt"} {
			row[key] = str(mark[key])
		}
		if row["kind"] == "" {
			row["kind"] = "note"
		}
		row["files"] = names[str(row["id"])]
	}
	return nil
}

func (s *relayScope) board(ctx context.Context, tx *Store, req M, embedding bool) (M, error) {
	project := s.project
	snapshots, saved := []M{}, []M{}
	if len(s.scope) > 0 {
		var err error
		snapshots, err = tx.Query(`SELECT p.id,p.created_at createdAt,p.goal,(SELECT COUNT(*) FROM relay_items WHERE progress_id=p.id) count FROM relay_progress p WHERE project=? ORDER BY id DESC LIMIT 100`, project)
		if err != nil {
			return nil, err
		}
		if len(snapshots) > 0 {
			id := snapshots[0]["id"]
			for _, snap := range snapshots {
				if integer(snap["id"]) == integer(req["snapshot"]) {
					id = snap["id"]
				}
			}
			saved, err = tx.Query("SELECT message_id id,stamp,kind FROM relay_items WHERE progress_id=?", id)
			if err != nil {
				return nil, err
			}
		}
	}
	limit := memoryLimit(req["limit"], 80, 1, 1000)
	filter, query := str(req["conversationIdFilter"]), strings.ToLower(strings.TrimSpace(str(req["query"])))
	ids := s.ids
	if filter != "" {
		ids = "[]"
		if s.scope[filter] != nil {
			ids = jsonText([]string{filter})
		}
	}
	parsed := memoryTerms(query)
	titles := []string{}
	if query != "" {
		for _, c := range s.conversations {
			name := platformName(str(c["platform"]))
			if parsed.source(name) == 2 || strings.Contains(strings.ToLower(str(c["title"])+" "+str(c["tags"])+" "+name), query) {
				titles = append(titles, str(c["id"]))
			}
		}
	}
	more := false
	seen := map[string]bool{}
	chosen := []M{}
	add := func(row M) {
		if row != nil && !seen[str(row["id"])] {
			chosen = append(chosen, row)
			seen[str(row["id"])] = true
		}
	}
	base := relaySelect + " WHERE m.conversation_id IN (SELECT value FROM json_each(?)) AND m.role IN ('user','assistant') "
	order := " ORDER BY m.created_at DESC,m.seq DESC,m.id LIMIT ?"
	read := func(where string, n int, extra ...any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		args := append([]any{project, ids}, extra...)
		rows, err := tx.Query(base+where+order, append(args, n+1)...)
		if err != nil {
			return err
		}
		if len(rows) > n {
			rows = rows[:n]
			more = true
		}
		for _, row := range rows {
			add(row)
		}
		return nil
	}
	if err := read("AND (?='' OR instr(lower(m.content),?) OR m.conversation_id IN (SELECT value FROM json_each(?)))", limit, query, query, jsonText(titles)); err != nil {
		return nil, err
	}
	if query != "" && ids != "[]" {
		terms := append([]string{}, parsed.terms...)
		for _, group := range parsed.groups {
			terms = append(terms, group...)
		}
		terms = memoryUnique(terms)
		if len(terms) > 0 {
			args := []any{}
			for _, word := range terms[:min(48, len(terms))] {
				args = append(args, word)
			}
			if err := read("AND ("+strings.Repeat("instr(lower(m.content),?) OR ", len(args)-1)+"instr(lower(m.content),?))", limit, args...); err != nil {
				return nil, err
			}
		}
		if embedding {
			old := more
			if err := read("", 160); err != nil {
				return nil, err
			}
			more = old
		}
	}
	include := []string{str(req["focusId"])}
	extra := texts(req["include"])
	include = append(include, extra[:min(40, len(extra))]...)
	for _, m := range s.marks {
		include = append(include, str(m["id"]))
	}
	for _, m := range saved {
		include = append(include, str(m["id"]))
	}
	for _, m := range s.proposals {
		include = append(include, str(m["messageId"]))
	}
	if truth(req["includeRecent"]) && query == "" && filter == "" {
		present := map[string]bool{}
		for _, row := range chosen {
			present[str(s.scope[str(row["conversationId"])]["platform"])+str(row["role"])] = true
		}
		for _, c := range s.conversations {
			platform := str(c["platform"])
			for _, role := range []string{"user", "assistant"} {
				if present[platform+role] {
					continue
				}
				present[platform+role] = true
				recent, err := tx.One(`SELECT m.id FROM messages m JOIN conversations c ON c.id=m.conversation_id WHERE c.id IN (SELECT value FROM json_each(?)) AND c.platform=? AND m.role=? ORDER BY m.created_at DESC,m.seq DESC LIMIT 1`, s.ids, platform, role)
				if err != nil {
					return nil, err
				}
				include = append(include, str(recent["id"]))
			}
		}
	}
	for _, id := range include {
		if id == "" || seen[id] {
			continue
		}
		row, err := s.original(tx, id)
		if err != nil {
			return nil, err
		}
		add(row)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.fillEntries(tx, chosen); err != nil {
		return nil, err
	}
	valid := map[string]bool{}
	for _, row := range chosen {
		valid[str(row["stamp"])] = true
	}
	invalid := 0
	for stamp := range s.byStamp {
		if !valid[stamp] {
			invalid++
		}
	}
	sources, err := tx.Query("SELECT platform,COUNT(*) conversations FROM conversations WHERE id IN (SELECT value FROM json_each(?)) GROUP BY platform ORDER BY conversations DESC,platform", s.ids)
	if err != nil {
		return nil, err
	}
	days, err := tx.Query(`WITH RECURSIVE calendar(day) AS (
 SELECT date('now','localtime','-6 days') UNION ALL SELECT date(day,'+1 day') FROM calendar WHERE day<date('now','localtime')
 ),activity AS (SELECT date(created_at,'localtime') day,COUNT(*) messages FROM messages WHERE conversation_id IN (SELECT value FROM json_each(?)) AND role IN ('user','assistant') AND created_at>=date('now','-8 days') GROUP BY day)
 SELECT calendar.day,COALESCE(activity.messages,0) messages FROM calendar LEFT JOIN activity USING(day) ORDER BY calendar.day`, s.ids)
	if err != nil {
		return nil, err
	}
	for _, proposal := range s.proposals {
		delete(proposal, "project")
		delete(proposal, "conversationId")
	}
	return M{"folderScope": s.folders.scope(project), "embedding": embedding, "projects": s.projects, "project": project, "conversations": s.conversations, "stats": M{"days": days, "sources": sources}, "proposals": s.proposals, "loose": s.loose, "entries": chosen, "snapshots": snapshots, "saved": saved, "hasMore": more, "invalid": invalid}, nil
}

func (r *Memory) Relay(ctx context.Context, req M, preview func(M)) (M, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.search++
	revision := r.search
	r.mu.Unlock()
	op := str(req["type"])
	if op != "read" && op != "embedding" {
		reset := false
		err := r.store.Transaction(func(tx *Store) error {
			var err error
			reset, err = writeRelay(tx, req)
			return err
		})
		if err != nil {
			return nil, err
		}
		if reset {
			req = stdmaps.Clone(req)
			delete(req, "project")
		}
	}
	tx, err := OpenSnapshot(r.store.Dir)
	if err != nil {
		return nil, err
	}
	scope, err := loadRelayScope(tx, req)
	if err != nil {
		return nil, errors.Join(err, tx.Close())
	}
	board, err := scope.board(ctx, tx, req, r.embeddingEnabled(scope.project))
	if err = errors.Join(err, tx.Close()); err != nil {
		return nil, err
	}
	if op == "embedding" {
		enabled := truth(req["enabled"])
		if req["project"] != scope.project || len(scope.scope) == 0 {
			return nil, errors.New("请重新选择项目")
		}
		if err := r.setEmbedding(ctx, scope.project, enabled); err != nil {
			if enabled {
				return nil, errors.New("连接失败，请在本机43651端口启动1024维的local-embed模型后重试")
			}
			return nil, err
		}
		board["embedding"] = enabled
	}
	entries := maps(board["entries"])
	decorateMemory(entries, board)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if revision == r.search {
		r.project = scope.project
		r.current = make(map[string]M, len(entries))
		for _, e := range entries {
			r.current[str(e["stamp"])] = e
		}
	}
	r.mu.Unlock()
	query := strings.TrimSpace(str(req["query"]))
	if query == "" {
		return board, nil
	}
	docs := []memoryDoc{}
	for _, e := range entries {
		if id := str(req["conversationIdFilter"]); id != "" && id != e["conversationId"] {
			continue
		}
		c := obj(e["source"])
		source := platformName(str(c["platform"]))
		category := source + " " + str(c["title"]) + " " + str(c["tags"]) + " " + memoryLabels[str(e["kind"])]
		d := memoryDoc{row: e, text: str(e["content"]), source: source, category: category, conversation: str(e["conversationId"]), role: str(e["role"]), seq: integer(e["seq"])}
		if str(e["summary"]) != "" {
			summary := d
			summary.text = str(e["summary"])
			summary.confirmed = e["retiredBy"] == ""
			docs = append(docs, summary)
		}
		docs = append(docs, d)
	}
	rank := func(scores []float64, fallback bool) M {
		order := []string{}
		for _, d := range rankMemory(docs, query, scores) {
			order = append(order, str(d.row["stamp"]))
		}
		result := stdmaps.Clone(board)
		result["search"] = M{"query": query, "order": memoryUnique(order), "fallback": fallback}
		return result
	}
	if !truth(board["embedding"]) || len(docs) == 0 || op != "read" {
		return rank(nil, false), nil
	}
	textsToSend := []string{}
	for _, d := range docs[:min(160, len(docs))] {
		safe := ""
		if d.row["retiredBy"] == "" {
			safe, _ = scrubMemory(d.text, nil, scope.project, texts(d.row["files"]))
		}
		textsToSend = append(textsToSend, safe)
	}
	type result struct {
		scores []float64
		err    error
	}
	done := make(chan result, 1)
	go func() {
		v, err := r.similarities(ctx, scope.project, query, textsToSend, preview != nil)
		done <- result{v, err}
	}()
	var delay <-chan time.Time
	if preview != nil {
		delay = time.After(90 * time.Millisecond)
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-delay:
			preview(rank(nil, false))
			delay = nil
		case out := <-done:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return rank(out.scores, out.err != nil), nil
		}
	}
}
