package main

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

type vaultStatus struct {
	Enabled, PullOnly, PushOnly, Running, Interrupt bool
	Kind, Path, User, Last, Problem, Stage, Success string
	Pushed, Pulled, Done, Total                     int
}

type deviceVault struct {
	vaultStatus
	loaded, saved                         bool
	kind, mode, path, user, password, key string
}

var vaultKinds = map[string]string{"group": "设备组中心", "folder": "同步文件夹", "webdav": "WebDAV", "url": "加密链接"}

func (m *model) vaultRequest(action string) {
	d := m.relayState.device
	if d == nil || d.busy != "" || d.route != "自动同步与备份" {
		return
	}
	v := &d.vault
	args := map[string]any{"type": action}
	if action == "vaultKey" || action == "vaultReveal" {
		var secret struct{ Key string }
		m.deviceSettings(args, &secret, func() {
			if action == "vaultReveal" {
				if d.stop != nil {
					d.stop()
				}
				m.copySensitiveText(secret.Key, &d.clear)
				d.stop = m.application.PostAfter(time.Minute, func() { m.clearSecret(&d.clear) })
				return
			}
			v.key, v.saved = secret.Key, false
		})
		return
	}
	if action == "vaultSave" {
		args["kind"], args["key"] = v.kind, strings.TrimSpace(v.key)
		args["pullOnly"], args["pushOnly"] = v.kind == "url" || v.mode == "仅拉取", v.kind != "url" && v.mode == "仅备份"
		if v.kind != "group" {
			args["path"] = v.path
		}
		if v.kind == "webdav" {
			args["user"], args["password"] = v.user, v.password
		}
	}
	var info vaultStatus
	m.deviceSettings(args, &info, func() {
		if info.Enabled || action == "vaultStop" {
			m.clearDeviceSecrets(d)
		}
		v.loaded, v.vaultStatus = true, info
		if action == "vaultStop" || v.kind == "" {
			v.kind, v.mode, v.path, v.user = "folder", "双向同步", "", ""
		}
		if info.Running {
			d.stop = m.application.PostAfter(2*time.Second, func() { m.vaultRequest("vault") })
		}
	})
}

