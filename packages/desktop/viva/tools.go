package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type attachment struct {
	ID, Filename, MimeType, LocalPath, SourceURL, ConversationID, ConversationTitle, MessageID, Platform, CreatedAt string
	SizeBytes                                                                                                       int64
	MessageSeq                                                                                                      int
}

type toolState struct {
	attachQuery, attachKind          string
	attachList                       []attachment
	attachTotal, attachRev           int
	thumbStart, thumbEnd             int
	thumbJobs                        chan []attachment
	thumbFailed                      map[string]bool
	attachLoading, attachFailed      bool
	thumbs                           map[string]gfx.Bitmap
	picture                          gfx.Bitmap
	imageID                          uint64
	attachmentPreview                attachment
	locatingAttachment               *attachment
	imageLoading, missingLocal       bool
	canRecoverAttachment, recovering bool
	imageRevision                    int
	imageZoom                        float32
	importing                        bool
	format, filename                 string
	doc                              documentPreview
	imported                         *importSummary
	commands                         []summary
	command, commandFrom             string
	commandRoute, commandBack        string
	commandFocus, commandPending     bool
	commandRev                       int
	stopCommand, stopAttach          func()
}

type documentPreview struct {
	Existing, Title, Format, Text string
	ConversationID                string
	Archive                       json.RawMessage
}
type importSummary struct {
	Imported, Updated, Skipped int
	DetectedFormat             string
	Errors                     []string
	existingID                 string
}

func toolPane(title string, header, body func()) {
	ui.Column().Width(0).Grow(1).FillHeight().Children(func() {
		ui.Row().FillWidth().Height(56).PadX(20).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(title).FontSize(19).Bold().Color(ui.PageTheme().Foreground)
			ui.Spacer()
			header()
		})
		divider()
		body()
	})
}

func (m *model) toolEmpty(icon, title, detail string) {
	ui.Column().FillWidth().Grow(1).Items(ui.Center).Justify(ui.Center).Gap(9).Children(func() {
		ui.Column().Size(54, 54).Radius(14).Background(ui.PageTheme().Muted).Items(ui.Center).Justify(ui.Center).Children(func() {
			m.icon(icon, 25)
		})
		ui.Text(title).FontSize(16).Bold()
		if detail != "" {
			ui.Text(detail).FontSize(13).Muted()
		}
	})
}

