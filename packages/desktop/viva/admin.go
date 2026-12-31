package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

type adminConfig struct {
	AutoSyncAgents, RequirePairingToken bool
	SyncIntervalSec, Port               int
	EnabledAgents                       map[string]bool
	ExtraSourceDirs                     map[string][]string
	Theme                               string
}

type adminState struct {
	config   adminConfig
	loaded   bool
	rev      int
	busy     string
	warning  string
	debounce func()
	sources  adminSources
	settings adminSettings
	mcp      adminMCP
}

func (m *model) adminEnter() {
	a := &m.adminState
	a.loaded = false
	a.settings.port = ""
	m.clearPairingCode()
	if m.pane == "settings" {
		a.settings.login = loginState(-1)
	}
	if a.mcp.target == "" {
		a.mcp.target = "antigravity"
		a.mcp.skill = true
		a.mcp.budget = 9600
	}
	m.adminReload()
}

// 每次切页都使前一页的异步响应失效。后台同步和托盘变更共用同一刷新入口。
func (m *model) adminChanged(kind string) {
	a := &m.adminState
	if kind == "backup_restored" {
		a.mcp.clearResults()
		a.mcp.activities = nil
	}
	if m.pane != "agents" && m.pane != "mcp" && m.pane != "settings" && m.pane != "webpair" {
		return
	}
	switch kind {
	case "login":
		a.settings.login = loginState(-1)
		return
	case "recall_recorded":
		if m.pane == "mcp" && a.mcp.tab == "取用记录" {
			m.loadAdminActivity()
		}
		return
	case "sync_completed", "conversation_upserted", "conversation_deleted":
		if m.pane == "mcp" || m.pane == "webpair" || (m.pane == "settings" && a.settings.tab != "数据与备份") {
			return
		}
	case "config_changed", "backup_restored":
	default:
		return
	}
	if a.debounce != nil {
		a.debounce()
	}
	a.debounce = m.application.PostAfter(250*time.Millisecond, func() {
		a.debounce = nil
		m.adminReload()
	})
}

func (m *model) adminReload() {
	a := &m.adminState
	if a.debounce != nil {
		a.debounce()
		a.debounce = nil
	}
	a.rev++
	a.warning = ""
	switch m.pane {
	case "agents":
		m.loadAdminSources()
	case "webpair":
		var auth adminAuth
		m.adminRead("/api/auth/status", &auth, func() { a.settings.auth = auth })
	case "settings":
		m.loadAdminSettings()
	case "mcp":
		m.loadAdminMCP()
	default:
		return
	}
	var result struct{ Config adminConfig }
	m.adminRead("/api/config", &result, func() {
		if a.config.RequirePairingToken != result.Config.RequirePairingToken {
			a.mcp.transport = ""
		}
		if a.settings.port == "" || a.settings.port == strconv.Itoa(a.config.Port) {
			a.settings.port = strconv.Itoa(result.Config.Port)
		}
		a.config = result.Config
		a.loaded = true
	})
}

func (m *model) adminRead(path string, result any, onRead func()) {
	a := &m.adminState
	rev, pane := a.rev, m.pane
	m.api("GET", path, nil, result, func(err error) {
		if rev != a.rev || pane != m.pane {
			return
		}
		if err != nil {
			a.warning = err.Error()
			return
		}
		onRead()
	})
}

func (m *model) adminAction(title, path string, body, result any, onSuccess func()) {
	a := &m.adminState
	if a.busy != "" {
		return
	}
	a.busy = title
	method := "POST"
	if path == "/api/config" {
		method = "PATCH"
	}
	m.api(method, path, body, result, func(err error) {
		a.busy = ""
		if err != nil {
			m.fail(err)
			return
		}
		onSuccess()
	})
}

func (m *model) adminPatch(key string, value any, note string) {
	if key == "theme" {
		if mode, ok := value.(string); ok {
			m.chooseScheme(mode)
		}
		return
	}
	var out struct{ Config json.RawMessage }
	m.adminAction(tr("保存设置"), "/api/config", map[string]any{key: value}, &out, func() {
		m.applyConfig(out.Config)
		m.notice(note)
		m.adminReload()
	})
}

