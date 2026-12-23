package backend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodexImportTranscript(t *testing.T) {
	const secret = "unit-test-example"
	conv := M{"id": "ag", "messages": []M{
		{"role": "system", "content": "不带入系统约定"},
		{"role": "user", "content": "第一问", "attachments": []M{{"localPath": "/private/foo"}}},
		{"role": "assistant", "content": "答复一", "thinking": "不带入思考"},
		{"role": "assistant", "content": "答复二"},
		{"role": "user", "content": "password=" + secret},
		{"role": "user", "content": "末条", "createdAt": "2026-12-17T07:35:06Z"},
	}}
	source, err := codexTranscript(conv, false)
	lines, origin, n := source.lines, source.origin, source.masked
	if err != nil || n != 1 || len(lines) != 5 || !strings.HasSuffix(origin, "-5") {
		t.Fatal("导入范围、来源或遮盖不正确", err)
	}
	var buf bytes.Buffer
	parent := importUUID()
	if err = writeRollout(&buf, parent, origin, "/project", lines); err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	for _, hidden := range []string{secret, "/private/foo", "不带入", "turn/start", "function_call"} {
		if strings.Contains(raw, hidden) {
			t.Fatal("导入了范围以外的数据")
		}
	}
	var visible []M
	for _, row := range strings.Split(strings.TrimSpace(raw), "\n") {
		var e M
		if err := json.Unmarshal([]byte(row), &e); err != nil {
			t.Fatal(err)
		}
		p := obj(e["payload"])
		switch p["type"] {
		case "user_message":
			visible = append(visible, M{"type": "userMessage", "content": []M{{"type": "text", "text": p["message"]}}})
		case "agent_message":
			visible = append(visible, M{"type": "agentMessage", "text": p["message"]})
		}
	}
	thread := M{"turns": []M{{"items": visible}}}
	if !matchesHistory(thread, lines, false) || matchesHistory(thread, lines[:4], false) || !matchesHistory(thread, lines[:4], true) {
		t.Fatal("新会话要求全部相符，已有会话允许后续对话")
	}
	visible[1]["text"] = "已改变"
	if matchesHistory(thread, lines, true) {
		t.Fatal("不能打开已改变来源的记录")
	}
	// Codex 本机转换后，首行是新会话，第二行是继承的会话元数据。
	child := importUUID()
	meta := M{"id": child, "session_id": child, "originator": origin, "forked_from_id": parent, "cwd": "/project"}
	history := jsonText(M{"type": "session_meta", "payload": meta}) + "\n" + raw
	c := collectChat{agent: "codex"}
	c.codex([]byte(history))
	if c.id != child || len(c.messages) != 0 {
		t.Fatal("接力副本重复采集或归属错误")
	}
	history += jsonText(M{"type": "response_item", "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": "新问题"}}}})
	c = collectChat{agent: "codex"}
	c.codex([]byte(history))
	if c.id != child || len(c.messages) != 1 || c.messages[0]["content"] != "新问题" {
		t.Fatal("续聊中的新内容必须正常归档")
	}
	var compact []string
	for _, line := range strings.Split(history, "\n") {
		var row M
		if json.Unmarshal([]byte(line), &row) == nil && row["type"] != "event_msg" {
			compact = append(compact, line)
		}
	}
	c = collectChat{agent: "codex"}
	c.codex([]byte(strings.Join(compact, "\n")))
	if c.id != child || len(c.messages) != 1 || c.messages[0]["content"] != "新问题" {
		t.Fatal("仅保留正文的接力历史应跳过已导入部分，保留新消息")
	}
	if _, e := codexTranscript(M{"messages": []M{{"role": "assistant", "content": "缺少提问"}}}, true); e == nil {
		t.Fatal("无法还原首轮时不能虚构用户输入")
	}
}

