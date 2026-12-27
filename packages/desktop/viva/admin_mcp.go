package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
)

type adminClient struct {
	ID, Name, ConfigPath, SkillPath, Format, DefaultTransport string
	HTTPURL                                                   string
	Installed, SkillInstalled                                 bool
	HTTPConfig, StdioConfig, ProjectConfig                    json.RawMessage
}
type adminClientConfig struct {
	Exists       bool
	MCPEntryPath string
	Clients      map[string]adminClient
}
type adminConfigChange struct {
	OK, DryRun, Removed, SkillInstalled, SkillRemoved bool
	Target, TargetPath, BackupPath, SkillPath         string
}
type adminEvidence struct {
	ConversationID, Platform, Title, SourceRef, UpdatedAt, Excerpt string
	SeqStart, SeqEnd, Tokens                                       int
	Score                                                          float64
}
type adminRecall struct {
	ProcessID, FormattedText                          string
	TotalCandidates, ReturnedRegions, DeliveredTokens int
	HasMore                                           bool
	Regions                                           []adminEvidence
}
type adminAudit struct {
	ID, CallerID, Query, Status, CreatedAt, ProcessID string
	Alternatives                                      []string
	HitCount, DeliveredTokens                         int
	Evidence                                          []adminEvidence
}
type adminMCP struct {
	config                          adminClientConfig
	targets, platforms              []string
	tab, target, transport, backup  string
	skill, basic, raw               bool
	query, alternatives, platform   string
	budget, batch, activityID       int
	evidenceID                      int
	result                          adminRecall
	capturedAt, rawSearch, expanded string
	activities                      []adminAudit
}

func (m *model) loadAdminMCP() {
	s := &m.adminState.mcp
	if s.tab == "" {
		s.tab = "客户端"
	}
	s.platforms = []string{""}
	for _, p := range m.platforms {
		s.platforms = append(s.platforms, p.ID)
	}
	var config adminClientConfig
	m.adminRead("/api/mcp-config", &config, func() {
		s.config = config
		s.targets = nil
		for _, id := range []string{"antigravity", "codex", "claude_code", "claude", "cursor", "deepseek_harness", "workbuddy", "zcode"} {
			if _, ok := config.Clients[id]; ok {
				s.targets = append(s.targets, id)
			}
		}
		if !slices.Contains(s.targets, s.target) && len(s.targets) > 0 {
			s.target = s.targets[0]
			s.transport = ""
		}
	})
	if s.tab == "取用记录" {
		m.loadAdminActivity()
	}
}

func (m *model) loadAdminActivity() {
	s := &m.adminState.mcp
	s.activityID++
	id := s.activityID
	var result struct{ Items []adminAudit }
	m.adminRead("/api/recall/activity?limit=50", &result, func() {
		if id == s.activityID {
			s.activities = result.Items
		}
	})
}

func (m *model) mcpPage() {
	s := &m.adminState.mcp
	switch s.tab {
	case "检索试跑":
		m.adminPlayground()
	case "取用记录":
		m.adminActivity()
	default:
		if len(s.targets) == 0 {
			if s.config.Clients == nil {
				adminHint(tr("正在读取客户端配置…"))
			} else {
				m.adminEmpty("tool:list.bullet", tr("暂无可用客户端"), tr("点按刷新重新读取本机客户端配置。"))
			}
			return
		}
		m.adminClients()
	}
}

// 服务提供按客户端生成的片段。TOML 和 YAML 为字符串，JSON 保留原字段结构。
func adminSnippet(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, raw, "", "  ") != nil {
		return ""
	}
	return pretty.String()
}

func adminDefaultTransport(strict bool, client adminClient) string {
	if strict || client.DefaultTransport == "stdio" {
		return "stdio"
	}
	return "http"
}

