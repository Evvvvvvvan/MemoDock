package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

type adminDiagnosis struct {
	OK, FTSConsistent                                                                                                 bool
	CheckedAt, JournalMode, QuickCheck, IntegrityStatus                                                               string
	ConversationCount, MessageCount, AttachmentRowCount, FTSDocumentCount, DiskAttachmentCount, OrphanAttachmentCount int
	OrphanAttachmentBytes, DBSizeBytes, WALSizeBytes, AttachmentsSizeBytes                                            int64
}
type adminBackup struct {
	Filename, Kind, CreatedAt, Path string
	SizeBytes                       int64
}
type adminCode struct {
	Code      string
	ExpiresAt time.Time
}
type adminAuth struct {
	HasActivePairingCode bool
	PairingCodeExpiresAt time.Time
}
type adminPlan struct {
	PlanLabel    string
	Capabilities map[string]bool
}
type adminSettings struct {
	cli             cliStatus
	cliInstructions cliInstructionUI
	report          *adminDiagnosis
	backups      []adminBackup
	login        map[string]bool
	loginEnabled bool
	code         adminCode
	clearCode    func() (bool, error)
	codeID       int
	auth         adminAuth
	plan         adminPlan
	port, tab    string
	upgrade      updateUI
	readOnlyApp  bool
	allBackups   bool
}

func (m *model) loadAdminSettings() {
	s := &m.adminState.settings
	if s.tab == "" {
		s.tab = "常规"
	}
	switch s.tab {
	case "数据与备份":
		// 数据库完整性检查和磁盘附件扫描只在查看存储页时执行。
		var health adminDiagnosis
		m.adminRead("/api/diagnose", &health, func() { s.report = &health })
		var backup struct{ Backups []adminBackup }
		m.adminRead("/api/backups", &backup, func() { s.backups = backup.Backups })
	case "配对与安全":
		// 访问权限和端口来自通用配置，无需读取扩展配对码或扫描数据库。
		s.cli = checkCLI(m.service.DataDir)
		s.cliInstructions.refresh()
	default:
		var entitlements adminPlan
		m.adminRead("/api/entitlements", &entitlements, func() { s.plan = entitlements })
	}
}

func adminBytes(n int64) string {
	size := float64(n)
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB"} {
		if size < 1024 || unit == "TiB" {
			if unit == "B" {
				return fmt.Sprintf("%d B", n)
			}
			return fmt.Sprintf("%.1f %s", size, unit)
		}
		size /= 1024
	}
	return ""
}

func adminPort(text string) (int, bool) {
	port, err := strconv.Atoi(strings.TrimSpace(text))
	return port, err == nil && port >= 1024 && port <= 65535
}

func (m *model) settingsPage() {
	a := &m.adminState
	s := &a.settings
	switch s.tab {
	case "配对与安全":
		m.pairingSettings()
	case "数据与备份":
		m.storageSettings()
	default:
		busy := a.busy != ""
		adminGroup(tr("外观与启动"), func() {
			adminLine(func() {
				adminCaption(tr("界面语言"), tr("立即生效。"))
				selector := ui.Select(&m.language, []string{"", "zh", "en"}, func(key string) string {
					switch key {
					case "en":
						return "English"
					case "zh":
						return "简体中文"
					default:
						return tr("跟随系统")
					}
				}).Width(148).Small()
				if _, picked := selector.Picked(); picked {
					ui.After(m.applyLanguage)
				}
			})
			divider()
			adminLine(func() {
				adminCaption(tr("外观"), tr("跟随系统时，明暗模式会自动切换。"))
				current := a.config.Theme
				ui.Choice(&a.config.Theme, []string{"system", "light", "dark"}, func(s string) string {
					switch s {
					case "light":
						return tr("浅色")
					case "dark":
						return tr("深色")
					default:
						return tr("跟随系统")
					}
				}).Width(252).Height(28).FontSize(12).Disabled(busy)
				if current != a.config.Theme {
					next := a.config.Theme
					a.config.Theme = current
					m.adminPatch("theme", next, tr("外观已更新"))
				}
			})
			divider()
			adminLine(func() {
				note := tr(loginHint)
				if !s.login["supported"] {
					note = tr(loginUnavailable)
				}
				adminCaption(tr("登录时启动"), note)
				s.loginEnabled = s.login["openAtLogin"]
				if ui.Switch(&s.loginEnabled, "").Label(tr("登录时启动")).Disabled(!s.login["supported"] || busy).Changed() {
					change := 0
					if s.loginEnabled {
						change = 1
					}
					s.login = loginState(change)
					if !s.login["supported"] || s.login["openAtLogin"] != s.loginEnabled {
						m.notice(tr("未能更新登录项，请检查系统设置"))
					} else {
						m.notice(tr("登录项已更新"))
					}
				}
			})
		})
		if m.service.Version != "" {
			adminGroup(tr("软件更新"), m.updateLine)
		}
		if s.plan.PlanLabel != "" {
			adminGroup(tr("可用功能"), func() {
				adminStatus(s.plan.PlanLabel, true)
				var list []string
				for _, v := range [][2]string{{"unlimitedHistory", tr("全部历史")}, {"crossSessionRecall", tr("跨会话召回")}, {"streamableHttpMcp", "HTTP MCP"}, {"stdioMcp", "Stdio MCP"}, {"allPlatformsSync", tr("多来源同步")}, {"losslessBackupExport", tr("备份与导出")}, {"thinkingIndexing", tr("思考检索")}, {"pairingSecurity", tr("安全配对")}} {
					if s.plan.Capabilities[v[0]] {
						list = append(list, v[1])
					}
				}
				adminHint(strings.Join(list, "  ·  "))
			})
		}
	}
}

