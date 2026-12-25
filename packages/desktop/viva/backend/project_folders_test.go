package backend

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestProjectFolders(t *testing.T) {
	ctx := t.Context()
	store := newStoreFixture(t)
	s := newService(ctx, store, "MemoDock")
	s.token = "test"
	if _, err := s.SaveConfig(M{"requirePairingToken": true}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	a, b, c := filepath.Join(root, "前端 A"), filepath.Join(root, "后端 B"), filepath.Join(root, "other")
	for _, p := range []string{a, b, c} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{root, filepath.Join(a, "src"), c} {
		projectDialog(t, store, p, p, M{"role": "user", "content": "本项目使用 OutsideScope。"})
	}
	projectDialog(t, store, a, "one", M{"role": "user", "content": "本项目前端使用 AtlasUI。"})
	id := projectDialog(t, store, b, "two", M{"role": "user", "content": "本项目数据库使用 RiverDB。"}, M{"role": "user", "content": "我喜欢回复使用中文。"})
	get := func(p string) ProjectContext {
		t.Helper()
		v, err := s.memory.ProjectContext(ctx, p, "")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(jsonText(v), root) || strings.Contains(jsonText(v), "OutsideScope") {
			t.Fatal("目录或其他项目混入")
		}
		return v
	}
	access := func(p string) string {
		r, err := s.projectAccess(p, true)
		if err != nil {
			t.Fatal(err)
		}
		return str(r["token"])
	}
	keyA, keyB := access(a), access(b)
	before := get(a)
	if before.Conversations != 1 || get(b).Conversations != 1 {
		t.Fatal("关联前项目不独立")
	}
	keep := func(p, text string) {
		t.Helper()
		for _, item := range get(p).Items {
			if strings.Contains(item.Summary, text) {
				if err := s.memory.setContext(ctx, p, "keep", item.ID, true); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatal("未找到自动项", text)
	}
	keep(b, "RiverDB")
	if err := s.memory.setContext(ctx, b, "automatic", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.contextPanel(ctx, M{"project": a, "action": "addFolder", "folder": b}); err != nil {
		t.Fatal(err)
	}
	if get(a).Automatic || get(b).Automatic || strings.Contains(get(a).Prompt(), "AtlasUI") || !strings.Contains(get(a).Prompt(), "RiverDB") {
		t.Fatal("关联目录时重新开启了自动提炼或丢失原有记录")
	}
	if err := s.memory.setContext(ctx, a, "automatic", "", true); err != nil {
		t.Fatal(err)
	}
	if s.projectPermission(keyA) != "" || s.projectPermission(keyB) != "" {
		t.Fatal("旧密钥获得合并后的范围")
	}
	if err := s.changeFolder(a, c, "", true); !errors.Is(err, errFolderConflict) {
		t.Fatal("接受过期确认", err)
	}
	if err := s.changeFolder(c, b, "", true); !errors.Is(err, errFolderConflict) {
		t.Fatal("重复关联", err)
	}
	if err := s.changeFolder(b, a, "", true); !errors.Is(err, errFolderConflict) {
		t.Fatal("反向关联", err)
	}
	for _, p := range []string{a, store.Dir, ".", filepath.Join(root, "missing")} {
		if err := s.changeFolder(a, p, "", true); !errors.Is(err, errFolderPath) {
			t.Fatal("错误目录未拦截", err)
		}
	}
	v := projectView(t, s.memory, a, "")
	if !slices.Equal(v.Folders, []string{a, b}) || v.FolderScope == "" || v.Conversations != 2 || v.Messages != 3 {
		t.Fatal(v)
	}
	for _, p := range []string{a, b} {
		snap := get(p)
		if snap.ProjectID != before.ProjectID || !strings.Contains(snap.Prompt(), "AtlasUI") || !strings.Contains(snap.Prompt(), "RiverDB") {
			t.Fatal(snap.Prompt())
		}
		got, err := s.memory.projectTool(ctx, p, "search_project_evidence", M{"query": "本项目"})
		if err != nil || len(maps(obj(got)["items"])) != 2 {
			t.Fatal(got, err)
		}
		confirmed, err := s.memory.ReadProjectMemory(ctx, M{"project": p})
		if err != nil || !strings.Contains(jsonText(confirmed), "RiverDB") {
			t.Fatal(confirmed, err)
		}
	}
	board, err := s.memory.Relay(ctx, M{"type": "read", "project": b}, nil)
	if err != nil || board["project"] != a || len(maps(board["entries"])) != 3 {
		t.Fatal("项目页和检索范围不一致", err)
	}
	keep(a, "中文")
	groupKey := access(a)
	if s.projectPermission(groupKey) != a {
		t.Fatal("新密钥不可用")
	}
	if _, err := s.memory.ProposeProjectMemory(M{"project": a, "conversationId": id, "seq": 0, "summary": "原文已标记", "kind": "fact"}); err == nil {
		t.Fatal("标记已存在")
	}
	last := get(a)
	if err := s.changeFolder(a, b, v.FolderScope, false); err != nil {
		t.Fatal(err)
	}
	if s.projectPermission(groupKey) != "" {
		t.Fatal("项目范围变化未撤下旧密钥")
	}
	delta, err := s.memory.ProjectContext(ctx, a, last.Cursor)
	if err != nil || len(delta.Removed) < 2 || get(a).Conversations != 1 || strings.Contains(get(a).Prompt(), "RiverDB") {
		t.Fatal("解绑后仍可见", delta, err)
	}
	if _, err := s.memory.ProjectContext(ctx, b, last.Cursor); err == nil {
		t.Fatal("拆分后接受其他项目游标")
	}
	if got := get(b); got.Conversations != 1 || len(got.Items) != 2 || got.Items[0].Level != "confirmed" || got.Items[1].Level != "confirmed" {
		t.Fatal("来源标记丢失", got)
	}
	record, err := store.Conversation(id)
	if err != nil || record["workspaceCwd"] != b {
		t.Fatal("原对话被改写", err)
	}
}

func TestProjectAntigravityStart(t *testing.T) {
	ctx := t.Context()
	exe := os.Getenv("MEMODOCK_TEST_APP")
	if exe == "" {
		t.Skip("需要已构建的桌面程序")
	}
	s := newService(ctx, newStoreFixture(t), exe)
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	for d, key := range map[string]string{a: "本项目前端使用 AtlasUI。", b: "本项目数据库使用 RiverDB。", c: "本项目使用 OutsideScope。"} {
		projectDialog(t, s.Store, d, key, M{"role": "user", "content": key, "thinking": "not-for-agent"})
	}
	commands := map[string]string{}
	export := func(p string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "用户's MemoDock (test).cjs")
		result, err := s.contextPanel(ctx, M{"action": "antigravityHook", "project": p, "scope": projectView(t, s.memory, p, "").FolderScope, "path": path})
		if err != nil {
			t.Fatal(err)
		}
		script := str(obj(result)["script"])
		var config M
		if script == "" || strings.Contains(script, "AtlasUI") || json.Unmarshal([]byte(str(obj(result)["config"])), &config) != nil {
			t.Fatal("脚本或原生配置无效")
		}
		if err := os.WriteFile(path, []byte(script), 0600); err != nil {
			t.Fatal(err)
		}
		events := obj(config["memodock-"+StableID("project", p)])
		commands[p] = str(maps(events["SessionStart"])[0]["command"])
	}
	export(a)
	export(b)
	run := func(bound, raw string) M {
		t.Helper()
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", commands[bound])
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd.exe", "/d", "/s", "/c", commands[bound])
		}
		cmd.Dir = c
		cmd.Stdin = strings.NewReader(raw)
		data, err := cmd.Output()
		var value M
		if err != nil || json.Unmarshal(data, &value) != nil || value == nil {
			t.Fatal("执行原生配置失败", err, string(data))
		}
		return value
	}
	check := func(bound, cwd string, paths []string, first, second bool) {
		t.Helper()
		event := M{"hookEventName": "SessionStart", "workspacePaths": paths, "cwd": cwd, "lastUserInput": "Never echo this."}
		value := run(bound, jsonText(event))
		if !first && !second {
			if len(value) != 0 {
				t.Fatal("无法确定项目时仍返回开场", value)
			}
			return
		}
		steps := maps(value["injectSteps"])
		if len(steps) != 1 {
			t.Fatal(value)
		}
		text := str(obj(steps[0]["systemMessage"])["systemMessage"])
		if strings.Contains(text, "AtlasUI") != first || strings.Contains(text, "RiverDB") != second || strings.Contains(text, "OutsideScope") || strings.Contains(text, "Never echo") || strings.Contains(text, "not-for-agent") {
			t.Fatal(text)
		}
	}
	check(a, a, []string{a}, true, false)
	check(a, a, []string{b, a}, true, false)
	check(a, b, []string{a, b}, false, false)
	check(a, "", []string{a, b}, false, false)
	check(a, "", []string{a}, true, false)
	check(a, a, []string{b}, false, false)
	check(a, "", nil, false, false)
	check(a, a, []string{"relative", a}, false, false)
	check(a, filepath.Join(a, "sub"), []string{a}, false, false)
	if err := s.changeFolder(a, b, "", true); err != nil {
		t.Fatal(err)
	}
	check(a, b, []string{b}, false, false)
	export(a)
	check(a, b, []string{a, b}, true, true)
	check(a, "", []string{b, a}, true, true)
	check(a, "", []string{a, b, c}, false, false)
	check(a, c, []string{a, c}, false, false)
	check(b, b, []string{b}, false, false)
	check(a, b, []string{b}, true, true)
	for _, raw := range []string{"{}", `{"hookEventName":"Stop"}`, "{", strings.Repeat("x", 1<<20+1)} {
		if v := run(a, raw); len(v) != 0 {
			t.Fatal("错误事件注入", v)
		}
	}
	if err := s.changeFolder(a, b, projectView(t, s.memory, a, "").FolderScope, false); err != nil {
		t.Fatal(err)
	}
	check(a, b, []string{b}, false, false)
	check(a, "", []string{a, b}, false, false)
	check(a, a, []string{a}, true, false)
}

func TestProjectAntigravityFolders(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	a, b := filepath.Join(home, "前 端"), filepath.Join(home, "后端")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	s := newService(t.Context(), newStoreFixture(t), "MemoDock")
	dir := filepath.Join(home, ".gemini", "antigravity")
	body := func(id string, system string) {
		rows := []M{{"type": "SYSTEM_MESSAGE", "source": "SYSTEM_SDK", "content": system}, {"type": "USER_INPUT", "source": "USER_EXPLICIT", "content": "本项目使用 RiverDB。\nWorkspace Path: /ignore"}}
		writeCollectFixture(t, filepath.Join(dir, "brain", id, ".system_generated", "logs", "transcript.jsonl"), []byte(jsonText(rows[0])+"\n"+jsonText(rows[1])+"\n"), 100)
	}
	body("dual", "Workspace Path: \""+b+"\"\nWorkspace Path: \""+a+"\"")
	body("indexed", "Workspace Path: \""+a+"\"")
	sync := func() {
		t.Helper()
		res, err := s.Sync("antigravity", nil)
		if err != nil || len(texts(maps(res["results"])[0]["errors"])) != 0 {
			t.Fatal(res, err)
		}
	}
	check := func(aa, bb int) {
		t.Helper()
		for dir, n := range map[string]int{a: aa, b: bb} {
			v := projectView(t, s.memory, dir, "")
			if v.Conversations != n {
				t.Fatal(dir, v.Conversations, n)
			}
		}
	}
	sync()
	check(1, 0)
	db := sessionFixtureDB(t, filepath.Join(dir, "conversation_summaries.db"), "CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,workspace_uris TEXT,app_data_dir TEXT)")
	if err := db.Exec("INSERT INTO conversation_summaries VALUES('indexed',?,'antigravity')", jsonText([]string{sessionURI(a), sessionURI(b)})); err != nil {
		t.Fatal(err)
	}
	sync()
	check(0, 0)
	board, err := s.memory.Relay(t.Context(), M{"type": "read"}, nil)
	if err != nil || len(maps(board["projects"])) != 2 || len(maps(board["entries"])) != 0 || len(maps(board["loose"])) != 2 {
		t.Fatal("只有多目录会话时应可选择主目录，不能自动共享", err)
	}
	if err := s.changeFolder(a, b, "", true); err != nil {
		t.Fatal(err)
	}
	check(2, 2)
	sync()
	check(2, 2)
	view := projectView(t, s.memory, a, "")
	if err := s.changeFolder(a, b, view.FolderScope, false); err != nil {
		t.Fatal(err)
	}
	check(0, 0)
	if err := db.Exec("UPDATE conversation_summaries SET workspace_uris=?", jsonText([]string{sessionURI(b)})); err != nil {
		t.Fatal(err)
	}
	sync()
	check(0, 1)
	if err := db.Exec("UPDATE conversation_summaries SET workspace_uris=?", jsonText([]string{sessionURI(b), "https://example.invalid/path"})); err != nil {
		t.Fatal(err)
	}
	sync()
	check(0, 0)
}
