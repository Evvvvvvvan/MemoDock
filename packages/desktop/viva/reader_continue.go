package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

const continuePageSize = 20

type continueDraft struct {
	transferState
	draftReady, revealLatest, preserved         bool
	mode, page, generation                      int
	goal, destination, prompt, original, status string
	sourceHeader, privateHeader                 string
	headerConflict                              bool
	selected                                    map[int]bool
	hideSource, loading, editing                bool
	stop                                        func()
}

var continueSites = map[string]string{
	"ChatGPT":  "https://chatgpt.com",
	"Claude":   "https://claude.ai/new",
	"Gemini":   "https://gemini.google.com/app",
	"DeepSeek": "https://chat.deepseek.com",
}

// 同一会话重读后只保留用户输入，不沿用旧的导入结果、消息序号或进行中的请求。
func (d *continueDraft) afterSync(messages []message) *continueDraft {
	fresh := &continueDraft{mode: d.mode, destination: d.destination, goal: d.goal, hideSource: d.hideSource}
	fresh.tab, fresh.target, fresh.chosenCwd = d.tab, d.target, d.chosenCwd
	fresh.info.Cwd = d.chosenCwd
	if d.mode == 0 || d.prompt != d.original || d.preserved {
		fresh.draftReady, fresh.preserved = true, d.original != ""
		fresh.original, fresh.prompt, fresh.editing = d.original, d.prompt, d.editing
		fresh.sourceHeader, fresh.privateHeader, fresh.headerConflict = d.sourceHeader, d.privateHeader, d.headerConflict
		// 保留手写稿会跳过首次初始化，之后切到自选时仍需可写的空选区。
		fresh.selected = map[int]bool{}
		fresh.page = (len(messages) - 1) / continuePageSize
		fresh.revealLatest = true
		fresh.status = tr("原文已更新，保留了你的编辑")
	}
	if fresh.mode == 0 {
		fresh.status = tr("原文已更新，请重新选取消息")
	}
	return fresh
}

func (m *model) openContinue() {
	r := &m.reading
	r.panel = "continue"
	if r.draft == nil {
		r.draft = &continueDraft{mode: 12, destination: "ChatGPT"}
	}
	d := r.draft
	d.tab = "导入会话"
	if !d.checking && !d.busy && (!d.info.Codex || d.problem != "") {
		m.checkTransfer(d)
	}
}

func (d *continueDraft) selectMessages(messages []message, which string) {
	d.selected = map[int]bool{}
	if which == tr("最近 6 条") {
		d.page = (len(messages) - 1) / continuePageSize
		d.revealLatest = true
		for _, item := range messages[max(0, len(messages)-6):] {
			d.selected[item.Seq] = true
		}
		return
	}
	lastAssistant := -1
	for i, item := range messages {
		if item.Role == "assistant" {
			lastAssistant = i
		}
		if which == tr("全选") || which == tr("关键消息") && item.Role == "user" {
			d.selected[item.Seq] = true
		}
	}
	if which == tr("关键消息") && lastAssistant >= 0 {
		d.selected[messages[lastAssistant].Seq] = true
	}
}

// 正文编辑与来源开关互不覆盖。若页眉本身被改过，保留编辑并暂停复制，避免误发原路径。
func (m *model) changeDraftSource(d *continueDraft) {
	d.headerConflict = false
	if d.sourceHeader != "" && (d.preserved || d.prompt != d.original) {
		from, to := d.sourceHeader, d.privateHeader
		if !d.hideSource {
			from, to = to, from
		}
		if strings.HasPrefix(d.original, from) && strings.HasPrefix(d.prompt, from) {
			d.original = to + d.original[len(from):]
			d.prompt = to + d.prompt[len(from):]
			d.generation++
			d.loading = false
			d.status = tr("已更新页眉，保留了正文编辑")
			return
		}
		d.headerConflict = d.hideSource && strings.HasPrefix(d.original, d.sourceHeader)
	}
	m.updateContinue(false)
}

