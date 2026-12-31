package main

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestTitlebarNavigation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		for _, compact := range []bool{false, true} {
			m := &model{ctx: t.Context(), connected: make(chan struct{}), compact: compact, delivery: new(app.Delivery), icons: map[string]gfx.Bitmap{}, requests: make(chan []byte, 128), pending: map[int64]callback{}}
			m.sidebarSplit.Pos = 216
			m.loadSymbols()
			m.setTheme("light")
			page := ui.NewPage(ui.PageConfig{View: m.page, Theme: &m.palette})
			driver, err := app.NewDriver(desktop.Configure(page, m.styleWindow(app.Config{Width: minWindowWidth, Height: minWindowHeight, Delivery: m.delivery, Invalidator: &m.wake})), nil)
			if err != nil {
				t.Fatal(err)
			}
			paint := func() {
				t.Helper()
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
			}
			find := func(label string) gfx.Rect {
				t.Helper()
				paint()
				var bounds gfx.Rect
				count := 0
				for _, h := range driver.Snapshot().Hits {
					if h.IsLabel || h.Backdrop || h.Label != tr(label) {
						continue
					}
					if h.Bounds.Y >= titlebarHeight && h.Bounds.X < m.sidebarWidth() {
						t.Fatal("navigation still occupies sidebar", label, h.Bounds)
					}
					if h.Bounds.Y < titlebarHeight {
						bounds = h.Bounds
						count++
						if bounds.X < minWindowWidth/2 || bounds.Y < 0 || bounds.Bottom() > titlebarHeight || bounds.Width != 28 || bounds.Height != 28 {
							t.Fatal("invalid titlebar action bounds", label, bounds)
						}
						if runtime.GOOS == "windows" && bounds.Right() > minWindowWidth-3*app.WindowControlWidth {
							t.Fatal("navigation overlaps window controls")
						}
					}
				}
				if count != 1 {
					t.Fatalf("expected one titlebar action %s, got %d", label, count)
				}
				return bounds
			}
			click := func(label string) {
				t.Helper()
				r := find(label)
				if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
					t.Fatal(err)
				}
				paint()
			}
			imports, devices, settings := find("导入与同步"), find("设备互联"), find("数据与设置")
			if imports.Right() >= devices.X || devices.Right() >= settings.X {
				t.Fatal("titlebar navigation is not ordered or has overlapping actions")
			}
			click("导入与同步")
			if m.pane != "import" {
				t.Fatal("import action did not navigate")
			}
			m.pane = "agents"
			click("导入与同步")
			if m.pane != "agents" {
				t.Fatal("repeated import action reset the current subpage")
			}
			click("数据与设置")
			if m.pane != "settings" {
				t.Fatal("settings action did not navigate")
			}
			m.pane = "mcp"
			click("数据与设置")
			if m.pane != "mcp" {
				t.Fatal("repeated settings action reset MCP")
			}
			click("设备互联")
			if m.pane != "device" || m.relayState.device == nil {
				t.Fatal("device action did not navigate")
			}
			device := m.relayState.device
			click("设备互联")
			if m.relayState.device != device {
				t.Fatal("repeated device action recreated the current device panel")
			}
			driver.Close()
		}
	}
}

func TestTitlebarNavigationIconsFollowTheme(t *testing.T) {
	m := &model{icons: map[string]gfx.Bitmap{}}
	m.setTheme("light")
	shape := []byte{1, 2, 3, 255, 4, 5, 6, 128}
	m.icons["tool:gearshape"] = gfx.Bitmap{Pix: append([]byte(nil), shape...), Width: 2, Height: 1, Stride: 8}
	check := func(label string, active bool, color ui.Color) {
		t.Helper()
		icon := m.titlebarSymbol("gearshape", active)
		if icon.Bitmap == nil {
			t.Fatalf("%s icon is missing", label)
		}
		for i := 0; i < len(shape); i += 4 {
			alpha := float32(shape[i+3])
			want := [3]byte{byte(color.Blue * alpha), byte(color.Green * alpha), byte(color.Red * alpha)}
			got := icon.Bitmap.Pix[i : i+4]
			if got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != shape[i+3] {
				t.Fatalf("%s icon changed shape or tint: got %v want %v alpha %d", label, got, want, shape[i+3])
			}
		}
	}
	check("resting", false, m.palette.Foreground)
	check("active", true, m.palette.Info)
	m.setTheme("dark")
	check("dark resting", false, m.palette.Foreground)
	check("dark active", true, m.palette.Info)
}