func (m *model) importPage() {
	if m.format == "" {
		m.format = "auto"
	}
	t := ui.PageTheme()
	formats := map[string]string{
		"auto": tr("自动识别"), "chatgpt": "ChatGPT", "claude": "Claude", "deepseek": "DeepSeek",
		"gemini": "Gemini", "alma": "Alma", "alma-link": tr("Alma 关联"), "memodock": "MemoDock",
	}
	chat := m.doc.ConversationID != ""
	preview := tr("文档预览")
	if chat {
		preview = tr("内容预览")
	}
	toolPane(tr("导入与同步"), m.sourceTabs, func() {
		if m.doc.Text != "" {
			ui.Column().FillWidth().Grow(1).Pad(20).Gap(14).Children(func() {
				adminLine(func() {
					m.icon("paperclip", 18)
					ui.Text(preview).FontSize(12).Muted()
					ui.Text(m.filename).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true).FontSize(15).Bold()
					ui.Text(m.doc.Format).FontSize(12).Muted()
				})
				hint, button := tr("导入后可在项目接力中关联。开启双向同步或仅备份时，文档会加密上传到所选位置。"), tr("确认导入文档")
				if chat {
					hint, button = tr("请核对角色和正文。确认后将整段对话存入本机，预览仅展示开头部分。"), tr("确认导入对话")
				}
				ui.TextArea(&m.doc.Text, preview, "").ReadOnly(true).FillWidth().Grow(1)
				adminLine(func() {
					ui.Wrap(hint).Width(0).Grow(1).Muted().FontSize(12).LineHeight(17)
					if ui.Button(tr("取消")).Small().Ghost().Disabled(m.importing).Clicked() {
						m.doc = documentPreview{}
					}
					if ui.Button(button).Small().Primary().Disabled(m.importing).Clicked() {
						data := m.doc.Archive
						m.importing = true
						go m.upload(archiveFile{bytes.NewReader(data), "document.json", "memodock", int64(len(data))})
					}
				})
			})
			return
		}
		ui.Scroll().FillWidth().Grow(1).Pad(20).Gap(16).Scrollbars().Children(func() {
			adminLine(func() {
				ui.Text(tr("从文件导入")).Bold().FontSize(14)
				ui.Spacer()
				ui.Text(tr("归档格式")).FontSize(12).Muted()
				ui.Select(&m.format, []string{"auto", "chatgpt", "claude", "deepseek", "gemini", "alma", "alma-link", "memodock"}, func(id string) string { return formats[id] }).Small().Width(138).Disabled(m.importing)
			})
			ui.Row().FillWidth().Background(t.Muted).Border(1, t.Border).Radius(12).PadX(20).PadY(22).Gap(16).Items(ui.Center).Children(func() {
				ui.Column().Size(50, 50).Background(t.Selection).Radius(13).Items(ui.Center).Justify(ui.Center).Children(func() {
					m.icon("square.and.arrow.down", 27)
				})
				ui.Column().Width(0).Grow(1).Gap(6).Children(func() {
					if m.importing {
						ui.Text(tr("正在导入…")).FontSize(16).Bold()
						ui.Text(m.filename).FillWidth().Ellipsis().EllipsisTooltip(true).FontSize(13).Muted()
					} else if m.format == "alma" || m.format == "alma-link" {
						ui.Text(tr("选择原始 Alma 导出")).FontSize(16).Bold()
						hint := tr("选择单线程 JSON、线程数组或含 threads.json 的数据备份。只导入用户和助手正文。")
						if m.format == "alma-link" {
							hint = tr("核对旧版通用导入或从ZIP迁移的对话。仅在历史逐条匹配时关联，不新增对话。")
						}
						ui.Wrap(hint).FillWidth().LineHeight(18).FontSize(13).Muted()
					} else {
						ui.Row().Items(ui.Center).Gap(9).Children(func() {
							ui.Text(tr("拖入对话归档或文档")).FontSize(16).Bold()
							for _, id := range []string{"chatgpt", "claude", "gemini", "deepseek", "alma"} {
								m.icon(id, 18)
							}
						})
						ui.Wrap(tr("ZIP 和 JSON 直接导入。Pi、oh-my-pi、Markdown 和纯文本可先预览。")).FillWidth().LineHeight(18).FontSize(13).Muted()
					}
				})
				if !m.importing && ui.Button(tr("选择文件…")).Small().Primary().Clicked() {
					m.pickFile(tr("导入对话或文档"), m.importFile)
				}
			})
			adminHint(tr("大型ChatGPT导出请直接选原始ZIP，编号分片会一起导入。ZIP内对话JSON解压后合计最多4 GiB，单条对话、单个附件或单独选择的JSON最多200 MiB，超限请拆分。"))
			if s := m.imported; s != nil {
				ui.Column().FillWidth().Gap(8).PadX(16).PadY(12).Border(1, t.Border).Radius(10).Children(func() {
					adminLine(func() {
						format := formats[s.DetectedFormat]
						if format == "" {
							format = s.DetectedFormat
						}
						adminCaption(m.filename, fmt.Sprintf(tr("%s   ·   新增 %d 条    更新 %d 条    跳过 %d 条"), format, s.Imported, s.Updated, s.Skipped))
						if s.existingID != "" {
							if ui.Button(tr("查看原文")).Small().Outline().Clicked() {
								m.showMessage(s.existingID, -1)
							}
						} else if ui.Button(tr("返回全部对话")).Small().Outline().Clicked() {
							m.query = ""
							m.choose("", false)
						}
					})
					if len(s.Errors) > 0 {
						divider()
						ui.Textf(tr("%d 项需要检查"), len(s.Errors)).Bold().FontSize(13)
						for _, msg := range s.Errors {
							adminHint(msg)
						}
					}
				})
			}
			ui.Row().FillWidth().Gap(9).Items(ui.Center).Children(func() {
				ui.Text(tr("其他会话文件")).Bold().FontSize(14)
				ui.Spacer()
				if ui.Button(tr("Pi 会话文件…")).Small().Outline().Disabled(m.importing).Clicked() {
					m.pickAgentFile("pi")
				}
				if ui.Button(tr("oh-my-pi 会话文件…")).Small().Outline().Disabled(m.importing).Clicked() {
					m.pickAgentFile("omp")
				}
				if ui.Button(tr("Trae CN 导出文件…")).Small().Outline().Disabled(m.importing).Clicked() {
					m.pickAgentFile("trae_cn")
				}
			})
			adminLine(func() {
				m.icon("doubao", 20)
				adminCaption(tr("豆包桌面端"), tr("用「我：」「豆包：」标明角色。未标注的整段文字保留为一条助手消息。"))
				if ui.Button(tr("选择TXT或MD…")).Small().Outline().Disabled(m.importing).Clicked() {
					m.pickAgentFile("doubao")
				}
				if ui.Button(tr("从剪贴板预览")).Small().Outline().Disabled(m.importing).Clicked() {
					text, err := app.ClipboardText()
					if err != nil || strings.TrimSpace(text) == "" {
						m.notice(tr("剪贴板中没有可读的文字"))
					} else if len(text) > 2<<20 {
						m.notice(fmt.Sprintf(tr("文件超过 %d MiB，请拆分后导入"), 2))
					} else {
						m.importing, m.filename, m.imported = true, tr("豆包桌面端"), nil
						m.previewImport("doubaoPreview", m.filename, []byte(text))
					}
				}
			})
			ui.Column().FillWidth().Gap(9).Children(func() {
				ui.Text(tr("支持的来源")).FontSize(14).Bold()
				ui.Column().FillWidth().PadX(15).Border(1, t.Border).Radius(10).Children(func() {
					for i, r := range [][4]string{
						{"memodock", "MemoDock", tr("导入含附件的对话归档。数据库快照请到设置中恢复。"), "ZIP / JSON"},
						{"paperclip", tr("本地文档"), tr("UTF-8 文本，最多 2 MiB。相同正文会自动跳过。"), "MD / TXT"},
						{"pi", "Pi CLI", tr("选择 Pi 的会话文件。自动同步只收录当前分支。"), "JSONL"},
						{"omp", "oh-my-pi", tr("默认识别标题行。没有标题行的旧会话请点上方的 oh-my-pi 按钮。"), "JSONL"},
						{"trae_cn", "Trae CN", tr("点上方的 Trae CN 导出文件。直接拖入 Markdown 会作为文档保存。"), "MD"},
						{"chatgpt", "ChatGPT", tr("设置 → 数据控制 → 导出数据，选择 ZIP 或 conversations.json"), "ZIP / JSON"},
						{"claude", "Claude", tr("设置 → 隐私 → 导出数据"), "ZIP / JSON"},
						{"deepseek", "DeepSeek", tr("设置 → 数据管理 → 导出数据，保留思考过程"), "ZIP / JSON"},
						{"gemini", "Gemini", tr("在 Google Takeout 中选择 Gemini 应用活动，导出 JSON"), "ZIP / JSON"},
						{"alma", "Alma", tr("选择原始 ZIP 或 JSON。旧版导入或ZIP迁移后，选「Alma 关联」核对历史。"), "ZIP / JSON"},
					} {
						if i > 0 {
							divider()
						}
						ui.Row().FillWidth().MinHeight(49).PadY(7).Gap(11).Items(ui.Center).Children(func() {
							m.icon(r[0], 20)
							ui.Wrap(r[1]).FontSize(13).Bold().Width(112).LineHeight(18)
							ui.Column().Width(0).Grow(1).Children(func() {
								ui.Wrap(r[2]).FillWidth().FontSize(12).Muted().LineHeight(18)
							})
							ui.Text(r[3]).Width(71).TextCenter().FontSize(11).Muted()
						})
					}
				})
			})
		})
	})
}

