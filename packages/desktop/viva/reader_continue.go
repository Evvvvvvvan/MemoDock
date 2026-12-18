package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

type continueDraft struct {
	transferState
	draftReady                                  bool
	mode, page, generation                      int
	goal, destination, prompt, original, status string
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

func (m *model) openContinue() {
	r := &m.reading
	r.panel = "continue"
	if r.draft == nil {
		r.draft = &continueDraft{mode: 12, destination: "ChatGPT"}
		r.draft.target = "codex"
		m.checkTransfer(r.draft)
	}
	r.draft.tab = "导入会话"
}

func (d *continueDraft) selectMessages(messages []message, which string) {
	d.selected = map[int]bool{}
	lastAssistant := -1
	for i, item := range messages {
		if item.Role == "assistant" {
			lastAssistant = i
		}
		if which == tr("全选") || which == tr("最近 6 条") && i >= len(messages)-6 || which == tr("关键消息") && item.Role == "user" {
			d.selected[item.Seq] = true
		}
	}
	if which == tr("关键消息") && lastAssistant >= 0 {
		d.selected[messages[lastAssistant].Seq] = true
	}
}

func (m *model) updateContinue(debounce bool) {
	d := m.reading.draft
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
	d.generation++
	version := d.generation
	d.prompt, d.original, d.editing = "", "", false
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
				Prompt                       string
				Included, Omitted, Truncated int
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
			d.status = fmt.Sprintf(tr("含 %d 条"), result.Included)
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

func (m *model) continuePanel() {
	d := m.reading.draft
	ui.Column().FillWidth().MaxWidth(readerWidth + 40).Self(ui.Center).Grow(1).PadX(20).PadY(14).Gap(10).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Choice(&d.tab, []string{"导入会话", "续聊稿"}, tr).Width(222).Height(29).FontSize(13).Disabled(d.busy)
			if d.tab == "导入会话" {
				ui.Text(tr("Antigravity 和网页 AI 可用续聊稿")).Width(0).Grow(1).TextEnd().Muted().FontSize(11).Ellipsis().EllipsisTooltip(true)
			} else {
				ui.Spacer()
			}
		})
		ui.Key(d.tab)
		if d.tab == "导入会话" {
			m.transferPanel(d)
			return
		}
		// 编辑与选取只影响续聊稿，导入会话时无须构建截断的提示词。
		if !d.draftReady {
			d.draftReady = true
			d.selectMessages(m.reader.Messages, tr("最近 6 条"))
			m.updateContinue(false)
		}
		ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Text(tr("目标平台")).Muted().FontSize(12)
			ui.Select(&d.destination, []string{"Antigravity", "ChatGPT", "Claude", "Gemini", "DeepSeek"}, func(v string) string { return v }).Width(145).Small()
			ui.Spacer()
			if ui.Select(&d.mode, []int{6, 12, 24, 0}, func(v int) string {
				if v == 0 {
					return tr("自选消息")
				}
				return fmt.Sprintf(tr("最近 %d 条"), v)
			}).Width(135).Small().Changed() {
				m.updateContinue(false)
			}
		})
		if d.mode == 0 {
			m.continueSelection(d)
		}
		if ui.TextField(&d.goal, tr("接下来的目标"), tr("接下来想让 AI 做什么？（可选）")).FillWidth().Small().Changed() {
			m.updateContinue(true)
		}
		if ui.Checkbox(&d.hideSource, tr("隐藏页眉中的工作目录和原始链接")).Changed() {
			m.updateContinue(false)
		}
		ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
			ui.Text(d.status).FontSize(12).Muted().Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if d.original != "" {
				if d.original != d.prompt && ui.Button(tr("还原")).XSmall().Ghost().Clicked() {
					d.prompt = d.original
				}
				edit := tr("编辑预览")
				if d.editing {
					edit = tr("完成编辑")
				}
				if ui.Button(edit).XSmall().Outline().Clicked() {
					d.editing = !d.editing
				}
			} else if !d.loading && (d.mode != 0 || len(d.selected) > 0) && ui.Button(tr("重试")).XSmall().Clicked() {
				m.updateContinue(false)
			}
		})
		ui.TextArea(&d.prompt, tr("续聊预览"), d.status).ReadOnly(!d.editing).FillWidth().Grow(1)
		hint := tr("仅复制预览文字，打开目标应用后请自行粘贴。")
		if d.original != d.prompt {
			hint = tr("改变消息范围、续聊目标或隐藏选项会重新生成预览并覆盖编辑。")
		}
		ui.Text(hint).FontSize(11).Muted().Ellipsis().EllipsisTooltip(true)
		ui.Row().FillWidth().Gap(7).Items(ui.Center).Children(func() {
			disabled := d.loading || strings.TrimSpace(d.prompt) == ""
			if ui.Button(tr("复制续聊稿")).Small().Outline().Disabled(disabled).Clicked() {
				m.copyReaderText(d.prompt)
			}
			ui.Spacer()
			if ui.Button(tr("复制并打开")).Small().Primary().Disabled(disabled).Clicked() {
				if !copyText(d.prompt) {
					m.notice(tr("无法写入剪贴板"))
				} else if d.destination == "Antigravity" {
					if runtime.GOOS != "darwin" || exec.Command("/usr/bin/open", "-b", "com.google.antigravity").Run() != nil {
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

func (m *model) continueSelection(d *continueDraft) {
	msgs := m.reader.Messages
	const perPage = 20
	ui.Row().FillWidth().Gap(4).Items(ui.Center).Children(func() {
		for i, kind := range []string{tr("全选"), tr("最近 6 条"), tr("关键消息"), tr("清空")} {
			ui.KeyInt(i)
			if ui.Button(kind).XSmall().Ghost().Clicked() {
				d.selectMessages(msgs, kind)
				m.updateContinue(true)
			}
		}
		ui.Textf(tr("已选 %d"), len(d.selected)).Muted().FontSize(11).Grow(1).Ellipsis()
		if len(msgs) > perPage {
			if ui.Button("‹").XSmall().Disabled(d.page == 0).Clicked() {
				d.page--
			}
			ui.Text(strconv.Itoa(d.page + 1)).Muted()
			if ui.Button("›").XSmall().Disabled((d.page+1)*perPage >= len(msgs)).Clicked() {
				d.page++
			}
		}
	})
	ui.KeyInt(d.page)
	ui.Scroll().Height(110).FillWidth().PadX(4).PadY(4).Gap(3).Scrollbars().Children(func() {
		for i := d.page * perPage; i < min(len(msgs), (d.page+1)*perPage); i++ {
			msg := msgs[i]
			checked := d.selected[msg.Seq]
			ui.Key(msg.ID)
			row := hit(ui.Row().FillWidth().Height(25).Radius(4).PadX(6).Items(ui.Center).Gap(5), tr("选择消息"), checked)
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
