package backend

import (
	"strings"
	"testing"
)

func TestWorkSearchAndCitations(t *testing.T) {
	if matchQuality("Atlas campsite", []M{{"text": "Atlas release"}}) != "weak" {
		t.Fatal("仅命中项目名不能当作有效答复")
	}
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "")
	p := t.TempDir()
	projectDialog(t, db, p, "map", M{"role": "user", "content": "Atlas route — 离线地图显示蓝色路线", "thinking": "only-private"}, M{"role": "user", "content": "Atlas password=secret"}, M{"role": "assistant", "content": "Atlas route has two stops"})
	projectDialog(t, db, t.TempDir(), "other", M{"role": "user", "content": "Atlas route with forbidden-data"})
	if err := db.rememberSearch(p, "codex", "context_search", "Atlas route", "empty"); err != nil {
		t.Fatal(err)
	}
	id := questionID("context_search", "Atlas route")
	if _, err := db.changeGap(p, id, 1, "teach", "蓝色路线"); err != nil {
		t.Fatal(err)
	}
	result, err := s.ask(t.Context(), p, M{"query": "Atlas route"})
	if err != nil {
		t.Fatal(err)
	}
	raw := jsonText(result)
	if result["quality"] != "hit" || !strings.Contains(raw, "memory") || !strings.Contains(raw, "conversation") || strings.Contains(raw, "forbidden-data") || strings.Contains(raw, "only-private") || strings.Contains(raw, "secret") {
		t.Fatal(raw)
	}
	claims := result["claims"].([]claim)
	if len(claims) == 0 || claims[0].Refs[0] != 1 {
		t.Fatal(claims)
	}
	g, e := s.checkGap(t.Context(), p, id)
	if e != nil || integer(g["count"]) == 0 {
		t.Fatal(g, e)
	}
	filtered, e := s.ask(t.Context(), p, M{"query": "Atlas route", "platform": "codex", "source": "conversation"})
	if e != nil || len(maps(filtered["items"])) != 2 {
		t.Fatal(filtered, e)
	}
	if _, e := s.ask(t.Context(), p, M{"query": "Atlas", "provider": "claude", "consent": "false"}); e != errWorkDenied {
		t.Fatal("未确认就允许外部模型", e)
	}
	none, e := s.ask(t.Context(), p, M{"query": "IrrelevantZXY", "provider": "claude", "consent": true})
	if e != nil || none["quality"] != "empty" || len(none["claims"].([]claim)) != 0 {
		t.Fatal(none, e)
	}
	checked := checkedClaims([]claim{{"invalid", []int{99}}, {"no evidence", nil}, {"fake [1]", []int{1}}, {"valid", []int{1}}}, 2)
	if len(checked) != 1 || checked[0].Text != "valid" {
		t.Fatal(checked)
	}
}
