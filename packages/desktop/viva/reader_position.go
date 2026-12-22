package main

import (
	"math"
	"time"

	"github.com/vivaui/viva/ui"
)

// Viva 会复用离开页面的滚动状态，跨帧只保留数值和本段首条消息的标识。
type readerPosition struct {
	firstID                     string
	lastAnchor                  int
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
	m.seekReader(start)
	r.position = readerPosition{firstID: messages[start].ID, offset: offset, restoring: offset > 0, lastAnchor: min(start+9, len(messages)-1)}
	r.scrollTop = offset == 0
}

// 只记录本段长正文的展开状态，不自动展示思考过程。
func (m *model) readingExpanded() uint16 {
	r := &m.reading
	var mask uint16
	for i := r.start; i < min(len(m.reader.Messages), r.start+readerExpansionLimit); i++ {
		id := m.reader.Messages[i].ID
		if r.expanded[id] && (r.page == nil || r.page.clipped[id] != "") {
			mask |= 1 << (i - r.start)
		}
	}
	return mask
}

func (m *model) restoreReadingExpanded(mask uint16) {
	r := &m.reading
	for i := r.start; i < min(len(m.reader.Messages), r.start+readerExpansionLimit); i++ {
		id := m.reader.Messages[i].ID
		if mask&(1<<(i-r.start)) != 0 {
			r.expanded[id] = true
		} else {
			delete(r.expanded, id)
		}
	}
}

// 列表按消息计算高度，保留可见行附近的文档和缩略图，滚到哪儿就排版到哪儿。
func (m *model) readerStream() (bool, bool) {
	d, r := &m.reader, &m.reading
	n := len(d.Messages)
	now := time.Now()
	ui.Key(d.ID + ":history")
	var rows []ui.Box
	area := ui.List(&r.list, n, func(row ui.ListRow) {
		first, last := r.list.Visible()
		if row.Index == first && (r.page == nil || first < r.page.start || last >= r.page.end) {
			start, end := max(0, first-3), min(n, last+4)
			m.prepareReaderPage(d.Messages[start:end])
			r.page.start, r.page.end = start, end
		}
		rows = append(rows, row.Element)
		i := row.Index
		if i == 0 || !readerAdjacent(d.Messages[i-1], d.Messages[i]) {
			row.Element.PadTop(10)
		}
		if i == n-1 {
			row.Element.PadBottom(12)
		}
		row.Element.Justify(ui.Center).Children(func() { m.readerMessage(i, now) })
	}).Grow(1).FillWidth().PadX(12).Scrollbars()
	if ui.AtLeast(ui.Width(640)) {
		area.PadX(20)
	}
	scroll := area.ScrollState()
	page, file := r.page, r.fileRow
	r.fileRow = ui.Box{}
	track := !r.scrollTop && !r.position.restoring && !r.position.latest && !scroll.Dragging()
	m.beginReaderScroll(scroll)
	area.DrawOver(func(c *ui.DrawContext) {
		if r.page != page || scroll.Viewport <= 0 {
			return
		}
		// 长提问的附件位于正文末尾。按本帧排版后的附件位置定位，并保留上文。
		if file.Valid() && r.jumpFile != "" {
			b := file.Rect()
			if b.Y+b.Height > c.Rect.Y+scroll.Viewport || b.Y < c.Rect.Y {
				r.jumpY = b.Y - scroll.Viewport/3
			}
			r.jumpFile = ""
		}
		if r.jumpY > 0 {
			first, last := r.list.Visible()
			if r.target >= first && r.target <= last {
				r.start = r.target
				y := rows[r.target-first].Rect().Y
				r.position = readerPosition{firstID: r.targetID, offset: max(0, r.jumpY-y-scroll.Viewport/3), restoring: true}
			}
			r.jumpY = 0
			m.wake.Invalidate()
			return
		}
		first, last := r.list.Visible()
		// 快速上滑时，首个可见行可能超出列表预排范围。列表会补偿它上面的行，
		// 从它到上一帧阅读锚点之间的行则按实测高度补差，避免跳过刚出现的短消息。
		if track && r.start > first && r.start <= last {
			y := float32(math.Round(float64(scroll.Offset)))
			var delta float32
			for i := r.start - 1; i >= first && r.list.RowOffset(i+1) > y; i-- {
				delta += rows[i-first].Rect().Height - r.list.RowHeightAt(i)
			}
			if delta > 0.5 || delta < -0.5 {
				scroll.Prepend(delta)
				m.wake.Invalidate()
				return
			}
		}
		m.finishReaderScroll(scroll)
		if r.position.restoring || r.position.latest {
			return
		}
		// 虚拟列表包含屏外预排版的行，保存实际位于视口上沿的消息和行内偏移。
		for j, row := range rows {
			b := row.Rect()
			if b.Y+b.Height > c.Rect.Y+0.5 {
				i := first + j
				r.start = i
				r.position.firstID = d.Messages[i].ID
				r.position.offset = max(0, float32(math.Round(float64(scroll.Offset-r.list.RowOffset(i)))))
				break
			}
		}
	})
	return scroll.Offset > 0, scroll.Viewport > 0 && !scroll.AtEnd()
}

