package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"
)

func tokenWindow(text string, hit, budget int) string {
	units := utf16.Encode([]rune(text))
	if len(units) <= budget {
		return text
	}
	start := func(n int) int { return min(len(units)-n, max(0, hit-int(float64(n)*.35))) }
	lo, hi := 0, min(len(units), budget*4)
	for lo < hi {
		n := (lo + hi + 1) / 2
		s := start(n)
		if EstimateTokens(string(utf16.Decode(units[s:s+n]))) <= budget {
			lo = n
		} else {
			hi = n - 1
		}
	}
	begin := start(lo)
	end := begin + lo
	part := units[begin:end]
	if len(part) > 0 && part[0] >= 0xdc00 && part[0] <= 0xdfff {
		part = part[1:]
	}
	if len(part) > 0 && part[len(part)-1] >= 0xd800 && part[len(part)-1] <= 0xdbff {
		part = part[:len(part)-1]
	}
	body := strings.TrimSpace(string(utf16.Decode(part)))
	if begin > 0 {
		body = "…" + body
	}
	if end < len(units) {
		body += "…"
	}
	return body
}

func recallTruncate(text string, keywords []string, budget int) (string, bool) {
	original := EstimateTokens(text)
	if original <= budget {
		return text, false
	}
	lower := strings.ToLower(text)
	hit := -1
	for _, keyword := range keywords {
		if n := strings.Index(lower, keyword); n >= 0 {
			hit = memoryLen(lower[:n])
			break
		}
	}
	note := fmt.Sprintf("\n[已按Token预算截断，原文约%d tokens，可用get_conversation按seq读取完整内容]", original)
	return tokenWindow(text, hit, budget-EstimateTokens(note)-1) + note, true
}

func roleName(role string) string {
	switch role {
	case "user":
		return "用户"
	case "assistant":
		return "助手"
	default:
		return "系统"
	}
}
func (region recallRegion) excerpt(keywords []string, budget int) (string, bool) {
	blocks := []string{}
	for _, u := range region.units {
		tag := fmt.Sprintf("#%d", u.start)
		if u.start != u.end {
			tag += fmt.Sprintf("-%d", u.end)
		}
		body := u.body
		if u.thinking != "" {
			preview := u.thinking
			if EstimateTokens(preview) > 160 {
				preview, _ = recallTruncate(preview, keywords, 140)
			}
			body = "<thinking>\n" + preview + "\n</thinking>\n" + body
		}
		blocks = append(blocks, "【"+roleName(u.role)+"】("+tag+")\n"+body)
	}
	return recallTruncate(strings.Join(blocks, "\n\n"), keywords, budget)
}

