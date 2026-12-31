package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"memodock/desktop/backend"
	"memodock/desktop/internal/bundle"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const pageSize = 32

type platform struct{ ID, Name, Category string }
type summary struct {
	ID, Title, Platform, Preview, Snippet, UpdatedAt, SyncedAt string
	URL, WorkspaceCwd, Model, CreatedAt, MatchedField          string
	SourceArchive, ExternalID, ImportOrigin                    string
	Tags                                                       []string
	Starred                                                    bool
	MessageCount, AttachmentCount                              int
}

func (s summary) brand() string {
	if s.Platform == "custom" && s.ImportOrigin == "alma" && s.ExternalID != "" && s.ExternalID != "alma:" &&
		(strings.HasPrefix(s.ExternalID, "alma:") || !strings.Contains(s.ExternalID, ":")) {
		return "alma"
	}
	return s.Platform
}

type message struct {
	ID, Role, Content, Thinking, CreatedAt string
	Seq                                    int
	Attachments                            []json.RawMessage
}
type detail struct {
	summary
	Messages []message
}
type tagSummary struct {
	Tag   string
	Count int
}
type stats struct {
	TotalConversations, StarredCount, TotalAttachments int
	ByPlatform                                         map[string]int
}

type model struct {
	colorScheme  string
	themeOpen    bool
	themePending bool
	themeNext    string
	language     string
	location     *backend.DataLocation
	moveTo       string
	readerState
	relayState
	adminState
	toolState
	pane, back, assets, toast string
	clearToast                func()
	nextID                    int64
	pending                   map[int64]callback
	configID                  int
	ctx                       context.Context
	client                    *http.Client
	service                   serviceInfo
	requests                  chan []byte
	connected                 chan struct{}

	application       *app.Application
	delivery          *app.Delivery
	window            *app.Window
	wake              app.Invalidator
	palette           ui.Theme
	icons             map[string]gfx.Bitmap
	windowIcon        app.WindowIcon
	platforms         []platform
	zoom              int
	compact           bool
	folded, showEmpty [4]bool
	tags              []tagSummary
	projects          conversationTree

	sidebarSplit, listSplit ui.SplitterState
	layout                  desktopLayout
	changelog               releaseHistory

	stats                               stats
	status, query, filter               string
	starred, syncing, loading, starring bool
	refreshPending                      bool
	rows                                []summary
	total                               int
	chatView, fileView                  listViewport
	selected                            string
	reader                              detail

	delaySearch, delayRefresh     func()
	stopRead                      context.CancelFunc
	generation, readID, refreshID int
}

func (m *model) loadAssets() error {
	if bundle.Embedded {
		m.assets = "Resources/assets"
	}
	m.platforms = nil
	for _, category := range []string{"agent", "web", "other"} {
		for _, p := range backend.Platforms() {
			if p["category"] == category {
				m.platforms = append(m.platforms, platform{ID: p["id"].(string), Name: p["name"].(string), Category: category})
			}
		}
	}
	m.icons = map[string]gfx.Bitmap{}
	// Alma 只是导入来源，不加入平台筛选和统计。
	for _, p := range append(slices.Clone(m.platforms), platform{ID: "alma", Name: "Alma"}) {
		if p.ID == "custom" {
			continue
		}
		pixels, err := bundle.ReadFile(filepath.Join(m.assets, "platforms", p.ID+".bgra"))
		if err != nil || len(pixels) != 40*40*4 {
			return fmt.Errorf(tr("无法读取平台图标 %s"), p.Name)
		}
		m.icons[p.ID] = gfx.Bitmap{ID: uint64(len(m.icons) + 1), Pix: pixels, Width: 40, Height: 40, Stride: 160}
	}
	logo := filepath.Join(m.assets, "..", logoFilename)
	if filepath.Base(m.assets) == "native-assets" {
		logo = filepath.Join(m.assets, "..", "..", "assets", "icon.png")
	}
	if err := m.loadLogo(logo); err != nil {
		return err
	}
	m.loadSymbols()
	return nil
}

