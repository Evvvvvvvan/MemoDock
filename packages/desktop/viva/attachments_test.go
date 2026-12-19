package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestAttachmentLabelsAndReturn(t *testing.T) {
	for _, tc := range []struct {
		name, title, detail string
		automatic           bool
	}{
		{"codex-clipboard-aabbccdd-1234-4567-89ab-0123456789ab.png", "路线测试", "剪贴板图片 · aabbccdd.png", true},
		{"media_1234567890123_abcdef.jpg", "路线测试", "图片 · abcdef.jpg", true},
		{"image.webp", "路线测试", "image.webp", true},
		{"image-final.webp", "image-final.webp", "路线测试", false},
		{"codex-clipboard-notes.png", "codex-clipboard-notes.png", "路线测试", false},
	} {
		file := attachment{Filename: tc.name, ConversationTitle: "路线测试", MimeType: "image/png"}
		title, detail, automatic := file.listLabels("", false)
		if title != tc.title || detail != tc.detail || automatic != tc.automatic {
			t.Errorf("%s 的列表名称不正确 %q %q", tc.name, title, detail)
		}
	}
	image := attachment{Filename: "media_1234567890123_abcdef.jpg", ConversationTitle: "路线测试", MimeType: "image/jpeg"}
	title, detail, automatic := image.listLabels("路线", true)
	if title != image.ConversationTitle || detail != "abcdef.jpg" || !automatic {
		t.Fatal("搜索自动命名图片的来源标题时应保留标题", title)
	}
	title, detail, automatic = image.listLabels("123456", true)
	if title != image.Filename || detail != image.ConversationTitle || automatic {
		t.Fatal("搜索原始文件名时应能直接辨认原名和来源", title, detail)
	}
	m := &model{pane: "attachments"}
	m.attachmentPreview.ID = "preview"
	if m.backLabel() != "返回附件" {
		t.Fatal("从列表打开的预览应返回附件")
	}
	m.goBack()
	if m.pane != "attachments" || m.backLabel() != "返回对话" {
		t.Fatal("预览返回后应仍处于附件页")
	}
	m.pane, m.back = "", "attachments"
	if m.backLabel() != "返回附件" {
		t.Fatal("从附件原文应能返回列表")
	}
}

func TestAttachmentRecoveryAndSource(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	check(os.Mkdir(filepath.Join(dir, "attachments"), 0700))
	path := filepath.Join(dir, "attachments", "saved.bin")
	check(os.WriteFile(path, []byte("<html>"), 0600))
	m := &model{requests: make(chan []byte, 2), pending: map[int64]callback{}}
	m.service.DataDir = dir
	m.reader = detail{summary: summary{ID: "thread", Title: "查看附件原文", Platform: "codex"}, Messages: []message{
		{ID: "first", Seq: 1, Role: "user", Content: "第一个问题"},
		{ID: "answer", Seq: 6, Role: "assistant", Content: "答复"},
		{ID: "source", Seq: 8, Role: "user", Content: "带附件的问题", Attachments: []json.RawMessage{json.RawMessage(`{"id":"a","filename":"报告.html","mimeType":"text/html"}`)}},
	}}
	m.prepareReaderDetails()
	m.prepareReaderPage(m.reader.Messages)
	original := m.reader.Messages
	a := m.reading.page.files["source"][0]
	m.attachList = []attachment{a}
	m.previewAttachment(a)
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	check(err)
	defer driver.Close()
	button := func(label string) gfx.Rect {
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == label {
				return hit.Bounds
			}
		}
		return gfx.Rect{}
	}
	if button("选择同名文件…").Width == 0 || button("另存为…").Width != 0 {
		t.Fatal("本地占位应允许手动选择，不能另存")
	}
	rev := m.imageRevision
	m.recoverAttachment(a, rev, filepath.Join(dir, "文件名不符.html"))
	if len(m.requests) != 0 {
		t.Fatal("名称不同的文件不能提交")
	}
	source := filepath.Join(dir, a.Filename)
	m.recoverAttachment(a, rev, source)
	m.recoverAttachment(a, rev, source)
	if len(m.requests) != 1 {
		t.Fatal("补全时未限制重复提交")
	}
	var request struct {
		Method string
		Args   []struct{ ID, Path string }
	}
	check(json.Unmarshal(<-m.requests, &request))
	if request.Method != "recoverAttachment" || len(request.Args) != 1 || request.Args[0].ID != a.ID || request.Args[0].Path != source {
		t.Fatalf("补全目标不符 %+v", request)
	}
	saved, err := json.Marshal(map[string]any{"id": a.ID, "filename": a.Filename, "conversationId": "thread", "messageId": "source",
		"mimeType": "text/html", "localPath": path, "sizeBytes": 6})
	check(err)
	m.dispatch(packet{ID: 1, Result: saved})
	check(driver.Paint())
	got := m.attachmentPreview
	if got.ID != a.ID || got.Platform != a.Platform || got.MessageSeq != 8 || got.ConversationTitle != m.reader.Title ||
		got.LocalPath == "" || m.recovering || m.attachList[0].LocalPath != path || m.reading.page != nil ||
		string(original[2].Attachments[0]) == string(saved) || string(m.reader.Messages[2].Attachments[0]) != string(saved) {
		t.Fatalf("补全后详情、列表和原文缓存不一致 %+v", got)
	}
	if button("选择同名文件…").Width != 0 || button("另存为…").Width == 0 || button("用默认应用查看").Width != 0 {
		t.Fatal("补全后不能覆盖或直接打开 HTML 原件")
	}
	b := button("查看原文")
	check(driver.Click(b.X+b.Width/2, b.Y+b.Height/2))
	check(driver.Paint())
	if m.attachmentPreview.ID != "" || m.reading.target != 2 || button("查看附件 "+a.Filename).Width == 0 || m.reading.page.files["source"][0].LocalPath != path {
		t.Fatal("附件没有定位到对应消息或仍在使用旧缓存")
	}
}

