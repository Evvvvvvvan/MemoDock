package main

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type listManagement struct {
	filterOpen               bool
	timeRange, tag, batchTag string
	sourceArchive, project   string
	tags                     []string
	selection                map[string]bool
	scope                    string
	busy                     bool
	tagID                    int
}

func (m *model) resetFilters() {
	m.manage = listManagement{tagID: m.manage.tagID + 1}
}

func sourceArchiveLabel(state string) string {
	switch state {
	case "archived":
		return tr("已归档")
	case "active":
		return tr("未归档")
	case "unknown":
		return tr("状态未知")
	default:
		return tr("全部")
	}
}

func (m *model) extraFilters(params url.Values) {
	f := &m.manage
	if f.tag != "" {
		params.Set("tag", f.tag)
	}
	if f.sourceArchive != "" {
		params.Set("sourceArchive", f.sourceArchive)
	}
	if f.project != "" {
		dir := f.project
		if dir == noProject {
			dir = ""
		}
		params.Set("workspaceCwd", dir)
	}
	now := time.Now()
	var from time.Time
	switch f.timeRange {
	case "今天":
		from = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	case "近7天":
		from = now.Add(-7 * 24 * time.Hour)
	case "近30天":
		from = now.Add(-30 * 24 * time.Hour)
	}
	if !from.IsZero() {
		params.Set("from", from.UTC().Format("2006-01-02T15:04:05.000Z"))
	}
	// 翻页保留选择，搜索或筛选范围变化后禁止误操作上一组会话。
	scope := strings.Join([]string{params.Get("q"), params.Get("platform"), params.Get("starred"), f.tag, f.timeRange, f.sourceArchive, f.project}, "\x00")
	if len(params) == 0 {
		scope = "all"
	}
	if f.scope != scope {
		f.scope = scope
		f.selection = nil
		f.batchTag = ""
	}
}

func (m *model) setReaderTags(rows []tagSummary) {
	tags := []string{""}
	for _, t := range rows {
		tags = append(tags, t.Tag)
	}
	if !slices.Contains(tags, m.manage.tag) {
		tags = append(tags, m.manage.tag)
	}
	m.manage.tags = tags
}

func (m *model) loadReaderTags() {
	var data struct{ Tags []tagSummary }
	m.manage.tagID++
	rev := m.manage.tagID
	m.api("GET", "/api/tags", nil, &data, func(err error) {
		if rev != m.manage.tagID {
			return
		}
		if err != nil {
			m.fail(err)
			return
		}
		m.setReaderTags(data.Tags)
	})
}

