package backend

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// 同时隔离两端的用户目录和客户端配置，避免测试读取真实归档。
func setFixtureHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("CODEX_HOME", "")
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("HERMES_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
	t.Setenv("HERMES_DATA_DIR_SUFFIX", "")
}

func writeCollectFixture(t *testing.T, path string, data []byte, stamp int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	ts := time.Unix(stamp, 0)
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func TestCollectCodexActiveHistory(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	const thread = "11111111-2222-3333-4444-555555555555"
	root := filepath.Join(home, ".codex/sessions")
	first := filepath.Join(root, "rollout-2026-12-18T10-00-00-"+thread+".jsonl")
	second := filepath.Join(root, "rollout-2026-12-18T11-00-00-"+thread+"_11111111-0000-0000-0000-000000000000.jsonl")
	meta := func(ord int, cwd string, base M) string {
		return jsonText(M{"type": "session_meta", "ordinal": ord, "payload": M{"session_id": thread, "cwd": cwd, "history_base": base}}) + "\n"
	}
	msg := func(ord int, body string) string {
		return jsonText(M{"type": "response_item", "ordinal": ord, "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": body}}}}) + "\n"
	}
	prefix := meta(0, home, nil) + msg(1, "首卷的有效请求")
	base := M{"thread_id": thread, "end_ordinal_exclusive": 2, "end_byte_offset": len(prefix)}
	old := prefix + msg(2, "已撤销的请求")
	next := meta(2, home, base) + msg(3, "后卷的请求")
	for _, tc := range []struct {
		name, parentDir, childDir string
		compressed                bool
	}{
		{"compressed", "sessions", "sessions", true},
		{"archive-child", "sessions", "archived_sessions", false},
		{"archive-parent", "archived_sessions", "sessions", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := t.TempDir()
			setFixtureHome(t, h)
			store := newStoreFixture(t)
			parent := filepath.Join(h, ".codex", tc.parentDir, filepath.Base(first))
			child := filepath.Join(h, ".codex", tc.childDir, filepath.Base(second))
			data, tail := []byte(old), next
			if tc.compressed {
				parent += ".zst"
				// Zstd: 8 KiB window, RLE block of 4096 leading spaces, then a final raw block.
				const padding = 4096
				frame := []byte{0x28, 0xb5, 0x2f, 0xfd, 0, 0x18, 2, 0x80, 0, ' '}
				block := len(data)<<3 | 1
				frame = append(frame, byte(block), byte(block>>8), byte(block>>16))
				data = append(frame, data...)
				cut := padding + len(prefix)
				if len(data) >= cut {
					t.Fatal("压缩前卷未覆盖偏移超过磁盘长度的情况")
				}
				tail = meta(2, home, M{"thread_id": thread, "end_ordinal_exclusive": 2, "end_byte_offset": cut}) + msg(3, "后卷的请求")
			}
			writeCollectFixture(t, parent, data, 100)
			writeCollectFixture(t, child, []byte(tail), 101)
			for _, want := range []int{1, 0} {
				summary, err := store.Sync("codex", store.Config())
				if err != nil || integer(summary["totalSynced"]) != want {
					t.Fatalf("同步异常: %v %v", summary, err)
				}
				chat, err := store.Conversation(StableID("codex", thread))
				if err != nil {
					t.Fatal(err)
				}
				got := maps(chat["messages"])
				if len(got) != 2 || got[0]["content"] != "首卷的有效请求" || got[1]["content"] != "后卷的请求" {
					t.Fatalf("分卷消息或顺序错误: %v", got)
				}
			}
		})
	}
	writeCollectFixture(t, first, []byte(old), 100)
	writeCollectFixture(t, second, []byte(next), 101)
	id := StableID("codex", thread)
	check := func(count, updates int) {
		t.Helper()
		summary, err := s.Sync("codex", s.Config())
		if err != nil {
			t.Fatal(err)
		}
		if integer(summary["totalSynced"]) != updates {
			t.Fatalf("同步条数异常 %v", summary)
		}
		c, err := s.Conversation(id)
		if err != nil {
			t.Fatal(err)
		}
		if c["messageCount"] != count || c["title"] != "首卷的有效请求" || c["workspaceCwd"] != home {
			t.Fatalf("归档数量或元数据有误 %v", c["messageCount"])
		}
		for _, m := range maps(c["messages"]) {
			if m["content"] == "已撤销的请求" {
				t.Fatal("收录了被后卷排除的内容")
			}
		}
	}
	check(2, 1)
	check(2, 0)
	next += msg(4, "后续追加")
	writeCollectFixture(t, second, []byte(next), 102)
	check(3, 1)
	check(3, 0)
	// 已有更多历史时，新日志的短后缀不能替换较完整的归档。
	c, err := s.Conversation(id)
	if err != nil {
		t.Fatal(err)
	}
	history := maps(c["messages"])
	for n := len(history); n < 318; n++ {
		history = append(history, collectMessage(fmt.Sprintf("extra-%d", n), "assistant", "已存的上下文", "", ""))
	}
	c["messages"] = history
	c["forceReplace"] = true
	if _, err = s.Upsert(c); err != nil {
		t.Fatal(err)
	}
	writeCollectFixture(t, second, []byte(next), 103)
	check(318, 1)
	check(318, 0)
	header := codexMeta([]byte(meta(2, "/another", base)))
	if _, ok := codexPrefix(strings.NewReader(old), header); ok {
		t.Fatal("误合并不同工作区")
	}
	base["end_byte_offset"] = len(prefix) - 1
	if _, ok := codexPrefix(strings.NewReader(old), codexMeta([]byte(meta(2, home, base)))); ok {
		t.Fatal("误合并非事件边界")
	}
	base["end_byte_offset"] = len(prefix)
	base["end_ordinal_exclusive"] = 4
	if _, ok := codexPrefix(strings.NewReader(old), codexMeta([]byte(meta(4, home, base)))); ok {
		t.Fatal("误合并缺失事件的前卷")
	}
}

