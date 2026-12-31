package main

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// 仅在主线程上访问宿主状态。工作区脚本不能直接调用进程管理和后台设置方法。
const sidebarWidth = 216

func openPath(value string, external bool) bool {
	if strings.ContainsRune(value, 0) {
		return false
	}
	if external {
		u, err := url.Parse(value)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return false
		}
	} else if !filepath.IsAbs(value) {
		return false
	}
	return openTarget(value, external)
}

// Windows在打开资源管理器时可能派发窗口消息。先结束当前页面构建，再在主线程执行系统操作。
func (m *model) openAfterLayout(value string, external bool, failure string) {
	if !m.delivery.Post(func() {
		if !openPath(value, external) {
			m.notice(failure)
		}
	}) {
		m.notice(failure)
	}
}

func (m *model) revealAfterLayout(path, failure string) {
	m.post(func() {
		if !revealPath(path) {
			m.notice(failure)
		}
	})
}

func revealPath(path string) bool { return app.RevealPath(path) == nil }

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m *model) windowsShortcuts() {
	for _, key := range [...]struct {
		modifiers gfx.Modifiers
		key       string
		tag       int
	}{
		{ui.Ctrl, "1", 1}, {ui.Ctrl, "k", 2}, {ui.Ctrl | ui.Shift, "s", 3},
		{ui.Ctrl, ",", 4}, {ui.Ctrl, "r", 5}, {0, "f5", 5},
		{ui.Ctrl, "0", 6}, {ui.Ctrl, "=", 7}, {ui.Ctrl | ui.Shift, "+", 7},
		{ui.Ctrl, "-", 8}, {ui.Ctrl, "f", 10}, {0, "escape", 11},
	} {
		if ui.Shortcut(key.modifiers, key.key) {
			m.menuAction(key.tag)
		}
	}
}

// Viva 在文本框获得焦点时跳过无修饰键的快捷键，窗口只接收控件未处理的按键。
func (m *model) windowsKey(e gfx.KeyEvent) gfx.EventResult {
	if e.Key != gfx.KeyEscape || e.Release || e.Modifiers != 0 {
		return gfx.EventResult{}
	}
	if m.themeOpen {
		m.themeOpen = false
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if m.pane == "commands" || m.relayState.device != nil || m.pane == "" && m.reading.panel == "find" {
		m.menuAction(11)
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (m *model) menuAction(tag int) {
	switch tag {
	case 1:
		m.choose("", false)
		m.window.Show()
	case 2:
		m.openView("commands", "")
	case 3:
		m.sync()
	case 4:
		m.openView("settings", "")
	case 5:
		m.refresh()
		switch m.pane {
		case "agents", "settings", "mcp", "webpair":
			m.adminReload()
		case "relay":
			m.relayChanged()
		case "commands":
			m.commandSearch("")
		}
	case 6, 7, 8:
		delta := map[int]int{6: 0, 7: 1, 8: -1}[tag]
		m.zoom = max(-3, min(7, m.zoom+delta))
		if delta == 0 {
			m.zoom = 0
		}
	case 9:
		m.refreshConfig()
	case 10:
		if m.pane == "" {
			m.findReader()
		}
	case 11:
		if m.attachmentPreview.ID != "" || m.pane != "" || !m.exitReader() {
			m.goBack()
		}
	}
	m.wake.Invalidate()
}

func (m *model) pickFile(title string, done func(string))   { m.pick(0, title, done) }
func (m *model) pickFolder(title string, done func(string)) { m.pick(1, title, done) }
func (m *model) pick(kind int, title string, done func(string)) {
	m.post(func() {
		if path := panel(kind, title); path != "" {
			done(path)
		}
	})
}