func (m *model) setSourceFolders(id string, dirs []string) {
	a := &m.adminState
	if a.busy != "" {
		return
	}
	a.busy = tr("保存设置")
	m.backend("setSourceFolders", []any{map[string][]string{id: dirs}}, nil, func(raw json.RawMessage, err error) {
		a.busy = ""
		if err != nil {
			m.fail(err)
			return
		}
		m.applyConfig(raw)
		m.notice(tr("额外来源目录已更新"))
		m.adminReload()
	})
}

func (m *model) sourceTabs() {
	view := m.pane
	if ui.Choice(&view, []string{"import", "agents", "webpair"}, func(id string) string {
		switch id {
		case "agents":
			return tr("本地同步")
		case "webpair":
			return tr("网页扩展")
		default:
			return tr("文件导入")
		}
	}).Width(364).Height(30).FontSize(13).Changed() {
		m.openView(view, "")
	}
}

func (m *model) settingsTabs() {
	a := &m.adminState
	tab := a.settings.tab
	if m.pane == "mcp" {
		tab = "MCP接入"
	} else if tab == "" {
		tab = "常规"
	}
	width := float32(378)
	if useEnglish.Load() {
		width = 464
	}
	if ui.Choice(&tab, []string{"常规", "配对与安全", "MCP接入", "数据与备份"}, tr).Width(width).Height(30).FontSize(12).Changed() {
		if tab == "MCP接入" {
			m.openView("mcp", "")
		} else {
			a.settings.tab = tab
			if m.pane == "settings" {
				m.adminReload()
			} else {
				m.openView("settings", "")
			}
		}
	}
}

func (m *model) adminPage() {
	a := &m.adminState
	sources := m.pane == "agents" || m.pane == "webpair"
	title := tr("数据与设置")
	if sources {
		title = tr("导入与同步")
	}
	ui.Key(m.pane)
	toolPane(title, func() {
		if sources {
			m.sourceTabs()
		} else {
			m.settingsTabs()
		}
		if !sources {
			m.adminRefresh()
		}
	}, func() {
		if a.busy != "" {
			ui.Row().FillWidth().PadX(20).PadTop(6).Children(func() { ui.Text(a.busy + "…").Muted().FontSize(12) })
		}
		if m.pane == "mcp" && a.loaded {
			if ui.Tabs(&a.mcp.tab, []string{"客户端", "检索试跑", "取用记录"}, tr).Line().PadX(20).Height(36).FontSize(13).Changed() {
				a.mcp.evidenceID++
				if a.mcp.tab == "取用记录" {
					m.loadAdminActivity()
				}
			}
			divider()
		}
		// 分段导航固定在标题栏，各子页保留独立的滚动位置。
		if m.pane == "settings" {
			ui.Key(a.settings.tab)
		} else if m.pane == "mcp" {
			ui.Key(a.mcp.tab)
		}
		ui.Scroll().FillWidth().Grow(1).Scrollbars().Pad(20).Gap(18).Children(func() {
			if a.warning != "" {
				adminLine(func() {
					adminCaption(tr("部分数据未能更新，请刷新重试"), a.warning)
					if sources && !a.loaded {
						m.adminRefresh()
					}
				})
			}
			if !a.loaded {
				if a.warning == "" {
					ui.Text(tr("正在读取本机设置…")).Muted()
				}
				return
			}
			switch m.pane {
			case "webpair":
				m.browserPairing()
			case "agents":
				m.sourcesPage()
			case "settings":
				m.settingsPage()
			case "mcp":
				m.mcpPage()
			}
		})
	})
}

func (m *model) adminRefresh() {
	if ui.Button(tr("刷新")).Small().Height(28).Outline().Disabled(m.adminState.busy != "").Clicked() {
		m.adminReload()
	}
}