func TestAttachmentRecoverySwitch(t *testing.T) {
	m := &model{requests: make(chan []byte, 2), pending: map[int64]callback{}}
	a := attachment{ID: "a", Filename: "资料.zip"}
	b := attachment{ID: "b", Filename: "另一份.zip"}
	m.previewAttachment(a)
	rev := m.imageRevision
	m.previewAttachment(b)
	m.recoverAttachment(a, rev, "/tmp/资料.zip")
	if len(m.requests) != 0 {
		t.Fatal("切换附件后仍提交旧选择")
	}
	m.previewAttachment(a)
	m.recoverAttachment(a, m.imageRevision, "/tmp/资料.zip")
	m.previewAttachment(b)
	m.dispatch(packet{ID: 1, Result: json.RawMessage(`{"id":"a","filename":"资料.zip","localPath":"/tmp/saved.zip","sizeBytes":10}`)})
	if m.attachmentPreview.ID != b.ID || m.recovering || m.toast != "" {
		t.Fatal("迟到的回复替换了当前附件")
	}
	for _, item := range []attachment{
		{ID: "link", Filename: "报告.pdf", SourceURL: "https://example.invalid/sample.pdf"},
		{ID: "lost", Filename: "报告.pdf", LocalPath: "/missing/old.pdf"},
		{ID: "stored", Filename: "报告.pdf", SizeBytes: 100},
	} {
		m.previewAttachment(item)
		if m.canRecoverAttachment {
			t.Fatal("链接或已有归档的记录不能覆盖", item.ID)
		}
		if m.missingLocal != (item.ID == "lost") {
			t.Fatal("仅有元数据与已归档文件失效应分别提示", item.ID)
		}
	}
}

func TestAttachmentListSource(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := attachment{ID: "file", Filename: "图示.png", ConversationID: "chat", MessageID: "source", MessageSeq: 1}
	m := &model{pane: "attachments", selected: "previous"}
	m.attachList, m.attachTotal = []attachment{a}, 1
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for _, h := range driver.Snapshot().Hits {
		if !h.IsLabel && h.Label == "查看附件 "+a.Filename {
			r := h.Bounds
			if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if m.attachmentPreview.ID != a.ID || !m.canRecoverAttachment {
		t.Fatal("点文件名应能查看附件并选择同名原件")
	}
	chat := detail{summary: summary{ID: "chat"}, Messages: []message{
		{ID: "earlier", Seq: 1},
		{ID: "source", Seq: 8, Attachments: []json.RawMessage{json.RawMessage(`{"id":"file"}`)}},
	}}
	for _, current := range []detail{
		{summary: summary{ID: "other"}, Messages: chat.Messages},
		{summary: chat.summary, Messages: chat.Messages[:1]},
		{summary: chat.summary, Messages: []message{{ID: "source", Seq: 8, Attachments: []json.RawMessage{json.RawMessage(`{"id":"different"}`)}}}},
	} {
		m.toast = ""
		m.locatingAttachment = &a
		m.finishAttachmentSource(&a, current, nil)
		if m.pane != "attachments" || m.selected != "previous" || m.attachmentPreview.ID != a.ID || m.toast != "原文已变化，请重新选择附件" {
			t.Fatal("找不到准确出处时应保留当前预览并提示重新选择")
		}
	}
	m.locatingAttachment = &a
	m.previewAttachment(attachment{ID: "next", Filename: "其他.png"})
	m.finishAttachmentSource(&a, chat, nil)
	if m.attachmentPreview.ID != "next" || m.selected != "previous" {
		t.Fatal("过期的原文回读覆盖了新预览")
	}
	m.clearImage()
	m.locatingAttachment = &a
	m.finishAttachmentSource(&a, chat, nil)
	if m.selected != chat.ID || m.reading.target != 1 || m.pane != "" || m.back != "attachments" {
		t.Fatal("消息重排后应定位到包含附件的当前消息，并保留返回入口")
	}
}

func TestAttachmentHTMLRestrictions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{}
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for _, a := range []attachment{
		{Filename: "报告.HTML", MimeType: "image/png"},
		{Filename: "报告.htM", MimeType: "image/png"},
		{Filename: "报告.xHtMl", MimeType: "image/png"},
		{Filename: "报告.png", MimeType: "Text/HTML; charset=utf-8"},
		{Filename: "报告.png", MimeType: "application/xhtml+xml"},
		{Filename: "报告.png", MimeType: "image/png", LocalPath: "saved.HTML"},
		{Filename: "报告.png", MimeType: "image/png", SourceURL: "https://example.invalid/report.htm?download=1"},
	} {
		a.ID = "html"
		if a.SourceURL == "" {
			a.SourceURL = "https://example.invalid/report"
		}
		if a.LocalPath == "" {
			a.LocalPath = "saved.bin"
		}
		if a.image() || a.saveName() != a.Filename+".bin" {
			t.Fatalf("HTML 不能作为图片预览或保留可执行后缀 %+v", a)
		}
		m.attachmentPreview = a
		m.picture = gfx.Bitmap{ID: 9, Width: 1, Height: 1, Stride: 4, Pix: make([]byte, 4)}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, h := range driver.Snapshot().Hits {
			switch h.Label {
			case "用默认应用查看", "打开来源链接", "放大", "缩小", "适合窗口":
				t.Fatalf("HTML 暴露了 %s", h.Label)
			}
		}
	}
}