func (m *model) pickAgentFile(agent string) {
	m.pickFile(tr("导入历史对话…"), func(path string) {
		if m.pane != "import" {
			m.openView("import", "")
		}
		m.importFromFile(path, agent)
	})
}

func (m *model) importFile(path string) {
	if m.importing || m.doc.Text != "" {
		return
	}
	if m.format == "alma" || m.format == "alma-link" {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".zip" && ext != ".json" {
			m.notice(tr("请选择 Alma ZIP 或 JSON 文件"))
			return
		}
	}
	if m.format == "alma-link" {
		details := filepath.Base(path) + "\n" + tr("仅关联原有消息逐条匹配的对话，并追加新消息。其他对话将跳过。")
		m.confirm(tr("关联已有Alma对话？"), details, func() {
			if m.format == "alma-link" {
				m.importFromFile(path, "")
			}
		})
		return
	}
	m.importFromFile(path, "")
}

func (m *model) importFromFile(path, agent string) {
	if m.importing || m.doc.Text != "" {
		return
	}
	name, format := filepath.Base(path), m.format
	m.importing, m.filename, m.imported = true, name, nil
	if agent == "" && strings.EqualFold(filepath.Ext(name), ".zip") {
		m.backend("importLocalZip", []any{path, format}, nil, func(raw json.RawMessage, err error) {
			var summary importSummary
			if err == nil {
				err = json.Unmarshal(raw, &summary)
			}
			m.finishImport(summary, err)
		})
		return
	}
	go func() {
		fail := func(err error) { m.post(func() { m.importing = false; m.fail(err) }) }
		f, err := os.Open(path)
		if err != nil {
			fail(err)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			fail(err)
			return
		}
		if !info.Mode().IsRegular() {
			fail(errors.New(tr("请选择普通文件")))
			return
		}
		ext := strings.ToLower(filepath.Ext(name))
		if agent == "doubao" && ext != ".txt" && ext != ".md" {
			fail(errors.New(tr("请选择 .md 或 .txt 文档")))
			return
		}
		if (agent == "pi" || agent == "omp") && ext != ".jsonl" || agent == "trae_cn" && ext != ".md" {
			fail(errors.New(tr("Pi 和 oh-my-pi 请选择 JSONL 文件，Trae CN 请选择 Markdown 文件")))
			return
		}
		switch ext {
		case ".md", ".txt", ".jsonl":
			method, limit := "documentPreview", int64(2<<20)
			if ext == ".jsonl" {
				method, limit = "piPreview", 32<<20
				if agent == "omp" {
					method = "ompPreview"
				}
			} else if agent == "trae_cn" {
				method, limit = "traePreview", 32<<20
			} else if agent == "doubao" {
				method = "doubaoPreview"
			}
			data, err := io.ReadAll(io.LimitReader(f, limit+1))
			if err != nil {
				fail(err)
				return
			}
			if int64(len(data)) > limit {
				fail(fmt.Errorf(tr("文件超过 %d MiB，请拆分后导入"), limit>>20))
				return
			}
			m.post(func() { m.previewImport(method, name, data) })
		case ".json":
			if info.Size() > 200<<20 {
				fail(errors.New(tr("单独的JSON超过200 MiB，请改选原始ZIP或拆分文件。")))
				return
			}
			m.upload(archiveFile{io.LimitReader(f, info.Size()), url.PathEscape(name), format, info.Size()})
		default:
			fail(errors.New(tr("请选择ZIP、JSON、Pi或oh-my-pi的JSONL、MD或TXT文件")))
		}
	}()
}

