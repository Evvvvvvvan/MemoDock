package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type deviceTransfer struct {
	State, Session, Invite, Expires, Problem               string
	Addresses, Titles                                      []string
	Chats, Messages, Memories                              int
	Added, Extended, Duplicates, Forks, Pending, Remaining int
}

type devicePanel struct {
	deviceTransfer
	vault                                           deviceVault
	group                                           deviceGroup
	source                                          relayBoard
	errorText                                       string
	mode, route, target, code, address, query, busy string
	selected                                        map[string]bool
	memories                                        bool
	page                                            int
	stop                                            func()
	clear                                           func() (bool, error)
}

func newDevicePanel(route string) *devicePanel {
	d := &devicePanel{mode: "接收", route: route, selected: map[string]bool{}}
	d.group.tab, d.group.listen = "管理设备", "0.0.0.0:43150"
	return d
}

func (m *model) openDevice() {
	r := &m.relayState
	d := newDevicePanel("局域网直连")
	d.source, d.target = r.board, r.project
	r.device, r.panel, r.errorText = d, "device", ""
	if r.project != "" {
		d.mode = "发送"
		m.deviceRequest("addresses")
	}
}

func (m *model) clearDeviceSecrets(d *devicePanel) {
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
	if d.group.poll != nil {
		d.group.poll()
		d.group.poll = nil
	}
	d.code, d.Invite, d.group.Invite = "", "", ""
	d.group.showCloud, d.group.standby = false, deviceVault{}
	d.vault.key, d.vault.password, d.vault.saved = "", "", false
	m.clearSecret(&d.clear)
}

func (m *model) clearSecret(clear *func() (bool, error)) {
	if *clear != nil {
		// Viva仅清除本次复制的内容，保留后来复制的文本。
		if _, err := (*clear)(); err != nil {
			m.notice(tr("无法清除剪贴板中的敏感内容，请手动清除"))
		}
		*clear = nil
	}
}

func (m *model) cancelDevice(session string) {
	m.backend("device", []any{map[string]string{"type": "cancel", "session": session}}, nil, func(_ json.RawMessage, err error) {
		if err != nil {
			m.notice(tr(err.Error()))
		}
	})
}

func (m *model) closeDevice() {
	r := &m.relayState
	d := r.device
	if d == nil {
		return
	}
	r.device = nil
	if r.panel == "device" {
		r.panel, r.errorText = "", ""
	}
	if d.busy == "join" {
		m.cancelGroupJoin()
	}
	m.revokeGroupInvite(d.group.Invite)
	m.clearDeviceSecrets(d)
	if d.busy != "accept" && (d.State == "offering" || d.State == "preview") {
		m.cancelDevice(d.Session)
	}
}

func (m *model) setDeviceError(text string) {
	if m.pane == "device" || m.pane == "commands" && m.commandFrom == "device" {
		m.relayState.device.errorText = text
	} else {
		m.relayState.errorText = text
	}
}

func (m *model) deviceSettings(args map[string]any, result any, apply func()) {
	r := &m.relayState
	d := r.device
	d.busy = args["type"].(string)
	m.setDeviceError("")
	m.backend("device", []any{args}, nil, func(raw json.RawMessage, err error) {
		if err == nil {
			err = json.Unmarshal(raw, result)
		}
		if r.device != d {
			if info, ok := result.(*groupInfo); ok && err == nil {
				m.revokeGroupInvite(info.Invite)
				if info.SyncEnabled && (d.busy == "host" || d.busy == "join") {
					m.notice(tr("双向同步已开启，可在「设备互联 → 自动同步与备份」管理"))
					if m.device != nil && m.device.route == "我的设备组" && m.device.State == "" {
						m.groupRequest("group", "")
					}
				}
			}
			if err != nil && d.busy != "group" && d.busy != "vault" && d.busy != "projects" {
				m.notice(tr(err.Error()))
			}
			return
		}
		d.busy = ""
		if err != nil {
			m.setDeviceError(tr(err.Error()))
			return
		}
		apply()
	})
}

