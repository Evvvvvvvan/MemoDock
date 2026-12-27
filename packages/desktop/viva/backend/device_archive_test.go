package backend

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func archiveTestRecords(t *testing.T, s *Store) map[string][]byte {
	t.Helper()
	records := map[string][]byte{}
	if err := s.archiveRecords(t.Context(), func(id string, data []byte) error {
		if records[id] != nil || !memoryMatch(`^[0-9a-f]{24}$`, id) {
			t.Fatal("归档编号重复或非法")
		}
		records[id] = data
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return records
}

func TestDeviceArchive(t *testing.T) {
	t.Run("full archive and second destination", func(t *testing.T) {
		from, to, next := newStoreFixture(t), newStoreFixture(t), newStoreFixture(t)
		project := t.TempDir()
		file := M{"filename": "note.txt", "mimeType": "text/plain", "dataUrl": "data:text/plain;base64,aGVsbG8="}
		id := projectDialog(t, from, project, "source",
			M{"role": "user", "content": "本项目使用 OriginalDB。", "attachments": []M{file}},
			M{"role": "assistant", "content": "第一种结果", "thinking": "如果失败就回滚", "externalId": "turn-2"},
			M{"role": "tool", "content": "运行结果", "attachments": []M{file}},
			M{"role": "user", "attachments": []M{{"filename": "missing.png", "sourceUrl": "https://example.invalid/image"}}})
		loose := projectDialog(t, from, "", "loose", M{"role": "system", "content": "独立会话 MD2/unshared/invite/value"})
		if _, err := from.Update(id, M{"title": "自定义标题", "tags": []string{"蓝色", "定稿"}, "starred": true}); err != nil {
			t.Fatal(err)
		}
		m, err := from.One(memoryOriginal+" WHERE c.id=? AND m.seq=0", id)
		if err != nil {
			t.Fatal(err)
		}
		ref := M{"id": m["id"], "stamp": memoryStamp(m)}
		mem := NewMemory(from)
		if _, err = mem.Relay(t.Context(), M{"type": "mark", "project": project, "ref": ref, "kind": "decision", "summary": "本项目使用 OriginalDB。"}, nil); err != nil {
			t.Fatal(err)
		}
		if _, err = mem.ProposeProjectMemory(M{"project": project, "conversationId": id, "seq": 1, "kind": "fact", "summary": "候选摘要"}); err != nil {
			t.Fatal(err)
		}
		if _, err = mem.Relay(t.Context(), M{"type": "save", "project": project, "goal": "下次检查归档", "refs": []M{ref}}, nil); err != nil {
			t.Fatal(err)
		}
		before := archiveTestRecords(t, from)
		if len(before) != 2 || !reflect.DeepEqual(before, archiveTestRecords(t, from)) || bytes.Contains(before[loose], []byte("unshared")) || bytes.Contains(before[id], []byte(from.Dir)) {
			t.Fatal("归档不稳定、遗漏未关联对话或包含未授权字段")
		}
		for _, dest := range []*Store{to, next} {
			for key, data := range before {
				if changed, err := dest.mergeRecord(t.Context(), key, data); err != nil || !changed {
					t.Fatal("恢复失败", changed, err)
				}
				if changed, err := dest.mergeRecord(t.Context(), key, data); err != nil || changed {
					t.Fatal("重复写入", changed, err)
				}
			}
			after := archiveTestRecords(t, dest)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("跨设备重新备份时原始归属或内容漂移")
			}
			before = after
		}
		if v := projectView(t, NewMemory(next), project, ""); v.Conversations != 0 || len(v.Items) != 0 {
			t.Fatal("原始路径覆盖了本机项目")
		}
		rows, err := next.Search(M{"q": "OriginalDB"})
		if err != nil || len(maps(rows["items"])) != 1 {
			t.Fatal("无法搜索恢复内容", err)
		}
		got, err := next.Conversation(str(maps(rows["items"])[0]["id"]))
		if err != nil || got["title"] != "自定义标题" || !truth(got["starred"]) || !slices.Equal(texts(got["tags"]), []string{"蓝色", "定稿"}) || got["platform"] != "custom" || got["sourcePath"] != "" {
			t.Fatal("未保留标题、标签或来源隔离", err)
		}
		messages := maps(got["messages"])
		if len(messages) != 4 || messages[1]["thinking"] != "如果失败就回滚" || messages[2]["role"] != "tool" || maps(messages[3]["attachments"])[0]["localPath"] != "" {
			t.Fatal("未保留工具调用、思考或附件占位")
		}
		for _, seq := range []int{0, 2} {
			raw, err := os.ReadFile(str(maps(messages[seq]["attachments"])[0]["localPath"]))
			if err != nil || string(raw) != "hello" {
				t.Fatal("未恢复原件", err)
			}
		}
		dir := str(got["workspaceCwd"])
		view := projectView(t, NewMemory(next), dir, "")
		if view.Automatic || len(view.Items) != 1 || view.Items[0].Level != "confirmed" || view.Items[0].Summary != "本项目使用 OriginalDB。" {
			t.Fatal("独立项目未能保留已确认记忆")
		}
		board, err := NewMemory(next).Relay(t.Context(), M{"type": "read", "project": dir}, nil)
		if err != nil || len(maps(board["proposals"])) != 1 || len(maps(board["snapshots"])) != 1 ||
			len(maps(board["saved"])) != 1 || maps(board["saved"])[0]["id"] != messages[0]["id"] || integer(board["invalid"]) != 0 {
			t.Fatal("未正确恢复记忆、待审提案和接力进度", err)
		}
	})

	t.Run("append and fork without replacing native", func(t *testing.T) {
		a, b := newStoreFixture(t), newStoreFixture(t)
		pa, pb := t.TempDir(), t.TempDir()
		id := projectDialog(t, b, pb, "same", M{"role": "user", "content": "本机不能覆盖"})
		first := M{"role": "user", "content": "首段"}
		transfer := func(change bool, body ...M) {
			t.Helper()
			projectDialog(t, a, pa, "same", body...)
			records := archiveTestRecords(t, a)
			if got, err := b.mergeRecord(t.Context(), id, records[id]); got != change || err != nil {
				t.Fatal(got, err)
			}
		}
		transfer(true, first)
		second := M{"role": "assistant", "content": "接着说"}
		transfer(true, first, second)
		transfer(false, first)
		other := M{"role": "assistant", "content": "保留另一个版本"}
		transfer(true, first, other)
		transfer(true, first, other, M{"role": "user", "content": "继续另一版本"})
		if c, err := b.Conversation(id); err != nil || c["preview"] != "本机不能覆盖" {
			t.Fatal(c, err)
		}
		records := archiveTestRecords(t, b)
		if len(records) != 3 {
			t.Fatal("分叉丢失或重复", len(records))
		}
		for id, data := range records {
			if changed, err := b.mergeRecord(t.Context(), id, data); err != nil || changed {
				t.Fatal("重放本机归档产生了新副本", err)
			}
		}
	})

	t.Run("concurrent branches", func(t *testing.T) {
		a, b, c := newStoreFixture(t), newStoreFixture(t), newStoreFixture(t)
		dir := t.TempDir()
		opening := M{"role": "user", "content": "同一段开场", "createdAt": now()}
		id := projectDialog(t, a, dir, "shared", opening, M{"role": "assistant", "content": "蓝色方案"})
		projectDialog(t, b, dir, "shared", opening, M{"role": "assistant", "content": "灰色方案"})
		left, right := archiveTestRecords(t, a)[id], archiveTestRecords(t, b)[id]
		done := make(chan error, 2)
		for _, packet := range [][]byte{left, right} {
			go func() {
				_, err := c.mergeRecord(t.Context(), id, packet)
				done <- err
			}()
		}
		for range 2 {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		for _, packet := range [][]byte{right, left} {
			if changed, err := c.mergeRecord(t.Context(), id, packet); err != nil || changed {
				t.Fatal("并发分支重放", err)
			}
		}
		if len(archiveTestRecords(t, c)) != 2 {
			t.Fatal("并发分支未独立保留")
		}
		for _, term := range []string{"蓝色方案", "灰色方案"} {
			items, err := c.Search(M{"q": term})
			if err != nil || len(maps(items["items"])) != 1 {
				t.Fatal("分支正文无法检索", err)
			}
		}
	})

	t.Run("old snapshot and metadata changes", func(t *testing.T) {
		a, b := newStoreFixture(t), newStoreFixture(t)
		pa := t.TempDir()
		first := M{"externalId": "first", "role": "user", "content": "旧版", "createdAt": now()}
		id := projectDialog(t, a, pa, "append", first)
		if _, err := a.Update(id, M{"title": "旧名", "starred": true, "tags": []string{"旧标签"}}); err != nil {
			t.Fatal(err)
		}
		initial := archiveTestRecords(t, a)[id]
		if changed, err := b.mergeRecord(t.Context(), id, initial); err != nil || !changed {
			t.Fatal(changed, err)
		}
		if _, err := a.Upsert(M{"platform": "codex", "sourceKind": "agent_collector", "externalId": "append", "workspaceCwd": pa,
			"messages": []M{first, {"externalId": "second", "role": "assistant", "content": "新答复"}}}); err != nil {
			t.Fatal(err)
		}
		if changed, err := a.mergeRecord(t.Context(), id, initial); err != nil || changed {
			t.Fatal("旧前缀回流成副本", changed, err)
		}
		if _, err := a.Update(id, M{"title": "新名", "starred": false, "tags": []string{"新标签"}}); err != nil {
			t.Fatal(err)
		}
		updated := archiveTestRecords(t, a)
		if changed, err := b.mergeRecord(t.Context(), id, updated[id]); err != nil || !changed {
			t.Fatal(changed, err)
		}
		if !reflect.DeepEqual(updated, archiveTestRecords(t, b)) {
			t.Fatal("增量同步未保留来源元数据变动")
		}
		row, err := b.One("SELECT id FROM conversations")
		if err != nil || row == nil {
			t.Fatal(err)
		}
		if _, err := b.Update(str(row["id"]), M{"title": "本机命名", "starred": true}); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Update(id, M{"title": "来源再次改名"}); err != nil {
			t.Fatal(err)
		}
		if changed, err := b.mergeRecord(t.Context(), id, archiveTestRecords(t, a)[id]); err != nil || !changed {
			t.Fatal(changed, err)
		}
		row, err = b.One("SELECT title,starred FROM conversations")
		if err != nil || row["title"] != "本机命名" || !truth(row["starred"]) {
			t.Fatal("覆盖了本机编辑", err)
		}
	})

	t.Run("local credentials", func(t *testing.T) {
		db := newStoreFixture(t)
		cfg := vaultConfig{Key: bytes.Repeat([]byte{0xab}, 32), Password: "示例测试<口令>"}
		if err := writeAtomic(filepath.Join(db.Dir, "device-sync.json"), []byte(jsonText(cfg))); err != nil {
			t.Fatal(err)
		}
		folder := t.TempDir()
		device := strings.Repeat("T", 26)
		if err := writeAtomic(filepath.Join(db.Dir, "device-group.json"), []byte(jsonText(M{"Token": device}))); err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{base64.RawURLEncoding.EncodeToString(cfg.Key), base64.StdEncoding.EncodeToString(cfg.Key), cfg.Password, device} {
			id := projectDialog(t, db, folder, "private", M{"role": "user", "content": text})
			if raw, err := db.deviceExport(t.Context(), folder, "", []string{id}, false); !errors.Is(err, errArchiveSecret) || len(raw) > 0 {
				t.Fatal("手动发送未拒绝同步或设备凭据", err)
			}
			err := db.archiveRecords(t.Context(), func(string, []byte) error { t.Fatal("敏感内容不应交给传输层"); return nil })
			if !errors.Is(err, errArchiveSecret) {
				t.Fatal("未拒绝归档同步凭据", err)
			}
		}
		invite := "MD2/ZW5kcG9pbnQ/" + strings.Repeat("H", 43) + "/" + strings.Repeat("F", 26)
		projectDialog(t, db, folder, "private", M{"role": "user", "attachments": []M{{"filename": "memo.txt", "dataUrl": "data:text/plain," + invite}}})
		if err := db.archiveRecords(t.Context(), func(string, []byte) error { return nil }); !errors.Is(err, errArchiveSecret) {
			t.Fatal("未拦截附件中的邀请", err)
		}
		cfg.Password = "1"
		if err := writeAtomic(filepath.Join(db.Dir, "device-sync.json"), []byte(jsonText(cfg))); err != nil {
			t.Fatal(err)
		}
		projectDialog(t, db, "", "private", M{"role": "user", "content": "阶段1通过"})
		if len(archiveTestRecords(t, db)) != 1 {
			t.Fatal("短密码误伤普通文本")
		}
		projectDialog(t, db, "", "private", M{"role": "user", "content": "password=1"})
		if err := db.archiveRecords(t.Context(), func(string, []byte) error { return nil }); !errors.Is(err, errArchiveSecret) {
			t.Fatal("未保护短密码", err)
		}
	})

	t.Run("limits", func(t *testing.T) {
		db := newStoreFixture(t)
		var files []M
		for _, text := range []string{"a", "b", "c"} {
			files = append(files, M{"filename": text + ".txt", "dataUrl": "data:text/plain," + text})
		}
		projectDialog(t, db, "", "size", M{"role": "user", "content": "原件上限", "attachments": files})
		for _, size := range []int{(200 << 20) + 1, 180 << 20} {
			if err := db.Exec("UPDATE attachments SET size_bytes=?", size); err != nil {
				t.Fatal(err)
			}
			if err := db.archiveRecords(t.Context(), func(string, []byte) error { return nil }); !errors.Is(err, errArchiveSize) {
				t.Fatal("附件或总大小已超限", err)
			}
		}
	})

	t.Run("integrity and cancellation", func(t *testing.T) {
		from, to := newStoreFixture(t), newStoreFixture(t)
		project := t.TempDir()
		id := projectDialog(t, from, project, "asset", M{"role": "user", "content": "正文", "attachments": []M{{"filename": "test.txt", "mimeType": "text/plain", "dataUrl": "data:text/plain;base64,aGVsbG8="}}})
		data := archiveTestRecords(t, from)[id]
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if changed, err := to.mergeRecord(ctx, id, data); changed || !errors.Is(err, context.Canceled) {
			t.Fatal(changed, err)
		}
		offset := bytes.Index(data, []byte("hello"))
		if offset == -1 {
			t.Fatal("缺少原件")
		}
		data[offset] ^= 1
		if changed, err := to.mergeRecord(t.Context(), id, data); changed || err == nil {
			t.Fatal("损坏原件被接受", changed, err)
		}
		if len(archiveTestRecords(t, to)) != 0 {
			t.Fatal("损坏归档仍部分写入")
		}
		if err := os.WriteFile(filepath.Join(from.Dir, "auth-token"), []byte(strings.Repeat("Q", 64)), 0600); err != nil {
			t.Fatal(err)
		}
		projectDialog(t, from, project, "private", M{"role": "user", "content": strings.Repeat("Q", 64)})
		if err := from.archiveRecords(t.Context(), func(string, []byte) error { return nil }); !errors.Is(err, errArchiveSecret) {
			t.Fatal("未拒绝备份配对凭据", err)
		}
	})
}
