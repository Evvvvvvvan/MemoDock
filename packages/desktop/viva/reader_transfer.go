package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/ui"
)

type transferInfo struct {
	Cwd                                        string
	Count, Masked, Turns, Merged, Users, Intro int
	LastUser, LastReply                        string
	Codex, Unanswered                          bool
	ReviewStart, ReviewPrevious                int
	Review                                     []struct{ Role, Text string }
}

type transferState struct {
	tab, target, problem       string
	checking, busy, quoteIntro bool
	reviewing                  bool
	reviewText                 string
	info                       transferInfo
	chosenCwd                  string
	thread, receipt            string
	zipPath, jsonlPath         string
}

func (m *model) checkTransfer(d *continueDraft) {
	m.loadTransfer(d, -1)
}

func (m *model) loadTransfer(d *continueDraft, start int) {
	d.reviewing, d.reviewText = start >= 0, ""
	d.checking, d.problem = true, ""
	// 重试期间不沿用旧检查结果，但保留用户在面板中选定的项目。
	d.info = transferInfo{Cwd: d.info.Cwd}
	params := map[string]any{"id": m.reader.ID, "syncedAt": m.reader.SyncedAt}
	if d.reviewing {
		params["reviewStart"] = start
	}
	m.backend("transferInfo", []any{params}, nil, func(raw json.RawMessage, err error) {
		if m.reading.draft != d {
			return
		}
		d.checking = false
		var info transferInfo
		if err == nil {
			err = json.Unmarshal(raw, &info)
		}
		if err != nil {
			d.problem = tr(err.Error())
			return
		}
		if d.reviewing {
			var text strings.Builder
			for i, line := range info.Review {
				role := tr("助手")
				if line.Role == "user" {
					role = tr("你")
				}
				fmt.Fprintf(&text, "%d · %s\n%s\n\n", info.ReviewStart+i+1, role, line.Text)
			}
			d.reviewText = text.String()
		}
		d.applyTransferInfo(info)
		if d.target == "" {
			d.target = "codex"
			if !info.Codex {
				d.target = "deepseek_harness"
			}
		}
	})
}

