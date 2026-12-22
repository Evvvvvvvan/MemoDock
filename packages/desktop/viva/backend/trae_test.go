package backend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestTraeCapture(t *testing.T) {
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
	original := []byte(`{"version":1,"seq":9223372036854775807,"hooks":{"Stop":[{"matcher":"Atlas","hooks":[{"type":"command","command":"existing"}]}]}}`)
	writeCollectFixture(t, path, original, 10)
	for range 2 {
		if active, err := traeHookConfig(s.exe, &on); err != nil || !active {
			t.Fatal("未能启用", err)
		}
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
	if conv["title"] != "离线地图" || rows[0]["content"] != "怎么离线？" || rows[1]["role"] != "assistant" ||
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
