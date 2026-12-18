package main

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestWindowsShortcuts(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{}
	m.reader.ID = "conversation"
	page := ui.NewPage(ui.PageConfig{View: func() {
		m.windowsShortcuts()
		switch {
		case m.pane == "commands":
			ui.Row().Fill().Children(m.commandsPage)
		case m.reading.panel == "find":
			m.readerFind()
		default:
			ui.Row().Fill()
		}
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Invalidator: &m.wake, OnKey: m.windowsKey}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if ok, err := driver.ShortcutChord(ui.Ctrl, 'f'); err != nil || !ok || m.reading.panel != "find" {
		t.Fatalf("Ctrl+F未打开会话内查找 %v", err)
	}
	if driver.Snapshot().Editor == nil {
		t.Fatal("会话内查找框未获得焦点")
	}
	if err := driver.Key(gfx.KeyEscape, ui.Shift); err != nil || m.reading.panel != "find" {
		t.Fatalf("Shift+Escape不应关闭查找 %v", err)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil || m.reading.panel != "" {
		t.Fatalf("Escape未返回阅读 %v", err)
	}
	m.pane, m.commandFocus, m.commandPending = "commands", true, true
	if err := driver.Paint(); err != nil || driver.Snapshot().Editor == nil {
		t.Fatalf("快速命令输入框未获得焦点 %v", err)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil || m.pane != "" {
		t.Fatalf("检索期间Escape未关闭快速命令 %v", err)
	}
	if ok, err := driver.ShortcutChord(ui.Ctrl, '='); err != nil || !ok || m.zoom != 1 {
		t.Fatalf("Ctrl+=未放大 %v", err)
	}
}