func (m *model) adminClients() {
	a := &m.adminState
	s := &a.mcp
	busy := a.busy != ""
	adminGroup(tr("客户端与连接方式"), func() {
		adminLine(func() {
			m.icon(s.target, 20)
			if ui.Select(&s.target, s.targets, func(id string) string { return s.config.Clients[id].Name }).Width(205).Small().Height(28).Disabled(busy).Changed() {
				s.transport = ""
				s.backup = ""
			}
			c := s.config.Clients[s.target]
			if c.Installed {
				adminStatus(tr("已配置"), true)
			} else {
				adminStatus(tr("未接入"), false)
			}
			ui.Spacer()
			if s.transport == "" {
				s.transport = adminDefaultTransport(a.config.RequirePairingToken, c)
			}
			if ui.Choice(&s.transport, []string{"http", "stdio", "project"}, func(value string) string {
				if value == "project" {
					return tr("项目Stdio")
				}
				if value == "http" {
					return "Streamable HTTP"
				}
				return "Stdio"
			}).Width(334).Height(28).FontSize(12).Disabled(busy).Changed() {
				s.backup = ""
			}
		})
		c := s.config.Clients[s.target]
		if s.transport == "http" {
			note := tr("浏览器来源始终需要配对。")
			if a.config.RequirePairingToken {
				note = tr("严格配对已开启，所有 HTTP 客户端都需要令牌。")
			}
			adminHint(note + tr("配置不含令牌。请在可信客户端单独设置 Authorization 请求头，值为 Bearer、一个空格及数据目录中 auth-token 文件的内容。不支持请求头时请选择 Stdio。"))
		} else if !s.config.Exists {
			adminHint(tr("未找到 Stdio 服务入口，请检查应用文件。"))
		} else if s.transport == "project" {
			adminHint(tr("仅提供启动目录的6个项目工具。请从项目根目录启动，每次换项目重新连接。若要限制第三方访问，请在项目上下文签发HTTP项目密钥。"))
		} else if c.Installed {
			adminHint(tr("客户端直接启动内置服务。旧配置若使用 node 命令，请点「预览并写入…」更新，再重启客户端。"))
		} else {
			adminHint(tr("客户端直接启动内置服务，严格配对不影响 Stdio。"))
		}
		divider()
		adminLine(func() {
			title := tr("配置文件")
			if c.Format != "" {
				title += "  ·  " + strings.ToUpper(c.Format)
			}
			adminCaption(title, c.ConfigPath)
			if ui.Button(tr("复制路径")).Small().Height(28).Ghost().Clicked() {
				m.adminCopy(c.ConfigPath)
			}
		})
		adminLine(func() {
			label := tr("同时管理 memodock-recall 技能")
			if c.SkillInstalled {
				label += tr("  ·  已安装")
			}
			adminCaption(label, c.SkillPath)
			ui.Switch(&s.skill, "").Label(tr("管理技能")).Disabled(busy)
		})
		divider()
		adminLine(func() {
			ui.Text(tr("写入前可核对目标路径，已有配置会先备份。")).Width(0).Grow(1).FontSize(12).Muted().Ellipsis().EllipsisTooltip(true)
			if ui.Button(tr("移除配置…")).Small().Height(28).DangerOutline().Disabled(busy || (!c.Installed && !(c.SkillInstalled && s.skill))).Clicked() {
				m.adminClientChange(true)
			}
			if ui.Button(tr("预览并写入…")).Small().Height(28).Primary().Disabled(busy || (s.transport != "http" && !s.config.Exists)).Clicked() {
				m.adminClientChange(false)
			}
		})
		if s.backup != "" {
			adminHint(tr("原配置备份  ") + s.backup)
		}
	})
	c := s.config.Clients[s.target]
	raw, endpoint := c.HTTPConfig, c.HTTPURL
	title := tr("HTTP 地址")
	if s.transport != "http" {
		raw, endpoint = c.StdioConfig, s.config.MCPEntryPath
		if s.transport == "project" {
			raw = c.ProjectConfig
		}
		title = tr("Stdio 服务入口")
	}
	snippet := adminSnippet(raw)
	adminGroup(tr("手动配置"), func() {
		adminLine(func() {
			adminCaption(title, endpoint)
			if endpoint != "" && ui.Button(tr("复制地址")).Small().Height(28).Ghost().Clicked() {
				m.adminCopy(endpoint)
			}
			if ui.Button(tr("复制配置")).Small().Height(28).Outline().Disabled(snippet == "").Clicked() {
				m.adminCopy(snippet)
			}
		})
		if snippet == "" {
			m.adminEmpty("tool:doc.on.doc", tr("暂时没有配置片段"), tr("请检查客户端和连接方式后刷新。"))
		} else {
			ui.Column().FillWidth().Pad(12).Background(ui.PageTheme().Muted).Radius(7).Children(func() {
				ui.Wrap(snippet).FillWidth().Mono().FontSize(12).LineHeight(18)
			})
		}
		adminHint(tr("配置片段只包含 MemoDock。修改后请在客户端重新加载 MCP。"))
	})
}

