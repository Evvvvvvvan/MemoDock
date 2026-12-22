package backend

import (
	"path/filepath"
	"testing"

	"memodock/desktop/backend/internal/zstd"
)

func TestAdditionalLocalSessions(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	write := func(path, data string, compressed bool) {
		body := []byte(data)
		if compressed {
			body = zstd.AppendRawFrame(nil, body)
		}
		writeCollectFixture(t, filepath.Join(home, path), body, 100)
	}
	check := func(agent, id string, count int) {
		t.Helper()
		c, err := s.Conversation(StableID(agent, id))
		if err != nil || c["messageCount"] != count {
			t.Fatalf("%s/%s: got %v messages, error %v", agent, id, c["messageCount"], err)
		}
		if maps(c["messages"])[0]["content"] != "hello" {
			t.Fatalf("%s/%s: wrong first message", agent, id)
		}
	}
	syncTwice := func(agent string, count int) {
		t.Helper()
		for _, want := range []int{count, 0} {
			result, err := s.Sync(agent, s.Config())
			if err != nil || integer(result["totalSynced"]) != want {
				t.Fatalf("%s: expected %d, got %v (%v)", agent, want, result, err)
			}
		}
	}
	for _, agent := range []string{"pi", "omp"} {
		data := `{"type":"session","id":"same","cwd":"/project"}
{"type":"message","id":"u","message":{"role":"user","content":"hello"}}
{"type":"message","id":"t","message":{"role":"toolResult","content":"ignored"}}
{"type":"message","id":"a","message":{"role":"assistant","content":[{"type":"text","text":"world"},{"type":"thinking","thinking":"note"}]}}`
		if agent == "omp" {
			data = "{\"type\":\"title\",\"title\":\"Example\"}\n" + data
		}
		write("."+agent+"/agent/sessions/project/session.jsonl", data, false)
		syncTwice(agent, 1)
		check(agent, "same", 2)
	}
	for _, root := range []string{"antigravity", "antigravity-cli", "antigravity-ide"} {
		write(".gemini/"+root+"/brain/"+root+"/.system_generated/logs/transcript.jsonl", `{"type":"USER_INPUT","source":"USER_EXPLICIT","content":"hello","step_index":1}`, false)
	}
	syncTwice("antigravity", 3)
	check("antigravity", "antigravity-cli", 1)
	check("antigravity", "antigravity-ide", 1)
	for _, item := range []struct{ path, id string }{{"sessions/a.jsonl.zst", "active"}, {"archived_sessions/b.jsonl.zst", "compressed"}, {"archived_sessions/c.jsonl", "plain"}} {
		write(".codex/"+item.path, `{"type":"session_meta","payload":{"id":"`+item.id+`"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}`, item.id != "plain")
	}
	syncTwice("codex", 3)
	for _, id := range []string{"active", "compressed", "plain"} {
		check("codex", id, 1)
	}
}

func TestCodexVolumeChain(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	store := newStoreFixture(t)
	sid, second, third := importUUID(), importUUID(), importUUID()
	path := func(root, stamp, suffix string) string {
		return filepath.Join(home, ".codex", root, "rollout-2026-12-21T00-00-"+stamp+"-"+sid+suffix+".jsonl")
	}
	head := func(provider string, n int, prev string, size int) string {
		meta := M{"session_id": sid, "cwd": home, "model_provider": provider}
		if prev != "" {
			meta["history_base"] = M{"thread_id": prev, "end_byte_offset": size, "end_ordinal_exclusive": n}
		}
		return jsonText(M{"type": "session_meta", "ordinal": n, "payload": meta}) + "\n"
	}
	msg := func(n int, text string) string {
		return jsonText(M{"type": "response_item", "ordinal": n, "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": text}}}}) + "\n"
	}
	settings := jsonText(M{"type": "event_msg", "ordinal": 2, "payload": M{"type": "thread_settings_applied"}}) + "\n"
	first := head("local-provider", 0, "", 0) + msg(1, "one") + settings
	offset := len(head("local", 0, "", 0) + msg(1, "one") + settings)
	middle := head("local", 3, sid, offset) + msg(4, "two")
	last := head("local", 5, second, len(middle)) + msg(6, "three")
	root := path("sessions", "00", "") + ".zst"
	part := path("archived_sessions", "01", "_"+second) + ".zst"
	leaf := path("sessions", "02", "_"+third)
	writeCollectFixture(t, root, zstd.AppendRawFrame(nil, []byte(first+msg(3, "rolled back"))), 100)
	writeCollectFixture(t, part, zstd.AppendRawFrame(nil, []byte(middle+msg(5, "discarded"))), 101)
	writeCollectFixture(t, leaf, []byte(last), 102)
	verify := func(n, updates int, gap bool) {
		t.Helper()
		report, err := store.Sync("codex", store.Config())
		if err != nil || report["totalSynced"] != updates {
			t.Fatal("分卷计数异常", report, err)
		}
		for _, result := range maps(report["results"]) {
			if result["agent"] == "codex" && (len(result["errors"].([]string)) != 0) != gap {
				t.Fatal("未准确报告日志缺口", result)
			}
		}
		c, err := store.Conversation(StableID("codex", sid))
		if err != nil || c["messageCount"] != n {
			t.Fatal("分卷未完整保存", err)
		}
		for i, m := range maps(c["messages"]) {
			if m["content"] != []string{"one", "two", "three", "four"}[i] {
				t.Fatal("分卷边界或顺序错误", i)
			}
		}
	}
	verify(3, 1, false)
	verify(3, 0, false)
	writeCollectFixture(t, leaf, []byte(last+msg(7, "four")), 103)
	verify(4, 1, false)
	writeCollectFixture(t, part, zstd.AppendRawFrame(nil, []byte(head("local", 3, sid, offset-1)+msg(4, "two"))), 104)
	verify(4, 0, true)
	writeCollectFixture(t, part, zstd.AppendRawFrame(nil, []byte(middle)), 105)
	writeCollectFixture(t, leaf, []byte(head("local", 5, third, len(middle))+msg(6, "cycle")), 106)
	verify(4, 0, true)
	writeCollectFixture(t, leaf, []byte(last+msg(7, "four")), 107)
	verify(4, 1, false)
	// 末卷首条消息没变也不能跳过失效的前卷偏移。
	writeCollectFixture(t, leaf, []byte(head("local", 5, second, len(middle)-1)+msg(6, "three")+msg(7, "four")+msg(8, "invalid")), 108)
	verify(4, 0, true)
	writeCollectFixture(t, leaf, []byte(last+msg(7, "four")), 109)
	verify(4, 1, false)
	// 同号、无引用关系的两段真实对话需要各自可查。
	unrelated := importUUID()
	writeCollectFixture(t, path("sessions", "03", "_"+unrelated), []byte(head("local", 0, "", 0)+msg(1, "independent")), 110)
	verify(4, 1, false)
	other, err := store.Conversation(StableID("codex", sid+"/thread/"+unrelated))
	if err != nil || other["title"] != "independent" {
		t.Fatal("无父卷的线程被覆盖", err)
	}
}
