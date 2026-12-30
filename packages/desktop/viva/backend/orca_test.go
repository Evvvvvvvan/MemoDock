package backend

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOrcaSourceFolders(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	root := filepath.Join(home, "Orca")
	project := filepath.Join(home, "Atlas")
	paths := []string{
		filepath.Join(root, "antigravity-chat", "antigravity-acp", "brain"),
		filepath.Join(root, "antigravity-agy-chat", "antigravity-acp", "brain"),
		filepath.Join(root, "agy-sessions", strings.Repeat("a", 32), "brain"),
		filepath.Join(root, ".gemini", "sessions", strings.Repeat("9", 32), "brain"),
	}
	for i, brain := range paths {
		id := []string{"acp", "managed", "isolated", "fallback"}[i]
		raw := jsonText(M{"type": "SYSTEM_MESSAGE", "source": "SYSTEM_SDK", "workspacePaths": []string{project}}) + "\n" +
			jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "Atlas " + id}) + "\n" +
			jsonText(M{"type": "PLANNER_RESPONSE", "source": "MODEL", "content": "map"}) + "\n"
		writeCollectFixture(t, filepath.Join(brain, id, ".system_generated", "logs", "transcript.jsonl"), []byte(raw), 20)
	}
	codex := filepath.Join(root, "codex-accounts", "sample", "home")
	raw := jsonText(M{"type": "session_meta", "payload": M{"id": "atlas", "cwd": project}}) + "\n" +
		jsonText(M{"type": "response_item", "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": "Atlas rollout"}}}}) + "\n"
	writeCollectFixture(t, filepath.Join(codex, "archived_sessions", "atlas.jsonl"), []byte(raw), 21)
	writeCollectFixture(t, filepath.Join(root, "other", "unrelated.jsonl"), []byte(raw), 21)
	s := newStoreFixture(t)
	cfg := M{"extraSourceDirs": M{"antigravity": []string{root}, "codex": []string{root}}}
	for _, agent := range []string{"antigravity", "codex"} {
		if out, err := s.Sync(agent, M{}); err != nil || out["totalSynced"] != 0 {
			t.Fatal("未授权的目录不应被采集", agent, out, err)
		}
	}
	if _, err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	detected, err := s.Detect()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range detected {
		if row["agent"] == "antigravity" && (row["rootPath"] != root || !slices.Equal(texts(row["rootPaths"]), []string{root})) {
			t.Fatal("额外来源只展示授权目录", row["rootPaths"])
		}
	}
	roots, err := collectRootsFor(cfg, s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, brain := range paths {
		if !slices.Contains(roots["antigravity"], brain) || !orcaBrain(brain) {
			t.Fatal("缺少授权的只读来源", brain)
		}
	}
	if targets := sessionCandidateRoots("antigravity", paths, ""); len(targets) != 0 {
		t.Fatal("Orca不能成为直写目标", targets)
	}
	for agent, count := range map[string]int{"antigravity": len(paths), "codex": 1} {
		out, err := s.Sync(agent, cfg)
		if err != nil || out["totalSynced"] != count {
			t.Fatal(agent, out, err)
		}
		got, err := s.queryConversations(M{"workspaceCwd": project, "platform": agent, "window": 10}, true)
		if err != nil || len(texts(got["ids"])) != count {
			t.Fatal("原项目归属错误", agent, got, err)
		}
	}
	if row, err := s.Conversation(StableID("codex", "atlas")); err != nil || row["sourceArchive"] != "archived" {
		t.Fatal("独立账号的归档标识不正确", err)
	}
}

