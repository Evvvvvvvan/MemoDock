package backend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestTraeCapture(t *testing.T) {
	t.Run("SandboxPermission", testTraePermission)
	s, _, home := nativeFixture(t)
	s.exe = filepath.Join(home, "Sam's tools", "MemoDock")
	path, dir, err := traePaths()
	if err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	if active, err := traeHookConfig(s.exe, nil); err != nil || active {
		t.Fatal("收录不应默认开启", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("检查状态不应产生配置")
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("检查状态不应创建收录目录")
	}
	original := []byte("\ufeff" + `{"version":1,"seq":9223372036854775807,"hooks":{"Stop":[{"matcher":"Atlas","hooks":[{"type":"command","command":"existing"}]}]}}`)
	writeCollectFixture(t, path, original, 10)
	for range 2 {
		if active, err := traeHookConfig(s.exe, &on); err != nil || !active {
			t.Fatal("未能启用", err)
		}
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		t.Fatal("启用后应有独立的收录目录", err)
	}
	data, err := os.ReadFile(path)
	var config M
	if err != nil || json.Unmarshal(data, &config) != nil || !bytes.Contains(data, []byte("9223372036854775807")) {
		t.Fatal("配置损坏", err)
	}
	hooks := obj(config["hooks"])
	if len(maps(hooks["Stop"])) != 2 || len(maps(hooks["UserPromptSubmit"])) != 1 ||
		maps(maps(hooks["Stop"])[1]["hooks"])[0]["command"] != traeCommand(s.exe) {
		t.Fatal("钩子重复或顺序错误")
	}
	backup, err := os.ReadFile(path + ".memodock-" + hash(string(original))[:12] + ".bak")
	if err != nil || !bytes.Equal(backup, original) {
		t.Fatal("未保留原配置", err)
	}
	capture := func(name string) error {
		event := M{"session_id": "../Atlas", "hook_event_name": name, "cwd": home, "prompt": "离线地图", "last_assistant_message": "缓存瓦片", "other": "hidden-test-field"}
		return CaptureTrae(s.exe, strings.NewReader(jsonText(event)))
	}
	for _, name := range []string{"UserPromptSubmit", "PostToolUse", "Stop"} {
		if err := capture(name); err != nil {
			t.Fatal(err)
		}
	}
	files, err := traeFiles(dir)
	if err != nil || len(files) != 1 || filepath.Dir(files[0]) != dir {
		t.Fatal("会话未写入专用目录", err)
	}
	saved, err := os.ReadFile(files[0])
	if err != nil || bytes.Contains(saved, []byte("hidden-test-field")) || bytes.Contains(saved, []byte("../Atlas")) {
		t.Fatal("写入了多余数据", err)
	}
	for _, want := range []int{1, 0} {
		report, err := s.Sync("trae_cn", s.Config())
		if err != nil || report["totalSynced"] != want {
			t.Fatal("Trae同步或去重异常", err, report)
		}
	}
	detail, err := s.Conversation(StableID("trae_cn", hash("../Atlas")))
	rows := maps(detail["messages"])
	if err != nil || len(rows) != 2 || rows[0]["content"] != "离线地图" || rows[1]["content"] != "缓存瓦片" || detail["workspaceCwd"] != home {
		t.Fatal("收录的角色、正文或工作区发生变化", err)
	}
	var group sync.WaitGroup
	for range 5 {
		group.Go(func() {
			if err := capture("UserPromptSubmit"); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	saved, err = os.ReadFile(files[0])
	if err != nil || bytes.Count(saved, []byte("\n")) != 7 {
		t.Fatal("并发写入丢失", err)
	}
	for range 2 {
		if active, err := traeHookConfig(s.exe, &off); err != nil || active {
			t.Fatal("未能关闭", err)
		}
	}
	if err := capture("Stop"); err != nil {
		t.Fatal(err)
	}
	if next, err := os.ReadFile(files[0]); err != nil || !bytes.Equal(next, saved) {
		t.Fatal("关闭后仍在收录", err)
	}
	final, err := os.ReadFile(path)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, final) != nil || !bytes.Contains(compact.Bytes(), []byte(`"matcher":"Atlas"`)) ||
		!bytes.Contains(compact.Bytes(), []byte(`"command":"existing"`)) || bytes.Contains(final, []byte(TraeHookFlag)) {
		t.Fatal("关闭时误改了其他工具", err)
	}
	for _, broken := range []string{`{"hooks":`, `{"version":2,"hooks":{}}`, `{"hooks":{"Stop":true}}`, `null`} {
		writeCollectFixture(t, path, []byte(broken), 20)
		if _, err := traeHookConfig(s.exe, &on); !errors.Is(err, errTraeHooks) {
			t.Fatal("应拒绝不兼容的配置", err)
		}
		if check, err := os.ReadFile(path); err != nil || string(check) != broken {
			t.Fatal("异常配置被覆盖", err)
		}
	}
}

func testTraePermission(t *testing.T) {
	s, _, home := nativeFixture(t)
	t.Setenv("UNSET_TRAE_TEST_PATH", "")
	s.exe = filepath.Join(home, "MemoDock")
	hooks, dir, err := traePaths()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(hooks), "permission", "global.json")
	access := func(want string, args ...any) {
		t.Helper()
		state, err := s.invoke(t.Context(), "traePermission", args, nil)
		if want == "refuse" {
			if err == nil {
				t.Fatal("不应修改授权", state)
			}
		} else if err != nil || state != want {
			t.Fatal("目录授权状态异常", state, want, err)
		}
	}
	read := func() []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	access("missing")
	original := []byte(`{"resourceAuthorization":{"filesystem":{"recycleBin":{"storagePath":"keep"},"readWrite":["~/out"],"readOnly":["~/docs"]},"network":{"deny":["example.org"]}},"seq":9223372036854775807}`)
	writeCollectFixture(t, path, original, 10)
	access("refuse", true)
	if _, err := s.invoke(t.Context(), "traeCapture", []any{true}, nil); err != nil {
		t.Fatal(err)
	}
	access("available")
	if !bytes.Equal(original, read()) {
		t.Fatal("登记命令或查询状态不应改变权限")
	}
	access("managed", true)
	access("managed", true)
	config, raw, err := readTraeConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	fs := obj(obj(config["resourceAuthorization"])["filesystem"])
	if jsonText(fs["readWrite"]) != jsonText([]string{"~/out", dir}) || !bytes.Contains(raw, []byte("9223372036854775807")) {
		t.Fatal("授权应只追加收录目录并保留原配置")
	}
	if old, err := os.ReadFile(path + ".memodock-" + hash(string(original))[:12] + ".bak"); err != nil || !bytes.Equal(old, original) {
		t.Fatal("全局权限配置未备份", err)
	}
	config["later"] = true
	writeCollectFixture(t, path, []byte(jsonText(config)), 20)
	if _, err := s.invoke(t.Context(), "traeCapture", []any{false}, nil); err != nil {
		t.Fatal(err)
	}
	access("managed")
	access("available", false)
	restored, _, err := readTraeConfig(path)
	if err != nil || restored["later"] != true {
		t.Fatal("撤销时不能覆盖后续设置", err)
	}
	delete(restored, "later")
	before := M{}
	decoder := json.NewDecoder(bytes.NewReader(original))
	decoder.UseNumber()
	if decoder.Decode(&before) != nil || jsonText(restored) != jsonText(before) {
		t.Fatal("撤销时更改了其他规则")
	}
	if _, err := s.invoke(t.Context(), "traeCapture", []any{true}, nil); err != nil {
		t.Fatal(err)
	}
	// 客户端初始权限配置只有回收站路径，撤销后仍应保留该设置。
	initial := []byte(formatted(M{"resourceAuthorization": M{"filesystem": M{"recycleBin": M{"storagePath": "keep"}}}}))
	writeCollectFixture(t, path, initial, 25)
	access("managed", true)
	access("available", false)
	if !bytes.Equal(initial, read()) {
		t.Fatal("撤销后原始配置发生变化")
	}
	access("managed", true)
	revised := []byte(jsonText(M{"resourceAuthorization": M{"filesystem": M{"readWrite": []string{dir, "~/later"}}}}))
	writeCollectFixture(t, path, revised, 26)
	access("readWrite")
	access("refuse", false)
	if !bytes.Equal(revised, read()) {
		t.Fatal("不应撤销已被手工修改的读写列表")
	}
	if saveTraeConfig(path, config, original) == nil || !bytes.Equal(revised, read()) {
		t.Fatal("并发更新后不应写回过期配置")
	}
	for _, tc := range []struct{ rule, state string }{
		{`{"readWrite":["~/.trae-cn/memodock"]}`, "readWrite"},
		{`{"readOnly":["~/.trae-cn"]}`, "readOnly"},
		{`{"readOnly":["~/.trae-cn/memodock"]}`, "readOnly"},
		{`{"readOnly":["$HOME/.trae-cn"]}`, "readOnly"},
		{`{"readOnly":["$UNSET_TRAE_TEST_PATH/logs"]}`, "refuse"},
		{`{"readWrite":null}`, "refuse"},
		{`{"readOnly":[false]}`, "refuse"},
		{`null`, "refuse"},
		{`{`, "refuse"},
	} {
		body := []byte(`{"resourceAuthorization":{"filesystem":` + tc.rule + `}}`)
		writeCollectFixture(t, path, body, 30)
		access(tc.state)
		access("refuse", false)
		if tc.state == "readWrite" {
			access("readWrite", true)
		} else {
			access("refuse", true)
		}
		if !bytes.Equal(body, read()) {
			t.Fatal("不应覆盖已有授权、只读限制或异常配置")
		}
	}
	if runtime.GOOS == "darwin" {
		writeCollectFixture(t, path, original, 40)
		if err := os.Rename(dir, dir+"-other"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(dir+"-other", dir); err != nil {
			t.Fatal(err)
		}
		access("refuse", true)
		if !bytes.Equal(original, read()) {
			t.Fatal("不能授权链接指向的其他目录")
		}
	}
}

// 用发行包和宿主默认解释器执行配置中的命令，覆盖路径引用、标准输入及关闭后的行为。
func TestTraePackagedHook(t *testing.T) {
	exe := os.Getenv("MEMODOCK_TEST_APP")
	if exe == "" {
		t.Skip("需要已打包的桌面程序")
	}
	s, _, home := nativeFixture(t)
	if runtime.GOOS == "windows" {
		// 用带空格和括号的安装路径执行生成的 PowerShell 命令。
		installed := filepath.Join(home, "Program Files (x86)", "MemoDock", "MemoDock.exe")
		if err := os.MkdirAll(filepath.Dir(installed), 0700); err != nil {
			t.Fatal(err)
		}
		if err := copyUpgradeFile(exe, installed, ""); err != nil {
			t.Fatal(err)
		}
		exe = installed
	}
	s.exe = exe
	data := filepath.Join(home, "desktop")
	t.Setenv("MEMODOCK_DATA_DIR", data)
	if _, err := s.invoke(t.Context(), "traeCapture", []any{true}, nil); err != nil {
		t.Fatal(err)
	}
	config, dir, err := traePaths()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(config)
	var settings M
	if err != nil || json.Unmarshal(b, &settings) != nil {
		t.Fatal("无法读取钩子", err)
	}
	for _, name := range []string{"UserPromptSubmit", "Stop", "Stop"} {
		groups := maps(obj(settings["hooks"])[name])
		command := str(maps(groups[0]["hooks"])[0]["command"])
		if command != traeCommand(exe) {
			t.Fatal("命令与本机程序不符")
		}
		cmd := exec.CommandContext(t.Context(), "/bin/bash", "--noprofile", "--norc", "-c", command)
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", command)
		}
		cmd.Dir = home
		event := jsonText(M{"session_id": "Atlas", "hook_event_name": name, "cwd": home, "prompt": "离线地图", "last_assistant_message": "保存瓦片"})
		if name == "Stop" {
			event = "\ufeff" + event
		}
		cmd.Stdin = strings.NewReader(event)
		if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("本机命令异常 %v, 输出长度 %d", err, len(out))
		}
		if name == "UserPromptSubmit" {
			t.Run("ReadOnly", func(t *testing.T) {
				path := filepath.Join(dir, hash("Atlas")+".jsonl")
				if err := os.Chmod(path, 0400); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := os.Chmod(path, 0600); err != nil {
						t.Error(err)
					}
				}()
				blocked := exec.CommandContext(t.Context(), exe, TraeHookFlag)
				var diagnostic bytes.Buffer
				blocked.Stderr = &diagnostic
				blocked.Stdin = strings.NewReader(event)
				out, err := blocked.Output()
				if err != nil || len(out) > 0 {
					t.Fatal("收录失败不应向智能体发送提示或指令", err)
				}
				if !strings.Contains(diagnostic.String(), "Permission denied") || strings.Contains(diagnostic.String(), "Atlas") ||
					strings.Contains(diagnostic.String(), "离线地图") || strings.Contains(diagnostic.String(), home) {
					t.Fatal("授权提示缺失或含有会话、正文、个人路径")
				}
			})
		}
		if name == "Stop" {
			if _, err := s.invoke(t.Context(), "traeCapture", []any{false}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	log, err := os.ReadFile(filepath.Join(dir, hash("Atlas")+".jsonl"))
	c := collectChat{agent: "trae_cn"}
	if err != nil || c.parse(log) != nil || len(c.messages) != 2 || c.messages[0]["content"] != "离线地图" || c.messages[1]["content"] != "保存瓦片" {
		t.Fatal("命令写入的消息数量或内容不符", err)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatal("钩子不应启动桌面服务")
	}
	for _, want := range []int{1, 0} {
		report, err := s.Sync("trae_cn", s.Config())
		if err != nil || report["totalSynced"] != want {
			t.Fatal("打包程序产生的问答无法同步或重复入库", err, report)
		}
	}
	detail, err := s.Conversation(StableID("trae_cn", hash("Atlas")))
	rows := maps(detail["messages"])
	if err != nil || len(rows) != 2 || rows[0]["role"] != "user" || rows[1]["role"] != "assistant" || detail["workspaceCwd"] != home {
		t.Fatal("同步后的角色、条数或项目目录不符", err)
	}
}

func TestTraeHistory(t *testing.T) {
	s, _, _ := nativeFixture(t)
	roots, err := collectRoots()
	if err != nil {
		t.Fatal(err)
	}
	path := roots["trae_cn"][2]
	raw := []byte("protected database")
	writeCollectFixture(t, path, raw, 90)
	status, err := s.Detect()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, source := range status {
		if source["agent"] == "trae_cn" {
			found = source["exists"] == true && source["detectedFiles"] == 0 && source["rootPath"] == roots["trae_cn"][0]
		}
	}
	if !found {
		t.Fatal("没有识别Trae CN或错误读取了受保护的会话库")
	}
	md := "\ufeff# 离线地图\r\n\r\n**用户**：怎么离线？\n\n## Trae CN\n例子\n\x60\x60\x60console\nUser: demo\n\x60\x60\x60\n\nUser: 继续\n**Assistant:** 缓存"
	preview, err := s.agentPreview("traePreview", "Atlas.md", base64.StdEncoding.EncodeToString([]byte(md)))
	if err != nil || preview["format"] != "Trae CN · 4" {
		t.Fatal("历史消息格式错误", err)
	}
	conv := maps(obj(preview["archive"])["conversations"])[0]
	rows := maps(conv["messages"])
	if preview["conversationId"] != StableID("trae_cn", str(conv["externalId"])) || conv["title"] != "离线地图" || rows[0]["content"] != "怎么离线？" || rows[1]["role"] != "assistant" ||
		!strings.Contains(str(rows[1]["content"]), "User: demo") || rows[3]["content"] != "缓存" {
		t.Fatal("角色或代码块识别错误", rows)
	}
	writeCollectFixture(t, filepath.Join(roots["trae_cn"][0], "offline.md"), []byte(md), 91)
	report, err := s.Sync("trae_cn", s.Config())
	if err != nil || report["totalSynced"] != 1 {
		t.Fatal(report, err)
	}
	if stored, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, stored) {
		t.Fatal("历史数据库发生变化", err)
	}
	if _, err := s.agentPreview("traePreview", "empty.md", ""); err == nil {
		t.Fatal("空文件不应导入")
	}
	c := collectChat{agent: "trae_cn", path: "text.md"}
	if err := c.parse([]byte("一段无法分出角色的原文")); err != nil || len(c.messages) != 1 || c.messages[0]["content"] != "一段无法分出角色的原文" {
		t.Fatal("无法识别角色时未保留原文", err)
	}
}