func (m *model) dataDirectoryLine() {
	adminLine(func() {
		adminCaption(tr("本地数据目录"), m.service.DataDir)
		if m.location.CanMove() && ui.Button(tr("更改目录…")).Small().Height(28).Outline().Disabled(m.updateBusy() || m.adminState.settings.upgrade.cancel != nil).Clicked() {
			m.pickFolder(tr("选择目标磁盘或上级目录"), m.prepareMove)
		}
		if ui.Button(tr("打开目录")).Small().Height(28).Outline().Clicked() {
			m.openAfterLayout(m.service.DataDir, false, tr("无法打开数据目录"))
		}
	})
	if m.location != nil && len(m.location.Previous) > 0 {
		adminLine(func() {
			adminCaption(tr("上次迁移的原目录"), m.location.Previous[0])
			if ui.Button(tr("打开旧目录")).Small().Height(28).Outline().Clicked() {
				m.openAfterLayout(m.location.Previous[0], false, tr("无法打开数据目录"))
			}
		})
		adminHint(tr("迁移会保留旧副本。请先核对当前库的对话、附件和快照，再自行清理旧副本以释放空间。"))
	} else if m.location != nil && !m.location.CanMove() {
		adminHint(tr("当前由环境变量指定资料目录。请先退出并取消该设置。"))
	}
}

func (m *model) prepareMove(parent string) {
	if m.updateBusy() {
		return
	}
	m.adminState.busy = tr("正在检查资料目录")
	go func() {
		target, err := m.location.Destination(parent)
		var size int64
		if err == nil {
			size, err = m.location.Size()
		}
		m.post(func() {
			m.adminState.busy = ""
			if err != nil {
				m.fail(err)
				return
			}
			details := fmt.Sprintf(tr("即将退出并复制约%s至新建目录，核对后重新启动。请先关闭MCP客户端。原库保留，请勿选择共享或网盘目录。"), adminBytes(size))
			edits := m.updateEdits()
			if edits != "" {
				details += "\n" + tr("重启后未保存的编辑会丢失。请确认已另存，或取消并复制手写内容。")
			}
			m.confirm(tr("迁移本地资料并重启？"), details+"\n\n"+m.service.DataDir+"\n→ "+target, func() {
				if m.updateBusy() || m.adminState.settings.upgrade.cancel != nil || m.updateEdits() != edits || m.pane != "settings" || m.adminState.settings.tab != "数据与备份" {
					m.notice(tr("操作进行中，请稍后重试"))
					return
				}
				m.moveTo = target
				m.application.Quit()
			})
		})
	}()
}

