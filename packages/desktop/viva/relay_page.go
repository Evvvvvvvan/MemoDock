package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/ui"
)

func relayHint(text string) {
	ui.Wrap(text).FillWidth().FontSize(12).LineHeight(18).Muted()
}

func relayLine(height float32, body func()) {
	ui.Row().FillWidth().Height(height).Gap(7).Items(ui.Center).Children(body)
}

func relayKindName(value string) string { return tr(relayLabels[value]) }

func (m *model) relayPage() {
	r := &m.relayState
	t := ui.PageTheme()
	tabs := []string{"", "history", "overview", "review", "context"}
	ui.Column().Width(0).Grow(1).FillHeight().EllipsisTooltip(true).Children(func() {
		ui.Row().Height(56).FillWidth().PadX(20).Gap(8).Items(ui.Center).Children(func() {
			if r.panel != "" && ui.Button(tr("返回")).Icon(m.symbol("chevron.left")).Small().Ghost().PadX(4).Disabled(r.panel == "edit" && r.writing).Clicked() {
				m.goBack()
			}
			if !slices.Contains(tabs, r.panel) {
				title := map[string]string{"device": tr("设备互联"), "links": tr("关联项目对话"), "edit": tr("项目记忆"), "skill": tr("技能预览"), "privacy": tr("交接前检查"), "digest": tr("项目复盘"), "replace": tr("替代旧决定")}
				ui.Text(title[r.panel]).FontSize(19).Bold()
				project := r.project
				if d := r.device; d != nil {
					if d.route == "自动同步与备份" || d.route == "我的设备组" && d.group.tab == "管理设备" {
						project = ""
					} else if d.route == "我的设备组" && d.group.tab == "收件箱" || d.route == "局域网直连" && d.mode == "接收" {
						project = d.target
					}
				}
				ui.Text(project).Grow(1).Muted().FontSize(12).Ellipsis().EllipsisTooltip(true)
			} else {
				ui.Text(tr("项目接力")).Bold().FontSize(19)
				if len(r.board.Projects) > 0 {
					keys := make([]string, 0, len(r.board.Projects))
					titles := map[string]string{}
					for _, p := range r.board.Projects {
						keys = append(keys, p.Key)
						if p.Count == 1 {
							titles[p.Key] = fmt.Sprintf(tr("%s · 1 段   %s"), filepath.Base(p.Key), filepath.Dir(p.Key))
						} else {
							titles[p.Key] = fmt.Sprintf(tr("%s · %d 段   %s"), filepath.Base(p.Key), p.Count, filepath.Dir(p.Key))
						}
					}
					selected := r.project
					if ui.Select(&selected, keys, func(s string) string { return titles[s] }).Width(0).Grow(1).Small().ListMaxWidth(640).FontSize(13).Disabled(r.writing || r.contextBusy).Changed() {
						m.relayRestore(map[string]any{"type": "read", "project": selected})
					}
				} else {
					ui.Spacer()
				}
				if ui.Button(tr("项目工作台")).Small().Outline().Disabled(r.busy || r.contextBusy).Tooltip(tr("在浏览器中提问、查缺口和管理知识库")).Clicked() {
					if r.project == "" {
						m.pickFolder(tr("选择项目目录"), m.openWorkspace)
					} else {
						m.openWorkspace(r.project)
					}
				}
				if r.project != "" && ui.Button(tr("关联对话")).Small().Outline().Disabled(r.busy || r.contextBusy).Clicked() {
					m.relayBack()
					r.panel = "links"
				}
				device := ui.Button(tr("设备互联")).Icon(m.symbol("point.3.connected.trianglepath.dotted")).Small().Outline().Disabled(r.busy || r.refining || r.contextBusy)
				if r.project != "" {
					device.Tooltip(tr("选择当前项目的对话发送到其他设备"))
				}
				if device.Clicked() {
					m.relayBack()
					m.openDevice()
				}
			}
			if r.device == nil && ui.Button(tr("刷新")).Small().Ghost().Disabled(r.busy || r.contextBusy).Clicked() {
				m.relayEnter()
			}
		})
		if r.project != "" && slices.Contains(tabs, r.panel) {
			m.relayTabs(tabs)
		}
		divider()
		if r.errorText != "" {
			ui.Row().FillWidth().PadX(20).PadY(7).Gap(10).Items(ui.Center).Background(t.Muted).Children(func() {
				ui.Wrap(r.errorText).Grow(1).FontSize(13).MaxLines(2).EllipsisTooltip(true)
				if ui.Button(tr("关闭")).Ghost().XSmall().Clicked() {
					r.errorText = ""
				}
			})
		}
		key := "relay-" + r.project + "-" + r.panel
		if d := r.device; d != nil {
			key += d.State + d.route + d.mode + d.group.tab
		}
		ui.Key(key)
		switch {
		case r.panel != "":
			m.relayPanel()
		case r.project == "":
			ui.Column().FillWidth().Grow(1).Items(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
				if r.busy {
					ui.Text(tr("正在读取项目…")).Muted()
					return
				}
				m.icon("tool:arrow.triangle.branch", 32)
				ui.Text(tr("从一次对话开始")).Bold().FontSize(18)
				ui.Text(tr("把不同工具里的对话关联到同一个项目，选出关键信息生成交接稿。")).Muted().FontSize(13)
				ui.Row().Gap(10).PadTop(6).Children(func() {
					if ui.Button(tr("关联对话")).Primary().Clicked() {
						r.panel = "links"
					}
					if ui.Button(tr("导入到记忆坞")).Outline().Clicked() {
						m.openView("import", "")
					}
				})
				ui.Text(tr("同步时，带有工作目录的对话会自动归入对应项目。")).Muted().FontSize(12)
			})
		default:
			ui.Row().FillWidth().Grow(1).Children(func() {
				m.relayFeed()
				rule()
				m.relayDraft()
			})
		}
	})
}

