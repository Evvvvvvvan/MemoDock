package main

import (
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type themeResponse struct{ modes chan string }

func (r themeResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	var body map[string]string
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		return nil, err
	}
	r.modes <- req.Method + " " + req.URL.Path + " " + body["theme"]
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
}

func TestTitlebarThemePicker(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	useEnglish.Store(false)
	modes := make(chan string, 10)
	m := &model{ctx: t.Context(), delivery: new(app.Delivery), client: &http.Client{Transport: themeResponse{modes}}}
	m.service.APIBaseURL = "http://localhost"
	if err := m.loadLayout(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	m.setTheme("light")
	settings := false
	page := ui.NewPage(ui.PageConfig{Theme: &m.palette, View: func() {
		ui.Column().Fill().Children(func() {
			if settings {
				m.themeSettings(false)
			} else {
				m.titlebar()
				ui.Text("Synthetic content")
			}
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, m.styleWindow(app.Config{Width: 980, Height: 610, Delivery: m.delivery, Invalidator: &m.wake})), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		paint()
		for _, h := range driver.Snapshot().Hits {
			if !h.IsLabel && h.Label == label {
				if err := driver.Click(h.Bounds.X+h.Bounds.Width/2, h.Bounds.Y+h.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				paint()
				return
			}
		}
		t.Fatalf("missing control %q", label)
	}
	click("切换主题")
	if !m.themeOpen {
		t.Fatal("popover did not open")
	}
	for _, p := range themePresets {
		click(p.label)
		deadline := time.Now().Add(2 * time.Second)
		for m.colorScheme != p.id && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			paint()
		}
		if m.activeScheme() != p.id || !m.themeOpen {
			t.Fatalf("theme %s not applied or popover closed", p.id)
		}
		select {
		case got := <-modes:
			if got != "PATCH /api/config "+p.mode {
				t.Fatal(got)
			}
		default:
			t.Fatal("theme was not persisted through config API")
		}
		if p.id != "light" && p.id != "dark" && m.palette.Background != p.background {
			t.Fatal("scheme did not update surfaces")
		}
		if err := m.flushLayout(); err != nil {
			t.Fatal(err)
		}
		restored := &model{}
		if err := restored.loadLayout(strings.TrimSuffix(m.layout.path, "desktop-layout.json")); err != nil {
			t.Fatal(err)
		}
		restored.setTheme(p.mode)
		if restored.activeScheme() != p.id || restored.palette.Background != m.palette.Background {
			t.Fatal("scheme did not survive restart")
		}
	}
	click("跟随系统")
	deadline := time.Now().Add(2 * time.Second)
	for m.service.Theme != "system" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		paint()
	}
	if m.activeScheme() != "system" || m.colorScheme != "" {
		t.Fatal("system mode retained custom scheme")
	}
	if got := <-modes; got != "PATCH /api/config system" {
		t.Fatal(got)
	}
	m.chooseScheme("dark")
	m.chooseScheme("pine")
	m.chooseScheme("warm")
	deadline = time.Now().Add(2 * time.Second)
	for m.themePending && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		paint()
	}
	if m.activeScheme() != "warm" || m.themePending {
		t.Fatal("rapid picks did not keep the latest scheme")
	}
	for _, want := range []string{"PATCH /api/config dark", "PATCH /api/config light"} {
		select {
		case got := <-modes:
			if got != want {
				t.Fatal(got)
			}
		default:
			t.Fatal("missing serialized config write")
		}
	}
	click("切换主题")
	if m.themeOpen {
		t.Fatal("anchor did not toggle closed")
	}
	click("切换主题")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	paint()
	if m.themeOpen {
		t.Fatal("Escape did not close picker")
	}
	click("切换主题")
	if err := driver.Click(20, 250); err != nil {
		t.Fatal(err)
	}
	paint()
	if m.themeOpen {
		t.Fatal("outside click did not close picker")
	}
	click("切换主题")
	if err := driver.ClickButton(20, 250, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	paint()
	if m.themeOpen {
		t.Fatal("outside right click did not close picker")
	}
	m.pane, m.themeOpen = "commands", true
	if result := m.windowsKey(gfx.KeyEvent{Key: gfx.KeyEscape}); !result.Handled || m.themeOpen || m.pane != "commands" {
		t.Fatal("Escape dismissed the underlying page instead of the theme picker")
	}
	// The settings page renders the same schemes and switch, with no stale Choice.
	settings = true
	m.sidebarSplit.Pos = 300
	paint()
	for _, p := range themePresets {
		found := false
		for _, h := range driver.Snapshot().Hits {
			if !h.IsLabel && h.Label == p.label {
				found = true
				if h.Bounds.Width <= 0 || h.Bounds.X < -0.1 || h.Bounds.Right() > 980.1 {
					t.Fatal("settings tile escaped the window", h.Bounds)
				}
			}
		}
		if !found {
			t.Fatal("settings missing theme", p.id)
		}
	}
	for _, text := range driver.Snapshot().Texts {
		if strings.Contains(text.Value, "✓") {
			t.Fatal("theme labels still contain a textual checkmark")
		}
	}
	// Wide settings use a single row; narrow settings wrap to 3x2.
	for _, size := range []struct{ width, columns int }{{980, 3}, {1240, 6}} {
		if err := driver.Resize(size.width, 610); err != nil {
			t.Fatal(err)
		}
		paint()
		var top, secondTop float32
		for i, p := range themePresets {
			for _, h := range driver.Snapshot().Hits {
				if h.IsLabel || h.Label != p.label {
					continue
				}
				if i == 0 {
					top = h.Bounds.Y
				}
				if i == size.columns {
					secondTop = h.Bounds.Y
				}
				if h.Bounds.X < -0.1 || h.Bounds.Right() > float32(size.width)+0.1 || h.Bounds.Bottom() > 610.1 {
					t.Fatal("settings theme is clipped", h.Bounds)
				}
				if i < size.columns && h.Bounds.Y != top {
					t.Fatal("theme row is misaligned")
				}
			}
		}
		if size.columns == 3 && secondTop <= top {
			t.Fatal("narrow settings did not wrap the theme grid")
		}
	}
	click("跟随系统")
	deadline = time.Now().Add(2 * time.Second)
	for m.themePending && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		paint()
	}
	if m.activeScheme() != "system" {
		t.Fatal("settings switch did not enable following")
	}
	if got := <-modes; got != "PATCH /api/config system" {
		t.Fatal(got)
	}
	click("跟随系统")
	deadline = time.Now().Add(2 * time.Second)
	for m.themePending && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		paint()
	}
	if m.activeScheme() != "light" && m.activeScheme() != "dark" {
		t.Fatal("settings switch did not retain the current mode when disabled")
	}
	<-modes
	click("企业蓝")
	deadline = time.Now().Add(2 * time.Second)
	for m.themePending && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		paint()
	}
	if m.activeScheme() != "cobalt" {
		t.Fatal("settings tile did not apply the shared scheme")
	}
}
