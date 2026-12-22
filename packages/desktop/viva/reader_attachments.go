package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type readerPage struct {
	start, end int
	files      map[string][]attachment
	images     map[string]gfx.Bitmap
	clipped    map[string]string
	cancel     context.CancelFunc
}

func (m *model) refreshReaderAttachment(a attachment, raw json.RawMessage) {
	if m.reader.ID != a.ConversationID {
		return
	}
	for i, msg := range m.reader.Messages {
		if msg.ID != a.MessageID {
			continue
		}
		for j, file := range msg.Attachments {
			var prior attachment
			if json.Unmarshal(file, &prior) != nil || prior.ID != a.ID {
				continue
			}
			// 后台查找可能还在读取旧消息，替换附件时保留那份只读快照。
			msg.Attachments = slices.Clone(msg.Attachments)
			msg.Attachments[j] = raw
			m.reader.Messages = slices.Clone(m.reader.Messages)
			m.reader.Messages[i] = msg
			if p := m.reading.page; p != nil && len(p.files[msg.ID]) > 0 {
				if p.cancel != nil {
					p.cancel()
				}
				m.reading.page = nil
			}
			return
		}
		return
	}
}

// 只折叠显示内容，不改动检索、复制或接力使用的原消息。
func readerPreview(msg message) string {
	if msg.Role != "user" {
		return short(msg.Content, 6000)
	}
	text := strings.Trim(msg.Content, "\r\n")
	preview := short(text, 280)
	lines := strings.SplitN(preview, "\n", 7)
	if len(lines) == 7 {
		return strings.TrimSpace(strings.Join(lines[:6], "\n")) + "…"
	}
	if preview == text {
		return msg.Content
	}
	return preview
}

// 每页只解析一次附件和超长消息。会话切换后不再保留前页的位图。
func (m *model) prepareReaderPage(messages []message) {
	page := &readerPage{files: map[string][]attachment{}, images: map[string]gfx.Bitmap{}, clipped: map[string]string{}}
	r := &m.reading
	previous, docs := r.page, r.documents
	if previous != nil && previous.cancel != nil {
		previous.cancel()
	}
	r.page = page
	r.documents = map[string]*readerDocument{}
	var work []attachment
	for _, msg := range messages {
		for _, key := range []string{msg.ID, msg.ID + ":thought"} {
			if doc := docs[key]; doc != nil {
				r.documents[key] = doc
			}
		}
		if preview := readerPreview(msg); preview != msg.Content {
			page.clipped[msg.ID] = preview
		}
		for _, raw := range msg.Attachments {
			var a attachment
			if err := json.Unmarshal(raw, &a); err != nil || a.ID == "" {
				page.files[msg.ID] = append(page.files[msg.ID], attachment{})
				continue
			}
			a.MessageID = msg.ID
			a.MessageSeq = msg.Seq
			a.ConversationID = m.reader.ID
			a.ConversationTitle = m.reader.Title
			a.Platform = m.reader.Platform
			page.files[msg.ID] = append(page.files[msg.ID], a)
			if previous != nil && previous.images[a.ID].Width > 0 {
				page.images[a.ID] = previous.images[a.ID]
			} else if a.image() && len(work) < 24 {
				work = append(work, a)
			}
		}
	}
	if len(work) == 0 {
		return
	}
	dir := m.service.DataDir
	ctx, cancel := context.WithCancel(m.ctx)
	page.cancel = cancel
	go func() {
		for _, a := range work {
			if ctx.Err() != nil {
				return
			}
			path := a.thumbnailPath(dir)
			if path == "" {
				continue
			}
			pic := photo(path, 96)
			if pic.Width > 0 {
				m.post(func() {
					if m.reading.page == page {
						m.imageID++
						pic.ID = 1000 + m.imageID
						page.images[a.ID] = pic
					}
				})
			}
		}
	}()
}

func (m *model) readerAttachments(msg message) {
	p := m.reading.page
	for _, a := range p.files[msg.ID] {
		if a.ID == "" {
			ui.Text(tr("附件信息无法读取")).Muted()
			continue
		}
		ui.Key(a.ID)
		row := hit(ui.Row().FillWidth().Gap(8).Pad(6).Items(ui.Center), tr("查看附件 ")+a.Filename, false)
		if m.reading.jumpFile == a.ID && m.reading.targetID == msg.ID {
			m.reading.fileRow = row
		}
		row.Children(func() {
			if pic := p.images[a.ID]; pic.Width > 0 && a.image() {
				scale := 42 / float32(max(pic.Width, pic.Height))
				ui.Image(pic).Size(float32(pic.Width)*scale, float32(pic.Height)*scale)
			} else {
				m.icon("paperclip", 18)
			}
			ui.Text(a.Filename).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if a.LocalPath == "" || a.SizeBytes > 0 {
				ui.Text(attachmentSize(a)).Muted().FontSize(11)
			}
			ui.Text(tr("查看附件")).FontSize(12).Color(ui.PageTheme().Info)
		})
		if row.Clicked() {
			m.previewAttachment(a)
		}
	}
}
