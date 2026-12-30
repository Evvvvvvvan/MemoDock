package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const readerExpansionLimit = 16
const readerWidth = 820

type readerState struct {
	manage                      listManagement
	reading                     readerSession
	wideReading                 bool
	revealRow                   string
	commandCursor, commandCount int
	commandMoved                bool
}

type readerSession struct {
	stamp, panel, editTitle, editTag, removeTag string
	saving, focusField, searching, scrollTop    bool
	openLatest, openCommand                     bool
	start, target, searchRevision               int
	inherited, text                             string
	matches                                     []int
	stopSearch                                  func()
	questions                                   []int
	expanded, thoughts                          map[string]bool
	documents                                   map[string]*readerDocument
	draft                                       *continueDraft
	page                                        *readerPage
	list                                        ui.ListState
	targetID                                    string
	jumpMatch                                   bool
	jumpY                                       float32
	jumpFile                                    string
	fileRow                                     ui.Box
	position                                    readerPosition
}

func (m *model) resetReader() {
	if p := m.reading.page; p != nil && p.cancel != nil {
		p.cancel()
	}
	if m.reading.stopSearch != nil {
		m.reading.stopSearch()
	}
	if d := m.reading.draft; d != nil && d.stop != nil {
		d.stop()
	}
	m.reading = readerSession{
		searchRevision: m.reading.searchRevision + 1,
		target:         -1, scrollTop: true, expanded: map[string]bool{}, thoughts: map[string]bool{},
	}
}

func (m *model) readerOnly() bool { return m.wideReading && m.reader.ID != "" && m.pane == "" }

func (m *model) readerPaneWidth() float32 {
	width := ui.PageBounds().Width - m.sidebarWidth()
	if !m.readerOnly() {
		width -= m.listSplit.Pos
	}
	return width
}

func (m *model) findReader() {
	if m.reader.ID == "" {
		return
	}
	m.reading.panel = "find"
	m.reading.focusField = true
}

func (m *model) exitReader() bool {
	r := &m.reading
	switch {
	case r.panel != "":
		if r.panel == "find" {
			m.searchInside("", false)
		}
		r.panel = ""
	case m.wideReading:
		m.wideReading = false
	case m.manage.selection != nil:
		m.manage.selection = nil
	case m.manage.filterOpen:
		m.manage.filterOpen = false
	default:
		return false
	}
	return true
}

func (m *model) focusReader(seq int) {
	for i, msg := range m.reader.Messages {
		if msg.Seq == seq {
			// 精确定位来自附件或取用记录，不允许普通搜索异步结果覆盖。
			m.prepareReaderDetails()
			m.reading.inherited = m.query
			m.searchInside("", false)
			m.reading.panel = ""
			m.jumpReader(i)
			return
		}
	}
	m.notice(tr("原文已变化，请重新选择消息"))
}

func (m *model) prepareReaderDetails() bool {
	r := &m.reading
	d := m.reader
	stamp := d.ID + "\n" + d.SyncedAt + "\n" + strconv.Itoa(len(d.Messages)) + "\n" + strconv.Itoa(d.AttachmentCount)
	if r.stamp != stamp {
		same := d.ID != "" && strings.HasPrefix(r.stamp, d.ID+"\n")
		previous, expanded := r.position, r.expanded
		draft, panel := r.draft, r.panel
		text, inherited, targetID := r.text, r.inherited, r.targetID
		m.resetReader()
		r.stamp = stamp
		r.list.ScrollTo(0, ui.ListStart)
		if same && draft != nil {
			r.draft = draft.afterSync(d.Messages)
			if panel == "continue" {
				r.panel = panel
			}
		}
		for i, msg := range d.Messages {
			if msg.Role == "user" {
				r.questions = append(r.questions, i)
			}
		}
		// 同一会话在同步后可能插入更早的消息，按原段落的首条消息重新定位。
		if same && previous.firstID != "" {
			i := slices.IndexFunc(d.Messages, func(msg message) bool { return msg.ID == previous.firstID })
			if i >= 0 {
				r.expanded = expanded
				m.restoreReadingPosition(i, previous.offset)
				if targetID != "" {
					r.targetID = targetID
					r.target = slices.IndexFunc(d.Messages, func(msg message) bool { return msg.ID == targetID })
				}
			}
		}
		if same {
			r.text, r.inherited = text, inherited
			if panel == "find" {
				r.panel = panel
			}
		}
		return same
	}
	return false
}

