package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

const titlebarHeight = 32

func appColor(color gfx.Color) app.Color {
	return app.Color{Red: float64(color.Red), Green: float64(color.Green), Blue: float64(color.Blue), Alpha: float64(color.Alpha)}
}

func (m *model) styleWindow(config app.Config) app.Config {
	config.WindowMode = app.WindowCustomTitlebar
	config.TitlebarHeight = titlebarHeight
	config.WindowControls = m.windowControls
	config.ClearColor = appColor(m.palette.Background)
	// Viva otherwise uses its default dark clear color for the native border.
	config.WindowBorderColor = func() app.Color { return appColor(m.palette.Border) }
	return config
}

func (m *model) windowControls() app.WindowControlsStyle {
	return app.WindowControlsStyle{
		Foreground: m.palette.Foreground, Hover: m.palette.Hover, Pressed: m.palette.Selection,
		Minimize: tr("最小化窗口"), Maximize: tr("最大化窗口"), Restore: tr("还原窗口"), CloseName: tr("关闭窗口"),
	}
}

func (m *model) titlebar() {
	leading, trailing := ui.TitlebarInsets()
	ui.Row().FillWidth().Height(titlebarHeight).Shrink(0).Background(ui.PageTheme().Muted).
		PadLeft(leading + 12).PadRight(trailing + 12).Gap(8).Items(ui.Center).MovesWindow().Children(func() {
		m.icon("memodock", 16)
		ui.Text("MemoDock").FontSize(12).Muted()
		ui.Spacer()
		m.titlebarNavigation()
		m.themePicker()
	})
}

func (m *model) titlebarNavigation() {
	button := func(icon, label string, active bool) bool {
		b := ui.Button(tr(label)).Icon(m.titlebarSymbol(icon, active)).IconOnly().Ghost().Size(28, 28).Tooltip(tr(label))
		if active {
			b.Background(ui.PageTheme().Selection).Color(ui.PageTheme().Info)
		}
		return b.Clicked()
	}
	sources := m.pane == "import" || m.pane == "agents" || m.pane == "webpair"
	if button("square.and.arrow.down", "导入与同步", sources) && !sources {
		m.openView("import", "")
	}
	if button("point.3.connected.trianglepath.dotted", "设备互联", m.pane != "commands" && m.relayState.device != nil) {
		if m.relayState.device == nil {
			m.openView("device", "")
		} else if m.pane == "commands" {
			m.goBack()
		}
	}
	settings := m.pane == "settings" || m.pane == "mcp"
	if button("gearshape", "数据与设置", settings) && !settings {
		m.openView("settings", "")
	}
}

