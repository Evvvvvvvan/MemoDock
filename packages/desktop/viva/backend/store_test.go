package backend

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func newStoreFixture(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestStoreReadSnapshotAndRollback(t *testing.T) {
	s := newStoreFixture(t)
	err := s.Exec("CREATE TABLE scratch(k TEXT PRIMARY KEY,val BLOB)")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Exec("INSERT INTO scratch VALUES(?,?)", "a\x00b", []byte{0, 1, 2, 0}); err != nil {
		t.Fatal(err)
	}
	r, err := s.One("SELECT * FROM scratch")
	if err != nil || str(r["k"]) != "a\x00b" || !bytes.Equal(r["val"].([]byte), []byte{0, 1, 2, 0}) {
		t.Fatal(r, err)
	}
	snap, err := OpenSnapshot(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	failure := errors.New("取消本次变更")
	if err := s.Transaction(func(tx *Store) error {
		if err := tx.Exec("INSERT INTO scratch VALUES(?,?)", "", []byte{}); err != nil {
			return err
		}
		err := tx.Transaction(func(inner *Store) error {
			if err := inner.Exec("DELETE FROM scratch"); err != nil {
				return err
			}
			return failure
		})
		if !errors.Is(err, failure) {
			return errors.New("嵌套事务错误未返回")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	current, err := s.Query("SELECT * FROM scratch")
	if err != nil || len(current) != 2 {
		t.Fatal(current, err)
	}
	prior, err := snap.Query("SELECT * FROM scratch")
	if err != nil || len(prior) != 1 {
		t.Fatal(prior, err)
	}
	if err := snap.Exec("DELETE FROM scratch"); err == nil {
		t.Fatal("只读快照发生写操作")
	}
}

func TestStorePreservesHistoryAndAttachment(t *testing.T) {
	s := newStoreFixture(t)
	messages := []M{
		{"role": "user", "externalId": "a", "content": "修复慢 SQL，并核对附件", "attachments": []M{{"filename": "测试", "mimeType": "text/plain", "dataUrl": "data:text/plain;base64,aGVsbG8="}}},
		{"role": "assistant", "externalId": "b", "content": "归档中间的回答", "thinking": "需要保留"},
		{"role": "user", "externalId": "c", "content": "继续检查"},
	}
	in := M{"externalId": "ref", "platform": "codex", "sourceKind": "agent_collector", "messages": messages, "tags": []string{"资料", "资料"}, "starred": true}
	out, err := s.Upsert(in)
	if err != nil || !truth(out["created"]) {
		t.Fatal(out, err)
	}
	id := str(out["id"])
	in["messages"] = []M{{"role": "user", "externalId": "a", "content": "修复慢 SQL，并核对附件"}, messages[2]}
	in["parseHadBadLines"] = true
	if _, err = s.Upsert(in); err != nil {
		t.Fatal(err)
	}
	in["messages"] = []M{{"role": "assistant", "externalId": "b", "content": "冲突消息"}}
	if _, err = s.Upsert(in); err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(id)
	if err != nil {
		t.Fatal(err)
	}
	stored := maps(conv["messages"])
	if len(stored) != 3 || stored[1]["thinking"] != "需要保留" || !slices.Equal(texts(conv["tags"]), []string{"资料"}) {
		t.Fatal(conv)
	}
	files := maps(stored[0]["attachments"])
	if len(files) != 1 || files[0]["filename"] != "测试.txt" {
		t.Fatal(files)
	}
	data, err := os.ReadFile(str(files[0]["localPath"]))
	if err != nil || string(data) != "hello" {
		t.Fatal(data, err)
	}
	if _, err := s.Upsert(M{"externalId": "ref", "platform": "codex", "messages": []M{{"content": "缺少角色"}}}); err == nil {
		t.Fatal("无效消息应回滚")
	}
	reloaded, err := s.Conversation(id)
	if err != nil || !reflect.DeepEqual(conv, reloaded) {
		t.Fatal("无效写入破坏完整归档", err)
	}
	if !strings.HasPrefix(str(files[0]["localPath"]), filepath.Join(s.Dir, "attachments")) {
		t.Fatal("附件路径越界")
	}
}

func TestStoreSearchRecoveryAndRestore(t *testing.T) {
	s := newStoreFixture(t)
	data := M{"externalId": "ref", "platform": "codex", "title": "测试归档", "workspaceCwd": "/tmp/project", "tags": []string{"文_%"}, "messages": []M{
		{"role": "user", "content": "混合检索：慢 SQL", "thinking": "认真分析", "attachments": []M{{"filename": "Example.md", "dataUrl": "data:text/markdown,hello%20world", "sourceUrl": "https://example.test/a"}}},
		{"role": "assistant", "content": "检查索引"},
	}}
	row, err := s.Upsert(data)
	if err != nil {
		t.Fatal(err)
	}
	id := str(row["id"])
	for q, want := range map[string]string{"归档": "title", "慢SQL": "content", "认真分析": "content", "example": "attachment", "文": "none"} {
		result, err := s.Search(M{"q": q, "tag": "文_%"})
		items := maps(result["items"])
		if err != nil || len(items) != 1 || items[0]["matchedField"] != want {
			t.Fatalf("%q %v %v", q, result, err)
		}
	}
	if hits, err := s.Matches(id, "慢SQL"); err != nil || !slices.Equal(hits, []int{0}) {
		t.Fatal(hits, err)
	}
	files, err := s.Attachments(M{"q": "markdown", "kind": "doc"})
	if err != nil || integer(files["total"]) != 1 {
		t.Fatal(files, err)
	}
	if ok, err := s.HasAttachment("codex", "ref", "https://example.test/a"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	report, err := s.Diagnose()
	if err != nil || !truth(report["ok"]) || integer(report["diskAttachmentCount"]) != 1 {
		t.Fatal(report, err)
	}
	if err := s.Exec("DELETE FROM search_fts"); err != nil {
		t.Fatal(err)
	}
	backup, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	if deleted, err := s.Delete(id); !deleted || err != nil {
		t.Fatal(deleted, err)
	}
	before, err := s.Stats()
	if err != nil || integer(before["totalConversations"]) != 0 {
		t.Fatal(before, err)
	}
	if _, err = s.Restore("../outside.db"); err == nil {
		t.Fatal("非法备份路径通过校验")
	}
	out, err := s.Restore(filepath.Base(str(backup["path"])))
	if err != nil || !truth(out["ok"]) || integer(obj(out["stats"])["totalConversations"]) != 1 {
		t.Fatal(out, err)
	}
	found, err := s.Search(M{"q": "检查索引"})
	if err != nil || integer(found["total"]) != 1 {
		t.Fatal("恢复后搜索缺失", found, err)
	}
	saved, err := s.Backups()
	if err != nil || len(saved) != 2 {
		t.Fatal(saved, err)
	}
	if _, err = s.Restore(filepath.Base(str(out["preRestoreBackup"]))); err != nil {
		t.Fatal(err)
	}
	clean, err := s.Cleanup()
	if err != nil || integer(clean["removedFiles"]) != 1 || integer(clean["freedBytes"]) != 11 {
		t.Fatal(clean, err)
	}
}

func TestStoreRestoreChecksSearch(t *testing.T) {
	for name, sql := range map[string]string{
		"archive": "ALTER TABLE source_inventory RENAME COLUMN archive_state TO old_state",
		"path":    "ALTER TABLE source_inventory RENAME COLUMN source_path TO old_path",
		"fts":     "ALTER TABLE search_fts RENAME TO old_fts; CREATE TABLE search_fts(conversation_id TEXT); INSERT INTO search_fts SELECT id FROM conversations",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStoreFixture(t)
			if _, err := s.Upsert(M{"externalId": "a", "platform": "codex", "messages": []M{{"role": "user", "content": "保留搜索"}}}); err != nil {
				t.Fatal(err)
			}
			backup, err := s.Backup()
			if err != nil {
				t.Fatal(err)
			}
			path := str(backup["path"])
			fixture := sessionFixtureDB(t, path, sql)
			if err := fixture.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Restore(filepath.Base(path)); err == nil {
				t.Fatal("不可用的索引通过了备份检查")
			}
			results, err := s.Search(M{"q": "保留搜索"})
			if err != nil || integer(results["total"]) != 1 {
				t.Fatal(results, err)
			}
		})
	}
}

func TestStoreQuarantinesOnlyCorruption(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memodock.db")
	bad := bytes.Repeat([]byte("unreadable"), 8192)
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if snap, err := OpenSnapshot(dir); err == nil {
		snap.Close()
		t.Fatal("只读损坏副本未报错")
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, bad) {
		t.Fatal("只读检查改变了源库")
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.Backups()
	if err != nil || len(list) != 1 || list[0]["kind"] != "corrupt" {
		t.Fatal(list, err)
	}
	if b, err := os.ReadFile(str(list[0]["path"])); err != nil || !bytes.Equal(b, bad) {
		t.Fatal("损坏副本未完整保留")
	}
	report, err := s.Diagnose()
	if err != nil || !truth(report["ok"]) || !strings.HasPrefix(str(report["integrityStatus"]), "recovered") {
		t.Fatal(report, err)
	}
}

func TestStoreSalvagesReadablePagesAndRelay(t *testing.T) {
	s := newStoreFixture(t)
	ctx, err := s.Upsert(M{"externalId": "arch", "title": "原文证据", "platform": "codex", "messages": []M{{"role": "user", "content": "完整归档页"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Exec("INSERT INTO relay_links VALUES(?,?)", ctx["id"], "project"); err != nil {
		t.Fatal(err)
	}
	if err = s.Exec("INSERT INTO relay_progress(id,project,goal,created_at) VALUES(?,?,?,?)", 1000000000000, "project", "待办", now()); err != nil {
		t.Fatal(err)
	}
	page, err := s.One("SELECT rootpage FROM sqlite_master WHERE name='search_fts_content'")
	if err != nil || integer(page["rootpage"]) < 2 {
		t.Fatal(page, err)
	}
	size, err := s.One("PRAGMA page_size")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(s.Dir, "memodock.db"), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	span := integer(size["page_size"])
	_, err = file.WriteAt(bytes.Repeat([]byte{255}, span), int64((integer(page["rootpage"])-1)*span))
	if e := file.Close(); e != nil || err != nil {
		t.Fatal(err, e)
	}
	healed, err := OpenStore(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer healed.Close()
	report, err := healed.Diagnose()
	if err != nil || !truth(report["ok"]) || !strings.Contains(str(report["integrityStatus"]), "salvaged 1 conversations") {
		t.Fatal(report, err)
	}
	res, err := healed.Search(M{"q": "完整归档"})
	if err != nil || integer(res["total"]) != 1 {
		t.Fatal(res, err)
	}
	row, err := healed.One("SELECT goal FROM relay_progress JOIN relay_links USING(project) WHERE conversation_id=?", ctx["id"])
	if err != nil || row["goal"] != "待办" {
		t.Fatal(row, err)
	}
}

func TestStoreColdWALStartupAndExternalRead(t *testing.T) {
	s := newStoreFixture(t)
	_, err := s.Upsert(M{"externalId": "startup", "platform": "codex", "messages": []M{{"role": "user", "content": "冷启动检索"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, "memodock.db"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 20 || data[18] != 2 || data[19] != 2 {
		t.Fatal("测试库应为 WAL 模式")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "memodock.db")
	if _, err := OpenStartupSnapshot(dir); err == nil {
		t.Fatal("首屏不应创建空数据库")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("不存在的归档被创建")
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	source, err := OpenSourceDB(path)
	if err != nil {
		t.Fatal(err)
	}
	temp := source.conn.temporary
	result, err := source.Search(M{"q": "冷启动"})
	if err != nil || integer(result["total"]) != 1 {
		t.Fatal(result, err)
	}
	if err = source.Exec("DELETE FROM conversations"); err == nil {
		t.Fatal("外部库允许修改")
	}
	if err = source.Close(); err != nil {
		t.Fatal(err)
	}
	if temp != "" {
		if _, err := os.Stat(temp); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("只读副本未清理")
		}
	}
	if current, err := os.ReadFile(path); err != nil || !bytes.Equal(data, current) {
		t.Fatal("读取改变了外部库内容")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal("读取在外部目录创建了文件")
	}
	view, err := OpenStartupSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	result, err = view.Search(M{"q": "冷启动"})
	if err != nil || integer(result["total"]) != 1 || !view.Readonly {
		t.Fatal(result, err)
	}
	if err = view.Exec("DELETE FROM conversations"); err == nil {
		t.Fatal("首屏连接不应接受写入")
	}
}

func TestWebControlIdentity(t *testing.T) {
	s := newStoreFixture(t)
	sync := func(key string, messages []M) []M {
		t.Helper()
		res, err := s.Upsert(M{"platform": "chatgpt", "externalId": key, "sourceKind": "web_dom", "messages": messages})
		if err != nil {
			t.Fatal(err)
		}
		row, err := s.Conversation(str(res["id"]))
		if err != nil {
			t.Fatal(err)
		}
		return maps(row["messages"])
	}
	window := func(start, end int, stable bool) []M {
		var rows []M
		for i := start; i < end; i++ {
			id := "conversation-turn-" + strconv.Itoa(i-start)
			if stable {
				id = "id-" + strconv.Itoa(i)
			}
			rows = append(rows, M{"role": []string{"user", "assistant"}[i%2], "content": "原文" + strconv.Itoa(i), "externalId": id})
		}
		return rows
	}
	turns := window(0, 8, false)
	for _, i := range []int{0, 4} {
		turns[i]["attachments"] = []M{{"filename": strconv.Itoa(i) + ".txt", "dataUrl": "data:text/plain;base64,YWJj"}}
	}
	saved := sync("web", turns)
	for _, stable := range []bool{false, true, false} {
		updated := sync("web", window(4, 10, stable))
		if len(updated) != 10 || updated[4]["id"] != saved[4]["id"] || len(maps(updated[0]["attachments"])) != 1 || len(maps(updated[4]["attachments"])) != 1 {
			t.Fatal("控件变化后丢失了早期原话、原件或引用")
		}
	}
	t.Run("ImageQuestions", func(t *testing.T) {
		for i, content := range []string{"[图片附件]", "核对图片", "核对图片"} {
			save := func(keys string, first bool) []M {
				var files []M
				for j, key := range keys {
					f := M{"filename": "image-" + strconv.Itoa(j) + ".png"}
					if i == 1 {
						f["sourceUrl"] = "https://example.invalid/" + string(key)
					} else {
						f["dataUrl"] = "data:image/png," + string(key)
					}
					if i == 2 {
						f["sourceUrl"] = "https://example.invalid/preview/" + strconv.Itoa(j)
					}
					files = append(files, f)
				}
				reply := M{"role": "assistant", "content": "OK"}
				if first {
					reply["thinking"] = "依据A"
					reply["attachments"] = []M{{"filename": "A.txt"}}
				}
				question := M{"role": "user", "content": content, "attachments": files}
				if i == 2 {
					question["externalId"] = "photo"
				}
				visible := []M{
					{"role": "user", "content": "早期提问"}, {"role": "assistant", "content": "早期决定"},
					question, reply,
					{"role": "user", "content": "后续提问"}, {"role": "assistant", "content": "后续决定"},
				}
				if keys == "SB" {
					visible = visible[2:]
				}
				return sync("images-"+strconv.Itoa(i), visible)
			}
			old := save("AS", true)
			for _, keys := range []string{"SA", "S"} {
				now := save(keys, false)
				if len(maps(now[2]["attachments"])) != 2 || now[3]["id"] != old[3]["id"] || now[3]["thinking"] != "依据A" {
					t.Fatal("重排或分批加载时原件、回答引用不一致", i, keys)
				}
			}
			now := save("SB", false)
			if len(now) != 6 || now[1]["id"] != old[1]["id"] || now[5]["id"] != old[5]["id"] {
				t.Fatal("局部换图丢失了前后原话", i)
			}
			if len(maps(now[2]["attachments"])) != 2 || now[3]["id"] == old[3]["id"] ||
				str(now[3]["thinking"]) != "" || len(maps(now[3]["attachments"])) != 0 {
				t.Fatal("替换图片后仍引用前一个问题的资料", i)
			}
		}
	})
	for i, id := range []string{"response-assistant", "conversation-turn-1", "", "1", "", ""} {
		key := "pair-" + strconv.Itoa(i)
		text := "OK"
		if i >= 2 {
			text = "我没有找到足够的信息，请补充具体情况后再试一次。"
		}
		a := M{"role": "assistant", "externalId": id, "content": text}
		if i != 3 {
			a["attachments"] = []M{{"filename": "A.txt"}}
		}
		ask := func(question string) M {
			if i < 4 {
				return M{"role": "user", "content": question}
			}
			file := M{"filename": "image.png"}
			if i == 4 {
				file["sourceUrl"] = "https://example.invalid/" + question
			} else {
				file["dataUrl"] = "data:image/png," + question
			}
			return M{"role": "user", "content": "[图片附件]", "attachments": []M{file}}
		}
		old := sync(key, []M{ask("A"), a})
		if i >= 4 {
			again := sync(key, []M{ask("A"), {"role": "assistant", "content": text}})
			if again[1]["id"] != old[1]["id"] || len(maps(again[1]["attachments"])) != 1 {
				t.Fatal("同一张图片的旧回复丢失", i)
			}
		}
		if i == 3 {
			id = "3"
		}
		for _, question := range []string{"B", "C"} {
			current := sync(key, []M{ask(question), {"role": "assistant", "externalId": id, "content": text}})
			if i >= 4 && len(maps(current[0]["attachments"])) != 1 {
				t.Error("不同图片不能当成同一个问题", i)
			}
			row := current[1]
			if row["id"] == old[1]["id"] || len(maps(row["attachments"])) != 0 {
				t.Fatal("不同问题的相同回答沿用了旧附件或旧引用", i)
			}
		}
	}
}

func TestWebSyncKeepsLocalEditsAndFiles(t *testing.T) {
	t.Run("SingleOverlap", func(t *testing.T) {
		long := M{"role": "user", "content": "请核对第三次试验记录中归档的日期和结论，再列出待确认事项。"}
		short := M{"role": "user", "content": "继续"}
		reply := M{"role": "assistant", "content": "之前的原话"}
		for _, tc := range []struct {
			old    []M
			offset int
		}{{[]M{long, reply}, 1}, {[]M{short, reply}, 0}, {[]M{long, reply, long}, 0}} {
			_, placement := mergeStoreWeb(tc.old, []M{{"role": "assistant", "content": "更早的原话"}, tc.old[0]})
			if placement.prepended != tc.offset {
				t.Fatal("缺少网页编号时，只能使用两段中均唯一的长原文定位")
			}
		}
		answer := M{"role": "assistant", "content": "这是一条仍然正在流式生成、内容足以分辨的比较长的回复。"}
		done := M{"role": "assistant", "content": str(answer["content"]) + "最后一段"}
		stream, _ := mergeStoreWeb([]M{long, answer}, []M{done, short})
		if len(stream) != 3 || stream[0]["content"] != long["content"] || stream[1]["content"] != done["content"] {
			t.Fatal("流式回答变长时丢失了前一问")
		}
	})
	t.Run("RepeatedTurns", func(t *testing.T) {
		var turns []M
		for i, id := range []string{"u1", "a1", "u2", "a2", "u3", "a3"} {
			turns = append(turns, M{"externalId": id, "role": []string{"user", "assistant"}[i%2], "content": []string{"继续", "好的"}[i%2]})
		}
		old := []M{{"role": "user", "content": "继续", "externalId": "u2", "thinking": "第三条独有"}, turns[3]}
		top, placement := mergeStoreWeb(old, turns[:3])
		all, _ := mergeStoreWeb(top, turns[2:])
		if placement.prepended != 2 || len(all) != 6 || all[2]["thinking"] != "第三条独有" {
			t.Fatal("单条重叠未按网页编号保留原文")
		}
		for i, msg := range all {
			if msg["externalId"] != turns[i]["externalId"] || i != 2 && str(msg["thinking"]) != "" {
				t.Fatal("相同问答混用了其他轮次的内容", i)
			}
		}
		other, _ := mergeStoreWeb(all, []M{{"role": "user", "content": "继续", "externalId": "other"}})
		if len(other) != 1 || str(other[0]["thinking"]) != "" {
			t.Fatal("编号冲突时不应拼接旧内容")
		}
	})
	t.Run("EarlierWindow", func(t *testing.T) {
		s := newStoreFixture(t)
		contents := []string{"继续", "第一答", "继续", "第二答", "收尾", "第三答", "新问题", "第四答"}
		var messages []M
		for i, text := range contents {
			messages = append(messages, M{"role": []string{"user", "assistant"}[i%2], "content": text})
		}
		sync := func(visible []M, want []string) []M {
			t.Helper()
			result, err := s.Upsert(M{"platform": "chatgpt", "externalId": "thread", "sourceKind": "web_dom", "messages": visible})
			if err != nil {
				t.Fatal(err)
			}
			row, err := s.Conversation(str(result["id"]))
			if err != nil {
				t.Fatal(err)
			}
			got := maps(row["messages"])
			var body []string
			for _, m := range got {
				body = append(body, str(m["content"]))
			}
			if !slices.Equal(body, want) {
				t.Fatalf("网页窗口合并结果 %v，期望 %v", body, want)
			}
			return got
		}
		old := sync([]M{
			{"role": "user", "content": "继续", "attachments": []M{{"filename": "proof.txt", "dataUrl": "data:text/plain;base64,YWJj"}}},
			{"role": "assistant", "content": "第二答", "thinking": "第二答的依据"},
			messages[4], messages[5],
		}, contents[2:6])
		check := func(got []M) {
			t.Helper()
			files := maps(got[2]["attachments"])
			if len(files) != 1 || got[2]["id"] != old[0]["id"] || got[3]["thinking"] != "第二答的依据" {
				t.Fatal("往前补齐后，原话、附件或思考没有保留")
			}
			if data, err := os.ReadFile(str(files[0]["localPath"])); err != nil || string(data) != "abc" {
				t.Fatal("附件原件不可读", err)
			}
		}
		check(sync(messages[:4], contents[:6]))
		check(sync(messages[2:], contents))
		check(sync(messages, contents))
		sync([]M{messages[0], {"role": "assistant", "content": "重新回答"}}, []string{"继续", "重新回答"})
	})
	t.Run("PartialHistory", func(t *testing.T) {
		s := newStoreFixture(t)
		messages := []M{{"role": "user", "content": "问题一"}, {"role": "assistant", "content": "回答一"},
			{"role": "user", "content": "问题二"}, {"role": "assistant", "content": "回答二"}}
		var stamps []string
		for _, visible := range [][]M{messages, messages[2:], messages[:2], messages} {
			result, err := s.Upsert(M{"platform": "gemini", "externalId": "thread", "sourceKind": "web_dom", "messages": visible})
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Conversation(str(result["id"]))
			if err != nil || len(maps(got["messages"])) != len(messages) {
				t.Fatal("可见窗口变化时丢失历史", err)
			}
			var current []string
			for _, msg := range maps(got["messages"]) {
				current = append(current, memoryStamp(msg))
			}
			if stamps != nil && !slices.Equal(current, stamps) {
				t.Fatal("未加载的原话丢失了记忆引用")
			}
			stamps = current
		}
	})
	s := newStoreFixture(t)
	file := func(name string, local bool) M {
		f := M{"filename": name + ".txt", "sourceUrl": "https://files.invalid/" + name}
		if local {
			f["dataUrl"] = "data:text/plain," + name
		}
		return f
	}
	sync := func(id, prev, title, text string, files ...M) M {
		t.Helper()
		result, err := s.Upsert(M{"platform": "chatgpt", "sourceKind": "web_dom", "externalId": id, "previousExternalId": prev,
			"title": title, "messages": []M{{"role": "user", "content": text, "attachments": files}}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Conversation(str(result["id"]))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	draft := sync("draft", "", "初稿", "讨论", file("red", true), file("blue", true))
	if _, err := s.Update(str(draft["id"]), M{"title": "自定标题", "starred": true, "tags": []string{"重要"}}); err != nil {
		t.Fatal(err)
	}
	check := func(row M) {
		t.Helper()
		if row["title"] != "自定标题" || !truth(row["starred"]) || !slices.Equal(texts(row["tags"]), []string{"重要"}) {
			t.Errorf("本机编辑未保留 %v", row["title"])
		}
		messages := maps(row["messages"])
		if len(messages) != 1 || messages[0]["content"] != "讨论" {
			t.Errorf("原文未保留 %v", len(messages))
			return
		}
		contents := map[string]string{}
		for _, f := range maps(messages[0]["attachments"]) {
			var data []byte
			if path := str(f["localPath"]); path != "" {
				var err error
				if data, err = os.ReadFile(path); err != nil {
					t.Fatal(err)
				}
			}
			contents[str(f["filename"])] = string(data)
		}
		if integer(row["attachmentCount"]) != 3 || !reflect.DeepEqual(contents, map[string]string{"red.txt": "red", "blue.txt": "blue", "green.txt": ""}) {
			t.Errorf("附件错误 %v", contents)
		}
	}
	check(sync("final", "draft", "网页标题", "讨论", file("green", false), file("red", false)))
	check(sync("final", "", "又一标题", "讨论", file("blue", false)))
	check(sync("final", "", "空白", "  "))
	// 同一原件同时出现两次或下载地址轮换时，都只能计数一次。
	sync("repeat", "", "照片", "讨论", file("red", true))
	fresh := file("red", true)
	fresh["sourceUrl"] = "https://files.invalid/red?v=2"
	sameName := file("blue", true)
	sameName["filename"] = "red.txt"
	row := sync("repeat", "", "照片", "讨论", fresh, fresh, sameName)
	if integer(row["attachmentCount"]) != 2 || len(maps(maps(row["messages"])[0]["attachments"])) != 2 {
		t.Fatal("相同原件应去重，同名不同内容应同时保留")
	}
	delete(fresh, "sourceUrl")
	delete(sameName, "sourceUrl")
	sync("local", "", "照片", "讨论", fresh, sameName)
	row = sync("local", "", "照片", "讨论", sameName)
	if integer(row["attachmentCount"]) != 2 {
		t.Fatal("只有第二份同名附件加载时不应丢失第一份")
	}
	sync("auto", "", "初稿", "原文")
	if got := sync("auto", "", "新标题", "原文"); got["title"] != "新标题" {
		t.Fatal("未手动改名时应更新网页标题")
	}
}

func TestGeminiWebTitles(t *testing.T) {
	s := newStoreFixture(t)
	sync := func(external, previousID, previousTitle, title, want string) string {
		t.Helper()
		r, err := s.Upsert(M{"platform": "gemini", "sourceKind": "web_dom", "externalId": external,
			"previousExternalId": previousID, "previousWebTitle": previousTitle, "title": title,
			"messages": []M{{"role": "user", "content": "一段正文"}, {"role": "assistant", "content": "另一段正文"}}})
		if err != nil {
			t.Fatal(err)
		}
		id := str(r["id"])
		got, err := s.Conversation(id)
		if err != nil || got["title"] != want || len(maps(got["messages"])) != 2 {
			t.Fatalf("会话%s的标题应为%s，实际为%v，错误%v", external, want, got["title"], err)
		}
		return id
	}
	sync("a", "", "", "First", "First")
	id := sync("b", "", "", "First", "First")
	sync("b", "", "", "Second", "First")
	sync("b", "", "Other", "Second", "First")
	sync("b", "", "First", "Second", "Second")
	sync("b", "", "Second", "", "Second")
	if _, err := s.Update(id, M{"title": "自定行程"}); err != nil {
		t.Fatal(err)
	}
	sync("b", "", "Second", "Another", "自定行程")
	sync("b", "", "自定行程", "Another", "自定行程")
	next := sync("final", "b", "自定行程", "Final", "自定行程")
	sync("final", "", "自定行程", "Web", "自定行程")
	found, err := s.Search(M{"q": "自定行程"})
	if err != nil || len(maps(found["items"])) != 1 || maps(found["items"])[0]["id"] != next {
		t.Fatal("已改名的会话应只在正式编号下命中", err)
	}
	if _, err := s.Delete(next); err != nil {
		t.Fatal(err)
	}
	sync("final", "", "", "Later", "Later")
	sync("final", "", "Later", "Current", "Current")
}

func TestStoreParallelUpsertsShareOneDocument(t *testing.T) {
	first := newStoreFixture(t)
	second, err := OpenStore(first.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	run := func(s *Store, result chan error) {
		for i := 0; i < 10; i++ {
			if _, err := s.Upsert(M{"externalId": "overlap", "platform": "codex", "messages": []M{{"role": "user", "content": "同步并发测试"}}}); err != nil {
				result <- err
				return
			}
		}
		result <- nil
	}
	result := make(chan error, 2)
	go run(first, result)
	go run(second, result)
	if err := errors.Join(<-result, <-result); err != nil {
		t.Fatal(err)
	}
	data, err := first.Diagnose()
	if err != nil || !truth(data["ok"]) || integer(data["conversationCount"]) != 1 || integer(data["ftsDocumentCount"]) != 1 {
		t.Fatal(data, err)
	}
}

func TestStoreIndexTokenCompatibility(t *testing.T) {
	if got := TokenizeForFts("Hello_42 甲甲乙，乙甲 İ"); got != "hello_42 i 甲甲 甲 甲乙 乙 乙甲 乙 甲" {
		t.Fatal(got)
	}
	if got := BuildFtsMatchQuery("慢SQL 中文"); got != `"sql"* AND "慢" AND "中文"` {
		t.Fatal(got)
	}
	if got := ExtractHighlightSnippet("甲🙂乙", "", 2); got != "甲…" {
		t.Fatalf("截断破坏了字符边界 %q", got)
	}
}
