package backend

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCollectMediaBackfill(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	dir := filepath.Join(home, ".gemini/antigravity/brain/a")
	path := filepath.Join(dir, ".system_generated/logs/transcript.jsonl")
	picture := filepath.Join(dir, ".user_uploaded/image.jpg")
	writeCollectFixture(t, picture, agentPhoto(t), 1)
	upload := []M{{"uri": picture, "mime_type": "image/jpeg"}}
	const first = "2026-12-18T03:00:00Z"
	const last = "2026-12-18T03:10:00Z"
	// 日志中重复的步骤号以及旧归档独有的消息都必须保留。
	data := jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 2, "created_at": first, "content": "第一问"}) + "\n" +
		jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 3, "created_at": "2026-12-18T03:05:00Z", "media": upload}) + "\n" +
		jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 2, "created_at": last, "content": "第二问", "media": upload})
	writeCollectFixture(t, path, []byte(data), 100)
	input := M{"platform": "antigravity", "externalId": "a", "sourceKind": "agent_collector", "sourcePath": path, "sourceMtimeMs": 100000,
		"starred": true, "tags": []string{"关注"}, "title": "手工命名", "workspaceCwd": home, "messages": []M{
			collectMessage("step-2", "user", "第一问", "", first),
			collectMessage("step-2", "user", "第二问", "", last),
			collectMessage("step-9", "assistant", "旧消息", "保留思考", last),
		}}
	result, err := s.Upsert(input)
	if err != nil {
		t.Fatal(err)
	}
	id := str(result["id"])
	get := func() M {
		t.Helper()
		c, err := s.Conversation(id)
		if err != nil || c == nil {
			t.Fatal(err)
		}
		return c
	}
	old := maps(get()["messages"])
	if err := s.SetSourceScanMtime(path, 100000, "synced"); err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		n, _, _, err := s.collectOne("antigravity", path, false, nil)
		if err != nil || n != want {
			t.Fatalf("回补次数 %d，期望 %d，错误 %v", n, want, err)
		}
	}
	check(1)
	check(0)
	c := get()
	msgs := maps(c["messages"])
	if c["attachmentCount"] != 2 || len(msgs) != 4 || c["title"] != "手工命名" || !truth(c["starred"]) || !slices.Equal(texts(c["tags"]), []string{"关注"}) || c["updatedAt"] != last {
		t.Fatal("消息、时间或用户归档信息丢失")
	}
	for i, j := range []int{0, 2, 3} {
		if old[i]["id"] != msgs[j]["id"] || old[i]["content"] != msgs[j]["content"] || old[i]["thinking"] != msgs[j]["thinking"] {
			t.Fatal("原消息发生变化", i)
		}
	}
	if len(maps(msgs[0]["attachments"])) != 0 || msgs[1]["content"] != "[图片消息]" || len(maps(msgs[2]["attachments"])) != 1 {
		t.Fatal("附件未归属到正确消息")
	}
	if err := os.Remove(picture); err != nil {
		t.Fatal(err)
	}
	// 新日志与旧归档长度相等，但追加的第四步不能覆盖仅旧库保留的第九步。
	data += "\n" + jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 4, "created_at": "2026-12-18T03:15:00Z", "content": "第三问"})
	writeCollectFixture(t, path, []byte(data), 101)
	check(1)
	after := maps(get()["messages"])
	if len(after) != 5 || after[3]["id"] != old[2]["id"] || after[3]["thinking"] != "保留思考" || after[4]["content"] != "第三问" {
		t.Fatal("重复步骤号导致增量覆盖旧消息或漏收新消息")
	}
	for _, msg := range after[1:3] {
		files := maps(msg["attachments"])
		if len(files) != 1 || !storeFileExists(str(files[0]["localPath"])) {
			t.Fatal("源文件被清理后丢失归档")
		}
	}
	if _, err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSourceScanMtime(path, 101000, "synced"); err != nil {
		t.Fatal(err)
	}
	check(0)
	if c, err := s.Conversation(id); err != nil || c != nil {
		t.Fatal("旧缓存补查不应恢复已删除的会话")
	}
}

