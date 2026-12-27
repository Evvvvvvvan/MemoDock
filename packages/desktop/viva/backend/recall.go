package backend

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
)

func EstimateTokens(s string) int {
	cjk, other := 0, 0
	for _, v := range s {
		if v >= 0x3400 && v <= 0x9fff || v >= 0xf900 && v <= 0xfaff || v >= 0x3000 && v <= 0x303f || v >= 0xff00 && v <= 0xffef {
			cjk++
		} else {
			other += utf16.RuneLen(v)
		}
	}
	return cjk + (other+3)/4
}

func recallHash(text string, limit int) string {
	a, b := uint32(0x811c9dc5), uint32(0x050c5d1f)
	for i, c := range utf16.Encode([]rune(text)) {
		if limit > 0 && i >= limit {
			break
		}
		a = (a ^ uint32(c&255)) * 0x01000193
		b = (b ^ uint32(c>>8) ^ uint32(c&255)) * 0x01000193
	}
	return fmt.Sprintf("%08x%08x", a, b)
}
func recallRandom(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type delivery struct {
	process, caller, query string
	alternatives, ids      []string
	evidence               []M
	tokens                 int
	status                 string
}

func (r *Memory) Activity(limit int) ([]M, error) {
	rows, err := r.store.Query(`SELECT id,process_id processId,caller_id callerId,query,alternatives_json,evidence_json,delivered_tokens deliveredTokens,
 hit_count hitCount,status,created_at createdAt FROM recall_deliveries ORDER BY created_at DESC,rowid DESC LIMIT ?`, memoryLimit(limit, 50, 1, 200))
	for _, row := range rows {
		for _, k := range []string{"evidence", "alternatives"} {
			var vals []any
			if json.Unmarshal([]byte(str(row[k+"_json"])), &vals) != nil || vals == nil {
				vals = []any{}
			}
			row[k] = vals
			delete(row, k+"_json")
		}
	}
	return rows, err
}

func (r *Memory) record(d *delivery) error {
	ts := now()
	return r.store.Transaction(func(tx *Store) error {
		err := tx.Exec(`INSERT INTO recall_contexts (process_id,caller_id,created_at,updated_at) VALUES (?,?,?,?)
  ON CONFLICT(process_id) DO UPDATE SET caller_id=excluded.caller_id,updated_at=excluded.updated_at`, d.process, d.caller, ts, ts)
		if err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO recall_deliveries (id,process_id,caller_id,query,alternatives_json,delivered_units_json,evidence_json,
    delivered_tokens,hit_count,status,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			"rd_"+recallRandom(8), d.process, d.caller, d.query, jsonText(d.alternatives), jsonText(d.ids), jsonText(d.evidence), d.tokens, len(d.evidence), d.status, ts)
	})
}

// 同轮并发等待上一个响应写出，取消时不推进游标。重试以数据库当前快照重新计算，避免独立进程写入后复用旧证据。
func (r *Memory) Recall(ctx context.Context, opts M) (M, func(bool), error) {
	d := &delivery{caller: storeClip(strings.TrimSpace(str(opts["callerId"])), 64), process: strings.TrimSpace(str(opts["processId"])), query: strings.TrimSpace(str(opts["query"])), ids: []string{}, alternatives: []string{}, evidence: []M{}}
	if d.caller == "" {
		d.caller = "api"
	}
	if d.process == "" {
		d.process = "rec_" + recallRandom(6)
	}
	key := jsonText([]string{d.caller, d.process})
	r.mu.Lock()
	generation := r.generation
	for r.rounds[key] != nil {
		prev := r.rounds[key]
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-prev:
		}
		r.mu.Lock()
	}
	done := make(chan struct{})
	r.rounds[key] = done
	r.mu.Unlock()
	var once sync.Once
	finish := func(ok bool) {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if ok && generation == r.generation {
				if err := r.record(d); err != nil {
					log.Print("召回审计写入失败", err)
				}
			}
			delete(r.rounds, key)
			close(done)
		})
	}
	for _, alt := range texts(opts["alternatives"]) {
		q := strings.TrimSpace(alt)
		if q != "" && !strings.EqualFold(q, d.query) {
			d.alternatives = append(d.alternatives, q)
		}
	}
	d.alternatives = memoryUnique(d.alternatives)
	d.alternatives = d.alternatives[:min(len(d.alternatives), 8)]
	tx, err := OpenSnapshot(r.store.Dir)
	var result M
	if err == nil {
		result, err = d.compute(ctx, tx, opts)
		err = errors.Join(err, tx.Close())
	}
	r.mu.Lock()
	stale := generation != r.generation
	r.mu.Unlock()
	if stale {
		err = context.Canceled
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		finish(false)
		return nil, nil, err
	}
	return result, finish, nil
}