func (m *model) transferPanel(d *continueDraft) {
	info := d.info
	if info.Count == 0 {
		if d.checking {
			ui.Text(tr("正在核对可导入的正文…")).Muted()
		} else {
			ui.Wrap(d.problem).FillWidth().Muted()
			ui.Row().Gap(8).Children(func() {
				if ui.Button(tr("使用续聊稿")).Small().Primary().Clicked() {
					d.tab = "续聊稿"
				}
				if ui.Button(tr("重新检查")).Small().Outline().Clicked() {
					m.checkTransfer(d)
				}
			})
		}
		return
	}
	if d.reviewing {
		end := info.ReviewStart + len(info.Review)
		ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
			if ui.Button(tr("返回导入")).Small().Outline().Icon(m.symbol("chevron.left")).Clicked() {
				d.reviewText, d.reviewing, d.info.Review = "", false, nil
			}
			ui.Spacer()
			if m.tool("chevron.left", tr("上一页")).Disabled(info.ReviewStart == 0).Clicked() {
				m.loadTransfer(d, info.ReviewPrevious)
			}
			ui.Textf("%d–%d / %d", info.ReviewStart+1, end, info.Count).FontSize(12).Muted()
			if m.tool("chevron.right", tr("下一页")).Disabled(end >= info.Count).Clicked() {
				m.loadTransfer(d, end)
			}
		})
		ui.KeyInt(info.ReviewStart)
		ui.TextArea(&d.reviewText, tr("核对正文"), "").ReadOnly(true).FillWidth().Grow(1)
		ui.Wrap(tr("请核对自动遮盖的内容。只想带走部分消息时，切到续聊稿。")).FillWidth().Muted().FontSize(12)
		return
	}
	t := ui.PageTheme()
	// 宽窗并排比较三种导入方式，窄窗保留完整名称和各自的状态。
	width := ui.PageBounds().Width - m.sidebarWidth()
	if !m.readerOnly() {
		width -= m.listSplit.Pos
	}
	wide := width >= 642
	ui.Scroll().FillWidth().Grow(1).Gap(12).PadX(4).Scrollbars().Children(func() {
		var group ui.Box
		if wide {
			group = ui.Row().Gap(8)
		} else {
			group = ui.Column().Gap(2).Border(1, t.Border).Radius(10).Pad(3)
		}
		group.FillWidth().Children(func() {
			for _, item := range [][3]string{
				{"codex", "Codex", tr("直接导入")},
				{"deepseek_harness", "DeepSeek Harness", tr("通过 ZIP 导入")},
				{"claude_code", "Claude Code", tr("通过 JSONL 恢复")},
			} {
				id, title, label := item[0], item[1], item[2]
				switch {
				case id == "codex" && !info.Codex:
					label = tr("未检测到应用")
					if runtime.GOOS == "windows" {
						label = tr("会话目录尚未就绪")
					}
				case id == "codex" && d.thread != "":
					label = tr("会话已就绪")
				case id == "deepseek_harness" && d.zipPath != "", id == "claude_code" && d.jsonlPath != "":
					label = tr("文件已保存")
				}
				selected := id == d.target
				ui.Key(id)
				row := hit(ui.Row().Items(ui.Center).PadX(10).Gap(8), tr("导入目标 · ")+title, selected)
				if wide {
					border := t.Border
					if selected {
						border = t.Info
					}
					row.Width(0).Grow(1).Height(66).Radius(10).Border(1, border)
				} else {
					row.FillWidth().Height(36)
				}
				row.Children(func() {
					m.icon(id, 24)
					ui.Column().Width(0).Grow(1).Gap(4).Children(func() {
						name := ui.Text(title).FillWidth().FontSize(13).Ellipsis().EllipsisTooltip(true)
						if selected {
							name.Color(t.Info).Bold()
						}
						if wide {
							ui.Text(label).FillWidth().FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
						}
					})
					if !wide {
						ui.Text(label).Muted().FontSize(12)
						if selected {
							m.icon("tool:checkmark.circle", 17)
						} else {
							ui.Column().Width(17)
						}
					}
				})
				if row.Clicked() && !d.busy && !selected {
					d.target, d.problem = id, ""
				}
			}
		})
		if d.target != "deepseek_harness" && (d.target != "codex" || info.Codex) {
			ui.Row().FillWidth().Height(44).PadX(10).Items(ui.Center).Gap(10).Radius(8).Background(t.Muted).Children(func() {
				ui.Text(tr("目标项目")).FontSize(12).Muted()
				project := tr("尚未选择")
				if info.Cwd != "" {
					project = info.Cwd
				}
				ui.Wrap(project).Width(0).Grow(1).FontSize(13).LineHeight(16).MaxLines(2).EllipsisTooltip(true)
				if ui.Button(tr("更改…")).Small().Outline().Disabled(d.busy).Clicked() {
					m.chooseTransferFolder(d)
				}
			})
		}
		ui.Wrap(d.instructions()).FillWidth().FontSize(13).LineHeight(19)
		if d.problem != "" {
			ui.Wrap(d.problem).FillWidth().FontSize(12).Color(t.Danger).LineHeight(18)
		}
		if info.Intro > 0 {
			ui.Checkbox(&d.quoteIntro, fmt.Sprintf(tr("将开头 %d 条助手回复作为引用附在首问前"), info.Intro)).Disabled(d.busy)
		}
		if info.LastUser != "" {
			divider()
			ui.Row().FillWidth().Items(ui.Center).Children(func() {
				ui.Text(tr("最近对话摘录")).FontSize(13).Bold().MarginRight(10)
				ui.Textf(tr("你 %d 条 · 助手 %d 条"), info.Users, info.Count+info.Intro-info.Users).FontSize(12).Muted()
				ui.Spacer()
				if ui.Button(tr("核对正文")).Small().Outline().Disabled(d.busy).Clicked() {
					m.loadTransfer(d, 0)
				}
			})
			ui.Column().FillWidth().Gap(12).Pad(14).Radius(10).Border(1, t.Border).Children(func() {
				labelWidth := float32(30)
				if useEnglish.Load() {
					labelWidth = 62
				}
				for _, item := range [][2]string{{tr("你"), info.LastUser}, {tr("助手"), info.LastReply}} {
					ui.Row().FillWidth().Gap(8).Children(func() {
						ui.Text(item[0]).Width(labelWidth).Muted().FontSize(12).LineHeight(19)
						if item[1] == "" {
							ui.Text(tr("尚未回复")).Muted().FontSize(13)
						} else {
							ui.Wrap(strings.Join(strings.Fields(item[1]), " ")).Width(0).Grow(1).FontSize(13).LineHeight(19).MaxLines(3).EllipsisTooltip(true)
						}
					})
				}
			})
		}
	})
	divider()
	ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
		ui.Column().Width(0).Grow(1).Gap(4).Children(func() {
			summary := fmt.Sprintf(tr("全部 %d 条正文"), info.Count+info.Intro)
			if info.Masked > 0 {
				summary += fmt.Sprintf(tr(" · 遮盖 %d 处"), info.Masked)
			}
			ui.Text(summary).FontSize(13).Bold().Ellipsis().EllipsisTooltip(true)
			excluded := tr("不含附件、思考和工具记录")
			if n := m.reader.AttachmentCount; n == 1 {
				excluded = tr("不含 1 个附件、思考和工具记录")
			} else if n > 1 {
				excluded = fmt.Sprintf(tr("不含 %d 个附件、思考和工具记录"), n)
			}
			ui.Text(excluded).FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
		})
		m.transferActions(d)
	})
}