func (m *model) openWorkspace(project string) {
	m.backend("projectWorkspace", []any{project}, nil, func(raw json.RawMessage, err error) {
		if err != nil {
			m.fail(err)
			return
		}
		var address string
		if json.Unmarshal(raw, &address) != nil || !strings.HasPrefix(address, m.service.APIBaseURL+"/work/#") {
			m.notice(tr("无法打开项目工作台"))
			return
		}
		m.openAfterLayout(address, true, tr("无法打开项目工作台"))
	})
}

func (m *model) relayTabs(tabs []string) {
	r := &m.relayState
	labels := map[string]string{
		"": tr("整理交接"), "history": tr("进度记录"), "overview": tr("记忆概览"),
		"review": fmt.Sprintf(tr("待审核 %d"), len(r.rules)+len(r.board.Proposals)), "context": tr("上下文"),
	}
	next := r.panel
	if !ui.Tabs(&next, tabs, func(tab string) string { return labels[tab] }).Line().FillWidth().PadX(20).Gap(8).Height(34).FontSize(13).Disabled(r.busy || r.contextBusy).Changed() {
		return
	}
	// 切换项目内页时保留交接稿和筛选条件，撤销旧面板尚未返回的结果。
	m.relayBack()
	r.panel = next
	switch r.panel {
	case "context":
		r.contextTab, r.contextPage = "自动装载", 0
		m.contextRequest("read", nil)
	case "review":
		r.checked, r.included = map[string]bool{}, map[string]bool{}
		for _, e := range r.rules {
			r.included[e.Stamp] = true
		}
		m.relayEnter()
	}
}

func (m *model) relayBack() {
	r := &m.relayState
	switch r.panel {
	case "context":
		r.resetContext()
	case "skill":
		r.panel = "overview"
	case "edit":
		if r.writing {
			return
		}
		r.panel, r.editFrom, r.editContextID = r.editFrom, "", ""
		r.contextBusy = false
	case "links":
		r.target = nil
		r.panel, r.looseID, r.directory, r.linkQuery, r.otherDirectory = "", "", "", "", false
	default:
		r.panel = ""
	}
	r.outputRevision++
	r.output = relayOutput{}
	r.errorText = ""
	if r.panel == "context" {
		m.contextRequest("read", nil)
	}
}

func (m *model) relayRestore(req map[string]any) {
	r := &m.relayState
	m.relayGuardDraft(tr("切换项目或恢复进度会清空当前手写稿。"), func() {
		r.target = nil
		m.relayLoad(req)
	})
}

