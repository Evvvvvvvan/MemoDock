package backend

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"time"
)

func vectorBlob(vector []float32) []byte {
	raw := make([]byte, 4*len(vector))
	for i, x := range vector {
		binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(x))
	}
	return raw
}

func vectorScore(raw []byte, vector []float32) float64 {
	if len(raw) != 4*len(vector) {
		return 0
	}
	var score float64
	for i, x := range vector {
		score += float64(x) * float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:])))
	}
	if math.IsNaN(score) || score > 1.001 {
		return 0
	}
	return score
}

// 每次只取一小批未建向量的段落。中途模型退出时，已写入的部分可以继续使用。
func (r *Memory) embedDocument(ctx context.Context, project, id string) (int, error) {
	if !r.embeddingEnabled(project) {
		return 0, errors.New("请先在当前项目开启本机语义检索")
	}
	if err := checkLocalModel(ctx); err != nil {
		return 0, err
	}
	doc, err := r.store.One("SELECT attachment,digest FROM work_documents WHERE project=? AND id=?", project, id)
	if err != nil {
		return 0, err
	}
	if doc == nil {
		return 0, errContextStale
	}
	checkAttachment := func(tx *Store) error {
		if attachment := str(doc["attachment"]); attachment != "" {
			file, e := tx.scopedAttachment(project, attachment)
			if e != nil {
				return e
			}
			if file["sha256"] != doc["digest"] || !truth(file["localPath"]) {
				return errContextStale
			}
		}
		return nil
	}
	total := 0
	var after any = 0
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		if err := checkAttachment(r.store); err != nil {
			return total, err
		}
		// FTS的part列不参与索引。沿rowid向后读，单条回退也只推进已提交的部分。
		rows, err := r.store.Query(`SELECT f.rowid cursor,f.part,f.heading,f.body text FROM work_fts f
			WHERE f.document=? AND f.rowid>? AND NOT EXISTS(SELECT 1 FROM work_vectors v
			WHERE v.document=f.document AND v.part=f.part) ORDER BY f.rowid LIMIT 4`, id, after)
		if err != nil || len(rows) == 0 {
			return total, err
		}
		input := []string{}
		for _, row := range rows {
			text, _ := maskSecrets(str(row["heading"]) + "\n" + str(row["text"]))
			input = append(input, text)
		}
		if !r.embeddingEnabled(project) {
			return total, context.Canceled
		}
		vectors, e := encodeMemory(ctx, input)
		if errors.Is(e, errBatch) {
			rows = rows[:1]
			vectors, e = encodeMemory(ctx, input[:1])
		}
		if e != nil {
			return total, e
		}
		written := 0
		e = r.store.Transaction(func(tx *Store) error {
			if !r.embeddingEnabled(project) {
				return context.Canceled
			}
			if err := checkAttachment(tx); err != nil {
				return err
			}
			for i, v := range vectors {
				n, e := tx.Changes("INSERT OR IGNORE INTO work_vectors VALUES(?,?,?)", id, rows[i]["part"], vectorBlob(v))
				if e != nil {
					return e
				}
				written += n
			}
			return nil
		})
		if e != nil {
			return total, e
		}
		total += written
		after = rows[len(rows)-1]["cursor"]
	}
}

