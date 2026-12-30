package main

import (
	"encoding/json"
	"fmt"
	"slices"

	"memodock/desktop/backend"

	"github.com/vivaui/viva/ui"
)

func (d *continueDraft) webTarget() bool {
	return d.target != "" && !backend.IsLocalAgent(d.target)
}

func (d *continueDraft) targetState(id string) string {
	switch {
	case id == "grok_bot" || id == "trae_cn":
		return tr("桌面草稿")
	case !backend.IsLocalAgent(id):
		return tr("网页填入")
	case id == "claude_code" && id == d.target && d.sessionPath != "":
		if d.claudeID == "" {
			return tr("仅命令行")
		}
		return tr("已加入 Code 列表")
	case id == "codex" && d.thread != "":
		return tr("会话已就绪")
	case id == d.target && d.sessionPath != "":
		return tr("已写入本机")
	case id == "workbuddy" && len(d.info.TargetRoots[id]) > 1 && !slices.Contains(d.info.TargetRoots[id], d.targetRoots[id]):
		return tr("请选择账号")
	case d.info.Issues[id] != "":
		if d.info.Issues[id] == "请先在目标工具里打开这个项目并创建一条对话，再重试。" {
			return tr("项目未就绪")
		}
		return tr("会话库未就绪")
	case id == "codex" && !d.info.Codex || id != "codex" && d.info.Targets != nil && !d.info.Targets[id]:
		return tr("未检测到应用")
	case id == "antigravity":
		return tr("实验性导入")
	default:
		return tr("直接导入")
	}
}

func (d *continueDraft) chooseTarget(id string) {
	if id == d.target || d.busy {
		return
	}
	if d.webTarget() {
		d.lastWeb = d.target
	} else if d.target != "" {
		d.lastAgent = d.target
	}
	d.target, d.problem, d.sessionPath, d.sessionReceipt, d.webStatus = id, "", "", "", ""
	d.claudeID, d.claudeStatus, d.sessionID, d.sessionTitle = "", "", "", ""
}

func (d *continueDraft) destinationGroup() string {
	if d.webTarget() {
		return "web"
	}
	return "agent"
}

func (m *model) destinationSwitch(d *continueDraft) {
	category := d.destinationGroup()
	var local, web int
	for _, p := range backend.Platforms() {
		switch p["category"] {
		case "agent":
			local++
		case "web":
			web++
		}
	}
	if ui.Choice(&category, []string{"agent", "web"}, func(id string) string {
		if id == "web" {
			return fmt.Sprintf(tr("网页AI · %d"), web)
		}
		return fmt.Sprintf(tr("本地Agent · %d"), local)
	}).Width(224).Height(29).FontSize(12).Disabled(d.busy).Changed() {
		if category == "web" {
			if d.lastWeb == "" {
				d.lastWeb = "chatgpt"
			}
			d.chooseTarget(d.lastWeb)
		} else if d.lastAgent != "" {
			d.chooseTarget(d.lastAgent)
		} else {
			d.chooseTarget(d.info.preferredTarget())
		}
	}
}

func (info transferInfo) preferredTarget() string {
	if info.Codex {
		return "codex"
	}
	for _, id := range backend.LocalAgents {
		if id != "grok_bot" && id != "codex" && info.Targets[id] {
			return id
		}
	}
	return "deepseek_harness"
}