func (d *continueDraft) instructions() string {
	switch d.target {
	case "codex":
		if !d.info.Codex {
			if runtime.GOOS == "windows" {
				return tr("先在本机 Codex 创建会话，再点「重新检查」。也可复制续聊稿。")
			}
			return tr("在应用程序目录中没有找到 Codex。也可以使用续聊稿。")
		}
		if d.thread != "" {
			if runtime.GOOS == "windows" {
				return d.receipt + tr("。如未显示，请在目标项目的 PowerShell 中执行复制的恢复命令。")
			}
			return d.receipt + tr("。打开后可以接着提问。")
		}
		if runtime.GOOS == "windows" {
			return tr("在本机 Codex 会话目录中保存并核对新记录。相同正文复用已有记录，不启动客户端或发送消息。")
		}
		return tr("在所选项目中新建本地会话。相同内容会复用已有会话，不自动发消息。")
	case "deepseek_harness":
		text := fmt.Sprintf(tr("按原顺序保存为 %d 轮"), d.info.Turns)
		if d.info.Merged > 0 {
			text += tr("，相邻同角色消息合并，保留全文")
		}
		if d.info.Unanswered {
			text += tr("。末轮保留为未回复")
		}
		if d.zipPath != "" {
			text = tr("ZIP 已保存")
		}
		return text + tr("。在 DeepSeek Harness 的「设置 → 通用设置 → 数据管理 → 导入 DeepSeek 会话」中选择 ZIP 和工作区。重复导入会产生副本。")
	default:
		if d.jsonlPath != "" {
			if runtime.GOOS == "windows" {
				return tr("JSONL 已保存。请在可运行 claude 的 PowerShell 中粘贴命令。")
			}
			return tr("JSONL 已保存。请在可运行 claude 的终端执行复制的命令，以新会话恢复。")
		}
		return tr("文件含目标项目路径。保存后可复制恢复命令，需要终端中的 Claude Code 支持从 JSONL 恢复。")
	}
}

func (d *transferState) applyTransferInfo(info transferInfo) {
	// 只有手选目录才能覆盖自动识别的项目，即使用户选的目录与当时的默认值相同。
	if d.chosenCwd != "" {
		info.Cwd = d.chosenCwd
	}
	if info.Cwd != d.info.Cwd {
		// 每个目标项目有自己的会话，不能沿用其他目录的打开入口。
		d.thread, d.receipt, d.jsonlPath, d.problem = "", "", "", ""
	}
	d.info = info
}

func (m *model) chooseTransferFolder(d *continueDraft) {
	m.pickFolder(tr("选择目标项目"), func(cwd string) {
		if m.reading.draft == d && !d.busy {
			d.chosenCwd = cwd
			d.applyTransferInfo(d.info)
		}
	})
}