func (m *model) relaySourceName(c relayConversation) string {
	return m.platformName(c.Platform) + " · " + conversationTitle(c.Title)
}

func (m *model) relayFeed() {
	r := &m.relayState
	b := &r.board
	ui.Column().Grow(1).Width(0).MinWidth(370).MaxWidth(610).FillHeight().Children(func() {
		ui.Column().FillWidth().PadX(20).PadY(12).Gap(9).Children(func() {
			relayLine(28, func() {
				title := tr("项目动态")
				if useEnglish.Load() && ui.PageBounds().Width-m.sidebarWidth() < 980 {
					title = tr("动态")
				}
				ui.Text(title).FontSize(14).Bold().Shrink(0)
				ui.Textf(tr("%d 段对话"), len(b.Conversations)).Muted().FontSize(12).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				if ui.Button(tr("复盘")).Small().PadX(7).Ghost().Tooltip(tr("根据当前筛选结果生成复盘")).Disabled(len(r.items) == 0 || r.busy).Clicked() {
					m.relayTool("digest", r.items)
				}
			})
			tabs := []string{"全部", "上次之后", "今天", "项目记忆", "含历史"}
			if ui.Choice(&r.tab, tabs, tr).FillWidth().Height(28).FontSize(12).DisabledOptions([]bool{false, len(b.Snapshots) == 0, false, false, false}).Changed() {
				r.page = 0
				r.outputRevision++
				r.rebuild()
			}
			relayLine(28, func() {
				before := r.query
				ui.TextField(&r.query, tr("搜索项目"), tr("搜索原文、标签和记忆")).Icon(m.symbol("magnifyingglass")).Width(0).Grow(1).Small().Disabled(r.writing)
				if r.query != "" && m.tool("xmark.circle.fill", tr("清除")).Disabled(r.writing).Clicked() {
					r.query = ""
				}
				choices := []string{""}
				titles := map[string]string{"": tr("全部来源")}
				for _, c := range b.Conversations {
					choices = append(choices, c.ID)
					titles[c.ID] = m.relaySourceName(c)
				}
				filterChanged := ui.Select(&r.filter, choices, func(key string) string { return titles[key] }).Width(114).Small().ListMaxWidth(640).FontSize(12).Disabled(r.writing).Changed()
				if filterChanged || before != r.query {
					m.relaySearch()
				}
			})
			if r.busy {
				relayHint(tr("正在读取项目…"))
			} else if r.refining {
				relayHint(tr("已完成关键词检索，正在补充本机语义结果…"))
			} else if b.Search.Query != "" && b.Embedding {
				if b.Search.Fallback {
					relayHint(tr("本机模型不可用，已回退到关键词检索。"))
				} else {
					relayHint(tr("按相关度排序，最多 160 条候选参与本机语义检索。"))
				}
			}
			if b.Invalid > 0 {
				relayHint(fmt.Sprintf(tr("%d 条标记原文已变化或解绑，未用于接力。"), b.Invalid))
			}
			if r.tab == "上次之后" && len(b.Snapshots) > 0 {
				relayHint(tr("自 ") + relayTime(b.Snapshots[0].CreatedAt, "01/02 15:04") + tr(" 起新收录或重新标记的内容"))
			}
			if r.tab == "项目记忆" {
				relayHint(tr("此处审核已确认记忆。低风险自动提炼项可在「上下文」中查看和撤下。"))
			}
		})
		divider()
		ui.Key(fmt.Sprintf("feed-%s-%s-%s-%d", r.query, r.filter, r.tab, r.page))
		ui.Scroll().Grow(1).FillWidth().PadX(10).PadY(7).Gap(5).Scrollbars().Children(func() {
			n := len(r.items)
			from := min(n, r.page*relayPageSize)
			for _, e := range r.items[from:min(n, from+relayPageSize)] {
				m.relayCard(e)
			}
			if n == 0 && !r.busy {
				ui.Column().FillWidth().Pad(15).Gap(6).Children(func() {
					ui.Text(tr("暂无匹配记录")).FontSize(14).Bold()
					switch {
					case r.query != "" || r.filter != "":
						relayHint(tr("试试其他关键词，或将来源切换为全部来源。"))
					case r.tab == "项目记忆":
						relayHint(tr("在「全部」里选择一条原文，点击「记住」即可整理为项目记忆。"))
					case r.tab == "上次之后" || r.tab == "今天":
						relayHint(tr("这段时间没有新的项目动态。切换到「全部」查看更早的对话。"))
					default:
						relayHint(tr("关联已有对话，或在对话中点击「加入接力」。"))
					}
				})
			}
		})
		divider()
		ui.Column().FillWidth().PadX(16).PadY(10).Gap(4).Children(func() {
			if len(r.items) > relayPageSize || b.HasMore {
				m.relayPager(&r.page, len(r.items), true)
			}
			relayLine(28, func() {
				ui.Textf(tr("已选 %d / 40"), len(r.selected)).FontSize(12).Bold()
				ui.Spacer()
				disabled := len(r.items) == 0 || r.busy
				if ui.Button(tr("最近问答")).Ghost().Small().Disabled(disabled).Clicked() {
					m.relayTool("recent", r.items)
				}
				if ui.Button(tr("选中列表")).Ghost().Small().Disabled(disabled).Clicked() {
					stamps := make([]string, 0, len(r.items))
					for _, e := range r.items {
						stamps = append(stamps, e.Stamp)
					}
					m.relayPick(stamps)
				}
				if ui.Button(tr("清空")).Small().Ghost().Disabled(r.busy || len(r.selected) == 0).Clicked() {
					m.relayPick(nil)
				}
			})
		})
	})
}

