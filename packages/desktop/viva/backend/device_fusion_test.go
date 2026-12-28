package backend

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestDeviceFusion(t *testing.T) {
	t.Run("scope and review", func(t *testing.T) {
		from, to := newStoreFixture(t), newStoreFixture(t)
		a, b, linked, other := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
		outside := projectDialog(t, from, other, "outside", M{"role": "user", "content": "本项目使用 UnrelatedDB。"})
		projectDialog(t, from, linked, "excluded", M{"role": "assistant", "content": "private unrelated answer"})
		id := projectDialog(t, from, linked, "Atlas",
			M{"role": "system", "content": "private system"},
			M{"role": "user", "content": "本项目使用 LakeDB。"},
			M{"role": "assistant", "content": "password=not-public <think>inner</think> MD1/10.0.0.1:3111/privateToken MD2/privateInvite MD3/privateSyncInvite " + linked + " https://private.invalid", "thinking": "reasoning"},
			M{"role": "user", "attachments": []M{{"filename": "private.txt", "dataUrl": "data:text/plain;base64,aGVsbG8="}}})
		s := newService(t.Context(), from, "app")
		if err := s.changeFolder(a, linked, "", true); err != nil {
			t.Fatal(err)
		}
		scope := projectView(t, s.memory, a, "").FolderScope
		source, err := s.deviceAction(t.Context(), M{"type": "projects", "project": a})
		if err != nil || source["project"] != a || source["folderScope"] != scope || len(maps(source["conversations"])) != 2 {
			t.Fatal("发送页未沿用项目关联目录范围", err)
		}
		for _, chat := range maps(source["conversations"]) {
			if chat["id"] == outside || len(chat) != 3 || chat["title"] == nil || chat["platform"] == nil {
				t.Fatal("发送页返回了项目以外的对话或多余字段")
			}
		}
		if _, err := from.deviceExport(t.Context(), a, "", []string{id}, true); !errors.Is(err, errFolderConflict) {
			t.Fatal("发送未核对关联目录", err)
		}
		if _, err := from.deviceExport(t.Context(), a, scope, []string{id, outside}, true); !errors.Is(err, errDeviceSource) {
			t.Fatal("发送了其他项目", err)
		}
		raw, err := from.deviceExport(t.Context(), a, scope, []string{id}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{"private", "inner", "not-public", "reasoning", "aGVsbG8", "UnrelatedDB", linked, a, id} {
			if bytes.Contains(raw, []byte(text)) {
				t.Fatal("发送了范围外内容", text)
			}
		}
		preview, err := devicePreview(raw)
		if err != nil || preview["chats"] != 1 || preview["messages"] != 3 || preview["memories"] != 1 || !slices.Equal(texts(preview["titles"]), []string{"Atlas"}) {
			t.Fatal(preview, err)
		}
		res, err := to.deviceImport(b, "", raw)
		if err != nil || res["added"] != 1 || res["pending"] != 1 {
			t.Fatal(res, err)
		}
		mem := NewMemory(to)
		if v := projectView(t, mem, b, ""); v.Proposals != 1 || len(v.Items) != 0 {
			t.Fatal("未审核记忆自动生效", v)
		}
		hits, err := mem.projectEvidence(t.Context(), b, "LakeDB", 5)
		if err != nil || len(maps(hits["items"])) != 0 {
			t.Fatal("收到的原文自动成为项目证据", hits, err)
		}
		p, err := to.One("SELECT id FROM relay_proposals WHERE project=?", b)
		if err != nil || p == nil {
			t.Fatal(err)
		}
		if _, err := mem.Relay(t.Context(), M{"type": "review", "project": b, "approve": true, "ids": []string{str(p["id"])}}, nil); err != nil {
			t.Fatal(err)
		}
		if v := projectView(t, mem, b, ""); len(v.Items) != 1 || v.Items[0].Level != "confirmed" || !strings.Contains(v.Items[0].Summary, "LakeDB") {
			t.Fatal(v)
		}
		if res, err := to.deviceImport(b, "", raw); err != nil || res["duplicates"] != 2 || res["pending"] != 0 {
			t.Fatal("重复提交", res, err)
		}
		if _, err := to.deviceExport(t.Context(), b, "", nil, true); !errors.Is(err, errDeviceEmpty) {
			t.Fatal("接收的记忆被再次发送", err)
		}
		received, err := newService(t.Context(), to, "app").deviceAction(t.Context(), M{"type": "projects", "project": b})
		if err != nil || len(maps(received["conversations"])) != 0 {
			t.Fatal("发送页列出了接收的对话", err)
		}
		rows, err := to.Query("SELECT id FROM conversations WHERE workspace_cwd=?", b)
		if err != nil || len(rows) != 2 {
			t.Fatal(rows, err)
		}
		for _, c := range rows {
			if _, err := to.deviceExport(t.Context(), b, "", []string{str(c["id"])}, false); !errors.Is(err, errDeviceSource) {
				t.Fatal("接收的对话被再次发送", err)
			}
		}
	})

	t.Run("append fork and replay", func(t *testing.T) {
		from, to := newStoreFixture(t), newStoreFixture(t)
		a, b := t.TempDir(), t.TempDir()
		localID := projectDialog(t, to, b, "same", M{"role": "user", "content": "本机原件"})
		transfer := func(want string, lines ...string) {
			t.Helper()
			body := []M{}
			for i, text := range lines {
				body = append(body, M{"role": []string{"user", "assistant"}[i%2], "content": text, "createdAt": fmt.Sprintf("2026-01-01T00:00:%02dZ", i)})
			}
			id := projectDialog(t, from, a, "same", body...)
			raw, err := from.deviceExport(t.Context(), a, "", []string{id}, false)
			if err != nil {
				t.Fatal(err)
			}
			res, err := to.deviceImport(b, "", raw)
			if err != nil || res[want] != 1 {
				t.Fatal(want, res, err)
			}
		}
		transfer("added", "A", "B")
		c, err := to.One("SELECT id FROM conversations WHERE platform='custom'")
		if err != nil || c == nil {
			t.Fatal(c, err)
		}
		id := str(c["id"])
		if _, err := to.Update(id, M{"title": "本机命名", "starred": true, "tags": []string{"手工"}}); err != nil {
			t.Fatal(err)
		}
		mark, err := to.One(memoryOriginal+" WHERE c.id=? AND m.seq=1", id)
		if err != nil || mark == nil {
			t.Fatal(err)
		}
		if _, err := NewMemory(to).Relay(t.Context(), M{"project": b, "type": "mark", "ref": M{"id": mark["id"], "stamp": memoryStamp(mark)}, "kind": "decision", "summary": "保留这条决定"}, nil); err != nil {
			t.Fatal(err)
		}
		transfer("extended", "A", "B", "Second")
		transfer("duplicates", "A", "B")
		transfer("forks", "A", "C")
		transfer("extended", "A", "C", "ForkOnly")
		transfer("duplicates", "A", "C")
		transfer("duplicates", "A")
		transfer("extended", "A", "B", "Second", "LastAnswer")
		original, err := to.Conversation(localID)
		if err != nil || original["preview"] != "本机原件" {
			t.Fatal(original, err)
		}
		first, err := to.Conversation(id)
		if err != nil || first["title"] != "本机命名" || first["starred"] != true || !slices.Equal(texts(first["tags"]), []string{"手工"}) ||
			len(maps(first["messages"])) != 4 || maps(first["messages"])[1]["id"] != mark["id"] || maps(first["messages"])[3]["content"] != "LastAnswer" {
			t.Fatal(first, err)
		}
		view := projectView(t, NewMemory(to), b, "")
		if view.Conversations != 3 || len(view.Items) != 1 || view.Items[0].Summary != "保留这条决定" || view.Items[0].ConversationID != id {
			t.Fatal("错误合并或丢失引用", view)
		}
		other, err := to.Search(M{"q": "ForkOnly"})
		if err != nil || len(maps(other["items"])) != 1 || maps(other["items"])[0]["id"] == id {
			t.Fatal("未检索到独立分支", err, other)
		}
	})

	t.Run("native archive", func(t *testing.T) {
		from, to := newStoreFixture(t), newStoreFixture(t)
		a, b := t.TempDir(), t.TempDir()
		body := M{"role": "user", "content": strings.Repeat("完整原话,", 20001), "createdAt": now()}
		id := projectDialog(t, from, a, "same", body)
		projectDialog(t, to, b, "same", body, M{"role": "assistant", "content": "本机回答", "thinking": "本机思考"})
		raw, err := from.deviceExport(t.Context(), a, "", []string{id}, false)
		if err != nil || !bytes.Contains(raw, []byte(str(body["content"]))) {
			t.Fatal("长正文截断", err)
		}
		if res, err := to.deviceImport(b, "", raw); err != nil || res["duplicates"] != 1 {
			t.Fatal(res, err)
		}
		if v := projectView(t, NewMemory(to), b, ""); v.Conversations != 1 || v.Messages != 2 {
			t.Fatal("重复收录本机已有对话", v)
		}
		original, err := to.Conversation(id)
		if err != nil || maps(original["messages"])[1]["thinking"] != "本机思考" {
			t.Fatal("改写了本机原件", err)
		}
	})

	t.Run("pending capacity", func(t *testing.T) {
		from, to := newStoreFixture(t), newStoreFixture(t)
		a, b := t.TempDir(), t.TempDir()
		projectDialog(t, from, a, "Fixture", M{"role": "user", "content": "本项目使用 LakeDB。"})
		raw, err := from.deviceExport(t.Context(), a, "", nil, true)
		if err != nil {
			t.Fatal(err)
		}
		p, err := decodeDevice(raw)
		if err != nil || len(p.Memory.Items) != 1 {
			t.Fatal(err)
		}
		for i := 1; i <= 100; i++ {
			item := p.Memory.Items[0]
			item.Summary = fmt.Sprintf("活动场地编号为%d号厅", i)
			item.ID = StableID("item", item.Summary)
			item.Seq = i
			p.Memory.Items = append(p.Memory.Items, item)
		}
		raw = []byte(jsonText(p))
		if res, err := to.deviceImport(b, "", raw); err != nil || res["pending"] != 100 || res["remaining"] != 1 {
			t.Fatal("队满未提示剩余条目", res, err)
		}
		row, err := to.One("SELECT id FROM relay_proposals WHERE project=? LIMIT 1", b)
		if err != nil || row == nil {
			t.Fatal(err)
		}
		if _, err := NewMemory(to).Relay(t.Context(), M{"type": "review", "project": b, "approve": false, "ids": []string{str(row["id"])}}, nil); err != nil {
			t.Fatal(err)
		}
		if res, err := to.deviceImport(b, "", raw); err != nil || res["pending"] != 1 || res["remaining"] != 0 {
			t.Fatal("未按可用名额补传剩余记忆", res, err)
		}
		if row, err := to.One("SELECT id FROM relay_proposals WHERE summary=?", p.Memory.Items[100].Summary); err != nil || row == nil {
			t.Fatal("重新送审了已忽略项", err)
		}
	})

	t.Run("validation and rollback", func(t *testing.T) {
		from, to := newStoreFixture(t), newStoreFixture(t)
		a, b := t.TempDir(), t.TempDir()
		id := projectDialog(t, from, a, "Fixture", M{"role": "user", "content": "本项目使用 LakeDB。"})
		raw, err := from.deviceExport(t.Context(), a, "", []string{id}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{strings.Replace(string(raw), `"chats":[`, `"chats":[`+strings.Repeat("null,", deviceMessages+1), 1),
			string(raw) + "{}", strings.Replace(string(raw), deviceFormat, "other", 1),
			strings.Replace(string(raw), `"role":"user"`, `"role":"system"`, 1),
			strings.Replace(string(raw), `"origin"`, `"sourcePath":"path","origin"`, 1),
			strings.Replace(string(raw), `"summary":"`, `"summary":"密码`, 1)} {
			if _, err := devicePreview([]byte(bad)); err == nil {
				t.Fatal("未拦截错误预览")
			}
			if _, err := to.deviceImport(b, "", []byte(bad)); err == nil {
				t.Fatal("未拦截错误导入")
			}
		}
		projectDialog(t, to, b, "Local", M{"role": "user", "content": "本项目使用 LakeDB。"})
		res, err := to.deviceImport(b, "", raw)
		if err != nil || res["pending"] != 0 {
			t.Fatal("重复导入相同记忆", err, res)
		}
		change := strings.Replace(string(raw), `"kind":"fact"`, `"kind":"decision"`, 1)
		if res, err := to.deviceImport(b, "", []byte(change)); err != nil || res["pending"] != 1 {
			t.Fatal("不同类型的记忆被当作重复", res, err)
		}
		target, linked := t.TempDir(), t.TempDir()
		if err = newService(t.Context(), to, "app").changeFolder(target, linked, "", true); err != nil {
			t.Fatal(err)
		}
		if _, err = to.deviceImport(target, "", raw); !errors.Is(err, errFolderConflict) {
			t.Fatal("预览后关联目录已变化", err)
		}
		if _, err = to.deviceImport(linked, "", raw); !errors.Is(err, errFolderConflict) {
			t.Fatal("预览后目标成了其他项目的关联目录", err)
		}
		scope := projectView(t, NewMemory(to), target, "").FolderScope
		if err = to.Exec("CREATE TRIGGER reject_device BEFORE INSERT ON relay_proposals BEGIN SELECT RAISE(ABORT,'fixture'); END"); err != nil {
			t.Fatal(err)
		}
		if _, err = to.deviceImport(target, scope, raw); err == nil || !strings.Contains(err.Error(), "fixture") {
			t.Fatal("未触发待审核记录写入失败", err)
		}
		if v := projectView(t, NewMemory(to), target, ""); v.Conversations != 0 || v.Proposals != 0 {
			t.Fatal("未回滚整批写入", v)
		}
	})
}
