package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

const (
	defaultWindowWidth  = 1240
	defaultWindowHeight = 790
	minWindowWidth      = 980
	minWindowHeight     = 610
	listWidth           = 292
	minSidebarWidth     = 184
	maxSidebarWidth     = 300
	minListWidth        = 262
	maxListWidth        = 460
)

type layoutPreferences struct {
	ColorScheme  string       `json:"colorScheme,omitempty"`
	Language     string       `json:"language,omitempty"`
	LastVersion  string       `json:"lastVersion,omitempty"`
	Width        int          `json:"windowWidth"`
	Height       int          `json:"windowHeight"`
	Conversation string       `json:"conversationId,omitempty"`
	Anchor       string       `json:"readingAnchor,omitempty"`
	Start        int          `json:"readingStart,omitempty"`
	Offset       float32      `json:"readingOffset,omitempty"`
	Expanded     uint16       `json:"expanded,omitempty"`
	ChatList     listPosition `json:"chatList,omitzero"`
	FileList     listPosition `json:"fileList,omitzero"`
	AllChats     listPosition `json:"allChats,omitzero"`
	AllFiles     listPosition `json:"allFiles,omitzero"`
	ChatQuery    string       `json:"chatQuery,omitempty"`
	Platform     string       `json:"platform,omitempty"`
	Starred      bool         `json:"starred,omitempty"`
	Tag          string       `json:"tag,omitempty"`
	TimeRange    string       `json:"timeRange,omitempty"`
	ChatProject  string       `json:"chatProject,omitempty"`
	AgentArchive string       `json:"sourceArchive,omitempty"`
	FileQuery    string       `json:"fileQuery,omitempty"`
	FileKind     string       `json:"fileKind,omitempty"`
	Attachments  bool         `json:"attachments,omitempty"`
	Sidebar      float32      `json:"sidebarWidth"`
	List         float32      `json:"listWidth"`
	Compact      bool         `json:"compact"`
	Folded       [4]bool      `json:"folded"`
	ShowEmpty    [4]bool      `json:"showEmpty"`
}

type desktopLayout struct {
	path          string
	restored      bool
	width, height int
	preference    layoutPreferences
	saved         layoutPreferences
	cancel        func()
}

// 窗口偏好只属于桌面端，和采集、配对配置分开保存。
func (m *model) loadLayout(dir string) error {
	m.layout.width, m.layout.height = defaultWindowWidth, defaultWindowHeight
	path := filepath.Join(dir, "desktop-layout.json")
	p := layoutPreferences{Sidebar: sidebarWidth, List: listWidth}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &p); err != nil {
			return fmt.Errorf(tr("无法读取窗口布局，已使用默认布局并保留原文件：%w"), err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf(tr("无法读取窗口布局：%w"), err)
	}
	if p.Sidebar < minSidebarWidth || p.Sidebar > maxSidebarWidth {
		p.Sidebar = sidebarWidth
	}
	if p.List < minListWidth || p.List > maxListWidth {
		p.List = listWidth
	}
	if p.Width < minWindowWidth || p.Width > 16384 {
		p.Width = defaultWindowWidth
	}
	if p.Height < minWindowHeight || p.Height > 16384 {
		p.Height = defaultWindowHeight
	}
	m.layout = desktopLayout{path: path, preference: p, saved: p, width: p.Width, height: p.Height, restored: err == nil}
	m.language = p.Language
	m.colorScheme = ""
	if _, ok := findThemePreset(p.ColorScheme); ok {
		m.colorScheme = p.ColorScheme
	}
	m.changelog.lastVersion = p.LastVersion
	return nil
}