func (m *model) loadSymbols() {
	for _, name := range []string{
		"number", "tray.full", "star", "paperclip", "arrow.triangle.branch", "person.crop.circle.fill",
		"externaldrive", "square.and.arrow.down", "point.3.connected.trianglepath.dotted", "gearshape", "arrow.triangle.2.circlepath",
	} {
		m.icons[name] = imageBitmap("symbol:"+name, uint64(len(m.icons)+1), 40)
	}
	for _, name := range []string{
		"externaldrive", "square.and.arrow.down", "point.3.connected.trianglepath.dotted", "gearshape",
		"sidebar.left", "chevron.left", "chevron.right", "chevron.down", "chevron.up", "command",
		"magnifyingglass", "xmark.circle.fill", "line.3.horizontal.decrease.circle", "checkmark.circle",
		"list.bullet", "doc.on.doc", "ellipsis", "star", "star.fill", "arrow.triangle.branch",
		"arrow.up.left.and.arrow.down.right", "arrow.down.right.and.arrow.up.left", "arrow.up.to.line",
	} {
		m.icons["tool:"+name] = imageBitmap("symbol:"+name, uint64(len(m.icons)+1), 40)
	}
}

func (m *model) sync() {
	if !m.syncing {
		m.syncing = true
		m.invoke(-1, "triggerSyncFromTray")
	}
}

func (m *model) refreshSoon() {
	if m.delayRefresh != nil {
		m.delayRefresh()
	}
	m.delayRefresh = m.application.PostAfter(220*time.Millisecond, m.refresh)
}

func (m *model) refreshConfig() {
	m.configID++
	rev := m.configID
	go func() {
		var cfg struct{ Config json.RawMessage }
		if m.request(m.ctx, "GET", "/api/config", &cfg) == nil {
			m.post(func() {
				if rev == m.configID {
					m.applyConfig(cfg.Config)
				}
			})
		}
	}()
}

func (m *model) refresh() {
	if m.pane == "attachments" {
		m.attachSearch(false)
	}
	m.refreshID++
	if m.projects.tab == "projects" {
		m.loadConversationProjects()
	}
	rev := m.refreshID
	var tags struct{ Tags []tagSummary }
	m.api("GET", "/api/tags", nil, &tags, func(err error) {
		if rev == m.refreshID && err == nil {
			m.tags = tags.Tags
			if m.manage.filterOpen {
				m.setReaderTags(tags.Tags)
			}
		}
	})
	go func() {
		var data struct{ Stats stats }
		err := m.request(m.ctx, "GET", "/api/stats", &data)
		m.post(func() {
			if rev != m.refreshID {
				return
			}
			if err == nil {
				m.stats = data.Stats
			} else {
				m.status = tr("统计暂不可用")
			}
		})
	}()
	// 同步可能把正在阅读的会话推到另一页，主动搜索和翻页仍以用户操作为准。
	if m.loading {
		m.refreshPending = true
		return
	}
	m.search(false, true)
}

func (m *model) applyConfig(raw []byte) {
	m.configID++
	config := m.service.preferences
	if json.Unmarshal(raw, &config) == nil {
		m.service.AutoSyncAgents = config.AutoSyncAgents
		if config.Theme != m.service.Theme {
			m.setTheme(config.Theme)
		}
	}
}

