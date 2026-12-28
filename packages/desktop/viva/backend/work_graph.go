package backend

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func graphTerms(text string) map[string]bool {
	q := memoryTerms(text)
	result := map[string]bool{}
	for _, term := range q.terms {
		result[term] = true
	}
	for i, g := range q.groups {
		if len(g) > 0 {
			result["~"+g[0]] = true
		}
		if i > 12 {
			break
		}
	}
	return result
}

func (r *Memory) graph(ctx context.Context, p string, args M) (M, error) {
	nodes := []M{}
	q := strings.TrimSpace(str(args["query"]))
	if q != "" {
		result, e := r.workSearch(ctx, p, M{"query": q, "limit": 20})
		if e != nil {
			return nil, e
		}
		nodes = append(nodes, M{"source": "question", "text": q})
		nodes = append(nodes, maps(result["items"])...)
	} else {
		list, e := r.confirmed(ctx, p, "", 120, nil, true)
		if e != nil {
			return nil, e
		}
		for _, item := range list {
			item["source"] = "memory"
			item["text"] = item["summary"]
			delete(item, "summary")
			nodes = append(nodes, item)
		}
	}
	terms := make([]map[string]bool, len(nodes))
	var vectors [][]float32
	useModel := args["semantic"] == true && r.embeddingEnabled(p)
	semantic := useModel
	task, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var batch []string
	for i, item := range nodes {
		text := str(item["text"])
		terms[i] = graphTerms(text)
		if semantic {
			text, _ = maskSecrets(text)
			batch = append(batch, storeClip(text, 480))
			if len(batch) == 4 || i == len(nodes)-1 {
				if !r.embeddingEnabled(p) {
					return nil, errContextStale
				}
				v, e := encodeMemory(task, batch)
				if e != nil {
					semantic = false
				} else {
					vectors = append(vectors, v...)
				}
				batch = nil
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if useModel {
		if !r.embeddingEnabled(p) {
			return nil, errContextStale
		}
		if err := r.store.checkWorkSources(p, safeQuestion(q), nodes); err != nil {
			return nil, err
		}
	}
	type neighbor struct {
		index int
		score float64
	}
	edges := []M{}
	seen := map[[2]int]bool{}
	for i := range nodes {
		var near []neighbor
		for j := range nodes {
			if i == j {
				continue
			}
			var score float64
			if semantic {
				for k, x := range vectors[i] {
					score += float64(x) * float64(vectors[j][k])
				}
			} else {
				for key := range terms[i] {
					if terms[j][key] {
						score++
					}
				}
				score /= math.Sqrt(float64(max(1, len(terms[i])*len(terms[j]))))
			}
			if q != "" && i == 0 {
				nodes[j]["similarity"] = score
			}
			if semantic && score >= .48 || !semantic && score >= .16 {
				near = append(near, neighbor{j, score})
			}
		}
		sort.SliceStable(near, func(i, j int) bool { return near[i].score > near[j].score })
		for _, v := range near[:min(len(near), 3)] {
			pair := [2]int{min(i, v.index), max(i, v.index)}
			if !seen[pair] {
				edges = append(edges, M{"a": pair[0], "b": pair[1], "score": v.score})
				seen[pair] = true
			}
		}
		nodes[i]["key"] = fmt.Sprintf("%s-%d", str(nodes[i]["source"]), i)
	}
	return M{"nodes": nodes, "edges": edges, "semantic": semantic}, nil
}