func TestOrcaJournal(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	dir, project := filepath.Join(home, "Orca"), filepath.Join(home, "Atlas")
	path := filepath.Join(dir, orcaJournal)
	db := sessionFixtureDB(t, path,
		"CREATE TABLE agent_session_records(session_id TEXT PRIMARY KEY,record_json TEXT,adopted_native_id TEXT)",
		"CREATE TABLE agent_session_store_meta(key TEXT PRIMARY KEY,value TEXT)",
		"CREATE TABLE journal_chat_state(session_id TEXT PRIMARY KEY,epoch TEXT,last_activity_at INTEGER)",
		"CREATE TABLE journal_items(session_id TEXT,epoch TEXT,item_id TEXT,sequence INTEGER,sequence_index INTEGER,ordinal INTEGER,hidden INTEGER,root INTEGER,kind TEXT,message_role TEXT,context_clear INTEGER,payload_json TEXT)",
		"CREATE TABLE journal_text_tail(session_id TEXT,epoch TEXT,item_id TEXT,seq INTEGER,text TEXT)",
		"INSERT INTO agent_session_store_meta VALUES('journal.forgotten-chat:forgotten','1')")
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"codex", "antigravity", "forgotten", "other"} {
		provider := id
		if id == "forgotten" {
			provider = "codex"
		}
		meta := M{"provider": provider, "conversationName": "Map " + id, "launchDirectory": project, "options": M{"model": "sample"}, "createdAt": 1700000000000}
		exec("INSERT INTO agent_session_records VALUES(?,?,?)", id, jsonText(meta), "native-"+id)
		exec("INSERT INTO journal_chat_state VALUES(?,'current',1700000005000)", id)
		for i, role := range []string{"user", "user", "user", "user", "user", "user", "assistant", "reasoning"} {
			key := collectID(i)
			text := []string{"cleared", "clear", "old", "hidden", "subagent", "Where?", "Over", "not visible"}[i]
			epoch := "current"
			if i == 2 {
				epoch = "earlier"
			}
			body := M{"kind": "message", "role": role, "blocks": []M{{"type": "text", "text": text}, {"type": "tool", "text": "not visible"}}}
			item := M{"itemId": key, "revision": 1, "observedAt": 1700000000000 + i, "body": body}
			exec("INSERT INTO journal_items VALUES(?,?,?,?,0,0,?,?,'message',?,?,?)", id, epoch, key, i, i == 3, i != 4, role, i == 1, jsonText(item))
		}
		exec("INSERT INTO journal_text_tail VALUES(?,'current','6',1,'stale'),(?,'current','6',2,' here')", id, id)
	}
	s := newStoreFixture(t)
	cfg := M{"extraSourceDirs": M{"antigravity": []string{dir}, "codex": []string{dir}}}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for index, agent := range []string{"antigravity", "codex"} {
		out, err := s.Sync(agent, cfg)
		if err != nil || out["totalSynced"] != 1 {
			t.Fatal(agent, out, err)
		}
		id := StableID(agent, "native-"+agent)
		detail, err := s.Conversation(id)
		turns := maps(detail["messages"])
		if err != nil || len(turns) != 2 || turns[0]["content"] != "Where?" || turns[1]["content"] != "Over here" ||
			detail["workspaceCwd"] != project || detail["model"] != "sample" || detail["title"] != "Map "+agent {
			t.Fatal("可见消息、项目或续写尾部不匹配", detail, err)
		}
		count, err := s.One("SELECT COUNT(*) AS n FROM conversations")
		if err != nil || integer(count["n"]) != index+1 {
			t.Fatal("收录了其他来源或已遗忘对话", count, err)
		}
		if out, err := s.Sync(agent, cfg); err != nil || out["totalSynced"] != 0 {
			t.Fatal("同一库的两个平台应独立跳过未变化记录", out, err)
		}
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("原始会话库发生变化", err)
	}
	if ok, err := s.Delete(StableID("codex", "native-codex")); err != nil || !ok {
		t.Fatal(err)
	}
	exec("INSERT INTO journal_text_tail VALUES('codex','current','6',3,'!')")
	if _, err := s.Sync("codex", cfg); err != nil {
		t.Fatal(err)
	}
	if row, err := s.Conversation(StableID("codex", "native-codex")); err != nil || row != nil {
		t.Fatal("同库变化不应恢复已在本机删除的会话", err)
	}
	if out, err := s.syncSources("codex", cfg, true); err != nil || out["totalSynced"] != 1 {
		t.Fatal("显式重扫应可补录", out, err)
	}
}

func TestOrcaChunkedHistory(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	root := filepath.Join(home, "Orca")
	project := filepath.Join(home, "Atlas")
	slot := filepath.Join(root, "agy-sessions", strings.Repeat("a", 32), "brain")
	logs := filepath.Join(slot, "chat-1", ".system_generated", "logs")
	parts := filepath.Join(logs, "chunks", "transcript_full")
	writeCollectFixture(t, filepath.Join(parts, "part_2.jsonl"), []byte(jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "A question", "step_index": 2})), 2000000000)
	writeCollectFixture(t, filepath.Join(parts, "part_10.jsonl"), []byte(jsonText(M{"type": "PLANNER_RESPONSE", "source": "MODEL", "content": "A complete answer", "step_index": 10})), 2000000001)
	writeCollectFixture(t, filepath.Join(logs, "chunks", "transcript", "part_2.jsonl"), []byte("ignored"), 2000000001)
	cfg := M{"extraSourceDirs": M{"antigravity": []string{root}}}
	s := newStoreFixture(t)
	report, err := s.Sync("antigravity", cfg)
	if err != nil || report["totalSynced"] != 1 {
		t.Fatal(report, err)
	}
	id := StableID("antigravity", "chat-1")
	path := filepath.Join(root, orcaJournal)
	db := sessionFixtureDB(t, path,
		"CREATE TABLE agent_session_records(session_id TEXT PRIMARY KEY,record_json TEXT,adopted_native_id TEXT)",
		"CREATE TABLE journal_chat_state(session_id TEXT PRIMARY KEY,epoch TEXT,last_activity_at INTEGER)",
		"CREATE TABLE journal_items(session_id TEXT,epoch TEXT,item_id TEXT,sequence INTEGER,sequence_index INTEGER,ordinal INTEGER,hidden INTEGER,root INTEGER,kind TEXT,message_role TEXT,context_clear INTEGER,payload_json TEXT)",
		"INSERT INTO journal_chat_state VALUES('one','current',1700000005000)")
	if err := db.Exec("INSERT INTO agent_session_records VALUES('one',?,'chat-1')", jsonText(M{"provider": "antigravity", "launchDirectory": project})); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO journal_items VALUES('one','current','a',1,0,0,0,1,'message','user',0,?)",
		jsonText(M{"itemId": "a", "body": M{"kind": "message", "role": "user", "blocks": []M{{"type": "text", "text": "A question"}}}})); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync("antigravity", cfg); err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(id)
	messages := maps(conv["messages"])
	if err != nil || len(messages) != 2 || messages[0]["role"] != "user" || messages[1]["content"] != "A complete answer" ||
		conv["workspaceCwd"] != project || filepath.Dir(str(conv["sourcePath"])) != parts {
		t.Fatal("分片顺序、目录补齐或原文保留失败", conv, err)
	}
	writeCollectFixture(t, filepath.Join(parts, "part_11.jsonl"), []byte(jsonText(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "Next question", "step_index": 11})), 2000000002)
	if _, err := s.Sync("antigravity", cfg); err != nil {
		t.Fatal(err)
	}
	conv, err = s.Conversation(id)
	if err != nil || len(maps(conv["messages"])) != 3 || conv["workspaceCwd"] != project {
		t.Fatal("新分片不能丢失项目或历史", conv, err)
	}
}
