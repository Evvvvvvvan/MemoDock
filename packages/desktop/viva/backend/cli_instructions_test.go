package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeCLIInstruction(t *testing.T) {
	// Fresh empty file
	got, had, err := MergeCLIInstruction("", true)
	if err != nil || had || !strings.Contains(got, cliInstructionStart) || !strings.Contains(got, cliInstructionEnd) {
		t.Fatalf("fresh install: had=%v err=%v got=%q", had, err, got)
	}
	// Idempotent re-install
	again, had, err := MergeCLIInstruction(got, true)
	if err != nil || !had || again != got {
		t.Fatalf("idempotent install: had=%v err=%v again=%q", had, err, again)
	}
	// Clean removal of standalone block leaves empty content
	removed, had, err := MergeCLIInstruction(got, false)
	if err != nil || !had || removed != "" {
		t.Fatalf("remove standalone: had=%v err=%v removed=%q", had, err, removed)
	}

	// Preserves surrounding user instructions untouched
	userDoc := "# My Global Rules\n\n- Always write concise code.\n"
	withBlock, had, err := MergeCLIInstruction(userDoc, true)
	if err != nil || had {
		t.Fatalf("append block: had=%v err=%v", had, err)
	}
	if !strings.HasPrefix(withBlock, userDoc+"\n"+cliInstructionStart) {
		t.Fatalf("user content altered: %q", withBlock)
	}
	restored, had, err := MergeCLIInstruction(withBlock, false)
	if err != nil || !had || restored != userDoc {
		t.Fatalf("restore user content: had=%v err=%v restored=%q", had, err, restored)
	}

	// Malformed or duplicated markers are rejected
	for _, bad := range []string{
		cliInstructionStart + "\nmissing end\n",
		"orphan end\n" + cliInstructionEnd + "\n",
		cliInstructionStart + "\na\n" + cliInstructionEnd + "\n" + cliInstructionStart + "\nb\n" + cliInstructionEnd + "\n",
	} {
		if _, _, err := MergeCLIInstruction(bad, true); err == nil {
			t.Fatalf("expected error for malformed markers: %q", bad)
		}
		if _, _, err := MergeCLIInstruction(bad, false); err == nil {
			t.Fatalf("expected remove error for malformed markers: %q", bad)
		}
	}
}