func (m *model) openReaderRow(id string) {
	m.selectRow(id)
	// 只有主动打开列表项才去末尾，后台重读、搜索命中和原文跳转各自保留定位。
	r := &m.reading
	fromCommand := m.back == "commands"
	if fromCommand {
		m.back = ""
	}
	if id == m.reader.ID && r.text != m.query && (fromCommand || strings.TrimSpace(m.query) != "") {
		r.inherited = m.query
		m.searchInside(m.query, false)
	}
	r.openLatest = strings.TrimSpace(m.query) == "" && r.panel == "" && r.text == ""
}

func (m *model) prepareReader() {
	latest := m.reading.openLatest
	fromCommand := m.reading.openCommand && m.back == "commands"
	refreshed := m.prepareReaderDetails()
	r := &m.reading
	r.openLatest, r.openCommand = false, false
	query := m.query
	if fromCommand {
		// 快速命令只定位本次打开的正文，保留列表的检索词和筛选范围。
		query = strings.TrimSpace(m.command)
		r.panel = ""
		latest = query == ""
	}
	if fromCommand || r.inherited != m.query {
		r.inherited = m.query
		m.searchInside(query, false)
	} else if refreshed && r.text != "" {
		// 原文跳转和快速命令各自决定落点，只有普通同步需要重查原有关键词。
		m.loadReaderMatches(false)
	}
	if latest && strings.TrimSpace(query) == "" && r.text == "" {
		m.readLatest()
	}
}

func (m *model) readLatest() {
	n := len(m.reader.Messages)
	if n == 0 {
		return
	}
	r := &m.reading
	m.seekReader(n - 1)
	r.list.ScrollToEnd()
	if last := m.reader.Messages[n-1]; last.Role != "user" {
		r.expanded[last.ID] = true
	}
	r.scrollTop = false
	r.position.latest = true
}

func (m *model) seekReader(start int) {
	r := &m.reading
	r.start = max(0, min(start, len(m.reader.Messages)-1))
	r.target, r.targetID, r.jumpMatch = -1, "", false
	r.list.ScrollTo(r.start, ui.ListStart)
	if p := r.page; p != nil && p.cancel != nil {
		p.cancel()
	}
	r.documents = nil
	r.page = nil
	r.jumpY, r.jumpFile = 0, ""
	r.openLatest, r.openCommand = false, false
	r.scrollTop = true
	r.position = readerPosition{}
}

func (m *model) jumpReader(index int) {
	if index < 0 || index >= len(m.reader.Messages) {
		return
	}
	m.seekReader(index)
	r := &m.reading
	r.target = index
	msg := m.reader.Messages[index]
	r.position.firstID = msg.ID
	r.targetID, r.jumpMatch = msg.ID, r.text != ""
	r.expanded[msg.ID] = true
	if msg.Thinking != "" && (r.text == "" || containsReaderTerm(msg.Thinking, strings.Fields(strings.ToLower(r.text)))) {
		r.thoughts[msg.ID] = true
	}
}