func (m *model) deviceRequest(action string) {
	r := &m.relayState
	d := r.device
	if d == nil || d.busy != "" {
		return
	}
	args := map[string]any{"type": action, "session": d.Session}
	switch action {
	case "offer":
		var ids []string
		for _, c := range d.source.Conversations {
			if !c.Imported && d.selected[c.ID] {
				ids = append(ids, c.ID)
			}
		}
		args["address"], args["project"], args["scope"] = d.address, d.source.Project, d.source.FolderScope
		args["ids"], args["memories"] = ids, d.memories
		if d.route == "我的设备组" {
			args["address"], args["targets"] = "group", d.group.recipients()
		}
	case "receive":
		args["project"] = d.target
		if d.route == "我的设备组" {
			args["delivery"] = d.group.delivery
		} else {
			args["invite"] = strings.TrimSpace(d.code)
		}
	}
	d.busy = action
	if action != "status" {
		m.setDeviceError("")
	}
	m.backend("device", []any{args}, nil, func(raw json.RawMessage, err error) {
		var next deviceTransfer
		if err == nil {
			err = json.Unmarshal(raw, &next)
		}
		if action == "accept" && err == nil && next.State == "merged" {
			m.refreshSoon()
			m.relayChanged()
		}
		if r.device != d {
			// 用户可能在创建邀请或接收预览的过程中离开。晚到的会话也必须关闭。
			if (action == "offer" || action == "receive") && next.Session != "" {
				m.cancelDevice(next.Session)
			}
			if action == "accept" && err != nil {
				m.cancelDevice(d.Session)
				m.notice(tr(err.Error()))
			}
			return
		}
		d.busy = ""
		if err != nil {
			m.setDeviceError(tr(err.Error()))
			expires, _ := time.Parse(time.RFC3339, d.Expires)
			if !expires.IsZero() && !time.Now().Before(expires) {
				d.State, d.Titles = "expired", nil
				m.clearDeviceSecrets(d)
				return
			}
			if action != "status" {
				return
			}
			// 网络短暂中断时仍显示取消按钮，继续询问中心，直到会话到期。
		} else if action == "addresses" {
			d.Addresses, d.address = next.Addresses, ""
			if len(d.Addresses) > 0 {
				d.address = d.Addresses[0]
			}
			return
		} else if action != "status" {
			d.deviceTransfer = next
		} else {
			d.State = next.State
			m.setDeviceError("")
		}
		if d.State != "offering" || d.route == "我的设备组" && action == "offer" {
			m.clearDeviceSecrets(d)
		}
		switch d.State {
		case "offering":
			d.stop = m.application.PostAfter(2*time.Second, func() {
				m.deviceRequest("status")
			})
		case "preview":
			expires, _ := time.Parse(time.RFC3339, d.Expires)
			// 中心的领取期限从发送时起算，可能早于本机预览期限。
			for _, item := range d.group.Inbox {
				if d.route == "我的设备组" && item.ID == d.group.delivery {
					if end, err := time.Parse(time.RFC3339, item.Expires); err == nil && end.Before(expires) {
						d.Expires, expires = item.Expires, end
					}
				}
			}
			d.stop = m.application.PostAfter(time.Until(expires), func() {
				if d.State == "preview" && d.busy == "" {
					m.cancelDevice(d.Session)
					d.State, d.Titles = "expired", nil
					m.wake.Invalidate()
				}
			})
		}
	})
}

