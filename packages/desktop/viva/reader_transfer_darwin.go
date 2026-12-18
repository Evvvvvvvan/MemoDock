package main

import "os/exec"

func openCodexThread(id string) error {
	return exec.Command("/usr/bin/open", "-b", "com.openai.codex", "codex://threads/"+id).Run()
}

func openAntigravity() error {
	return exec.Command("/usr/bin/open", "-b", "com.google.antigravity").Run()
}
