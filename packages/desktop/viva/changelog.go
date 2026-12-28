package main

import (
	"fmt"
	"memodock/desktop/backend"
	"memodock/desktop/internal/bundle"
	"memodock/desktop/internal/update"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

type changeItem struct {
	category, label, detail string
	issue, url              string
}

type releaseNote struct {
	version, title string
	items          []changeItem
}

type releaseHistory struct {
	lastVersion string
	entries     []releaseNote
	selected    int
	open, fresh bool
}

// 只允许打开本仓库中编号与显示文字一致的Issue，其他链接不参与跳转。
var releaseIssueLink = regexp.MustCompile(`^\[#([1-9][0-9]{0,9})\]\((https://github\.com/Evvvvvvvan/MemoDock/issues/([1-9][0-9]{0,9}))\) `)

// 发布页和随包日志共用同一节格式。只取本语言的标题和要点，按纯文本展示，忽略下载链接和其他标记。
func parseNotes(markdown string, english bool) []releaseNote {
	heading := "\n### 中文 · "
	if english {
		heading = "\n### English · "
	}
	var entries []releaseNote
	text := strings.ReplaceAll(markdown, "\r\n", "\n")
	for section := range strings.SplitSeq("\n"+text, "\n## MemoDock ") {
		version, _, _ := strings.Cut(section, "\n")
		_, body, found := strings.Cut(section, heading)
		if !found || !update.Newer(version, "0.0.0") {
			continue
		}
		body, _, _ = strings.Cut(body, "\n### ")
		title, lines, _ := strings.Cut(body, "\n")
		entry := releaseNote{version: version, title: strings.TrimSpace(title)}
		var category string
		for line := range strings.Lines(lines) {
			line = strings.TrimSpace(line)
			if heading, ok := strings.CutPrefix(line, "#### "); ok {
				category = strings.TrimLeft(heading, "✨🎨🐛 ")
				continue
			}
			item, ok := strings.CutPrefix(line, "- **")
			if !ok {
				continue
			}
			label, detail, ok := strings.Cut(item, "** ")
			if ok && label != "" && detail != "" {
				part := changeItem{category: category, label: label}
				if link := releaseIssueLink.FindStringSubmatch(detail); link != nil && link[1] == link[3] {
					part.issue, part.url = "#"+link[1], link[2]
					detail = detail[len(link[0]):]
				}
				part.detail = strings.ReplaceAll(detail, "**", "")
				entry.items = append(entry.items, part)
				category = ""
			}
		}
		if entry.title != "" && len(entry.items) > 0 {
			entries = append(entries, entry)
		}
	}
	return entries
}

// 升级助手在新程序稳定运行后移除就绪文件。确认前不能弹窗或保存版本号，否则回退后重试会漏掉提示。
func (m *model) awaitUpgrade(ready string, location *backend.DataLocation) {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	timeout := time.NewTimer(time.Minute)
	defer timeout.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-timeout.C:
			return
		case <-tick.C:
			if _, err := os.Stat(ready); os.IsNotExist(err) {
				m.post(func() {
					m.location = location
					m.backend("resumeDevices", nil, nil, nil)
					m.recordRelease(true)
				})
				return
			} else if err != nil {
				m.post(func() { m.fail(err) })
				return
			}
		}
	}
}

func (m *model) recordRelease(upgraded bool) {
	h := &m.changelog
	current := m.service.Version
	if !update.Newer(current, "0.0.0") || h.lastVersion != "" && !update.Newer(current, h.lastVersion) {
		return
	}
	// 早期版本只保存窗口布局。保留布局的手动升级也展示一次，全新安装只记下起始版本。
	h.lastVersion = current
	if upgraded || m.layout.restored {
		m.openChangelog(true)
	}
}

func (m *model) openChangelog(fresh bool) {
	h := &m.changelog
	if len(h.entries) == 0 {
		data, err := bundle.ReadFile(filepath.Join(m.assets, "CHANGELOG.md"))
		if err == nil {
			h.entries = parseNotes(string(data), useEnglish.Load())
		}
	}
	h.open, h.fresh, h.selected = true, fresh, 0
}

func (note releaseNote) body(m *model) {
	ui.Wrap(note.title).FillWidth().FontSize(17).LineHeight(24).Bold()
	for _, item := range note.items {
		if item.category != "" {
			ui.Wrap(item.category).FillWidth().FontSize(15).LineHeight(22).Bold()
		}
		ui.Key(item.label)
		ui.Column().FillWidth().Gap(4).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
				ui.Wrap(item.label).Width(0).Grow(1).Bold().FontSize(13).LineHeight(19)
				if item.issue != "" && ui.Button(item.issue).Small().Outline().Tooltip(item.url).Clicked() {
					m.openAfterLayout(item.url, true, tr("无法打开来源链接"))
				}
			})
			ui.Wrap(item.detail).FillWidth().FontSize(13).LineHeight(20)
		})
	}
}

func (m *model) releaseDialog() {
	h := &m.changelog
	if !h.open {
		return
	}
	title, done := tr("更新日志"), tr("完成")
	if h.fresh && h.selected == 0 {
		title, done = fmt.Sprintf(tr("本次更新 · %s"), m.service.Version), tr("知道了")
	}
	ui.Modal(&h.open, title, ui.ModalSpec{Width: 842, Height: min(644, ui.PageBounds().Height-48)}, func() {
		if len(h.entries) == 0 {
			adminHint(tr("无法读取本机更新日志。"))
			return
		}
		ui.Row().Fill().Gap(16).Children(func() {
			ui.Scroll().Width(210).FillHeight().Scrollbars().PadRight(8).Gap(4).Children(func() {
				for i, entry := range h.entries {
					ui.Key(entry.version)
					row := hit(ui.Column().FillWidth().Gap(3).PadX(10).PadY(8), entry.version, h.selected == i)
					row.Children(func() {
						ui.Text(entry.version).FontSize(13).Bold()
						ui.Wrap(entry.title).FillWidth().FontSize(12).LineHeight(16).MaxLines(2).EllipsisTooltip(true).Muted()
					})
					if row.Clicked() {
						h.selected = i
					}
				}
			})
			rule()
			entry := h.entries[h.selected]
			ui.Key(entry.version)
			ui.Scroll().Width(0).Grow(1).FillHeight().Scrollbars().PadRight(12).Gap(12).Children(func() {
				ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
					ui.Text("MemoDock " + entry.version).Muted().FontSize(13)
					if entry.version == m.service.Version {
						adminStatus(tr("已安装"), true)
					}
				})
				entry.body(m)
			})
		})
	}, func() {
		if ui.Button(done).Primary().Clicked() {
			h.open = false
		}
	})
}
