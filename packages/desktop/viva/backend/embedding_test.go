package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type vectorTransport func(*http.Request) (*http.Response, error)

func (f vectorTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// 只检验回环模型的协议与授权撤销，不连接用户机器上的模型。
func TestMemoryEmbeddingOptIn(t *testing.T) {
	r := NewMemory(newStoreFixture(t))
	ctx := context.Background()
	project := t.TempDir()
	old := embeddingClient
	defer func() { embeddingClient = old }()
	batch, single := 0, 0
	revoke := false
	embeddingClient = &http.Client{Transport: vectorTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "http" || req.URL.Host != "127.0.0.1:43651" {
			return nil, fmt.Errorf("未限制回环地址")
		}
		res := func(status int, data any) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(jsonText(data)))}, nil
		}
		if req.URL.Path == "/v1/models" {
			return res(200, M{"data": []M{{"id": "local-embed"}}})
		}
		var body M
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		if req.URL.Path != "/v1/embeddings" || body["model"] != "local-embed" || strings.Contains(jsonText(body), "测试凭据") {
			return nil, fmt.Errorf("模型协议或脱敏异常")
		}
		input := texts(body["input"])
		if len(input) > 1 {
			batch++
			return res(422, M{})
		}
		single++
		vector := make([]int, 1024)
		if input[0] == "无关" {
			vector[1] = 1
		} else {
			vector[0] = 3
		}
		if revoke {
			if err := r.setEmbedding(ctx, project, false); err != nil {
				return nil, err
			}
		}
		return res(200, M{"data": []M{{"embedding": vector}}})
	})}
	run := func(q string) ([]float64, error) {
		return r.similarities(ctx, project, q, []string{"无关", "相关"}, false)
	}
	if _, err := run("测试"); err == nil || batch+single != 0 {
		t.Fatal("授权前调用模型")
	}
	if err := r.setEmbedding(ctx, project, true); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		scores, err := run("查询 密码：测试凭据")
		if err != nil || len(scores) != 2 || scores[0] != 0 || scores[1] != 1 {
			t.Fatal("批量回退或相似度异常", err)
		}
	}
	if batch != 1 || single != 4 {
		t.Fatal("缓存未复用")
	}
	revoke = true
	if _, err := run("新的问题"); err == nil || r.embeddingEnabled(project) || len(r.embed.cache) > 0 {
		t.Fatal("撤销授权后仍接收向量")
	}
}