func (m *model) deviceView() {
	r := &m.relayState
	d := r.device
	switch d.State {
	case "":
		if m.pane != "device" && ui.Choice(&d.route, deviceRoutes, tr).FillWidth().Height(32).Disabled(d.busy != "").Changed() {
			m.enterDeviceRoute(d)
		}
		if d.route == "自动同步与备份" {
			m.deviceVaultView(d)
			return
		}
		if d.route == "我的设备组" {
			m.deviceGroupView(d)
			return
		}
		if m.pane == "device" {
			relayHint(tr("同一局域网内，使用一次性邀请发送或接收项目内容。"))
		}
		if ui.Choice(&d.mode, []string{"发送", "接收"}, tr).FillWidth().Height(30).DisabledOptions([]bool{m.pane != "device" && r.project == "" || d.busy != "", d.busy != ""}).Changed() {
			d.code = ""
			d.resetSelection()
			m.setDeviceError("")
			if m.pane == "device" && d.mode == "发送" {
				m.loadDeviceProjects(d, d.source.Project)
			}
		}
		if d.mode == "发送" {
			m.deviceSender(d)
		} else {
			m.deviceReceiver(d)
		}
		return
	case "offering", "preview":
		receiving := d.State == "preview"
		if receiving {
			ui.Text(tr("核对接收内容")).FontSize(16).Bold()
			ui.Wrap(d.target).FillWidth().FontSize(13)
		} else if d.route == "我的设备组" {
			ui.Text(tr("等待收件人处理")).FontSize(16).Bold()
		} else {
			ui.Text(tr("等待另一台设备接收")).FontSize(16).Bold()
		}
		ui.Textf(tr("%d 段对话 · %d 条消息 · %d 条记忆"), d.Chats, d.Messages, d.Memories).FontSize(14)
		relayHint(fmt.Sprintf(tr("有效至 %s · 离开页面即关闭"), relayTime(d.Expires, "15:04:05")))
		if receiving {
			relayHint(tr("同源对话只追加新内容，遇到分歧另存副本。记忆摘要需审核。融合后的原文可被搜索及已接入的MCP客户端读取。"))
			relayHint(tr("若本机开启双向同步或仅备份，融合的内容也会上传到所选位置，其他获授权的设备可下载。"))
			if d.route == "我的设备组" {
				relayHint(tr("放弃预览后，可在有效期内再次从收件箱打开。"))
			}
			relayLine(32, func() {
				if ui.Button(tr("确认融合")).Primary().Disabled(d.busy != "").Clicked() {
					m.deviceRequest("accept")
				}
				if ui.Button(tr("放弃预览")).Outline().Disabled(d.busy != "").Clicked() {
					m.goBack()
				}
				if d.busy != "" {
					ui.Text(tr("正在融合…")).FontSize(13).Muted()
				}
			})
		} else if d.route == "我的设备组" {
			relayHint(tr("未领取的内容可取消，已经领取的内容无法收回。"))
			if ui.Button(tr("取消发送")).Outline().Clicked() {
				m.goBack()
			}
		} else {
			relayHint(tr("通过私密渠道把邀请发给自己的另一台设备。首个持有邀请并连接的设备可直接下载，已发送的内容无法收回。"))
			relayLine(32, func() {
				m.copySecret(d, tr("复制邀请"), d.Invite)
				if ui.Button(tr("取消邀请")).Outline().Clicked() {
					m.goBack()
				}
			})
		}
		for _, title := range d.Titles {
			ui.Text(conversationTitle(title)).FillWidth().Ellipsis().EllipsisTooltip(true).FontSize(13)
		}
		return
	case "sent":
		if d.route == "我的设备组" {
			ui.Text(tr("收件人已融合或丢弃")).FontSize(16).Bold()
		} else {
			ui.Text(tr("对方已接收，邀请已失效")).FontSize(16).Bold()
		}
		relayHint(tr("是否融合由接收端确认。"))
	case "merged":
		ui.Text(tr("已融合到本机项目")).FontSize(16).Bold()
		if d.Problem != "" {
			relayHint(tr(d.Problem))
		}
		ui.Wrap(d.target).FillWidth().FontSize(13)
		relayHint(fmt.Sprintf(tr("新增 %d 段 · 追加 %d 段 · 重复 %d 项 · 分支 %d 段 · 待审核记忆 %d 条"), d.Added, d.Extended, d.Duplicates, d.Forks, d.Pending))
		if d.Remaining > 0 {
			relayHint(fmt.Sprintf(tr("还有 %d 条记忆未导入。请先处理待审核记忆，再重新接收。"), d.Remaining))
		}
		if d.Pending > 0 || d.Remaining > 0 {
			relayHint(tr("返回项目接力，选择目标项目，在“待审核”中核对记忆。"))
		}
	default:
		if d.Problem != "" {
			relayHint(tr(d.Problem))
		} else {
			relayHint(tr("传输或预览已关闭，请重新发送。"))
		}
	}
	if ui.Button(tr("完成")).Primary().Clicked() {
		m.goBack()
	}
}

func (m *model) copySecret(d *devicePanel, label, secret string) {
	if ui.Button(label).Primary().Disabled(secret == "" || d.busy != "" && d.busy != "status").Clicked() {
		m.copySensitiveText(secret, &d.clear)
	}
}

func (m *model) copySensitiveText(secret string, clear *func() (bool, error)) {
	reset, err := app.SetSensitiveClipboardText(secret)
	if err != nil {
		m.notice(tr("复制失败，请重新尝试"))
		return
	}
	*clear = reset
	m.notice(tr("已复制到剪贴板"))
}

func (m *model) deviceTarget(d *devicePanel) {
	busy := d.busy != ""
	adminGroup(tr("选择目标项目"), func() {
		relayLine(32, func() {
			ui.Text(cmp.Or(d.target, tr("尚未选择"))).Grow(1).Width(0).Ellipsis().EllipsisTooltip(true).FontSize(13)
			if ui.Button(tr("选择目录")).Small().Outline().Disabled(busy).Clicked() {
				m.pickFolder(tr("选择项目目录"), func(path string) {
					if d == m.relayState.device && d.State == "" && d.busy == "" && path != "" {
						d.target = path
					}
				})
			}
		})
		relayHint(tr("可选已有项目或新的本机目录。确认融合前，接收内容只暂存在内存中。"))
	})
}

func (m *model) inviteField(d *devicePanel, label string) {
	relayLine(32, func() {
		ui.TextField(&d.code, label, tr("粘贴另一台设备生成的邀请"), ui.MaxLength(1024)).Secure().Width(0).Grow(1).Disabled(d.busy != "")
		if ui.Button(tr("粘贴")).Small().Outline().Disabled(d.busy != "").Clicked() {
			code, err := app.ClipboardText()
			if err != nil || strings.TrimSpace(code) == "" || len(code) > 1024 {
				m.notice(tr("请复制完整的设备邀请"))
			} else {
				d.code = strings.TrimSpace(code)
			}
		}
	})
}

