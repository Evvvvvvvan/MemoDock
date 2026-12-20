package main

import "os/exec"

func openCodexThread(id string) error {
	return exec.Command("/usr/bin/open", "-b", "com.openai.codex", "codex://threads/"+id).Run()
}

func openClaudeSession(id string) error {
	return exec.Command("/usr/bin/open", "-b", "com.anthropic.claudefordesktop", "claude://claude.ai/epitaxy/"+id).Run()
}

func openAntigravity() error {
	return exec.Command("/usr/bin/open", "-b", "com.google.antigravity").Run()
}
