package main

import (
	"encoding/json"
	"fmt"
	"memodock/desktop/backend"
	"path/filepath"

	"github.com/vivaui/viva/ui"
)

func (r *relayState) resetContext() {
	r.context, r.contextBusy, r.contextPage = backend.ProjectContext{}, false, 0
	r.outputRevision++
	if r.panel == "context" {
		r.panel = ""
	}
}

// 异步的文件选择、授权确认和原文回读都绑定打开面板时的项目。
func (m *model) contextAction(action string, args map[string]any) func() {
	r := &m.relayState
	project, rev := r.project, r.outputRevision
	return func() {
		if m.pane == "relay" && r.panel == "context" && r.project == project && r.outputRevision == rev {
			m.contextRequest(action, args)
		}
	}
}

func (m *model) contextRequest(action string, args map[string]any) {
	r := &m.relayState
	if r.contextBusy || r.project == "" || r.panel != "context" {
		return
	}
	if args == nil {
		args = map[string]any{}
	}
	args["project"], args["action"] = r.project, action
	r.contextBusy, r.errorText = true, ""
	r.outputRevision++
	project, rev := r.project, r.outputRevision
	m.backend("contextPanel", []any{args}, nil, func(raw json.RawMessage, err error) {
		if m.pane != "relay" || r.panel != "context" || r.project != project || r.outputRevision != rev {
			return
		}
		r.contextBusy = false
		if err != nil {
			r.errorText = tr(err.Error())
			return
		}
		switch action {
		case "entry":
			var e relayEntry
			if json.Unmarshal(raw, &e) != nil || e.Source.Project != project || e.Stamp == "" {
				r.errorText = tr("原文已变化，请刷新项目后重新定位")
				return
			}
			if args["edit"] == true {
				r.entries[e.Stamp] = &e
				if e.Summary == "" {
					e.Suggestion.Kind, _ = args["kind"].(string)
					e.Suggestion.Summary, _ = args["summary"].(string)
				}
				m.relayEdit(&e, nil)
			} else {
				m.relayJump(&e)
			}
		case "config":
			m.relayCopy(string(raw))
		case "export":
			m.saveFile("MemoDock.memory.json", raw)
		case "import":
			var stats struct{ Pending, Duplicates, Remaining int }
			if err = json.Unmarshal(raw, &stats); err == nil {
				m.notice(fmt.Sprintf(tr("待审核 %d 条，重复 %d 条，剩余 %d 条。"), stats.Pending, stats.Duplicates, stats.Remaining))
				m.relayEnter()
			}
		case "grant":
			var data struct{ Token string }
			if err = json.Unmarshal(raw, &data); err == nil {
				if data.Token == "" || !copyText(data.Token) {
					r.errorText = tr("复制失败，请重新尝试")
				} else {
					m.notice(tr("已复制项目密钥。请存入客户端的私密设置。"))
				}
			}
		case "revoke":
			m.notice(tr("项目密钥已撤销"))
		default:
			var data backend.ProjectContext
			if err = json.Unmarshal(raw, &data); err == nil {
				if data.ProjectID != backend.StableID("project", project) {
					r.errorText = tr("项目已变化，请刷新后重试")
					return
				}
				r.context = data
				if action == "keep" {
					m.relayEnter()
				}
			}
		}
		if err != nil {
			r.errorText = err.Error()
		}
	})
}

