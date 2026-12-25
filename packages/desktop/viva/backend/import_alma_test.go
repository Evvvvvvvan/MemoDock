package backend

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const almaQuestion = `{"_dbId":"q","_createdAt":1,"threadId":"atlas","role":"user","content":"方向？"}`
const almaAnswer = `{"_dbId":"a","_createdAt":2,"role":"assistant","parts":[],"content":"向左"}`
const almaThread = `{"id":"atlas","title":"源标题","messages":[` + almaQuestion + `,` + almaAnswer + `]}`
const almaGeneric = `{"id":"alma:atlas","title":"普通","importOrigin":"alma","tags":["Alma"],"messages":[{"role":"user","content":"普通正文"}]}`
const almaBackup = `{"conversations":[{"platform":"custom","externalId":"alma:atlas","importOrigin":"alma","messages":[{"role":"system","content":"备份系统消息"}]}]}`

func TestAlmaManualRoute(t *testing.T) {
	threads := "[" + almaThread + "]"
	for _, tc := range []struct {
		name    string
		data    []byte
		problem string
	}{
		{"mixed", almaZip(t, "backup.json", almaBackup, "__MACOSX/threads.json", "ignored", "export/threads.json", threads), ""},
		{"missing", almaZip(t, "backup.json", almaBackup, "not-threads.json", threads), "threads.json"},
		{"ambiguous", almaZip(t, "a/threads.json", threads, "b/threads.json", threads), "threads.json"},
		{"duplicate", almaZip(t, "threads.json", threads, "threads.json", threads), "threads.json"},
		{"wrong-root", almaZip(t, "threads.json", almaBackup), "MemoDock"},
		{"json", []byte(almaBackup), "MemoDock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &service{Store: newStoreFixture(t)}
			var got M
			if tc.name == "json" {
				r := httptest.NewRequest("POST", "/api/import", nil)
				r.Header.Set("X-MemoDock-Format", "alma")
				result, err := s.api(nil, r, "POST /api/import", nil, tc.data)
				if err != nil {
					t.Fatal(err)
				}
				got = obj(obj(result)["summary"])
			} else {
				name := filepath.Join(t.TempDir(), "data.zip")
				if err := os.WriteFile(name, tc.data, 0600); err != nil {
					t.Fatal(err)
				}
				result, err := s.invoke(t.Context(), "importLocalZip", []any{name, "alma"}, nil)
				if err != nil {
					t.Fatal(err)
				}
				got = obj(result)
			}
			rows, err := s.Query(`SELECT c.platform,c.external_id,c.import_origin,c.title,m.role,m.content FROM conversations c
				LEFT JOIN messages m ON m.conversation_id=c.id ORDER BY m.seq`)
			if err != nil || got["detectedFormat"] != "alma" {
				t.Fatal(err, got)
			}
			if tc.problem != "" {
				if len(rows) != 0 || got["imported"] != 0 || got["updated"] != 0 || !strings.Contains(strings.Join(texts(got["errors"]), " "), tc.problem) {
					t.Fatal(got, rows)
				}
			} else if got["imported"] != 1 || len(texts(got["errors"])) != 0 || len(rows) != 2 || rows[0]["import_origin"] != "alma" ||
				rows[0]["platform"] != "custom" || rows[0]["external_id"] != "alma:atlas" || rows[0]["title"] != "源标题" ||
				rows[0]["role"] != "user" || rows[0]["content"] != "方向？" || rows[1]["role"] != "assistant" || rows[1]["content"] != "向左" {
				t.Fatal(got, rows)
			}
		})
	}
}