func (m *model) updateContinue(debounce bool) {
	d := m.reading.draft
	if d.preserved || d.original != d.prompt {
		// 选项变化只标记待更新，明确确认并且重新生成成功后才替换手写稿。
		d.generation++
		d.preserved, d.loading = true, false
		d.status = tr("选项已变，预览仍是原稿")
		if d.mode == 0 && len(d.selected) == 0 {
			d.status = tr("请至少选择一条消息")
		}
		return
	}
	m.generateContinue(debounce)
}

func (m *model) generateContinue(debounce bool) {
	d := m.reading.draft
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
	d.generation++
	version := d.generation
	if !d.preserved {
		d.prompt, d.original, d.editing = "", "", false
		d.sourceHeader, d.privateHeader, d.headerConflict = "", "", false
	}
	d.loading = d.mode != 0 || len(d.selected) > 0
	if !d.loading {
		d.status = tr("请至少选择一条消息")
		return
	}
	d.status = tr("正在生成预览…")
	request := func() {
		if m.reading.draft != d || d.generation != version {
			return
		}
		d.stop = nil
		params := map[string]any{
			"id": m.reader.ID, "syncedAt": m.reader.SyncedAt, "maxMessages": d.mode,
			"userGoal": d.goal, "hideSource": d.hideSource, "english": useEnglish.Load(),
		}
		if d.mode == 0 {
			seqs := make([]int, 0, len(d.selected))
			for seq := range d.selected {
				seqs = append(seqs, seq)
			}
			params["selected"] = seqs
		}
		m.backend("readerContinuation", []any{params}, nil, func(raw json.RawMessage, err error) {
			// 输入变化或切换会话后，原预览不可覆盖新内容。
			if m.reading.draft != d || d.generation != version {
				return
			}
			d.loading = false
			var result struct {
				Prompt, SourceHeader, PrivateHeader  string
				Included, Omitted, Truncated, Masked int
			}
			if err == nil {
				err = json.Unmarshal(raw, &result)
			}
			if err != nil {
				d.status = tr("预览生成失败")
				m.fail(err)
				return
			}
			d.original, d.prompt = result.Prompt, result.Prompt
			d.sourceHeader, d.privateHeader, d.headerConflict = result.SourceHeader, result.PrivateHeader, false
			d.preserved, d.editing = false, false
			d.status = fmt.Sprintf(tr("含 %d 条"), result.Included)
			if result.Masked > 0 {
				d.status += fmt.Sprintf(tr(" · 遮盖 %d 处"), result.Masked)
			}
			if result.Omitted > 0 {
				d.status += fmt.Sprintf(tr(" · 省略 %d 条"), result.Omitted)
			}
			if result.Truncated > 0 {
				d.status += fmt.Sprintf(tr(" · 截断 %d 条"), result.Truncated)
			}
		})
	}
	if debounce {
		d.stop = m.application.PostAfter(240*time.Millisecond, request)
	} else {
		request()
	}
}

func (m *model) openTraeDraft(text string) {
	if !copyText(text) {
		m.notice(tr("无法写入剪贴板"))
		return
	}
	if !openProjectApp("trae_cn", "") {
		m.notice(tr("已复制，请手动打开目标平台"))
		return
	}
	m.notice(tr("已复制，请在目标平台粘贴"))
}