func (m *model) open() error {
	m.setTheme(m.service.Theme)
	var trayReady bool
	config := m.styleWindow(app.Config{
		Title: "MemoDock", Width: max(minWindowWidth, m.layout.width), Height: max(minWindowHeight, m.layout.height), MinWidth: minWindowWidth, MinHeight: minWindowHeight,
		OnFileDrop: func(e gfx.FileDropEvent) gfx.EventResult {
			if m.pane != "import" || m.importing || m.doc.Text != "" {
				return gfx.EventResult{}
			}
			if e.Phase == gfx.FileDropDrop && len(e.Paths) > 0 {
				m.importFile(e.Paths[0])
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		},
		Invalidator: &m.wake,
		OnCloseRequest: func(allow func()) {
			m.clearPairingCode()
			if m.relayState.device != nil {
				if m.pane == "commands" {
					m.goBack()
				}
				if m.pane == "device" {
					m.leavePane()
				} else {
					m.closeDevice()
					if m.relayState.dirty {
						m.relayEnter()
					}
				}
			}
			if runtime.GOOS == "windows" && !trayReady {
				allow()
				return
			}
			m.window.Hide()
		},
	})
	if runtime.GOOS == "windows" {
		config.Icon = m.windowIcon
		config.OnActivate = m.refreshConfig
		config.OnKey = m.windowsKey
	}
	win, err := desktop.OpenWindow(m.application, config, ui.PageConfig{View: m.page, Theme: &m.palette})
	if err != nil {
		return err
	}
	m.window = win
	m.application.OnReopen(win.Show)
	m.windowOpened()
	stop := app.WatchSystemAppearance(func() {
		m.post(func() {
			if m.service.Theme == "system" {
				m.setTheme("system")
			}
		})
	})
	go func() { <-m.ctx.Done(); stop() }()
	tray := app.StatusItemConfig{Tooltip: "MemoDock", Menu: m.menu}
	if runtime.GOOS == "windows" {
		tray.Icon = m.windowIcon.StatusIcon(36)
		tray.OnClick = func(app.StatusClick) { win.Show() }
	} else {
		icon := imageBitmap(filepath.Join(m.assets, "trayTemplate@2x.png"), 100, 36)
		tray.Icon = app.StatusIcon{Size: 36, RGBA: icon.Pix, Template: true}
	}
	_, err = m.application.AddStatusItem(tray)
	trayReady = err == nil
	if err != nil {
		if runtime.GOOS == "windows" {
			m.notice(tr("系统托盘不可用，关闭窗口将退出MemoDock"))
		} else {
			m.status = tr("菜单栏不可用，点击程序坞恢复窗口")
		}
	}
	m.refresh()
	return nil
}

func (m *model) menu() []app.MenuItem {
	auto := m.service.AutoSyncAgents
	login := loginState(-1)
	return []app.MenuItem{
		{Title: tr("打开MemoDock"), OnSelect: m.window.Show},
		{Title: tr("立即同步本地Agent"), OnSelect: func() { m.sync(); m.wake.Invalidate() }, Disabled: m.syncing},
		{Title: tr("后台自动同步本地Agent"), Checked: auto, OnSelect: func() { m.invoke(-2, "setAutoSync", !auto) }},
		{Title: tr("开机自动启动"), Checked: login["openAtLogin"], Disabled: !login["supported"], OnSelect: func() {
			if !loginState(btoi(!login["openAtLogin"]))["supported"] {
				alert(tr(loginUnavailable))
			}
			m.adminChanged("login")
		}},
		{Separator: true},
		{Title: tr("打开数据目录"), OnSelect: func() { m.openAfterLayout(m.service.DataDir, false, tr("无法打开数据目录")) }},
		{Title: tr("退出MemoDock"), OnSelect: m.application.Quit},
	}
}

func (m *model) page() {
	if runtime.GOOS == "windows" && !m.changelog.open && !m.themeOpen {
		m.windowsShortcuts()
	}
	ui.Column().Fill().Children(func() {
		m.titlebar()
		m.content()
	})
	if m.toast != "" {
		m.toastOverlay()
	}
	m.releaseDialog()
	m.rememberLayout()
}

func (m *model) content() {
	ui.Row().FillWidth().Height(0).Grow(1).Children(func() {
		if m.sidebarSplit.Pos == 0 {
			m.sidebarSplit.Pos = sidebarWidth
		}
		m.sidebar()
		if m.compact {
			rule()
		} else {
			ui.Splitter(&m.sidebarSplit).Mins(minSidebarWidth, 790).Maxs(maxSidebarWidth, 0).SplitterThickness(1).Label(tr("调整侧栏宽度"))
		}
		ui.Column().Width(0).Grow(1).FillHeight().Children(func() {
			ui.Key("page-" + m.pane)
			ui.Row().FillWidth().Grow(1).Children(func() {
				if m.attachmentPreview.ID != "" {
					m.imagePage()
					return
				}
				switch m.pane {
				case "relay":
					m.relayPage()
				case "device":
					m.devicePage()
				case "import":
					m.importPage()
				case "attachments":
					m.attachPage()
				case "commands":
					m.commandsPage()
				case "settings", "agents", "mcp", "webpair":
					m.adminPage()
				default:
					if !m.readerOnly() && !m.emptyLibrary() {
						m.list()
						ui.Splitter(&m.listSplit).Mins(minListWidth, 522).Maxs(maxListWidth, 0).SplitterThickness(1).Label(tr("调整对话列表宽度"))
					}
					m.read()
				}
			})
		})
	})
}

func (m *model) toastOverlay() {
	// 提示浮在主内容上方，避开底部操作栏，只有提示本身拦截点击。
	overlay := ui.Overlay(ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: ui.PageBounds()})
	overlay.PadLeft(m.sidebarWidth()).PadBottom(72).Items(ui.Center).Justify(ui.End).Children(func() {
		row := ui.Row().MaxWidth(460).PadSides(6, 8, 6, 14).Gap(10).Items(ui.Center)
		row.Background(ui.PageTheme().Selection).Radius(10).Shadow(ui.ShadowMD)
		row.Draw(func(c *ui.DrawContext) { c.Canvas.Block(c.Rect) })
		row.Children(func() {
			ui.Wrap(m.toast).FontSize(13).LineHeight(18).MaxLines(3).EllipsisTooltip(true)
			if ui.Button(tr("关闭")).Small().Ghost().Shrink(0).Clicked() {
				m.toast = ""
			}
		})
	})
}

