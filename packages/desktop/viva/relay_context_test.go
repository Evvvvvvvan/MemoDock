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

func TestContextEvidenceReturn(t *testing.T) {
	m := relayFixture(t)
	m.pending, m.requests = map[int64]callback{}, make(chan []byte, 8)
	r := &m.relayState
	r.panel, r.contextTab, r.contextPage = "context", "需要核对", 1
	board, err := json.Marshal(r.board)
	if err != nil {
		t.Fatal(err)
	}
	r.context = backend.ProjectContext{ProjectID: "old"}
	source := detail{summary: summary{ID: "c1"}, Messages: []message{{ID: "original", Seq: 0, Role: "user", Content: "source"}}}
	m.showLoadedMessage(source, 0)
	if m.pane != "" || r.context.ProjectID != "" {
		t.Fatal("跳转到原文时未清空旧项目数据")
	}
	m.goBack()
	if m.pane != "relay" || r.panel != "context" || r.contextTab != "需要核对" || r.contextPage != 1 || !r.busy {
		t.Fatal("原文返回时未重新读取原项目上下文")
	}
	m.dispatch(packet{ID: m.nextID, Result: board})
	if !r.contextBusy {
		t.Fatal("项目读取完成后没有刷新上下文")
	}
}

func TestContextEditorEvidenceReturn(t *testing.T) {
	m := relayFixture(t)
	m.pending, m.requests = map[int64]callback{}, make(chan []byte, 16)
	r := &m.relayState
	r.panel, r.contextTab, r.contextPage = "context", "需要核对", 1
	entry := relayEntry{ID: "earlier", Stamp: "stable", ConversationID: "c1", Role: "user", Content: "source", Source: relayConversation{Project: r.project}}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	board, err := json.Marshal(r.board)
	if err != nil {
		t.Fatal(err)
	}
	m.contextRequest("entry", map[string]any{"id": "item", "edit": true, "kind": "fact", "summary": "建议"})
	m.dispatch(packet{ID: m.nextID, Result: raw})
	if r.panel != "edit" || r.editSummary != "建议" {
		t.Fatal("上下文条目未进入核对编辑")
	}
	r.editSummary = "手动核对的摘要"
	m.showLoadedMessage(detail{summary: summary{ID: "c1"}, Messages: []message{{ID: entry.ID, Role: entry.Role, Content: entry.Content}}}, 0)
	m.goBack()
	m.dispatch(packet{ID: r.read, Result: board})
	if !r.contextBusy || r.entries[entry.Stamp] != nil {
		t.Fatal("动态列表外的原文应重新读取，不能直接使用旧缓存")
	}
	m.dispatch(packet{ID: m.nextID, Result: raw})
	if r.panel != "edit" || r.entries[entry.Stamp] == nil || r.editSummary != "手动核对的摘要" {
		t.Fatal("核对原文后应保留已编辑的摘要")
	}
	m.relayEnter()
	m.dispatch(packet{ID: r.read, Result: board})
	entry.Stamp = "changed"
	changed, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	m.dispatch(packet{ID: m.nextID, Result: changed})
	if r.errorText == "" || r.entries[entry.Stamp] != nil || r.entries["stable"] != nil {
		t.Fatal("原文版本不符时不能继续沿用旧编辑对象")
	}
	m.relayEnter()
	m.dispatch(packet{ID: r.read, Result: board})
	pending := m.nextID
	m.goBack()
	m.dispatch(packet{ID: pending, Result: raw})
	if r.panel != "context" || r.contextTab != "需要核对" || r.contextPage != 1 || !r.contextBusy || r.entries["stable"] != nil {
		t.Fatal("退出编辑应重新读取原上下文并保留核对页码")
	}
}