func (m *model) transferActions(d *continueDraft) {
	if d.busy {
		ui.Button(tr("处理中…")).Disabled(true).Small()
		return
	}
	if d.target == "codex" && !d.info.Codex {
		if ui.Button(tr("重新检查")).Small().Outline().Clicked() {
			m.checkTransfer(d)
		}
		return
	}
	if d.info.Intro > 0 && !d.quoteIntro {
		ui.Button(tr("请先确认引用")).Small().Disabled(true)
		return
	}
	if d.target != "deepseek_harness" && d.info.Cwd == "" {
		if ui.Button(tr("选择项目…")).Primary().Small().Clicked() {
			m.chooseTransferFolder(d)
		}
		return
	}
	if d.target == "codex" {
		if d.thread != "" {
			if runtime.GOOS == "windows" && ui.Button(tr("复制命令")).Small().Outline().Clicked() {
				m.copyReaderText("codex resume " + d.thread)
			}
			if ui.Button(tr("打开 Codex 会话")).Small().Primary().Clicked() {
				if err := openCodexThread(d.thread); err != nil {
					d.problem = tr("打开失败，请在 Codex 的项目列表中查找接力会话")
					if runtime.GOOS == "windows" {
						d.problem = tr("无法打开 Codex 链接，请复制恢复命令并在目标项目中运行。")
					}
				}
			}
		} else if ui.Button(tr("导入 Codex…")).Small().Primary().Clicked() {
			details := fmt.Sprintf(tr("目标项目\n%s\n\n导入全部 %d 条用户与助手正文，跳过附件、思考和工具记录。正文可能包含私人信息。之后在 Codex 提问时，历史正文可能作为上下文发送给模型。"), d.info.Cwd, d.info.Count+d.info.Intro)
			if d.info.Intro > 0 {
				details += fmt.Sprintf(tr("\n\n开头 %d 条助手回复将引用在首问前，目标会话共 %d 条消息。"), d.info.Intro, d.info.Count)
			}
			m.confirm(tr("将对话导入本机 Codex？"), details, func() {
				if m.reading.draft == d && m.reading.panel == "continue" && d.target == "codex" && !d.busy {
					m.startTransfer(d)
				}
			})
		}
		return
	}
	path, label := d.zipPath, tr("保存 ZIP…")
	if d.target == "claude_code" {
		path, label = d.jsonlPath, tr("保存 JSONL…")
	}
	if path != "" {
		reveal := ui.Button(fmt.Sprintf(tr("在%s显示"), tr(fileManagerName))).Small().Tooltip(path)
		if d.target == "deepseek_harness" {
			reveal.Primary()
		} else {
			reveal.Outline()
		}
		if reveal.Clicked() {
			if !revealPath(path) {
				d.problem = tr("无法显示文件，请重新保存")
			}
		}
		if d.target == "claude_code" && ui.Button(tr("复制命令")).Small().Primary().Clicked() {
			m.copyReaderText(claudeResumeCommand(d.info.Cwd, path))
		}
		if ui.Button(tr("另存…")).Small().Ghost().Clicked() {
			m.startTransfer(d)
		}
	} else if ui.Button(label).Small().Primary().Clicked() {
		m.startTransfer(d)
	}
}

func claudeResumeCommand(cwd, path string) string {
	if runtime.GOOS == "windows" {
		quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
		return "Set-Location -LiteralPath " + quote(cwd) + " -ErrorAction Stop; if ($?) { claude --resume " + quote(path) + " --fork-session }"
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	return "cd -- " + quote(cwd) + " && claude --resume " + quote(path) + " --fork-session"
}

func (m *model) startTransfer(d *continueDraft) {
	method := map[string]string{"codex": "importCodex", "deepseek_harness": "dshTransfer", "claude_code": "claudeTransfer"}[d.target]
	params := map[string]any{"id": m.reader.ID, "syncedAt": m.reader.SyncedAt, "cwd": d.info.Cwd, "quoteIntro": d.quoteIntro}
	d.busy, d.problem = true, ""
	m.backend(method, []any{params}, nil, func(raw json.RawMessage, err error) {
		if m.reading.draft != d {
			if method == "importCodex" {
				if err == nil {
					m.notice(tr("原对话已导入，可在 Codex 中查看"))
				} else {
					m.fail(err)
				}
			}
			return
		}
		d.busy = false
		var result struct {
			ID, Filename    string
			Count           int
			Existing, Named bool
			Data            []byte
		}
		if err == nil {
			err = json.Unmarshal(raw, &result)
		}
		if err != nil {
			d.problem = tr(err.Error())
			return
		}
		if method == "importCodex" {
			d.thread, d.receipt = result.ID, fmt.Sprintf(tr("已导入 %d 条文字"), result.Count)
			if result.Existing {
				d.receipt = fmt.Sprintf(tr("已找到原有会话 · %d 条文字"), result.Count)
			}
			if !result.Named && runtime.GOOS != "windows" {
				d.receipt += tr(" · 标题未设置")
			}
			return
		}
		if m.reading.panel != "continue" || d.tab != "导入会话" || m.pane != "" {
			return
		}
		if len(result.Data) == 0 || result.Count != d.info.Count {
			d.problem = tr("会话文件不完整，请重新检查原文")
			return
		}
		path := panel(2, filepath.Base(result.Filename))
		if path == "" {
			return
		}
		if !strings.EqualFold(filepath.Ext(path), filepath.Ext(result.Filename)) {
			d.problem = tr("请保留文件扩展名 ") + filepath.Ext(result.Filename)
			return
		}
		d.busy = true
		go func() {
			err := saveTo(path, bytes.NewReader(result.Data))
			m.post(func() {
				d.busy = false
				if m.reading.draft != d {
					return
				}
				if err != nil {
					d.problem = err.Error()
					return
				}
				if method == "dshTransfer" {
					d.zipPath = path
				} else {
					d.jsonlPath = path
				}
			})
		}()
	})
}
