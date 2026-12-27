package backend

import (
	"encoding/json"
	"testing"
)

// 使用旧版真实导入产生的顺序编号模拟已有库，后续两次走完整导入入口。此处不运行旧版安装程序。
func TestWindowsLegacyIdentityComparison(t *testing.T) {
	for _, c := range []struct{ name, key, data string }{
		{"generated", "backup-0", `{"conversations":[{"title":"Case no number","messages":[{"role":"user","content":"archive same sentence"}]}]}`},
		{"explicit", "control", `{"conversations":[{"title":"Case no number","externalId":"control","messages":[{"role":"user","content":"archive same sentence"}]}]}`},
	} {
		s := newStoreFixture(t)
		entry, err := s.Upsert(M{"title": "Case no number", "platform": "custom", "externalId": c.key, "sourceKind": "import", "messages": []M{{"role": "user", "externalId": "0", "content": "archive same sentence"}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Update(str(entry["id"]), M{"starred": true}); err != nil {
			t.Fatal(err)
		}
		counts := []int{1}
		for range 2 {
			if _, err = s.Import("backup.json", "auto", []byte(c.data)); err != nil {
				t.Fatal(err)
			}
			result, err := s.Search(M{"q": "archive same sentence"})
			if err != nil {
				t.Fatal(err)
			}
			counts = append(counts, integer(result["total"]))
		}
		old, err := s.Conversation(str(entry["id"]))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(M{"case": c.name, "oldStar": truth(old["starred"]), "counts": counts})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("MD27_LEGACY %s", data)
	}
}