func (m *model) transferTargets(d *continueDraft, width float32) {
	// 宽窗并排比较三种导入方式，窄窗保留完整名称和各自的状态。
	category := d.destinationGroup()
	var items []platform
	for _, p := range backend.Platforms() {
		if p["category"] == category {
			id := p["id"].(string)
			items = append(items, platform{ID: id, Name: tr(p["name"].(string))})
		}
	}
	if category == "agent" {
		slices.SortStableFunc(items, func(a, b platform) int {
			rank := func(id string) int {
				if id == "codex" && d.info.Codex {
					return 0
				}
				if id == "deepseek_harness" && d.info.Targets[id] {
					return 1
				}
				if id == "claude_code" && d.info.Targets[id] {
					return 2
				}
				if id != "codex" && d.info.Targets[id] && id != "grok_bot" {
					return 3
				}
				return 4
			}
			return rank(a.ID) - rank(b.ID)
		})
	}
	t := ui.PageTheme()
	titleSize, iconSize, pad := float32(12), float32(18), float32(6)
	columns := 3
	if width >= 690 {
		columns = 4
	}
	if width >= 780 || columns == 3 && width >= 620 {
		titleSize, iconSize, pad = 13, 21, 8
	}
	height := float32(46)
	if ui.PageBounds().Height < 700 {
		height = 42
	}
	ui.Column().FillWidth().Gap(6).Children(func() {
		for i := 0; i < len(items); i += columns {
			ui.KeyInt(i)
			ui.Row().FillWidth().Gap(6).Children(func() {
				for j := i; j < i+columns; j++ {
					if j >= len(items) {
						ui.Column().Width(0).Grow(1)
						continue
					}
					id, title := items[j].ID, items[j].Name
					selected := id == d.target
					border := t.Border
					if selected {
						border = t.Info
					}
					ui.Key(id)
					row := hit(ui.Row().Width(0).Grow(1).Height(height).Items(ui.Center).PadX(pad).Gap(6).Border(1, border), tr("导入目标 · ")+title, selected)
					row.Children(func() {
						m.icon(id, iconSize)
						ui.Column().Width(0).Grow(1).Gap(1).Children(func() {
							label := ui.Text(title).FillWidth().FontSize(titleSize).Ellipsis().EllipsisTooltip(true)
							if selected {
								label.Color(t.Info).Bold()
							}
							if category == "agent" {
								ui.Text(d.targetState(id)).FontSize(11).Muted().FillWidth().Ellipsis().EllipsisTooltip(true)
							}
						})
					})
					if row.Clicked() && !d.busy {
						d.chooseTarget(id)
					}
				}
			})
		}
	})
}

func (m *model) sendWebTransfer(d *continueDraft) {
	target := d.target
	params := map[string]any{"id": m.reader.ID, "syncedAt": m.reader.SyncedAt, "target": target, "quoteIntro": d.quoteIntro, "english": useEnglish.Load()}
	d.busy, d.problem, d.webStatus = true, "", ""
	m.backend("sendToWeb", []any{params}, func(raw json.RawMessage) {
		var job struct {
			ID   string
			Port int
		}
		if err := json.Unmarshal(raw, &job); err != nil {
			d.problem = tr("未能连接浏览器扩展")
			return
		}
		d.webID = job.ID
		if m.reading.draft != d || m.reading.panel != "continue" || d.tab != "导入会话" || m.pane != "" || !openPath(fmt.Sprintf("http://127.0.0.1:%d/handoff#%s", job.Port, job.ID), true) {
			m.backend("cancelWeb", []any{job.ID}, nil, nil)
		}
	}, func(raw json.RawMessage, err error) {
		d.busy, d.webID = false, ""
		var result struct{ Status string }
		if err == nil {
			err = json.Unmarshal(raw, &result)
		}
		if err != nil {
			d.problem = tr(err.Error())
			return
		}
		switch result.Status {
		case "filled":
			d.webStatus = tr("已填入网页，尚未发送。请在网页核对后发送。")
		case "occupied":
			d.problem = tr("网页已有对话或草稿，未覆盖。请切到空白新对话后重试。")
		case "truncated":
			d.problem = tr("网页未保留全部正文，请检查输入框或改用较短的续聊稿。")
		case "wrongPage":
			d.problem = tr("当前网页与所选目标不一致。请先登录目标网站再重试。")
		case "missing":
			d.problem = tr("找不到可用的网页输入框。请先登录并打开新对话。")
		case "expired":
			d.problem = tr("交接已过期。请确认默认浏览器已启用新版扩展并完成配对。")
		case "cancelled":
			d.webStatus = tr("已取消等待，请检查网页是否已有草稿。")
		default:
			d.problem = tr("未收到完整填入的确认，请先检查网页输入框。")
		}
		if m.reading.draft != d || m.reading.panel != "continue" || m.pane != "" {
			m.notice(d.problem + d.webStatus)
		}
	})
}