func adminGroup(title string, body func()) {
	ui.Key(title)
	ui.Column().FillWidth().Gap(8).Children(func() {
		ui.Text(title).FontSize(14).Bold()
		ui.Column().FillWidth().PadX(14).PadY(12).Gap(10).Border(1, ui.PageTheme().Border).Radius(10).Children(body)
	})
}
func adminLine(body func()) {
	ui.Row().FillWidth().MinHeight(28).Gap(10).Items(ui.Center).Children(body)
}
func adminHint(text string) {
	ui.Wrap(text).FillWidth().FontSize(12).LineHeight(18).Muted()
}
func adminCaption(title, note string) {
	ui.Column().Width(0).Grow(1).Gap(2).Children(func() {
		ui.Text(title).FillWidth().Ellipsis().EllipsisTooltip(true).FontSize(13)
		if note != "" {
			adminHint(note)
		}
	})
}
func (m *model) adminEmpty(icon, title, note string) {
	ui.Row().FillWidth().Pad(14).Gap(12).Radius(8).Items(ui.Center).Background(ui.PageTheme().Muted).Children(func() {
		m.icon(icon, 18)
		adminCaption(title, note)
	})
}
func adminStatus(label string, active bool) {
	t := ui.PageTheme()
	bg, fg := t.Muted, t.MutedForeground
	if active {
		bg, fg = t.Selection, t.Info
	}
	ui.Row().PadX(8).Height(22).Items(ui.Center).Radius(6).Background(bg).Children(func() {
		ui.Text(label).FontSize(12).Color(fg)
	})
}
func adminDate(value string) string {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04")
}
func (m *model) adminCopy(text string) {
	if !copyText(text) {
		m.notice(tr("剪贴板不可用"))
		return
	}
	m.notice(tr("已复制到剪贴板"))
}

type adminAgent struct {
	Agent, Name, RootPath                                 string
	RootPaths                                             []string
	Exists, Enabled                                       bool
	DetectedFiles, EstimatedSessions, SyncedConversations int
	RecognizedSessions, MatchedSessions                   int
	ScanCheckedAt                                         string
	UncollectedReasons                                    map[string]int
}
type adminHealth struct {
	Agent, CheckedAt, LastSuccessAt              string
	SkippedUnchanged, SuspectedGaps, FailedFiles int
}
type adminSyncRow struct {
	Agent                                  string
	ScannedFiles, Synced, SkippedUnchanged int
	RecognizedSessions, MatchedSessions    int
	Errors                                 []string
}
type adminLastSync struct {
	FinishedAt  string
	Results     []adminSyncRow
	TotalSynced int
}
type adminSources struct {
	rows        []adminAgent
	health      map[string]adminHealth
	last        adminLastSync
	expanded    string
	showMissing bool
	traeOn      bool
	traeProblem string
	traeAccess  string
}

func (m *model) loadAdminSources() {
	a := &m.adminState
	var status struct{ Agents []adminAgent }
	m.adminRead("/api/agents/status", &status, func() { a.sources.rows = status.Agents })
	var stats struct{ LastSync adminLastSync }
	m.adminRead("/api/stats", &stats, func() { a.sources.last = stats.LastSync })
	rev := a.rev
	m.backend("traeCapture", nil, nil, func(raw json.RawMessage, err error) {
		if rev != a.rev || m.pane != "agents" {
			return
		}
		a.sources.traeProblem = ""
		if err != nil || json.Unmarshal(raw, &a.sources.traeOn) != nil {
			a.sources.traeProblem = tr("请检查 Trae CN 的 hooks.json，现有配置未更改。")
		}
	})
	m.backend("traePermission", nil, nil, func(raw json.RawMessage, err error) {
		if rev != a.rev || m.pane != "agents" {
			return
		}
		if err != nil || json.Unmarshal(raw, &a.sources.traeAccess) != nil {
			a.sources.traeAccess = "unknown"
		}
	})
	m.backend("getSourceHealth", nil, nil, func(raw json.RawMessage, err error) {
		if rev != a.rev || m.pane != "agents" {
			return
		}
		var list []adminHealth
		a.sources.health = make(map[string]adminHealth)
		if err != nil || json.Unmarshal(raw, &list) != nil {
			a.warning = tr("无法读取同步历史，仅显示最近一轮结果。")
			return
		}
		for _, h := range list {
			a.sources.health[h.Agent] = h
		}
	})
}

func (m *model) syncAdminSource(id string, rescan bool) {
	if m.syncing || m.adminState.busy != "" {
		return
	}
	m.syncing = true
	m.adminState.busy = tr("正在同步")
	if rescan {
		m.adminState.busy = tr("正在重新扫描")
	}
	var result struct{ Summary adminLastSync }
	m.api("POST", "/api/sync/agents", map[string]any{"agent": id, "rescan": rescan}, &result, func(err error) {
		m.syncing = false
		m.adminState.busy = ""
		if err != nil {
			m.fail(err)
			return
		}
		m.adminState.sources.last = result.Summary
		failures := 0
		note := fmt.Sprintf(tr("新增或更新 %d 条对话"), result.Summary.TotalSynced)
		for _, item := range result.Summary.Results {
			failures += len(item.Errors)
			if rescan && item.Agent == id {
				note = fmt.Sprintf(tr("已复查 %d 份文件 · 当前来源可识别 %d 条，其中已收录 %d 条"), item.ScannedFiles, item.RecognizedSessions, item.MatchedSessions)
			}
		}
		if failures > 0 {
			note += fmt.Sprintf(tr(" · %d 项异常，请展开来源查看"), failures)
		}
		m.notice(note)
		m.refreshSoon()
		if m.pane == "agents" {
			m.adminReload()
		}
	})
}

