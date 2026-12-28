package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var errRemoteWork = errors.New("团队服务未返回有效结果，请检查HTTPS地址、共享权限或成员凭据")

// 团队地址和成员凭据仅用于当前请求。只转发检索词，禁止代理跳转、发送本机证据和持久化凭据。
func teamMatches(ctx context.Context, team M, q string) ([]M, error) {
	server, e := url.Parse(strings.TrimSpace(str(team["url"])))
	token := strings.TrimSpace(str(team["credential"]))
	if e != nil || server.Hostname() == "" || server.User != nil || server.RawQuery != "" || server.Fragment != "" ||
		(server.Path != "/work/" && server.Path != "/work" && server.Path != "" && server.Path != "/") ||
		(server.Scheme != "https" && !(server.Scheme == "http" && net.ParseIP(server.Hostname()).IsLoopback())) ||
		!memoryMatch(`^mdw1\.[a-f0-9]{24}\.[a-f0-9]{24}\.[a-f0-9]{64}$`, token) || safeQuestion(q) == "" {
		return nil, errRemoteWork
	}
	server.Path, server.RawPath = "/work/ask", ""
	call, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(call, "POST", server.String(), bytes.NewBufferString(jsonText(M{"query": q, "source": "knowledge", "limit": 5})))
	if e != nil {
		return nil, errRemoteWork
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-MemoDock-Shared", "1")
	resp, e := workModelClient.Do(req)
	if e != nil {
		return nil, errRemoteWork
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errRemoteWork
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var result struct {
		Items []struct {
			Name, Text, DocumentID string
			Part                   int
		}
	}
	if e != nil || json.Unmarshal(raw, &result) != nil || result.Items == nil || len(result.Items) > 5 {
		return nil, errRemoteWork
	}
	out := []M{}
	for _, item := range result.Items {
		if item.Part <= 0 || !workFilename(item.Name) || len(item.Text) > 16384 || !memoryMatch("^[0-9a-f]{24}$", item.DocumentID) {
			return nil, errRemoteWork
		}
		body, _ := maskSecrets(item.Text)
		out = append(out, M{"source": "team", "name": item.Name, "text": body, "part": item.Part, "documentId": item.DocumentID})
	}
	return out, nil
}

func addTeamHits(result M, hits []M, q string) {
	items := maps(result["items"])
	order := []M{}
	for i := 0; i < max(len(items), len(hits)); i++ {
		if i < len(items) {
			order = append(order, items[i])
		}
		if i < len(hits) {
			order = append(order, hits[i])
		}
	}
	for i, item := range order {
		item["number"] = i + 1
	}
	result["items"], result["quality"] = order, matchQuality(q, order)
}
