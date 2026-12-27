package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/vivaui/viva/ui"
)

func (m *model) relayPanel() {
	r := &m.relayState
	// 长原文和复盘内容单独滚动，编辑与导出操作始终留在窗口内。
	switch r.panel {
	case "edit":
		ui.Column().FillWidth().Grow(1).PadX(20).PadY(16).Gap(12).Children(m.relayEditor)
		return
	case "skill", "digest":
		m.relayOutputPanel()
		return
	case "context":
		if r.context.ProjectID != "" {
			ui.Row().FillWidth().PadX(20).PadTop(16).Children(m.contextTabs)
			ui.Key(r.project + "-" + r.contextTab)
		}
	}
	ui.Scroll().FillWidth().Grow(1).PadX(20).PadY(16).Gap(12).Scrollbars().Children(func() {
		switch r.panel {
		case "device":
			m.deviceView()
		case "context":
			m.contextPanel()
		case "overview":
			m.relayOverview()
		case "links":
			m.relayLinks()
		case "review":
			m.relayReview()
		case "replace":
			m.relayReplace()
		case "privacy":
			m.relayChecks()
		case "history":
			if len(r.board.Snapshots) == 0 {
				relayHint(tr("还没有进度记录。切到「整理交接」，勾选原文后点击「记录进度」。"))
				return
			}
			relayHint(tr("恢复已选原文和目标，保留当前标记并跳过已失效内容。进度记录不包含手写稿。"))
			for _, s := range r.board.Snapshots {
				ui.KeyInt(s.ID)
				relayLine(44, func() {
					goal := s.Goal
					if goal == "" {
						goal = tr("未填写目标")
					}
					ui.Column().Width(0).Grow(1).Gap(4).Children(func() {
						ui.Text(goal).FontSize(14).Bold().FillWidth().Ellipsis().EllipsisTooltip(true)
						ui.Textf(tr("%s  ·  %d 条原文"), relayTime(s.CreatedAt, "2006/01/02 15:04"), s.Count).Muted().FontSize(12)
					})
					if ui.Button(tr("恢复")).Outline().Small().Disabled(r.busy).Clicked() {
						m.relayRestore(map[string]any{"type": "read", "snapshot": s.ID})
					}
				})
				divider()
			}
		}
	})
}

func (m *model) relayOutputPanel() {
	r := &m.relayState
	t := ui.PageTheme()
	ui.Column().FillWidth().Grow(1).PadX(20).PadY(16).Gap(12).Background(t.Muted).Children(func() {
		name := tr("项目复盘.md")
		if r.panel == "skill" {
			name = "SKILL.md"
			c := r.output.Counts
			relayHint(fmt.Sprintf(tr("已遮盖 %d 处疑似凭据、%d 处路径、%d 个链接和 %d 处附件名。仅保存到本机，不会安装或执行。"), c.Secrets, c.Paths, c.Links, c.Files))
		} else {
			hint := fmt.Sprintf(tr("按当前筛选的 %d 条记录整理，省略无明确线索的发言。"), len(r.items))
			if r.board.HasMore {
				hint += tr("还有更早的原文未加载。")
			}
			relayHint(hint)
		}
		ui.Scroll().FillWidth().Grow(1).Pad(18).Radius(9).Border(1, t.Border).Background(t.Background).Scrollbars().Children(func() {
			ui.Wrap(r.output.Value).FontSize(14).LineHeight(23).FillWidth()
		})
		relayLine(28, func() {
			ui.Spacer()
			if ui.Button(tr("复制")).Small().Outline().Clicked() {
				m.relayCopy(r.output.Value)
			}
			if ui.Button(tr("保存 ") + name).Small().Primary().Clicked() {
				m.saveFile(name, []byte(r.output.Value))
			}
		})
	})
}

func (m *model) relayLinkChoices() ([]string, map[string]string) {
	r := &m.relayState
	q := strings.ToLower(strings.Join(strings.Fields(r.linkQuery), " "))
	choices := []string{}
	titles := map[string]string{}
	for _, c := range r.board.Loose {
		title := m.relaySourceName(c)
		if q == "" || strings.Contains(strings.ToLower(title), q) {
			choices = append(choices, c.ID)
			titles[c.ID] = title
		}
	}
	return choices, titles
}