var sourceNotes = map[string]string{
	"antigravity":      "读取本地会话转录与思考记录。",
	"codex":            "读取本地会话、模型与工作目录。",
	"claude_code":      "读取项目中的 JSONL 会话和思考内容。",
	"gemini_cli":       "读取各项目的会话 JSON 归档。",
	"cursor":           "只读查看工作区 SQLite 中的 Composer 和聊天记录。",
	"opencode":         "读取本地会话归档。",
	"deepseek_harness": "读取 JSONL 和压缩会话，检查事件序号与尾帧是否完整。",
	"workbuddy":        "读取本地项目中的 JSONL 会话。",
	"zcode":            "只读查看本地 SQLite 会话库。",
	"pi":               "按 Pi 会话的当前分支读取问题、回答、思考和内嵌图片。",
	"omp":              "按 oh-my-pi 会话的当前分支收录正文和内嵌图片，跳过变更日志。",
	"trae_cn":          "从专用目录读取新问答和手动导出的 Markdown。",
	"qwen_work":        "读取本地工作区中的历史会话。",
	"hermes":           "只读同步当前 Hermes 配置中的会话正文、项目目录和内嵌图片。",
	"grok_bot":         "读取本地导出的 JSON，每个文件对应一段会话。",
}

func (m *model) confirmTrae(method, title, detail, notice string, enable bool) {
	m.confirm(title, detail, func() {
		m.adminState.busy = title
		m.backend(method, []any{enable}, nil, func(_ json.RawMessage, err error) {
			m.adminState.busy = ""
			if err != nil {
				m.notice(tr(err.Error()))
			} else {
				m.notice(notice)
			}
			if m.pane == "agents" {
				m.adminReload()
			}
		})
	})
}

func (m *model) traeControls(busy bool) {
	s := &m.adminState.sources
	managed := s.traeAccess == "managed"
	adminHint(tr("旧对话请从 Trae CN 导出 Markdown。记忆坞只读取上面的收录目录，不读取受保护的历史库。"))
	if s.traeProblem != "" {
		adminHint(s.traeProblem)
	} else if s.traeOn {
		adminHint(tr("已登记两条命令。请在 Trae CN → 设置 → Hooks → 全局打开「已配置的 Hooks」，新建一轮问答后点「同步」。若仍无记录，请查看 Hooks → 运行日志。"))
		switch s.traeAccess {
		case "available":
			adminHint(tr("沙箱可能阻止新问答写入。若日志提示拒绝写入，可在下方单独授权收录目录。"))
		case "readWrite":
			adminHint(tr("已有读写规则覆盖收录目录。请在 Trae CN 的全局权限配置中管理。"))
		case "readOnly":
			adminHint(tr("收录目录受只读规则保护。请在 Trae CN → 权限审批 → 全局权限配置中核实。"))
		case "missing":
			adminHint(tr("请先在 Trae CN → 设置 → 权限审批打开全局权限配置，再回到这里刷新。"))
		case "unknown":
			adminHint(tr("无法安全调整 Trae CN 收录目录的授权，请检查全局权限配置。"))
		}
	}
	if managed {
		adminHint(tr("记忆坞已为收录目录添加读写规则。关闭收录后，仍可在这里撤销授权。"))
	}
	adminLine(func() {
		label := tr("开启新对话收录")
		detail := tr("将备份已有 hooks.json，并为当前用户的所有项目登记两条命令。在 Trae CN 启用后，新提问和最终回复将以明文保存在本机。暂停同步或退出记忆坞不会停止收录。")
		notice := tr("已登记命令。请在 Trae CN → 设置 → Hooks → 全局确认启用。")
		if s.traeOn {
			label = tr("关闭新对话收录")
			detail = tr("仅移除当前 MemoDock 的收录命令。之前保存的对话和其他钩子会保留。")
			notice = tr("已关闭 Trae CN 新对话收录")
		}
		if ui.Button(label).Small().Outline().Disabled(busy || s.traeProblem != "").Clicked() {
			m.confirmTrae("traeCapture", label, detail, notice, !s.traeOn)
		}
		if managed || s.traeOn && s.traeAccess == "available" && s.traeProblem == "" {
			label = tr("授权收录目录")
			detail = tr("将备份并更新 Trae CN 的全局权限配置，仅添加 ~/.trae-cn/memodock 的读写权限。沙箱保持开启，所有项目的沙箱命令都能读写这里的明文问答。可在此撤销。")
			notice = tr("已添加目录授权。请在 Trae CN 新建一轮问答后同步。")
			if managed {
				label = tr("撤销目录授权")
				detail = tr("仅移除记忆坞添加的目录授权。已有问答不会删除，沙箱可能无法继续写入新问答。")
				notice = tr("已撤销记忆坞添加的目录授权")
			}
			if ui.Button(label).Small().Outline().Disabled(busy).Clicked() {
				m.confirmTrae("traePermission", label, detail, notice, !managed)
			}
		}
		if ui.Button(tr("导入历史对话…")).Small().Ghost().Disabled(busy).Clicked() {
			m.pickAgentFile("trae_cn")
		}
	})
}

