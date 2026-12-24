package backend

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportAlma(t *testing.T) {
	const thread = `{"id":"atlas","title":"Prompted Atlas","model":"demo","createdAt":"2025-01-01T00:00:00Z","updatedAt":1735689660000,"messages":[
		{"id":"u","threadId":"atlas","timestamp":1735689601,"message":{"id":"inner","role":"user","parts":[{"type":"text","text":"路线？"}]}},
		{"threadId":"atlas","message":{"role":"system","parts":[{"type":"text","text":"system"}]}},
		{"threadId":"atlas","message":{"role":"tool","parts":[{"type":"text","text":"result"}]}},
		{"threadId":"atlas","parentToolCallId":"call","message":{"role":"assistant","parts":[{"type":"text","text":"nested"}]}},
		{"threadId":"other","message":{"role":"user","parts":[{"type":"text","text":"wrong thread"}]}},
		{"threadId":"atlas","createdAt":"2025-01-01T00:00:02Z","message":{"id":"a","role":"assistant","parts":[{"type":"reasoning","text":"private"},{"type":"text","text":"桥头"},{"type":"tool-call","text":"call"},{"type":"text","text":"左转"}]}},
		{"threadId":"atlas","message":{"role":"assistant","parts":[{"type":"reasoning","text":"only"}],"content":"not a fallback"}}
	]}`
	s := &service{Store: newStoreFixture(t)}
	load := func(format, raw string) M {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/import", nil)
		r.Header.Set("X-MemoDock-Format", format)
		result, err := s.api(nil, r, "POST /api/import", nil, []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		return obj(obj(result)["summary"])
	}
	if got := load("auto", "\ufeff"+thread); got["detectedFormat"] != "alma" || got["imported"] != 1 {
		t.Fatal(got)
	}
	id := StableID("custom", "alma:atlas")
	c, err := s.Conversation(id)
	if err != nil || c["title"] != "Prompted Atlas" || c["model"] != "demo" || strings.Join(texts(c["tags"]), ",") != "Alma" ||
		c["createdAt"] != "2025-01-01T00:00:00.000Z" || c["updatedAt"] != "2025-01-01T00:01:00.000Z" {
		t.Fatal(err, c)
	}
	msgs := maps(c["messages"])
	if len(msgs) != 2 || msgs[0]["role"] != "user" || msgs[0]["externalId"] != "u" || msgs[0]["content"] != "路线？" ||
		msgs[1]["role"] != "assistant" || msgs[1]["externalId"] != "a" || msgs[1]["content"] != "桥头\n左转" || msgs[1]["thinking"] != "" ||
		msgs[0]["createdAt"] != "2025-01-01T00:00:01.000Z" || msgs[1]["createdAt"] != "2025-01-01T00:00:02.000Z" {
		t.Fatal(msgs)
	}
	if _, err := s.Update(id, M{"tags": []string{"Atlas"}}); err != nil {
		t.Fatal(err)
	}
	batch := "[" + strings.ReplaceAll(thread, "atlas", "map") + "," + thread + "]"
	if got := load("alma", batch); got["updated"] != 1 || got["imported"] != 1 || len(texts(got["errors"])) != 0 {
		t.Fatal(got)
	}
	if got := load("auto", batch); got["detectedFormat"] != "alma" || got["updated"] != 2 || got["imported"] != 0 {
		t.Fatal(got)
	}
	after, err := s.Conversation(id)
	if err != nil || strings.Join(texts(after["tags"]), ",") != "Atlas,Alma" || after["messageCount"] != 2 || maps(after["messages"])[1]["id"] != msgs[1]["id"] {
		t.Fatal(err, after)
	}
	const generic = `[{"id":"atlas","messages":[{"role":"user","content":"generic","parts":[{"type":"text","text":"generic"}]}]}]`
	if got := load("alma", generic); got["imported"] != 0 || got["updated"] != 0 || len(texts(got["errors"])) == 0 {
		t.Fatal("手选 Alma 不应导入普通消息", got)
	}
	if got := load("auto", generic); got["detectedFormat"] != "generic" || got["imported"] != 1 {
		t.Fatal(got)
	}
	if got := load("auto", thread+"{}"); got["updated"] != 0 || len(texts(got["errors"])) == 0 {
		t.Fatal("损坏尾部不应写入", got)
	}
}

func TestImportAlmaBackup(t *testing.T) {
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	add := func(name, body string) {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, body); err != nil {
			t.Fatal(err)
		}
	}
	add("settings.json", `not a chat`)
	add("manifest.json", `{"version":1,"includedData":["threads"]}`)
	add("threads.json", `[`+strings.Repeat(`{"messages":[]},`, 5)+`{"id":"trip","messages":[
		{"_dbId":"db1","_createdAt":"2025-01-01T00:00:01Z","id":"inner","role":"user","content":"go"},
		{"_dbId":"db2","_createdAt":"2025-01-01T00:00:02Z","role":"assistant","parts":[{"type":"text","text":"ok"},{"type":"tool-result","text":"hidden"}]}
	]}]`)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	s := &service{Store: newStoreFixture(t)}
	name := filepath.Join(t.TempDir(), "data.zip")
	if err := os.WriteFile(name, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.importLocalZip(t.Context(), name, "auto")
	if err != nil || got["detectedFormat"] != "alma" || got["imported"] != 1 {
		t.Fatal(err, got)
	}
	c, err := s.Conversation(StableID("custom", "alma:trip"))
	msgs := maps(c["messages"])
	if err != nil || len(msgs) != 2 || msgs[0]["externalId"] != "db1" || msgs[0]["createdAt"] != "2025-01-01T00:00:01.000Z" || msgs[1]["content"] != "ok" {
		t.Fatal(err, c)
	}
}