func (d *delivery) compute(ctx context.Context, tx *Store, opts M) (M, error) {
	global := memoryLimit(opts["globalBudget"], 9600, 400, 64000)
	soft := memoryLimit(opts["regionSoftBudget"], 800, 200, 4000)
	hard := memoryLimit(opts["regionHardBudget"], 1200, soft, 6000)
	thinking := opts["includeThinking"] != false
	display := d.process
	if EstimateTokens(display) > global/3 {
		display = "沿用请求中的原值"
	}
	queries := []string{}
	if d.query != "" {
		queries = append(queries, d.query)
	}
	queries = append(queries, d.alternatives...)
	scope := memoryJSON([]any{queries, opts["platforms"], opts["from"], opts["to"], thinking, soft, hard})
	coverage := "covered:" + recallHash(scope, 0) + ":"
	delivered, covered := map[string]bool{}, map[string]bool{}
	rows, err := tx.Query("SELECT delivered_units_json FROM recall_deliveries WHERE process_id=? AND caller_id=?", d.process, d.caller)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var ids []string
		if json.Unmarshal([]byte(str(row["delivered_units_json"])), &ids) != nil {
			continue
		}
		for _, id := range ids {
			delivered[id] = true
			if s, ok := strings.CutPrefix(id, coverage); ok {
				covered[s] = true
			}
		}
	}
	pending, err := recallCandidates(ctx, tx, opts, queries, len(covered)+61)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, id := range pending {
		if !covered[id] {
			ids = append(ids, id)
		}
	}
	next := len(ids) > 60
	ids = ids[:min(60, len(ids))]
	var names, literals []string
	for _, q := range queries {
		words, exact := splitSearch(indexLower(q))
		literals = append(literals, exact...)
		names = append(names, strings.Fields(words)...)
		names = append(names, exact...)
	}
	keywords := []string{}
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			continue
		}
		for _, v := range append([]string{n}, recallWords.FindAllString(n, -1)...) {
			if !seen[v] {
				keywords = append(keywords, v)
				seen[v] = true
			}
		}
	}
	sort.SliceStable(keywords, func(i, j int) bool { return memoryLen(keywords[i]) > memoryLen(keywords[j]) })
	keywords = keywords[:min(len(keywords), 24)]
	candidates := []*recallConversation{}
	rank := recallRank{df: map[string]int{}, main: recallQueryTerms(d.query), literals: literals}
	for _, alt := range d.alternatives {
		terms := recallQueryTerms(alt)
		if len(terms) > 0 {
			rank.alts = append(rank.alts, terms)
		}
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		conv, err := tx.Conversation(id)
		if err != nil {
			return nil, err
		}
		c := buildRecall(conv, thinking, names, literals)
		if len(c.units) == 0 {
			continue
		}
		candidates = append(candidates, c)
		for _, u := range c.units {
			rank.total++
			rank.avg += float64(u.content.length + u.thought.length)
			for k := range u.content.freq {
				rank.df[k]++
			}
			for k := range u.thought.freq {
				if u.content.freq[k] == 0 {
					rank.df[k]++
				}
			}
		}
	}
	rank.avg /= float64(max(1, rank.total))
	query := d.query
	if query == "" {
		query = "指定筛选条件"
	}
	if len(candidates) == 0 && !next {
		d.status = "empty"
		msg := "未在MemoDock记忆库中召回与“" + tokenWindow(query, 0, global/2) + "”相关的对话片段（processId: " + display + "）。可尝试调整时间范围或补充同义/跨语言alternatives扩展词。"
		return M{"processId": d.process, "totalCandidates": 0, "returnedRegions": 0, "hasMore": false, "deliveredTokens": 0, "formattedText": msg, "regions": []M{}}, nil
	}
	sorted := []recallRegion{}
	for i, c := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sorted = append(sorted, rank.regions(c, i, soft, hard, len(queries) == 0, delivered)...)
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].score > sorted[j].score || sorted[i].score == sorted[j].score && sorted[i].conv.updated > sorted[j].conv.updated
	})
	if d.query == "" {
		query = "(按时间/平台浏览)"
	}
	query = strings.Join(append([]string{query}, d.alternatives...), "、")
	header := fmt.Sprintf("# MemoDock跨会话原文召回结果\n- **processId**: `%s`\n- **查询**: %s\n- **命中统计**: 本批候选会话 %d 个", display, tokenWindow(query, 0, min(400, global/8)), len(candidates))
	if EstimateTokens(header) > global/2 {
		header = "# MemoDock · processId: `" + display + "`"
	}
	end := "当前检索范围内没有更多相关片段。"
	nextPage := "仍有未展示片段，可复用此processId继续调用recall拉取下一页。"
	remaining := global - EstimateTokens(header+"\n"+nextPage)
	regions := []M{}
	more := false
	var sections strings.Builder
	for i, r := range sorted {
		c := r.conv
		name := platformName(c.platform)
		first, last := r.units[0].start, r.units[len(r.units)-1].end
		source := fmt.Sprintf("%s#%d-%d", c.id, first, last)
		prefix := fmt.Sprintf("\n\n## [%d] %s\n- **平台**: %s | **时间**: %s | **出处**: `%s` | **相关度**: %v\n\n", i+1, tokenWindow(c.title, 0, min(120, global/10)), name, c.updated, source, r.score)
		if len(regions) == 0 && remaining-EstimateTokens(prefix) < 100 {
			prefix = "\n\n## " + name + " · `" + source + "`\n\n"
		}
		budget := min(hard, remaining-EstimateTokens(prefix))
		if budget < 100 {
			more = true
			break
		}
		excerpt, truncated := r.excerpt(keywords, budget)
		tokens := EstimateTokens(excerpt)
		sections.WriteString(prefix + excerpt)
		remaining -= EstimateTokens(prefix + excerpt)
		evidence := M{"conversationId": c.id, "platform": c.platform, "title": c.title, "seqStart": first, "seqEnd": last, "sourceRef": source, "score": r.score, "tokens": tokens}
		d.evidence = append(d.evidence, evidence)
		region := M{"platformName": name, "updatedAt": c.updated, "excerpt": excerpt, "truncated": truncated}
		for k, v := range evidence {
			region[k] = v
		}
		regions = append(regions, region)
		for _, u := range r.units {
			d.ids = append(d.ids, u.id)
		}
	}
	if !more && next {
		for _, id := range ids {
			d.ids = append(d.ids, coverage+id)
		}
		more = true
	}
	if more {
		end = nextPage
	}
	formatted := header + "\n" + end + sections.String()
	d.status = "exhausted"
	if len(regions) > 0 {
		d.status = "ok"
		d.tokens = EstimateTokens(formatted)
	}
	return M{"processId": d.process, "totalCandidates": len(candidates), "returnedRegions": len(regions), "hasMore": more, "deliveredTokens": d.tokens, "formattedText": formatted, "regions": regions}, nil
}