func (m *model) previewImport(method, name string, data []byte) {
	m.backend(method, []any{name, data}, nil, func(raw json.RawMessage, err error) {
		m.importing = false
		if err == nil {
			err = json.Unmarshal(raw, &m.doc)
		}
		if err != nil {
			m.fail(err)
			return
		}
		if m.doc.Existing != "" {
			m.imported = &importSummary{DetectedFormat: tr("本地文档"), Skipped: 1, existingID: m.doc.Existing}
			m.notice(tr("已收录相同正文，保留原有文档「") + m.doc.Title + "」")
			m.doc = documentPreview{}
		}
	})
}

func (m *model) upload(file archiveFile) {
	var data struct{ Summary importSummary }
	ctx, cancel := context.WithTimeout(m.ctx, 5*time.Minute)
	defer cancel()
	res, err := m.fetch(ctx, "POST", "/api/import", file)
	if err == nil {
		defer res.Body.Close()
		err = json.NewDecoder(res.Body).Decode(&data)
	}
	m.post(func() { m.finishImport(data.Summary, err) })
}

func (m *model) finishImport(summary importSummary, err error) {
	m.importing = false
	if err != nil {
		m.fail(err)
		return
	}
	for i, msg := range summary.Errors {
		summary.Errors[i] = importProblem(msg)
	}
	if m.doc.Text != "" {
		if len(summary.Errors) > 0 && summary.Imported+summary.Updated == 0 {
			m.notice(summary.Errors[0])
			return
		}
		summary.DetectedFormat = m.doc.Format
		summary.existingID = m.doc.ConversationID
		m.doc = documentPreview{}
	}
	m.imported = &summary
	if len(summary.Errors) > 0 {
		m.notice(fmt.Sprintf(tr("导入结果中有 %d 项需要检查"), len(summary.Errors)))
	} else {
		m.notice(fmt.Sprintf(tr("导入完成 · 新增%d条，更新%d条"), summary.Imported, summary.Updated))
	}
	m.refreshSoon()
}