func (m *model) continuePanel() {
	d := m.reading.draft
	showLabels := m.readerPaneWidth() >= 600
	gap, pad := float32(10), float32(14)
	if ui.PageBounds().Height < 700 {
		gap, pad = 6, 9
	}
	ui.Column().FillWidth().MaxWidth(readerWidth + 40).Self(ui.Center).Grow(1).PadX(20).PadY(pad).Gap(gap).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Choice(&d.tab, []string{"导入会话", "续聊稿"}, tr).Width(222).Height(29).FontSize(13).Disabled(d.busy)
			ui.Spacer()
			if d.tab == "导入会话" && !d.reviewing && d.info.Count > 0 {
				m.destinationSwitch(d)
			} else if d.tab == "续聊稿" && !d.editing {
				if showLabels {
					ui.Text(tr("选择消息")).Muted().FontSize(12)
				}
				if ui.Select(&d.mode, []int{6, 12, 24, 0}, func(v int) string {
					if v == 0 {
						return tr("自选消息")
					}
					return fmt.Sprintf(tr("最近 %d 条"), v)
				}).Width(135).Small().Changed() {
					m.updateContinue(false)
				}
			}
		})
		ui.Key(d.tab)
		if d.tab == "导入会话" {
			if !d.checking && d.problem == "" && d.info.Count == 0 {
				m.checkTransfer(d)
			}
			m.transferPanel(d)
			return
		}
		// 编辑与选取只影响续聊稿，导入会话时无须构建截断的提示词。
		if !d.draftReady {
			d.draftReady = true
			d.selectMessages(m.reader.Messages, tr("最近 6 条"))
			m.updateContinue(false)
		}
		if !d.editing {
			m.continueOptions(d)
		}
		ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
			ui.Text(tr("续聊预览")).Bold().FontSize(14)
			ui.Text(d.status).FontSize(12).Muted().Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if d.original != "" {
				if d.preserved {
					if ui.Button(tr("重新生成")).XSmall().Outline().Disabled(d.loading || d.editing || d.mode == 0 && len(d.selected) == 0).Clicked() {
						m.confirm(tr("替换手写稿？"), tr("按最新原文重新生成会替换当前编辑。"), func() {
							if m.reading.draft == d {
								m.generateContinue(false)
							}
						})
					}
				} else if d.original != d.prompt && ui.Button(tr("还原")).XSmall().Ghost().Clicked() {
					d.prompt = d.original
				}
				edit := tr("编辑预览")
				if d.editing {
					edit = tr("完成编辑")
				}
				if ui.Button(edit).XSmall().Outline().Disabled(d.loading).Clicked() {
					d.editing = !d.editing
				}
			} else if !d.loading && (d.mode != 0 || len(d.selected) > 0) && ui.Button(tr("重试")).XSmall().Clicked() {
				m.updateContinue(false)
			}
		})
		ui.TextArea(&d.prompt, tr("续聊预览"), d.status).ReadOnly(!d.editing).FillWidth().Grow(1)
		hint := tr("仅复制预览文字，打开目标应用后请自行粘贴。")
		if d.destination == "Grok Bot" {
			hint = tr("填入默认机器人的空输入框，最多 1,000 字符，不自动发送。")
		}
		if d.headerConflict {
			hint = tr("页眉已编辑，无法自动隐藏。请重新生成或取消隐藏后再复制。")
		} else if d.preserved {
			hint = tr("确认重新生成后才会替换原稿。请先核对预览。")
		} else if d.original != d.prompt {
			hint = tr("复制时会使用你的编辑。请检查私人信息。")
		}
		ui.Wrap(hint).FillWidth().FontSize(12).LineHeight(16).Muted()
		ui.Row().FillWidth().Gap(7).Items(ui.Center).Children(func() {
			disabled := d.loading || d.headerConflict || strings.TrimSpace(d.prompt) == ""
			if ui.Button(tr("复制续聊稿")).Small().Outline().Disabled(disabled).Clicked() {
				m.copyReaderText(d.prompt)
			}
			ui.Spacer()
			if showLabels {
				ui.Text(tr("目标平台")).Muted().FontSize(12)
			}
			ui.Select(&d.destination, []string{"Antigravity", "Trae CN", "Grok Bot", "ChatGPT", "Claude", "Gemini", "DeepSeek"}, func(v string) string {
				if continueSites[v] != "" {
					return tr("网页AI") + " · " + v
				}
				return tr("本地Agent") + " · " + v
			}).Width(186).Small()
			if d.destination == "Grok Bot" {
				if ui.Button(tr("填入 Grok Bot")).Small().Primary().Disabled(disabled).Clicked() {
					status, problem := openBotDraft(d.prompt)
					m.notice(status + problem)
				}
				return
			}
			if ui.Button(tr("复制并打开")).Small().Primary().Disabled(disabled).Clicked() {
				if d.destination == "Trae CN" {
					text := d.prompt
					m.post(func() { m.openTraeDraft(text) })
					return
				}
				if !copyText(d.prompt) {
					m.notice(tr("无法写入剪贴板"))
				} else if d.destination == "Antigravity" {
					if openAntigravity() != nil {
						m.notice(tr("已复制，请手动打开 Antigravity"))
					} else {
						m.notice(tr("已复制，请在 Antigravity 新会话中粘贴"))
					}
				} else if !openPath(continueSites[d.destination], true) {
					m.notice(tr("已复制，请手动打开目标平台"))
				} else {
					m.notice(tr("已复制，请在目标平台粘贴"))
				}
			}
		})
	})
}

