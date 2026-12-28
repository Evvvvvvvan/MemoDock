package main

import (
	"cmp"
	"encoding/json"
	"strings"

	"github.com/vivaui/viva/ui"
)

func safetyCloudNote(g *deviceGroup) string {
	if g.CloudKind == "" {
		return ""
	}
	return "\n" + tr("请同时在网盘中撤销对方的共享权限。已获得的恢复码仍可解密原有备份。")
}

func (m *model) cancelGroupJoin() {
	m.backend("device", []any{map[string]string{"type": "cancelJoin"}}, nil, func(_ json.RawMessage, err error) {
		if err != nil {
			m.notice(tr(err.Error()))
		}
	})
}

func (m *model) connectionOptions(d *devicePanel) {
	g := &d.group
	busy := d.busy != ""
	if g.Role == "host" && g.Auto && (g.Invite != "" || g.Internet || g.advanced || g.Problem != "") {
		adminLine(func() {
			if !g.Internet {
				adminCaption(tr("另一台电脑不在身边？"), tr("已有的私人组网会自动尝试。也可允许从互联网直连。"))
				if ui.Button(tr("允许跨网直连")).Small().Outline().Disabled(busy).Clicked() {
					m.confirm(tr("本次运行允许公网连接？"), tr("仅设备组会尝试监听公网地址，并向路由器申请临时端口。不会修改防火墙。旧邀请会失效，请复制新邀请。关闭后或退出应用时停止续期。"), func() {
						if m.device == d && d.group.Role == "host" && !d.group.Internet {
							m.groupRequest("internet", "on")
						}
					})
				}
			} else {
				detail := tr("未找到公网地址，可用自己的网盘继续。")
				if g.PublicRoute {
					detail = tr("已找到候选地址。对方加入时会验证是否能直连。")
				}
				adminCaption(tr("本次运行已允许跨网直连"), detail)
				if ui.Button(tr("停止公网访问")).Small().Outline().Disabled(busy).Clicked() {
					m.groupRequest("internet", "off")
				}
			}
		})
	}
	if g.CloudIssue != "" {
		relayHint(tr(g.CloudIssue))
	}
	if g.CloudKind != "" {
		adminLine(func() {
			adminCaption(tr("备用网盘已启用"), tr("直连中断时自动使用加密备份，恢复后优先直连。"))
			if ui.Button(tr("停用备用网盘")).Small().Outline().Disabled(busy || g.SyncRunning).Clicked() {
				m.confirm(tr("停用备用网盘？"), tr("保留设备配对和网盘已有文件。未使用的同步邀请将撤销。"), func() {
					if m.device == d && d.group.CloudKind != "" {
						m.groupRequest("standby", "off")
					}
				})
			}
		})
	} else if g.showCloud {
		m.standbyOptions(d, false)
	} else if g.advanced || g.Invite != "" || g.Problem != "" || g.SyncProblem != "" || g.Role == "member" {
		adminLine(func() {
			adminCaption(tr("无法直连？"), tr("两端选同一个网盘目录，可继续用原邀请。"))
			if ui.Button(tr("用我的网盘")).Small().Outline().Disabled(busy).Clicked() {
				g.showCloud = true
			}
		})
	}
}

func (m *model) standbyOptions(d *devicePanel, joining bool) {
	g := &d.group
	v := &g.standby
	busy := d.busy != ""
	if v.kind == "" {
		v.kind = "folder"
	}
	if joining {
		relayHint(tr("请先在第一台电脑点「用我的网盘」并启用，再在这里选择相同位置。"))
	}
	if ui.Choice(&v.kind, []string{"folder", "webdav"}, func(k string) string { return tr(vaultKinds[k]) }).FillWidth().Height(28).Disabled(busy).Changed() {
		v.path, v.user, v.password = "", "", ""
	}
	if v.kind == "folder" {
		relayLine(34, func() {
			ui.Text(cmp.Or(v.path, tr("尚未选择"))).FontSize(13).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if ui.Button(tr("选择目录")).Small().Outline().Disabled(busy).Clicked() {
				m.pickFolder(tr("选择同步文件夹"), func(path string) {
					if m.device == d && g.showCloud && v.kind == "folder" && path != "" {
						v.path = path
					}
				})
			}
		})
		relayHint(tr("选择网盘客户端的专用文件夹，例如OneDrive、iCloud Drive、坚果云、Dropbox或Google Drive。跨设备传输由该客户端完成。"))
	} else {
		ui.TextField(&v.path, tr("WebDAV目录"), "https://example.com/dav/memodock/").FillWidth().Small().Disabled(busy)
		relayLine(30, func() {
			ui.TextField(&v.user, tr("用户名"), tr("用户名（可选）")).Width(0).Grow(1).Small().Disabled(busy)
			ui.TextField(&v.password, tr("密码"), tr("应用密码（可选）")).Secure().Width(0).Grow(1).Small().Disabled(busy)
		})
		relayHint(tr("填写已建好的专用HTTPS目录。Basic认证信息保存在本机，请使用专用应用密码。"))
	}
	relayHint(tr("网盘用于加密配对、地址更新和直连失败时的全库同步。网盘服务商可见文件大小和更新时间。"))
	relayLine(34, func() {
		label, action := "启用备用网盘", "standby"
		if joining {
			label, action = "通过网盘加入", "join"
		}
		if ui.Button(tr(label)).Small().Primary().Disabled(busy || g.SyncRunning || strings.TrimSpace(v.path) == "").Clicked() {
			m.groupRequest(action, "cloud")
		}
		if ui.Button(tr("取消")).Small().Ghost().Disabled(busy).Clicked() {
			g.showCloud, g.standby = false, deviceVault{}
			m.setDeviceError("")
		}
	})
}
