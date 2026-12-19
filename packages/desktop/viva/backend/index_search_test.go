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