func (m *model) relayLinks() {
	r := &m.relayState
	relayHint(tr("仅可关联无工作目录的对话。解绑后原文仍留在全部对话中。"))
	if r.project != "" {
		relayLine(32, func() {
			ui.Text(r.project).FontSize(14).Bold().Ellipsis().Grow(1).EllipsisTooltip(true)
			ui.Checkbox(&r.otherDirectory, tr("其他目录")).Disabled(r.busy).Changed()
		})
	}
	project := r.project
	if r.otherDirectory || project == "" {
		relayLine(34, func() {
			ui.TextField(&r.directory, tr("项目目录"), tr("输入绝对项目目录")).Grow(1)
			if ui.Button(tr("选择目录")).Small().Outline().Clicked() {
				m.pickFolder(tr("选择项目目录"), func(path string) {
					if path != "" {
						r.directory = path
					}
				})
			}
		})
		project = r.directory
		if project != "" {
			project = filepath.Clean(project)
		}
	}
	divider()
	ui.Text(tr("待关联对话")).Bold().FontSize(14)
	if len(r.board.Loose) == 0 {
		relayHint(tr("没有未关联的对话。导入已有记录后，可在此关联项目。"))
		if ui.Button(tr("导入到记忆坞")).Outline().Small().Clicked() {
			m.openView("import", "")
		}
	} else {
		before := r.linkQuery
		ui.TextField(&r.linkQuery, tr("查找对话"), tr("按标题或来源筛选")).Icon(m.symbol("magnifyingglass")).Small().FillWidth()
		choices, titles := m.relayLinkChoices()
		if before != r.linkQuery && !slices.Contains(choices, r.looseID) {
			r.looseID = ""
		}
		relayLine(34, func() {
			ui.Select(&r.looseID, choices, func(id string) string { return titles[id] }).Placeholder(tr("选择未关联的对话")).Width(0).Grow(1).Small().ListMaxWidth(640).Disabled(len(choices) == 0 || r.busy)
			disabled := r.busy || !filepath.IsAbs(project) || project == "/" || !slices.Contains(choices, r.looseID)
			if ui.Button(tr("关联到此项目")).Small().Primary().Disabled(disabled).Clicked() {
				id := r.looseID
				attach := func() {
					if r.target != nil && r.target.ConversationID != id {
						r.target = nil
					}
					m.relayLoad(map[string]any{"type": "attach", "conversationId": id, "project": project})
				}
				if project != r.project {
					m.relayGuardDraft(tr("切换关联项目会清空当前手写稿。"), attach)
				} else {
					attach()
				}
			}
		})
		if title := titles[r.looseID]; title != "" {
			ui.Wrap(title).FillWidth().FontSize(12).Muted().MaxLines(2).EllipsisTooltip(true)
		}
	}
	if r.otherDirectory {
		return
	}
	first := true
	for _, c := range r.board.Conversations {
		if !c.Manual {
			continue
		}
		if first {
			divider()
			ui.Text(tr("手动关联的对话")).Bold().FontSize(14)
			first = false
		}
		ui.Key(c.ID)
		relayLine(30, func() {
			m.icon(c.Platform, 16)
			ui.Text(m.relaySourceName(c)).Grow(1).Ellipsis().EllipsisTooltip(true)
			if ui.Button(tr("解绑")).Small().Outline().Disabled(r.busy).Clicked() {
				details := tr("原文会保留，此项目将不再使用这段对话的记忆。")
				if r.detachClearsDraft(c.ID) {
					details += tr("该对话已用于交接，解绑会清空当前手写稿。")
				}
				m.confirm(tr("解除项目关联？"), details, func() {
					m.relayLoad(map[string]any{"type": "detach", "conversationId": c.ID})
				})
			}
		})
	}
}

func (m *model) relayOrigin(e *relayEntry) {
	if e == nil {
		ui.Text(tr("原文已变化")).Muted().FontSize(12)
		return
	}
	m.icon(e.Source.Platform, 15)
	if ui.Button(fmt.Sprintf(tr("%s · 第 %d 条 ↗"), m.platformName(e.Source.Platform), e.Seq+1)).Small().Ghost().Tooltip(conversationTitle(e.Source.Title)).Clicked() {
		m.relayJump(e)
	}
}

