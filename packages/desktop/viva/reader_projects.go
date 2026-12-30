package main

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/vivaui/viva/ui"
)

// 空值表示查看全部项目，单点不会与原始绝对目录重名。
const noProject = "."

type conversationTree struct {
	tab, query string
	revision   int
	branches   []projectBranch
	collapsed  map[string]bool
}

type projectBranch struct {
	parent string
	items  []projectFolder
}

type projectFolder struct {
	Directory string
	Count     int
}

func projectFilterLabel(path string) string {
	if path == noProject {
		return tr("未指定项目")
	}
	return path
}

func (m *model) loadConversationProjects() {
	tree := &m.projects
	tree.revision++
	rev := tree.revision
	m.backend("conversationProjects", nil, nil, func(raw json.RawMessage, err error) {
		if rev != tree.revision {
			return
		}
		var folders []projectFolder
		if err == nil {
			err = json.Unmarshal(raw, &folders)
		}
		if err != nil {
			m.fail(err)
			return
		}
		tree.branches = nil
		indices := map[string]int{}
		for _, folder := range folders {
			// 目录可能来自另一种操作系统，显示时兼容两种分隔符，查询始终保留原值。
			dir := strings.TrimRight(folder.Directory, "/\\")
			parent := dir[:strings.LastIndexAny(dir, "/\\")+1]
			if folder.Directory == "" {
				folder.Directory = noProject
			}
			i, ok := indices[parent]
			if !ok {
				i = len(tree.branches)
				indices[parent] = i
				tree.branches = append(tree.branches, projectBranch{parent: parent})
			}
			tree.branches[i].items = append(tree.branches[i].items, folder)
		}
	})
}

func (m *model) projectTabs() {
	tree := &m.projects
	if ui.Choice(&tree.tab, []string{"", "projects"}, func(tab string) string {
		if tab == "projects" {
			return tr("按项目")
		}
		return tr("按来源")
	}).FillWidth().Height(28).FontSize(12).Changed() && tree.tab == "projects" {
		m.loadConversationProjects()
	}
	if tree.tab == "projects" {
		ui.TextField(&tree.query, tr("查找项目"), tr("查找项目")).Small().FillWidth().Icon(m.symbol("magnifyingglass"))
	}
}

func (m *model) chooseProject(dir string) {
	m.leavePane()
	m.wideReading = false
	m.manage.project = dir
	m.searchList(false)
}

func (m *model) projectBranches() {
	tree := &m.projects
	query := strings.ToLower(strings.TrimSpace(tree.query))
	m.nav("tray.full", tr("全部项目"), -1, m.pane == "" && m.manage.project == "", func() { m.chooseProject("") })
	shown := false
	for _, branch := range tree.branches {
		parent := branch.parent
		items := branch.items
		if query != "" {
			items = nil
			for _, folder := range branch.items {
				if strings.Contains(strings.ToLower(projectFilterLabel(folder.Directory)), query) {
					items = append(items, folder)
				}
			}
			if len(items) == 0 {
				continue
			}
		}
		shown = true
		ui.Key("branch:" + parent)
		if parent != "" {
			closed := tree.collapsed[parent] && query == ""
			row := hit(ui.Row().Height(28).FillWidth().Gap(4).PadX(5).Items(ui.Center), parent, false)
			row.Tooltip(parent).Children(func() {
				if closed {
					m.icon("tool:chevron.right", 10)
				} else {
					m.icon("tool:chevron.down", 10)
				}
				ui.Text(parent).Width(0).Grow(1).FontSize(12).Muted().Ellipsis()
			})
			if row.Clicked() && query == "" {
				if tree.collapsed == nil {
					tree.collapsed = map[string]bool{}
				}
				tree.collapsed[parent] = !closed
			}
			if closed {
				continue
			}
		}
		ui.Row().FillWidth().PadLeft(10).Gap(6).Children(func() {
			rule()
			ui.Column().Grow(1).Width(0).Gap(2).Children(func() {
				for _, folder := range items {
					dir := folder.Directory
					label := projectFilterLabel(dir)
					name := strings.TrimRight(strings.TrimPrefix(label, parent), "/\\")
					if name == "" {
						name = label
					}
					ui.Key(dir)
					active := m.pane == "" && m.manage.project == dir
					row := hit(ui.Row().FillWidth().Height(30).PadX(7).Gap(4).Items(ui.Center), label, active)
					row.Tooltip(label).Children(func() {
						title := ui.Text(name).Width(0).Grow(1).FontSize(13).Ellipsis()
						if active {
							title.Bold().Color(ui.PageTheme().Info)
						}
						ui.Text(strconv.Itoa(folder.Count)).Shrink(0).FontSize(12).Muted()
					})
					if row.Clicked() {
						m.chooseProject(dir)
					}
				}
			})
		})
	}
	if !shown && query != "" {
		adminHint(tr("没有匹配的项目"))
	}
}