func containsReaderTerm(value string, terms []string) bool {
	if value == "" {
		return false
	}
	lower := strings.ToLower(value)
	for _, term := range terms {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return false
}

func readerHits(messages []message, query string, seqs []int) []int {
	var hits []int
	// 索引已经按完整命中、分词命中筛选过。局部命中不能抢占首个定位点。
	if seqs != nil {
		included := make(map[int]bool, len(seqs))
		for _, seq := range seqs {
			included[seq] = true
		}
		for i, msg := range messages {
			if included[msg.Seq] {
				hits = append(hits, i)
			}
		}
		return hits
	}
	terms := strings.Fields(strings.ToLower(query))
	for i, msg := range messages {
		hit := containsReaderTerm(msg.Content, terms) || containsReaderTerm(msg.Thinking, terms)
		if !hit {
			for _, raw := range msg.Attachments {
				var a attachment
				if json.Unmarshal(raw, &a) == nil && containsReaderTerm(a.Filename, terms) {
					hit = true
					break
				}
			}
		}
		if hit {
			hits = append(hits, i)
		}
	}
	return hits
}

func readerPath(id string) string { return "/api/conversations/" + url.PathEscape(id) }

func (m *model) searchInside(query string, debounce bool) {
	m.reading.text = query
	m.reading.target, m.reading.targetID, m.reading.jumpMatch = -1, "", false
	m.loadReaderMatches(debounce)
}

func (m *model) loadReaderMatches(debounce bool) {
	r := &m.reading
	if r.stopSearch != nil {
		r.stopSearch()
		r.stopSearch = nil
	}
	r.searchRevision++
	revision := r.searchRevision
	r.matches = nil
	query := strings.TrimSpace(r.text)
	r.searching = query != ""
	if !r.searching {
		return
	}
	d := m.reader
	// 搜索正文、思考与文件名时不占用绘制线程，旧会话的结果不得改变当前阅读位置。
	run := func() {
		if revision != r.searchRevision {
			return
		}
		ctx, cancel := context.WithCancel(m.ctx)
		r.stopSearch = cancel
		go func() {
			defer cancel()
			var result struct{ Seqs []int }
			err := m.request(ctx, "GET", readerPath(d.ID)+"/matches?q="+url.QueryEscape(query), &result)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				result.Seqs = nil
			} else if result.Seqs == nil {
				result.Seqs = []int{}
			}
			hits := readerHits(d.Messages, query, result.Seqs)
			m.post(func() {
				if revision != r.searchRevision || d.ID != m.reader.ID {
					return
				}
				m.finishReaderSearch(hits)
				if err != nil {
					m.notice(tr("索引暂不可用，已按原文查找"))
				}
			})
		}()
	}
	if debounce {
		r.stopSearch = m.application.PostAfter(180*time.Millisecond, run)
	} else {
		run()
	}
}

func (m *model) finishReaderSearch(hits []int) {
	r := &m.reading
	r.searching = false
	r.matches = hits
	if len(hits) == 0 {
		r.target, r.targetID, r.jumpMatch = -1, "", false
	} else if r.target < 0 || !slices.Contains(hits, r.target) {
		m.jumpReader(hits[0])
	}
}

func (m *model) copyReaderText(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if copyText(text) {
		m.notice(tr("已复制到剪贴板"))
	} else {
		m.notice(tr("复制失败，请重试"))
	}
}

func (m *model) copyReaderMarkdown(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		defer cancel()
		response, err := m.get(ctx, "GET", readerPath(id)+"/markdown")
		var body []byte
		if err == nil {
			defer response.Body.Close()
			body, err = io.ReadAll(response.Body)
		}
		m.post(func() {
			if err != nil {
				m.fail(err)
				return
			}
			if id == m.reader.ID {
				m.copyReaderText(string(body))
			}
		})
	}()
}

func (m *model) read() {
	d := m.reader
	if d.ID != "" {
		m.prepareReader()
	}
	r := &m.reading
	ui.Container().Width(0).Grow(1).FillHeight().Children(func() {
		var canReturn, canReadLatest bool
		if d.ID == "" {
			m.readerEmpty()
		} else {
			ui.Column().FillWidth().Items(ui.Center).Children(m.readerHeader)
			divider()
			if r.panel == "continue" {
				m.continuePanel()
			} else {
				if r.panel == "find" || r.text != "" {
					m.readerFind()
				}
				if r.panel == "questions" {
					m.readerOutline()
				}
				if r.panel == "meta" {
					m.readerSettings()
				}
				if len(d.Messages) == 0 {
					ui.Text(tr("这段对话没有可显示的消息")).Muted().Grow(1)
				} else {
					canReturn, canReadLatest = m.readerStream()
				}
			}
		}
		divider()
		ui.Row().FillWidth().Height(41).Items(ui.Center).Gap(6).PadX(18).Children(func() {
			t := ui.PageTheme()
			label, color := m.status, t.Success
			if m.service.Port == 0 {
				color = t.Warning
				if label == "" {
					label = tr("校验中")
				}
			} else if label == "" {
				label = tr("本机在线")
			} else {
				color = t.MutedForeground
			}
			ui.Row().Size(7, 7).Radius(4).Background(color)
			ui.Text(label).FontSize(12).Muted().Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if n := len(d.Messages); n > 0 && r.panel != "continue" {
				if canReadLatest && ui.Button(tr("回到最新")).XSmall().Ghost().Clicked() {
					// 只结束会话内检索，保留左栏搜索条件和返回入口。
					m.searchInside("", false)
					r.panel = ""
					m.readLatest()
				}
				if canReturn && m.tool("arrow.up.to.line", tr("回到开头")).Clicked() {
					m.seekReader(0)
				}
				ui.Textf(tr("%d 条消息"), n).Muted().FontSize(12)
			}
		})
	})
}