func (m *model) sourcesPage() {
	a := &m.adminState
	busy := a.busy != "" || m.syncing
	s := &a.sources
	t := ui.PageTheme()
	ui.Row().FillWidth().PadX(14).PadY(11).Gap(12).Items(ui.Center).Background(t.Muted).Radius(9).Children(func() {
		adminCaption(tr("后台自动同步"), tr(backgroundHint))
		current := a.config.SyncIntervalSec
		intervals := []int{30, 60, 180, 300, 900}
		if !slices.Contains(intervals, current) {
			intervals = append(intervals, current)
		}
		ui.Select(&a.config.SyncIntervalSec, intervals, func(n int) string {
			if n%60 == 0 {
				return fmt.Sprintf(tr("每 %d 分钟"), n/60)
			}
			return fmt.Sprintf(tr("每 %d 秒"), n)
		}).Width(122).Small().Height(28).Disabled(busy)
		if current != a.config.SyncIntervalSec {
			next := a.config.SyncIntervalSec
			a.config.SyncIntervalSec = current
			m.adminPatch("syncIntervalSec", next, tr("同步间隔已保存"))
		}
		if ui.Switch(&a.config.AutoSyncAgents, "").Label(tr("后台自动同步")).Disabled(busy).Changed() {
			next := a.config.AutoSyncAgents
			a.config.AutoSyncAgents = !next
			m.adminPatch("autoSyncAgents", next, tr("自动同步设置已保存"))
		}
	})
	enabled := 0
	var available, missing []*adminAgent
	for i := range s.rows {
		source := &s.rows[i]
		if on, ok := a.config.EnabledAgents[source.Agent]; ok {
			source.Enabled = on
		}
		if source.Enabled {
			enabled++
		}
		// 没有本机文件的来源仍可配置。已有归档、采集报错或正在收录的来源始终放在前面。
		h := s.health[source.Agent]
		if source.Exists || source.SyncedConversations > 0 || h.SuspectedGaps+h.FailedFiles > 0 ||
			source.Agent == "trae_cn" && (s.traeOn || s.traeProblem != "" || s.traeAccess == "managed") ||
			slices.ContainsFunc(s.last.Results, func(item adminSyncRow) bool {
				return item.Agent == source.Agent && len(item.Errors) != 0
			}) {
			available = append(available, source)
		} else {
			missing = append(missing, source)
		}
	}
	if len(available) == 0 {
		available, missing = missing, nil
	}
	ui.Column().FillWidth().Gap(8).Children(func() {
		adminLine(func() {
			ui.Text(tr("本地Agent")).Bold().FontSize(14)
			if len(s.rows) > 0 {
				ui.Textf(tr("已启用 %d / %d"), enabled, len(s.rows)).Muted().FontSize(12)
			}
			if s.last.FinishedAt != "" {
				ui.Textf(tr("最近同步 %s  ·  新增或更新 %d 条"), adminDate(s.last.FinishedAt), s.last.TotalSynced).Width(0).Grow(1).Muted().FontSize(12).Ellipsis().EllipsisTooltip(true)
			} else {
				ui.Spacer()
			}
			m.adminRefresh()
			label := tr("同步已启用来源")
			if m.syncing {
				label = tr("正在同步…")
			}
			if ui.Button(label).Small().Height(28).Primary().Disabled(busy || !a.loaded || enabled == 0).Clicked() {
				m.sync()
			}
		})
		if len(s.rows) == 0 {
			if s.rows == nil {
				adminHint(tr("正在检查来源目录…"))
			} else {
				m.adminEmpty("tool:list.bullet", tr("暂无本地来源"), tr("打开本机 AI 工具并保存对话后，点按刷新重新检查。"))
			}
			return
		}
		ui.Column().FillWidth().Radius(9).Border(1, t.Border).Pad(4).Children(func() {
			ui.Row().FillWidth().Height(29).PadX(8).Gap(8).Items(ui.Center).Background(t.Muted).Radius(6).Children(func() {
				ui.Text(tr("工具")).Width(0).Grow(1).FontSize(12).Muted()
				ui.Text(tr("本机文件")).Width(74).FontSize(12).Muted()
				ui.Text(tr("可识别")).Width(65).FontSize(12).Muted()
				ui.Text(tr("已收录")).Width(56).FontSize(12).Muted()
				if ui.PageBounds().Width-m.sidebarWidth() >= 860 {
					ui.Text(tr("本轮未变化")).Width(78).FontSize(12).Muted()
				}
				ui.Text(tr("最近成功")).Width(108).FontSize(12).Muted()
				ui.Text(tr("单次")).Width(54).TextCenter().FontSize(12).Muted()
				ui.Text(tr("启用")).Width(46).TextCenter().FontSize(12).Muted()
			})
			for i, source := range available {
				if i > 0 {
					divider()
				}
				ui.Key(source.Agent)
				m.sourceRow(source, busy)
			}
			if len(missing) > 0 {
				divider()
				label := fmt.Sprintf(tr("其他来源 · %d"), len(missing))
				row := hit(ui.Row().FillWidth().Height(36).PadX(12).Gap(8).Items(ui.Center), label, false)
				row.Children(func() {
					arrow := "chevron.right"
					if s.showMissing {
						arrow = "chevron.down"
					}
					m.icon("tool:"+arrow, 10)
					ui.Text(label).FontSize(13).Bold()
					ui.Text(tr("暂未检测到本机文件，可展开设置收录方式。")).FontSize(12).Muted().Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				})
				if row.Clicked() {
					s.showMissing = !s.showMissing
				}
				if s.showMissing {
					ui.Column().FillWidth().PadLeft(16).Children(func() {
						for _, source := range missing {
							divider()
							ui.Key(source.Agent)
							m.sourceRow(source, busy)
						}
					})
				}
			}
		})
		adminHint(tr("文件与会话不一一对应。可识别按上次扫描去重，已收录含本机保留的历史，未变化按文件计。"))
		adminHint(tr("点按工具名查看采集目录与检查结果。开关控制后台同步和「同步已启用来源」，单次同步不受影响。"))
	})
	if s.last.FinishedAt != "" {
		adminGroup(tr("最近一轮同步明细"), func() {
			count := 0
			for _, r := range s.last.Results {
				if r.ScannedFiles == 0 && len(r.Errors) == 0 {
					continue
				}
				count++
				adminLine(func() {
					m.icon(r.Agent, 17)
					ui.Text(m.platformName(r.Agent)).Width(0).Grow(1).FontSize(13).Ellipsis()
					ui.Textf(tr("扫描 %d"), r.ScannedFiles).Width(92).FontSize(12).Muted()
					ui.Textf(tr("新增或更新 %d"), r.Synced).Width(130).FontSize(12)
					ui.Textf(tr("本轮未变化 %d"), r.SkippedUnchanged).Width(120).FontSize(12).Muted()
					ui.Textf(tr("异常 %d"), len(r.Errors)).Width(84).FontSize(12).Muted()
				})
			}
			if count == 0 {
				adminHint(tr("本次未发现可用文件。"))
			}
		})
	}
}