func (m *model) setTheme(value string) bool {
	var appearance app.Appearance
	switch value {
	case "system":
		appearance = app.AppearanceUnknown
	case "light":
		appearance = app.AppearanceLight
	case "dark":
		appearance = app.AppearanceDark
	default:
		return false
	}
	m.service.Theme = value
	app.SetNativeAppearance(appearance)
	if appearance == app.AppearanceUnknown {
		appearance = app.SystemAppearance()
	}
	m.palette = ui.LightTheme().WithPrimary(ui.RGB(39, 100, 220), ui.RGB(255, 255, 255))
	t := &m.palette
	t.Foreground = ui.RGB(29, 38, 55)
	t.Muted = ui.RGB(244, 246, 250)
	t.MutedForeground = ui.RGB(100, 113, 134)
	t.Hover = ui.RGB(233, 238, 246)
	t.Border = ui.RGB(226, 231, 239)
	t.Selection = ui.RGB(222, 234, 255)
	t.Info = ui.RGB(24, 87, 196)
	if appearance == app.AppearanceDark {
		m.palette = ui.DarkTheme().WithPrimary(ui.RGB(46, 103, 214), ui.RGB(255, 255, 255))
		t.Background = ui.RGB(27, 30, 37)
		t.Foreground = ui.RGB(231, 235, 242)
		t.Muted = ui.RGB(36, 41, 51)
		t.MutedForeground = ui.RGB(164, 176, 196)
		t.Hover = ui.RGB(47, 54, 66)
		t.Border = ui.RGB(55, 62, 76)
		t.Selection = ui.RGB(39, 65, 106)
		t.Info = ui.RGB(137, 188, 255)
	}
	t.Ring = t.Info
	if preset, ok := findThemePreset(m.colorScheme); ok && preset.mode == value {
		preset.apply(t)
	} else {
		m.colorScheme = ""
	}
	t.SelectionForeground = t.Foreground
	// 工具按钮与单色平台图标使用主题色，彩色标识保留原图。位图为预乘透明度的 BGRA。
	for key, icon := range m.icons {
		color := t.MutedForeground
		switch {
		case key == "pi":
			color = t.Foreground
		case key == "tool:star.fill":
			color = ui.RGB(244, 165, 29)
		case !strings.HasPrefix(key, "tool:"):
			continue
		}
		for i := 0; i < len(icon.Pix); i += 4 {
			alpha := float32(icon.Pix[i+3])
			icon.Pix[i] = byte(color.Blue * alpha)
			icon.Pix[i+1] = byte(color.Green * alpha)
			icon.Pix[i+2] = byte(color.Red * alpha)
		}
		icon.Version++
		m.icons[key] = icon
	}
	return true
}

func (m *model) choose(filter string, starred bool) {
	m.leavePane()
	m.wideReading = false
	m.resetFilters()
	m.filter, m.starred = filter, starred
	m.search(false, false)
}

// 主动浏览列表时解除跳转到证据原文的固定状态，后台刷新仍保留定位。
func (m *model) searchList(debounce bool) {
	m.back = ""
	m.search(debounce, false)
}

func (m *model) listFilters() url.Values {
	filters := url.Values{}
	query := strings.TrimSpace(m.query)
	if query != "" {
		filters.Set("q", query)
	}
	if m.filter != "" {
		filters.Set("platform", m.filter)
	}
	if m.starred {
		filters.Set("starred", "true")
	}
	m.extraFilters(filters)
	return filters
}

// 输入、换页和切换来源共用一条检索序列，慢响应不得替换新选择。
func (m *model) search(debounce, refreshing bool) {
	if m.delaySearch != nil {
		m.delaySearch()
		m.delaySearch = nil
	}
	m.generation++
	generation := m.generation
	m.loading = true
	filters := m.listFilters()
	query := filters.Get("q")
	v := &m.chatView
	scope := m.manage.scope
	params := map[string]any{}
	for key := range filters {
		params[key] = filters.Get(key)
	}
	v.params(params, scope, query)
	if refreshing && m.selected != "" {
		params["selected"] = m.selected
	}
	run := func() {
		m.backend("searchConversations", []any{params}, nil, func(raw json.RawMessage, err error) {
			if generation != m.generation {
				return
			}
			m.loading = false
			if m.refreshPending {
				m.refreshPending = false
				m.refreshSoon()
			}
			var data struct {
				IDs      []string
				Offset   int
				Items    []summary
				Selected *summary
			}
			if err == nil {
				err = json.Unmarshal(raw, &data)
			}
			if err != nil {
				v.failed = true
				m.status = tr("读取失败，请刷新重试")
				return
			}
			if v.changeScope(scope, query) {
				m.revealRow = ""
			}
			v.replace(data.IDs, data.Offset)
			// 多选覆盖整个查询结果，刷新后只保留仍在结果内的对话。
			if len(m.manage.selection) > 0 {
				kept := make(map[string]bool, len(m.manage.selection))
				for _, id := range data.IDs {
					if m.manage.selection[id] {
						kept[id] = true
					}
				}
				m.manage.selection = kept
			}
			m.rows, m.total = data.Items, len(data.IDs)
			if data.Selected != nil && data.Selected.ID == m.selected {
				m.syncReaderSummary(*data.Selected)
				return
			}
			m.syncReaderSelection(refreshing)
		})
	}
	if debounce {
		m.delaySearch = m.application.PostAfter(160*time.Millisecond, run)
	} else {
		run()
	}
}

