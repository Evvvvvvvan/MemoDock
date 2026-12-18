package main

import (
	"math"

	"github.com/vivaui/viva/ui"
)

// Viva 会复用离开页面的滚动状态，跨帧只保留数值和本段首条消息的标识。
type readerPosition struct {
	firstID                     string
	offset                      float32
	restoring, repeated, latest bool
	lastHeight, lastOffset      float32
}

func (m *model) readingPosition() (start int, offset float32) {
	r := &m.reading
	if r.scrollTop {
		return r.start, 0
	}
	return r.start, r.position.offset
}

func (m *model) restoreReadingPosition(start int, offset float32) {
	messages := m.reader.Messages
	if m.reader.ID == "" || len(messages) == 0 {
		return
	}
	if start < 0 || start >= len(messages) {
		start, offset = 0, 0
	}
	if offset < 0 || math.IsNaN(float64(offset)) || math.IsInf(float64(offset), 0) {
		offset = 0
	}
	r := &m.reading
	m.searchInside("", false)
	r.inherited = m.query
	m.turnReaderPage(start)
	r.position = readerPosition{firstID: messages[start].ID, offset: offset, restoring: offset > 0}
	r.scrollTop = offset == 0
}

// 只记录本段长正文的展开状态，不自动展示思考过程。
func (m *model) readingExpanded() uint16 {
	r := &m.reading
	var mask uint16
	for i := r.start; i < min(len(m.reader.Messages), r.start+readerPageSize); i++ {
		id := m.reader.Messages[i].ID
		if r.expanded[id] && (r.page == nil || r.page.clipped[id] != "") {
			mask |= 1 << (i - r.start)
		}
	}
	return mask
}

func (m *model) restoreReadingExpanded(mask uint16) {
	r := &m.reading
	for i := r.start; i < min(len(m.reader.Messages), r.start+readerPageSize); i++ {
		id := m.reader.Messages[i].ID
		if mask&(1<<(i-r.start)) != 0 {
			r.expanded[id] = true
		} else {
			delete(r.expanded, id)
		}
	}
}

func (m *model) beginReaderScroll(scroll *ui.ScrollState) {
	r := &m.reading
	p := &r.position
	if r.start < len(m.reader.Messages) {
		p.firstID = m.reader.Messages[r.start].ID
	}
	switch {
	case r.scrollTop:
		r.scrollTop = false
		scroll.ScrollTo(0)
		*p = readerPosition{firstID: p.firstID}
	case p.latest && !scroll.Dragging() && (p.lastHeight == 0 || scroll.Offset == p.lastOffset):
		scroll.ScrollToEnd()
	case scroll.Viewport == 0 && p.offset > 0:
		// 切换到续聊或其他页面再返回时，滚动区会重新创建。
		p.restoring = true
		p.lastHeight, p.repeated = 0, false
		scroll.ScrollTo(p.offset)
	case p.restoring && !scroll.Dragging() && (p.lastHeight == 0 || scroll.Offset == p.lastOffset):
		scroll.ScrollTo(p.offset)
	default:
		// 用户主动滚动的结果优先于尚未完成的恢复。
		p.restoring, p.latest = false, false
		p.offset = scroll.Offset
	}
}

func (m *model) finishReaderScroll(scroll *ui.ScrollState) {
	p := &m.reading.position
	if scroll.Viewport <= 0 {
		return
	}
	// Markdown 首帧仅有一行占位，排版完成前的临时上限不能覆盖上次阅读位置。
	if p.latest || p.restoring && scroll.Offset < p.offset {
		if p.latest {
			p.offset = scroll.Offset
		}
		// 首屏与服务就绪可能连续绘制两次同一占位。再确认一次相同高度才接受缩短后的上限。
		same := scroll.Content == p.lastHeight
		if !same || !p.repeated {
			p.lastHeight, p.lastOffset, p.repeated = scroll.Content, scroll.Offset, same
			m.wake.Invalidate()
			return
		}
	}
	p.restoring, p.latest = false, false
	if p.offset != scroll.Offset {
		p.offset = scroll.Offset
		m.wake.Invalidate()
	}
}
