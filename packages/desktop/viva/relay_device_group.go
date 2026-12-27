package main

import (
	"fmt"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"

	"github.com/vivaui/viva/ui"
)

type groupInfo struct {
	Role, ID, Name, Endpoint, Listen, Invite, Expires, Problem string
	devicelink.Roster
}

type deviceGroup struct {
	groupInfo
	tab, setup, name, listen, endpoint, delivery string
	selected                                     map[string]bool
}

func (g *deviceGroup) recipients() []string {
	var ids []string
	for _, p := range g.Peers {
		if p.ID != g.ID && g.selected[p.ID] {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func (m *model) groupRequest(action, id string) {
	r := &m.relayState
	d := r.device
	if d == nil || d.busy != "" || d.route != "我的设备组" {
		return
	}
	g := &d.group
	args := map[string]any{"type": action}
	switch action {
	case "host":
		args["name"], args["listen"], args["endpoint"] = strings.TrimSpace(g.name), strings.TrimSpace(g.listen), strings.TrimSpace(g.endpoint)
	case "join":
		args["name"], args["invite"] = strings.TrimSpace(g.name), strings.TrimSpace(d.code)
	case "discard", "revoke":
		args["id"] = id
	}
	var info groupInfo
	m.deviceSettings(args, &info, func() {
		if g.ID != info.ID {
			g.tab, g.selected = "管理设备", map[string]bool{}
		}
		if g.Invite != info.Invite || action == "join" {
			m.clearDeviceSecrets(d)
		}
		g.groupInfo = info
		if action == "uninvite" {
			m.notice(tr("设备组邀请已撤销"))
		}
		if d.stop != nil {
			d.stop()
			d.stop = nil
		}
		if g.Invite != "" {
			at, _ := time.Parse(time.RFC3339, g.Expires)
			d.stop = m.application.PostAfter(time.Until(at), func() {
				m.clearDeviceSecrets(d)
				m.wake.Invalidate()
			})
		}
	})
}

func (m *model) confirmGroup(action, id, title, detail string) {
	d := m.relayState.device
	self := d.group.ID
	m.confirm(title, detail, func() {
		if m.relayState.device == d && d.group.ID == self && d.State == "" {
			m.groupRequest(action, id)
		}
	})
}

func (m *model) deviceGroupView(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	if g.Problem != "" {
		relayHint(tr(g.Problem))
	}
	if g.Role == "" {
		if d.busy == "group" {
			relayHint(tr("正在读取设备组…"))
			return
		}
		m.deviceGroupSetup(d)
		return
	}
	relayLine(30, func() {
		label := tr("成员")
		if g.Role == "host" {
			label = tr("中心")
		}
		adminStatus(label, true)
		ui.Text(g.Name + " · " + g.Endpoint).FontSize(13).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		if ui.Button(tr("刷新")).Small().Outline().Disabled(busy).Clicked() {
			m.groupRequest("group", "")
		}
	})
	ui.Choice(&g.tab, []string{"管理设备", "组内发送", "收件箱"}, tr).FillWidth().Height(28).Disabled(busy).DisabledOptions([]bool{false, m.relayState.project == "", false})
	switch g.tab {
	case "组内发送":
		ui.Row().FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Wrap(tr("仅发送给勾选的设备。中心可读并在内存中暂存内容5分钟，离线设备须在到期前连接。")).Width(0).Grow(1).FontSize(12).LineHeight(18).Muted()
			count := len(g.recipients())
			label := fmt.Sprintf(tr("发送到 %d 台设备"), count)
			if count == 1 {
				label = tr("发送到 1 台设备")
			}
			if ui.Button(label).Small().Primary().Disabled(busy || count == 0 || !d.memories && len(d.selected) == 0).Clicked() {
				m.deviceRequest("offer")
			}
		})
		if len(g.Peers) <= 1 {
			relayHint(tr("暂无其他成员。请先邀请设备加入，再点击刷新。"))
		}
		m.groupPeers(d, true)
		divider()
		m.deviceContents(d)
	case "收件箱":
		m.deviceTarget(d)
		if len(g.Inbox) == 0 {
			relayHint(tr("暂无待接收内容。对方发送后，请点击刷新。"))
		}
		for _, item := range g.Inbox {
			ui.Key(item.ID)
			relayLine(46, func() {
				adminCaption(item.Name+" · "+short(item.From, 8), fmt.Sprintf(tr("%s · 有效至 %s"), adminBytes(int64(item.Size)), relayTime(item.Expires, "15:04:05")))
				if ui.Button(tr("丢弃")).Small().Ghost().Disabled(busy).Clicked() {
					m.confirmGroup("discard", item.ID, tr("丢弃本次收件？"), tr("仅移除发给本机的这一份，不影响其他设备。"))
				}
				if ui.Button(tr("预览")).Small().Outline().Disabled(busy || d.target == "").Clicked() {
					g.delivery = item.ID
					m.deviceRequest("receive")
				}
			})
		}
	default:
		relayHint(tr("中心随桌面应用启动，成员自动重连。全库同步需另行开启。"))
		if g.Role == "host" {
			relayHint(fmt.Sprintf(tr("监听 %s · 邀请5分钟内有效，每份限一台设备。新邀请会替换旧邀请，请私下分享。"), g.Listen))
			relayLine(32, func() {
				if g.Invite == "" {
					if ui.Button(tr("邀请设备")).Small().Primary().Disabled(busy).Clicked() {
						m.groupRequest("invite", "")
					}
				} else {
					m.copySecret(d, tr("复制邀请"), g.Invite)
					ui.Textf(tr("有效至 %s"), relayTime(g.Expires, "15:04:05")).FontSize(12).Muted()
				}
				if ui.Button(tr("撤销邀请")).Small().Outline().Disabled(busy).Clicked() {
					m.groupRequest("uninvite", "")
				}
			})
		}
		m.groupPeers(d, false)
		divider()
		label := tr("退出设备组")
		message := tr("清除本机配对，已融合的内容将保留。再次加入需要新的邀请。")
		if g.Role == "host" {
			label = tr("解散设备组")
			message = tr("本机将停止监听，所有设备都需要重新配对。未领取的内容将丢失，已融合的内容会保留。")
		}
		if ui.Button(label).Small().Outline().Disabled(busy).Clicked() {
			m.confirmGroup("leave", "", label, message)
		}
	}
}

func (m *model) groupPeers(d *devicePanel, sending bool) {
	g := &d.group
	for _, p := range g.Peers {
		if sending && p.ID == g.ID {
			continue
		}
		ui.Key(p.ID)
		relayLine(30, func() {
			label := p.Name + " · " + short(p.ID, 8)
			if sending {
				selected := g.selected[p.ID]
				if ui.Checkbox(&selected, "").Label(label).Disabled(d.busy != "").Changed() {
					g.selected[p.ID] = selected
				}
			}
			ui.Text(label).FontSize(13).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if p.ID == g.ID {
				adminStatus(tr("本机"), true)
				return
			}
			status := tr("离线")
			if p.Online {
				status = tr("在线")
			}
			adminStatus(status, p.Online)
			if !sending && g.Role == "host" && ui.Button(tr("移除设备")).Small().Ghost().Disabled(d.busy != "").Clicked() {
				m.confirmGroup("revoke", p.ID, tr("移除设备"), label+"\n"+tr("该设备需要重新配对才能访问设备组。已接收的内容无法收回。"))
			}
		})
	}
}

func (m *model) deviceGroupSetup(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	relayHint(tr("选一台自己的设备作为中心，其他设备用邀请加入。中心可读取中转内容，请只加入可信的设备组。"))
	if ui.Choice(&g.setup, []string{"建立中心", "加入设备组"}, tr).FillWidth().Height(30).Disabled(busy).Changed() {
		d.code, m.relayState.errorText = "", ""
	}
	relayLine(34, func() {
		ui.Text(tr("本机名称")).Width(125).FontSize(13)
		ui.TextField(&g.name, tr("本机名称"), tr("为这台设备命名"), ui.MaxLength(48)).Width(0).Grow(1).Disabled(busy)
	})
	if g.setup == "建立中心" {
		relayLine(34, func() {
			ui.Text(tr("监听地址")).Width(125).FontSize(13)
			ui.TextField(&g.listen, tr("监听地址"), "0.0.0.0:43150").Width(0).Grow(1).Disabled(busy)
		})
		relayLine(34, func() {
			ui.Text(tr("连接地址")).Width(125).FontSize(13)
			ui.TextField(&g.endpoint, tr("连接地址"), "home.example.com:43150").Width(0).Grow(1).Disabled(busy)
		})
		relayHint(tr("监听地址指定本机IP和端口，0.0.0.0会监听全部IPv4网卡。连接地址填写其他设备可达的域名或IP及端口，不带协议。跨网需自行配置网络连通。"))
		relayHint(tr("建立后，中心会随桌面应用启动，直到你解散设备组。"))
		if ui.Button(tr("建立并启动中心")).Primary().Disabled(busy || strings.TrimSpace(g.name) == "" || strings.TrimSpace(g.listen) == "" || strings.TrimSpace(g.endpoint) == "").Clicked() {
			m.groupRequest("host", "")
		}
	} else {
		m.inviteField(d, tr("设备组邀请"))
		relayHint(tr("在中心的管理设备页创建邀请。加入后本机会保留配对，随桌面应用启动自动重连。"))
		if ui.Button(tr("确认加入")).Primary().Disabled(busy || strings.TrimSpace(g.name) == "" || strings.TrimSpace(d.code) == "").Clicked() {
			m.groupRequest("join", "")
		}
	}
}