func (m *model) readerEmpty() {
	ui.Column().FillWidth().Grow(1).Items(ui.Center).Justify(ui.Center).Gap(14).Children(func() {
		switch {
		case m.loading || m.selected != "":
			ui.Text(tr("正在读取对话…")).Muted()
		case len(m.rows) > 0:
			ui.Text(tr("未能载入原文")).Bold()
			if ui.Button(tr("重试")).Small().Clicked() {
				m.refresh()
			}
		case m.query != "" || m.filter != "" || m.manage.timeRange != "" || m.manage.tag != "" || m.manage.sourceArchive != "" || m.manage.project != "":
			m.icon("tool:magnifyingglass", 32)
			ui.Text(tr("没有匹配的对话")).FontSize(18).Bold()
			if ui.Button(tr("清除筛选")).Small().Clicked() {
				m.query = ""
				m.choose("", false)
			}
		case m.starred:
			m.icon("tool:star", 32)
			ui.Text(tr("还没有收藏的对话")).FontSize(18).Bold()
			ui.Text(tr("点对话标题旁的星标，就能在这里找到它。")).Muted().FontSize(12)
			if ui.Button(tr("返回全部对话")).Small().Outline().Clicked() {
				m.choose("", false)
			}
		default:
			m.icon("memodock", 68)
			ui.Text(tr("在本机归档你的AI对话")).Bold().FontSize(20)
			ui.Wrap(tr("同步本机对话、导入文件，或从其他设备恢复资料。")).Muted()
			ui.Row().Gap(8).Children(func() {
				if ui.Button(tr("同步本地来源")).Primary().Disabled(m.syncing).Clicked() {
					m.sync()
				}
				if ui.Button(tr("从文件导入")).Outline().Clicked() {
					m.openView("import", "")
				}
				if ui.Button(tr("设备互联")).Outline().Clicked() {
					m.openView("device", "")
				}
			})
		}
	})
}

