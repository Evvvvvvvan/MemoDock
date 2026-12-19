package backend

import (
	"slices"
	"strings"
	"testing"
)

func TestSearchLiteral(t *testing.T) {
	s := newStoreFixture(t)
	main, err := s.Upsert(M{"externalId": "one", "platform": "codex", "title": "计划🏖", "tags": []string{"💡"}, "messages": []M{
		{"role": "user", "content": "C++ 进度 70% 🚀 🎯", "thinking": "テスト_"},
		{"role": "assistant", "content": "文件", "attachments": []M{{"filename": "📎.txt"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upsert(M{"externalId": "two", "platform": "codex", "title": "其他", "messages": []M{
		{"role": "user", "content": "Codex 🚀"}, {"role": "assistant", "content": "🎯"},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		q, field string
		seqs     []int
	}{
		{"🏖", "title", nil}, {"💡", "none", nil}, {"%", "content", []int{0}}, {"_", "content", []int{0}},
		{"🚀 🎯", "content", []int{0}}, {"テスト", "content", []int{0}}, {"📎", "attachment", []int{1}},
		{"c++", "content", []int{0}},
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
	for q, total := range map[string]int{"  ": 2, "[]": 0, "🚀": 2, "🚀🎯": 0} {
		result, err := s.Search(M{"q": q})
		if err != nil || result["total"] != total {
			t.Fatalf("%q 期望%d条，得到%v %v", q, total, result, err)
		}
	}
}

func TestDesktopAttachmentSearch(t *testing.T) {
	db := newStoreFixture(t)
	for _, title := range []string{"Atlas 离线地图 75%_A", "Atlas 75xBA"} {
		_, err := db.Upsert(M{"externalId": title, "platform": "codex", "title": title, "messages": []M{
			{"role": "user", "content": "测试", "attachments": []M{
				{"filename": "image.webp", "mimeType": "image/webp"},
				{"filename": "notes.md", "mimeType": "text/markdown"},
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