func rule()    { ui.Column().Width(1).FillHeight().Background(ui.PageTheme().Border) }
func divider() { ui.Row().Height(1).FillWidth().Background(ui.PageTheme().Border) }

func hit(row ui.Box, label string, active bool) ui.Box {
	t := ui.PageTheme()
	row = row.Hit(ui.ID(), label).Radius(7).Hover(ui.Look{}.Background(t.Hover)).Pressed(ui.Look{}.Background(t.Border))
	if active {
		row = row.Background(t.Selection).Hover(ui.Look{}.Background(t.Selection))
	}
	return row
}

func (m *model) icon(key string, size float32) {
	if key == "custom" {
		key = "tray.full"
	}
	if pic := m.icons[key]; pic.Width > 0 {
		ui.Image(pic).Size(size, size)
	} else {
		ui.Text("·").Width(size)
	}
}

func (m *model) symbol(name string) gfx.Icon {
	pic := m.icons["tool:"+name]
	if pic.Width == 0 {
		return gfx.Icon{}
	}
	return gfx.Icon{ViewBox: float32(pic.Width), Bitmap: &pic}
}

func (m *model) tool(name, label string) ui.Box {
	button := ui.Button(label).Ghost().Tooltip(label)
	if icon := m.symbol(name); icon.Bitmap != nil {
		return button.Icon(icon).IconOnly().Size(28, 28)
	}
	return button.XSmall()
}

func (m *model) sourceLabel(id string) string {
	for _, p := range m.platforms {
		if p.ID == id {
			switch p.Category {
			case "agent":
				return tr("本地Agent") + " · " + p.Name
			case "web":
				return tr("网页AI") + " · " + p.Name
			}
		}
	}
	return m.platformName(id)
}

func (m *model) nav(icon, label string, count int, active bool, fn func()) {
	ui.Key(icon + "-" + label)
	row := hit(ui.Row().FillWidth().Height(31).PadX(9).Gap(9).Items(ui.Center), label, active)
	size := float32(13)
	if !m.compact && m.sidebarSplit.Pos < 230 {
		row.PadX(5).Gap(5)
		if m.sidebarSplit.Pos < 214 {
			row.PadX(3).Gap(3)
			size = 12
		}
		if count >= 1000 && m.sidebarSplit.Pos < 198 {
			size = 11.5
		}
		if count >= 10000 && m.sidebarSplit.Pos < 192 {
			row.PadX(2).Gap(2)
			size = 11
		}
	}
	if m.compact {
		if label == m.platformName(icon) {
			label = m.sourceLabel(icon)
		}
		row.Tooltip(label)
	}
	row.Children(func() {
		m.icon(icon, 17)
		if m.compact {
			return
		}
		title := ui.Text(label).FontSize(size).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		if active {
			title.Bold().Color(ui.PageTheme().Info)
		}
		if count > 0 {
			ui.Text(strconv.Itoa(count)).Shrink(0).Muted().FontSize(12)
		}
	})
	if row.Clicked() {
		fn()
	}
}