func (m *model) readerHeader() {
	d := m.reader
	r := &m.reading
	t := ui.PageTheme()
	ui.Column().FillWidth().MaxWidth(readerWidth + 40).PadX(20).PadY(12).Gap(5).Children(func() {
		ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
			// 标题按实际可用宽度换行，悬停时仍能读到超出两行的文字。
			ui.Wrap(conversationTitle(d.Title)).Width(0).Grow(1).Bold().FontSize(19).LineHeight(24).MaxLines(2).EllipsisTooltip(true)
			if r.panel == "continue" {
				if ui.Button(tr("返回阅读")).Icon(m.symbol("chevron.left")).Small().Outline().Shrink(0).Clicked() {
					r.panel = ""
				}
				return
			}
			if m.starButton(d.Starred).Shrink(0).Disabled(m.starring).Clicked() {
				m.star()
			}
			if ui.Button(tr("导入与续聊")).Primary().Small().Shrink(0).Radius(8).Disabled(len(d.Messages) == 0).Clicked() {
				m.openContinue()
			}
		})
		ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
			brand := d.brand()
			m.icon(brand, 16)
			meta := m.platformName(brand)
			if d.SourceArchive == "archived" || d.SourceArchive == "active" || m.manage.sourceArchive == "unknown" {
				meta += "  ·  " + sourceArchiveLabel(d.SourceArchive)
			}
			if model := strings.TrimSpace(d.Model); model != "" && !strings.EqualFold(model, meta) && !strings.EqualFold(model, d.Platform) {
				meta += "  ·  " + model
			}
			if len(d.Tags) > 0 {
				meta += "  ·  #" + strings.Join(d.Tags, "  #")
			}
			ui.Text(meta).Muted().FontSize(12).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if stamp := localStamp(d.UpdatedAt, time.Now(), true); stamp != "" {
				ui.Text(stamp).Muted().FontSize(12).Shrink(0).MarginRight(6)
			}
			if r.panel == "continue" {
				return
			}
			// 窄窗优先保留操作名称，给来源、标签和更新时间留出空间。
			width := m.readerPaneWidth()
			action := func(name, label string) ui.Box {
				button := ui.Button(label).Ghost().XSmall().PadX(4).Height(28).Shrink(0)
				if width >= 680 {
					button.Icon(m.symbol(name))
				}
				return button
			}
			outline := action("list.bullet", tr("目录")).Tooltip(tr("提问目录")).Disabled(len(r.questions) == 0)
			if r.panel == "questions" {
				outline.Background(t.Selection)
			}
			if outline.Clicked() {
				if r.panel == "questions" {
					r.panel = ""
				} else {
					r.panel = "questions"
				}
			}
			find := action("magnifyingglass", tr("查找")).Tooltip(tr("查找当前对话 ") + searchKeys)
			if r.panel == "find" || r.text != "" {
				find.Background(t.Selection)
			}
			if find.Clicked() {
				m.findReader()
			}
			if action("doc.on.doc", tr("复制全文")).Clicked() {
				m.copyReaderMarkdown(d.ID)
			}
			ui.Column().Size(1, 15).Background(t.Border)
			if m.wideReading {
				if action("arrow.down.right.and.arrow.up.left", tr("显示列表")).Tooltip(tr("退出专注阅读")).Clicked() {
					m.wideReading = false
				}
			} else if action("arrow.up.left.and.arrow.down.right", tr("专注")).Tooltip(tr("专注阅读")).Clicked() {
				m.wideReading = true
			}
			more := action("ellipsis", tr("更多")).Tooltip(tr("重命名、管理标签、导出和删除"))
			if r.panel == "meta" {
				more.Background(t.Selection)
			}
			if more.Clicked() {
				if r.panel == "meta" {
					r.panel = ""
				} else {
					r.panel = "meta"
					r.editTitle = d.Title
					r.editTag = ""
					r.removeTag = ""
				}
			}
		})
	})
}

func (m *model) readerFind() {
	r := &m.reading
	ui.Row().FillWidth().PadX(12).PadY(7).Gap(5).Items(ui.Center).Background(ui.PageTheme().Muted).Children(func() {
		field := ui.TextField(&r.text, tr("查找当前对话"), tr("查找正文、思考或文件名")).Small().Grow(1)
		if r.focusField {
			field.RequestFocus()
			r.focusField = false
		}
		if field.Changed() {
			m.searchInside(r.text, true)
		}
		i := slices.Index(r.matches, r.target)
		n := len(r.matches)
		if r.searching {
			ui.Text(tr("查找中")).Muted().FontSize(12)
		} else {
			ui.Textf("%d / %d", i+1, n).FontSize(12).Muted()
		}
		if m.tool("chevron.up", tr("上一个匹配")).Disabled(n == 0).Clicked() {
			m.jumpReader(r.matches[(max(0, i)+n-1)%n])
		}
		if m.tool("chevron.down", tr("下一个匹配")).Disabled(n == 0).Clicked() || field.Submitted() && n > 0 {
			m.jumpReader(r.matches[(i+1)%n])
		}
		if ui.Button(tr("关闭")).XSmall().Ghost().Clicked() {
			m.searchInside("", false)
			if r.panel == "find" {
				r.panel = ""
			}
		}
	})
}

