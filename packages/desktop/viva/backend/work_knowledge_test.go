package backend

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestWorkDocumentsAndAttachmentScope(t *testing.T) {
	db := newStoreFixture(t)
	p, other := t.TempDir(), t.TempDir()
	ctx := t.Context()
	for _, d := range [][3]string{
		{"memo.md", "# Atlas\n步行路线经过公园", "公园"},
		{"pet.txt", "hello 离线地图", "地图"},
		{"items.csv", "a,b\n标签,价格", "价格"},
		{"test.json", `{"name":"小河"}`, "小河"},
		{"data.xml", `<a label="火车">铁轨</a>`, "铁轨"},
		{"page.html", "<script>noIndexNeedle</script><p>降雨 &amp; 云</p>", "降雨"},
	} {
		result, e := db.indexDocument(ctx, p, d[0], "", "", []byte(d[1]), false)
		if e != nil {
			t.Fatal(d[0], e)
		}
		again, e := db.indexDocument(ctx, p, d[0], "", "", []byte(d[1]), false)
		if e != nil || !truth(again["duplicate"]) {
			t.Fatal(again, e)
		}
		hits, e := db.knowledgeMatches(p, d[2], false)
		if e != nil || len(hits) != 1 || hits[0]["documentId"] != result["id"] {
			t.Fatal(d[0], hits, e)
		}
		if rows, e := db.knowledgeMatches(other, d[2], false); e != nil || len(rows) != 0 {
			t.Fatal(rows, e)
		}
		if rows, e := db.knowledgeMatches(p, d[2], true); e != nil || len(rows) != 0 {
			t.Fatal(rows, e)
		}
	}
	if rows, e := db.knowledgeMatches(p, "noIndexNeedle", false); e != nil || len(rows) > 0 {
		t.Fatal(rows, e)
	}
	for _, name := range []string{"../path.md", "a.exe", "bad.json", "bad.xml", "nul.txt"} {
		if _, e := db.indexDocument(ctx, p, name, "", "", []byte("bad\x00"), false); e == nil {
			t.Fatal(name)
		}
	}
	chat := projectDialog(t, db, p, "atlas", M{"role": "user", "content": "上传附件", "attachments": []M{{"filename": "field.txt", "dataUrl": "data:text/plain;base64,Y2hhcmxpZQ=="}}})
	files, e := db.projectAttachments(p, 0)
	if e != nil || len(files) != 1 {
		t.Fatal(files, e)
	}
	att := str(files[0]["id"])
	if _, e = db.indexAttachment(ctx, other, att); !errors.Is(e, errContextStale) {
		t.Fatal(e)
	}
	indexed, e := db.indexAttachment(ctx, p, att)
	if e != nil {
		t.Fatal(e)
	}
	work, e := NewMemory(db).workSearch(ctx, p, M{"query": "charlie"})
	if e != nil || work["quality"] != "hit" || !strings.Contains(jsonText(work), att) {
		t.Fatal(work, e)
	}
	if e = db.Exec("UPDATE conversations SET workspace_cwd=? WHERE id=?", other, chat); e != nil {
		t.Fatal(e)
	}
	if hits, e := db.knowledgeMatches(p, "charlie", false); e != nil || len(hits) > 0 {
		t.Fatal(hits, e)
	}
	if e = db.removeDocument(other, str(indexed["id"])); !errors.Is(e, errContextStale) {
		t.Fatal(e)
	}
	if e = db.removeDocument(p, str(indexed["id"])); e != nil {
		t.Fatal(e)
	}
}

func TestWorkVectorRankAndCancellation(t *testing.T) {
	db := newStoreFixture(t)
	p := t.TempDir()
	doc, e := db.indexDocument(t.Context(), p, "long.md", "", "", []byte("# 标题\n"+strings.Repeat("东西南北", 900)), false)
	if e != nil || integer(doc["chunks"]) < 3 {
		t.Fatal(doc, e)
	}
	if err := db.Exec("INSERT INTO work_vectors VALUES(?,?,?)", doc["id"], 2, vectorBlob([]float32{0, 1})); err != nil {
		t.Fatal(err)
	}
	items, e := db.vectorMatches(t.Context(), p, false, []float32{0, 1})
	if e != nil || len(items) != 1 || integer(items[0]["part"]) != 2 {
		t.Fatal(e, len(items))
	}
	items = fuseKnowledge([]M{{"documentId": doc["id"], "part": 1}, {"documentId": doc["id"], "part": 2}}, items)
	if len(items) != 2 || integer(items[0]["part"]) != 2 {
		t.Fatal("混合排序或去重异常")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = db.indexDocument(ctx, p, "aborted.txt", "", "", []byte("temporary"), false); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if docs, e := db.documents(p, false, 0); e != nil || len(docs) != 1 {
		t.Fatal(docs, e)
	}
}
