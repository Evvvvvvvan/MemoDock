package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type localVectors struct {
	sync.Mutex
	cache      map[string][]float32
	order      []string
	connecting map[string]*embeddingAttempt
}
type embeddingAttempt struct{ cancel context.CancelFunc }

func (v *localVectors) clear() {
	v.Lock()
	defer v.Unlock()
	for _, c := range v.connecting {
		c.cancel()
	}
	v.cache = nil
	v.order = nil
	v.connecting = nil
}
func (r *Memory) marker(project string) string {
	return filepath.Join(r.store.Dir, "local-embedding", hash(project))
}
func (r *Memory) embeddingEnabled(project string) bool {
	info, err := os.Stat(r.marker(project))
	return project != "" && err == nil && info.Mode().IsRegular()
}

var errBatch = errors.New("本机模型不支持批量请求")
var embeddingClient = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func localModel(ctx context.Context, input []string, out any) error {
	method, endpoint := "GET", "models"
	var body io.Reader
	if input != nil {
		method, endpoint = "POST", "embeddings"
		body = bytes.NewBufferString(jsonText(M{"model": "local-embed", "input": input}))
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:43651/v1/"+endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := embeddingClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if len(input) > 1 && (resp.StatusCode == 400 || resp.StatusCode == 413 || resp.StatusCode == 422) {
		return errBatch
	}
	if resp.StatusCode != 200 {
		return errors.New("本机模型不可用")
	}
	limit := int64(65536 * max(1, len(input)))
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errors.New("本机模型响应过大")
	}
	return json.Unmarshal(data, out)
}
func checkLocalModel(ctx context.Context) error {
	var models struct{ Data []struct{ ID string } }
	if err := localModel(ctx, nil, &models); err != nil {
		return err
	}
	for _, model := range models.Data {
		if model.ID == "local-embed" {
			return nil
		}
	}
	return errors.New("请检查本机模型名称")
}
func encodeMemory(ctx context.Context, inputs []string) ([][]float32, error) {
	var res struct {
		Data []struct {
			Index     *int
			Embedding []float64
		}
	}
	if err := localModel(ctx, inputs, &res); err != nil {
		return nil, err
	}
	if len(res.Data) == 0 {
		return nil, errors.New("本机模型未返回向量")
	}
	out := make([][]float32, len(inputs))
	if len(res.Data) != len(out) {
		return nil, errBatch
	}
	for _, row := range res.Data {
		idx := 0
		if row.Index != nil {
			idx = *row.Index
		} else if len(out) > 1 {
			return nil, errBatch
		}
		if idx < 0 || idx >= len(out) || out[idx] != nil {
			return nil, errBatch
		}
		if len(row.Embedding) != 1024 {
			return nil, errors.New("请检查本机模型维度")
		}
		norm := 0.
		for _, v := range row.Embedding {
			norm += v * v
		}
		if norm == 0 || math.IsInf(norm, 0) || math.IsNaN(norm) {
			return nil, errors.New("本机模型向量无效")
		}
		norm = math.Sqrt(norm)
		out[idx] = make([]float32, 1024)
		for i, v := range row.Embedding {
			out[idx][i] = float32(v / norm)
		}
	}
	return out, nil
}

func (r *Memory) setEmbedding(ctx context.Context, project string, enabled bool) error {
	file := r.marker(project)
	v := &r.embed
	v.Lock()
	if old := v.connecting[file]; old != nil {
		old.cancel()
		delete(v.connecting, file)
	}
	if !enabled {
		defer v.Unlock()
		v.cache = nil
		v.order = nil
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if v.connecting == nil {
		v.connecting = map[string]*embeddingAttempt{}
	}
	timeout, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	attempt := &embeddingAttempt{cancel}
	v.connecting[file] = attempt
	v.Unlock()
	err := checkLocalModel(timeout)
	if err == nil {
		_, err = encodeMemory(timeout, []string{"本地检索"})
	}
	v.Lock()
	defer v.Unlock()
	if v.connecting[file] != attempt {
		return context.Canceled
	}
	delete(v.connecting, file)
	if err != nil {
		return err
	}
	if err := timeout.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func memoryPassages(text string) []string {
	parts := []string{}
	for text != "" && len(parts) < 16 {
		part := storeClip(text, 480)
		if len(part) < len(text) {
			last := strings.LastIndexByte(part, '\n')
			if text[len(part)] == '\n' {
				last = len(part)
			}
			if last > 0 && memoryLen(text[:last]) > 200 {
				part = text[:last+1]
			}
		}
		text = text[len(part):]
		if piece := strings.TrimSpace(part); piece != "" {
			parts = append(parts, piece)
		}
	}
	return parts
}
func (r *Memory) similarities(parent context.Context, project, query string, inputs []string, preview bool) ([]float64, error) {
	budget := 8 * time.Second
	if preview {
		budget = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	check := func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !r.embeddingEnabled(project) {
			return errors.New("本项目语义检索已关闭")
		}
		return nil
	}
	if err := check(); err != nil {
		return nil, err
	}
	if err := checkLocalModel(ctx); err != nil {
		return nil, err
	}
	question, _ := maskSecrets(storeClip(query, 512))
	groups := [][]string{}
	parts := []string{question}
	for _, text := range inputs[:min(160, len(inputs))] {
		g := memoryPassages(text)
		g = g[:min(len(g), 401-len(parts))]
		groups = append(groups, g)
		parts = append(parts, g...)
		if len(parts) == 401 {
			break
		}
	}
	v := &r.embed
	vectors := map[string][]float32{}
	pending := []string{}
	v.Lock()
	for _, s := range parts {
		if _, ok := vectors[s]; ok {
			continue
		}
		vectors[s] = v.cache[hash(s)]
		if vectors[s] == nil {
			pending = append(pending, s)
		}
	}
	v.Unlock()
	// 批量顺序不可核实时改为单条。每次发送前重新检查授权，兼容独立 Stdio 进程撤销。
	for batch := 4; len(pending) > 0; {
		if err := check(); err != nil {
			return nil, err
		}
		texts := pending[:min(batch, len(pending))]
		encoded, err := encodeMemory(ctx, texts)
		if errors.Is(err, errBatch) && batch > 1 {
			batch = 1
			continue
		}
		if err != nil {
			return nil, err
		}
		v.Lock()
		if err := check(); err != nil {
			v.Unlock()
			return nil, err
		}
		if v.cache == nil {
			v.cache = map[string][]float32{}
		}
		for i, s := range texts {
			key := hash(s)
			if v.cache[key] == nil {
				if len(v.order) >= 1024 {
					delete(v.cache, v.order[0])
					v.order = v.order[1:]
				}
				v.order = append(v.order, key)
			}
			v.cache[key] = encoded[i]
			vectors[s] = encoded[i]
		}
		v.Unlock()
		pending = pending[len(texts):]
	}
	if err := check(); err != nil {
		return nil, err
	}
	scores := make([]float64, len(groups))
	q := vectors[question]
	for i, g := range groups {
		for _, part := range g {
			score := 0.
			for j, x := range vectors[part] {
				score += float64(x) * float64(q[j])
			}
			scores[i] = max(score, scores[i])
		}
	}
	return scores, nil
}
