package main

import (
	"encoding/json"
	"fmt"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestDraftSyncAndSourceJump(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{requests: make(chan []byte, 4), pending: map[int64]callback{}}
	m.reader.summary = summary{ID: "chat", SyncedAt: "v1"}
	for i := 0; i <= continuePageSize; i++ {
		m.reader.Messages = append(m.reader.Messages, message{ID: fmt.Sprint(i), Seq: i * 2, Role: "user", Content: "问题"})
	}
	m.prepareReaderDetails()
	m.reading.panel = "continue"
	d := &continueDraft{mode: 12, destination: "Claude", hideSource: true, draftReady: true, prompt: "手写稿", original: "预览"}
	d.tab = "续聊稿"
	m.reading.draft = d
	m.reader.SyncedAt = "v2"
	m.prepareReaderDetails()
	fresh := m.reading.draft
	if fresh == nil || fresh.selected == nil || !fresh.preserved {
		t.Fatal("手改最近消息的预览后同步，必须还能切到自选并逐条勾选")
	}
	fresh.mode = 0
	m.updateContinue(false)
	page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.read) }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 640, Invalidator: &m.wake}), nil)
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
	paint()
	paint()
	for _, h := range driver.Snapshot().Hits {
		if !h.IsLabel && h.Label == fmt.Sprintf(tr("第 %d 条消息"), len(m.reader.Messages)) {
			b := h.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !fresh.selected[continuePageSize*2] || len(fresh.selected) != 1 || fresh.prompt != "手写稿" || m.nextID != 0 {
		t.Fatal("同步后须能在末页选择新消息且保留手写稿")
	}
	m.pane = "attachments"
	m.showLoadedMessage(m.reader, 2)
	if m.reading.target != 1 || m.back != "attachments" || m.reading.panel != "" || m.reading.draft != fresh {
		t.Fatal("跳回同一对话的附件原文必须保留草稿")
	}
	m.openContinue()
	fresh.target, fresh.info.Cwd = "codex", "/chosen"
	m.reader.SyncedAt = "v3"
	paint()
	paint()
	checked := m.reading.draft
	if m.reading.panel != "continue" || checked == nil || !checked.checking || m.nextID != 2 {
		t.Fatal("同步期间导入面板应保留并对新版本只发起一次核对")
	}
	m.pending[1].done(json.RawMessage(`{"count":1,"cwd":"/old"}`), nil)
	if !checked.checking || checked.info.Count != 0 {
		t.Fatal("同步前的核对响应不能结束新版本的检查")
	}
	m.pending[2].done(json.RawMessage(`{"count":21,"cwd":"/default","codex":true}`), nil)
	paint()
	if checked.info.Cwd != "/chosen" || checked.info.Count != 21 || checked.checking || m.nextID != 2 {
		t.Fatal("新预览不得沿用旧响应或覆盖用户选择的项目")
	}
}

func TestDraftSyncOptionsOnly(t *testing.T) {
	m := &model{}
	m.reader.summary = summary{ID: "chat", SyncedAt: "v1"}
	m.reader.Messages = []message{{ID: "a", Role: "user", Content: "问题"}}
	m.prepareReaderDetails()
	d := &continueDraft{mode: 12, destination: "ChatGPT"}
	d.tab, d.target, d.info.Cwd, d.info.Count, d.thread = "导入会话", "codex", "/chosen", 1, "old"
	m.reading.draft, m.reading.panel = d, "continue"
	m.reader.SyncedAt = "v2"
	m.prepareReaderDetails()
	d = m.reading.draft
	if d == nil || m.reading.panel != "continue" || d.tab != "导入会话" || d.target != "codex" || d.info.Cwd != "/chosen" || d.info.Count != 0 || d.thread != "" {
		t.Fatal("只打开过导入页也应保留项目和目标，但清除旧核对结果及会话入口")
	}
	d.tab, d.mode, d.destination, d.hideSource = "续聊稿", 6, "Claude", true
	d.draftReady, d.prompt, d.original = true, "旧预览", "旧预览"
	m.reader.SyncedAt = "v3"
	m.prepareReaderDetails()
	fresh := m.reading.draft
	if fresh == nil || !fresh.hideSource || fresh.destination != "Claude" || fresh.mode != 6 || fresh.info.Cwd != "/chosen" ||
		fresh.thread != "" || fresh.draftReady || fresh.prompt != "" || m.reading.panel != "continue" {
		t.Fatal("未手改时也应保留续聊选项，并让预览按新原文重新生成")
	}
	other := m.reader
	other.ID = "other"
	m.showLoadedMessage(other, 0)
	if m.reading.draft != nil || m.reading.target != 0 {
		t.Fatal("跨会话跳转不可带入上一会话的草稿和选项")
	}
}