func adminInstallBody(target, transport string, skill, remove, preview bool) map[string]any {
	body := map[string]any{"target": target, "dryRun": preview}
	if remove {
		body["removeSkill"] = skill
	} else {
		body["transport"] = transport
		body["installSkill"] = skill
	}
	return body
}

// 预览时不保留客户端现有配置正文。只展示即将写入或移除的路径，避免泄露其他服务的密钥。
func (m *model) adminClientChange(remove bool) {
	s := &m.adminState.mcp
	target, transport, skill := s.target, s.transport, s.skill
	name := s.config.Clients[target].Name
	path, verb := "/api/mcp/install", tr("写入")
	if remove {
		path, verb = "/api/mcp/uninstall", tr("移除")
	}
	valid := func() bool {
		return m.pane == "mcp" && s.tab == "客户端" && s.target == target && s.transport == transport && s.skill == skill
	}
	var preview adminConfigChange
	m.adminAction(tr("正在检查目标文件"), path, adminInstallBody(target, transport, skill, remove, true), &preview, func() {
		if !valid() {
			return
		}
		if !preview.OK || !preview.DryRun || preview.Target != target || preview.TargetPath == "" {
			m.notice(tr("预览失败，未改动客户端"))
			return
		}
		details := preview.TargetPath + tr("\n仅") + verb + tr(" MemoDock 条目，现有配置会先备份。")
		if !remove {
			details += tr("\n连接方式  ") + strings.ToUpper(transport)
		}
		if skill && preview.SkillPath != "" {
			details += tr("\n同时") + verb + tr("技能  ") + preview.SkillPath
		}
		m.confirm(tr("确认")+verb+" "+name+tr(" 的 MCP 配置？"), details, func() {
			if !valid() {
				return
			}
			var result adminConfigChange
			m.adminAction(tr("正在")+verb+tr("配置"), path, adminInstallBody(target, transport, skill, remove, false), &result, func() {
				if !result.OK || result.DryRun {
					m.notice(tr("客户端未确认变更，请刷新检查"))
					return
				}
				note := tr("已") + verb + " " + name + tr(" 的配置")
				if remove && !result.Removed {
					note = tr("没有可移除的配置条目")
				}
				if result.SkillInstalled {
					note += tr(" · 已安装技能")
				}
				if result.SkillRemoved {
					note += tr(" · 已移除技能")
				}
				if s.target == target {
					s.backup = result.BackupPath
				}
				m.notice(note)
				if m.pane == "mcp" {
					m.loadAdminMCP()
				}
			})
		})
	})
}

func adminAlternatives(text string) []string {
	out := []string{}
	for _, part := range strings.FieldsFunc(text, func(c rune) bool { return c == ',' || c == '，' || c == '\n' }) {
		if term := strings.TrimSpace(part); term != "" {
			out = append(out, term)
		}
		if len(out) == 8 {
			break
		}
	}
	return out
}

func (s *adminMCP) clearResults() {
	s.evidenceID++
	s.batch = 0
	s.result = adminRecall{}
	s.raw = false
	s.rawSearch = ""
	s.capturedAt = ""
}

