package main

import (
	"net/url"
	"path/filepath"

	"golang.org/x/sys/windows"
)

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

// Viva 的网页入口不接受本机应用协议，交给 Windows 已登记的处理程序。
func openAgentLink(link string) bool {
	return openRegisteredApp(link) == nil
}

func openProjectApp(target, cwd string) bool {
	switch target {
	case "deepseek_harness":
		return openRegisteredApp("dsh://") == nil
	case "qwen_work":
		return openRegisteredApp("qwenwork-cn://") == nil
	case "trae_cn":
		return openRegisteredApp("trae-cn://") == nil
	case "cursor":
		path := &url.URL{Scheme: "cursor", Host: "file", Path: "/" + filepath.ToSlash(cwd)}
		return openRegisteredApp(path.String()) == nil
	}
	return false
}
