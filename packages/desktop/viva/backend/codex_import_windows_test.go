package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func windowsCodexFixture(t *testing.T) (*service, M, string) {
	t.Helper()
	root := t.TempDir()
	setFixtureHome(t, root)
	home := filepath.Join(root, "Codex Home")
	t.Setenv("CODEX_HOME", home)
	cwd := filepath.Join(root, "测试 项目")
	for _, dir := range []string{filepath.Join(home, "sessions"), cwd} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	s := newService(t.Context(), newStoreFixture(t), "")
	row, err := s.Upsert(M{"platform": "antigravity", "externalId": "fixture", "workspaceCwd": cwd,
		"messages": []M{
			{"role": "user", "content": "离线导入第一问"},
			{"role": "assistant", "content": "第一段回复", "thinking": "不要迁移"},
			{"role": "user", "content": "第二问 password=test-not-a-real-secret"},
			{"role": "assistant", "content": "第二段回复"},
		}})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(str(row["id"]))
	if err != nil {
		t.Fatal(err)
	}
	opts := M{"id": row["id"], "syncedAt": conv["syncedAt"], "cwd": cwd}
	info, err := s.transferInfo(opts)
	if err != nil || !truth(info["codex"]) || info["cwd"] != cwd || info["masked"] != 1 {
		t.Fatal("隔离目录或导入预览异常", err)
	}
	return s, opts, home
}

func TestWindowsCodexSyncRoots(t *testing.T) {
	s, _, home := windowsCodexFixture(t)
	defaultRoot := filepath.Join(filepath.Dir(home), ".codex", "sessions")
	writeCollectFixture(t, filepath.Join(defaultRoot, "default.jsonl"), []byte(`{"type":"event_msg","payload":{"type":"user_message","message":"默认目录"}}`), 100)
	check := func(want string, files int) {
		t.Helper()
		rows, err := s.Detect()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row["agent"] == "codex" {
				if row["rootPath"] != want || row["exists"] != (want != "") || row["detectedFiles"] != files {
					t.Fatal("会话目录探测不符", row)
				}
				return
			}
		}
		t.Fatal("未探测 Codex")
	}
	check(filepath.Join(home, "sessions"), 0)
	for _, invalid := range []string{filepath.Join(home, "missing"), "relative"} {
		t.Setenv("CODEX_HOME", invalid)
		check("", 0)
		if result, err := s.Sync("codex", s.Config()); err != nil || result["totalSynced"] != 0 {
			t.Fatal("无效目录不应回退同步默认目录", err)
		}
	}
	t.Setenv("CODEX_HOME", "")
	check(defaultRoot, 1)
	if result, err := s.Sync("codex", s.Config()); err != nil || result["totalSynced"] != 1 {
		t.Fatal("未设置 CODEX_HOME 时应同步默认目录", err)
	}
}