func (m *model) runAdminSearch(next bool) {
	s := &m.adminState.mcp
	query := strings.TrimSpace(s.query)
	if query == "" {
		m.notice(tr("请先输入检索词"))
		return
	}
	s.evidenceID++
	body := map[string]any{"query": query}
	if s.basic {
		body["platform"] = s.platform
		body["limit"] = 6
		var result json.RawMessage
		m.adminAction(tr("正在检索"), "/api/mcp/test-search", body, &result, func() {
			s.rawSearch = adminSnippet(result)
		})
		return
	}
	body["alternatives"] = adminAlternatives(s.alternatives)
	body["callerId"] = "desktop-playground"
	body["globalBudget"] = s.budget
	if s.platform != "" {
		body["platforms"] = []string{s.platform}
	}
	batch := 1
	if next {
		if !s.result.HasMore || s.result.ProcessID == "" {
			return
		}
		body["processId"] = s.result.ProcessID
		batch = s.batch + 1
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	var result adminRecall
	m.adminAction(tr("正在召回"), "/api/recall", body, &result, func() {
		s.result = result
		s.capturedAt = stamp
		s.batch = batch
		s.raw = false
		if m.pane == "mcp" && s.tab == "取用记录" {
			m.loadAdminActivity()
		}
	})
}

func (m *model) adminPlayground() {
	s := &m.adminState.mcp
	busy := m.adminState.busy != ""
	adminGroup(tr("检索条件"), func() {
		changed := false
		adminLine(func() {
			changed = ui.Choice(&s.basic, []bool{false, true}, func(b bool) string {
				if b {
					return tr("关键词检索")
				}
				return tr("原文召回")
			}).Width(220).Height(28).FontSize(12).Disabled(busy).Changed()
			ui.Spacer()
			if ui.Select(&s.platform, s.platforms, func(id string) string {
				if id == "" {
					return tr("全部来源")
				}
				return m.sourceLabel(id)
			}).Width(224).Small().Height(28).Disabled(busy).Changed() {
				changed = true
			}
			if !s.basic && ui.Select(&s.budget, []int{4800, 9600, 16000}, func(n int) string { return fmt.Sprintf("%d tokens", n) }).Width(134).Small().Height(28).Disabled(busy).Changed() {
				changed = true
			}
		})
		var submitted bool
		adminLine(func() {
			field := ui.TextField(&s.query, tr("检索词"), tr("输入关键词或完整问题")).Width(0).Grow(1).Height(28).Disabled(busy)
			if field.Changed() {
				changed = true
			}
			submitted = ui.Button(tr("试跑")).Small().Height(28).Width(72).Primary().Disabled(busy).Clicked() || field.Submitted()
		})
		if !s.basic && ui.TextField(&s.alternatives, tr("相关词"), tr("可选，用逗号分隔，最多 8 个相关词")).FillWidth().Height(28).Disabled(busy).Changed() {
			changed = true
		}
		if changed {
			s.clearResults()
		}
		if submitted {
			m.runAdminSearch(false)
		}
	})
	if s.basic {
		if s.rawSearch != "" {
			m.adminRaw(tr("关键词检索结果"), s.rawSearch)
		} else {
			m.adminEmpty("tool:magnifyingglass", tr("按关键词查找对话"), tr("输入词语后点按试跑，查看最多 6 条匹配结果。"))
		}
		return
	}
	if s.batch == 0 {
		m.adminEmpty("tool:magnifyingglass", tr("预览 AI 能取用的原文"), tr("输入问题后点按试跑。结果按预算分批返回，可在取用记录中查看调用方和证据。"))
		return
	}
	r := &s.result
	adminGroup(fmt.Sprintf(tr("第 %d 批 · %d 个候选 · %d 段 · %d tokens"), s.batch, r.TotalCandidates, r.ReturnedRegions, r.DeliveredTokens), func() {
		if r.ProcessID != "" {
			adminHint(tr("召回批次标识  ") + r.ProcessID)
		}
		if len(r.Regions) == 0 {
			m.adminEmpty("tool:magnifyingglass", tr("本批没有新片段"), tr("试试更换检索词或切换来源。"))
		}
		for _, evidence := range r.Regions {
			m.adminEvidenceLine(evidence, s.capturedAt)
		}
		adminLine(func() {
			ui.Switch(&s.raw, tr("显示完整返回文本"))
			ui.Spacer()
			if r.HasMore && ui.Button(tr("查看下一批")).Small().Height(28).Outline().Disabled(busy).Clicked() {
				m.runAdminSearch(true)
			}
		})
	})
	if s.raw {
		m.adminRaw(tr("返回给 AI 的原文"), r.FormattedText)
	}
}

func (m *model) adminRaw(title, text string) {
	adminGroup(title, func() {
		ui.Row().FillWidth().Children(func() {
			ui.Spacer()
			if ui.Button(tr("复制全文")).Small().Height(28).Outline().Clicked() {
				m.adminCopy(text)
			}
		})
		ui.Wrap(text).FillWidth().Mono().FontSize(12).LineHeight(18)
	})
}

func (m *model) adminActivity() {
	s := &m.adminState.mcp
	adminGroup(tr("最近 50 次召回"), func() {
		adminHint(tr("这里记录本机服务返回的内容，无法确认客户端是否已经读取。"))
		if len(s.activities) == 0 {
			m.adminEmpty("tool:list.bullet", tr("暂无取用记录"), tr("在「检索试跑」中使用原文召回后，可在这里查看结果。"))
		}
		for i, entry := range s.activities {
			if i > 0 {
				divider()
			}
			ui.Key(entry.ID)
			adminLine(func() {
				title := strings.Join(strings.Fields(entry.Query), " ")
				if title == "" {
					title = tr("按时间或来源浏览")
				}
				note := fmt.Sprintf(tr("%s  ·  %s  ·  %d 段  ·  %d tokens"), adminDate(entry.CreatedAt), entry.CallerID, entry.HitCount, entry.DeliveredTokens)
				adminCaption(title, note)
				status := entry.Status
				switch status {
				case "ok":
					status = tr("已返回")
				case "empty":
					status = tr("未匹配")
				case "exhausted":
					status = tr("已取完")
				}
				if status != "" {
					adminStatus(status, entry.Status == "ok")
				}
				label := tr("查看证据")
				if s.expanded == entry.ID {
					label = tr("收起")
				}
				if ui.Button(label).Small().Height(28).Ghost().Clicked() {
					if s.expanded == entry.ID {
						s.expanded = ""
					} else {
						s.expanded = entry.ID
					}
				}
			})
			if s.expanded == entry.ID {
				adminHint(entry.Query)
				if entry.ProcessID != "" {
					adminHint(tr("召回批次标识  ") + entry.ProcessID)
				}
				if len(entry.Alternatives) > 0 {
					adminHint(tr("相关词  ") + strings.Join(entry.Alternatives, "、"))
				}
				if len(entry.Evidence) == 0 {
					adminHint(tr("没有返回可定位的证据。"))
				}
				for _, e := range entry.Evidence {
					m.adminEvidenceLine(e, entry.CreatedAt)
				}
			}
		}
	})
}

func (m *model) adminEvidenceLine(e adminEvidence, captured string) {
	ui.Key(fmt.Sprintf("%s/%d/%s", e.ConversationID, e.SeqStart, e.SourceRef))
	ui.Column().FillWidth().PadX(12).PadY(10).Gap(7).Radius(8).Background(ui.PageTheme().Muted).Children(func() {
		adminLine(func() {
			m.icon(e.Platform, 16)
			label := fmt.Sprintf(tr("第 %d 条"), e.SeqStart+1)
			if e.SeqEnd != e.SeqStart {
				label = fmt.Sprintf(tr("第 %d–%d 条"), e.SeqStart+1, e.SeqEnd+1)
			}
			adminCaption(conversationTitle(e.Title), fmt.Sprintf(tr("%s  ·  %s  ·  %d tokens  ·  相关度 %.2f"), m.platformName(e.Platform), label, e.Tokens, e.Score))
			if ui.Button(tr("定位原文")).Small().Height(28).Outline().Clicked() {
				m.openAdminEvidence(e, captured)
			}
		})
		if e.Excerpt != "" {
			ui.Wrap(e.Excerpt).FillWidth().FontSize(13).LineHeight(20)
		}
	})
}

// 重新同步后旧序号可能指向另一条消息。只有版本与整个区间都能核对时，才允许按原序号定位。
func adminEvidenceMatches(src detail, e adminEvidence, captured string) bool {
	synced, e1 := time.Parse(time.RFC3339, src.SyncedAt)
	snapshot, e2 := time.Parse(time.RFC3339, captured)
	if e1 != nil || e2 != nil || synced.After(snapshot) || src.ID != e.ConversationID || (e.UpdatedAt != "" && e.UpdatedAt != src.UpdatedAt) {
		return false
	}
	if e.SeqStart < 0 || e.SeqEnd < e.SeqStart {
		return false
	}
	first := slices.IndexFunc(src.Messages, func(msg message) bool { return msg.Seq == e.SeqStart })
	if first < 0 || e.SeqEnd-e.SeqStart >= len(src.Messages)-first {
		return false
	}
	for offset := 1; offset <= e.SeqEnd-e.SeqStart; offset++ {
		if src.Messages[first+offset].Seq != e.SeqStart+offset {
			return false
		}
	}
	return true
}
func (m *model) openAdminEvidence(e adminEvidence, captured string) {
	s := &m.adminState.mcp
	s.evidenceID++
	tab, id := s.tab, s.evidenceID
	var result struct{ Conversation detail }
	m.adminRead("/api/conversations/"+url.PathEscape(e.ConversationID), &result, func() {
		if s.tab != tab || s.evidenceID != id {
			return
		}
		if !adminEvidenceMatches(result.Conversation, e, captured) {
			m.notice(tr("对话已更新或原文范围不完整，请重新检索"))
			return
		}
		m.showLoadedMessage(result.Conversation, e.SeqStart)
	})
}
