package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportZipRoundTrip(t *testing.T) {
	s := newStoreFixture(t)
	var ids []string
	for _, id := range []string{"one", "two"} {
		m := collectMessage("m", "assistant", "回答", "推理", "")
		m["attachments"] = []M{importDataURL("资料.txt", "text/plain", []byte("中文附件"))}
		r, err := s.Upsert(M{"platform": "custom", "externalId": id, "title": "文档/归档", "messages": []M{m}, "tags": []string{"归档"}, "starred": true})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, str(r["id"]))
	}
	out, err := os.CreateTemp(t.TempDir(), "导出-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(s.ExportZIP(t.Context(), ids, out), out.Close()); err != nil {
		t.Fatal("按目标磁盘余量导出失败", err)
	}
	for _, selected := range [][]string{nil, ids[:1]} {
		want := 2
		if len(selected) > 0 {
			want = 1
		}
		var archive bytes.Buffer
		if err := s.ExportZIP(context.Background(), selected, &archive); err != nil {
			t.Fatal(err)
		}
		r, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
		if err != nil || len(r.File) != want+2 {
			t.Fatal("附件应按摘要去重", err)
		}
		for _, entry := range r.File {
			if !filepath.IsLocal(entry.Name) || strings.Contains(entry.Name, "文档/归档") {
				t.Fatal("不安全的归档路径")
			}
		}
		target := newStoreFixture(t)
		for _, field := range []string{"imported", "updated"} {
			summary, e := target.Import("archive.zip", "auto", archive.Bytes())
			if e != nil || summary[field] != want || len(texts(summary["errors"])) != 0 {
				t.Fatal("导入或去重失败", e, summary)
			}
		}
		c, err := target.Conversation(ids[0])
		if err != nil || c["starred"] != true {
			t.Fatal("收藏状态丢失", err)
		}
		msg := maps(c["messages"])[0]
		files := maps(msg["attachments"])
		if msg["thinking"] != "推理" || len(files) != 1 {
			t.Fatal("思考或附件丢失")
		}
		file, e := os.ReadFile(str(files[0]["localPath"]))
		if e != nil || string(file) != "中文附件" {
			t.Fatal("附件内容变更", e)
		}
		if e = os.WriteFile(str(files[0]["localPath"]), []byte("损坏"), 0600); e != nil {
			t.Fatal(e)
		}
		if e = target.ExportZIP(context.Background(), nil, &bytes.Buffer{}); e == nil {
			t.Fatal("未报告损坏附件")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := s.ExportZIP(ctx, nil, &bytes.Buffer{}); !errors.Is(e, context.Canceled) {
		t.Fatal("忽略取消信号", e)
	}
}

func TestImportActiveBranchAndGemini(t *testing.T) {
	s := newStoreFixture(t)
	raw := `[{"id":"a","mapping":{"root":{"id":"root","message":{"fragments":[{"type":"REQUEST","content":"提问"}]}},"z":{"parent":"root","message":{"fragments":[{"type":"RESPONSE","content":"旧分支"}]}},"b":{"parent":"root","message":{"fragments":[{"type":"THINK","content":"思考"},{"type":"RESPONSE","content":"活动分支"}]}}}}]`
	summary, err := s.Import("chat.json", "auto", []byte(raw))
	if err != nil || summary["detectedFormat"] != "deepseek" || summary["imported"] != 1 {
		t.Fatal(err, summary)
	}
	c, err := s.Conversation(StableID("deepseek", "a"))
	if err != nil {
		t.Fatal(err)
	}
	messages := maps(c["messages"])
	if len(messages) != 2 || messages[1]["content"] != "活动分支" || messages[1]["thinking"] != "思考" {
		t.Fatal("分支顺序有误")
	}
	text := importGeminiText(`<p>中文 <a href="https://example.com">链接</a></p><pre><code class="language-go">&lt;x&gt;</code></pre><table><tr><th>表头</th></tr><tr><td>内容</td></tr></table>`)
	for _, part := range []string{"[链接](https://example.com)", "```go\n<x>", "| 表头 |", "| 内容 |"} {
		if !strings.Contains(text, part) {
			t.Error("缺少", part)
		}
	}
	broken := `{"conversations":[{"externalId":"partial","messages":[{"content":"不应写入"}]}],`
	summary, err = s.Import("bad.json", "auto", []byte(broken))
	if err != nil || summary["imported"] != 0 || len(texts(summary["errors"])) == 0 {
		t.Fatal("损坏尾部未能阻止部分导入", err, summary)
	}
}
