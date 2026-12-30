package backend

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestDesktopListWindow(t *testing.T) {
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "/app/MemoDock")
	for i := range 12 {
		name := "Atlas " + strconv.Itoa(i)
		_, err := db.Upsert(M{"externalId": name, "platform": "codex", "title": name, "updatedAt": "2026-01-01T00:00:00Z",
			"messages": []M{{"role": "user", "content": strings.Repeat("route ", i+1), "attachments": []M{
				{"filename": "map.png", "mimeType": "image/png"},
			}}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	fetch := func(method string, params M) M {
		t.Helper()
		raw, err := s.invoke(t.Context(), method, []any{params}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return obj(raw)
	}
	ordered, err := db.Search(M{"q": "route"})
	if err != nil {
		t.Fatal(err)
	}
	want := maps(ordered["items"])
	chats := fetch("searchConversations", M{"q": "route", "window": 4, "anchor": want[7]["id"], "selected": want[0]["id"]})
	ids := texts(chats["ids"])
	if len(ids) != 12 || len(maps(chats["items"])) != 4 || chats["offset"] != 6 || obj(chats["selected"])["id"] != want[0]["id"] {
		t.Fatal("搜索定位时应仅取可见窗口与屏幕外选中项的摘要")
	}
	for i, row := range want {
		if row["id"] != ids[i] {
			t.Fatal("窗口排序与全文搜索不一致")
		}
	}
	files := fetch("searchAttachments", M{"kind": "image", "q": "atlas", "window": 4})
	for _, test := range []struct {
		method string
		keys   []string
	}{{"searchConversations", ids}, {"searchAttachments", texts(files["ids"])}} {
		if len(test.keys) != 12 {
			t.Fatal("缺少桌面结果标识")
		}
		// 取行以快照中的顺序为准，避免新写入内容或相同排序值打乱窗口。
		batch := []string{test.keys[9], test.keys[1], test.keys[6]}
		window := fetch(test.method, M{"q": "route", "ids": batch, "window": 4})
		items := maps(window["items"])
		if len(items) != len(batch) || window["ids"] != nil {
			t.Fatal("补载不应重复返回整份索引")
		}
		for i, item := range items {
			if item["id"] != batch[i] {
				t.Fatal("补载后记录顺序发生变化")
			}
		}
	}
	limited, err := db.Search(M{"limit": 2, "offset": 3, "window": 12, "ids": ids})
	if err != nil || len(maps(limited["items"])) != 2 || limited["ids"] != nil {
		t.Fatal("桌面窗口参数影响了外部检索接口")
	}
}

func TestSearchLiteral(t *testing.T) {
	s := newStoreFixture(t)
	filename := "manual-" + strings.Repeat("a", 72) + ".txt"
	main, err := s.Upsert(M{"externalId": "one", "platform": "codex", "title": "计划🏖", "tags": []string{"💡"}, "messages": []M{
		{"role": "user", "content": "C++ 进度 70% 🚀 🎯 CAFÉ *?[", "thinking": "テスト_ ДоК"},
		{"role": "assistant", "content": "文件", "attachments": []M{{"filename": "📎.txt"}, {"filename": filename}, {"filename": "route-test.txt"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upsert(M{"externalId": "two", "platform": "codex", "title": "其他", "messages": []M{
		{"role": "user", "content": "Codex 🚀 cafeteria", "attachments": []M{{"filename": "route-testing.txt"}}}, {"role": "assistant", "content": "🎯"},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		q, field string
		seqs     []int
	}{
		{"🏖", "title", nil}, {"💡", "none", nil}, {"%", "content", []int{0}}, {"_", "content", []int{0}},
		{"🚀 🎯", "content", []int{0}}, {"テスト", "content", []int{0}}, {"📎", "attachment", []int{1}},
		{"c++", "content", []int{0}}, {filename, "attachment", []int{1}},
		{"ROUTE-test.txt", "attachment", []int{1}}, {strings.TrimSuffix(filename, ".txt"), "attachment", []int{1}},
		{"café", "content", []int{0}}, {"док", "content", []int{0}}, {"*?[", "content", []int{0}},
	} {
		result, err := s.Search(M{"q": tc.q})
		items := maps(result["items"])
		if err != nil || len(items) != 1 || items[0]["id"] != main["id"] || items[0]["matchedField"] != tc.field {
			t.Fatalf("%q 检索结果不符 %v %v", tc.q, result, err)
		}
		seqs, err := s.Matches(str(main["id"]), tc.q)
		if err != nil || !slices.Equal(seqs, tc.seqs) {
			t.Fatalf("%q 定位错误 %v %v", tc.q, seqs, err)
		}
	}
	for q, total := range map[string]int{
		"  ": 2, "[]": 0, "🚀": 2, "🚀🎯": 0, filename + " 计划": 1, filename + " 其他": 0,
		"route test": 2, "route-test.txt 计划": 1, "route-test.txt 其他": 0,
	} {
		result, err := s.Search(M{"q": q})
		if err != nil || result["total"] != total {
			t.Fatalf("%q 期望%d条，得到%v %v", q, total, result, err)
		}
	}
}

func TestSearchMixedLiterals(t *testing.T) {
	s := newStoreFixture(t)
	for _, text := range []string{"C++ 编译 🎯 café hello👋", "C# 编译 50% cafeteria hello", "C++ 说明"} {
		if _, err := s.Upsert(M{"externalId": text, "platform": "codex", "title": "方案", "messages": []M{{"role": "user", "content": text}}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"C++ 编译", "编译 🎯", "CAFÉ 编译", "hello👋", "C++ 🎯"} {
		result, err := s.Search(M{"q": q})
		items := maps(result["items"])
		if err != nil || len(items) != 1 || items[0]["externalId"] != "C++ 编译 🎯 café hello👋" {
			t.Errorf("%q 组合检索范围错误 %v %v", q, result["total"], err)
		}
	}
}

func TestDesktopAttachmentSearch(t *testing.T) {
	db := newStoreFixture(t)
	for i, title := range []string{"Atlas 离线地图 75%_A КАРТА", "Atlas 75xBA"} {
		filename := []string{"RÉSUMÉ_50%[A]*.MD", "RÉSUMÉX50BAx.MD"}[i]
		_, err := db.Upsert(M{"externalId": title, "platform": "codex", "title": title, "messages": []M{
			{"role": "user", "content": "测试", "attachments": []M{
				{"filename": "image.webp", "mimeType": "image/webp"},
				{"filename": filename, "mimeType": "text/markdown"},
			}},
		}})
		if err != nil {
			t.Fatal(title, err)
		}
	}
	s := newService(t.Context(), db, "/app/MemoDock")
	for _, tc := range []struct {
		q, kind              string
		offset, desktop, api int
	}{
		{"离线地图", "image", 0, 1, 0},
		{"  75%_a  ", "all", 1, 2, 0},
		{"aTlAs", "doc", 0, 2, 0},
		{"WEBP", "image", 0, 2, 2},
		{"image/webp", "doc", 0, 0, 0},
		{"text/markdown", "doc", 1, 2, 2},
		{"RÉSUMÉ_50%[A]*.MD", "doc", 0, 1, 1},
		{"résumé_50%[a]*.md", "doc", 0, 1, 1},
		{"résumé", "image", 0, 0, 0},
		{"карта", "all", 0, 2, 0},
	} {
		params := M{"q": tc.q, "kind": tc.kind, "limit": 1, "offset": tc.offset}
		raw, err := s.invoke(t.Context(), "searchAttachments", []any{params}, nil)
		rows := maps(obj(raw)["items"])
		if err != nil || obj(raw)["total"] != tc.desktop || len(rows) != min(tc.desktop, 1) {
			t.Fatalf("桌面附件检索 %q 结果异常：%v %v", tc.q, raw, err)
		}
		if tc.desktop > 0 && (str(rows[0]["conversationTitle"]) == "" || str(rows[0]["messageId"]) == "") {
			t.Fatalf("附件缺少原文信息 %v", rows)
		}
		public, err := db.Attachments(params)
		if err != nil || public["total"] != tc.api {
			t.Fatalf("公开附件检索 %q 结果异常：%v %v", tc.q, public, err)
		}
	}
}

func TestSearchPrefersCompleteSnippet(t *testing.T) {
	s := newStoreFixture(t)
	_, err := s.Upsert(M{"externalId": "atlas", "platform": "codex", "title": "离线地图", "messages": []M{
		{"role": "user", "content": "Atlas的步骤见txt文件"},
		{"role": "assistant", "content": "Atlas支持断网后重连和离线地图"},
		{"role": "user", "content": "Atlas 重连回归", "attachments": []M{{"filename": "route-test.txt"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"Atlas 重连":       "Atlas 重连回归",
		"atlas 离线":       "断网后重连和离线地图",
		"route-test.txt": "附件命中：route-test.txt",
		"步骤 回归":          "步骤见txt文件",
	} {
		result, err := s.Search(M{"q": q})
		items := maps(result["items"])
		if err != nil || len(items) != 1 || !strings.Contains(str(items[0]["snippet"]), want) {
			t.Fatalf("%q 期望摘要包含 %q，得到%v %v", q, want, result, err)
		}
	}
}

func TestConversationProjects(t *testing.T) {
	s := &service{Store: newStoreFixture(t)}
	first, second := "/work/A_100%/Atlas", "/work/B/Atlas"
	for i, dir := range []string{first, first, first, second, "", ""} {
		row, err := s.Upsert(M{"externalId": strconv.Itoa(i), "platform": "codex", "workspaceCwd": dir,
			"messages": []M{{"role": "user", "content": "map route"}}})
		if err != nil {
			t.Fatal(err)
		}
		if i == 4 {
			if err := s.Exec("INSERT INTO relay_links VALUES (?,?)", row["id"], second); err != nil {
				t.Fatal(err)
			}
		}
	}
	raw, err := s.invoke(t.Context(), "conversationProjects", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, row := range maps(raw) {
		counts[str(row["directory"])] = integer(row["count"])
	}
	if counts[first] != 3 || counts[second] != 2 || counts[""] != 1 {
		t.Fatal("应按原项目目录分组，含手动关联", counts)
	}
	for path, n := range counts {
		params := M{"platform": "codex", "q": "route", "workspaceCwd": path, "window": 1, "index": 2}
		page, err := s.queryConversations(params, true)
		if err != nil || len(texts(page["ids"])) != n || len(maps(page["items"])) != 1 {
			t.Fatal(path, page, err)
		}
		for _, id := range texts(page["ids"]) {
			got, err := s.One("SELECT "+conversationProjectSQL+" AS folder FROM conversations c WHERE id=?", id)
			if err != nil || got["folder"] != path {
				t.Fatal("窗口含其他目录的会话", got, err)
			}
		}
		if public, err := s.Search(params); err != nil || integer(public["total"]) != 6 {
			t.Fatal("桌面项目筛选不能改变公共查询", err)
		}
	}
}