func (m *model) deviceVaultView(d *devicePanel) {
	v := &d.vault
	busy := d.busy != ""
	if !v.loaded {
		if busy {
			relayHint(tr("正在读取同步设置…"))
		} else if ui.Button(tr("重试")).Small().Outline().Clicked() {
			m.vaultRequest("vault")
		}
		return
	}
	relayHint(tr("同步范围是整个资料库，包括思考、正文、附件、记忆和项目路径。远端保存加密内容，本机保存恢复码。启动时及每5分钟按所选方向同步，不传播删除。"))
	if !v.Running && v.Problem != "" {
		for _, part := range strings.Split(v.Problem, "\n") {
			relayHint(tr(part))
		}
		if v.Success != "" {
			relayHint(fmt.Sprintf(tr("上次完整同步 %s"), adminDate(v.Success)))
		}
		if !v.Enabled {
			return
		}
	}
	if v.Enabled {
		mode := tr("双向同步")
		if v.PullOnly {
			mode = tr("仅拉取")
		} else if v.PushOnly {
			mode = tr("仅备份")
		}
		adminGroup(tr(vaultKinds[v.Kind])+" · "+mode, func() {
			if v.Path != "" {
				ui.Wrap(v.Path).FillWidth().FontSize(13)
			}
			if v.Last != "" {
				relayHint(fmt.Sprintf(tr("上次同步 %s · 上传 %d 段对话 · 接收 %d 段对话"), adminDate(v.Last), v.Pushed, v.Pulled))
			}
			if v.Running {
				stage := tr("正在读取备份清单…")
				if v.Stage == "pull" {
					stage = tr("正在核对远端记录")
				}
				if v.Stage == "push" {
					stage = tr("正在核对本机记录")
				}
				if v.Total > 0 {
					stage += fmt.Sprintf(" · %d / %d", v.Done, v.Total)
				}
				if v.Interrupt {
					stage = tr("正在取消本轮…")
				}
				relayHint(stage)
			}
			relayLine(32, func() {
				if ui.Button(tr("立即同步")).Small().Primary().Disabled(busy || v.Running).Clicked() {
					m.vaultRequest("vaultRun")
				}
				if v.Running {
					if ui.Button(tr("取消本轮")).Small().Outline().Disabled(busy || v.Interrupt).Clicked() {
						m.vaultRequest("vaultCancel")
					}
				} else if ui.Button(tr("刷新")).Small().Outline().Disabled(busy).Clicked() {
					m.vaultRequest("vault")
				}
				ui.Spacer()
				if v.Kind == "group" && !v.PushOnly && !v.PullOnly && ui.Button(tr("复制恢复码")).Small().Outline().Disabled(busy || v.Running).Clicked() {
					m.confirm(tr("复制本机保存的恢复码？"), tr("恢复码能解密整个资料库。请另存到安全位置，不要发给他人或放进同步目录。"), func() {
						if m.device == d && v.Enabled && v.Kind == "group" && !v.Running {
							m.vaultRequest("vaultReveal")
						}
					})
				}
				if ui.Button(tr("停止同步")).Small().Outline().Disabled(busy || v.Running).Clicked() {
					message := tr("移除本机同步设置和已保存的恢复码。本机归档及远端数据将保留，请先确认已另存恢复码。")
					if v.Kind == "group" {
						message += "\n" + tr("如果本机是中心，其他设备仍可使用托管备份。如需关闭，请到「我的设备组 → 管理设备」选择「停止托管」。")
					}
					m.confirm(tr("停止本机同步？"), message, func() {
						if m.relayState.device == d && v.Enabled && !v.Running {
							m.vaultRequest("vaultStop")
						}
					})
				}
			})
		})
		if !v.PullOnly {
			relayHint(tr("点击“立即同步”可检查本机上传的备份，补传缺少的数据块。首次同步或手动检查可能需要校验全部内容，耗时和流量会增加。"))
		}
		relayHint(tr("如需更换位置或方向，请先停止同步。"))
		return
	}
	if ui.Choice(&v.kind, []string{"group", "folder", "webdav", "url"}, func(k string) string { return tr(vaultKinds[k]) }).FillWidth().Height(28).Disabled(busy).Changed() {
		v.path, v.user, v.password, v.mode, v.saved = "", "", "", "双向同步", false
	}
	switch v.kind {
	case "group":
		relayHint(tr("使用“我的设备组”中的自建中心。请先建立或加入设备组。"))
	case "folder":
		relayLine(32, func() {
			ui.Text(cmp.Or(v.path, tr("尚未选择"))).FontSize(13).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if ui.Button(tr("选择目录")).Small().Outline().Disabled(busy).Clicked() {
				m.pickFolder(tr("选择同步文件夹"), func(path string) {
					if m.relayState.device == d && d.route == "自动同步与备份" && v.kind == "folder" && !v.Enabled && path != "" {
						v.path = path
					}
				})
			}
		})
		relayHint(tr("选择网盘客户端的专用文件夹，例如OneDrive、iCloud Drive、坚果云、Dropbox或Google Drive。跨设备传输由该客户端完成。"))
	case "webdav":
		ui.TextField(&v.path, tr("WebDAV目录"), "https://example.com/dav/memodock/").FillWidth().Small().Disabled(busy)
		relayLine(30, func() {
			ui.TextField(&v.user, tr("用户名"), tr("用户名（可选）")).Width(0).Grow(1).Small().Disabled(busy)
			ui.TextField(&v.password, tr("密码"), tr("应用密码（可选）")).Secure().Width(0).Grow(1).Small().Disabled(busy)
		})
		relayHint(tr("填写已建好的专用HTTPS目录。Basic认证信息保存在本机，请使用专用应用密码。"))
	case "url":
		ui.TextField(&v.path, tr("加密链接"), "https://example.com/memodock/backup.zip").FillWidth().Small().Disabled(busy)
		relayHint(tr("仅拉取。填写直接返回加密备份ZIP或.index文件的HTTPS地址。制作备份ZIP时，打包全部.index和.mdv文件。使用.index链接时，数据块须在同一目录。"))
		relayHint(tr("不支持带凭据或查询参数的链接、跳转和普通对话导出ZIP。"))
	}
	if v.kind != "url" {
		ui.Choice(&v.mode, []string{"双向同步", "仅备份", "仅拉取"}, tr).FillWidth().Height(28).Disabled(busy)
	}
	divider()
	pullOnly := v.kind == "url" || v.mode == "仅拉取"
	if pullOnly {
		relayHint(tr("输入备份时保存的恢复码。它可解密全库，请勿泄露或存入同步目录。"))
	} else {
		relayHint(tr("首台设备生成恢复码并另存。其他设备请使用同一码。恢复码可解密全库，请勿泄露或存入同步目录。"))
	}
	relayLine(32, func() {
		if ui.TextField(&v.key, tr("恢复码"), tr("输入已有恢复码")).Secure().Width(0).Grow(1).Small().Disabled(busy).Changed() {
			v.saved = false
		}
		if !pullOnly && v.key == "" {
			if ui.Button(tr("生成恢复码")).Small().Outline().Disabled(busy).Clicked() {
				m.vaultRequest("vaultKey")
			}
		} else {
			m.copySecret(d, tr("复制恢复码"), v.key)
		}
	})
	ui.Checkbox(&v.saved, tr("我已妥善保存这份恢复码")).Disabled(busy || strings.TrimSpace(v.key) == "")
	if ui.Button(tr("保存并开始同步")).Primary().Disabled(busy || !v.saved || strings.TrimSpace(v.key) == "" || v.kind != "group" && strings.TrimSpace(v.path) == "").Clicked() {
		m.vaultRequest("vaultSave")
	}
}