func (m *model) relayChecks() {
	r := &m.relayState
	relayHint(tr("默认隐藏目录、链接、附件名和单独存储的思考过程。交接目标和手写稿也会检查常见凭据。规则可能遗漏，请复核最终文本。"))
	if r.composed == nil {
		return
	}
	c := r.composed.Counts
	ui.Column().FillWidth().Pad(14).Radius(9).Background(ui.PageTheme().Muted).Gap(6).Children(func() {
		ui.Textf(tr("已遮盖 %d 处疑似凭据"), c.Secrets).Bold().FontSize(14)
		ui.Wrap(fmt.Sprintf(tr("识别到 %d 处目录、%d 个链接、%d 处附件、%d 条思考过程。"), c.Paths, c.Links, c.Files, c.Thinking)).FillWidth().FontSize(13)
	})
	for _, stamp := range r.selected {
		e := r.entries[stamp]
		if e == nil {
			continue
		}
		counts := r.composed.Checks[stamp]
		if !r.privacy["paths"] {
			counts.Paths--
		}
		var tags []string
		for _, tag := range []struct {
			n     int
			title string
		}{{counts.Paths, relayPathLabel()}, {counts.Links, tr("链接")}, {counts.Files, tr("附件")}, {counts.Thinking, tr("思考过程")}, {counts.Secrets, tr("疑似凭据已遮盖")}, {counts.Truncated, tr("节选")}} {
			if tag.n > 0 {
				tags = append(tags, tag.title)
			}
		}
		if len(tags) == 0 {
			tags = []string{tr("未识别到敏感信息")}
		}
		ui.Key(stamp)
		relayLine(32, func() {
			m.relayOrigin(e)
			ui.Text(strings.Join(tags, " · ")).FontSize(12).Muted().Ellipsis().EllipsisTooltip(true).Grow(1)
			if ui.Button(tr("移除")).XSmall().Outline().Disabled(r.busy).Clicked() {
				m.relayToggle(stamp)
			}
		})
		divider()
		if r.composed == nil {
			break
		}
	}
}

func (m *model) relayMark(e *relayEntry, kind, summary string) {
	m.relayLoad(map[string]any{"type": "mark", "ref": e.ref(), "kind": kind, "summary": summary})
}

func (m *model) relayEdit(e *relayEntry, p *relayProposal) {
	r := &m.relayState
	r.editFrom, r.editContextID = r.panel, ""
	if r.panel == "context" {
		r.resetContext()
	}
	r.editStamp, r.editKind, r.editSummary, r.proposalID, r.panel = e.Stamp, e.Kind, e.Summary, "", "edit"
	if p != nil {
		r.editKind, r.editSummary, r.proposalID = p.Kind, p.Summary, p.ID
	} else if e.Suggestion.Kind != "" {
		r.editKind, r.editSummary = e.Suggestion.Kind, e.Suggestion.Summary
	} else if e.Kind == "note" {
		r.editKind = "fact"
	}
	if r.editSummary == "" {
		m.relayTool("prepare", []*relayEntry{e})
	}
}

func (m *model) relayEditor() {
	r := &m.relayState
	e := r.entries[r.editStamp]
	if e == nil && (r.busy || r.contextBusy) {
		relayHint(tr("正在读取项目…"))
		return
	}
	if e == nil || e.RetiredBy != "" {
		relayHint(tr("原文已变化或被替代，请返回项目重新选择。"))
		return
	}
	relayLine(32, func() {
		m.relayOrigin(e)
		ui.Text(conversationTitle(e.Source.Title)).Muted().Grow(1).Ellipsis().EllipsisTooltip(true)
		ui.Select(&r.editKind, relayKinds, relayKindName).Width(125).Small().Disabled(r.proposalID != "" || r.busy)
	})
	ui.Scroll().FillWidth().Grow(1).Pad(15).Radius(9).Background(ui.PageTheme().Muted).Scrollbars().Children(func() {
		ui.Wrap(short(e.Content, 2800)).FontSize(14).LineHeight(22).FillWidth()
	})
	ui.Text(tr("记忆摘要")).Bold().FontSize(14)
	ui.TextArea(&r.editSummary, tr("记忆摘要"), tr("填写需要保留的结论"), ui.MaxLength(2000), ui.ShowCount()).FillWidth().Height(168).Disabled(r.writing)
	relayHint(tr("确认后，已接入的 Agent 可读取摘要和出处。请先移除敏感信息。"))
	relayLine(28, func() {
		if e.Summary != "" && r.proposalID == "" {
			if ui.Button(tr("忘记摘要")).Small().Outline().Disabled(r.busy).Clicked() {
				m.confirm(tr("忘记摘要？"), tr("保留原文和进度标记。"), func() { m.relayMark(e, e.Kind, "") })
			}
		}
		ui.Spacer()
		if ui.Button(tr("取消")).Small().Ghost().Disabled(r.writing).Clicked() {
			m.relayBack()
		}
		if ui.Button(tr("确认记忆")).Small().Primary().Disabled(r.busy || strings.TrimSpace(r.editSummary) == "").Clicked() {
			if r.proposalID != "" {
				m.relayLoad(map[string]any{"type": "review", "ids": []string{r.proposalID}, "approve": true, "summary": r.editSummary})
			} else {
				m.relayMark(e, r.editKind, r.editSummary)
			}
		}
	})
}