func (source *adminAgent) scanDetails() string {
	var reasons []string
	if n := source.RecognizedSessions - source.MatchedSessions; n > 0 {
		reasons = append(reasons, fmt.Sprintf(tr("可识别但本机未收录 %d"), n))
	}
	for _, item := range []struct{ key, label string }{
		{"missingFiles", "已收录但源文件缺失 %d"},
		{"indexOnly", "索引有记录但找不到文件 %d，可能是旧索引"},
		{"parseFailed", "读取或解析失败 %d"},
		{"partial", "记录不完整 %d"},
		{"emptyRecords", "无可提取正文 %d"},
		{"duplicates", "重复会话已合并 %d"},
		{"subagents", "子任务未单独收录 %d"},
		{"joinedFiles", "连续分卷已合并 %d"},
	} {
		if n := source.UncollectedReasons[item.key]; n > 0 {
			reasons = append(reasons, fmt.Sprintf(tr(item.label), n))
		}
	}
	return strings.Join(reasons, "  ·  ")
}

func (m *model) sourceRow(source *adminAgent, busy bool) {
	s := &m.adminState.sources
	id := source.Agent
	h, ok := s.health[id]
	var last adminSyncRow
	for _, item := range s.last.Results {
		if item.Agent == id {
			last = item
			break
		}
	}
	if !ok && (last.ScannedFiles > 0 || len(last.Errors) > 0) {
		h.SkippedUnchanged = last.SkippedUnchanged
		h.FailedFiles = len(last.Errors)
		if h.FailedFiles == 0 {
			h.LastSuccessAt = s.last.FinishedAt
		}
	}
	label := source.Name
	if label == "" {
		label = m.platformName(id)
	}
	warning := h.SuspectedGaps+h.FailedFiles > 0
	ui.Column().FillWidth().PadX(8).Children(func() {
		ui.Row().FillWidth().Height(38).Gap(8).Items(ui.Center).Children(func() {
			expanded := s.expanded == id
			trigger := hit(ui.Row().Width(0).Grow(1).Height(30).PadX(4).Items(ui.Center).Gap(7), label, expanded)
			trigger.Tooltip(tr("查看来源目录和最近检查")).Children(func() {
				arrow := "chevron.right"
				if expanded {
					arrow = "chevron.down"
				}
				m.icon("tool:"+arrow, 10)
				m.icon(id, 18)
				ui.Text(label).Width(0).Grow(1).FontSize(13).Ellipsis().EllipsisTooltip(true)
			})
			if trigger.Clicked() {
				if expanded {
					s.expanded = ""
				} else {
					s.expanded = id
				}
			}
			state := tr("未检测到")
			if source.Exists {
				state = fmt.Sprintf(tr("%d 个"), source.DetectedFiles)
				if source.DetectedFiles == 0 && id == "trae_cn" && s.traeOn && s.traeProblem == "" {
					state = tr("待写入")
				} else if source.DetectedFiles == 0 && (id == "trae_cn" || id == "pi" || id == "omp") {
					state = tr("已检测")
				}
			}
			identified := "—"
			if source.ScanCheckedAt != "" {
				identified = strconv.Itoa(source.RecognizedSessions)
			}
			ui.Text(state).Width(74).FontSize(12).Muted()
			ui.Text(identified).Width(65).FontSize(12)
			ui.Textf("%d", source.SyncedConversations).Width(56).FontSize(12)
			if ui.PageBounds().Width-m.sidebarWidth() >= 860 {
				ui.Textf("%d", h.SkippedUnchanged).Width(78).FontSize(12).Muted()
			}
			ui.Text(adminDate(h.LastSuccessAt)).Width(108).FontSize(12).Muted()
			action := tr("同步")
			if warning {
				action = tr("重试")
			}
			if ui.Button(action).Small().Height(28).Width(54).PadX(6).Ghost().Color(ui.PageTheme().Info).Disabled(busy).Tooltip(tr("单独同步此来源")).Clicked() {
				m.syncAdminSource(id, false)
			}
			ui.Row().Width(46).Items(ui.Center).Justify(ui.Center).Children(func() {
				if ui.Switch(&source.Enabled, "").HitExact().Label(tr("同步 ") + label).Disabled(busy).Changed() {
					m.adminPatch("enabledAgents", map[string]bool{id: source.Enabled}, tr("来源设置已保存"))
				}
			})
		})
		if warning {
			ui.Row().PadLeft(22).PadBottom(5).Children(func() {
				ui.Textf(tr("疑似缺口 %d · 异常文件 %d"), h.SuspectedGaps, h.FailedFiles).FontSize(12).Bold()
			})
		}
		if s.expanded != id {
			return
		}
		ui.Column().FillWidth().PadBottom(8).Children(func() {
			ui.Column().FillWidth().Background(ui.PageTheme().Muted).Radius(7).Pad(12).Gap(6).Children(func() {
				adminLine(func() {
					adminCaption(tr(sourceNotes[id]), source.RootPath)
					if ui.Button(tr("复制路径")).Small().Height(28).Ghost().Clicked() {
						m.adminCopy(source.RootPath)
					}
				})
				for _, path := range source.RootPaths {
					if path == source.RootPath {
						continue
					}
					ui.Key("root:" + path)
					adminLine(func() {
						ui.Text(path).Width(0).Grow(1).FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
						if ui.Button(tr("复制路径")).Small().Height(28).Ghost().Clicked() {
							m.adminCopy(path)
						}
					})
				}
				if id == "claude_code" || id == "antigravity" || id == "codex" {
					adminGroup(tr("额外来源目录"), func() {
						if id == "antigravity" || id == "codex" {
							adminHint(tr("使用Orca时可选择其数据目录。只同步当前来源的对话，不切换账号，也不向Orca写入。"))
						}
						for _, path := range m.adminState.config.ExtraSourceDirs[id] {
							ui.Key(path)
							adminLine(func() {
								ui.Text(path).Width(0).Grow(1).FontSize(12).Ellipsis().EllipsisTooltip(true)
								if ui.Button(tr("移除")).Small().Ghost().Disabled(busy).Clicked() {
									next := slices.Clone(m.adminState.config.ExtraSourceDirs[id])
									next = slices.DeleteFunc(next, func(item string) bool { return item == path })
									if next == nil {
										next = []string{}
									}
									m.setSourceFolders(id, next)
								}
							})
						}
						if ui.Button(tr("添加目录…")).Small().Outline().Disabled(busy).Clicked() {
							m.pickFolder(tr("选择额外来源目录"), func(path string) {
								next := append(slices.Clone(m.adminState.config.ExtraSourceDirs[id]), filepath.Clean(path))
								m.setSourceFolders(id, next)
							})
						}
					})
				}
				if ui.PageBounds().Width-m.sidebarWidth() < 860 {
					adminLine(func() {
						ui.Text(tr("本轮未变化")).FontSize(12).Muted()
						ui.Text(strconv.Itoa(h.SkippedUnchanged)).FontSize(12)
					})
				}
				if id == "trae_cn" {
					m.traeControls(busy)
				}
				if source.ScanCheckedAt == "" {
					adminHint(tr("尚无识别结果，请先同步此来源。"))
				} else {
					adminHint(fmt.Sprintf(tr("上次检查 %s · 识别出 %d 条对话，其中 %d 条已收录。"), adminDate(source.ScanCheckedAt), source.RecognizedSessions, source.MatchedSessions))
					if details := source.scanDetails(); details != "" {
						adminHint(tr("未收录或合并的原因") + "  ·  " + details)
					}
				}
				adminHint(tr("不能确认来源归档状态的对话列入「状态未知」。"))
				adminLine(func() {
					ui.Column().Width(0).Grow(1).Children(func() {
						adminHint(tr("只重读此来源，不改原文件。仍在来源中的对话即使在MemoDock中删除过，也可能重新收录。"))
					})
					if ui.Button(tr("重扫此来源")).Small().Outline().Disabled(busy).Clicked() {
						m.syncAdminSource(id, true)
					}
				})
				if h.SuspectedGaps > 0 {
					adminHint(tr("文件可能还在写入，或记录的序号不连续。已保留原归档，可在写入结束后重试。"))
				}
				if len(last.Errors) > 0 {
					const hardLink = "数据库有多个硬链接，无法确认最新记录。请改用客户端写入的原路径或独立副本。"
					if useEnglish.Load() && strings.HasSuffix(last.Errors[0], hardLink) {
						adminHint(tr(hardLink))
					} else if useEnglish.Load() {
						adminHint(tr("有记录未能完整读取，请核对来源文件或稍后重新扫描。"))
					} else {
						adminHint(last.Errors[0])
					}
				}
			})
		})
	})
}