func TestCLIInstructionApplyAndBackup(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	// No client directories exist yet -> empty list and Apply refuses to create hidden dirs.
	targets, err := CLIInstructionTargets()
	if err != nil || len(targets) != 0 {
		t.Fatalf("expected empty targets, got %v err=%v", targets, err)
	}
	if _, err := applyTestInstruction(t, "codex", true); err == nil {
		t.Fatal("should refuse to create missing client config dir")
	}

	// Create Codex and Claude Code directories; Gemini & OpenCode remain absent.
	codexDir := filepath.Join(home, ".codex")
	claudeDir := filepath.Join(home, ".claude")
	for _, dir := range []string{codexDir, claudeDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	claudeFile := filepath.Join(claudeDir, "CLAUDE.md")
	originalClaude := "# Personal Claude Instructions\n\nKeep answers brief.\n"
	if err := os.WriteFile(claudeFile, []byte(originalClaude), 0600); err != nil {
		t.Fatal(err)
	}

	targets, err = CLIInstructionTargets()
	if err != nil || len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %+v err=%v", targets, err)
	}

	// Dry-run preview must not modify disk.
	preview, err := ApplyCLIInstruction("claude_code", true, nil)
	if err != nil || !preview.DryRun || !preview.Changed || preview.Path != claudeFile {
		t.Fatalf("preview failed: %+v err=%v", preview, err)
	}
	if raw, err := os.ReadFile(claudeFile); err != nil || string(raw) != originalClaude {
		t.Fatalf("dry run modified file: %v %q", err, string(raw))
	}

	// Apply to existing CLAUDE.md creates backup and preserves user content.
	applied, err := ApplyCLIInstruction("claude_code", true, &preview)
	if err != nil || applied.DryRun || !applied.Changed || applied.BackupPath != claudeFile+".bak" {
		t.Fatalf("apply claude failed: %+v err=%v", applied, err)
	}
	if bak, err := os.ReadFile(applied.BackupPath); err != nil || string(bak) != originalClaude {
		t.Fatalf("backup mismatch: %v %q", err, string(bak))
	}
	if raw, err := os.ReadFile(claudeFile); err != nil || !strings.Contains(string(raw), originalClaude) || !strings.Contains(string(raw), cliInstructionStart) {
		t.Fatalf("written claude file unexpected: %v %q", err, string(raw))
	}

	// Remove restores original user content exactly.
	removed, err := applyTestInstruction(t, "claude_code", false)
	if err != nil || !removed.Changed {
		t.Fatalf("remove claude failed: %+v err=%v", removed, err)
	}
	if raw, err := os.ReadFile(claudeFile); err != nil || string(raw) != originalClaude {
		t.Fatalf("claude file not restored: %v %q", err, string(raw))
	}

	// Apply to fresh Codex AGENTS.md creates file, and removal deletes the empty file.
	codexFile := filepath.Join(codexDir, "AGENTS.md")
	appliedCodex, err := applyTestInstruction(t, "codex", true)
	if err != nil || !appliedCodex.Changed || appliedCodex.BackupPath != "" {
		t.Fatalf("apply codex failed: %+v err=%v", appliedCodex, err)
	}
	if _, err := os.Stat(codexFile); err != nil {
		t.Fatalf("codex AGENTS.md not created: %v", err)
	}
	if _, err := applyTestInstruction(t, "codex", false); err != nil {
		t.Fatalf("remove codex failed: %v", err)
	}
	if _, err := os.Lstat(codexFile); !os.IsNotExist(err) {
		t.Fatalf("empty AGENTS.md should be removed after stripping only block, err=%v", err)
	}

	// Custom CODEX_HOME override is honored cleanly.
	customCodex := filepath.Join(home, "custom-codex")
	if err := os.MkdirAll(customCodex, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", customCodex)
	targets, err = CLIInstructionTargets()
	if err != nil {
		t.Fatal(err)
	}
	foundCustom := false
	for _, item := range targets {
		if item.ID == "codex" && item.Path == filepath.Join(customCodex, "AGENTS.md") {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("expected custom CODEX_HOME target, got %+v", targets)
	}
}

func TestCLIInstructionExactRoundTrip(t *testing.T) {
	for _, raw := range []string{"# Rules", "A \t\r\nB \r\n\r\n", "  \n  ", "\ufeff# 项目\n", "\n\n"} {
		added, _, err := MergeCLIInstruction(raw, true)
		if err != nil || !strings.HasPrefix(added, raw) {
			t.Fatalf("声明写入改变了原文 %q: %v", raw, err)
		}
		again, found, err := MergeCLIInstruction(added, true)
		if err != nil || !found || again != added {
			t.Fatalf("重复添加改变了正文 %q: %v", raw, err)
		}
		restored, found, err := MergeCLIInstruction(added, false)
		if err != nil || !found || restored != raw {
			t.Fatalf("原文 %q 移除后为 %q: %v", raw, restored, err)
		}
	}
	if _, _, err := MergeCLIInstruction(strings.Repeat("x", cliInstructionMaxSize), true); err == nil {
		t.Fatal("写入后的文件超限，将无法再移除声明")
	}
}

func TestCLIInstructionBackupConflict(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	path := filepath.Join(dir, "AGENTS.md")
	for file, data := range map[string]string{path: "user rules", path + ".bak": "original backup"} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := applyTestInstruction(t, "codex", true)
	if err != nil {
		t.Fatal(err)
	}
	if result.BackupPath == path+".bak" {
		t.Fatal("不应覆盖原有备份")
	}
	for file, data := range map[string]string{path + ".bak": "original backup", result.BackupPath: "user rules"} {
		if raw, err := os.ReadFile(file); err != nil || string(raw) != data {
			t.Fatalf("备份没有保留 %s: %v", file, err)
		}
	}
}

func applyTestInstruction(t *testing.T, id string, add bool) (CLIInstructionChange, error) {
	t.Helper()
	preview, err := ApplyCLIInstruction(id, add, nil)
	if err != nil {
		return CLIInstructionChange{}, err
	}
	return ApplyCLIInstruction(id, add, &preview)
}

func TestCLIInstructionStalePreview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	path := filepath.Join(dir, "AGENTS.md")
	preview, err := ApplyCLIInstruction("codex", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("other rules"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ApplyCLIInstruction("codex", true, &preview); err != errInstructionChanged {
		t.Fatal("应拒绝过期预览", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "other rules" {
		t.Fatal("必须保留新文件", err)
	}
	if _, err := os.Lstat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("取消写入时不应创建备份", err)
	}
}