func (m *model) beginReaderScroll(scroll *ui.ScrollState) {
	r := &m.reading
	p := &r.position
	if r.start < len(m.reader.Messages) {
		p.firstID = m.reader.Messages[r.start].ID
	}
	if r.scrollTop {
		r.scrollTop = false
		*p = readerPosition{firstID: p.firstID}
		return
	}
	if p.latest {
		if !scroll.Dragging() && (p.lastHeight == 0 || scroll.Offset == p.lastOffset || scroll.AtEnd()) {
			scroll.ScrollToEnd()
			return
		}
		p.latest = false
	}
	if scroll.Viewport == 0 && !p.restoring && (r.start > 0 || p.offset > 0) {
		// 切换到续聊或其他页面再返回时，滚动区会重新创建。
		r.list.ScrollTo(r.start, ui.ListStart)
		p.restoring = true
		p.lastHeight, p.repeated = 0, false
	}
	// 列表校正行首时偏移也会变化，只有离开行首与上次落点才视为主动滚动。
	if p.restoring && (scroll.Dragging() || p.lastHeight > 0 && scroll.Offset != p.lastOffset &&
		scroll.Offset != r.list.RowOffset(r.start) && !scroll.AtEnd()) {
		p.restoring = false
	}
	if p.restoring {
		first, last := r.list.Visible()
		// 先让虚拟列表定位到行首，行高稳定后再加行内偏移，避免被列表下一帧的定位覆盖。
		if last < 0 || r.start >= first && r.start <= last && p.lastHeight > 0 && scroll.Offset == p.lastOffset {
			// 兼容旧布局从十条消息的段首累计的偏移。按已测量的行高逐条换算。
			if r.start < p.lastAnchor && p.offset >= r.list.RowHeightAt(r.start) {
				p.offset -= r.list.RowHeightAt(r.start)
				r.start++
				p.firstID = m.reader.Messages[r.start].ID
				r.list.ScrollTo(r.start, ui.ListStart)
				p.lastHeight, p.repeated = 0, false
				m.wake.Invalidate()
				return
			}
			goal := r.list.RowOffset(r.start) + p.offset
			scroll.ScrollTo(goal)
			if last >= 0 {
				p.restoring = false
			}
		}
	} else if _, last := r.list.Visible(); last < 0 {
		// 用户主动滚动的结果优先于尚未完成的恢复。
		p.offset = scroll.Offset
	}
}

func (m *model) finishReaderScroll(scroll *ui.ScrollState) {
	r := &m.reading
	p := &r.position
	if scroll.Viewport <= 0 {
		return
	}
	// Markdown 首帧仅有一行占位，排版完成前的临时上限不能覆盖上次阅读位置。
	_, last := r.list.Visible()
	if p.latest || p.restoring && (last >= 0 || scroll.Offset < p.offset) {
		// 首屏与服务就绪可能连续绘制两次同一占位。再确认一次相同高度才接受缩短后的上限。
		same := scroll.Content == p.lastHeight
		if !same || !p.repeated {
			p.lastHeight, p.lastOffset, p.repeated = scroll.Content, scroll.Offset, same
			m.wake.Invalidate()
			return
		}
	}
	p.restoring, p.latest = false, false
	if p.lastOffset != scroll.Offset {
		p.lastOffset = scroll.Offset
		m.wake.Invalidate()
	}
}
