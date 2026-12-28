package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"

	"github.com/vivaui/viva/ui"
)

type groupInfo struct {
	Role, ID, Name, Endpoint, Listen, Invite, Expires, Problem string
	StorageBytes, StorageLimit                                 int64
	Revoked                                                    bool
	SyncEnabled, SyncRunning, OtherSync                        bool
	SyncLast, SyncProblem                                      string
	Auto, Internet, PublicRoute, ViaCloud, NeedsCloud          bool
	CloudKind, CloudIssue, Connection                          string
	Routes                                                     int
	devicelink.Roster
}

type deviceGroup struct {
	groupInfo
	tab, setup, name, listen, endpoint, delivery string
	selected                                     map[string]bool
	hostStorage, advanced                        bool
	poll                                         func()
	capacity                                     int64
	standby                                      deviceVault
	showCloud, allowInternet                     bool
}

func (m *model) revokeGroupInvite(invite string) {
	if invite == "" {
		return
	}
	m.backend("device", []any{map[string]string{"type": "uninvite", "invite": invite}}, nil, func(_ json.RawMessage, err error) {
		if err != nil {
			m.notice(tr("无法确认邀请已撤销，请在中心检查设备列表"))
		}
	})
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
	if id == "automatic" && (action == "host" || action == "invite" || action == "join") {
		args["automatic"] = true
	}
	switch action {
	case "internet":
		args["enabled"] = id == "on"
	case "standby":
		args["cloudKind"] = ""
		args["invite"] = g.Invite
	case "host":
		if args["automatic"] == true {
			args["internet"] = g.allowInternet
			break
		}
		args["name"], args["listen"], args["endpoint"] = strings.TrimSpace(g.name), strings.TrimSpace(g.listen), strings.TrimSpace(g.endpoint)
		fallthrough
	case "storage":
		args["storageEnabled"] = action == "host" && g.hostStorage || action == "storage" && id != ""
		args["storageLimit"] = g.capacity
	case "uninvite":
		args["invite"] = g.Invite
	case "join":
		if g.setup == "我有邀请" {
			args["autoName"] = true
		}
		args["name"], args["invite"] = strings.TrimSpace(g.name), strings.TrimSpace(d.code)
	case "discard", "revoke":
		args["id"] = id
	}
	if id == "cloud" && (action == "standby" || action == "join") {
		args["cloudKind"], args["path"] = g.standby.kind, g.standby.path
		args["user"], args["password"] = g.standby.user, g.standby.password
		args["automatic"] = true
	}
	var info groupInfo
	m.deviceSettings(args, &info, func() {
		if info.NeedsCloud {
			g.showCloud = true
			m.setDeviceError(tr("暂时无法直连。可在两台电脑上选择同一网盘目录，用这份邀请继续。"))
			return
		}
		if g.ID != info.ID {
			g.tab, g.setup, g.advanced = "管理设备", "", false
			d.resetSelection()
			g.hostStorage, g.capacity = false, devicelink.DefaultVaultLimit
			g.allowInternet = false
		}
		if info.StorageLimit > 0 && (action != "group" || g.ID != info.ID || g.capacity == 0 || g.capacity == g.StorageLimit) {
			g.capacity = info.StorageLimit
		} else if g.capacity == 0 {
			g.capacity = devicelink.DefaultVaultLimit
		}
		if info.Expires != "" && info.Expires == g.Expires && info.ID == g.ID && info.Invite == "" {
			info.Invite = g.Invite
		}
		if g.Invite != info.Invite || action == "join" {
			m.clearDeviceSecrets(d)
		}
		g.groupInfo = info
		if action == "standby" || action == "join" {
			g.showCloud = false
			g.standby = deviceVault{}
		}
		if action == "internet" && info.Invite != "" {
			m.notice(tr("邀请已更新，请将新邀请发给另一台电脑。"))
		}
		if action == "uninvite" {
			if info.Revoked {
				m.notice(tr("设备组邀请已撤销"))
			} else {
				m.notice(tr("邀请已失效或已使用，请核对设备列表"))
			}
		}
		if d.stop != nil {
			d.stop()
			d.stop = nil
		}
		if g.poll != nil {
			g.poll()
			g.poll = nil
		}
		if g.Invite != "" {
			at, _ := time.Parse(time.RFC3339, g.Expires)
			d.stop = m.application.PostAfter(time.Until(at), func() {
				m.clearDeviceSecrets(d)
				m.wake.Invalidate()
			})
		}
		// 邀请被领取和首次同步结束时就地更新，不要求用户反复点刷新。
		if g.tab == "管理设备" && (g.Invite != "" || g.SyncRunning) {
			g.poll = m.application.PostAfter(3*time.Second, func() {
				if m.device == d && d.State == "" && g.tab == "管理设备" && d.route == "我的设备组" {
					m.groupRequest("group", "")
				}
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
		adminStatus(label, g.Problem == "")
		name := g.Name
		if !g.SyncEnabled || g.Role == "member" || g.advanced {
			name += " · " + g.Endpoint
		}
		ui.Text(name).FontSize(13).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		if ui.Button(tr("刷新")).Small().Outline().Disabled(busy).Clicked() {
			m.groupRequest("group", "")
		}
	})
	if ui.Choice(&g.tab, []string{"管理设备", "组内发送", "收件箱"}, tr).FillWidth().Height(28).Disabled(busy).DisabledOptions([]bool{false, m.pane != "device" && m.relayState.project == "", false}).Changed() {
		m.revokeGroupInvite(g.Invite)
		m.clearDeviceSecrets(d)
		d.resetSelection()
		if m.pane == "device" && g.tab == "组内发送" {
			m.loadDeviceProjects(d, d.source.Project)
		}
	}
	switch g.tab {
	case "组内发送":
		if m.pane == "device" && !m.deviceSource(d) {
			return
		}
		ui.Row().FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Wrap(tr("本次投递给勾选的设备。中心可读并在内存中暂存内容5分钟，离线设备须在到期前连接。")).Width(0).Grow(1).FontSize(12).LineHeight(18).Muted()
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
		if g.SyncEnabled {
			m.groupSyncStatus(d)
			m.connectionOptions(d)
			m.groupListHeader(g)
			m.groupPeers(d, false)
			if !g.advanced || g.Role != "host" {
				return
			}
			divider()
		} else {
			relayHint(tr("中心随桌面应用启动，成员自动重连。全库同步需另行开启。"))
		}
		if g.Role == "host" {
			relayHint(fmt.Sprintf(tr("监听 %s · 邀请5分钟内有效，每份限一台设备。离开管理页将撤销未使用的邀请，请私下分享。"), g.Listen))
			if g.Invite == "" {
				if ui.Button(tr("邀请设备")).Small().Outline().Disabled(busy).Clicked() {
					m.groupRequest("invite", "")
				}
			} else if !g.SyncEnabled {
				m.groupInviteLine(d)
			}
			m.groupStorage(d)
		} else if g.Problem == "" && !g.StorageEnabled {
			relayHint(tr("中心未开启备份托管，请在中心的管理设备页开启"))
		}
		if g.SyncEnabled {
			return
		}
		m.groupPeers(d, false)
		divider()
		label := tr("退出设备组")
		message := tr("清除本机配对，已融合的内容将保留。再次加入需要新的邀请。")
		if g.Role == "host" {
			label = tr("解散设备组")
			message = tr("本机将停止监听，所有设备都需要重新配对。未领取的内容将丢失。已融合的内容和托管文件会保留，新设备组无法直接访问这些文件。")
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
				m.confirmGroup("revoke", p.ID, tr("移除设备"), label+"\n"+tr("该设备需要重新配对才能访问设备组。已接收的内容无法收回。")+safetyCloudNote(g))
			}
		})
	}
}

func (g *deviceGroup) storageCapacity(busy bool) {
	ui.Text(tr("托管上限")).FontSize(13)
	ui.Select(&g.capacity, devicelink.VaultLimits, adminBytes).Small().Width(118).Disabled(busy)
}

func (m *model) groupStorage(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	if g.StorageEnabled {
		relayHint(fmt.Sprintf(tr("加密备份已用 %s / %s。停止托管会保留文件，所有成员暂停访问。"), adminBytes(g.StorageBytes), adminBytes(g.StorageLimit)))
	} else if g.StorageLimit == 0 {
		relayHint(tr("备份托管已关闭。开启后全部成员都可上传自己的备份和下载组内密文。文件长期保存在本机，解密需要恢复码。"))
	}
	relayLine(32, func() {
		g.storageCapacity(busy)
		if !g.StorageEnabled {
			if ui.Button(tr("开启托管")).Small().Primary().Disabled(busy).Clicked() {
				m.groupRequest("storage", "enable")
			}
			if g.StorageLimit == 0 {
				return
			}
		} else if ui.Button(tr("保存上限")).Small().Outline().Disabled(busy || g.capacity == g.StorageLimit).Clicked() {
			m.groupRequest("storage", "enable")
		}
		if ui.Button(tr("停止托管")).Small().Outline().Disabled(busy).Clicked() {
			m.confirmGroup("storage", "", tr("停止托管"), tr("所有成员将无法通过中心读写备份。保留本机密文，注册和临时收发继续可用。"))
		}
	})
}

func (m *model) groupSyncStatus(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	detail := tr("保持中心电脑上的记忆坞运行。每5分钟同步一次，删除不会同步到其他电脑。")
	if g.SyncProblem != "" {
		detail = tr(g.SyncProblem)
	} else if g.SyncRunning {
		detail = tr("正在同步资料库，首次同步可能需要一些时间。")
	} else if g.SyncLast != "" {
		detail = fmt.Sprintf(tr("上次完整同步 %s"), adminDate(g.SyncLast))
	}
	ui.Row().FillWidth().Pad(14).Gap(12).Items(ui.Center).Background(ui.PageTheme().Muted).Radius(9).Children(func() {
		title := tr("已开启双向同步")
		if g.ViaCloud {
			title = tr("正在使用网盘同步")
		} else if g.Role == "member" && g.Connection != "" {
			title = tr(g.Connection)
		}
		if g.Problem != "" || g.SyncProblem != "" || !g.StorageEnabled {
			title = tr("同步需要处理")
		}
		adminCaption(title, detail)
		if ui.Button(tr("管理同步")).Small().Outline().Disabled(busy).Clicked() {
			m.openDevicePage("自动同步与备份")
		}
	})
	if g.Role == "host" {
		if g.Invite != "" {
			m.groupInviteLine(d)
		} else if g.StorageEnabled {
			adminLine(func() {
				adminCaption(tr("连接下一台电脑"), tr("每台电脑需要一份新邀请。接收方可以读取整个资料库，只邀请自己的设备。"))
				if ui.Button(tr("添加同步设备")).Primary().Small().Disabled(busy).Clicked() {
					m.groupRequest("invite", "automatic")
				}
			})
		}
	}
}

func (m *model) groupListHeader(g *deviceGroup) {
	divider()
	relayLine(28, func() {
		ui.Text(tr("组内设备")).Bold().FontSize(14).Grow(1)
		if g.Role == "host" {
			label := tr("高级设置")
			if g.advanced {
				label = tr("收起高级设置")
			}
			if ui.Button(label).Small().Ghost().Clicked() {
				g.advanced = !g.advanced
			}
		}
	})
}

func (m *model) groupInviteLine(d *devicePanel) {
	g := &d.group
	label := tr("复制邀请")
	if strings.HasPrefix(g.Invite, "MD3/") || strings.HasPrefix(g.Invite, "MD4/") {
		label = tr("复制同步邀请")
		ui.Text(tr("下一步，在另一台电脑加入")).Bold().FontSize(15)
		relayHint(tr("私下发送这份邀请，在另一台电脑打开「设备互联 → 我有邀请」，粘贴后点「加入并同步」。"))
		relayHint(tr("邀请可访问整个资料库，仅限一台电脑，5分钟内有效。离开管理页会撤销未使用的邀请。"))
	}
	relayLine(32, func() {
		m.copySecret(d, label, g.Invite)
		ui.Textf(tr("有效至 %s"), relayTime(g.Expires, "15:04:05")).FontSize(12).Muted()
		if ui.Button(tr("撤销邀请")).Small().Outline().Disabled(d.busy != "").Clicked() {
			m.groupRequest("uninvite", "")
		}
	})
}

func (m *model) quickGroupSetup(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	ui.Text(tr("在多台电脑上同步")).Bold().FontSize(19)
	relayHint(tr("先在常用电脑开启，再用邀请加入。优先直连，连不上时可用自己的网盘。"))
	ui.Column().FillWidth().Pad(18).Gap(10).Background(ui.PageTheme().Muted).Radius(10).Children(func() {
		adminLine(func() {
			adminCaption(tr("这是第一台电脑"), tr("本机保存加密备份，默认最多8 GiB。同步时请保持记忆坞运行。"))
			label := tr("一键开启同步")
			if d.busy == "host" {
				label = tr("正在开启…")
			}
			if ui.Button(label).Primary().Disabled(busy || g.OtherSync).Clicked() {
				m.groupRequest("host", "automatic")
			}
		})
		ui.Checkbox(&g.allowInternet, tr("跨网时允许临时公网访问（自动尝试端口映射）")).Disabled(busy || g.OtherSync)
		relayHint(tr("加入的电脑会双向同步全部对话、思考、附件、记忆和项目路径。删除不会同步。"))
	})
	ui.Row().FillWidth().Pad(18).Gap(12).Items(ui.Center).Border(1, ui.PageTheme().Border).Radius(10).Children(func() {
		adminCaption(tr("这台电脑要加入同步"), tr("已在另一台电脑开启？用那台电脑的同步邀请加入。"))
		if ui.Button(tr("我有邀请")).Outline().Disabled(busy).Clicked() {
			g.setup, d.code = "我有邀请", ""
			m.setDeviceError("")
		}
	})
	if g.OtherSync {
		relayHint(tr("本机已有同步设置。请先在「自动同步与备份」检查，现有设置不会被覆盖。"))
	}
	divider()
	adminLine(func() {
		adminCaption(tr("其他连接方式"), tr("手动建组、只收发指定对话，或单独使用网盘。"))
		if ui.Button(tr("高级设置")).Small().Outline().Disabled(busy).Clicked() {
			g.setup = "建立中心"
			m.setDeviceError("")
		}
		if ui.Button(tr("网盘同步")).Small().Outline().Disabled(busy).Clicked() {
			m.openDevicePage("自动同步与备份")
		}
	})
}

func (m *model) joinByInvite(d *devicePanel) {
	busy := d.busy != ""
	adminGroup(tr("在这台电脑上加入"), func() {
		relayHint(tr("在第一台电脑上点「复制同步邀请」，通过私密渠道发给自己，再粘贴到这里。"))
		previous := d.code
		m.inviteField(d, tr("设备组邀请"))
		if d.code != previous {
			d.group.showCloud, d.group.standby = false, deviceVault{}
			m.setDeviceError("")
		}
		code := strings.TrimSpace(d.code)
		switch {
		case strings.HasPrefix(code, "MD2/"):
			relayHint(tr("这是普通设备组邀请。加入后可以手动收发，不会自动同步资料库。"))
			if ui.Button(tr("仅加入设备组")).Primary().Disabled(busy).Clicked() {
				m.groupRequest("join", "")
			}
		case strings.HasPrefix(code, "MD1/"):
			relayHint(tr("这是临时传输邀请，可在局域网直连中预览内容。"))
			if ui.Button(tr("前往接收")).Primary().Disabled(busy).Clicked() {
				m.openDevicePage("局域网直连")
				d.mode, d.code = "接收", code
			}
		default:
			endpoint, private := devicelink.SyncEndpoint(code)
			if d.group.OtherSync {
				relayHint(tr("本机已有同步设置。请先在「自动同步与备份」检查，现有设置不会被覆盖。"))
			} else if code != "" && endpoint == "" {
				relayHint(tr("请复制完整的设备邀请"))
			} else {
				if endpoint != "" {
					ui.Wrap(fmt.Sprintf(tr("将连接到 %s"), endpoint)).FillWidth().Bold().FontSize(14)
					if strings.Contains(endpoint, ", ") {
						relayHint(tr("将自动尝试邀请中的多个地址，核对中心身份后才发送配对请求。"))
					}
					if !private {
						relayHint(tr("邀请使用域名或公网地址。请先与自己的中心电脑核对地址。"))
					}
				}
				relayHint(tr("仅接受自己电脑的邀请。加入后，组内同步设备可读取本机全部对话、思考、附件、记忆和项目路径。"))
			}
			if d.busy == "join" {
				relayHint(tr("正在连接，使用网盘时请保留两端的邀请页。"))
				if ui.Button(tr("取消配对")).Small().Outline().Clicked() {
					m.cancelGroupJoin()
				}
			} else if !d.group.showCloud && ui.Button(tr("加入并同步")).Primary().Disabled(busy || d.group.OtherSync || endpoint == "").Clicked() {
				m.groupRequest("join", "automatic")
			}
			if !d.group.OtherSync && endpoint != "" && d.group.showCloud && d.busy != "join" {
				m.standbyOptions(d, true)
			}
		}
	})
}

func (m *model) deviceGroupSetup(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	if g.setup == "" {
		m.quickGroupSetup(d)
		return
	}
	if ui.Button(tr("返回快速连接")).Small().Ghost().Disabled(busy).Clicked() {
		g.setup, d.code = "", ""
		g.showCloud, g.standby = false, deviceVault{}
		m.setDeviceError("")
		return
	}
	if g.setup == "我有邀请" {
		m.joinByInvite(d)
		return
	}
	relayHint(tr("选一台自己的设备作为中心，其他设备用邀请加入。中心可读取中转内容，请只加入可信的设备组。"))
	if ui.Choice(&g.setup, []string{"建立中心", "加入设备组"}, tr).FillWidth().Height(30).Disabled(busy).Changed() {
		d.code = ""
		m.setDeviceError("")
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
		ui.Checkbox(&g.hostStorage, tr("在本机托管组内加密备份")).Disabled(busy)
		if g.hostStorage {
			relayLine(30, func() { g.storageCapacity(busy) })
			relayHint(tr("全部成员都可上传自己的备份和下载组内密文。文件长期保存在本机数据目录，解密需要恢复码。"))
		}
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
