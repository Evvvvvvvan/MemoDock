package main

import (
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestCommandPreview(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	useEnglish.Store(true)
	m := &model{pane: "commands"}
	m.command = "atlas"
	m.commands = []summary{
		{Title: strings.Repeat("Offline maps ", 20), Platform: "DeepSeek Harness", Snippet: "附件命中：atlas.txt", MatchedField: "attachment"},
		{Title: "Notes", Snippet: "附件命中：atlas.txt", MatchedField: "content"},
		{Title: "Atlas", Snippet: "Atlas · Route preview", MatchedField: "title"},
	}
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: minWindowWidth, Height: minWindowHeight, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	snap := driver.Snapshot()
	for i, want := range []string{"Attachment: atlas.txt", "附件命中：atlas.txt", "Route preview"} {
		var row, preview gfx.Rect
		for _, h := range snap.Hits {
			if !h.IsLabel && h.Label == m.commands[i].Title {
				row = h.Bounds
			}
		}
		for _, text := range snap.Texts {
			if text.Value == want {
				preview = text.Bounds
			}
		}
		if row.Height != commandRowHeight || preview.Width <= 0 || preview.Y < row.Y || preview.Y+preview.Height > row.Y+row.Height {
			t.Fatalf("命中摘要缺失或超出结果行 %q %+v %+v", want, row, preview)
		}
	}
	m.command, m.query = "", "列表搜索"
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	for _, text := range driver.Snapshot().Texts {
		if strings.Contains(text.Value, "atlas.txt") {
			t.Fatal("最近对话不应沿用上次命中摘要")
		}
	}
}