func relayExcerpt(e *relayEntry) string {
	if e.Summary != "" {
		return e.Summary
	}
	return short(e.Content, 320)
}

func (m *model) relayReplace() {
	r := &m.relayState
	next := r.entries[r.editStamp]
	if next == nil || next.RetiredBy != "" || next.Kind != "decision" {
		relayHint(tr("决定已变化，请重新选择。"))
		return
	}
	ui.Text(tr("当前决定")).Bold()
	ui.Wrap(relayExcerpt(next)).FillWidth().LineHeight(21)
	divider()
	relayHint(tr("选择被替代的旧决定。被替代项仍保留在“含历史”中，可随时恢复。"))
	for _, old := range r.board.Entries {
		if old.Kind != "decision" || old == next || old.RetiredBy != "" {
			continue
		}
		ui.Key(old.Stamp)
		relayLine(30, func() {
			m.relayOrigin(old)
			ui.Text(relayTime(old.CreatedAt, "2006/01/02 15:04")).Muted().FontSize(12)
			ui.Spacer()
			if ui.Button(tr("替代此决定")).Small().Outline().Disabled(r.busy).Clicked() {
				m.relayLoad(map[string]any{"type": "retire", "ref": old.ref(), "replacement": next.ref()})
			}
		})
		ui.Wrap(relayExcerpt(old)).FontSize(13).FillWidth().LineHeight(20)
		divider()
	}
}

func (r *relayState) reviewSelection() (checked, available []string, conflict bool) {
	counts := map[string]int{}
	for _, p := range r.board.Proposals {
		counts[p.Stamp]++
	}
	seen := map[string]bool{}
	for _, p := range r.board.Proposals {
		e := r.entries[p.Stamp]
		valid := e != nil && e.ChangedAt == "" && e.RetiredBy == ""
		if valid && counts[p.Stamp] == 1 && len(available) < 100 {
			available = append(available, p.ID)
		}
		if r.checked[p.ID] {
			conflict = conflict || !valid || seen[p.Stamp]
			seen[p.Stamp] = true
			checked = append(checked, p.ID)
		}
	}
	return
}