func (m *model) browserPairing() {
	a := &m.adminState
	s := &a.settings
	adminGroup(tr("浏览器与扩展"), func() {
		adminHint(tr("在 Chrome 或 Edge 中配对扩展，收录你打开的网页对话。"))
		adminLine(func() {
			adminCaption(tr("一次性配对码"), tr("在扩展侧栏或本机开发页面输入。重新生成会使之前的码失效。"))
			if ui.Button(tr("生成配对码")).Small().Height(28).Primary().Disabled(a.busy != "").Clicked() {
				var next adminCode
				id := s.codeID
				m.adminAction(tr("生成配对码"), "/api/auth/pairing-code", nil, &next, func() {
					if !m.pairingOpen() || s.codeID != id {
						return
					}
					m.clearPairingCode()
					s.code = next
					m.pairingTick(next, 0)
				})
			}
		})
		if s.code.Code != "" && time.Now().Before(s.code.ExpiresAt) {
			ui.Row().FillWidth().PadX(14).PadY(10).Gap(14).Items(ui.Center).Radius(8).Background(ui.PageTheme().Selection).Children(func() {
				ui.Text(s.code.Code).Mono().FontSize(23).Bold().Color(ui.PageTheme().Info)
				ui.Textf(tr("剩余 %d 秒"), int(math.Ceil(time.Until(s.code.ExpiresAt).Seconds()))).FontSize(12).Muted()
				ui.Spacer()
				if ui.Button(tr("复制配对码")).Small().Height(28).Outline().Clicked() {
					m.copySensitiveText(s.code.Code, &s.clearCode)
				}
			})
		} else if s.auth.HasActivePairingCode && time.Now().Before(s.auth.PairingCodeExpiresAt) {
			adminHint(tr("已有尚未过期的配对码。需要显示新码时，请重新生成。"))
		}
	})
	adminGroup(tr("本机连接"), func() {
		adminLine(func() {
			adminCaption(tr("当前地址"), m.service.APIBaseURL)
			m.adminRefresh()
			if ui.Button(tr("复制地址")).Small().Outline().Clicked() {
				m.adminCopy(m.service.APIBaseURL)
			}
		})
		adminHint(tr("另一台电脑请在侧栏选择「设备互联」，使用设备邀请配对。"))
	})
}

func (m *model) pairingSettings() {
	a := &m.adminState
	s := &a.settings
	busy := a.busy != ""
	adminGroup(tr("配对"), func() {
		adminLine(func() {
			adminCaption(tr("网页扩展"), tr("为这台电脑上的 Chrome 或 Edge 生成一次性配对码。"))
			if ui.Button(tr("配对扩展")).Small().Outline().Clicked() {
				m.openView("webpair", "")
			}
		})
		divider()
		adminLine(func() {
			adminCaption(tr("设备互联"), tr("建立或加入设备组，管理自己的电脑。"))
			if ui.Button(tr("我的设备组")).Small().Outline().Clicked() {
				m.openView("device", "我的设备组")
			}
		})
	})
	adminGroup(tr("本地访问权限"), func() {
		adminLine(func() {
			adminCaption(tr("严格配对"), tr("开启后，命令行和 HTTP MCP 也要提供令牌。浏览器和扩展始终需要配对，Stdio 保持可用。"))
			if ui.Switch(&a.config.RequirePairingToken, "").Label(tr("严格配对")).Disabled(a.busy != "").Changed() {
				enabled := a.config.RequirePairingToken
				a.config.RequirePairingToken = !enabled
				if enabled {
					m.adminPatch("requirePairingToken", true, tr("严格配对已开启，请更新 HTTP 客户端鉴权"))
				} else {
					m.confirm(tr("关闭严格配对？"), tr("本机无浏览器来源的请求可直接读取对话。浏览器与扩展仍需配对。"), func() {
						m.adminPatch("requirePairingToken", false, tr("严格配对已关闭，浏览器仍需配对"))
					})
				}
			}
		})
	})
	adminGroup(tr("本机服务"), func() {
		adminLine(func() {
			adminCaption(tr("当前地址"), m.service.APIBaseURL)
			if ui.Button(tr("复制地址")).Small().Height(28).Ghost().Clicked() {
				m.adminCopy(m.service.APIBaseURL)
			}
		})
		divider()
		adminLine(func() {
			adminCaption(tr("启动端口"), tr("可用范围 1024–65535，保存后重启应用生效。"))
			ui.TextField(&s.port, tr("启动端口"), tr("端口")).Width(92).Height(28).Disabled(busy)
			if ui.Button(tr("保存端口")).Small().Height(28).Outline().Disabled(busy).Clicked() {
				if port, ok := adminPort(s.port); ok {
					s.port = strconv.Itoa(port)
					m.adminPatch("port", port, tr("端口已保存，重启后生效"))
				} else {
					m.notice(tr("请填写 1024–65535 之间的整数"))
				}
			}
		})
		if a.config.Port != m.service.Port {
			adminHint(fmt.Sprintf(tr("下次启动将尝试使用端口 %d。"), a.config.Port))
		}
	})
	m.cliSettings()
}

