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