func (m *model) relayReview() {
	r := &m.relayState
	if len(r.rules)+len(r.board.Proposals) == 0 {
		ui.Column().FillWidth().PadY(40).Gap(8).Items(ui.Center).Children(func() {
			m.icon("tool:checkmark.circle", 28)
			ui.Text(tr("目前没有待审核建议")).Bold().FontSize(16)
			ui.Text(tr("当前列表中的用户要求和 Agent 提交的候选会显示在这里。")).Muted().FontSize(12)
		})
		return
	}
	relayHint(tr("确认后，接入的Agent可以读取这些摘要。请先核对原文，移除敏感信息。自动提炼的内容可在「上下文」查看。"))
	if len(r.rules) > 0 {
		var rules []map[string]string
		for _, e := range r.rules {
			if r.included[e.Stamp] {
				rule := e.ref()
				rule["summary"] = e.Suggestion.Summary
				rules = append(rules, rule)
			}
		}
		relayLine(34, func() {
			ui.Text(tr("当前列表中的用户要求")).Bold().FontSize(14).Grow(1)
			label := tr("全选")
			if len(rules) > 0 {
				label = tr("取消全选")
			}
			if ui.Button(label).Small().Ghost().Disabled(r.busy).Clicked() {
				for _, e := range r.rules {
					r.included[e.Stamp] = len(rules) == 0
				}
			}
			if ui.Button(fmt.Sprintf(tr("记住 %d 条要求"), len(rules))).Small().Primary().Disabled(r.busy || len(rules) == 0).Clicked() {
				m.relayLoad(map[string]any{"type": "confirmRules", "rules": rules})
			}
		})
		for _, e := range r.rules {
			ui.Key(e.Stamp)
			ui.Column().FillWidth().Gap(5).Children(func() {
				relayLine(28, func() {
					on := r.included[e.Stamp]
					if ui.Checkbox(&on, "").Label(tr("记住用户要求")).Disabled(r.busy).Changed() {
						r.included[e.Stamp] = on
					}
					m.relayOrigin(e)
					ui.Spacer()
					if ui.Button(tr("编辑")).XSmall().Outline().Disabled(r.busy).Clicked() {
						m.relayEdit(e, nil)
					}
				})
				ui.Wrap(e.Suggestion.Summary).FillWidth().FontSize(14).LineHeight(22)
			})
			divider()
		}
	}
	if len(r.board.Proposals) == 0 {
		return
	}
	checked, available, conflict := r.reviewSelection()
	relayLine(34, func() {
		ui.Text(tr("Agent 提交的候选")).Bold().FontSize(14).Grow(1)
		if ui.Button(tr("选中无冲突项")).Small().Ghost().Disabled(r.busy || len(available) == 0).Clicked() {
			r.checked = map[string]bool{}
			for _, id := range available {
				r.checked[id] = true
			}
		}
		disabled := r.busy || len(checked) == 0 || len(checked) > 100
		if ui.Button(tr("忽略所选")).Small().Outline().Disabled(disabled).Clicked() {
			m.relayLoad(map[string]any{"type": "review", "ids": checked, "approve": false})
		}
		if ui.Button(fmt.Sprintf(tr("确认所选 %d 条"), len(checked))).Small().Primary().Disabled(disabled || conflict).Clicked() {
			m.relayLoad(map[string]any{"type": "review", "ids": checked, "approve": true})
		}
	})
	if conflict {
		relayHint(tr("每条原文只能采用一份候选。已有标记或原文变化时，可取消勾选或忽略该候选。"))
	}
	for _, p := range r.board.Proposals {
		e := r.entries[p.Stamp]
		ui.Key(p.ID)
		ui.Column().FillWidth().Gap(5).Children(func() {
			relayLine(28, func() {
				on := r.checked[p.ID]
				if ui.Checkbox(&on, relayKindName(p.Kind)).Disabled(r.busy || !on && len(checked) >= 100).Changed() {
					r.checked[p.ID] = on
				}
				m.relayOrigin(e)
				ui.Spacer()
				if ui.Button(tr("忽略")).XSmall().Ghost().Disabled(r.busy).Clicked() {
					m.relayLoad(map[string]any{"type": "review", "ids": []string{p.ID}, "approve": false})
				}
				if e != nil && (e.ChangedAt != "" || e.RetiredBy != "") {
					ui.Text(tr("原文已有标记")).Muted().FontSize(12)
				} else if e != nil && ui.Button(tr("核对")).XSmall().Outline().Disabled(r.busy).Clicked() {
					m.relayEdit(e, &p)
				}
			})
			ui.Wrap(p.Summary).FontSize(14).LineHeight(22).FillWidth()
		})
		divider()
	}
}

func (r *relayState) memories() ([]*relayEntry, map[string]int) {
	var records []*relayEntry
	counts := map[string]int{}
	for _, e := range r.board.Entries {
		if e.Source.Project != r.project || e.ChangedAt == "" || e.Summary == "" || e.RetiredBy != "" {
			continue
		}
		counts[""]++
		counts[e.Kind]++
		if r.memoryFilter == "" || e.Kind == r.memoryFilter {
			records = append(records, e)
		}
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].ChangedAt > records[j].ChangedAt })
	return records, counts
}