func (m *model) groupHeader(i int, title string) bool {
	if m.compact {
		divider()
		return true
	}
	ui.Row().Height(6)
	row := hit(ui.Row().FillWidth().Items(ui.Center).PadX(9).Height(26), title, false)
	row.Children(func() {
		ui.Text(title).Muted().FontSize(12).Bold()
		ui.Spacer()
		icon := "chevron.down"
		if m.folded[i] {
			icon = "chevron.right"
		}
		m.icon("tool:"+icon, 10)
	})
	if row.Clicked() {
		m.folded[i] = !m.folded[i]
	}
	return !m.folded[i]
}

func (m *model) groupMore(i int, title string, n int, selected string, children func()) {
	if n == 0 {
		return
	}
	ui.Key("more-" + strconv.Itoa(i))
	indent := float32(13)
	if m.sidebarSplit.Pos >= 230 {
		indent = 17
	}
	open := m.showEmpty[i]
	current := !open && selected != ""
	row := hit(ui.Row().FillWidth().Height(30).Items(ui.Center).PadX(indent-5).Gap(8), title+" ("+strconv.Itoa(n)+")", current)
	row.Children(func() {
		arrow := "chevron.right"
		if open {
			arrow = "chevron.down"
		}
		m.icon("tool:"+arrow, 10)
		ui.Text(title).FontSize(12).Muted().Shrink(0)
		ui.Spacer()
		if current {
			ui.Text(selected).FontSize(12).Color(ui.PageTheme().Info).Ellipsis().EllipsisTooltip(true)
		} else {
			ui.Text(strconv.Itoa(n)).FontSize(12).Muted()
		}
	})
	if row.Clicked() {
		m.showEmpty[i] = !open
	}
	// 父节点和子列表共用一处展开状态。折叠时保留筛选，子项不挪到外层。
	if m.showEmpty[i] {
		ui.Row().FillWidth().PadLeft(indent).Gap(7).Children(func() {
			rule()
			ui.Column().Grow(1).Width(0).Gap(2).Children(children)
		})
	}
}

func (m *model) sidebarWidth() float32 {
	if m.compact {
		return 58
	}
	return m.sidebarSplit.Pos
}

func (m *model) backLabel() string {
	switch {
	case m.attachmentPreview.ID != "" && m.pane == "attachments":
		return tr("返回附件")
	case m.attachmentPreview.ID != "":
		return tr("返回阅读")
	case m.pane == "commands" && m.commandFrom != "", m.pane == "relay" && m.relayState.panel != "", m.pane == "device" && m.device != nil && m.device.State != "":
		return tr("返回上一页")
	case m.pane == "device" && m.device != nil && m.device.route == "我的设备组" && m.device.group.Role == "" && m.device.group.setup != "":
		return tr("返回上一页")
	case m.back == "attachments":
		return tr("返回附件")
	case m.back == "settings":
		return tr("返回上一页")
	case m.back != "" || m.compact:
		return tr("返回上一页")
	default:
		return tr("返回对话")
	}
}