func (m *model) readerOutline() {
	r := &m.reading
	ui.Key(r.stamp + ":questions")
	ui.Scroll().Lazy().Height(min(170, float32(len(r.questions)*31+10))).FillWidth().PadX(12).PadY(5).Gap(3).Scrollbars().Background(ui.PageTheme().Muted).Children(func() {
		ui.Each(r.questions, func(i int) int { return i }, func(i int) {
			n, _ := slices.BinarySearch(r.questions, i)
			msg := m.reader.Messages[i]
			title := singleLine(msg.Content)
			if title == "" {
				title = tr("附件提问")
			}
			item := ui.Row().FillWidth().Height(28).Items(ui.Center).Gap(8).PadX(8)
			item = hit(item, title, i == r.target)
			item.Children(func() { ui.Textf("%d", n+1).Muted(); ui.Text(title).Grow(1).Ellipsis().EllipsisTooltip(true) })
			if item.Clicked() {
				r.panel = ""
				m.jumpReader(i)
			}
		})
	})
}

// 来源时间可能有分钟级偏差。只用它判断是否共用标题，顺序、复制与接力始终使用原消息。
func readerAdjacent(a, b message) bool {
	if a.Role == "" || a.Role != b.Role {
		return false
	}
	if a.CreatedAt == "" && b.CreatedAt == "" {
		return true
	}
	start, err := time.Parse(time.RFC3339, a.CreatedAt)
	if err != nil {
		return false
	}
	end, err := time.Parse(time.RFC3339, b.CreatedAt)
	if err != nil || end.Sub(start).Abs() > 10*time.Minute {
		return false
	}
	start, end = start.Local(), end.Local()
	return start.Year() == end.Year() && start.YearDay() == end.YearDay()
}

// 短提问按字宽收窄；宽屏仍为正文留出左侧空白，窄屏允许自动换行。
func (m *model) readerQuestion(msg message, index int, now time.Time) {
	r := &m.reading
	t := ui.PageTheme()
	width := float32(readerWidth - 24)
	preview, clipped := r.page.clipped[msg.ID]
	if !clipped {
		preview = msg.Content
	}
	if !(clipped && r.expanded[msg.ID]) && len(msg.Attachments) == 0 && !r.thoughts[msg.ID] {
		width = 660
		if !strings.ContainsAny(preview, "\n\t") {
			units := float32(0)
			for _, ch := range preview {
				if ch < 128 {
					units += 0.65
				} else {
					units++
				}
				if units > 70 {
					break
				}
			}
			width = min(width, max(130, 52+units*float32(16+m.zoom)))
		}
	}
	bg := t.Muted
	if index == r.target {
		bg = t.Selection
	}
	ui.Column().FillWidth().MaxWidth(readerWidth).PadX(12).PadTop(4).Gap(3).Children(func() {
		ui.Row().FillWidth().Justify(ui.End).PadLeft(24).Children(func() {
			ui.Column().FillWidth().MaxWidth(width).PadX(15).PadY(9).Radius(17).Gap(6).Background(bg).Children(func() {
				m.readerBody(msg)
			})
		})
		ui.Row().FillWidth().Justify(ui.End).Items(ui.Center).Gap(5).Children(func() {
			if stamp := localStamp(msg.CreatedAt, now, true); stamp != "" {
				ui.Text(stamp).Muted().FontSize(11).Ellipsis()
			}
			m.readerActions(msg, index, now)
			m.readerExpansion(msg)
		})
	})
}

