package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"memodock/desktop/backend"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/vivaui/viva/ui"
)

type transferInfo struct {
	Cwd                                        string
	Targets                                    map[string]bool
	Issues                                     map[string]string
	TargetRoots                                map[string][]string
	TargetRootAccounts                         map[string]map[string]string
	WorkBuddyLatest                            map[string]string
	Count, Masked, Turns, Merged, Users, Intro int
	LastUser, LastReply                        string
	Codex, Unanswered                          bool
	ReviewStart, ReviewPrevious                int
	Review                                     []struct{ Role, Text string }
}

type transferState struct {
	tab, target, problem        string
	lastAgent, lastWeb          string
	checking, busy, quoteIntro  bool
	reviewing                   bool
	reviewText                  string
	info                        transferInfo
	chosenCwd                   string
	targetRoots                 map[string]string
	thread, receipt             string
	zipPath, jsonlPath          string
	sessionPath, sessionReceipt string
	sessionID, sessionTitle     string
	claudeID, claudeStatus      string
	webID, webStatus            string
}

func (m *model) checkTransfer(d *continueDraft) {
	m.loadTransfer(d, -1)
}

func (m *model) loadTransfer(d *continueDraft, start int) {
	d.reviewing, d.reviewText = start >= 0, ""
	d.checking, d.problem = true, ""
	// 重试期间不沿用旧检查结果，但保留用户在面板中选定的项目。
	params := map[string]any{"id": m.reader.ID, "syncedAt": m.reader.SyncedAt, "cwd": d.chosenCwd}
	// 复查前固定界面上显示的目标，避免原库断开时自动切到另一个账号。
	if root := d.selectedTargetRoot(); root != "" {
		d.rememberTargetRoot(root)
		params["target"] = d.target
		params["targetRoot"] = root
	}
	d.info = transferInfo{Cwd: d.info.Cwd}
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
			d.target = info.preferredTarget()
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
	ui.Key(d.destinationGroup())
	ui.Scroll().FillWidth().Grow(1).Gap(10).PadX(4).Scrollbars().Children(func() {
		m.transferTargets(d, m.readerPaneWidth())
		if !d.webTarget() && d.target != "grok_bot" && d.target != "trae_cn" && (d.target != "codex" || info.Codex) {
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
		if options := info.TargetRoots[d.target]; len(options) > 0 {
			current := d.selectedTargetRoot()
			stale := d.targetUnavailable()
			chosen := current
			accounts := info.TargetRootAccounts[d.target]
			ui.Row().FillWidth().Height(40).PadX(10).Items(ui.Center).Gap(10).Radius(8).Background(t.Muted).Children(func() {
				label, placeholder := tr("目标会话库"), tr("请重新选择会话库")
				if d.target == "workbuddy" {
					label, placeholder = tr("目标账号"), tr("请选择账号")
				}
				ui.Text(label).FontSize(12).Muted()
				ui.Select(&chosen, options, func(path string) string {
					if d.target == "workbuddy" && info.WorkBuddyLatest[path] != "" {
						return fmt.Sprintf(tr("%s · 最近新建 %s"), path, adminDate(info.WorkBuddyLatest[path]))
					}
					return targetRootLabel(d.target, path, accounts[path])
				}).Placeholder(placeholder).Invalid(stale).Width(0).Grow(1).Small().ListMaxWidth(640).Height(28).Disabled(d.busy || len(options) == 1 && !stale)
			})
			if d.target != "workbuddy" && !stale && (len(options) > 1 || accounts[current] != "") {
				ui.Text(current).FillWidth().FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
			}
			if chosen != current && chosen != "" {
				d.rememberTargetRoot(chosen)
				d.problem, d.sessionPath, d.sessionReceipt = "", "", ""
				d.claudeID, d.claudeStatus, d.sessionID, d.sessionTitle = "", "", "", ""
				m.checkTransfer(d)
			}
		}
		ui.Wrap(d.instructions()).FillWidth().FontSize(13).LineHeight(19)
		if d.target == "deepseek_harness" && d.sessionPath != "" {
			ui.Row().FillWidth().Gap(8).Children(func() { m.transferExport(d) })
		}
		if info.Intro > 0 {
			ui.Checkbox(&d.quoteIntro, fmt.Sprintf(tr("将开头 %d 条助手回复作为引用附在首问前"), info.Intro)).Disabled(d.busy)
		}
		if info.LastUser != "" && d.sessionPath == "" && d.webStatus == "" && (d.target != "codex" || d.thread == "") {
			divider()
			ui.Row().FillWidth().Items(ui.Center).Children(func() {
				ui.Text(tr("最近对话摘录")).FontSize(13).Bold().MarginRight(10)
				ui.Textf(tr("你 %d 条 · 助手 %d 条"), info.Users, info.Count+info.Intro-info.Users).FontSize(12).Muted()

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
	if d.problem != "" {
		ui.Wrap(d.problem).FillWidth().FontSize(12).Color(t.Danger).LineHeight(17).MaxLines(3).EllipsisTooltip(true)
	} else if d.claudeStatus != "" {
		ui.Wrap(d.claudeStatus).FillWidth().Color(t.Info).FontSize(13).LineHeight(18)
	} else if d.webStatus != "" {
		ui.Wrap(d.webStatus).FillWidth().Color(t.Info).FontSize(13).LineHeight(18)
	}
	ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
		ui.Column().Width(0).Grow(1).Gap(4).Children(func() {
			summary := fmt.Sprintf(tr("全部 %d 条正文"), info.Count+info.Intro)
			if info.Masked > 0 {
				summary += fmt.Sprintf(tr(" · 遮盖 %d 处"), info.Masked)
			}
			ui.Text(summary).FillWidth().FontSize(13).Bold().Ellipsis().EllipsisTooltip(true)
			excluded := tr("不含附件、思考和工具记录")
			if n := m.reader.AttachmentCount; n == 1 {
				excluded = tr("不含 1 个附件、思考和工具记录")
			} else if n > 1 {
				excluded = fmt.Sprintf(tr("不含 %d 个附件、思考和工具记录"), n)
			}
			ui.Wrap(excluded).FillWidth().FontSize(12).LineHeight(16).Muted()
		})
		if ui.Button(tr("核对正文")).Small().Outline().Disabled(d.busy).Clicked() {
			m.loadTransfer(d, 0)
		}
	})
	ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() { m.transferActions(d) })
}

func (d *continueDraft) instructions() string {
	if d.targetUnavailable() {
		if d.target == "workbuddy" {
			return tr("原账号不可用，请重新选择账号或在WorkBuddy中创建会话后重新检查。")
		}
		return tr("原会话库不可用，请重新选择会话库或连接原目录后重新检查。")
	}
	if issue := d.info.Issues[d.target]; issue != "" {
		if d.target == "deepseek_harness" {
			return tr(issue) + tr(" 保存ZIP只会导出文件，目标会话库就绪后才会显示导入按钮。")
		}
		return tr(issue)
	}
	if d.target == "trae_cn" {
		return tr("先在Trae CN切换到目标账号，再复制问答并粘贴到新对话。不会迁移原账号的历史或自动发送。")
	}
	if d.target == "grok_bot" {
		return tr("将正文交给 Grok Bot 默认机器人的空输入框，最多 1,000 字符。需要已登录并设置默认机器人。仅填草稿，不发送或创建历史。")
	}
	if d.webTarget() {
		return tr("在默认浏览器中打开新对话，向配对的扩展交接全部正文。网页可读取这些文字，不会自动发送。")
	}
	if d.sessionPath != "" {
		switch d.target {
		case "claude_code":
			return d.sessionReceipt
		case "hermes":
			return d.sessionReceipt + tr("。在同一配置中打开会话。列表未刷新时，可复制恢复命令在终端继续。")
		case "gemini_cli", "opencode", "pi", "omp":
			return d.sessionReceipt + tr("。复制恢复命令，在已安装该工具的终端中运行。")
		case "workbuddy":
			return d.sessionReceipt + tr("。请在原账号下打开。列表未刷新时，请完全退出 WorkBuddy 后重开。")
		case "qwen_work":
			return d.sessionReceipt + tr("。请登录原账号，在相同项目下查找。命令行历史不一定出现在办公端。")
		case "antigravity":
			if d.resumeCommand() != "" {
				return d.sessionReceipt + tr("。复制恢复命令，在已安装该工具的终端中运行。")
			}
			return d.sessionReceipt + tr("。实验性导入，请登录后在原项目查找标题。")
		}
		return d.sessionReceipt + tr("。在目标工具的项目历史中查找这条会话，必要时重新打开工具。")
	}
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
		return text + tr("。写入本地工作区，重试会核对已有记录。请先退出 DeepSeek Harness。")
	case "claude_code":
		if d.jsonlPath != "" {
			if runtime.GOOS == "windows" {
				return tr("JSONL 已保存。请在可运行 claude 的 PowerShell 中粘贴命令。")
			}
			return tr("JSONL 已保存。请在可运行 claude 的终端执行复制的命令，以新会话恢复。")
		}
		return tr("建议先退出 Claude。导入后会尝试在桌面端的 Code 页打开会话，不发送消息。无法确认桌面工作区时只写入命令行历史。")
	case "antigravity":
		return tr("实验性导入，仅适用于已打开过的 Antigravity 项目和兼容的 v1 轨迹库。请先退出应用。")
	case "cursor":
		return tr("写入 Cursor 项目的会话列表和正文。请先退出 Cursor，再导入。")
	case "workbuddy":
		return tr("请核对目标账号。只向该账号添加会话，不会合并历史或切换登录。")
	case "qwen_work":
		return tr("写入本机历史。登录后在相同项目下查找，办公端和命令行的列表可能不同。")
	case "hermes":
		return tr("将正文存入当前 Hermes 配置，保留项目目录，不会自动发送。")
	case "gemini_cli", "opencode", "pi", "omp":
		return tr("导入后可复制命令，在终端中从同一条会话继续。不会自动发送。")
	default:
		return tr("写入目标项目的本地会话，不发送消息。若已有相同记录，将直接复用。")
	}
}

func (d *transferState) applyTransferInfo(info transferInfo) {
	// 只有手选目录才能覆盖自动识别的项目，即使用户选的目录与当时的默认值相同。
	if d.chosenCwd != "" {
		info.Cwd = d.chosenCwd
	}
	moved := info.Cwd != d.info.Cwd
	d.info = info
	if moved || d.targetUnavailable() {
		// 每个目标项目有自己的会话，不能沿用其他目录的打开入口。
		d.thread, d.receipt, d.jsonlPath, d.problem = "", "", "", ""
		d.sessionPath, d.sessionReceipt, d.sessionID, d.sessionTitle = "", "", "", ""
		d.claudeID, d.claudeStatus = "", ""
	}
}

func (m *model) chooseTransferFolder(d *continueDraft) {
	m.pickFolder(tr("选择目标项目"), func(cwd string) {
		if m.reading.draft == d && !d.busy {
			d.chosenCwd = cwd
			d.applyTransferInfo(d.info)
			m.checkTransfer(d)
		}
	})
}

func (m *model) transferActions(d *continueDraft) {
	if d.busy {
		ui.Spacer()
		if d.webID != "" {
			ui.Text(tr("正在等待浏览器扩展…")).Muted().FontSize(12)
			if ui.Button(tr("取消")).Small().Outline().Clicked() {
				m.backend("cancelWeb", []any{d.webID}, nil, nil)
			}
		} else {
			ui.Button(tr("处理中…")).Disabled(true).Small()
		}
		return
	}
	if d.info.Intro > 0 && !d.quoteIntro {
		ui.Spacer()
		ui.Button(tr("请先确认引用")).Small().Disabled(true)
		return
	}
	if d.target == "trae_cn" {
		if ui.Button(tr("编辑短稿")).Small().Outline().Clicked() {
			d.tab, d.destination = "续聊稿", "Trae CN"
		}
		ui.Spacer()
		if ui.Button(tr("复制并打开 Trae CN")).Primary().Small().Clicked() {
			m.runTransfer(d, "traeDraft")
		}
		return
	}
	if d.target == "grok_bot" {
		if ui.Button(tr("编辑短稿")).Small().Outline().Clicked() {
			d.tab, d.destination = "续聊稿", "Grok Bot"
		}
		ui.Spacer()
		if ui.Button(tr("Grok 网页")).Small().Outline().Clicked() {
			d.chooseTarget("grok")
		}
		if ui.Button(tr("填入 Grok Bot")).Small().Primary().Clicked() {
			m.runTransfer(d, "grokBotDraft")
		}
		return
	}
	if d.webTarget() {
		ui.Spacer()
		if ui.Button(tr("填入网页")).Small().Primary().Clicked() {
			m.sendWebTransfer(d)
		}
		return
	}
	if (d.target == "deepseek_harness" || d.target == "claude_code" && d.info.Cwd != "") && d.sessionPath == "" {
		m.transferExport(d)
	}
	if d.target == "claude_code" && d.sessionPath != "" {
		if ui.Button(tr("会话位置")).Small().Outline().Tooltip(d.sessionPath).Clicked() {
			m.revealAfterLayout(d.sessionPath, tr("无法显示会话文件"))
		}
		ui.Spacer()
		id := strings.TrimSuffix(filepath.Base(d.sessionPath), ".jsonl")
		if ui.Button(tr("复制恢复命令")).Small().Outline().Clicked() {
			m.copyReaderText(claudeSessionResumeCommand(d.info.Cwd, id, d.sessionPath))
		}
		if d.claudeID != "" && ui.Button(tr("打开 Claude")).Small().Primary().Clicked() {
			m.checkClaude(d, id)
		}
		return
	}
	ui.Spacer()
	recheck := d.targetUnavailable() || d.problem != "" && len(d.info.TargetRoots[d.target]) > 0 && d.sessionPath == ""
	if recheck || d.target == "codex" && !d.info.Codex || d.target != "codex" && d.info.Targets != nil && !d.info.Targets[d.target] {
		if ui.Button(tr("使用续聊稿")).Small().Ghost().Clicked() {
			d.tab = "续聊稿"
		}
		if ui.Button(tr("重新检查")).Small().Outline().Clicked() {
			m.checkTransfer(d)
		}
		return
	}
	if d.info.Cwd == "" {
		if ui.Button(tr("选择项目…")).Primary().Small().Clicked() {
			m.chooseTransferFolder(d)
		}
		return
	}
	if d.target == "codex" && d.thread != "" {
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
		return
	}
	if d.sessionPath != "" {
		if d.target == "hermes" {
			if ui.Button(tr("复制标题")).Small().Outline().Tooltip(d.sessionTitle).Clicked() {
				m.copyReaderText(d.sessionTitle)
			}
			if ui.Button(tr("复制恢复命令")).Small().Outline().Tooltip(d.sessionPath).Clicked() {
				m.copyReaderText(d.resumeCommand())
			}
			if ui.Button(tr("打开会话")).Small().Primary().Clicked() {
				d.problem = ""
				if !d.openSessionApp() {
					d.problem = tr("无法打开 Hermes。请复制恢复命令，在安装了 Hermes 的终端执行。")
				} else {
					m.notice(tr("已请求 Hermes 打开会话，请核对标题。"))
				}
			}
			return
		}
		if ui.Button(tr("会话位置")).Small().Outline().Tooltip(d.sessionPath).Clicked() {
			m.revealAfterLayout(d.sessionPath, tr("无法显示会话文件"))
		}
		if cmd := d.resumeCommand(); cmd != "" {
			if ui.Button(tr("复制恢复命令")).Small().Primary().Clicked() {
				m.copyReaderText(cmd)
			}
			return
		}
		if ui.Button(tr("复制标题")).Small().Outline().Tooltip(d.sessionTitle).Clicked() {
			m.copyReaderText(d.sessionTitle)
		}
		if d.target == "antigravity" && !d.defaultAntigravityStore("antigravity") {
			return
		}
		label := tr("打开应用")
		switch d.target {
		case "workbuddy":
			label = tr("打开会话")
		case "cursor", "zcode":
			label = tr("打开项目")
		}
		if ui.Button(label).Small().Primary().Clicked() {
			d.problem = ""
			if !d.openSessionApp() {
				d.problem = tr("无法打开目标应用。请复制标题，在对应项目中查找。")
			} else if d.target == "workbuddy" {
				m.notice(tr("已请求打开会话，请在 WorkBuddy 中核对。"))
			}
		}
		return
	}
	label := tr("一键导入")
	if d.target == "codex" {
		label = tr("导入 Codex")
	}
	if ui.Button(label).Small().Primary().Clicked() {
		m.startTransfer(d)
	}
}

func (m *model) transferExport(d *continueDraft) {
	path, label := d.zipPath, tr("保存 ZIP…")
	if d.target == "claude_code" {
		path, label = d.jsonlPath, tr("保存 JSONL…")
	}
	if path != "" {
		if ui.Button(fmt.Sprintf(tr("在%s显示"), tr(fileManagerName))).Small().Outline().Tooltip(path).Clicked() {
			m.revealAfterLayout(path, tr("无法显示文件，请重新保存"))
		}
		if d.target == "claude_code" && ui.Button(tr("复制命令")).Small().Outline().Clicked() {
			m.copyReaderText(claudeResumeCommand(d.info.Cwd, path, true))
		}
		label = tr("另存…")
	}
	if ui.Button(label).Small().Ghost().Clicked() {
		method := "dshTransfer"
		if d.target == "claude_code" {
			method = "claudeTransfer"
		}
		m.runTransfer(d, method)
	}
}

// 只从导入回执生成应用链接，正文中的链接仍由 openPath 检查。
func (d *continueDraft) sessionLink() string {
	if d.target == "zcode" && d.info.Cwd != "" {
		return "zcode://workspace/open?path=" + url.QueryEscape(d.info.Cwd)
	}
	if d.sessionID != "" {
		switch d.target {
		case "hermes":
			return "hermes://open/" + url.PathEscape(d.sessionID)
		case "workbuddy":
			return "workbuddy://chat/" + url.PathEscape(d.sessionID)
		}
	}
	return ""
}

func (d *continueDraft) openSessionApp() bool {
	switch d.target {
	case "antigravity":
		return d.defaultAntigravityStore("antigravity") && openAntigravity() == nil
	case "cursor", "deepseek_harness", "qwen_work":
		return openProjectApp(d.target, d.info.Cwd)
	}
	link := d.sessionLink()
	return link != "" && openAgentLink(link)
}

func (d *continueDraft) resumeCommand() string {
	if d.sessionID == "" || d.info.Cwd == "" {
		return ""
	}
	switch d.target {
	case "hermes":
		profile := backend.HermesProfileName(d.sessionPath)
		return projectCommand(d.info.Cwd, "hermes --resume", d.sessionID, " --profile "+terminalQuote(profile))
	case "pi", "omp":
		return projectCommand(d.info.Cwd, d.target+" --session", d.sessionPath, "")
	case "gemini_cli":
		return projectCommand(d.info.Cwd, "gemini --resume", d.sessionID, "")
	case "opencode":
		return projectCommand(d.info.Cwd, "opencode --session", d.sessionID, "")
	case "antigravity":
		if d.defaultAntigravityStore("antigravity-cli") {
			return projectCommand(d.info.Cwd, "agy --resume", d.sessionID, "")
		}
	}
	return ""
}

// 终端和桌面协议都不能指定其他账号的会话库，只能跳转到各自的默认目录。
func (d *continueDraft) defaultAntigravityStore(name string) bool {
	home, err := os.UserHomeDir()
	return err == nil && filepath.Dir(d.sessionPath) == filepath.Join(home, ".gemini", name, "conversations")
}

func (d *transferState) rememberTargetRoot(root string) {
	if d.targetRoots == nil {
		d.targetRoots = map[string]string{}
	}
	d.targetRoots[d.target] = root
}

func (d *transferState) targetUnavailable() bool {
	root := d.targetRoots[d.target]
	return root != "" && !slices.Contains(d.info.TargetRoots[d.target], root)
}

func (d *transferState) selectedTargetRoot() string {
	if chosen := d.targetRoots[d.target]; chosen != "" {
		return chosen
	}
	if options := d.info.TargetRoots[d.target]; len(options) > 0 {
		if d.target == "workbuddy" && len(options) > 1 {
			return ""
		}
		return options[0]
	}
	return ""
}

func targetRootLabel(target, path, account string) string {
	if target == "workbuddy" {
		return path
	}
	clean := filepath.Clean(path)
	if target == "antigravity" {
		clean = filepath.Dir(clean)
	}
	if account = strings.TrimSpace(account); account != "" {
		return account + " · " + clean
	}
	return clean
}

func claudeSessionResumeCommand(cwd, id, sessionPath string) string {
	projectsDir := filepath.Dir(filepath.Dir(sessionPath))
	home, err := os.UserHomeDir()
	config := terminalQuote(filepath.Dir(projectsDir))
	useDefault := err == nil && projectsDir == filepath.Join(home, ".claude", "projects")
	if runtime.GOOS == "windows" {
		if useDefault {
			config = "$null"
		}
		// PowerShell的进程环境跨脚本块共享，退出或报错后都要恢复原账号和工作目录。
		return "& { Push-Location -LiteralPath " + terminalQuote(cwd) + " -ErrorAction Stop; $previous = $env:CLAUDE_CONFIG_DIR; try { $env:CLAUDE_CONFIG_DIR = " + config +
			"; claude --resume " + terminalQuote(id) + " } finally { $env:CLAUDE_CONFIG_DIR = $previous; Pop-Location } }"
	}
	if useDefault {
		return projectCommand(cwd, "env -u CLAUDE_CONFIG_DIR claude --resume", id, "")
	}
	return projectCommand(cwd, "CLAUDE_CONFIG_DIR="+config+" claude --resume", id, "")
}

// 只允许官方的草稿链接。按 UTF-16 计数，避免服务端截断或破坏表情字符。
func grokDraftLink(text string) string {
	if strings.TrimSpace(text) == "" || strings.ContainsRune(text, 0) || len(text) > 4000 || len(utf16.Encode([]rune(text))) > 1000 {
		return ""
	}
	return "grokbot://app/v1/prompt?text=" + strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}

func openBotDraft(text string) (string, string) {
	link := grokDraftLink(text)
	if link == "" {
		return "", tr("请将续聊稿编辑为 1 到 1,000 个字符，再填入 Grok Bot。未截断或发送。")
	}
	if !openAgentLink(link) {
		return "", tr("无法打开 Grok Bot。请检查客户端，或选择 Grok 网页。")
	}
	return tr("已请求 Grok Bot 填入草稿。请检查默认机器人的输入框，尚未发送。"), ""
}

func claudeResumeCommand(cwd, source string, exported bool) string {
	// 独立导出的 JSONL 以新会话打开，已登记的本地会话直接按 ID 续写。
	fork := ""
	if exported {
		fork = " --fork-session"
	}
	return projectCommand(cwd, "claude --resume", source, fork)
}

var powerShellQuotes = strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛")

func terminalQuote(s string) string {
	if runtime.GOOS == "windows" {
		// PowerShell也会把弯引号当作单引号分隔符。
		return "'" + powerShellQuotes.Replace(s) + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// 只有固定的程序和选项进入命令部分，项目路径、会话编号和文件名都按当前终端引用。
func projectCommand(cwd, command, source, options string) string {
	invoke := command + " " + terminalQuote(source) + options
	if runtime.GOOS == "windows" {
		return "Set-Location -LiteralPath " + terminalQuote(cwd) + " -ErrorAction Stop; if ($?) { " + invoke + " }"
	}
	return "cd -- " + terminalQuote(cwd) + " && " + invoke
}

func (m *model) checkClaude(d *continueDraft, cli string) {
	d.busy = true
	m.backend("claudeDesktopReady", []any{map[string]string{"id": d.claudeID, "cli": cli}}, nil, func(raw json.RawMessage, err error) {
		d.busy = false
		if m.reading.draft != d || m.reading.panel != "continue" || d.tab != "导入会话" || m.pane != "" {
			return
		}
		if err != nil {
			d.problem = tr(err.Error())
		} else if string(raw) != "true" {
			d.problem = tr("Claude 仍在运行。请从应用菜单退出，关闭窗口不会刷新列表。")
		} else {
			d.openClaude()
		}
	})
}

func (d *continueDraft) openClaude() {
	d.problem = ""
	if err := openClaudeSession(d.claudeID); err != nil {
		d.problem = tr("会话已保存。无法打开 Claude，请手动进入 Code 页或使用恢复命令。")
		return
	}
	d.claudeStatus = tr("已请求 Claude 打开会话。若列表未刷新，请完全退出 Claude 后再打开。")
}

func (m *model) startTransfer(d *continueDraft) {
	method := "importSession"
	if d.target == "codex" {
		method = "importCodex"
	}
	m.runTransfer(d, method)
}

func (m *model) runTransfer(d *continueDraft, method string) {
	params := map[string]any{"id": m.reader.ID, "syncedAt": m.reader.SyncedAt, "cwd": d.info.Cwd, "quoteIntro": d.quoteIntro, "target": d.target}
	if method == "importSession" {
		if d.targetUnavailable() || d.target == "workbuddy" && len(d.info.TargetRoots[d.target]) > 1 && d.selectedTargetRoot() == "" {
			return
		}
		if root := d.selectedTargetRoot(); root != "" {
			params["targetRoot"] = root
		}
	}
	if method == "grokBotDraft" || method == "traeDraft" {
		params["english"] = useEnglish.Load()
	}
	d.busy, d.problem = true, ""
	m.backend(method, []any{params}, nil, func(raw json.RawMessage, err error) {
		if m.reading.draft != d {
			if method == "importSession" {
				if err != nil {
					m.fail(err)
				} else {
					m.notice(tr("已写入目标工具的本机会话库"))
				}
			} else if method == "importCodex" {
				if err == nil {
					m.notice(tr("原对话已导入，可在 Codex 中查看"))
				} else {
					m.fail(err)
				}
			}
			return
		}
		d.busy = false
		if method == "grokBotDraft" || method == "traeDraft" {
			d.webStatus = ""
			var text string
			if err == nil {
				err = json.Unmarshal(raw, &text)
			}
			if err != nil {
				d.problem = tr(err.Error())
			} else if m.reading.panel == "continue" && d.tab == "导入会话" && d.target == params["target"] && m.pane == "" {
				if method == "traeDraft" {
					m.openTraeDraft(text)
				} else {
					d.webStatus, d.problem = openBotDraft(text)
				}
			}
			return
		}
		var result struct {
			ID, Filename, Path, Title string
			DesktopID                 string
			DesktopNeedsRefresh       bool
			Count                     int
			Existing, Named           bool
			Data                      []byte
		}
		if err == nil {
			err = json.Unmarshal(raw, &result)
		}
		if err != nil {
			d.problem = tr(err.Error())
			return
		}
		if method == "importSession" {
			if result.ID == "" || result.Path == "" || result.Count != d.info.Count {
				d.problem = tr("会话文件不完整，请重新检查原文")
				return
			}
			d.sessionPath, d.sessionID, d.sessionTitle = result.Path, result.ID, result.Title
			d.sessionReceipt = fmt.Sprintf(tr("已写入 %d 条正文"), result.Count)
			if result.Existing {
				d.sessionReceipt = fmt.Sprintf(tr("已找到原有会话 · %d 条文字"), result.Count)
			}
			d.sessionReceipt += " · " + result.Title
			if d.target == "claude_code" {
				d.claudeID = result.DesktopID
				switch {
				case d.claudeID == "":
					d.claudeStatus = tr("已写入命令行历史，未确认桌面工作区。请复制恢复命令，在安装了 Claude Code 的终端执行。")
				case result.DesktopNeedsRefresh:
					d.claudeStatus = tr("已登记到 Code 列表。请完全退出 Claude，再点「打开 Claude」刷新列表。")
				case m.reading.panel == "continue" && d.tab == "导入会话" && m.pane == "":
					d.openClaude()
				default:
					d.claudeStatus = tr("已登记到 Code 列表，可打开 Claude 继续。")
				}
			}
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