func (m *model) deviceReceiver(d *devicePanel) {
	busy := d.busy != ""
	m.deviceTarget(d)
	adminGroup(tr("一次性邀请"), func() {
		m.inviteField(d, tr("一次性邀请"))
		relayLine(32, func() {
			if ui.Button(tr("连接并预览")).Primary().Disabled(busy || d.target == "" || strings.TrimSpace(d.code) == "").Clicked() {
				m.deviceRequest("receive")
			}
			if d.busy == "receive" {
				ui.Text(tr("正在接收…")).Muted().FontSize(13)
			}
		})
	})
}

func (m *model) deviceSender(d *devicePanel) {
	if m.pane == "device" && !m.deviceSource(d) {
		return
	}
	busy := d.busy != ""
	relayLine(30, func() {
		ui.Text(tr("本机地址")).FontSize(13)
		ui.Select(&d.address, d.Addresses, func(s string) string { return s }).Small().Width(170).Disabled(busy || len(d.Addresses) == 0)
		if ui.Button(tr("刷新")).Small().Ghost().Disabled(busy).Clicked() {
			m.deviceRequest("addresses")
		}
		ui.Spacer()
		if ui.Button(tr("创建邀请")).Small().Primary().Disabled(busy || d.address == "" || !d.memories && len(d.selected) == 0).Clicked() {
			m.deviceRequest("offer")
		}
	})
	if d.address == "" && !busy {
		relayHint(tr("未找到可用的局域网地址，请连接网络后刷新。"))
	} else {
		relayHint(tr("两台设备请连接同一局域网。每份邀请只能接收一次，反向传输请另建邀请。"))
	}
	m.deviceContents(d)
}

func (m *model) deviceContents(d *devicePanel) {
	busy := d.busy != ""
	if d.busy == "offer" {
		relayHint(tr("正在准备邀请…"))
	}
	ui.Column().FillWidth().Gap(3).Children(func() {
		ui.Checkbox(&d.memories, tr("包含项目记忆")).Disabled(busy)
		relayHint(tr("此项会发送整个项目的有效摘要，包含已关联目录，不限于勾选的对话。"))
	})
	divider()
	relayLine(30, func() {
		ui.Textf(tr("已选 %d / 100 段对话"), len(d.selected)).Bold().FontSize(14)
		query := d.query
		ui.TextField(&d.query, tr("查找对话"), tr("按标题或来源筛选")).Small().Width(0).Grow(1).Disabled(busy)
		if d.query != query {
			d.page = 0
		}
	})
	relayHint(tr("仅发送标题、用户和助手的正文与时间。跳过附件、思考和工具记录。文字仍可能含隐私。每次最多2万条消息、32 MiB。"))
	relayHint(tr("接收端融合后，若开启双向同步或仅备份，这些内容也会随全库上传。"))
	chats := d.source.Conversations
	choices := make([]int, 0, len(chats))
	q := strings.ToLower(strings.TrimSpace(d.query))
	hidden := len(d.selected)
	for i, c := range chats {
		if !c.Imported && (q == "" || strings.Contains(strings.ToLower(m.relaySourceName(c)), q)) {
			choices = append(choices, i)
			if d.selected[c.ID] {
				hidden--
			}
		}
	}
	if hidden > 0 {
		relayLine(28, func() {
			ui.Textf(tr("另有 %d 段已选对话不在当前筛选内，仍会发送。"), hidden).FontSize(13).Bold()
			if ui.Button(tr("清除筛选")).Small().Outline().Disabled(busy).Clicked() {
				d.query, d.page = "", 0
			}
		})
	}
	if len(choices) == 0 {
		if q != "" {
			relayHint(tr("没有匹配的对话"))
		} else {
			relayHint(tr("没有可选对话。已接收的对话不能在这里手动转发。"))
		}
		return
	}
	d.page = min(d.page, (len(choices)-1)/relayPageSize)
	if len(choices) > relayPageSize {
		m.relayPager(&d.page, len(choices), false)
	}
	start := d.page * relayPageSize
	for _, i := range choices[start:min(start+relayPageSize, len(choices))] {
		c := chats[i]
		ui.Key(c.ID)
		relayLine(24, func() {
			selected := d.selected[c.ID]
			title := m.relaySourceName(c)
			if ui.Checkbox(&selected, "").Label(title).Disabled(busy || len(d.selected) == 100 && !selected).Changed() {
				if selected {
					d.selected[c.ID] = true
				} else {
					delete(d.selected, c.ID)
				}
			}
			ui.Text(title).Width(0).Grow(1).FontSize(13).Ellipsis().EllipsisTooltip(true)
		})
	}
}