func importProblem(msg string) string {
	if !useEnglish.Load() {
		return msg
	}
	// 标题、文件名中的标点和模板用词需要原样保留。
	for _, reason := range []string{"导入文件缺少附件原件，已保留原对话。请导入包含原件的完整ZIP。", "对话没有有效正文或附件，已跳过。"} {
		if title, ok := strings.CutSuffix(msg, ": "+reason); ok {
			return title + ": " + tr(reason)
		}
	}
	for _, label := range []string{"归档缺少附件", "附件内容与归档摘要不一致"} {
		if title, file, ok := strings.Cut(msg, ": "+label); ok && file != "" {
			return title + ": " + tr(label) + " · " + strings.TrimPrefix(strings.TrimPrefix(file, "："), " ")
		}
	}
	for _, label := range []string{
		"ZIP 解压失败", "JSON 解析失败", "单个附件超过 200 MiB", "附件内容与归档摘要不一致",
		"ZIP 压缩包内未找到可识别的 JSON 数据文件", "ZIP 内对话 JSON 解压后合计超过 4 GiB，请分包导入",
		"对话分片必须是 JSON 数组", "对话分片编号无效", "不支持的 JSON 根结构，请确认导出文件来源",
		"单条对话超过 200 MiB，请拆分后导入", "JSON 结束后存在额外内容",
	} {
		msg = strings.ReplaceAll(msg, label, tr(label))
	}
	return strings.ReplaceAll(msg, "：", ": ")
}

func (m *model) commandSearch(previousID string) {
	m.commandCursor, m.commandMoved = 0, false
	m.commandRev++
	rev := m.commandRev
	m.commandPending = true
	if m.stopCommand != nil {
		m.stopCommand()
	}
	path := "/api/conversations?limit=8&q=" + url.QueryEscape(strings.TrimSpace(m.command))
	m.stopCommand = m.application.PostAfter(100*time.Millisecond, func() {
		var data struct{ Items []summary }
		m.api("GET", path, nil, &data, func(err error) {
			if m.commandRev != rev || m.pane != "commands" {
				return
			}
			m.commandPending = false
			m.commands = data.Items
			// 返回时结果顺序可能已改变，按对话标识恢复选择。
			if previousID != "" {
				for i, row := range m.commands {
					if row.ID == previousID {
						m.commandCursor = i
						break
					}
				}
			}
			m.fail(err)
		})
	})
}

const (
	commandRowHeight    = 38
	commandHeaderHeight = 26
	commandGap          = 2
)

type quickAction struct {
	label, icon, id, section, aliases string
}

