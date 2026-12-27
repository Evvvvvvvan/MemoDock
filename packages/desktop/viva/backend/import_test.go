package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanupDuringZipImport(t *testing.T) {
	s := newStoreFixture(t)
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for path, value := range map[string]string{"backup.json": "{}", "attachments/demo.txt": "sample"} {
		entry, err := w.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	assets, _, err := importZip(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	assets.dir, assets.ctx = s.Dir, t.Context()
	file, err := assets.importAsset(assets.exact["attachments/demo.txt"], "demo.txt", "text/plain", "", hash("sample"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Cleanup(); err != nil {
		t.Fatal(err)
	}
	id := projectDialog(t, s, t.TempDir(), "archive", M{"role": "user", "content": "附件", "attachments": []M{file}})
	row, err := s.Conversation(id)
	if err != nil {
		t.Fatal(err)
	}
	name := str(maps(maps(row["messages"])[0]["attachments"])[0]["localPath"])
	if got, err := os.ReadFile(name); err != nil || string(got) != "sample" {
		t.Fatal("清理未登记原件导致导入后附件不可读", err)
	}
}

func testReimportPreservesOriginals(t *testing.T) {
	s := newStoreFixture(t)
	row := M{"externalId": "archive", "title": "网页标题", "platform": "chatgpt", "messages": []M{
		{"externalId": "turn", "role": "user", "content": "正文", "attachments": []M{{"filename": "one.txt", "dataUrl": "data:text/plain,one"}}},
	}}
	result, err := s.Upsert(row)
	if err != nil {
		t.Fatal(err)
	}
	id := str(result["id"])
	if _, err := s.Update(id, M{"title": "个人标题", "tags": []string{"收藏夹"}, "starred": true}); err != nil {
		t.Fatal(err)
	}
	load := func(data string, added, updated, skipped int) {
		t.Helper()
		out, err := s.Import("conversations.json", "auto", []byte(data))
		if err != nil || out["imported"] != added || out["updated"] != updated || out["skipped"] != skipped || len(texts(out["errors"])) != skipped {
			t.Fatal(out, err)
		}
	}
	check := func(content string) M {
		t.Helper()
		c, err := s.Conversation(id)
		if err != nil || c["title"] != "个人标题" || !truth(c["starred"]) || strings.Join(texts(c["tags"]), ",") != "收藏夹" {
			t.Fatal("重导后丢失本机编辑", err, c)
		}
		msgs := maps(c["messages"])
		if len(msgs) != 1 || msgs[0]["content"] != content || len(maps(msgs[0]["attachments"])) != 1 {
			t.Fatal("缺少原消息或附件", msgs)
		}
		file := maps(msgs[0]["attachments"])[0]
		if raw, err := os.ReadFile(str(file["localPath"])); err != nil || string(raw) != "one" {
			t.Fatal("原件无法读回", err)
		}
		return file
	}
	load(`[{"id":"archive","current_node":"q","mapping":{"q":{"message":{"id":"turn","author":{"role":"user"},"content":{"parts":["新内容"]},"metadata":{"attachments":[{"id":"file-one","name":"one.txt"}]}}}}}]`, 0, 0, 1)
	check("正文")
	load(`{"conversations":[{"platform":"chatgpt","externalId":"archive","messages":[{"content":"   "}]},{"platform":"chatgpt","externalId":"other","messages":[{"content":"可导入"}]}]}`, 1, 0, 1)
	file := check("正文")
	file["localPath"] = "ignore-this-path"
	row["messages"] = []M{{"role": "user", "content": "更新后的正文", "attachments": []M{file}}}
	load(jsonText(M{"conversations": []M{row}}), 0, 1, 0)
	check("更新后的正文")
	file["sha256"] = strings.Repeat("a", 64)
	load(jsonText(M{"conversations": []M{row}}), 0, 0, 1)
	check("更新后的正文")
}

func testLegacyCustomTitle(t *testing.T) {
	s := newStoreFixture(t)
	row := M{"externalId": "known", "platform": "custom", "title": "旧版改名", "updatedAt": "2025-10-01T00:00:00Z", "messages": []M{{"role": "user", "content": "起点"}}}
	saved, err := s.Upsert(row)
	if err != nil {
		t.Fatal(err)
	}
	id := str(saved["id"])
	check := func(title, text string) {
		t.Helper()
		n, err := s.Import("sample.json", "auto", []byte(jsonText(M{"conversations": []M{row}})))
		if err != nil || n["updated"] != 1 {
			t.Fatal(n, err)
		}
		item, err := s.Conversation(id)
		if err != nil || item["title"] != title || maps(item["messages"])[0]["content"] != text {
			t.Fatal(item, err)
		}
	}
	delete(row, "updatedAt")
	row["title"] = "原题"
	check("旧版改名", "起点")
	row["updatedAt"], row["title"] = "2025-10-02T00:00:00Z", "来源更新"
	check("来源更新", "起点")
	if _, err = s.Update(id, M{"title": "个人题目"}); err != nil {
		t.Fatal(err)
	}
	row["messages"] = []M{{"role": "user", "content": "新正文"}}
	check("个人题目", "新正文")
}

func testLegacyImportIdentity(t *testing.T) {
	s := newStoreFixture(t)
	row := func(content, data string) M {
		return M{"title": "网页标题", "messages": []M{{"role": "user", "content": content,
			"attachments": []M{importDataURL("note.txt", "text/plain", []byte(data))}}}}
	}
	old := func(key string, entry M) string {
		t.Helper()
		res, err := s.Upsert(M{"externalId": key, "platform": "custom", "title": "手动名", "starred": true, "messages": entry["messages"]})
		if err != nil {
			t.Fatal(err)
		}
		return str(res["id"])
	}
	load := func(added, updated int, records ...M) {
		t.Helper()
		result, err := s.Import("backup.json", "auto", []byte(jsonText(M{"conversations": records})))
		if err != nil || result["imported"] != added || result["updated"] != updated {
			t.Fatal(result, err)
		}
	}
	first, different := row("同一句话", "abc"), row("同一句话", "def")
	id := old("backup-7", first)
	load(1, 1, different, first)
	load(0, 2, first, different)
	original, err := s.Conversation(id)
	if err != nil || original["title"] != "手动名" || !truth(original["starred"]) {
		t.Fatal("旧标题或星标丢失", err)
	}
	file := maps(maps(original["messages"])[0]["attachments"])[0]
	if file["sha256"] != hash("abc") {
		t.Fatal("同名文件被替换")
	}
	path := str(file["localPath"])
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	load(0, 1, first)
	if data, err := os.ReadFile(path); err != nil || string(data) != "abc" {
		t.Error("旧记录复用了损坏的原件", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reference := row("同一句话", "abc")
	maps(reference["messages"])[0]["attachments"] = []M{{"filename": "note.txt", "sha256": file["sha256"], "zipPath": "attachments/note.txt"}}
	result, err := s.Import("backup.json", "auto", []byte(jsonText(M{"conversations": []M{reference}})))
	if err != nil || result["skipped"] != 1 {
		t.Error("缺少原件时应提示导入完整备份", result, err)
	}
	load(0, 1, first)
	if data, err := os.ReadFile(path); err != nil || string(data) != "abc" {
		t.Fatal("旧记录没有恢复原件", err)
	}
	first["url"] = "https://example.invalid/other"
	load(1, 0, first)
	uncertain := row("无法唯一定位", "abc")
	old("backup-3", uncertain)
	old("backup-5", uncertain)
	load(1, 0, uncertain)
	load(0, 1, uncertain)
}

func testImportWithoutID(t *testing.T) {
	s := newStoreFixture(t)
	load := func(data string, added, updated, skipped int) {
		t.Helper()
		out, err := s.Import("chats.json", "auto", []byte(data))
		if err != nil || out["imported"] != added || out["updated"] != updated || out["skipped"] != skipped {
			t.Fatal(out, err)
		}
	}
	a := M{"title": "同名", "messages": []M{{"role": "user", "content": "第一段"}}}
	b := M{"title": "同名", "messages": []M{{"role": "user", "content": "第二段"}}}
	empty := M{"messages": []M{{"content": " "}}}
	load(jsonText(M{"conversations": []M{a, b}}), 2, 0, 0)
	load(jsonText(M{"conversations": []M{empty, b}}), 0, 1, 1)
	load(jsonText(M{"conversations": []M{b, a}}), 0, 2, 0)
	load(`{"conversations":[{"title":"同名","messages":[{"content":"第三段"}]}]}`, 1, 0, 0)
	for _, q := range []string{"第一段", "第二段", "第三段"} {
		if page, err := s.Search(M{"q": q}); err != nil || page["total"] != 1 {
			t.Fatal("无编号会话被覆盖", q, err)
		}
	}
	claude := `[{"uuid":"doc","chat_messages":[{"uuid":"q","sender":"human","text":"资料","attachments":[{"file_name":"notes.txt","extracted_content":"摘要"}]}]}]`
	load(claude, 1, 0, 0)
	load(claude, 0, 1, 0)
}

func testSnapshotZipMemory(t *testing.T) {
	source, target := newStoreFixture(t), newStoreFixture(t)
	project := t.TempDir()
	id := projectDialog(t, source, project, "archive", M{"role": "user", "content": "按地区展示"})
	memory := NewMemory(source)
	board, err := memory.Relay(t.Context(), M{"project": project, "type": "read"}, nil)
	if err != nil || len(maps(board["entries"])) != 1 {
		t.Fatal(board, err)
	}
	ref := maps(board["entries"])[0]
	if _, err := memory.Relay(t.Context(), M{"project": project, "type": "mark", "ref": ref, "kind": "decision", "summary": "按地区展示"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := memory.Relay(t.Context(), M{"project": project, "type": "save", "refs": []M{ref}, "goal": "完成报表"}, nil); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := source.ExportZIP(t.Context(), nil, &archive); err != nil {
		t.Fatal(err)
	}
	backup, err := source.Backup()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(str(backup["path"]))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target.Dir, "backups", "source.db"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Restore("source.db"); err != nil {
		t.Fatal(err)
	}
	memory = NewMemory(target)
	for range 2 {
		if result, err := target.Import("data.zip", "auto", archive.Bytes()); err != nil || result["updated"] != 1 {
			t.Fatal(result, err)
		}
		got, err := memory.Relay(t.Context(), M{"project": project, "type": "read"}, nil)
		if err != nil || integer(got["invalid"]) != 0 || len(maps(got["saved"])) != 1 || maps(got["entries"])[0]["stamp"] != ref["stamp"] {
			t.Fatal("原话未变，决定或进度失效", err)
		}
	}
	c, err := target.Conversation(id)
	if err != nil {
		t.Fatal(err)
	}
	maps(c["messages"])[0]["content"] = "按来源展示"
	result, err := target.Import("edit.json", "memodock", []byte(jsonText(M{"conversations": []M{c}})))
	if err != nil || result["updated"] != 1 {
		t.Fatal(result, err)
	}
	got, err := memory.ReadProjectMemory(t.Context(), M{"project": project})
	if err != nil || len(maps(got["memories"])) != 0 {
		t.Fatal("原文变化后仍沿用旧决定", got, err)
	}
}

func testPiZipOriginals(t *testing.T) {
	for _, platform := range []string{"pi", "omp"} {
		t.Run(platform, func(t *testing.T) {
			s := newStoreFixture(t)
			file := importDataURL("sample.txt", "text/plain", []byte("本地原件"))
			item, err := s.Upsert(M{"platform": platform, "externalId": "sample", "title": "会话", "messages": []M{
				{"externalId": "one", "role": "user", "content": "保留内容", "attachments": []M{file}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			id := str(item["id"])
			var buf bytes.Buffer
			if err := s.ExportZIP(t.Context(), nil, &buf); err != nil {
				t.Fatal(err)
			}
			c, err := s.Conversation(id)
			if err != nil {
				t.Fatal(err)
			}
			name := str(maps(maps(c["messages"])[0]["attachments"])[0]["localPath"])
			if err := os.Rename(name, name+".prior"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Update(id, M{"title": "我的标题", "starred": true, "tags": []string{"保留"}}); err != nil {
				t.Fatal(err)
			}
			result, err := s.Import("pi.zip", "auto", buf.Bytes())
			if err != nil || result["updated"] != 1 {
				t.Fatal(result, err)
			}
			got, err := s.Conversation(id)
			if err != nil || got["title"] != "我的标题" || !truth(got["starred"]) || len(texts(got["tags"])) != 1 {
				t.Fatal("重导未保留本机标记", err)
			}
			if body, err := os.ReadFile(name); err != nil || string(body) != "本地原件" {
				t.Fatal("原件未补回", err)
			}
		})
	}
}

func testTakeoutIdentity(t *testing.T) {
	const ts = "2026-08-15T04:34:27.000Z"
	prefix := strings.Repeat("a", 23)
	entry := func(prompt, reply string) M {
		return M{"header": "Gemini Apps", "title": "Prompted " + prompt, "time": ts, "safeHtmlItem": []M{{"html": "<p>" + reply + "</p>"}}}
	}
	west, east := prefix+"📁west", prefix+"📁east"
	for _, suffix := range []string{"", "�"} {
		s := newStoreFixture(t)
		first, err := s.Upsert(M{"platform": "gemini", "externalId": "gemini-takeout-" + ts + "-" + prefix + suffix,
			"messages": []M{collectMessage("u-7", "user", west, "", ts), collectMessage("a-7", "assistant", "ok", "", ts)}})
		if err != nil {
			t.Fatal(err)
		}
		id := str(first["id"])
		saved, err := s.Conversation(id)
		if err != nil {
			t.Fatal(err)
		}
		read := func(inputs []M, created int) {
			t.Helper()
			result, err := s.Import("activity.json", "auto", []byte(jsonText(inputs)))
			if err != nil || integer(result["imported"]) != created || integer(result["updated"]) != len(inputs)-created {
				t.Fatalf("Takeout 重导数量不符 %v %v", result, err)
			}
		}
		read([]M{entry(west, "ok"), entry(east, "another")}, 1)
		read([]M{entry(east, "another"), entry(west, "ok")}, 0)
		read([]M{entry("", "only alpha"), entry("", "only beta")}, 2)
		current, err := s.Conversation(id)
		if err != nil || len(maps(current["messages"])) != 2 {
			t.Fatal(err)
		}
		for i, msg := range maps(current["messages"]) {
			if memoryStamp(msg) != memoryStamp(maps(saved["messages"])[i]) {
				t.Fatal("顺序变化影响了原始引用")
			}
		}
	}
}

func TestImportZipRoundTrip(t *testing.T) {
	t.Run("TakeoutIdentity", testTakeoutIdentity)
	t.Run("SnapshotMemory", testSnapshotZipMemory)
	t.Run("PiOriginals", testPiZipOriginals)
	t.Run("WithoutID", testImportWithoutID)
	t.Run("LegacyIdentity", testLegacyImportIdentity)
	t.Run("LegacyTitle", testLegacyCustomTitle)
	t.Run("PartialReimport", testReimportPreservesOriginals)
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
		summary, e := target.Import("archive.zip", "auto", archive.Bytes())
		if e != nil || summary["updated"] != want || len(texts(summary["errors"])) != 0 {
			t.Fatal("无法从有效备份恢复", e, summary)
		}
		file, e = os.ReadFile(str(files[0]["localPath"]))
		if e != nil || string(file) != "中文附件" {
			t.Fatal("重新导入后仍复用了损坏的原件", e)
		}
		if e = target.ExportZIP(t.Context(), nil, &bytes.Buffer{}); e != nil {
			t.Fatal("恢复后无法再次导出", e)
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

func TestChatGPTShards(t *testing.T) {
	// 多个分片共用附件目录。编号倒序且同时出现相似ID，防止误选无关JSON或串图。
	build := func(last string) []byte {
		var data bytes.Buffer
		w := zip.NewWriter(&data)
		add := func(name, value string) {
			dst, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(dst, value); err != nil {
				t.Fatal(err)
			}
		}
		add("account.json", `{}`)
		add("preferences-backup.json", `{}`)
		add("export/__MACOSX/conversations-000.json", "ignored")
		add("export/files/file-10-sample.png", "ten")
		add("file_doc-report.pdf", "%PDF-report")
		add("file_table-data.json", `{"id":42}`)
		for i := 10; i >= 0; i-- {
			body := fmt.Sprintf(`[{"id":"id-%[1]d","current_node":"n","mapping":{"n":{"message":{"author":{"role":"user"},"content":{"parts":["note %[1]d",{"asset_pointer":"file-service://file_%[1]d"}]},"metadata":{"attachments":[{"id":"file_%[1]d"},{"id":"file_doc","name":"report.pdf"},{"id":"file_table","name":"data.json"}]}}}}}]`, i)
			if i == 10 && last != "" {
				body = last
			}
			add(fmt.Sprintf("export/conversations-%d.json", i), body)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return data.Bytes()
	}
	s := newStoreFixture(t)
	valid := build("")
	_, targets, err := importZip(bytes.NewReader(valid), int64(len(valid)))
	if err != nil || len(targets) != 11 || targets[2].Name != "export/conversations-2.json" || targets[10].Name != "export/conversations-10.json" {
		t.Fatal("分片排序有误", err)
	}
	for _, data := range [][]byte{build("["), bytes.Replace(valid, []byte("note 10"), []byte("note 11"), 1)} {
		out, err := s.Import("archive.zip", "auto", data)
		if err != nil || out["imported"] != 0 || !strings.Contains(strings.Join(texts(out["errors"]), " "), "conversations-10.json") {
			t.Fatal("未拦截尾片损坏", out, err)
		}
		if got, err := s.Search(M{}); err != nil || integer(got["total"]) != 0 {
			t.Fatal("不应写入部分对话", err)
		}
	}
	service := newService(t.Context(), s, "")
	name := filepath.Join(t.TempDir(), "完整导出.ZIP")
	if err := os.WriteFile(name, valid, 0600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"history.zip", name + ".txt", filepath.Dir(name)} {
		if _, err := service.invoke(t.Context(), "importLocalZip", []any{invalid, "auto"}, nil); err == nil {
			t.Fatal("应拒绝非本机压缩文件")
		}
	}
	for _, key := range []string{"imported", "updated"} {
		out, err := service.invoke(t.Context(), "importLocalZip", []any{name, "auto"}, nil)
		if err != nil || obj(out)[key] != 11 || len(texts(obj(out)["errors"])) > 0 {
			t.Fatal("分片漏导或重复写入", err, out)
		}
	}
	for i := 0; i <= 10; i++ {
		c, err := s.Conversation(StableID("chatgpt", fmt.Sprintf("id-%d", i)))
		if err != nil || len(maps(c["messages"])) != 1 {
			t.Fatalf("缺少第%d条: %v", i, err)
		}
		files := maps(maps(c["messages"])[0]["attachments"])
		want := []string{"%PDF-report", `{"id":42}`}
		if i == 10 {
			want = append([]string{"ten"}, want...)
		}
		if len(files) != len(want) {
			t.Fatalf("第%d条附件归属错误: %d", i, len(files))
		}
		for j, f := range files {
			data, err := os.ReadFile(str(f["localPath"]))
			if err != nil || string(data) != want[j] {
				t.Fatal("附件内容不一致", err)
			}
		}
	}
}

func TestChatGPTLocalLargeZIP(t *testing.T) {
	if testing.Short() {
		t.Skip("需要400 MiB临时磁盘空间")
	}
	out, err := os.CreateTemp(t.TempDir(), "export-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(out)
	for i := 0; i < 2; i++ {
		f, err := z.Create(fmt.Sprintf("conversations-%03d.json", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintf(f, `[{"id":"c%d","mapping":{"n":{"message":{"author":{"role":"user"},"content":{"parts":["large export"]}}}}}]`, i); err != nil {
			t.Fatal(err)
		}
	}
	// 未被引用的大文件仍在原始ZIP中，不应由导入器读取或解压。
	padding, err := z.CreateHeader(&zip.FileHeader{Name: "media/video.bin", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 1<<20)
	for range 400 {
		if _, err := padding.Write(block); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), out.Close()); err != nil {
		t.Fatal(err)
	}
	service := newService(t.Context(), newStoreFixture(t), "")
	summary, err := service.importLocalZip(t.Context(), out.Name(), "auto")
	if err != nil || summary["imported"] != 2 || len(texts(summary["errors"])) != 0 {
		t.Fatal("本地大包分片未完整导入", summary, err)
	}
}