func TestAlmaReimportHistory(t *testing.T) {
	s := newStoreFixture(t)
	id := StableID("custom", "alma:atlas")
	const wrapped = `{"id":"atlas","title":"原始","messages":[
		{"id":"q","threadId":"atlas","message":{"role":"user","parts":[{"type":"text","text":"方向？"}]}},
		{"id":"a","threadId":"atlas","message":{"role":"assistant","parts":[{"type":"text","text":"向左"}]}}]}`
	if got, err := s.Import("thread.json", "auto", []byte(wrapped)); err != nil || got["imported"] != 1 {
		t.Fatal(err, got)
	}
	if _, err := s.Update(id, M{"title": "手动标题", "starred": true, "tags": []string{"保留"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Import("threads.json", "alma", []byte("["+almaThread+"]")); err != nil || got["updated"] != 1 || len(texts(got["errors"])) != 0 {
		t.Fatal(err, got)
	}
	before, err := s.Conversation(id)
	msgs := maps(before["messages"])
	if err != nil || before["title"] != "手动标题" || before["importOrigin"] != "alma" || before["starred"] != true ||
		strings.Join(texts(before["tags"]), ",") != "保留,Alma" || len(msgs) != 2 || msgs[0]["content"] != "方向？" || msgs[1]["content"] != "向左" {
		t.Fatal(err, before)
	}
	for _, replacement := range []string{
		"", strings.Replace(almaAnswer, `"a"`, `"other"`, 1), strings.Replace(almaAnswer, "向左", "向", 1),
		strings.Replace(almaAnswer, `[]`, `[{"type":"reasoning","text":"隐含"}]`, 1),
		strings.Replace(almaAnswer, `[]`, `[{"type":"tool-call"}]`, 1),
		strings.Replace(almaAnswer, `"role"`, `"threadId":"foreign","role"`, 1),
	} {
		if replacement != "" {
			replacement = "," + replacement
		}
		raw := strings.Replace(almaThread, ","+almaAnswer, replacement, 1)
		got, err := s.Import("thread.json", "auto", []byte(raw))
		if err != nil || got["skipped"] != 1 || got["updated"] != 0 || len(texts(got["errors"])) == 0 {
			t.Fatal(err, got, raw)
		}
		if after, err := s.Conversation(id); err != nil || !reflect.DeepEqual(after, before) {
			t.Fatal("不完整的重导改写了历史", err, after)
		}
	}
	if got, err := s.Import("empty.json", "alma", []byte(`{"id":"atlas","messages":[]}`)); err != nil || got["skipped"] != 1 || len(texts(got["errors"])) == 0 {
		t.Fatal(err, got)
	}
	if after, err := s.Conversation(id); err != nil || !reflect.DeepEqual(after, before) {
		t.Fatal("空线程改变了已归档内容", err, after)
	}
	grown := strings.Replace(almaThread, "向左", "向左转", 1)
	if got, err := s.Import("thread.json", "alma", []byte(grown)); err != nil || got["updated"] != 1 {
		t.Fatal(err, got)
	}
	if c, err := s.Conversation(id); err != nil || c["title"] != "手动标题" || maps(c["messages"])[1]["content"] != "向左转" {
		t.Fatal(err, c)
	}
}

func TestAlmaMixedAndForeignRows(t *testing.T) {
	foreign := strings.Replace(almaQuestion, `"atlas"`, `"other"`, 1)
	mixed := `[{"id":"plain","messages":[{"role":"user","content":"普通"}]},` +
		`{"id":"atlas","messages":[` + foreign + `,` + almaQuestion + `,
		{"threadId":"atlas","message":{"threadId":"other","role":"assistant","parts":[{"type":"text","text":"其他线程"}]}},
		{"_dbId":"t","_createdAt":2,"role":"assistant","parts":[{"type":"tool-result"}],"content":"工具结果"},
		{"_dbId":"r","_createdAt":3,"role":"assistant","parts":[{"type":"reasoning"}],"content":"推理内容"}]}]`
	for _, format := range []string{"auto", "alma"} {
		s := newStoreFixture(t)
		for _, raw := range []string{`[{"id":"atlas","messages":[` + foreign + `]}]`, mixed} {
			got, err := s.Import("threads.json", format, []byte(raw))
			if err != nil || got["detectedFormat"] != "alma" || got["skipped"] != 1 || len(texts(got["errors"])) == 0 {
				t.Fatal(err, got)
			}
		}
		list, err := s.Search(M{})
		items := maps(list["items"])
		if err != nil || len(items) != 1 || items[0]["importOrigin"] != "alma" || items[0]["externalId"] != "alma:atlas" {
			t.Fatal(err, list)
		}
		rows, err := s.Query("SELECT content,thinking FROM messages")
		if err != nil || len(rows) != 1 || rows[0]["content"] != "方向？" || rows[0]["thinking"] != "" {
			t.Fatal(err, rows)
		}
	}
}

func TestAlmaOriginConflict(t *testing.T) {
	id := StableID("custom", "alma:atlas")
	ordinary := "[" + almaGeneric + "]"
	for _, tc := range []struct{ first, next, origin, title, body string }{
		{ordinary, almaThread, "custom", "普通", "普通正文"},
		{almaThread, ordinary, "alma", "源标题", "方向？"},
		{almaThread, almaBackup, "alma", "源标题", "方向？"},
		{almaBackup, almaThread, "", "导入对话", "备份系统消息"},
	} {
		s := newStoreFixture(t)
		if got, err := s.Import("in.json", "auto", []byte(tc.first)); err != nil || got["imported"] != 1 {
			t.Fatal(err, got)
		}
		before, err := s.Conversation(id)
		if err != nil || before["importOrigin"] != tc.origin || before["title"] != tc.title || maps(before["messages"])[0]["content"] != tc.body {
			t.Fatal(err, before)
		}
		got, err := s.Import("in.json", "auto", []byte(tc.next))
		if err != nil || got["updated"] != 0 || got["imported"] != 0 || got["skipped"] != 1 || !strings.Contains(strings.Join(texts(got["errors"]), " "), "来源冲突") {
			t.Fatal(err, got)
		}
		for _, key := range []string{"externalId", "previousExternalId"} {
			input := M{"platform": "custom", "externalId": "moved", "sourceKind": "import", "importOrigin": "alma", "forceReplace": true}
			input[key] = "alma:atlas"
			if _, err := s.Upsert(input); err == nil {
				t.Fatal("伪造来源绕过冲突检查", key)
			}
		}
		if after, err := s.Conversation(id); err != nil || !reflect.DeepEqual(after, before) {
			t.Fatal(err, after)
		}
	}
}

func TestAlmaPrefixCustomUpdate(t *testing.T) {
	s := newStoreFixture(t)
	first := "[" + almaGeneric + "]"
	second := strings.Replace(first, `}]}`, `},{"role":"assistant","content":"普通回复"}]}`, 1)
	if got, err := s.Import("custom.json", "auto", []byte(first)); err != nil || got["imported"] != 1 {
		t.Fatal(err, got)
	}
	got, err := s.Import("custom.json", "auto", []byte(second))
	if err != nil || got["updated"] != 1 || got["imported"] != 0 || got["skipped"] != 0 || len(texts(got["errors"])) != 0 {
		t.Fatal(err, got)
	}
	for _, format := range []string{"auto", "alma-link"} {
		if got, err := s.Import("original.json", format, []byte(almaThread)); err != nil || got["skipped"] != 1 || got["updated"] != 0 {
			t.Fatal(err, got)
		}
	}
	rows, err := s.Query(`SELECT c.external_id,c.import_origin,m.role,m.content FROM conversations c
		JOIN messages m ON m.conversation_id=c.id ORDER BY m.seq`)
	if err != nil || len(rows) != 2 || rows[0]["external_id"] != "alma:atlas" || rows[0]["import_origin"] != "custom" ||
		rows[0]["role"] != "user" || rows[0]["content"] != "普通正文" || rows[1]["role"] != "assistant" || rows[1]["content"] != "普通回复" {
		t.Fatal(err, rows)
	}
}

func TestAlmaMixedClaudeOrder(t *testing.T) {
	const claude = `{"uuid":"c","name":"行程安排","chat_messages":[{"sender":"human","text":"不应导入的正文"}]}`
	for _, tc := range []struct {
		raw, label string
		skipped    int
	}{
		{"[" + claude + "," + almaThread + "]", "#1 Claude", 1},
		{"[" + almaThread + "," + claude + "]", "#2 Claude", 1},
		{"[" + claude + ",null,{},{},{}," + almaThread + "]", "#1 Claude", 5},
	} {
		s := newStoreFixture(t)
		got, err := s.Import("both.json", "auto", []byte(tc.raw))
		warning := strings.Join(texts(got["errors"]), " ")
		if err != nil || got["detectedFormat"] != "alma" || got["imported"] != 1 || got["updated"] != 0 || got["skipped"] != tc.skipped ||
			!strings.Contains(warning, tc.label) || !strings.Contains(warning, "行程安排") || strings.Contains(warning, "不应导入的正文") {
			t.Fatal(err, got)
		}
		rows, err := s.Query(`SELECT c.import_origin,m.content FROM conversations c LEFT JOIN messages m ON m.conversation_id=c.id ORDER BY m.seq`)
		if err != nil || len(rows) != 2 || rows[0]["import_origin"] != "alma" || rows[0]["content"] != "方向？" || rows[1]["content"] != "向左" {
			t.Fatal(err, rows)
		}
	}
}

func TestAlmaLinkMigratedZIP(t *testing.T) {
	source, dest := newStoreFixture(t), newStoreFixture(t)
	id := StableID("custom", "alma:atlas")
	if got, err := source.Import("original.json", "auto", []byte(almaThread)); err != nil || got["imported"] != 1 {
		t.Fatal(err, got)
	}
	if _, err := source.Update(id, M{"title": "本地标题", "tags": []string{"路线"}, "starred": true}); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := source.ExportZIP(t.Context(), []string{id}, &archive); err != nil {
		t.Fatal(err)
	}
	if got, err := dest.Import("move.zip", "auto", archive.Bytes()); err != nil || got["imported"] != 1 || got["skipped"] != 0 {
		t.Fatal(err, got)
	}
	before, err := dest.Conversation(id)
	if err != nil || before["importOrigin"] != "alma-pending" || len(maps(before["messages"])) != 2 {
		t.Fatal(err, before)
	}
	const more = `{"_dbId":"q2","_createdAt":3,"role":"user","content":"然后呢？"}`
	third := strings.Replace(almaThread, almaAnswer, almaAnswer+","+more, 1)
	for _, tc := range []struct{ format, raw string }{
		{"auto", third}, {"alma-link", strings.Replace(third, "向左", "向左转", 1)},
		{"alma-link", strings.Replace(third, `"a"`, `"another"`, 1)},
		{"alma-link", strings.Replace(third, `"assistant"`, `"user"`, 1)},
		{"alma-link", strings.Replace(third, almaAnswer+","+more, more+","+almaAnswer, 1)},
		{"alma-link", strings.ReplaceAll(third, "atlas", "unrelated")},
	} {
		got, err := dest.Import("original.json", tc.format, []byte(tc.raw))
		if err != nil || got["imported"] != 0 || got["updated"] != 0 || got["skipped"] != 1 || len(texts(got["errors"])) == 0 ||
			tc.format == "auto" && !strings.Contains(strings.Join(texts(got["errors"]), " "), "Alma 关联") {
			t.Fatal(err, got)
		}
	}
	forged := almaZip(t, "backup.json", almaBackup)
	if got, err := dest.Import("forged.zip", "auto", forged); err != nil || got["skipped"] != 1 || got["updated"] != 0 {
		t.Fatal(err, got)
	}
	if after, err := dest.Conversation(id); err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("未经确认或不匹配的历史改变了归档", err, after)
	}
	r := httptest.NewRequest("POST", "/api/import", nil)
	r.Header.Set("X-MemoDock-Format", "alma-link")
	result, err := (&service{Store: dest}).api(nil, r, "POST /api/import", nil, []byte(third))
	got := obj(obj(result)["summary"])
	if err != nil || got["detectedFormat"] != "alma" || got["updated"] != 1 || got["skipped"] != 0 || got["imported"] != 0 {
		t.Fatal(err, got)
	}
	linked, err := dest.Conversation(id)
	msgs := maps(linked["messages"])
	if err != nil || linked["importOrigin"] != "alma" || linked["title"] != "本地标题" || linked["starred"] != true ||
		strings.Join(texts(linked["tags"]), ",") != "路线" || len(msgs) != 3 || msgs[0]["content"] != "方向？" || msgs[1]["content"] != "向左" || msgs[2]["content"] != "然后呢？" {
		t.Fatal(err, linked)
	}
	if got, err := dest.Import("forged.zip", "auto", forged); err != nil || got["skipped"] != 1 || got["updated"] != 0 {
		t.Fatal(err, got)
	}
	fourth := strings.Replace(third, more, more+`,{"_dbId":"a2","_createdAt":4,"role":"assistant","content":"直行"}`, 1)
	if got, err := dest.Import("original.json", "auto", []byte(fourth)); err != nil || got["updated"] != 1 || got["skipped"] != 0 {
		t.Fatal(err, got)
	}
	rows, err := dest.Query(`SELECT c.import_origin,c.title,m.content FROM conversations c JOIN messages m ON m.conversation_id=c.id ORDER BY m.seq`)
	if err != nil || len(rows) != 4 || rows[0]["import_origin"] != "alma" || rows[0]["title"] != "本地标题" || rows[3]["content"] != "直行" {
		t.Fatal(err, rows)
	}
}

func TestAlmaLegacyOrigin(t *testing.T) {
	s := newStoreFixture(t)
	id := StableID("custom", "alma:atlas")
	input := M{"platform": "custom", "externalId": "alma:atlas", "title": "旧标题", "tags": []string{"Alma"}, "importOrigin": "alma",
		"messages": []M{collectMessage("q", "user", "旧正文", "", "")}}
	if _, err := s.Upsert(input); err != nil {
		t.Fatal(err)
	}
	if row, err := s.One("SELECT import_origin FROM conversations"); err != nil || row["import_origin"] != "" {
		t.Fatal("直接写入不应信任来源字符串", err, row)
	}
	if err := s.Exec("ALTER TABLE conversations DROP COLUMN import_origin"); err != nil {
		t.Fatal(err)
	}
	backup, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenStore(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		col, err := s.One(`SELECT type,"notnull",dflt_value FROM pragma_table_info('conversations') WHERE name='import_origin'`)
		if err != nil || col["type"] != "TEXT" || !truth(col["notnull"]) || col["dflt_value"] != "''" {
			t.Fatal(err, col)
		}
		for _, data := range []string{almaThread, "[" + almaGeneric + "]"} {
			got, err := s.Import("in.json", "auto", []byte(data))
			if err != nil || got["skipped"] != 1 || got["updated"] != 0 || len(texts(got["errors"])) == 0 {
				t.Fatal(err, got)
			}
		}
		c, err := s.Conversation(id)
		if err != nil || c["importOrigin"] != "" || c["title"] != "旧标题" || maps(c["messages"])[0]["content"] != "旧正文" {
			t.Fatal(err, c)
		}
	}
	check()
	if _, err := s.Restore(filepath.Base(str(backup["path"]))); err != nil {
		t.Fatal(err)
	}
	check()
}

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

func almaZip(t *testing.T, entries ...string) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for i := 0; i < len(entries); i += 2 {
		f, err := w.Create(entries[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, entries[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestImportAlmaBackup(t *testing.T) {
	data := almaZip(t, "settings.json", `not a chat`, "export/manifest.json", `{"version":1,"includedData":["threads"]}`,
		"export/threads.json", `[`+strings.Repeat(`{"messages":[]},`, 5)+`{"id":"trip","messages":[
		{"_dbId":"db1","_createdAt":"2025-01-01T00:00:01Z","id":"inner","role":"user","content":"go"},
		{"_dbId":"db2","_createdAt":"2025-01-01T00:00:02Z","role":"assistant","parts":[{"type":"text","text":"ok"},{"type":"tool-result","text":"hidden"}]}
	]}]`)
	s := &service{Store: newStoreFixture(t)}
	name := filepath.Join(t.TempDir(), "data.zip")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.importLocalZip(t.Context(), name, "auto")
	if err != nil || got["detectedFormat"] != "alma" || got["imported"] != 1 || got["skipped"] != 5 {
		t.Fatal(err, got)
	}
	c, err := s.Conversation(StableID("custom", "alma:trip"))
	msgs := maps(c["messages"])
	if err != nil || len(msgs) != 2 || msgs[0]["externalId"] != "db1" || msgs[0]["createdAt"] != "2025-01-01T00:00:01.000Z" || msgs[1]["content"] != "ok" {
		t.Fatal(err, c)
	}
}