func (m *model) contextPanel() {
	r := &m.relayState
	view := &r.context
	if view.ProjectID == "" {
		if r.contextBusy {
			relayHint(tr("正在读取项目…"))
		}
		return
	}
	busy := r.busy || r.contextBusy
	ui.Column().FillWidth().Pad(14).Gap(8).Radius(9).Background(ui.PageTheme().Muted).Children(func() {
		relayLine(26, func() {
			ui.Textf(tr("%d 段对话 · %d 条消息"), view.Conversations, view.Messages).Bold().FontSize(15).Grow(1)
			if ui.Button(tr("导入记忆")).Small().Outline().Disabled(busy).Clicked() {
				args := map[string]any{}
				run := m.contextAction("import", args)
				project := r.project
				m.pickFile(tr("选择记忆交换文件"), func(path string) {
					args["path"] = path
					m.confirm(tr("导入为待审核记忆？"), filepath.Base(path)+"\n"+project+"\n"+tr("只添加候选，不覆盖已有记忆。审核后才会生效。"), run)
				})
			}
			if ui.Button(tr("导出记忆")).Small().Outline().Disabled(busy).Clicked() {
				m.confirm(tr("导出本项目记忆？"), r.project+"\n"+tr("导出可分享的已确认摘要和当前自动提炼项。文件为明文，请妥善保管。"), m.contextAction("export", nil))
			}
		})
		relayLine(26, func() {
			auto, personal := view.Automatic, view.Personal
			if ui.Checkbox(&auto, tr("自动提炼本项目")).Disabled(busy).Changed() {
				m.contextRequest("automatic", map[string]any{"enabled": auto})
			}
			if ui.Checkbox(&personal, tr("接收共享的个人偏好")).Disabled(busy).Changed() {
				m.contextRequest("personal", map[string]any{"enabled": personal})
			}
			ui.Spacer()
			if view.Hidden > 0 && ui.Button(tr("恢复已隐藏项")).XSmall().Ghost().Disabled(busy).Clicked() {
				m.confirm(tr("恢复已隐藏项？"), tr("包括已忘记摘要的原话。符合条件的内容会再次参与提炼。"), m.contextAction("resetHidden", nil))
			}
		})
		relayHint(tr("仅加载本项目。共享偏好需要在来源项目逐条选择。关闭自动提炼后保留已确认记忆和已选择的个人偏好。"))
	})
	labels := []string{"自动装载", "需要核对", "接入Agent"}
	if ui.Choice(&r.contextTab, labels, func(tab string) string {
		switch tab {
		case "自动装载":
			return fmt.Sprintf("%s · %d", tr(tab), len(view.Items))
		case "需要核对":
			return fmt.Sprintf("%s · %d", tr(tab), view.ReviewCount+view.Proposals)
		}
		return tr(tab)
	}).FillWidth().Height(30).Changed() {
		r.contextPage = 0
	}
	items := view.Items
	switch r.contextTab {
	case "接入Agent":
		m.contextAccess(busy)
		return
	case "需要核对":
		items = view.Review
		relayHint(tr("此处内容不会自动装载。核对原文后可编辑并确认，或隐藏不再需要的记录。"))
		if view.Proposals > 0 && ui.Button(fmt.Sprintf(tr("审核外部候选 · %d"), view.Proposals)).Small().Outline().Disabled(busy).Clicked() {
			r.checked, r.included, r.panel = map[string]bool{}, map[string]bool{}, "review"
			m.relayEnter()
		}
		if view.ReviewCount > len(items) {
			relayHint(tr("先显示最近100条，处理后会补入更早的记录。"))
		}
	default:
		relayHint(tr("背景和助手报告仅供核对。自动项可隐藏，已确认项可在记忆概览编辑或忘记。"))
		if view.Goal != nil {
			ui.Wrap(tr("上次保存的目标") + " · " + view.Goal.Summary).FillWidth().FontSize(14).LineHeight(21)
		}
		if view.Limited {
			relayHint(tr("仅装载各类记忆的近期条目。完整已确认记录请查看记忆概览。"))
		}
	}
	if len(items) == 0 {
		relayHint(tr("暂无可显示的条目"))
		return
	}
	r.contextPage = min(r.contextPage, (len(items)-1)/relayPageSize)
	if len(items) > relayPageSize {
		m.relayPager(&r.contextPage, len(items), false)
	}
	start := r.contextPage * relayPageSize
	for _, item := range items[start:min(len(items), start+relayPageSize)] {
		m.contextRow(item, busy)
	}
}