func TestWindowsCodexImportFiles(t *testing.T) {
	s, opts, home := windowsCodexFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.importCodex(ctx, opts); !errors.Is(err, context.Canceled) {
		t.Fatal("取消后仍尝试写会话", err)
	}
	ctx = t.Context()
	var wg sync.WaitGroup
	var results [2]M
	var problems [2]error
	for i := range results {
		wg.Go(func() {
			other := newService(ctx, s.Store, "")
			results[i], problems[i] = other.importCodex(ctx, opts)
		})
	}
	wg.Wait()
	if err := errors.Join(problems[:]...); err != nil || results[0]["existing"] == results[1]["existing"] || results[0]["id"] != results[1]["id"] {
		t.Fatal("并发导入未复用同一份记录", err)
	}
	files, err := filepath.Glob(filepath.Join(home, "sessions", "*", "*", "*", "*"))
	if err != nil || len(files) != 1 {
		t.Fatal("应只保留正式会话文件", err)
	}
	path := files[0]
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte("不要迁移")) || bytes.Contains(raw, []byte("test-not-a-real-secret")) {
		t.Fatal("文件包含排除项", err)
	}
	c := collectChat{agent: "codex"}
	c.codex(raw)
	if len(c.messages) != 0 {
		t.Fatal("重复采集了导入的历史")
	}
	if result, err := s.Sync("codex", s.Config()); err != nil || result["totalSynced"] != 0 {
		t.Fatal("仅含导入历史时不应生成新归档", err)
	}
	next := M{"type": "response_item", "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": "继续查证"}}}}
	full := append(raw, []byte(jsonText(next)+"\n")...)
	c = collectChat{agent: "codex"}
	c.codex(full)
	if len(c.messages) != 1 || c.messages[0]["content"] != "继续查证" {
		t.Fatal("漏采了继续的消息")
	}
	writeCollectFixture(t, path, full, 101)
	for _, count := range []int{1, 0} {
		if result, err := s.Sync("codex", s.Config()); err != nil || result["totalSynced"] != count {
			t.Fatal("续聊内容应只同步一次", err)
		}
	}
	thread, err := s.Conversation(StableID("codex", str(results[0]["id"])))
	messages := maps(thread["messages"])
	if err != nil || thread["sourcePath"] != path || len(messages) != 1 || messages[0]["content"] != "继续查证" {
		t.Fatal("自定义目录应仅归档用户续聊", err)
	}
	if result, err := s.importCodex(ctx, opts); err != nil || !truth(result["existing"]) {
		t.Fatal("已有会话应可继续使用", err)
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, full) {
		t.Fatal("已有对话被覆盖", err)
	}
	config := filepath.Join(home, "config.toml")
	if err := os.WriteFile(config, []byte("model_provider='other'"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importCodex(ctx, opts); err == nil {
		t.Fatal("提供方切换后不应报告复用成功")
	}
	if err := os.WriteFile(config, []byte("model_provider='openai'"), 0600); err != nil {
		t.Fatal(err)
	}
	bad := bytes.Replace(full, []byte("第一段回复"), []byte("不匹配"), 1)
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.importCodex(ctx, opts); !errors.Is(err, errCodexHistory) {
		t.Fatal("内容冲突时未中止", err)
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, bad) {
		t.Fatal("已有文件被覆盖", err)
	}
}

func TestWindowsCodexImportLinks(t *testing.T) {
	s, opts, home := windowsCodexFixture(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(home, link); err != nil {
		t.Skip("当前Windows账号不可创建符号链接", err)
	}
	t.Setenv("CODEX_HOME", link)
	if _, err := s.importCodex(t.Context(), opts); err == nil || codexAvailable() {
		t.Fatal("不应写入符号链接目录")
	}
	if files, err := os.ReadDir(filepath.Join(home, "sessions")); err != nil || len(files) != 0 {
		t.Fatal("符号链接目标目录被写入", err)
	}
}

func windowsTestCodex(t *testing.T) string {
	t.Helper()
	exe := os.Getenv("MEMODOCK_TEST_CODEX_EXE")
	if exe == "" {
		t.Skip("未指定真实Codex测试程序")
	}
	if !filepath.IsAbs(exe) || len(filepath.VolumeName(exe)) != 2 || !strings.EqualFold(filepath.Ext(exe), ".exe") {
		t.Fatal("请指定本地官方Codex程序的绝对路径")
	}
	return exe
}

func TestWindowsCodexArchiveLive(t *testing.T) {
	exe := windowsTestCodex(t)
	_, opts, home := windowsCodexFixture(t)
	cwd := str(opts["cwd"])
	client, _, closeClient := startWindowsCodex(t, exe, home, cwd)
	defer closeClient()
	checkClientArchive(t, client, cwd)
}

func startWindowsCodex(t *testing.T, exe, home, cwd string) (*codexRPC, context.Context, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, exe, "app-server", "--listen", "stdio://", "-c", "analytics.enabled=false",
		"-c", "check_for_update_on_startup=false", "-c", "mcp_servers={}", "-c", "features.plugins=false")
	root := filepath.Dir(home)
	system := os.Getenv("SystemRoot")
	cmd.Dir = cwd
	cmd.Env = []string{"CODEX_HOME=" + home, "USERPROFILE=" + root, "HOME=" + root, "APPDATA=" + root, "LOCALAPPDATA=" + root,
		"TEMP=" + root, "TMP=" + root, "SystemRoot=" + system, "WINDIR=" + system, "PATH=" + filepath.Join(system, "System32")}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := context.AfterFunc(ctx, func() { in.Close(); out.Close() })
	closeClient := sync.OnceFunc(func() {
		stop()
		in.Close()
		out.Close()
		cancel()
		cmd.Wait()
	})
	t.Cleanup(closeClient)
	client := codexRPC{in: json.NewEncoder(in), out: json.NewDecoder(out)}
	if _, err := client.call("initialize", M{"clientInfo": M{"name": "memodock-test", "version": version}, "capabilities": M{"experimentalApi": true}}); err != nil {
		t.Fatal(err)
	}
	if err := client.in.Encode(M{"method": "initialized"}); err != nil {
		t.Fatal(err)
	}
	return &client, ctx, closeClient
}

// 只接受显式提供的测试程序。子进程使用空白目录和独立环境，协议仅初始化、列举、回读和恢复。
func TestWindowsCodexImportLive(t *testing.T) {
	exe := windowsTestCodex(t)
	s, opts, home := windowsCodexFixture(t)
	page, err := s.transferInfo(M{"id": opts["id"], "syncedAt": opts["syncedAt"], "reviewStart": 0})
	rows := maps(page["review"])
	if err != nil || page["reviewStart"] != 0 || page["count"] != 4 || page["turns"] != 2 || page["masked"] != 1 || len(rows) != 4 {
		t.Fatal("核对页的消息数、轮次或遮盖数有误", err)
	}
	want := []codexText{
		{role: "user", text: "离线导入第一问"},
		{role: "assistant", text: "第一段回复"},
		{role: "user", text: "第二问 〔已遮盖〕"},
		{role: "assistant", text: "第二段回复"},
	}
	for i, line := range want {
		if rows[i]["role"] != line.role || rows[i]["text"] != line.text {
			t.Fatalf("核对页第%d条消息的角色或正文有误", i+1)
		}
	}
	id := checkWindowsCodex(t, exe, home, s, opts, want, "")
	checkWindowsCodex(t, exe, home, s, opts, want, id)
}

func checkWindowsCodex(t *testing.T, exe, home string, s *service, opts M, want []codexText, expectedID string) string {
	t.Helper()
	cwd := str(opts["cwd"])
	client, ctx, closeClient := startWindowsCodex(t, exe, home, cwd)
	defer closeClient()
	list := func(onlyDB bool) []M {
		t.Helper()
		page, err := client.call("thread/list", M{"cwd": cwd, "limit": 10, "useStateDbOnly": onlyDB})
		if err != nil {
			t.Fatal(err)
		}
		return maps(page["data"])
	}
	restarted := expectedID != ""
	if !restarted {
		if len(list(false)) != 0 {
			t.Fatal("测试目录非空")
		}
		first, err := s.importCodex(ctx, opts)
		if err != nil || truth(first["existing"]) || str(first["id"]) == "" {
			t.Fatal("新建失败", err)
		}
		expectedID = str(first["id"])
	}
	again, err := s.importCodex(ctx, opts)
	if err != nil || !truth(again["existing"]) || expectedID != again["id"] {
		t.Fatal("复用失败", err)
	}
	for _, onlyDB := range []bool{false, true} {
		found := list(onlyDB)
		if len(found) != 1 || found[0]["id"] != expectedID {
			t.Fatalf("Codex thread/list 未唯一返回目标会话，useStateDbOnly=%t，数量=%d", onlyDB, len(found))
		}
	}
	checkHistory := func(method string, params M) {
		t.Helper()
		result, err := client.call(method, params)
		thread := obj(result["thread"])
		if err != nil || thread["id"] != expectedID || len(maps(thread["turns"])) != 2 || !matchesHistory(thread, want, false) {
			t.Fatalf("Codex %s 与导入前核对的两轮正文不符，错误 %v", method, err)
		}
	}
	checkHistory("thread/read", M{"threadId": expectedID, "includeTurns": true})
	if restarted {
		// 仅恢复已有历史，不发送续聊消息或发起模型调用。
		checkHistory("thread/resume", M{"threadId": expectedID})
		t.Log("Codex重启后thread/resume恢复两轮四条消息，角色、顺序和遮盖正文与核对页一致")
	}
	return expectedID
}

func TestWindowsCodexProvider(t *testing.T) {
	home := t.TempDir()
	for input, want := range map[string]string{
		"# model_provider = 'ignore'\n[profiles.demo]\nmodel_provider='ignore'": "openai",
		"model_provider = \"local-1\" # current\n[model_providers.local-1]":     "local-1",
		"model_provider='example.ai'":                                           "example.ai",
	} {
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := codexProvider(home); err != nil || got != want {
			t.Fatalf("提供方不匹配 %s, %v", got, err)
		}
	}
}