func (m *model) continueOptions(d *continueDraft) {
	if d.mode == 0 {
		m.continueSelection(d)
	}
	if ui.TextField(&d.goal, tr("接下来的目标"), tr("接下来想让 AI 做什么？（可选）")).FillWidth().Small().Changed() {
		m.updateContinue(true)
	}
	if ui.Checkbox(&d.hideSource, tr("隐藏页眉中的工作目录和原始链接")).Changed() {
		m.changeDraftSource(d)
	}
}

func (m *model) continueSelection(d *continueDraft) {
	msgs := m.reader.Messages
	lastPage := (len(msgs) - 1) / continuePageSize
	d.page = min(d.page, lastPage)
	ui.Row().FillWidth().Gap(4).Items(ui.Center).Children(func() {
		for i, kind := range []string{tr("全选"), tr("最近 6 条"), tr("关键消息"), tr("清空")} {
			ui.KeyInt(i)
			if ui.Button(kind).XSmall().Ghost().Clicked() {
				d.selectMessages(msgs, kind)
				m.updateContinue(true)
			}
		}
		ui.Textf(tr("已选 %d"), len(d.selected)).Muted().FontSize(11).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		if lastPage > 0 {
			if ui.Button("‹").XSmall().Tooltip(tr("上一页")).Disabled(d.page == 0).Clicked() {
				d.page--
			}
			ui.Textf("%d/%d", d.page+1, lastPage+1).Muted().FontSize(11)
			if ui.Button("›").XSmall().Tooltip(tr("下一页")).Disabled(d.page == lastPage).Clicked() {
				d.page++
			}
		}
	})
	// 从会话末尾划分页，最近六条留在同一页，页内和续聊稿均按原顺序排列。
	end := len(msgs) - (lastPage-d.page)*continuePageSize
	ui.KeyInt(d.page)
	area := ui.Scroll().Height(110).FillWidth().PadX(4).PadY(4).Gap(3).Scrollbars()
	if d.revealLatest {
		area.DrawOver(func(c *ui.DrawContext) {
			d.revealLatest = false
			area.ScrollState().ScrollToEnd()
			m.wake.Invalidate()
		})
	}
	area.Children(func() {
		for i := max(0, end-continuePageSize); i < end; i++ {
			msg := msgs[i]
			checked := d.selected[msg.Seq]
			ui.Key(msg.ID)
			row := hit(ui.Row().FillWidth().Height(25).Radius(4).PadX(6).Items(ui.Center).Gap(5), fmt.Sprintf(tr("第 %d 条消息"), i+1), checked)
			row.Children(func() {
				mark := "□"
				if checked {
					mark = "✓"
				}
				role := tr("助手")
				if msg.Role == "user" {
					role = tr("你")
				} else if msg.Role == "system" {
					role = tr("系统")
				}
				ui.Textf("%s %d · %s", mark, i+1, role).Width(88).Shrink(0).FontSize(12).Muted()
				ui.Text(singleLine(msg.Content)).Width(0).Grow(1).FontSize(12).Ellipsis().EllipsisTooltip(true)
			})
			if row.Clicked() {
				if checked {
					delete(d.selected, msg.Seq)
				} else {
					d.selected[msg.Seq] = true
				}
				m.updateContinue(true)
			}
		}
	})
}