func (m *model) contextRow(item backend.ContextItem, busy bool) {
	label := map[string]string{
		"confirmed": "已确认", "automatic": "自动提炼", "personal": "个人偏好", "background": "历史背景",
		"request": "近期请求", "report": "助手报告", "expired": "已过期", "conflict": "有冲突", "review": "需要核对",
	}
	ui.Key(item.ID)
	ui.Column().FillWidth().Gap(5).Children(func() {
		relayLine(26, func() {
			ui.Text(tr(label[item.Level])).FontSize(13).Bold()
			if item.ConversationID != "" {
				if ui.Button(fmt.Sprintf(tr("%s · 第 %d 条 ↗"), m.platformName(item.Platform), item.Seq+1)).XSmall().Ghost().Disabled(busy).Clicked() {
					m.contextRequest("entry", map[string]any{"id": item.ID})
				}
			}
			ui.Text(relayTime(item.At, "2006/01/02")).Muted().FontSize(12).Grow(1).Ellipsis()
			switch item.Level {
			case "personal":
			case "confirmed":
				if item.Kind == "rule" {
					verb := tr("共享为个人偏好")
					if item.Shared {
						verb = tr("停止共享")
					}
					if ui.Button(verb).XSmall().Outline().Disabled(busy).Clicked() {
						run := m.contextAction("share", map[string]any{"id": item.ID, "enabled": !item.Shared})
						if item.Shared {
							run()
						} else {
							m.confirm(tr("允许其他项目复用这条偏好？"), item.Summary+"\n"+tr("只共享这段文字。接收方需开启个人偏好，改写后需重新选择。"), run)
						}
					}
				}
			default:
				if item.Level == "automatic" {
					if ui.Button(tr("确认记忆")).XSmall().Outline().Disabled(busy).Clicked() {
						m.contextRequest("keep", map[string]any{"id": item.ID})
					}
				} else if ui.Button(tr("核对原文")).XSmall().Outline().Disabled(busy).Clicked() {
					m.contextRequest("entry", map[string]any{"id": item.ID, "edit": true, "kind": item.Kind, "summary": item.Summary})
				}
				if !item.Saved && ui.Button(tr("隐藏")).XSmall().Ghost().Disabled(busy).Clicked() {
					m.contextRequest("hide", map[string]any{"id": item.ID})
				}
			}
		})
		ui.Wrap(item.Summary).FillWidth().FontSize(14).LineHeight(21)
	})
	divider()
}

func (m *model) contextAccess(busy bool) {
	if m.relayState.context.SharedCount > 0 {
		if ui.Button(tr("停止共享本项目的全部偏好")).Small().Outline().Disabled(busy).Clicked() {
			m.confirm(tr("停止共享本项目的全部偏好？"), m.relayState.project, m.contextAction("unshare", nil))
		}
		divider()
	}
	ui.Text(tr("按工作目录启动")).Bold().FontSize(16)
	relayHint(tr("将Stdio配置合入可信客户端，在项目根目录启动。按实际工作目录匹配，不自动查找上级目录。客户端若忽略开场资料，请调用get_project_context。"))
	if ui.Button(tr("复制Stdio配置")).Small().Outline().Disabled(busy).Clicked() {
		m.contextRequest("config", nil)
	}
	divider()
	ui.Text(tr("仅授权当前项目")).Bold().FontSize(16)
	relayHint(tr("先在数据与设置开启严格配对。使用下方地址和项目密钥进行Bearer认证。旧的全库连接仍可访问全部资料，请分开使用。"))
	url := m.service.APIBaseURL + backend.ProjectMCPPath
	relayLine(28, func() {
		ui.Text(url).FontSize(13).Grow(1).Ellipsis().EllipsisTooltip(true)
		if ui.Button(tr("复制地址")).XSmall().Ghost().Clicked() {
			m.relayCopy(url)
		}
	})
	relayLine(28, func() {
		if ui.Button(tr("签发并复制密钥")).Small().Outline().Disabled(busy).Clicked() {
			m.confirm(tr("签发项目密钥？"), m.relayState.project+"\n"+tr("原密钥将失效。新密钥可读项目上下文、检索原文片段并提交候选，请勿公开或写入项目文件。"), m.contextAction("grant", nil))
		}
		if ui.Button(tr("撤销密钥")).Small().Ghost().Disabled(busy).Clicked() {
			m.confirm(tr("撤销项目密钥？"), m.relayState.project, m.contextAction("revoke", nil))
		}
	})
}
