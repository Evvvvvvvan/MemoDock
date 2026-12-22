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

func openAgentLink(link string) bool {
	return openTarget(link, true)
}

func openProjectApp(target, cwd string) bool {
	switch target {
	case "deepseek_harness":
		return exec.Command("/usr/bin/open", "-b", "com.deepseek.dsh").Run() == nil
	case "qwen_work":
		return exec.Command("/usr/bin/open", "-b", "cn.qwenwork.desktop.mac").Run() == nil
	case "trae_cn":
		return exec.Command("/usr/bin/open", "-b", "cn.trae.app").Run() == nil
	case "cursor":
		return exec.Command("/usr/bin/open", "-b", "com.todesktop.230313mzl4w4u92", cwd).Run() == nil
	}
	return false
}
