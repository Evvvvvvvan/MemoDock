package main

import (
	"memodock/desktop/internal/bundle"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestCustomTitlebarLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		m := &model{palette: ui.LightTheme(), icons: map[string]gfx.Bitmap{}}
		logoPath := "../assets/icon.png"
		if bundle.Embedded {
			logoPath = "Resources/icon.png"
		}
		if err := m.loadLogo(logoPath); err != nil || m.icons["memodock"].Width == 0 {
			t.Fatalf("could not load the titlebar logo: %v", err)
		}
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
		config := m.styleWindow(app.Config{
			Title: "MemoDock", Width: minWindowWidth, Height: minWindowHeight,
		})
		if config.ClearColor != appColor(m.palette.Background) || config.WindowBorderColor == nil {
			t.Fatal("native window did not get the application's background and border colors")
		}
		canvas := new(gfx.Canvas)
		driver, err := app.NewDriver(desktop.Configure(page, config), canvas)
		if err != nil {
			t.Fatal(err)
		}
		check := func() {
			t.Helper()
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			var title, logo, move, action bool
			var logoBounds gfx.Rect
			for _, image := range canvas.Images() {
				if image.Bitmap.ID == m.icons["memodock"].ID {
					logo, logoBounds = true, image.Bounds
					if image.Bounds.X < leading || image.Bounds.Right() > minWindowWidth-trailing || image.Bounds.Y < 0 || image.Bounds.Bottom() > titlebarHeight || image.Bounds.Width != 16 || image.Bounds.Height != 16 {
						t.Fatalf("logo is misplaced or overlaps window controls: %+v", image.Bounds)
					}
				}
			}
			for _, text := range driver.Snapshot().Texts {
				if text.Value == "MemoDock" {
					title = true
					if text.Bounds.X < leading || text.Bounds.Right() > minWindowWidth-trailing || text.Bounds.Y >= titlebarHeight {
						t.Fatalf("title overlaps window controls: %+v, insets %v %v", text.Bounds, leading, trailing)
					}
					if !logo || text.Bounds.X < logoBounds.Right()+8 {
						t.Fatal("title overlaps the logo")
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
			if !title || !logo || !move || !action || !clicked {
				t.Fatalf("title=%t logo=%t move=%t action=%t clicked=%t", title, logo, move, action, clicked)
			}
			if config.WindowBorderColor() != appColor(m.palette.Border) {
				t.Fatal("native border did not follow the application theme")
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
