package backend

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestFirstPageResume(t *testing.T) {
	const limit = 4
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-layout.json")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	store, err := OpenStore(dir)
	check(err)
	add := func(i int, updated string) {
		t.Helper()
		name := "会话" + strconv.Itoa(i)
		_, err := store.Upsert(M{"externalId": name, "platform": "codex", "title": name, "updatedAt": updated,
			"messages": []M{{"role": "user", "content": "内容" + name}}})
		check(err)
	}
	// 同一更新时间横跨三页，首屏和常规搜索必须返回同一组会话。
	for i := range 11 {
		add(i, "2026-01-02T00:00:00Z")
	}
	list, err := store.Search(M{})
	check(err)
	rows := maps(list["items"])
	check(store.Close())
	assertPage := func(index int) {
		t.Helper()
		first := firstPage(dir, limit)
		offset := integer(first["offset"])
		ids := texts(first["ids"])
		items := maps(first["items"])
		if len(ids) != len(rows) || ids[index] != rows[index]["id"] || offset < 0 || offset > index || offset+len(items) <= index {
			t.Fatalf("首屏缺少完整顺序或未覆盖选中的会话 %d", index)
		}
		want := rows[offset:min(len(rows), offset+limit)]
		if first["total"] != len(rows) || len(items) != len(want) || len(items) != min(limit, len(rows)) {
			t.Fatalf("恢复会话 %d 的范围或总数异常，偏移 %v，总数 %v，窗口 %d 条", index, first["offset"], first["total"], len(items))
		}
		for i, row := range want {
			if items[i]["id"] != row["id"] {
				t.Fatalf("恢复后的列表与常规搜索顺序不一致，位置 %d", offset+i)
			}
		}
		conv := obj(first["conversation"])
		messages := maps(conv["messages"])
		if conv["id"] != rows[index]["id"] || len(messages) != 1 || messages[0]["content"] != "内容"+str(rows[index]["title"]) {
			t.Fatalf("未打开第 %d 条会话及对应正文", index+1)
		}
	}
	assertPage(0)
	for _, index := range []int{4, 10, 7} {
		check(os.WriteFile(path, []byte(jsonText(M{"conversationId": rows[index]["id"]})), 0600))
		assertPage(index)
	}
	// 两条新记录使上次选择从第二页末尾移动到第三页中间。
	target := str(rows[7]["id"])
	store, err = OpenStore(dir)
	check(err)
	add(11, "2026-01-03T00:00:00Z")
	add(12, "2026-01-04T00:00:00Z")
	list, err = store.Search(M{})
	check(err)
	rows = maps(list["items"])
	check(store.Close())
	if rows[9]["id"] != target {
		t.Fatal("同时间会话的相对顺序发生变化")
	}
	assertPage(9)

	// 阅读区选中的会话可以位于列表视口之外，首屏应各自恢复。
	check(os.WriteFile(path, []byte(jsonText(M{"conversationId": target, "chatList": M{"id": rows[2]["id"], "index": 1}})), 0600))
	first := firstPage(dir, limit)
	visible := maps(first["items"])
	if len(texts(first["ids"])) != len(rows) || len(visible) != limit || visible[1]["id"] != rows[2]["id"] ||
		obj(first["conversation"])["id"] != target {
		t.Fatal("首屏列表覆盖了独立选中的对话或未按记录标识定位")
	}
	check(os.WriteFile(path, []byte(jsonText(M{"conversationId": target})), 0600))

	store, err = OpenStore(dir)
	check(err)
	deleted, err := store.Delete(target)
	check(err)
	if !deleted {
		t.Fatal("未删除临时库中的选中会话")
	}
	check(store.Close())
	rows = append(rows[:9], rows[10:]...)
	assertPage(0)
	check(os.WriteFile(path, []byte(`{"conversationId":`), 0600))
	assertPage(0)
}
