package main

import (
	"encoding/json"
	"memodock/desktop/backend"
	"testing"
	"unicode"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestProjectContextPanel(t *testing.T) {
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		m := relayFixture(t)
		r := &m.relayState
		m.pending, m.requests = map[int64]callback{}, make(chan []byte, 8)
		m.service.APIBaseURL = "http://127.0.0.1:43127"
		page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.relayPage) }})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 760, Height: 570}), nil)
		if err != nil {
			t.Fatal(err)
		}
		click := func(label string) {
			t.Helper()
			for _, h := range driver.Snapshot().Hits {
				if !h.IsLabel && h.Label == label && !h.Backdrop {
					b := h.Bounds
					if b.Width <= 0 || b.Height <= 0 || b.X < 0 || b.Y < 0 || b.X+b.Width > 761 || b.Y+b.Height > 571 {
						t.Fatal("项目控件越界", label, b)
					}
					if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
			t.Fatal("未找到控件", label)
		}
		click(tr("上下文"))
		if r.panel != "context" || !r.contextBusy {
			t.Fatal("没有请求当前项目")
		}
		data := backend.ProjectContext{ProjectID: backend.StableID("project", r.project), Automatic: true, Conversations: 2, Messages: 7, ReviewCount: 1, Hidden: 1,
			Folders: []string{r.project, "/another/very long folder name/service"},
			Items:   []backend.ContextItem{{ID: "x", Kind: "rule", Level: "automatic", Platform: "codex", ConversationID: "c1", Summary: "Continuous scrolling"}},
			Review:  []backend.ContextItem{{ID: "y", Kind: "fact", Level: "conflict", Summary: "Offline maps"}}}
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		m.dispatch(packet{ID: m.nextID, Result: raw})
		if r.contextBusy || r.context.Messages != 7 {
			t.Fatal("未显示上下文")
		}
		if err := driver.Resize(761, 570); err != nil {
			t.Fatal(err)
		}
		click(tr("需要核对") + " · 1")
		if r.contextTab != "需要核对" {
			t.Fatal("核对列表未切换")
		}
		click(tr("目录管理"))
		if r.contextTab != "目录管理" || len(r.context.Folders) != 2 {
			t.Fatal("项目目录未显示")
		}
		click(tr("接入Agent"))
		if english {
			for _, h := range driver.Snapshot().Hits {
				for _, c := range h.Label {
					if unicode.Is(unicode.Han, c) && h.Label != r.project {
						t.Error("未翻译的控件", h.Label)
						break
					}
				}
			}
		}
		click(tr("自动装载") + " · 1")
		click(tr("隐藏"))
		last := m.nextID
		click(tr("返回"))
		m.dispatch(packet{ID: last, Result: raw})
		if r.context.ProjectID != "" || r.contextBusy || r.panel != "" {
			t.Fatal("离开后旧结果重新进入面板")
		}
		driver.Close()
	}
}