// 融合关键词和向量排名，保留精确词命中。向量在库内按项目限制读取，不把整库正文交给模型。
func (s *Store) vectorMatches(ctx context.Context, project string, team bool, query []float32) ([]M, error) {
	where, args, e := s.knowledgeScope(project, team)
	if e != nil {
		return nil, e
	}
	top := []M{}
	e = s.eachRow(`SELECT v.document documentId,v.part,v.vector FROM work_vectors v
		JOIN work_documents d ON d.id=v.document WHERE `+where, args, func(row M) (bool, error) {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		raw, _ := row["vector"].([]byte)
		score := vectorScore(raw, query)
		if score < .45 || len(top) == 40 && score <= num(top[39]["similarity"]) {
			return false, nil
		}
		delete(row, "vector")
		row["similarity"] = score
		i := sort.Search(len(top), func(i int) bool { return num(top[i]["similarity"]) < score })
		top = append(top, nil)
		copy(top[i+1:], top[i:])
		top[i] = row
		if len(top) > 40 {
			top = top[:40]
		}
		return false, nil
	})
	if e != nil || len(top) == 0 {
		return nil, e
	}
	ids := make([][2]any, len(top))
	for i, x := range top {
		ids[i] = [2]any{x["documentId"], x["part"]}
	}
	rows, e := s.Query(chunkSelect+where+` AND (d.id,f.part) IN
		(SELECT json_extract(value,'$[0]'),json_extract(value,'$[1]') FROM json_each(?))`, append(args, jsonText(ids))...)
	if e != nil {
		return nil, e
	}
	index := map[string]M{}
	for _, x := range rows {
		index[chunkKey(x)] = x
	}
	for i, hit := range top {
		row := index[chunkKey(hit)]
		if row == nil {
			return nil, errContextStale
		}
		row["similarity"] = hit["similarity"]
		top[i] = row
	}
	return top, nil
}

func fuseKnowledge(keyword, semantic []M) []M {
	fused := []M{}
	byKey := map[string]M{}
	for _, list := range [][]M{keyword, semantic} {
		for i, row := range list {
			key := chunkKey(row)
			hit := byKey[key]
			if hit == nil {
				hit = row
				hit["source"] = "knowledge"
				byKey[key] = hit
				fused = append(fused, hit)
			}
			if row["similarity"] != nil {
				hit["similarity"] = row["similarity"]
			}
			hit["rank"] = num(hit["rank"]) + 1/float64(61+i)
		}
	}
	sort.SliceStable(fused, func(i, j int) bool { return num(fused[i]["rank"]) > num(fused[j]["rank"]) })
	return fused[:min(20, len(fused))]
}

func rerankKnowledge(ctx context.Context, q string, items []M) error {
	task, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	texts := []string{}
	for _, item := range items {
		text, _ := maskSecrets(str(item["text"]))
		texts = append(texts, text)
	}
	var res struct {
		Results []struct {
			Index *int     `json:"index"`
			Score *float64 `json:"relevance_score"`
		}
	}
	if err := modelPost(task, "http://127.0.0.1:43653/v1/rerank", M{"model": "local-rerank", "query": q, "documents": texts, "top_n": len(texts)}, &res); err != nil {
		return err
	}
	if len(res.Results) != len(items) {
		return errModel
	}
	scores := map[int]float64{}
	for _, v := range res.Results {
		if v.Index == nil || *v.Index < 0 || *v.Index >= len(items) || v.Score == nil {
			return errModel
		}
		if _, ok := scores[*v.Index]; ok {
			return errModel
		}
		scores[*v.Index] = *v.Score
	}
	for i, row := range items {
		row["rerank"] = scores[i]
	}
	sort.SliceStable(items, func(i, j int) bool { return num(items[i]["rerank"]) > num(items[j]["rerank"]) })
	return nil
}

func (r *Memory) findKnowledge(ctx context.Context, project, q string, team, rerank bool) ([]M, bool, error) {
	keyword, e := r.store.knowledgeMatches(project, q, team)
	if e != nil {
		return nil, false, e
	}
	var semantic []M
	fallback := false
	if !team && r.embeddingEnabled(project) {
		vectors, err := encodeMemory(ctx, []string{q})
		if err == nil && r.embeddingEnabled(project) {
			semantic, e = r.store.vectorMatches(ctx, project, team, vectors[0])
			if e != nil {
				return nil, false, e
			}
		} else {
			fallback = true
		}
	}
	items := fuseKnowledge(keyword, semantic)
	for _, row := range items {
		row["text"], _ = maskSecrets(str(row["text"]))
		row["heading"], _ = maskSecrets(str(row["heading"]))
	}
	if len(items) > 0 && rerank && !team && rerankKnowledge(ctx, q, items) != nil {
		fallback = true
	}
	return items, fallback, ctx.Err()
}