func (m *model) applyLayout() {
	if m.layout.path == "" {
		return
	}
	p := m.layout.preference
	m.sidebarSplit.Pos, m.listSplit.Pos = p.Sidebar, p.List
	m.compact, m.folded, m.showEmpty = p.Compact, p.Folded, p.ShowEmpty
	m.filter, m.starred, m.manage.tag, m.manage.timeRange = p.Platform, p.Starred, p.Tag, p.TimeRange
	m.manage.project = p.ChatProject
	if p.ChatProject != "" {
		m.projects.tab = "projects"
	}
	switch p.AgentArchive {
	case "archived", "active", "unknown":
		m.manage.sourceArchive = p.AgentArchive
	default:
		m.manage.sourceArchive = ""
	}
	m.query, m.attachQuery, m.attachKind = p.ChatQuery, p.FileQuery, p.FileKind
	if m.attachKind != "image" && m.attachKind != "doc" {
		m.attachKind = "all"
	}
	if p.Attachments {
		m.pane = "attachments"
	}
	if m.manage.tag != "" || m.manage.timeRange != "" || m.manage.sourceArchive != "" {
		m.manage.filterOpen = true
		m.setReaderTags(m.tags)
	}
	m.listFilters()
	m.chatView.scope, m.chatView.query, m.chatView.position = m.manage.scope, strings.TrimSpace(m.query), p.ChatList
	m.fileView.scope, m.fileView.query, m.fileView.position = m.attachKind, strings.TrimSpace(m.attachQuery), p.FileList
	if p.AllChats.ID != "" {
		m.chatView.saved = map[string]listPosition{"all": p.AllChats}
	}
	if p.AllFiles.ID != "" {
		m.fileView.saved = map[string]listPosition{"all": p.AllFiles}
	}
	if m.query != "" || m.starred || m.filter != "" || m.manage.project != "" || m.manage.tag != "" || m.manage.timeRange != "" || m.manage.sourceArchive != "" {
		m.rows, m.chatView.ids = nil, nil
	} else if m.chatView.ids != nil {
		m.chatView.replace(m.chatView.ids, m.chatView.start)
	}
	if p.Conversation != "" && p.Conversation == m.reader.ID {
		m.prepareReaderDetails()
		if p.Anchor != "" {
			p.Start = slices.IndexFunc(m.reader.Messages, func(msg message) bool { return msg.ID == p.Anchor })
		}
		if p.Start >= 0 && p.Start < len(m.reader.Messages) {
			m.restoreReadingPosition(p.Start, p.Offset)
			m.restoreReadingExpanded(p.Expanded)
		}
		// 首屏与服务就绪后的第一次刷新使用相同的列表标识，避免清空刚恢复的滚动状态。
		if p.ChatList.ID == "" {
			m.revealRow = m.reader.ID
		}
	}
}

// 窗口收窄时Viva会临时压缩分栏，只有用户实际移动分隔线才更新偏好。
func preferredWidth(split *ui.SplitterState, saved float32) float32 {
	lo, hi := split.GetLo(), split.GetHi()
	if split.Pos == 0 || hi <= lo || split.Pos == max(lo, min(saved, hi)) {
		return saved
	}
	return split.Pos
}

func (m *model) currentLayout() layoutPreferences {
	l := &m.layout
	p := layoutPreferences{
		ColorScheme: m.colorScheme,
		Width:       l.width, Height: l.height, Language: m.language,
		LastVersion: m.changelog.lastVersion,
		ChatList:    m.chatView.positionFor(m.manage.scope, strings.TrimSpace(m.query)), FileList: m.fileView.position, Attachments: m.pane == "attachments",
		ChatQuery: m.query, Platform: m.filter, Starred: m.starred, Tag: m.manage.tag, TimeRange: m.manage.timeRange,
		AgentArchive: m.manage.sourceArchive, ChatProject: m.manage.project,

		FileQuery: m.attachQuery, FileKind: m.attachKind,
		Sidebar: preferredWidth(&m.sidebarSplit, m.layout.preference.Sidebar),
		List:    preferredWidth(&m.listSplit, m.layout.preference.List),
		Compact: m.compact, Folded: m.folded, ShowEmpty: m.showEmpty,
	}
	// 退出时仍在搜索的用户，重启后清除筛选也能回到搜索前的位置。
	if m.manage.scope != "all" {
		p.AllChats = m.chatView.positionFor("all", "")
	}
	if m.attachKind != "all" || m.attachQuery != "" {
		p.AllFiles = m.fileView.positionFor("all", "")
	}
	// 过滤结果为空时仍保留最后一次阅读的会话，加载新会话时不串用旧位置。
	switch {
	case m.selected == "":
		p.Conversation, p.Anchor = l.preference.Conversation, l.preference.Anchor
		p.Start, p.Offset, p.Expanded = l.preference.Start, l.preference.Offset, l.preference.Expanded
	case m.reader.ID == m.selected:
		p.Conversation = m.selected
		p.Start, p.Offset = m.readingPosition()
		if p.Start >= 0 && p.Start < len(m.reader.Messages) {
			p.Anchor = m.reader.Messages[p.Start].ID
		}
		p.Expanded = m.readingExpanded()
	default:
		p.Conversation = m.selected
	}
	return p
}

func (m *model) rememberLayout() {
	l := &m.layout
	if l.path == "" {
		return
	}
	bounds := ui.PageBounds()
	if bounds.Width >= minWindowWidth && bounds.Height >= minWindowHeight {
		l.width, l.height = int(bounds.Width+0.5), int(bounds.Height+0.5)
	}
	p := m.currentLayout()
	if p == l.preference {
		return
	}
	l.preference = p
	if l.cancel != nil {
		l.cancel()
	}
	l.cancel = m.application.PostAfter(200*time.Millisecond, func() {
		l.cancel = nil
		if err := m.flushLayout(); err != nil {
			m.fail(err)
		}
	})
}

func (m *model) flushLayout() error {
	l := &m.layout
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	p := m.currentLayout()
	if l.path == "" || p == l.saved {
		return nil
	}
	l.preference = p
	data, err := json.Marshal(p)
	if err == nil {
		err = saveTo(l.path, bytes.NewReader(data))
	}
	if err != nil {
		return fmt.Errorf(tr("无法保存窗口布局：%w"), err)
	}
	l.saved = p
	return nil
}