// 配对码被使用或重新生成后会提前失效。只在当前设置页存在有效码时轮询。
func (m *model) pairingOpen() bool {
	return m.pane == "webpair" || m.pane == "commands" && m.commandFrom == "webpair"
}

func (m *model) clearPairingCode() {
	s := &m.adminState.settings
	m.clearSecret(&s.clearCode)
	s.codeID++
	s.code = adminCode{}
}

func (m *model) pairingTick(expected adminCode, step int) {
	s := &m.adminState.settings
	if !m.pairingOpen() || s.code != expected {
		return
	}
	if !time.Now().Before(expected.ExpiresAt) {
		m.clearPairingCode()
		m.notice(tr("配对码已过期"))
		return
	}
	if step > 0 && step%3 == 0 {
		var auth adminAuth
		m.api("GET", "/api/auth/status", nil, &auth, func(err error) {
			if s.code != expected || !m.pairingOpen() {
				return
			}
			if err != nil {
				m.clearPairingCode()
				m.fail(err)
				return
			}
			s.auth = auth
			if !auth.HasActivePairingCode || !auth.PairingCodeExpiresAt.Equal(expected.ExpiresAt) {
				m.clearPairingCode()
				m.notice(tr("配对码已使用或失效"))
			}
		})
	}
	m.application.PostAfter(time.Second, func() { m.pairingTick(expected, step+1); m.wake.Invalidate() })
}

