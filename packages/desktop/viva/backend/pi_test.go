package backend

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiNativeSession(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "pi"
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
	root := filepath.Join(home, ".pi", "agent", "sessions")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	first, err := s.importSession(t.Context(), opts)
	if err != nil || first["count"] != 5 || first["existing"] != false {
		t.Fatal("无法导入Pi", first, err)
	}
	path := str(first["path"])
	raw, err := os.ReadFile(path)
	if err != nil || filepath.Dir(filepath.Dir(path)) != root || !strings.Contains(path, "Atlas 地图-v1.0") {
		t.Fatal("Pi工作区路径错误", path, err)
	}
	for _, private := range []string{"hidden-title", "hidden-value", "skip system", "skip thinking"} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatal("迁移中混入私密或非正文信息")
		}
	}
	preview, err := s.agentPreview("piPreview", filepath.Base(path), base64.StdEncoding.EncodeToString(raw))
	if err != nil || preview["format"] != "Pi CLI · 5" || preview["conversationId"] != StableID("pi", str(first["id"])) {
		t.Fatal("无法预览Pi会话", err)
	}
	backup := []byte(jsonText(preview["archive"]))
	imported, err := s.Import("pi.json", "memodock", backup)
	if err != nil || imported["imported"] != 1 {
		t.Fatal("手动导入失败", imported, err)
	}
	id := StableID("pi", str(first["id"]))
	if _, err := s.Update(id, M{"starred": true, "tags": []string{"tiles"}}); err != nil {
		t.Fatal(err)
	}
	more := append(bytes.Clone(raw), []byte(`{"type":"message","id":"f","parentId":"00000006","message":{"role":"assistant","content":[{"type":"text","text":"Offline OK."}]}}
{"type":"session_info","id":"g","parentId":"f","name":"地图项目"}
`)...)
	writeCollectFixture(t, path, more, 102)
	retry, err := s.importSession(t.Context(), opts)
	if err != nil || retry["existing"] != true || retry["title"] != "地图项目" {
		t.Fatal("续写后重复导入未复用原记录", retry, err)
	}
	for _, want := range []int{1, 0} {
		result, err := s.Sync("pi", s.Config())
		if err != nil || result["totalSynced"] != want {
			t.Fatal("Pi增量同步异常", result, err)
		}
	}
	skipped, err := s.Import("old.json", "memodock", backup)
	if err != nil || skipped["skipped"] != 1 {
		t.Fatal("旧文件应提示冲突", skipped, err)
	}
	c, err := s.Conversation(id)
	msgs := maps(c["messages"])
	if err != nil || len(msgs) != 6 || c["title"] != "地图项目" || !truth(c["starred"]) || len(texts(c["tags"])) != 1 ||
		msgs[5]["content"] != "Offline OK." || msgs[2]["content"] != "Cache the tiles.\n\n  Keep indentation." {
		t.Fatal("Pi续写、收藏或段落丢失", err)
	}
	tampered := bytes.Replace(more, []byte("Cache the tiles"), []byte("Different"), 1)
	writeCollectFixture(t, path, tampered, 103)
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionMismatch) {
		t.Fatal("目标正文不一致时应拒绝覆盖", err)
	}
	if stored, err := os.ReadFile(path); err != nil || !bytes.Equal(tampered, stored) {
		t.Fatal("目标文件发生变化", err)
	}
}

func TestPiHistory(t *testing.T) {
	s, opts, home := nativeFixture(t)
	t.Setenv("PI_CODING_AGENT_DIR", "~/pi-local")
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
	writeCollectFixture(t, filepath.Join(home, "pi-local", "settings.json"), []byte(`{"sessionDir":"~/Atlas Sessions"}`), 12)
	root := filepath.Join(home, "Atlas Sessions")
	path := filepath.Join(root, "atlas.jsonl")
	data := `{"type":"session","version":3,"id":"atlas"}
{"type":"message","id":"a","parentId":null,"message":{"role":"user","content":"offline?"}}
{"type":"message","id":"b","parentId":"a","message":{"role":"assistant","content":"old branch"}}
`
	sync := func(stamp int64, id string, size int, last string) []M {
		t.Helper()
		writeCollectFixture(t, path, []byte(data), stamp)
		report, err := s.Sync("pi", s.Config())
		if err != nil || report["totalSynced"] != 1 {
			t.Fatal(report, err)
		}
		detail, err := s.Conversation(StableID("pi", id))
		rows := maps(detail["messages"])
		if err != nil || len(rows) != size || rows[size-1]["content"] != last {
			t.Fatal("Pi分支被拼接或重复", err)
		}
		return rows
	}
	sync(100, "atlas", 2, "old branch")
	data += `{"type":"message","id":"c","parentId":"a","message":{"role":"toolResult","content":"tool payload"}}
{"type":"compaction","id":"d","parentId":"c"}
{"type":"message","id":"e","parentId":"d","message":{"role":"assistant","content":[{"type":"thinking","thinking":"why"},{"type":"text","text":"new branch"}]}}
`
	rows := sync(101, "atlas/branch/c", 2, "new branch")
	if rows[1]["thinking"] != "why" {
		t.Fatal("思考内容丢失")
	}
	data += `{"type":"message","id":"f","parentId":"e","message":{"role":"user","content":[{"type":"image","data":"` + mediaTestPNG + `","mimeType":"image/png"},{"type":"text","text":"look"}]}}
`
	rows = sync(102, "atlas/branch/c", 3, "look")
	if len(maps(rows[2]["attachments"])) != 1 {
		t.Fatal("未收录Pi图片")
	}
	old, err := s.Conversation(StableID("pi", "atlas"))
	if err != nil || len(maps(old["messages"])) != 2 || maps(old["messages"])[1]["content"] != "old branch" {
		t.Fatal("原分支丢失", err)
	}
	writeCollectFixture(t, path, []byte(data+`{"type":"message"`), 103)
	report, err := s.Sync("pi", s.Config())
	if err != nil || report["totalSynced"] != 0 {
		t.Fatal("不完整尾行被写入", err)
	}
	opts["target"] = "pi"
	target, err := s.importSession(t.Context(), opts)
	if err != nil || filepath.Dir(str(target["path"])) != root {
		t.Fatal("自定义目录不应重复嵌套项目", err)
	}
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", filepath.Join(home, "other"))
	if dir, flat := piDirectory(home); !flat || filepath.Base(dir) != "other" {
		t.Fatal("自定义会话目录应优先")
	}
	legacy := collectChat{agent: "pi"}
	if err := legacy.pi([]byte(`{"type":"session","id":"v1"}
{"type":"message","message":{"role":"user","content":"test"}}
{"type":"message","message":{"role":"assistant","content":"answer"}}`)); err != nil || len(legacy.messages) != 2 {
		t.Fatal("Pi旧版会话未收录", err)
	}
}