// 图像和工具回执都可能远超默认扫描行长，跳过工具正文时仍须保留其序号和时间。
func TestCodexStream(t *testing.T) {
	body := strings.Repeat("测试", 24000)
	header := jsonText(M{"type": "session_meta", "ordinal": 0, "payload": M{"session_id": "sample", "cwd": "/workspace"}})
	row := func(n int, p M) string {
		return jsonText(M{"type": "response_item", "ordinal": n, "timestamp": "2026-01-01T00:00:0" + strconv.Itoa(n) + "Z", "payload": p})
	}
	data := strings.Join([]string{header,
		row(1, M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": body}}}),
		row(2, M{"type": "custom_tool_call_output", "output": strings.Repeat("x", 1<<20)}),
		row(3, M{"type": "reasoning", "summary": []M{{"text": "要点"}}, "encrypted_content": body}),
		row(4, M{"type": "message", "role": "assistant", "content": []M{{"type": "output_text", "text": "答复"}}}),
	}, "\r\n")
	scan, meta := newCodexScanner(strings.NewReader(data))
	chat := &collectChat{agent: "codex"}
	continuous, err := chat.readCodex(scan)
	if err != nil || !continuous || chat.bad || meta["type"] != "session_meta" || chat.id != "sample" || chat.cwd != "/workspace" ||
		len(chat.messages) != 2 || chat.messages[0]["content"] != body || chat.messages[1]["content"] != "答复" ||
		chat.messages[1]["thinking"] != "要点" || chat.messages[1]["externalId"] != "ord-4" || chat.last != "2026-01-01T00:00:04Z" {
		t.Fatalf("长行或末行没有完整保留消息和序号，收到 %d 条，错误 %v", len(chat.messages), err)
	}
	// 读到部分数据后出现I/O错误时不能把这次读取标为完成。
	broken := io.MultiReader(strings.NewReader(header+"\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
	scan, _ = newCodexScanner(broken)
	if _, err := new(collectChat).readCodex(scan); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("读取错误未向上传递 %v", err)
	}
	scan, _ = newCodexScanner(strings.NewReader("null\n{\"type\":"))
	if _, err := new(collectChat).readCodex(scan); !errors.Is(err, errLogGap) {
		t.Fatalf("损坏的尾行应保留缺口标记 %v", err)
	}
}

func TestCollectDSHFramesAndRetry(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	file := filepath.Join(home, ".dsh/sessions/main/session.v4.jsonl.zstd")
	// Zstd 单段原文帧，能在没有外部压缩库的环境构造完整帧和半写尾帧。
	frame := func(text string) []byte {
		payload := []byte(text + "\n")
		n := len(payload)
		if n > 255 {
			t.Fatal("样本超出短帧")
		}
		head := n<<3 | 1
		return append([]byte{0x28, 0xb5, 0x2f, 0xfd, 0x20, byte(n), byte(head), byte(head >> 8), 0}, payload...)
	}
	header := frame(`{"type":"session","id":"main","version":4,"cwd":"/project"}`)
	user := frame(`{"type":"user/message","seq":0,"surfaceOp":"append","data":{"source":{"kind":"user"},"content":"真实提问"}}`)
	replace := frame(`{"type":"user/message","seq":1,"surfaceOp":{"op":"replace","startSeq":0,"endSeq":0},"sourceEventSeqs":[0],"data":{"content":"模型副本"}}`)
	reply := frame(`{"type":"assistant/message","seq":2,"data":{"message":{"content":"答案"}}}`)
	full := bytes.Join([][]byte{header, user, replace, reply}, nil)
	writeCollectFixture(t, file, full[:len(full)-2], 200)
	verify := func(agent string, count, gaps int) {
		t.Helper()
		if _, err := s.Sync(agent, s.Config()); err != nil {
			t.Fatal(err)
		}
		r, err := s.Conversation(StableID("deepseek_harness", "main"))
		if err != nil || r["messageCount"] != count {
			t.Fatalf("DSH 存档 %v %v", r["messageCount"], err)
		}
		health, err := s.SourceHealth()
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range health {
			if item["agent"] == "deepseek_harness" && integer(item["suspectedGaps"]) == gaps {
				return
			}
		}
		t.Fatal("缺口统计有误")
	}
	verify("deepseek_harness", 1, 1)
	writeCollectFixture(t, file, full, 200)
	verify("", 1, 1)
	verify("deepseek_harness", 2, 0)
	invalid := append(bytes.Clone(full), frame(`{"type":"unknown","seq":3}`)...)
	writeCollectFixture(t, file, invalid, 201)
	verify("deepseek_harness", 2, 1)
	for _, suffix := range []string{`{"type":"turn/end","seq":5}`, `{`} {
		c := collectChat{path: file}
		if err := c.dsh(append(bytes.Clone(full), frame(suffix)...)); err != nil || !c.bad {
			t.Fatal("序号缺失或坏行未标记")
		}
	}
	c := collectChat{path: file}
	if err := c.dsh(invalid); !errors.Is(err, errLogGap) {
		t.Fatal("未知必需事件应停止同步")
	}
}

func TestCollectWorkspaceAndQuestion(t *testing.T) {
	c := collectChat{path: filepath.Join(t.TempDir(), "test/.system_generated/logs/transcript.jsonl")}
	rows := []M{
		{"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "引用示例\nworkspace root: /wrong"},
		{"type": "SYSTEM_MESSAGE", "source": "SYSTEM_SDK", "content": "项目根路径：`/right project`"},
		{"type": "PLANNER_RESPONSE", "source": "MODEL", "content": "完成"},
	}
	var data []byte
	for _, row := range rows {
		data = append(data, []byte(jsonText(row)+"\n")...)
	}
	if err := c.antigravity(data); err != nil || c.cwd != "/right project" || c.id != "test" {
		t.Fatal("反重力工作区识别有误", err)
	}
	for _, text := range []string{"项目根路径：`C:\\项目 目录`", `Workspace Path: "C:\项目 目录"`} {
		c.cwd = ""
		row := M{"type": "SYSTEM_MESSAGE", "source": "SYSTEM_SDK", "content": text}
		if err := c.antigravity([]byte(jsonText(row))); err != nil || c.cwd != `C:\项目 目录` {
			t.Fatal("未识别带盘符的工作区", err)
		}
	}
	if got := collectCodexUser("# Files mentioned by the user:\n截图\n## My request:\n修复显示"); got != "修复显示" {
		t.Fatal("截图请求丢失")
	}
	if got := collectCodexUser(`<send_user_message_question_reply>[{"question":"主题","answer":"浅色"}]</send_user_message_question_reply>`); got != "Q: 主题\nA: 浅色" {
		t.Fatal("交互式答复丢失")
	}
}