func (m *model) storageSettings() {
	a := &m.adminState
	s := &a.settings
	d := s.report
	busy := a.busy != "" || m.syncing
	m.dataDirectoryLine()
	adminGroup(tr("跨设备备份"), func() {
		adminLine(func() {
			adminCaption(tr("自动同步与备份"), tr("使用设备组、网盘文件夹或 WebDAV，也可从加密链接恢复。"))
			if ui.Button(tr("前往设备互联")).Small().Outline().Clicked() {
				m.openView("device", "自动同步与备份")
			}
		})
	})
	adminGroup(fmt.Sprintf(tr("数据库快照 · %d"), len(s.backups)), func() {
		adminLine(func() {
			ui.Wrap(tr("快照只备份数据库。需要同时保留附件时，请导出完整 ZIP。")).Width(0).Grow(1).FontSize(12).LineHeight(18).Muted()
			if ui.Button(tr("导出完整 ZIP")).Small().Height(28).Outline().Disabled(busy).Clicked() {
				m.download("/api/export/zip", map[string]any{}, "memodock-full-backup-"+time.Now().Format("2006-01-02")+".zip")
			}
			if ui.Button(tr("新建快照")).Small().Height(28).Primary().Disabled(busy).Clicked() {
				var result struct{ Backup adminBackup }
				m.adminAction(tr("创建快照"), "/api/backup", nil, &result, func() {
					m.notice(tr("已创建快照 · ") + adminBytes(result.Backup.SizeBytes))
					m.adminReload()
				})
			}
		})
		backups := s.backups
		if len(backups) > 3 && !s.allBackups {
			backups = backups[:3]
		}
		for _, item := range backups {
			ui.Key(item.Filename)
			divider()
			adminLine(func() {
				kind := tr("快照")
				switch item.Kind {
				case "pre-restore":
					kind = tr("恢复前保护")
				case "corrupt":
					kind = tr("异常归档")
				}
				adminCaption(item.Filename, kind+"  ·  "+adminDate(item.CreatedAt)+"  ·  "+adminBytes(item.SizeBytes))
				if ui.Button(tr("恢复…")).Small().Height(28).Outline().Disabled(busy).Tooltip(item.Path).Clicked() {
					m.confirm(tr("恢复数据库？"), tr("将用 ")+item.Filename+tr(" 替换当前数据库。服务会先校验快照并备份当前库。附件文件不会随快照回滚。"), func() { m.restoreAdminBackup(item.Filename) })
				}
			})
		}
		if len(s.backups) == 0 {
			m.adminEmpty("tool:doc.on.doc", tr("暂无可恢复的本地快照"), tr("新建快照后，可在这里查看时间、大小并恢复数据库。"))
		}
		if len(s.backups) > 3 {
			label := fmt.Sprintf(tr("查看全部 %d 份快照"), len(s.backups))
			if s.allBackups {
				label = tr("只显示最近三份")
			}
			if ui.Button(label).Small().Ghost().Clicked() {
				s.allBackups = !s.allBackups
			}
		}
	})
	adminGroup(tr("存储与健康"), func() {
		if d == nil {
			adminHint(tr("正在检查数据库和附件…"))
			return
		}
		ui.Row().FillWidth().PadX(14).PadY(10).Items(ui.Center).Gap(12).Background(ui.PageTheme().Muted).Radius(8).Children(func() {
			for _, item := range []struct{ title, value, note string }{
				{tr("对话"), strconv.Itoa(d.ConversationCount), tr("数据库  ") + adminBytes(d.DBSizeBytes)},
				{tr("消息"), strconv.Itoa(d.MessageCount), tr("写入日志  ") + adminBytes(d.WALSizeBytes)},
				{tr("附件记录"), strconv.Itoa(d.AttachmentRowCount), fmt.Sprintf(tr("磁盘文件 %d 个  ·  %s"), d.DiskAttachmentCount, adminBytes(d.AttachmentsSizeBytes))},
			} {
				ui.Column().Width(0).Grow(1).Gap(3).Children(func() {
					ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
						ui.Text(item.value).FontSize(17).Bold()
						ui.Text(item.title).Muted().FontSize(12)
					})
					ui.Text(item.note).FillWidth().Ellipsis().EllipsisTooltip(true).Muted().FontSize(12)
				})
			}
		})
		divider()
		adminLine(func() {
			title := tr("检查通过")
			if !d.OK || !d.FTSConsistent {
				title = tr("请检查数据库或索引")
			}
			note := fmt.Sprintf(tr("quick_check  %s  ·  %s  ·  %s  ·  FTS5 索引 %d / %d 条"), d.QuickCheck, d.IntegrityStatus, d.JournalMode, d.FTSDocumentCount, d.ConversationCount)
			adminCaption(title+"  ·  "+adminDate(d.CheckedAt), note)
			if ui.Button(tr("重建索引")).Small().Height(28).Outline().Disabled(busy).Clicked() {
				var result struct{ IndexedConversations int }
				m.adminAction(tr("重建索引"), "/api/rebuild-index", nil, &result, func() {
					m.notice(fmt.Sprintf(tr("已重建 %d 条对话的索引"), result.IndexedConversations))
					m.adminReload()
				})
			}
		})
		divider()
		adminLine(func() {
			adminCaption(tr("孤立附件"), fmt.Sprintf(tr("%d 个文件，合计 %s"), d.OrphanAttachmentCount, adminBytes(d.OrphanAttachmentBytes)))
			if ui.Button(tr("清理孤立附件")).Small().Height(28).DangerOutline().Disabled(busy || d.OrphanAttachmentCount == 0).Clicked() {
				m.confirm(tr("清理孤立附件？"), tr("将永久删除当前数据库未引用的文件。旧快照可能仍需要这些原件，快照本身不含附件。请先单独备份附件目录。"), m.cleanupAdminFiles)
			}
		})
	})
}

func (m *model) restoreAdminBackup(filename string) {
	var result struct{ RestoredFrom, PreRestoreBackup string }
	m.adminAction(tr("正在恢复"), "/api/backups/restore", map[string]string{"filename": filename}, &result, func() {
		note := tr("已恢复 ") + result.RestoredFrom
		if result.PreRestoreBackup != "" {
			note += tr("，当前库已在恢复前另存")
		}
		m.adminState.mcp.clearResults()
		m.adminState.mcp.activities = nil
		m.notice(note)
		m.refreshSoon()
		m.adminReload()
	})
}

func (m *model) cleanupAdminFiles() {
	var result struct {
		RemovedFiles, RemainingFiles int
		FreedBytes                   int64
		Errors                       []string
	}
	m.adminAction(tr("清理孤立附件"), "/api/cleanup-orphans", nil, &result, func() {
		m.notice(fmt.Sprintf(tr("清理 %d 个文件，释放 %s · 剩余 %d 个 · %d 项异常"), result.RemovedFiles, adminBytes(result.FreedBytes), result.RemainingFiles, len(result.Errors)))
		m.adminReload()
	})
}