func (m *model) listTools() {
	// Viva 对无修饰键的快捷键会自动避开文本输入、输入法组合和弹出的菜单。
	if m.canMoveReader() {
		up := ui.Shortcut(0, "up")
		down := ui.Shortcut(0, "down")
		prev := ui.Shortcut(0, "k")
		next := ui.Shortcut(0, "j")
		if up || prev {
			m.moveReader(-1)
		} else if down || next {
			m.moveReader(1)
		}
	}
	f := &m.manage
	var filters []string
	if f.project != "" {
		filters = append(filters, projectFilterLabel(f.project))
	}
	if m.filter != "" {
		filters = append(filters, m.platformName(m.filter))
	}
	if f.timeRange != "" {
		filters = append(filters, tr(f.timeRange))
	}
	if f.sourceArchive != "" {
		filters = append(filters, sourceArchiveLabel(f.sourceArchive))
	}
	if f.tag != "" {
		filters = append(filters, "#"+f.tag)
	}
	ui.Row().FillWidth().Height(34).PadX(10).Gap(2).Items(ui.Center).Children(func() {
		scope := tr("全部对话")
		switch {
		case m.starred:
			scope = tr("我的收藏")
		case m.query != "":
			scope = tr("搜索结果")
		}
		ui.Text(scope).PadLeft(5).Bold().FontSize(14).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		label := tr("筛选")
		if len(filters) > 0 {
			label = tr("已筛选")
		}
		reset := m.query != "" || len(filters) > 0 || m.starred
		compactTools := reset && m.listSplit.Pos < 324
		filter := ui.Button(label).Ghost().XSmall().PadX(5).Color(ui.PageTheme().MutedForeground)
		if !compactTools {
			filter.Icon(m.symbol("line.3.horizontal.decrease.circle"))
		}
		if f.filterOpen || len(filters) > 0 {
			filter.Background(ui.PageTheme().Selection).Color(ui.PageTheme().Info)
		}
		if filter.Clicked() {
			f.filterOpen = !f.filterOpen
			if f.filterOpen {
				m.loadReaderTags()
			}
		}
		if reset {
			if ui.Button(tr("重置")).XSmall().Ghost().PadX(5).Color(ui.PageTheme().Info).Clicked() {
				m.query = ""
				m.choose("", false)
			}
		}
		batch := tr("多选")
		if f.selection != nil {
			batch = tr("完成")
		}
		selectRows := ui.Button(batch).Ghost().XSmall().PadX(5).Color(ui.PageTheme().MutedForeground).Disabled(f.busy)
		if !compactTools {
			selectRows.Icon(m.symbol("checkmark.circle"))
		}
		if selectRows.Clicked() {
			if f.selection == nil {
				f.selection = map[string]bool{}
			} else {
				f.selection = nil
				f.batchTag = ""
			}
		}
	})
	if len(filters) > 0 && !f.filterOpen {
		ui.Text(strings.Join(filters, "  ·  ")).FillWidth().PadX(15).PadBottom(6).FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
	}
	if f.filterOpen {
		ui.Column().FillWidth().PadX(12).PadY(6).Gap(6).Children(func() {
			if f.project != "" {
				adminLine(func() {
					ui.Text(projectFilterLabel(f.project)).Width(0).Grow(1).FontSize(12).Ellipsis().EllipsisTooltip(true)
					if ui.Button(tr("全部项目")).XSmall().Ghost().Clicked() {
						f.project = ""
						m.searchList(false)
					}
				})
			}
			platforms := []string{""}
			for _, platform := range m.platforms {
				platforms = append(platforms, platform.ID)
			}
			if ui.Select(&m.filter, platforms, func(v string) string {
				if v == "" {
					return tr("全部来源")
				}
				return m.sourceLabel(v)
			}).FillWidth().Small().Changed() {
				m.searchList(false)
			}
			ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
				ui.Text(tr("来源归档状态")).Muted().FontSize(12)
				if ui.Select(&f.sourceArchive, []string{"", "archived", "active", "unknown"}, sourceArchiveLabel).Width(0).Grow(1).Small().Changed() {
					m.searchList(false)
				}
			})
			ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
				if ui.Select(&f.timeRange, []string{"", "今天", "近7天", "近30天"}, func(v string) string {
					if v == "" {
						return tr("全部时间")
					}
					return tr(v)
				}).Width(108).Small().Changed() {
					m.searchList(false)
				}
				tags := f.tags
				if len(tags) == 0 {
					tags = []string{""}
				}
				if ui.Select(&f.tag, tags, func(v string) string {
					if v == "" {
						return tr("全部标签")
					}
					return "#" + v
				}).Grow(1).Small().Changed() {
					m.searchList(false)
				}
			})
		})
	}
	if f.selection != nil {
		m.batchTools()
	}
}

func (m *model) rowCheck(row summary) {
	f := &m.manage
	if f.selection == nil {
		return
	}
	selected := f.selection[row.ID]
	label := tr("选择对话：") + short(row.Title, 32)
	if ui.Checkbox(&selected, "").Label(label).Size(18, 18).MarginX(4).HitExact().Tooltip(label).Disabled(f.busy || m.loading || m.chatView.failed).Changed() {
		if selected {
			f.selection[row.ID] = true
		} else {
			delete(f.selection, row.ID)
		}
	}
}

func (m *model) batchTools() {
	f := &m.manage
	unavailable := f.busy || m.loading || m.chatView.failed
	disabled := unavailable || len(f.selection) == 0
	ui.Column().FillWidth().PadX(11).PadY(6).Gap(6).Background(ui.PageTheme().Muted).Children(func() {
		ui.Row().FillWidth().Gap(4).Items(ui.Center).Children(func() {
			ui.Textf(tr("已选 %d"), len(f.selection)).Muted().FontSize(12)
			ui.Spacer()
			if ui.Button(tr("全选结果")).XSmall().PadX(5).Ghost().Disabled(unavailable).Clicked() {
				for _, id := range m.chatView.ids {
					f.selection[id] = true
				}
			}
			if ui.Button(tr("清空选择")).XSmall().PadX(5).Ghost().Disabled(disabled).Clicked() {
				clear(f.selection)
			}
		})
		ui.Row().FillWidth().Gap(4).Children(func() {
			for _, a := range []struct{ label, action string }{{tr("收藏"), "star"}, {tr("取消收藏"), "unstar"}, {tr("导出"), "export"}, {tr("删除"), "delete"}} {
				if a.action == "delete" {
					ui.Spacer()
				}
				if ui.Button(a.label).XSmall().PadX(5).Outline().Disabled(disabled).Clicked() {
					m.applyBatch(a.action)
				}
			}
		})
		ui.Row().FillWidth().Gap(5).Items(ui.Center).Children(func() {
			input := ui.TextField(&f.batchTag, tr("批量标签"), tr("输入标签")).Small().Grow(1)
			canApply := !disabled && strings.TrimSpace(f.batchTag) != ""
			if ui.Button(tr("添加标签")).Small().Disabled(!canApply).Clicked() || input.Submitted() && canApply {
				m.applyBatch("addTag")
			}
		})
	})
}