func (m *model) quickActions(query string) []quickAction {
	actions := []quickAction{
		{"同步本地对话", "arrow.triangle.2.circlepath", "sync", "本地同步", "立即同步"},
		{"项目接力与记忆", "arrow.triangle.branch", "relay", "", "交接 项目上下文 handoff memory"},
		{"附件", "paperclip", "attachments", "", "文件 attachments"},
		{"导入到记忆坞", "square.and.arrow.down", "import", "导入与同步", "导入与同步 文件导入 import & sync files zip json"},
		{"本地同步与来源", "externaldrive", "agents", "导入与同步", "管理来源 本地Agent local sync sources"},
		{"浏览器扩展配对", "point.3.connected.trianglepath.dotted", "webpair", "导入与同步", "配对扩展 网页扩展 配对码 web extension chrome edge one-time pairing code"},
		{"设备互联", "point.3.connected.trianglepath.dotted", "device", "我的设备组", "多机 我的设备组 邀请设备 一键开启同步 我有邀请 复制同步邀请 同步电脑 设备配对 建立中心 加入设备组 device group devices hub pair invite cluster start syncing join & sync"},
		{"局域网收发", "point.3.connected.trianglepath.dotted", "lan", "设备互联", "局域网直连 发送 接收 local network"},
		{"跨设备同步与备份", "arrow.triangle.2.circlepath", "vault", "设备互联", "云端 云备份 网盘 同步文件夹 备份恢复 自动同步与备份 换机 加密链接 sync & backup sync folder encrypted link webdav cloud onedrive icloud dropbox"},
		{"MCP接入", "point.3.connected.trianglepath.dotted", "mcp", "数据与设置", "客户端 mcp clients stdio"},
		{"检索试跑", "magnifyingglass", "playground", "MCP接入", "mcp检索"},
		{"取用记录", "list.bullet", "activity", "MCP接入", "mcp记录"},
		{"本地备份与恢复", "externaldrive", "storage", "数据与设置", "数据与备份 数据目录 导出完整 ZIP 快照 恢复 清理孤立附件 重建索引 data & backup restore export full zip rebuild index open folder"},
		{"配对与安全", "gearshape", "security", "数据与设置", "权限 严格配对 端口 地址 port strict pairing"},
		{"切换深色或浅色外观", "gearshape", "theme", "常规", "外观 主题 dark light"},
		{"立即创建数据库快照备份", "externaldrive", "backup", "数据与备份", "本机快照 snapshot"},
		{"数据与设置", "gearshape", "settings", "常规", "语言 更新 启动 update language settings"},
	}
	if m.commandFrom == "" && m.reader.ID != "" && len(m.reader.Messages) > 0 {
		actions = append([]quickAction{{"导入与续聊", "arrow.triangle.branch", "transfer", "", "续写 continue"}}, actions...)
	}
	filtered := actions[:0]
	for _, cmd := range actions {
		// 空搜索先显示主要页面，输入关键词后可以直达组内功能。
		if query == "" {
			switch cmd.id {
			case "webpair", "lan", "vault", "storage", "security", "playground", "activity":
				continue
			}
		} else if !strings.Contains(strings.ToLower(tr(cmd.label)+" "+cmd.label+" "+cmd.id+" "+cmd.aliases), query) {
			continue
		}
		filtered = append(filtered, cmd)
	}
	return filtered
}