func (m *model) sidebar() {
	t := ui.PageTheme()
	width := m.sidebarWidth()
	ui.Column().Width(width).Shrink(0).FillHeight().Background(t.Muted).PadX(10).PadTop(8).Gap(2).Children(func() {
		back := m.pane != "" || m.back != "" || m.attachmentPreview.ID != ""
		if !m.compact && (m.attachmentPreview.ID != "" || m.pane == "relay" && m.relayState.panel != "") {
			back = false
		}
		ui.Row().FillWidth().Height(44).PadX(4).Gap(5).Items(ui.Center).Children(func() {
			if !m.compact {
				if back {
					if ui.Button(m.backLabel()).Icon(m.symbol("chevron.left")).Small().Ghost().PadX(4).Clicked() {
						m.goBack()
					}
				} else {
					iconSize, size := float32(34), float32(17)
					if useEnglish.Load() && width < 205 {
						iconSize, size = 29, 14
					}
					m.icon("memodock", iconSize)
					ui.Text(tr("记忆坞")).FontSize(size).Bold()
				}
				ui.Spacer()
			}
			if m.tool("sidebar.left", tr("切换侧栏")).Tooltip(tr("展开或收起侧栏")).Clicked() {
				m.compact = !m.compact
			}
		})
		if m.compact && back {
			if m.tool("chevron.left", m.backLabel()).Width(36).Clicked() {
				m.goBack()
			}
		}
		command := hit(ui.Row().FillWidth().Height(32).PadX(9).Items(ui.Center).Gap(8).Background(t.Background).Border(1, t.Border), tr("快速命令"), m.pane == "commands")
		command.Tooltip(tr("快速命令搜索 ") + commandKeys).Children(func() {
			m.icon("tool:magnifyingglass", 16)
			if !m.compact {
				ui.Text(tr("快速命令")).FontSize(12).Muted().Width(0).Grow(1).Ellipsis()
				ui.Text(commandKeys).FontSize(11).Muted()
			}
		})
		if command.Clicked() {
			m.openView("commands", "")
		}
		ui.Row().Height(4)
		browsing := m.pane == ""
		m.nav("tray.full", tr("全部对话"), m.stats.TotalConversations, browsing && m.filter == "" && m.manage.tag == "" && m.manage.sourceArchive == "" && m.manage.project == "" && !m.starred, func() { m.choose("", false) })
		m.nav("star", tr("我的收藏"), m.stats.StarredCount, browsing && m.starred, func() { m.choose("", true) })
		m.nav("paperclip", tr("附件"), m.stats.TotalAttachments, m.pane == "attachments", func() { m.openView("attachments", "") })
		m.nav("arrow.triangle.branch", tr("项目接力"), -1, m.pane == "relay" && m.relayState.device == nil, func() {
			if m.pane == "relay" && m.relayState.device != nil {
				m.goBack()
			} else {
				m.openView("relay", "")
			}
		})
		ui.Row().Height(3)
		divider()
		if !m.compact {
			m.projectTabs()
		}
		ui.Key("sidebar-" + m.projects.tab)
		ui.Scroll().Grow(1).FillWidth().Gap(2).Scrollbars().Children(func() {
			if !m.compact && m.projects.tab == "projects" {
				m.projectBranches()
				return
			}
			// 优先显示已归档或正在筛选的来源，同类零记录来源共用一个入口。
			// 每一类的空来源只在本组内展开；新资料库也能看见本机Agent与网页AI的区别。
			for i, group := range []struct{ category, title, more string }{
				{"agent", tr("本地Agent"), tr("更多Agent")},
				{"web", tr("网页AI"), tr("更多网站")},
				{"other", tr("其他"), tr("更多来源")},
			} {
				var active, idle []platform
				for _, p := range m.platforms {
					if p.Category != group.category {
						continue
					}
					if m.stats.ByPlatform[p.ID] > 0 || m.filter == p.ID && (m.compact || group.category == "other") {
						active = append(active, p)
					} else {
						idle = append(idle, p)
					}
				}
				if len(active) == 0 && (len(idle) == 0 || m.compact || group.category == "other") {
					continue
				}
				ui.Key(group.category)
				if !m.groupHeader(i, group.title) {
					continue
				}
				if len(active) == 0 {
					n := min(3, len(idle))
					active, idle = idle[:n], idle[n:]
				}
				show := func(items []platform) {
					for _, p := range items {
						m.nav(p.ID, p.Name, m.stats.ByPlatform[p.ID], browsing && m.filter == p.ID, func() { m.choose(p.ID, false) })
					}
				}
				show(active)
				if !m.compact && len(idle) > 0 {
					var selected string
					for _, p := range idle {
						if browsing && p.ID == m.filter {
							selected = p.Name
						}
					}
					m.groupMore(i, group.more, len(idle), selected, func() { show(idle) })
				}
			}
			if !m.compact && len(m.tags) > 0 && m.groupHeader(3, tr("常用标签")) {
				show := func(tags []tagSummary) {
					for _, tag := range tags {
						ui.Key(tag.Tag)
						m.nav("number", tag.Tag, tag.Count, browsing && m.manage.tag == tag.Tag, func() {
							m.leavePane()
							m.wideReading = false
							m.resetFilters()
							m.filter, m.starred, m.manage.tag = "", false, tag.Tag
							m.search(false, false)
						})
					}
				}
				n := min(8, len(m.tags))
				show(m.tags[:n])
				rest := m.tags[n:]
				selected := ""
				if browsing && slices.ContainsFunc(rest, func(tag tagSummary) bool { return tag.Tag == m.manage.tag }) {
					selected = m.manage.tag
				}
				m.groupMore(3, tr("其他标签"), len(rest), selected, func() { show(rest) })
			}
		})
	})
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for i := range s {
		n--
		if n < 0 {
			return s[:i] + "…"
		}
	}
	return s
}
func singleLine(s string) string {
	return strings.Join(strings.Fields(short(s, 128)), " ")
}

