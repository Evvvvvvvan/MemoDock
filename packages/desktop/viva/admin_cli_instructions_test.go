package main

import (
	"memodock/desktop/backend"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIInstructionUIState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0700); err != nil {
		t.Fatal(err)
	}
	var uiState cliInstructionUI
	uiState.refresh()
	if !uiState.loaded || uiState.err != "" || len(uiState.targets) != 1 || uiState.targets[0].ID != "codex" || uiState.anyInstalled() {
		t.Fatalf("unexpected initial state: %+v", uiState)
	}
	preview, err := backend.ApplyCLIInstruction("codex", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.ApplyCLIInstruction("codex", true, &preview); err != nil {
		t.Fatal(err)
	}
	uiState.refresh()
	if !uiState.anyInstalled() || !uiState.targets[0].Installed {
		t.Fatalf("expected installed state after apply: %+v", uiState)
	}
	preview, err = backend.ApplyCLIInstruction("codex", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.ApplyCLIInstruction("codex", false, &preview); err != nil {
		t.Fatal(err)
	}
	uiState.refresh()
	if uiState.anyInstalled() {
		t.Fatalf("expected clean state after remove: %+v", uiState)
	}

	// Verify all new UI strings have English translations.
	defer useEnglish.Store(useEnglish.Load())
	useEnglish.Store(true)
	for _, zh := range []string{
		"全局 AI 指令",
		"在已检测到的客户端全局指令文件中写入简短声明，让 AI 自动知道可调用 memodock。",
		"未检测到 Codex、Claude Code、Gemini CLI 或 OpenCode 配置目录。",
		"  ·  已注入",
		"注入声明…",
		"移除声明…",
		"复制声明",
		"注入 %s 全局指令？",
		"移除 %s 中的 MemoDock 声明？",
		"仅写入受标记块隔离的 MemoDock CLI 简短声明，现有内容会先备份。",
		"仅移除受标记块隔离的 MemoDock CLI 声明，保留其余自定义内容并先备份。",
		"已注入 %s 全局指令",
		"已移除 %s 中的 MemoDock 声明",
		"没有可移除的声明块",
		"原文件备份  ",
	} {
		if tr(zh) == zh {
			t.Errorf("缺少英文翻译: %q", zh)
		}
	}
}