func (m *model) commandsPage() {
	t := ui.PageTheme()
	toolPane(tr("快速命令"), func() {
		ui.Text(tr("↑ ↓ 选择     ↩ 打开     Esc 返回")).FontSize(12).Muted()
	}, func() {
		ui.Column().FillWidth().Grow(1).Pad(20).Gap(12).Children(func() {
			input := ui.TextField(&m.command, tr("搜索对话或命令"), tr("搜索标题、正文、附件名或操作")).Icon(m.symbol("magnifyingglass")).FillWidth().Small()
			input.OnKey(m.commandKey)
			if m.commandFocus {
				input.RequestFocus()
				m.commandFocus = false
			}
			if m.searchChanged(input, &m.command) {
				m.commandSearch("")
			}
			if m.commandPending {
				m.toolEmpty("tool:magnifyingglass", tr("正在检索…"), "")
				return
			}
			query := strings.ToLower(strings.TrimSpace(m.command))
			filtered := m.quickActions(query)
			m.commandCount = len(m.commands) + len(filtered)
			if m.commandCount == 0 {
				m.toolEmpty("tool:magnifyingglass", tr("没有匹配的对话或命令"), tr("试试更短的关键词，或输入「备份」「同步」等操作名。"))
				return
			}
			runFirst := input.Submitted()
			results := ui.Scroll().Grow(1).FillWidth().Gap(commandGap).Scrollbars()
			m.revealCommand(results)
			results.Children(func() {
				index := 0
				row := func(title, icon, sub, snippet string, fn func()) {
					active := index == m.commandCursor
					index++
					r := hit(ui.Row().FillWidth().Height(commandRowHeight).PadX(11).Gap(11).Items(ui.Center), title, active)
					r.Children(func() {
						m.icon(icon, 17)
						name := conversationTitle(title)
						ui.Column().Width(0).Grow(1).Children(func() {
							ui.Row().FillWidth().Items(ui.Center).Gap(11).Children(func() {
								text := ui.Text(name).Width(0).Grow(1).FontSize(13).LineHeight(17).Ellipsis().EllipsisTooltip(true)
								if active {
									text.Bold()
								}
								if sub != "" {
									ui.Text(sub).Muted().FontSize(12).Shrink(0)
								}
							})
							if snippet != "" && snippet != name {
								ui.Text(snippet).FillWidth().Muted().FontSize(11.5).LineHeight(15).Ellipsis().EllipsisTooltip(true)
							}
						})
						if active {
							ui.Text("↩").Width(18).TextCenter().FontSize(14).Color(t.Info)
						}
					})
					if r.Clicked() || runFirst && active {
						runFirst = false
						fn()
					}
				}
				if len(m.commands) > 0 {
					label := tr("对话")
					if query == "" {
						label = tr("最近对话")
					}
					ui.Row().FillWidth().PadX(10).Height(commandHeaderHeight).Items(ui.Center).Children(func() {
						ui.Text(label).Bold().FontSize(12).Muted()
					})
				}
				for _, c := range m.commands {
					snippet := ""
					if query != "" && c.MatchedField != "none" {
						snippet = c.searchSnippet()
						if c.MatchedField == "title" {
							snippet = strings.TrimPrefix(snippet, conversationTitle(c.Title)+" · ")
						}
					}
					brand := c.brand()
					row(c.Title, brand, m.platformName(brand), snippet, func() {
						m.showMessage(c.ID, -1)
						m.reading.openCommand = true
					})
				}
				if len(filtered) > 0 {
					if len(m.commands) > 0 {
						divider()
					}
					ui.Row().FillWidth().PadX(10).Height(commandHeaderHeight).Items(ui.Center).Children(func() {
						ui.Text(tr("操作")).Bold().FontSize(12).Muted()
					})
				}
				for _, cmd := range filtered {
					row(tr(cmd.label), cmd.icon, tr(cmd.section), "", func() { m.runCommand(cmd.id) })
				}
			})
		})
	})
}

func (m *model) runCommand(cmd string) {
	switch cmd {
	case "device":
		m.openView("device", "我的设备组")
	case "lan":
		m.openView("device", "局域网直连")
	case "vault":
		m.openView("device", "自动同步与备份")
	case "mcp", "playground", "activity":
		m.adminState.mcp.tab = map[string]string{"mcp": "客户端", "playground": "检索试跑", "activity": "取用记录"}[cmd]
		m.openView("mcp", "")
	case "storage", "security", "settings":
		m.adminState.settings.tab = map[string]string{"storage": "数据与备份", "security": "配对与安全", "settings": "常规"}[cmd]
		m.openView("settings", "")
	case "transfer":
		if m.commandFrom == "" && m.reader.ID != "" && len(m.reader.Messages) > 0 {
			m.leavePane()
			m.openContinue()
		}
	case "sync":
		m.goBack()
		m.sync()
	case "theme":
		next := "dark"
		if m.service.Theme == "dark" {
			next = "light"
		}
		m.goBack()
		m.changeTheme(next)
	case "backup":
		m.goBack()
		m.api("POST", "/api/backup", nil, nil, func(err error) {
			if err == nil {
				m.notice(tr("数据库快照已保存"))
				if m.pane == "settings" && m.adminState.settings.tab == "数据与备份" {
					m.adminReload()
				}
			} else {
				m.fail(err)
			}
		})
	default:
		m.openView(cmd, "")
	}
}

func (m *model) changeTheme(next string) {
	m.api("PATCH", "/api/config", map[string]string{"theme": next}, nil, func(err error) {
		if err == nil {
			m.setTheme(next)
		} else {
			m.fail(err)
		}
	})
}