func recallCandidates(ctx context.Context, tx *Store, opts M, queries []string, limit int) ([]string, error) {
	where := ""
	args := []any{}
	if platforms := texts(opts["platforms"]); len(platforms) > 0 {
		where += " AND c.platform IN (SELECT value FROM json_each(?))"
		args = append(args, jsonText(platforms))
	}
	if str(opts["from"]) != "" {
		where += " AND c.updated_at>=?"
		args = append(args, opts["from"])
	}
	if str(opts["to"]) != "" {
		where += " AND c.updated_at<=?"
		args = append(args, opts["to"])
	}
	ids := []string{}
	if len(queries) == 0 {
		rows, err := tx.Query("SELECT c.id FROM conversations c WHERE 1=1"+where+" ORDER BY c.updated_at DESC,c.id LIMIT ?", append(args, limit)...)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			ids = append(ids, str(row["id"]))
		}
		return ids, nil
	}
	scores := map[string]float64{}
	find := func(term string, n int, weight float64) error {
		search := archiveQuery{from: "conversations c"}
		rank := search.search(term)
		params := append(search.args, args...)
		rows, err := tx.Query("SELECT c.id"+search.clause()+where+" ORDER BY "+rank+"c.updated_at DESC,c.id LIMIT ?", append(params, n)...)
		if err != nil {
			return err
		}
		for i, row := range rows {
			id := str(row["id"])
			if _, ok := scores[id]; !ok {
				ids = append(ids, id)
			}
			scores[id] += weight * (1 / float64(i+1))
		}
		return ctx.Err()
	}
	for i, q := range queries {
		weight := 1.
		if i > 0 {
			weight = .72
		}
		if err := find(q, limit, weight); err != nil {
			return nil, err
		}
		_, literals := splitSearch(q)
		if parts := strings.Fields(q); len(scores) < 15 && len(parts) > 1 && len(literals) == 0 {
			for _, part := range parts[:min(6, len(parts))] {
				if err := find(part, 25, .45*weight); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return scores[ids[i]] > scores[ids[j]] })
	return ids[:min(limit, len(ids))], nil
}

type recallTerms struct {
	freq   map[string]int
	length int
}

func recallQueryTerms(q string) []string {
	words, literals := splitSearch(indexLower(q))
	return memoryUnique(append(strings.Fields(TokenizeForFts(words)), literals...))
}

func recallFreq(text string, literals []string) recallTerms {
	tokens := strings.Fields(TokenizeForFts(text))
	if len(literals) > 0 {
		lower := indexLower(text)
		for _, term := range literals {
			if strings.Contains(lower, term) {
				tokens = append(tokens, term)
			}
		}
	}
	freq := map[string]int{}
	for _, t := range tokens {
		freq[t]++
	}
	return recallTerms{freq, len(tokens)}
}

type recallUnit struct {
	id, role, body, thinking string
	start, end, tokens       int
	content, thought         recallTerms
	raw, smooth              float64
}
type recallConversation struct {
	id, title, platform, updated string
	tags                         []string
	units                        []*recallUnit
}
type recallRegion struct {
	conv  *recallConversation
	units []*recallUnit
	score float64
}

func buildRecall(conv M, thinking bool, names, literals []string) *recallConversation {
	c := &recallConversation{id: str(conv["id"]), title: str(conv["title"]), updated: str(conv["updatedAt"]), platform: str(conv["platform"]), tags: texts(conv["tags"])}
	for _, msg := range maps(conv["messages"]) {
		body, thought := strings.TrimSpace(str(msg["content"])), ""
		files := []string{}
		for _, a := range maps(msg["attachments"]) {
			name := str(a["filename"])
			name = strings.TrimSpace(name[strings.LastIndexAny(name, "/\\")+1:])
			for _, term := range names {
				if strings.Contains(strings.ToLower(name), term) {
					files = append(files, name)
					break
				}
			}
		}
		if len(files) > 0 {
			body = strings.TrimSpace(body + "\n【附件名】" + strings.Join(files, "、"))
		}
		if thinking {
			thought = strings.TrimSpace(str(msg["thinking"]))
		}
		if body == "" && thought == "" {
			continue
		}
		seq, role := integer(msg["seq"]), str(msg["role"])
		if len(c.units) == 0 || c.units[len(c.units)-1].role != role {
			c.units = append(c.units, &recallUnit{role: role, start: seq})
		}
		u := c.units[len(c.units)-1]
		u.end = seq
		if body != "" {
			u.body = strings.TrimSpace(u.body + "\n\n" + body)
		}
		if thought != "" {
			u.thinking = strings.TrimSpace(u.thinking + "\n\n" + thought)
		}
	}
	for _, u := range c.units {
		span := fmt.Sprintf("%d-%d", u.start, u.end)
		prefix := c.id + "|" + u.role + "|" + span + "|"
		u.id = c.id + ":" + span + ":" + recallHash(prefix+storeClip(u.body, 257), memoryLen(prefix)+256)
		u.content = recallFreq(u.body, literals)
		if u.thinking != "" {
			u.thought = recallFreq(u.thinking, literals)
		}
		u.tokens = EstimateTokens(u.body) + min(240, EstimateTokens(u.thinking))
	}
	return c
}