func (m *model) relayOverview() {
	r := &m.relayState
	b := &r.board
	t := ui.PageTheme()
	ui.Row().FillWidth().Pad(16).Gap(24).Radius(9).Background(t.Muted).Children(func() {
		ui.Column().Width(0).Grow(1).Gap(8).Children(func() {
			relayLine(22, func() {
				ui.Text(tr("项目来源")).Bold().FontSize(14)
				ui.Spacer()
				ui.Textf(tr("%d 段对话"), len(b.Conversations)).Muted().FontSize(12)
			})
			if len(b.Stats.Sources) == 0 {
				relayHint(tr("暂无来源统计"))
			}
			for _, s := range b.Stats.Sources {
				relayLine(20, func() {
					m.icon(s.Platform, 16)
					ui.Text(m.platformName(s.Platform)).FontSize(12).Ellipsis().EllipsisTooltip(true).Width(126)
					ui.Progress(float32(s.Conversations) / float32(max(1, len(b.Conversations)))).Grow(1).Height(6)
					ui.Textf("%d", s.Conversations).FontSize(12).Muted()
				})
			}
		})
		ui.Column().Width(0).Grow(1).Gap(10).Children(func() {
			total, peak := 0, 1
			for _, day := range b.Stats.Days {
				total += day.Messages
				peak = max(peak, day.Messages)
			}
			relayLine(22, func() {
				ui.Text(tr("近 7 日活动")).Bold().FontSize(14)
				ui.Spacer()
				ui.Textf(tr("%d 条消息"), total).Muted().FontSize(12)
			})
			if total == 0 {
				relayHint(tr("近 7 日没有新消息"))
				return
			}
			ui.Row().FillWidth().Height(111).Gap(5).Children(func() {
				for _, d := range b.Stats.Days {
					ui.Column().Width(0).Grow(1).FillHeight().Gap(5).Items(ui.Center).Children(func() {
						ui.Spacer()
						ui.Textf("%d", d.Messages).FontSize(11)
						color := t.Info
						if d.Messages == 0 {
							color = t.Border
						}
						ui.Column().Width(20).Height(float32(max(1, d.Messages*62/peak))).Radius(3).Background(color)
						date := d.Day
						if len(date) >= 10 {
							date = strings.ReplaceAll(date[5:], "-", "/")
						}
						ui.Text(date).FontSize(11).Muted()
					})
				}
			})
		})
	})
	relayLine(32, func() {
		title, button := tr("未开启"), tr("连接本机模型")
		if b.Embedding {
			title, button = tr("已开启"), tr("关闭语义检索")
		}
		ui.Text(tr("本机语义检索")).Bold().FontSize(14)
		ui.Text(title).Muted().FontSize(12).Grow(1)
		if ui.Button(button).Small().Outline().Disabled(r.busy || r.project == "").Clicked() {
			m.relayLoad(map[string]any{"type": "embedding", "enabled": !b.Embedding})
		}
	})
	relayHint(tr("仅用于本项目。请先在 127.0.0.1:43651 运行可信的 local-embed 模型（1024 维）。桌面检索会传入查询与脱敏片段，MCP 仅传查询和已确认摘要。离线时自动使用关键词。"))
	divider()
	records, counts := r.memories()
	relayLine(34, func() {
		ui.Text(tr("已确认记忆")).Bold().FontSize(14).Grow(1)
		kinds := []string{""}
		for _, kind := range relayKinds {
			if counts[kind] > 0 || r.memoryFilter == kind {
				kinds = append(kinds, kind)
			}
		}
		if ui.Select(&r.memoryFilter, kinds, func(kind string) string {
			title := relayKindName(kind)
			if kind == "" {
				title = tr("全部记忆")
			}
			return fmt.Sprintf("%s · %d", title, counts[kind])
		}).Width(165).Small().Changed() {
			r.memoryPage = 0
			records, _ = r.memories()
		}
	})
	if len(records) == 0 {
		if counts[""] > 0 {
			relayHint(tr("此类型暂无记忆，请切换到「全部记忆」。"))
		} else {
			relayHint(tr("在项目动态中点击「记住」或建议标签，核对原文并确认摘要后会显示在这里。"))
		}
		return
	}
	r.memoryPage = min(r.memoryPage, (len(records)-1)/relayPageSize)
	if len(records) > relayPageSize {
		m.relayPager(&r.memoryPage, len(records), false)
	}
	start := r.memoryPage * relayPageSize
	for _, e := range records[start:min(len(records), start+relayPageSize)] {
		ui.Key(e.Stamp)
		ui.Column().FillWidth().Gap(7).Children(func() {
			relayLine(28, func() {
				m.relayOrigin(e)
				ui.Text(relayKindName(e.Kind) + " · " + relayTime(e.ChangedAt, "2006/01/02 15:04")).FontSize(12).Muted().Grow(1)
				if e.Kind == "skill" && ui.Button(tr("导出技能")).XSmall().Outline().Disabled(r.busy).Clicked() {
					m.relayTool("skill", []*relayEntry{e})
				}
				if ui.Button(tr("编辑记忆")).XSmall().Ghost().Disabled(r.busy).Clicked() {
					m.relayEdit(e, nil)
				}
			})
			ui.Wrap(e.Masked).FillWidth().FontSize(14).LineHeight(21)
		})
		divider()
	}
}
