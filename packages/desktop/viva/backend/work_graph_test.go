package backend

import "testing"

func TestWorkGraphAndSearchMap(t *testing.T) {
	db := newStoreFixture(t)
	p := t.TempDir()
	for _, q := range []string{"Atlas night route", "Atlas night colors", "Other subject"} {
		if e := db.rememberSearch(p, "Codex", "context_search", q, "empty"); e != nil {
			t.Fatal(e)
		}
		if _, e := db.changeGap(p, questionID("context_search", q), 1, "teach", q); e != nil {
			t.Fatal(e)
		}
	}
	r := NewMemory(db)
	graph, e := r.graph(t.Context(), p, M{"semantic": true})
	if e != nil || len(maps(graph["nodes"])) != 3 || len(maps(graph["edges"])) != 1 || truth(graph["semantic"]) {
		t.Fatal(graph, e)
	}
	match, e := r.graph(t.Context(), p, M{"query": "Atlas night"})
	if e != nil || len(maps(match["nodes"])) < 3 || maps(match["nodes"])[0]["source"] != "question" {
		t.Fatal(match, e)
	}
	other, e := r.graph(t.Context(), t.TempDir(), M{})
	if e != nil || len(maps(other["nodes"])) != 0 {
		t.Fatal(other, e)
	}
}