func (m *model) applyBatch(action string) {
	f := &m.manage
	if f.busy || m.loading || m.chatView.failed || len(f.selection) == 0 {
		return
	}
	ids := make([]string, 0, len(f.selection))
	for id := range f.selection {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if action == "export" {
		m.download("/api/export/zip", map[string]any{"ids": ids}, "memodock-"+time.Now().Format("2006-01-02")+".zip")
		return
	}
	payload := map[string]any{"ids": ids, "action": action}
	if action == "addTag" {
		payload["tag"] = strings.TrimSpace(f.batchTag)
	}
	scope := f.scope
	run := func() {
		f.busy = true
		var result struct{ Affected int }
		m.api("POST", "/api/conversations/batch", payload, &result, func(err error) {
			f.busy = false
			if err != nil {
				m.fail(err)
				return
			}
			if f.scope == scope {
				f.selection = nil
				f.batchTag = ""
			}
			if f.filterOpen {
				m.loadReaderTags()
			}
			if action == "delete" && slices.Contains(ids, m.selected) {
				m.selectRow("")
			}
			m.notice(fmt.Sprintf(tr("已处理 %d 条对话"), result.Affected))
			m.refresh()
		})
	}
	if action == "delete" {
		m.confirm(fmt.Sprintf(tr("删除选中的 %d 条对话？"), len(ids)), tr("包括当前屏幕外已选的对话。删除后只能从备份恢复。"), run)
		return
	}
	run()
}

func (m *model) canMoveReader() bool {
	return m.pane == "" && !m.readerOnly() && m.attachmentPreview.ID == "" &&
		!m.loading && len(m.rows) > 0 && m.manage.selection == nil && m.reading.panel != "continue"
}

func (m *model) moveReader(step int) {
	ids := m.chatView.ids
	if len(ids) == 0 {
		return
	}
	i := slices.Index(ids, m.selected)
	id := ids[min(len(ids)-1, max(0, i+step))]
	m.revealRow = id
	if id != m.selected {
		m.openReaderRow(id)
	}
}

func (m *model) readerKey(e gfx.KeyEvent) gfx.EventResult {
	if e.Release || e.Modifiers != 0 || !m.canMoveReader() {
		return gfx.EventResult{}
	}
	switch e.Key {
	case gfx.KeyUp:
		m.moveReader(-1)
	case gfx.KeyDown:
		m.moveReader(1)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (m *model) commandKey(e gfx.KeyEvent) gfx.EventResult {
	if e.Release || e.Modifiers != 0 || m.pane != "commands" || m.commandPending || m.commandCount == 0 {
		return gfx.EventResult{}
	}
	switch e.Key {
	case gfx.KeyUp:
		m.commandCursor = (m.commandCursor + m.commandCount - 1) % m.commandCount
	case gfx.KeyDown:
		m.commandCursor = (m.commandCursor + 1) % m.commandCount
	default:
		return gfx.EventResult{}
	}
	m.commandMoved = true
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (m *model) revealCommand(results ui.Box) {
	if !m.commandMoved || m.commandCount == 0 {
		return
	}
	m.commandMoved = false
	scroll := results.ScrollState()
	// 分组标题和分隔线不参与键盘选择，滚动时需计入它们占用的高度。
	top := commandHeaderHeight + commandGap + float32(m.commandCursor)*(commandRowHeight+commandGap)
	if len(m.commands) > 0 && m.commandCursor >= len(m.commands) {
		top += 1 + commandGap + commandHeaderHeight + commandGap
	}
	if top < scroll.Offset || top+commandRowHeight > scroll.Offset+scroll.Viewport {
		scroll.ScrollTo(top + (commandRowHeight-scroll.Viewport)/2)
	}
}

func (m *model) starButton(starred bool) ui.Box {
	if starred {
		return m.tool("star.fill", tr("取消收藏"))
	}
	return m.tool("star", tr("收藏"))
}

func (m *model) rowStar(row summary, show bool) {
	button := m.starButton(row.Starred).Size(22, 22).Disabled(m.starring || m.manage.busy)
	if state := button.State(); !row.Starred && !show && !state.Hovered && !state.FocusVisible {
		button.Opacity(0)
	}
	if button.Clicked() {
		m.starRow(row.ID)
	}
}
