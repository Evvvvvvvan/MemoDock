package main

import (
	"memodock/desktop/backend"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestWorkspaceControls(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MEMODOCK_DATA_DIR", "")
	location, e := backend.OpenLocation()
	if e != nil {
		t.Fatal(e)
	}
	defer location.Close()
	for _, en := range []bool{false, true} {
		useEnglish.Store(en)
		m := relayFixture(t)
		m.location = location
		m.service.DataDir = filepath.Join(home, "MemoDock")
		location.Previous = []string{filepath.Join(home, ".memodock")}
		for _, c := range []struct {
			label string
			view  func()
		}{
			{"更改目录…", func() { ui.Column().Fill().Children(m.dataDirectoryLine) }},
			{"打开旧目录", func() { ui.Column().Fill().Children(m.dataDirectoryLine) }},
			{"项目工作台", func() { ui.Row().Fill().Children(m.relayPage) }},
		} {
			page := ui.NewPage(ui.PageConfig{View: c.view})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 752, Height: 610}), nil)
			if err != nil {
				t.Fatal(err)
			}
			visible := false
			for _, h := range driver.Snapshot().Hits {
				if h.Label == tr(c.label) && !h.IsLabel && !h.Backdrop && h.Bounds.Width > 10 && h.Bounds.X >= 0 && h.Bounds.Right() <= 753 {
					visible = true
				}
			}
			driver.Close()
			if !visible {
				t.Errorf("最小窗口找不到%s", tr(c.label))
			}
		}
	}
}
