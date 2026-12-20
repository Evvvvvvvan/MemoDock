package main

import "golang.org/x/sys/windows"

// 仅在用户点击后，把本地会话编号交给已注册的 Codex 协议处理程序。
func openCodexThread(id string) error {
	return openRegisteredApp("codex://threads/" + id)
}

func openClaudeSession(id string) error {
	return openRegisteredApp("claude://claude.ai/epitaxy/" + id)
}

func openAntigravity() error {
	return openRegisteredApp("antigravity://")
}

func openRegisteredApp(target string) error {
	uri, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, uri, nil, nil, windows.SW_SHOWNORMAL)
}