func (m *model) relayPager(page *int, n int, more bool) {
	r := &m.relayState
	last := max(0, (n-1)/relayPageSize)
	relayLine(26, func() {
		if ui.Button(tr("上一页")).XSmall().Ghost().Disabled(*page == 0).Clicked() {
			*page--
		}
		ui.Textf(tr("%d / %d  ·  %d 条"), *page+1, last+1, n).Muted().FontSize(12)
		if ui.Button(tr("下一页")).XSmall().Ghost().Disabled(*page >= last).Clicked() {
			*page++
		}
		ui.Spacer()
		if more && r.board.HasMore {
			if r.limit >= 1000 {
				ui.Text(tr("请缩小范围")).Muted().FontSize(11)
			} else if ui.Button(tr("加载更多")).XSmall().Outline().Disabled(r.busy).Clicked() {
				r.limit = min(1000, r.limit+relayBatch)
				m.relayEnter()
			}
		}
	})
}

func (m *model) relayCard(e *relayEntry) {
	r := &m.relayState
	t := ui.PageTheme()
	selected := slices.Contains(r.selected, e.Stamp)
	disabled := r.busy || e.RetiredBy != "" || len(r.selected) >= 40 && !selected
	ui.Key(e.Stamp)
	box := ui.Column().FillWidth().Radius(9).PadX(10).PadY(8).Gap(4)
	if selected {
		box = box.Background(t.Selection)
	}
	box.Children(func() {
		relayLine(22, func() {
			if ui.Checkbox(&selected, "").Label(tr("选择第") + strconv.Itoa(e.Seq+1) + tr("条")).Disabled(disabled).Changed() {
				m.relayToggle(e.Stamp)
			}
			m.icon(e.Source.Platform, 16)
			ui.Text(m.platformName(e.Source.Platform)).FontSize(13).Bold().Ellipsis().Grow(1).EllipsisTooltip(true)
			role := map[string]string{"user": tr("用户"), "assistant": tr("助手"), "system": tr("系统")}[e.Role]
			if stamp := relayTime(e.CreatedAt, "01/02 15:04"); stamp != "" {
				role += " · " + stamp
			}
			ui.Text(role).Muted().FontSize(11)
			if ui.Button(fmt.Sprintf(tr("第%d条 ↗"), e.Seq+1)).XSmall().Ghost().Tooltip(conversationTitle(e.Source.Title)).Clicked() {
				m.relayJump(e)
			}
		})
		text := e.Summary
		if text == "" && r.tab == "项目记忆" {
			text = e.Suggestion.Summary
		}
		if text == "" {
			text = e.Content
		}
		if text == "" {
			text = tr("查看原文")
		}
		quote := hit(ui.Column().FillWidth().PadY(3), tr("查看原文"), false)
		quote.Children(func() {
			ui.Wrap(strings.Join(strings.Fields(short(text, 280)), " ")).FillWidth().FontSize(13).LineHeight(20).MaxLines(3)
		})
		if quote.Clicked() {
			m.relayJump(e)
		}
		relayLine(28, func() {
			if e.RetiredBy != "" {
				if ui.Button(tr("已替代 · 恢复")).XSmall().Outline().Disabled(r.busy).Clicked() {
					m.relayLoad(map[string]any{"type": "retire", "ref": e.ref()})
				}
				caption := tr("替代项原文不可用")
				if other := r.entries[e.RetiredBy]; other != nil {
					caption = singleLine(other.Content)
				}
				ui.Text(caption).Muted().FontSize(12).Ellipsis().Grow(1).EllipsisTooltip(true)
			} else {
				kind := e.Kind
				if ui.Select(&kind, relayKinds, relayKindName).Width(96).Small().FontSize(12).Disabled(r.busy).Changed() {
					m.relayMark(e, kind, e.Summary)
				}
				ui.Spacer()
				title := tr("记住")
				if e.Summary != "" {
					title = tr("编辑记忆")
				} else if e.Suggestion.Kind != "" {
					title = tr("建议 · ") + relayKindName(e.Suggestion.Kind)
				}
				if ui.Button(title).Small().Ghost().PadX(5).Color(t.Info).Disabled(r.busy).Clicked() {
					m.relayEdit(e, nil)
				}
				if e.Kind == "decision" && slices.ContainsFunc(r.board.Entries, func(old *relayEntry) bool { return old.Kind == "decision" && old != e && old.RetiredBy == "" }) {
					if ui.Button(tr("替代旧决定")).Small().Ghost().PadX(5).Disabled(r.busy).Clicked() {
						r.editStamp, r.panel = e.Stamp, "replace"
					}
				}
			}
		})
	})
	divider()
}