func (m *model) readerMessage(first int, now time.Time) {
	r := &m.reading
	t := ui.PageTheme()
	msg := m.reader.Messages[first]
	if msg.Role == "user" {
		m.readerQuestion(msg, first, now)
		return
	}
	head := first == 0 || !readerAdjacent(m.reader.Messages[first-1], msg)
	tail := first+1 == len(m.reader.Messages) || !readerAdjacent(msg, m.reader.Messages[first+1])
	single := head && tail
	icon := m.reader.brand()
	label := m.platformName(icon)
	switch msg.Role {
	case "system":
		label, icon = tr("系统"), "gearshape"
	default:
		if label == "" {
			label = tr("助手")
		}
	}
	box := ui.Column().FillWidth().MaxWidth(readerWidth).Gap(7).PadX(12).PadY(3).Radius(12)
	if head {
		box.PadTop(9)
	}
	if tail {
		box.PadBottom(9)
	}
	if single && first == r.target {
		box.Background(t.Selection)
	}
	box.Children(func() {
		if head {
			ui.Row().FillWidth().Gap(7).Items(ui.Center).Children(func() {
				m.icon(icon, 19)
				ui.Text(label).Muted().FontSize(13)
				ui.Text(localStamp(msg.CreatedAt, now, true)).Muted().FontSize(12).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				if single {
					m.readerActions(msg, first, now)
				}
			})
		}
		if single {
			m.readerBody(msg)
			return
		}
		row := ui.Row().FillWidth().Gap(6).Items(ui.Start).HitWith(ui.ID(), "", gfx.HitOptions{Presentational: true})
		if first == r.target {
			row.Background(t.Selection).Radius(7)
		}
		var tools ui.Box
		row.Children(func() {
			ui.Column().Width(0).Grow(1).Gap(6).Children(func() {
				m.readerBody(msg)
			})
			tools = m.readerActions(msg, first, now)
		})
		// 分组中的单条操作在悬停或键盘聚焦时显示，正文宽度保持稳定。
		if !row.StateWithin().Interacting() {
			tools.Opacity(0)
		}
	})
}

func (m *model) readerActions(msg message, index int, now time.Time) ui.Box {
	r := &m.reading
	if msg.Thinking != "" {
		caption := tr("思考")
		if r.thoughts[msg.ID] {
			caption = tr("收起思考")
		}
		if ui.Button(caption).Ghost().XSmall().Clicked() {
			r.thoughts[msg.ID] = !r.thoughts[msg.ID]
		}
	}
	hint := fmt.Sprintf(tr("第 %d 条消息"), index+1)
	if stamp := localStamp(msg.CreatedAt, now, true); stamp != "" {
		hint += " · " + stamp
	}
	tools := ui.Row().Shrink(0).Gap(2).Items(ui.Center)
	tools.Children(func() {
		if strings.TrimSpace(msg.Content) == "" {
			return
		}
		if m.tool("arrow.triangle.branch", tr("加入接力")).Height(24).Tooltip(tr("加入项目接力 · ") + hint).Clicked() {
			m.relayAdd(m.reader.ID, msg.Seq)
		}
		if m.tool("doc.on.doc", tr("复制")).Height(24).Tooltip(tr("复制 · ") + hint).Clicked() {
			m.copyReaderText(msg.Content)
		}
	})
	return tools
}

func (m *model) readerBody(msg message) {
	r := &m.reading
	if msg.Thinking != "" && r.thoughts[msg.ID] {
		m.readerMarkdown(msg.ID+":thought", msg.Thinking, true)
	}
	preview, long := r.page.clipped[msg.ID]
	body := msg.Content
	if long && !r.expanded[msg.ID] {
		body = preview
	}
	if body != "" {
		m.readerMarkdown(msg.ID, body, false)
	}
	if msg.Role != "user" {
		m.readerExpansion(msg)
	}
	m.readerAttachments(msg)
}

func (m *model) readerExpansion(msg message) {
	r := &m.reading
	if _, long := r.page.clipped[msg.ID]; long {
		action := tr("展开原文")
		if r.expanded[msg.ID] {
			action = tr("收起原文")
		}
		if ui.Button(action).Small().Ghost().Clicked() {
			r.expanded[msg.ID] = !r.expanded[msg.ID]
			// 收起正在阅读的长消息后，原来的行内偏移可能越过整条预览。
			if !r.expanded[msg.ID] && r.position.firstID == msg.ID && r.position.offset > 0 {
				r.list.ScrollTo(r.start, ui.ListStart)
				r.scrollTop = true
			}
		}
	}
}