func conversationTitle(value string) string {
	if s := strings.Join(strings.Fields(value), " "); s != "" {
		return s
	}
	return tr("未命名对话")
}

func localStamp(value string, now time.Time, withTime bool) string {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return ""
	}
	at = at.In(now.Location())
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return at.Format("15:04")
	}
	yesterday := now.AddDate(0, 0, -1)
	label := at.Format("01/02")
	if at.Year() == yesterday.Year() && at.YearDay() == yesterday.YearDay() {
		label = tr("昨天")
	} else if at.Year() != now.Year() {
		label = at.Format("2006/01/02")
	}
	if withTime {
		return label + " " + at.Format("15:04")
	}
	return label
}

func (m *model) emptyLibrary() bool {
	return m.stats.TotalConversations == 0 && m.total == 0 && len(m.rows) == 0 && m.reader.ID == "" &&
		m.query == "" && m.filter == "" && m.manage.tag == "" && m.manage.timeRange == "" && m.manage.sourceArchive == "" && m.manage.project == "" && !m.starred
}

func (r summary) searchSnippet() string {
	if r.MatchedField == "attachment" {
		if name, ok := strings.CutPrefix(r.Snippet, "附件命中："); ok {
			return tr("附件命中：") + singleLine(name)
		}
	}
	return singleLine(r.Snippet)
}

func (m *model) listPreview(r summary, title string) string {
	if strings.TrimSpace(m.query) != "" && r.Snippet != "" {
		return r.searchSnippet()
	}
	preview := singleLine(r.Preview)
	// 本地工具常以首条提问作标题。同一行已经展示的内容无需再读一次。
	prefix := strings.TrimSuffix(short(title, 12), "…")
	if preview != "" && preview != title && (len([]rune(prefix)) < 6 || !strings.HasPrefix(preview, prefix)) {
		return preview
	}
	source := filepath.Base(r.WorkspaceCwd)
	if source == "." || source == "/" || source == "" {
		source = m.platformName(r.brand())
	}
	count := strconv.Itoa(r.MessageCount) + tr(" 条消息")
	if source == "" {
		return count
	}
	return source + "  ·  " + count
}

func (m *model) searchChanged(field ui.Box, query *string) bool {
	if *query != "" && field.Action(m.symbol("xmark.circle.fill"), tr("清除")).ActionClicked() {
		*query = ""
		field.RequestFocus()
		return true
	}
	return field.Changed()
}

