package main

import (
	"cmp"
	"path/filepath"

	"github.com/vivaui/viva/ui"
)

var deviceRoutes = []string{"我的设备组", "局域网直连", "自动同步与备份"}

func (m *model) openDevicePage(route string) {
	d := m.relayState.device
	if d == nil {
		d = newDevicePanel(cmp.Or(route, "我的设备组"))
		m.relayState.device = d
	} else {
		if route == "" || route == d.route {
			return
		}
		if d.State != "" || d.busy != "" {
			m.notice(tr("请先结束当前设备操作再切换。"))
			return
		}
		d.route = route
	}
	m.enterDeviceRoute(d)
}

// 结束单次传输后保留来源和接收目录，新面板不继承旧会话或迟到的状态回包。
func (m *model) finishDeviceTransfer() {
	d := m.relayState.device
	if d.busy == "accept" {
		return
	}
	m.closeDevice()
	next := newDevicePanel(d.route)
	next.mode, next.target, next.source = d.mode, d.target, d.source
	next.address, next.Addresses = d.address, d.Addresses
	next.group.ID, next.group.tab = d.group.ID, d.group.tab
	m.relayState.device = next
	m.enterDeviceRoute(next)
	m.wake.Invalidate()
}

func (d *devicePanel) resetSelection() {
	d.selected, d.group.selected = map[string]bool{}, map[string]bool{}
	d.memories, d.query, d.page = false, "", 0
}

func (m *model) enterDeviceRoute(d *devicePanel) {
	d.resetSelection()
	m.revokeGroupInvite(d.group.Invite)
	m.clearDeviceSecrets(d)
	m.setDeviceError("")
	switch d.route {
	case "我的设备组":
		m.groupRequest("group", "")
	case "自动同步与备份":
		m.vaultRequest("vault")
	}
}

func (m *model) devicePage() {
	d := m.relayState.device
	toolPane(tr("设备互联"), func() {
		if d.State != "" {
			ui.Text(tr(d.route)).Muted().FontSize(13)
			return
		}
		if ui.Choice(&d.route, deviceRoutes, tr).Width(462).Height(32).Disabled(d.busy != "").Changed() {
			m.enterDeviceRoute(d)
		}
	}, func() {
		if d.errorText != "" {
			ui.Row().FillWidth().PadX(20).PadY(7).Gap(10).Items(ui.Center).Background(ui.PageTheme().Muted).Children(func() {
				ui.Wrap(d.errorText).Grow(1).FontSize(13).MaxLines(2).EllipsisTooltip(true)
				if ui.Button(tr("关闭")).Ghost().XSmall().Clicked() {
					d.errorText = ""
				}
			})
		}
		ui.Key(d.route + d.mode + d.group.tab + d.group.setup + d.State + d.source.Project)
		ui.Scroll().FillWidth().Grow(1).PadX(20).PadY(16).Gap(12).Scrollbars().Children(m.deviceView)
	})
}

func (m *model) loadDeviceProjects(d *devicePanel, project string) {
	// 切换来源时，旧项目的勾选和收件人不能沿用到下一次发送。
	d.source = relayBoard{}
	d.resetSelection()
	var board relayBoard
	m.deviceSettings(map[string]any{"type": "projects", "project": project}, &board, func() {
		d.source = board
		if d.route == "局域网直连" && board.Project != "" && d.address == "" {
			m.deviceRequest("addresses")
		}
	})
}

func (m *model) deviceSource(d *devicePanel) bool {
	if d.busy == "projects" {
		relayHint(tr("正在读取项目…"))
		return false
	}
	if len(d.source.Projects) == 0 {
		if d.errorText == "" {
			relayHint(tr("暂无可发送的项目。请先同步本地对话，或在项目接力中关联对话。"))
		}
		relayLine(32, func() {
			if ui.Button(tr("本地同步")).Small().Outline().Clicked() {
				m.openView("agents", "")
			}
			if ui.Button(tr("项目接力")).Small().Outline().Clicked() {
				m.openView("relay", "")
			}
			if ui.Button(tr("重试")).Small().Ghost().Disabled(d.busy != "").Clicked() {
				m.loadDeviceProjects(d, "")
			}
		})
		return false
	}
	relayLine(32, func() {
		ui.Text(tr("发送项目")).FontSize(13)
		keys := make([]string, len(d.source.Projects))
		for i, p := range d.source.Projects {
			keys[i] = p.Key
		}
		if ui.Select(&d.source.Project, keys, func(s string) string {
			return filepath.Base(s) + "   " + filepath.Dir(s)
		}).Label(tr("发送项目")).Small().Width(0).Grow(1).ListMaxWidth(640).Disabled(d.busy != "").Changed() {
			m.loadDeviceProjects(d, d.source.Project)
		}
	})
	return d.source.Project != ""
}