func (m *model) patchReader(patch map[string]any) {
	id := m.reader.ID
	r := &m.reading
	if r.saving {
		return
	}
	r.saving = true
	m.api("PATCH", readerPath(id), patch, nil, func(err error) {
		if m.reader.ID == id {
			r.saving = false
		}
		if err != nil {
			m.fail(err)
			return
		}
		if m.reader.ID == id {
			m.selectRow(id)
		}
		if m.manage.filterOpen {
			m.loadReaderTags()
		}
		m.notice(tr("对话已保存"))
		m.refreshSoon()
	})
}

func (m *model) readerSettings() {
	d := m.reader
	r := &m.reading
	ui.Column().FillWidth().PadX(15).PadY(10).Gap(8).Background(ui.PageTheme().Muted).Children(func() {
		ui.Row().FillWidth().Gap(6).Children(func() {
			field := ui.TextField(&r.editTitle, tr("对话标题"), tr("输入标题")).Grow(1).Small()
			title := strings.TrimSpace(r.editTitle)
			canSave := title != "" && title != d.Title && !r.saving
			if ui.Button(tr("重命名")).Small().Disabled(!canSave).Clicked() || field.Submitted() && canSave {
				m.patchReader(map[string]any{"title": title})
			}
		})
		ui.Row().FillWidth().Gap(6).Children(func() {
			field := ui.TextField(&r.editTag, tr("添加标签"), tr("输入标签")).Grow(1).Small()
			tag := strings.TrimSpace(r.editTag)
			canAdd := tag != "" && !slices.Contains(d.Tags, tag) && len(d.Tags) < 20 && !r.saving
			if ui.Button(tr("添加")).Small().Disabled(!canAdd).Clicked() || field.Submitted() && canAdd {
				m.patchReader(map[string]any{"tags": append(slices.Clone(d.Tags), tag)})
				r.editTag = ""
			}
			if len(d.Tags) > 0 {
				ui.Select(&r.removeTag, append([]string{""}, d.Tags...), func(v string) string {
					if v == "" {
						return tr("选择标签")
					}
					return "#" + v
				}).Width(112).Small()
				if ui.Button(tr("移除")).Small().Outline().Disabled(r.removeTag == "" || r.saving).Clicked() {
					remaining := slices.DeleteFunc(slices.Clone(d.Tags), func(t string) bool { return t == r.removeTag })
					m.patchReader(map[string]any{"tags": remaining})
					r.removeTag = ""
				}
			}
		})
		if d.WorkspaceCwd != "" {
			ui.Row().FillWidth().Items(ui.Center).Gap(5).Children(func() {
				ui.Text(d.WorkspaceCwd).Grow(1).Ellipsis().EllipsisTooltip(true).Muted().FontSize(12)
				if ui.Button(tr("复制路径")).XSmall().Ghost().Clicked() {
					m.copyReaderText(d.WorkspaceCwd)
				}
				if ui.Button(tr(fileManagerName)).XSmall().Ghost().Clicked() {
					m.openAfterLayout(d.WorkspaceCwd, false, tr("工作目录不可用"))
				}
			})
		}
		ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
			if ui.Button(tr("导出 Markdown")).Small().Outline().Clicked() {
				file := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "\n", " ").Replace(short(d.Title, 60))
				if strings.TrimSpace(file) == "" {
					file = "MemoDock"
				}
				m.download(readerPath(d.ID)+"/markdown", nil, file+".md")
			}
			if strings.HasPrefix(d.URL, "https://") || strings.HasPrefix(d.URL, "http://") {
				if ui.Button(tr("原网页")).Small().Ghost().Clicked() {
					m.openAfterLayout(d.URL, true, tr("无法打开原网页"))
				}
			}
			ui.Spacer()
			if ui.Button(tr("删除对话")).Small().Ghost().Disabled(r.saving).Clicked() {
				id := d.ID
				m.confirm(tr("删除这段对话？"), short(d.Title, 96)+tr("\n删除后只能从备份恢复。"), func() {
					m.api("DELETE", readerPath(id), nil, nil, func(err error) {
						if err != nil {
							m.fail(err)
							return
						}
						if m.selected == id {
							m.selectRow("")
						}
						m.notice(tr("对话已删除"))
						m.refresh()
					})
				})
			}
			if ui.Button(tr("完成")).Small().Clicked() {
				r.panel = ""
			}
		})
	})
}