// Windows临时目录可能有长短路径等不同写法。直接核对客户端返回的目录对象、父线程和新线程。
func forkArchiveSample(t *testing.T, client *codexRPC, cwd, key string, lines []codexText) string {
	t.Helper()
	parent := importUUID()
	var input bytes.Buffer
	if err := writeRollout(&input, parent, "MemoDockArchive"+key, cwd, lines); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "rollout-"+time.Now().Format("2006-01-02T15-04-05-")+parent+".jsonl")
	if err := os.WriteFile(file, input.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	reply, err := client.call("thread/fork", M{"threadId": parent, "path": file, "cwd": cwd, "ephemeral": false})
	if err != nil {
		t.Fatal(err)
	}
	thread := obj(reply["thread"])
	id := str(thread["id"])
	if !threadUUID.MatchString(id) || id == parent {
		t.Fatal("分叉后未获得独立线程ID")
	}
	if thread["forkedFromId"] != parent {
		t.Fatal("分叉的父线程与输入不一致")
	}
	expected, err := os.Stat(cwd)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.Stat(str(thread["cwd"]))
	if err != nil || !os.SameFile(expected, actual) {
		t.Fatal("分叉的项目目录与测试目录不是同一目录", err)
	}
	t.Logf("分叉%s的父子ID和目录对象一致，路径字符串相同=%t", key, thread["cwd"] == cwd)
	return id
}

// 只向隔离用户目录写三段测试对话，通过客户端归档和取消归档，不发起模型回合。
func checkClientArchive(t *testing.T, client *codexRPC, cwd string) {
	t.Helper()
	call := func(method, id string) M {
		t.Helper()
		args := M{"threadId": id}
		if method == "thread/read" {
			args["includeTurns"] = true
		}
		reply, err := client.call(method, args)
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	ids := map[string]string{}
	for _, key := range []string{"A", "B", "C"} {
		want := []codexText{{role: "user", text: "Expedition " + key}, {role: "assistant", text: "Trail " + key}}
		id := forkArchiveSample(t, client, cwd, key, want)
		if !matchesHistory(obj(call("thread/read", id)["thread"]), want, false) {
			t.Fatal("客户端回读的分叉会话不完整", key)
		}
		ids[key] = id
	}
	s := newStoreFixture(t)
	check := func(archived string, rescan bool) {
		t.Helper()
		report, err := s.syncSources("codex", s.Config(), rescan)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range maps(report["results"]) {
			if r["agent"] == "codex" && (integer(r["recognizedSessions"]) != 3 || integer(r["matchedSessions"]) != 3 || len(texts(r["errors"])) > 0) {
				t.Fatal("未收齐三个客户端线程", r)
			}
		}
		rows, err := s.Search(M{"platform": "codex", "q": "Expedition"})
		if err != nil || integer(rows["total"]) != 3 {
			t.Fatal("按关键词没有找到全部线程", err)
		}
		for key, id := range ids {
			c, err := s.Conversation(StableID("codex", id))
			messages := maps(c["messages"])
			state := "active"
			if key == archived {
				state = "archived"
			}
			if err != nil || c["sourceArchive"] != state || len(messages) != 2 ||
				messages[0]["content"] != "Expedition "+key || messages[1]["content"] != "Trail "+key {
				t.Fatal("子线程ID、归档状态或正文不一致", key, err)
			}
		}
		filtered, err := s.Search(M{"platform": "codex", "sourceArchive": "archived", "q": "Expedition"})
		if err != nil || integer(filtered["total"]) != 1 || maps(filtered["items"])[0]["externalId"] != ids[archived] {
			t.Fatal("客户端和归档筛选结果不一致", err)
		}
		t.Logf("客户端线程A/B/C均可检索，归档%s，重扫=%t，正文和稳定ID一致", archived, rescan)
	}
	call("thread/archive", ids["B"])
	check("B", false)
	call("thread/archive", ids["A"])
	call("thread/unarchive", ids["B"])
	check("A", false)
	check("A", true)
	call("thread/unarchive", ids["A"])
	call("thread/archive", ids["B"])
	check("B", false)
	check("B", false)
}