type recallRank struct {
	literals []string
	total    int
	avg      float64
	df       map[string]int
	main     []string
	alts     [][]string
}

func (a *recallRank) bm25(terms []string, d recallTerms, avg float64) float64 {
	score := 0.
	for _, term := range terms {
		freq := float64(d.freq[term])
		if freq == 0 {
			continue
		}
		count := float64(a.df[term])
		idf := math.Log(1 + (float64(a.total)-count+.5)/(count+.5))
		score += idf * (freq * 1.5 / (freq + .5*(.25+.75*float64(d.length)/max(1, avg))))
	}
	return score
}

func (a *recallRank) regions(c *recallConversation, idx, soft, hard int, browse bool, delivered map[string]bool) []recallRegion {
	title := recallFreq(c.title+" "+strings.Join(c.tags, " "), a.literals)
	avg := float64(max(title.length, 6))
	alt := 0.
	for _, terms := range a.alts {
		alt = max(alt, a.bm25(terms, title, avg))
	}
	titleScore := a.bm25(a.main, title, avg)*.35 + alt*.72*.35
	units := c.units
	high, raw := 0., 0.
	best := 0
	sums := make([]int, len(units)+1)
	for i, u := range units {
		sums[i+1] = sums[i] + u.tokens
		weight := 1.
		if u.role == "user" {
			weight = 2.5
		} else if u.role == "system" {
			weight = .5
		}
		score := func(terms []string) float64 {
			return a.bm25(terms, u.content, a.avg)*weight + a.bm25(terms, u.thought, a.avg)*.6
		}
		first, rest := 0., 0.
		for _, terms := range a.alts {
			v := score(terms)
			first, rest = max(v, first), rest+min(v, first)
		}
		u.raw = score(a.main) + first*.72 + min(rest*.12, first*.35)
		if browse {
			u.raw = max(.1, 1/float64(idx+1))
		}
		if u.raw > raw {
			raw = u.raw
			best = i
		}
	}
	if raw <= 0 && titleScore <= 0 {
		return nil
	}
	for i, u := range units {
		for k, w := range []float64{.08, .22, .4, .22, .08} {
			j := i + k - 2
			if j >= 0 && j < len(units) {
				u.smooth += units[j].raw * w
			}
		}
		high = max(high, u.smooth)
	}
	peaks := []int{}
	for i, u := range units {
		if u.smooth >= max(.05, high*.25) && (i == 0 || u.smooth >= units[i-1].smooth) && (i+1 == len(units) || u.smooth >= units[i+1].smooth) {
			peaks = append(peaks, i)
		}
	}
	if len(peaks) == 0 {
		peaks = []int{best}
	}
	type span struct{ start, end int }
	spans := []span{}
	for _, peak := range peaks {
		s, e := peak, peak
		if units[peak].role == "assistant" && s > 0 && units[s-1].role == "user" {
			s--
		} else if units[peak].role == "user" && e+1 < len(units) && units[e+1].role == "assistant" {
			e++
		}
		threshold := max(.04, units[peak].smooth*.25)
		for s > 0 && units[s-1].smooth >= threshold && sums[e+1]-sums[s-1] <= soft {
			s--
		}
		for e+1 < len(units) && units[e+1].smooth >= threshold && sums[e+2]-sums[s] <= soft {
			e++
		}
		spans = append(spans, span{s, e})
	}
	sort.Slice(spans, func(i, j int) bool {
		return spans[i].start < spans[j].start || spans[i].start == spans[j].start && spans[i].end < spans[j].end
	})
	merged := []span{}
	for _, cur := range spans {
		if len(merged) > 0 {
			prev := &merged[len(merged)-1]
			end := max(cur.end, prev.end)
			if cur.start <= prev.end || cur.start == prev.end+1 && sums[end+1]-sums[prev.start] <= hard*3/2 {
				prev.end = end
				continue
			}
		}
		merged = append(merged, cur)
	}
	out := []recallRegion{}
	for _, sp := range merged {
		s, e := sp.start, sp.end
		for s <= e && delivered[units[s].id] {
			s++
		}
		for s <= e && delivered[units[e].id] {
			e--
		}
		if s > e {
			continue
		}
		sm, raw := 0., 0.
		for _, u := range units[s : e+1] {
			sm = max(sm, u.smooth)
			raw = max(raw, u.raw)
		}
		out = append(out, recallRegion{c, units[s : e+1], math.Round((sm+.35*raw+titleScore)*1e4) / 1e4})
	}
	return out
}

var recallWords = regexp.MustCompile("[\u3400-\u9fff\uf900-\ufaff]+|[a-z0-9_]{2,}")