func (m *model) relayDraft() {
	r := &m.relayState
	t := ui.PageTheme()
	gap, pad, inset, editor := float32(9), float32(12), float32(16), float32(108)
	if r.manual && ui.PageBounds().Height < 700 {
		gap, pad, inset, editor = 5, 8, 9, 92
	}
	ui.Column().Grow(1).Width(0).FillHeight().Background(t.Muted).PadX(20).PadY(pad).Gap(gap).Children(func() {
		if r.reviewDraft != "" {
			ui.Text(tr("手写稿")).Bold().FontSize(14)
			relayHint(tr("原文有变动，已保留手写稿。请核对内容并选择有效原文。"))
			ui.TextArea(&r.reviewDraft, tr("手写稿"), "").ReadOnly(true).FillWidth().Grow(1)
			relayLine(30, func() {
				if ui.Button(tr("放弃手写稿")).Small().Ghost().Disabled(r.busy).Clicked() {
					m.relayGuardDraft(tr("放弃后无法恢复这些编辑。"), func() {
						r.clearDraft()
						m.relayCompose(false)
					})
				}
				ui.Spacer()
				if ui.Button(tr("已核对，继续编辑")).Small().Primary().Disabled(r.busy || len(r.selected) == 0).Clicked() {
					r.manual, r.hasDraft = true, true
					r.draft, r.reviewDraft = r.reviewDraft, ""
					m.relayCompose(false)
				}
			})
			return
		}
		relayLine(28, func() {
			ui.Text(tr("交接稿")).Bold().FontSize(14)
			ui.Text(filepath.Base(r.project)).Muted().FontSize(12).Width(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			title := tr("编辑")
			if r.manual {
				title = tr("自动版")
			} else if r.editedDraft() {
				title = tr("手写版 · 已编辑")
			} else if r.hasDraft {
				title = tr("手写版")
			}
			if ui.Button(title).Small().Outline().Disabled(r.busy || r.composed == nil).Clicked() {
				if !r.manual && !r.editedDraft() {
					r.draft = r.composed.Value
					r.draftBase = r.draft
					r.draftFiles = r.composed.DraftFiles
					r.hasDraft = true
				}
				r.manual = !r.manual
				m.relayCompose(false)
			}
		})
		before := r.goal
		ui.TextField(&r.goal, tr("交接目标"), tr("希望接手的 AI 继续做什么？"), ui.MaxLength(1000)).FillWidth().Small().Disabled(r.manual || r.writing)
		if before != r.goal {
			m.relayCompose(true)
		}
		if r.manual {
			draft := r.draft
			ui.TextArea(&r.draft, tr("手写稿"), tr("编辑交接内容")).Height(editor).FillWidth().Disabled(r.busy)
			if draft != r.draft {
				m.relayCompose(true)
			}
			relayHint(tr("下方为复制预览。切回自动版会保留手写稿，进度记录仅保存目标和原文。"))
		}
		ui.Scroll().FillWidth().Grow(1).Background(t.Background).Border(1, t.Border).Radius(9).Pad(inset).Gap(6).Scrollbars().Children(func() {
			preview := r.composed
			switch {
			case len(r.selected) == 0:
				ui.Text(tr("还没有选择原文")).Bold().FontSize(14)
				relayHint(tr("勾选左侧的消息，或点击「最近问答」生成交接稿。"))
			case preview == nil:
				relayHint(tr("正在整理交接稿…"))
			case r.manual:
				ui.Wrap(preview.Value).FillWidth().FontSize(14).LineHeight(22)
			default:
				for i, line := range preview.Lines {
					if line == "" {
						continue
					}
					if e := r.entries[preview.Origins[i]]; e != nil {
						ui.Key(e.Stamp)
						cite := hit(ui.Column().FillWidth().PadY(2), tr("定位原文"), false)
						cite.Children(func() { ui.Wrap(line).FontSize(12).LineHeight(17).FillWidth().Color(t.Info) })
						if cite.Clicked() {
							m.relayJump(e)
						}
					} else if i == 0 {
						ui.Wrap(line).FillWidth().Bold().FontSize(16).LineHeight(23)
					} else if strings.HasPrefix(line, "【") || strings.HasPrefix(line, "[") {
						ui.Wrap(line).FillWidth().Bold().FontSize(14).PadTop(6)
					} else {
						ui.Wrap(line).FillWidth().LineHeight(22).FontSize(14)
					}
				}
			}
		})
		relayLine(24, func() {
			ui.Text(tr("复制时包含")).Bold().FontSize(13)
			ui.Spacer()
			if r.composed != nil && r.composed.Counts.Secrets > 0 {
				ui.Textf(tr("已遮盖 %d 处疑似凭据"), r.composed.Counts.Secrets).Muted().FontSize(11).Ellipsis().EllipsisTooltip(true)
			}
			if ui.Button(tr("逐条检查")).XSmall().Ghost().Disabled(r.composed == nil).Clicked() {
				r.panel = "privacy"
			}
		})
		ui.Flow().FillWidth().Gap(8).Children(func() {
			for _, item := range []struct{ key, title string }{{"paths", relayPathLabel()}, {"links", tr("链接")}, {"files", tr("附件名")}, {"thinking", tr("思考过程")}, {"sources", tr("出处")}} {
				checked := r.privacy[item.key]
				ui.Key(item.key)
				if ui.Checkbox(&checked, item.title).FontSize(12).Disabled(r.manual || r.busy).Changed() {
					m.relayGuardDraft(tr("修改隐私选项会清空当前手写稿，并按新选项重新生成。"), func() {
						r.privacy[item.key] = checked
						r.clearDraft()
						m.relayCompose(false)
					})
				}
			}
		})
		divider()
		relayLine(28, func() {
			disabled := r.busy || r.composed == nil
			if r.composed != nil {
				title := fmt.Sprintf(tr("%d 字"), utf8.RuneCountInString(r.composed.Value))
				if n := r.composed.Counts.Truncated; n > 0 {
					title += fmt.Sprintf(tr(" · %d 条节选"), n)
				}
				ui.Text(title).Muted().FontSize(12).Ellipsis().EllipsisTooltip(true).Grow(1)
			} else {
				ui.Spacer()
			}
			if ui.Button(tr("记录进度")).Small().Outline().Disabled(disabled || r.manual).Clicked() {
				m.relayCommit()
			}
			if ui.Button(tr("复制交接稿")).Small().Primary().Disabled(disabled || strings.TrimSpace(r.composed.Value) == "").Clicked() {
				m.relayCopy(r.composed.Value)
			}
		})
	})
}