func TestCollectMediaMissingTime(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	dir := filepath.Join(home, ".gemini/antigravity/brain/no-time")
	path := filepath.Join(dir, ".system_generated/logs/transcript.jsonl")
	picture := filepath.Join(dir, ".user_uploaded/photo.jpg")
	writeCollectFixture(t, picture, agentPhoto(t), 1)
	data := jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "step_index": 1, "content": "看图", "media": []M{{"uri": picture, "mime_type": "image/jpeg"}}})
	sync := func(stamp int64) M {
		t.Helper()
		writeCollectFixture(t, path, []byte(data), stamp)
		if n, _, _, err := s.collectOne("antigravity", path, false, nil); err != nil || n != 1 {
			t.Fatal("无时间戳日志增量同步失败", err)
		}
		c, err := s.Conversation(StableID("antigravity", "no-time"))
		if err != nil || len(maps(c["messages"])) == 0 {
			t.Fatal("归档消息丢失", err)
		}
		return maps(c["messages"])[0]
	}
	before := sync(100)
	if err := os.Remove(picture); err != nil {
		t.Fatal(err)
	}
	data += "\n" + jsonText(M{"type": "PLANNER_RESPONSE", "source": "MODEL", "step_index": 2, "content": "完成"})
	after := sync(101)
	files := maps(after["attachments"])
	if len(files) != 1 || !storeFileExists(str(files[0]["localPath"])) || before["id"] != after["id"] || before["createdAt"] != after["createdAt"] {
		t.Fatal("日志缺少时间戳时，后续增量同步丢失了已保存的附件或原消息信息")
	}
}

func TestCollectMediaAmbiguousSteps(t *testing.T) {
	s := newStoreFixture(t)
	const stamp = "2026-12-18T03:10:00Z"
	first := collectMessage("step-2", "user", "第一问", "", stamp)
	second := collectMessage("step-2", "user", "第二问", "", stamp)
	old := collectMessage("step-9", "assistant", "旧消息", "", stamp)
	input := M{"platform": "antigravity", "externalId": "ambiguous", "sourceKind": "agent_collector", "messages": []M{first, second, old}}
	result, err := s.Upsert(input)
	if err != nil {
		t.Fatal(err)
	}
	input["messages"] = []M{first, second, collectMessage("step-4", "user", "新增消息", "", stamp)}
	if _, err = s.Upsert(input); err == nil {
		t.Fatal("重复步骤号和时间均相同，缺少可靠锚点时应报告冲突")
	}
	c, err := s.Conversation(str(result["id"]))
	messages := maps(c["messages"])
	if err != nil || len(messages) != 3 || messages[2]["content"] != "旧消息" {
		t.Fatal("冲突日志覆盖了旧归档", err)
	}
}

func TestCollectMediaCodexSubagent(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	root := filepath.Join(home, ".codex/sessions")
	meta := M{"id": "parent", "session_id": "parent", "source": "vscode"}
	entry := func(text string) []byte {
		return []byte(jsonText(M{"type": "session_meta", "payload": meta}) + "\n" + jsonText(M{"type": "response_item", "ordinal": 1, "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": text}, {"type": "input_image", "image_url": "data:image/png;base64," + mediaTestPNG}}}}))
	}
	main := filepath.Join(root, "main.jsonl")
	writeCollectFixture(t, main, entry("原始请求"), 100)
	meta["source"], meta["id"] = M{"subagent": M{"parent_thread_id": "parent"}}, "child"
	writeCollectFixture(t, filepath.Join(root, "worker.jsonl"), entry("子任务"), 101)
	for _, count := range []int{1, 0} {
		r, err := s.Sync("codex", s.Config())
		if err != nil || integer(r["totalSynced"]) != count {
			t.Fatal("主会话写入次数不符", err)
		}
		c, err := s.Conversation(StableID("codex", "parent"))
		if err != nil || c["sourcePath"] != main || c["attachmentCount"] != 1 || c["title"] != "原始请求" {
			t.Fatal("子任务覆盖了主会话", err)
		}
	}
}