func (m *model) syncReaderSelection(refreshing bool) {
	idx := slices.IndexFunc(m.rows, func(row summary) bool { return row.ID == m.selected })
	if idx < 0 {
		// 同步可能把正在编辑的会话挤出当前页，仍按原 ID 获取新版本。
		if m.selected != "" && (slices.Contains(m.chatView.ids, m.selected) || m.back != "" || refreshing && m.reading.draft != nil) {
			if refreshing && m.reader.ID == m.selected {
				m.selectRow(m.selected)
			}
			return
		}
		if len(m.chatView.ids) > 0 {
			m.selectRow(m.chatView.ids[m.chatView.position.Index])
		} else if len(m.rows) > 0 {
			m.selectRow(m.rows[0].ID)
		} else {
			m.selectRow("")
		}
		return
	}
	m.syncReaderSummary(m.rows[idx])
}

func (m *model) syncReaderSummary(row summary) {
	if row.UpdatedAt != m.reader.UpdatedAt || row.SyncedAt != m.reader.SyncedAt || row.MessageCount != len(m.reader.Messages) || row.AttachmentCount != m.reader.AttachmentCount {
		m.selectRow(row.ID)
	} else {
		m.reader.summary = row
	}
}

func (m *model) selectRow(id string) {
	m.selectAt(id, -1)
}

func (m *model) selectAt(id string, seq int) {
	if m.stopRead != nil {
		m.stopRead()
	}
	m.readID++
	rev := m.readID
	m.selected = id
	if m.reader.ID != id || id == "" {
		m.resetReader()
		m.reader = detail{}
	}
	if id == "" {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.stopRead = cancel
	go func() {
		var data struct{ Conversation detail }
		err := m.request(ctx, "GET", "/api/conversations/"+url.PathEscape(id), &data)
		m.post(func() { m.finishRead(rev, id, seq, data.Conversation, err) })
	}()
}

func (m *model) finishRead(rev int, id string, seq int, conversation detail, err error) {
	if rev != m.readID {
		return
	}
	if err != nil || conversation.ID != id {
		m.status = tr("读取原文失败，请重试")
		// 同一会话重读时，临时连接失败不应清除当前的手写内容。已删除的会话仍按服务响应清空。
		var response localStatusError
		if m.reader.ID == id && (!errors.As(err, &response) || response.code != http.StatusNotFound) {
			return
		}
		m.resetReader()
		m.selected = ""
		m.reader = detail{}
		return
	}
	m.reader = conversation
	if seq >= 0 {
		m.focusReader(seq)
	}
}

func (m *model) star() { m.starRow(m.reader.ID) }

func (m *model) starRow(id string) {
	if id == "" || m.starring {
		return
	}
	m.starring = true
	go func() {
		var data struct{ Starred bool }
		err := m.request(m.ctx, "POST", "/api/conversations/"+url.PathEscape(id)+"/star", &data)
		m.post(func() {
			m.starring = false
			if err != nil {
				m.status = tr("收藏操作失败，请重试")
				return
			}
			if id == m.reader.ID {
				m.reader.Starred = data.Starred
			}
			for i, r := range m.rows {
				if r.ID == id {
					m.rows[i].Starred = data.Starred
				}
			}
			m.refreshSoon()
		})
	}()
}
