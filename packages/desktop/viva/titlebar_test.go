package main

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestCustomTitlebarLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		m := &model{palette: ui.LightTheme()}
		var clicked bool
		var leading, trailing float32
		page := ui.NewPage(ui.PageConfig{Theme: &m.palette, View: func() {
			leading, trailing = ui.TitlebarInsets()
			ui.Column().Fill().Children(func() {
				m.titlebar()
				ui.Column().FillWidth().Height(0).Grow(1).Children(func() {
					if ui.Button("Synthetic action").Clicked() {
						clicked = true
					}
				})
			})
		}})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{
			Title: "MemoDock", Width: minWindowWidth, Height: minWindowHeight,
			WindowMode: app.WindowCustomTitlebar, TitlebarHeight: titlebarHeight, WindowControls: m.windowControls,
		}), nil)
		if err != nil {
			t.Fatal(err)
		}
		check := func() {
			t.Helper()
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			var title, move, action bool
			for _, text := range driver.Snapshot().Texts {
				if text.Value == "MemoDock" {
					title = true
					if text.Bounds.X < leading || text.Bounds.Right() > minWindowWidth-trailing || text.Bounds.Y >= titlebarHeight {
						t.Fatalf("title overlaps window controls: %+v, insets %v %v", text.Bounds, leading, trailing)
					}
				}
			}
			for _, hit := range driver.Snapshot().Hits {
				if hit.MovesWindow {
					move = true
					if hit.Bounds.Y != 0 || hit.Bounds.Height != titlebarHeight {
						t.Fatalf("move region escapes the titlebar: %+v", hit.Bounds)
					}
				}
				if hit.Label == "Synthetic action" {
					action = true
					if hit.Bounds.Y < titlebarHeight {
						t.Fatalf("content overlaps the titlebar: %+v", hit.Bounds)
					}
					if !clicked {
						if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			if !title || !move || !action || !clicked {
				t.Fatalf("title=%t move=%t action=%t clicked=%t", title, move, action, clicked)
			}
		}
		check()
		m.palette = ui.DarkTheme()
		check()
		if got := m.windowControls(); got.Foreground != m.palette.Foreground || got.CloseName != tr("关闭窗口") {
			t.Fatal("window controls did not follow the theme/language")
		}
		driver.Close()
	}
}