func (m *model) list() {
	if m.listSplit.Pos == 0 {
		m.listSplit.Pos = listWidth
	}
	width := m.listSplit.Pos
	t := ui.PageTheme()
	ui.Column().Width(width).Shrink(0).FillHeight().Children(func() {
		var searchFocused bool
		ui.Row().Height(50).FillWidth().PadX(13).PadTop(6).Items(ui.Center).Children(func() {
			field := ui.TextField(&m.query, tr("搜索"), tr("搜索标题、原文或附件")).Icon(m.symbol("magnifyingglass")).Grow(1).OnKey(m.readerKey)
			field.Background(t.Muted).Border(0, t.Border).Radius(9).Shadow(gfx.ShadowNone)
			searchFocused = field.State().Focused
			if m.searchChanged(field, &m.query) {
				m.searchList(true)
			}
		})
		m.listTools()
		divider()
		now := time.Now()
		const step = 61
		v := &m.chatView
		if v.ids == nil && len(m.rows) > 0 {
			ids := make([]string, len(m.rows))
			for i, item := range m.rows {
				ids[i] = item.ID
			}
			v.replace(ids, 0)
		}
		reveal := -1
		if m.revealRow != "" {
			reveal = slices.Index(v.ids, m.revealRow)
		}
		ui.Key("conversation-list")
		area := ui.Scroll().Grow(1).FillWidth().PadX(8).PadY(6).Scrollbars()
		first, last := v.draw(area, step, reveal, func(i int) {
			if i < v.start || i >= v.start+len(m.rows) {
				ui.Row().Height(step).FillWidth().Items(ui.Center).PadX(12).Children(func() {
					ui.Text(tr("正在读取对话…")).Muted().FontSize(12)
				})
				return
			}
			r := m.rows[i-v.start]
			ui.Row().FillWidth().Height(step).Items(ui.Center).Children(func() {
				m.rowCheck(r)
				active := r.ID == m.selected
				title := conversationTitle(r.Title)
				row := hit(ui.Column().Width(0).Grow(1).PadX(10).PadY(8).Gap(2), title, active).Radius(9)
				if active && reveal == i && !m.loading {
					// 首次布局时还没有可供焦点导航使用的坐标，等列表排版后按真实行高滚动一次。
					if !searchFocused {
						row.RequestFocus()
					}
					if area.ScrollState().Viewport > 0 {
						m.revealRow = ""
					} else {
						m.wake.Invalidate()
					}
				}
				row.Children(func() {
					ui.Row().FillWidth().Height(20).Gap(7).Items(ui.Center).Children(func() {
						m.icon(r.brand(), 18)
						label := ui.Text(title).Width(0).Grow(1).FontSize(13.5).Ellipsis().EllipsisTooltip(true)
						if active {
							label.Bold().Color(t.Info)
						}
						stamp := localStamp(r.UpdatedAt, now, false)
						if stamp != "" {
							ui.Text(stamp).Shrink(0).TextEnd().Muted().FontSize(11.5)
						}
					})
					ui.Row().FillWidth().Height(21).PadLeft(25).Gap(4).Items(ui.Center).Children(func() {
						if r.SourceArchive == "archived" {
							ui.Text(tr("来源已归档")).FontSize(11).Color(t.Info).Shrink(0)
						}
						ui.Text(m.listPreview(r, title)).Width(0).Grow(1).FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
						m.rowStar(r, row.State().Hovered || row.State().FocusVisible)
					})
				})
				if row.Clicked() {
					m.openReaderRow(r.ID)
				}
			})
		})
		if !m.loading {
			loadListWindow(m, v, first, last, &m.rows, "searchConversations", strings.TrimSpace(m.query))
		}
		divider()
		ui.Row().FillWidth().Height(41).PadX(14).Items(ui.Center).Gap(4).Children(func() {
			ui.Textf(tr("共 %d 条对话"), m.total).Muted().FontSize(12)
			if v.failed {
				ui.Spacer()
				if ui.Button(tr("重试")).Small().Ghost().Clicked() {
					m.search(false, true)
				}
			}
		})
	})
}
