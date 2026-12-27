package main

import (
	"encoding/json"
	"fmt"
	"memodock/desktop/backend"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
)

const relayBatch = 80
const relayPageSize = 20

var relayKinds = []string{"decision", "verified", "pending", "next", "fact", "rule", "skill", "note"}
var relayLabels = map[string]string{"decision": "已决定", "verified": "已验证", "pending": "待验证", "next": "下一步", "fact": "项目事实", "rule": "经验规则", "skill": "操作步骤", "note": "原文"}

type relayConversation struct {
	ID, Title, Platform, Project string
	Manual, Imported             bool
}

type relayEntry struct {
	ID, ConversationID, Content, Role, CreatedAt       string
	Stamp, Kind, Summary, Masked, RetiredBy, ChangedAt string
	Seq, Fresh                                         int
	Source                                             relayConversation
	Suggestion                                         struct{ Kind, Summary string }
}

func (e *relayEntry) ref() map[string]string { return map[string]string{"id": e.ID, "stamp": e.Stamp} }

func (e *relayEntry) date() string {
	if e.ChangedAt != "" {
		return e.ChangedAt
	}
	return e.CreatedAt
}

type relayProposal struct{ ID, Stamp, Kind, Summary string }
type relayBoard struct {
	Project, FolderScope string
	Projects             []struct {
		Key   string
		Count int
	}
	Conversations, Loose []relayConversation
	Entries              []*relayEntry
	Snapshots            []struct {
		ID, Count       int
		Goal, CreatedAt string
	}
	Saved              []struct{ Stamp string }
	Recent             []string
	Proposals          []relayProposal
	HasMore, Embedding bool
	Invalid            int
	Search             struct {
		Query    string
		Order    []string
		Fallback bool
	}
	Stats struct {
		Days []struct {
			Day      string
			Messages int
		}
		Sources []struct {
			Platform      string
			Conversations int
		}
	}
}

type relayCounts struct{ Paths, Files, Thinking, Links, Secrets, Truncated int }
type relayOutput struct {
	Value      string
	Counts     relayCounts
	Checks     map[string]relayCounts
	Origins    map[int]string
	Lines      []string
	DraftFiles []string
}

type relayState struct {
	device                                          *devicePanel
	context                                         backend.ProjectContext
	contextTab                                      string
	contextPage                                     int
	contextBusy                                     bool
	board                                           relayBoard
	entries                                         map[string]*relayEntry
	items, rules                                    []*relayEntry
	selected, selectedIDs                           []string
	project, query, filter, tab, panel, goal, draft string
	draftBase, reviewDraft, savedGoal               string
	draftFiles                                      []string
	privacy                                         map[string]bool
	manual, hasDraft                                bool
	composed                                        *relayOutput
	read                                            int64
	revision, composeRevision, outputRevision       int
	delay, composeDelay                             func()
	busy, writing, refining, dirty                  bool
	page, limit, memoryPage                         int
	target                                          *relayEntry
	errorText                                       string
	directory, looseID, linkQuery, memoryFilter     string
	otherDirectory                                  bool
	editStamp, editKind, editSummary, proposalID    string
	editFrom, editContextID                         string
	checked, included                               map[string]bool
	output                                          relayOutput
	selectedSkill, skillVersion                     string
}

func (m *model) relayLeave() {
	r := &m.relayState
	m.closeDevice()
	m.relayCancel()
	r.outputRevision++
	r.composeRevision++
	if r.composeDelay != nil {
		r.composeDelay()
		r.composeDelay = nil
	}
	r.board = relayBoard{}
	r.resetContext()
	r.entries, r.items, r.rules, r.composed = nil, nil, nil, nil
	if r.panel == "skill" || r.panel == "digest" {
		r.panel = ""
		r.output = relayOutput{}
	}
	if !r.writing {
		m.releaseRelayBoard()
	}
}

func (m *model) releaseRelayBoard() {
	m.backend("relayNative", []any{map[string]any{"type": "leave"}}, nil, nil)
}

func (m *model) relayEnter() {
	r := &m.relayState
	// 查看邀请期间固定目标项目，接收首个项目后也要先显示结果，再刷新项目列表。
	if r.device != nil {
		r.dirty = true
		return
	}
	if r.limit == 0 {
		r.limit = relayBatch
	}
	m.relayLoad(map[string]any{"type": "read"})
}

func (m *model) relayChanged() {
	r := &m.relayState
	if m.pane != "relay" {
		return
	}
	if r.busy || r.refining || r.delay != nil {
		r.dirty = true
		return
	}
	m.relayEnter()
}

func (m *model) relayAdd(conversationID string, seq int) {
	r := &m.relayState
	if r.writing {
		m.notice(tr("正在保存项目，请稍后再试"))
		return
	}
	if m.reader.ID != conversationID || seq < 0 || seq >= len(m.reader.Messages) {
		m.notice(tr("原文已变化，请重新选择"))
		return
	}
	msg := m.reader.Messages[seq]
	selectEntry := func() {
		r.target = &relayEntry{ID: msg.ID, ConversationID: conversationID, Content: msg.Content, Role: msg.Role, Seq: seq}
		r.query, r.filter, r.panel, r.tab = "", "", "", "全部"
		r.page, r.limit = 0, relayBatch
		m.openView("relay", "")
	}
	m.relayGuardDraft(tr("加入原文会清空当前手写稿。"), selectEntry)
}

func (m *model) relayJump(e *relayEntry) {
	if e == nil {
		return
	}
	r := &m.relayState
	r.outputRevision++
	rev, output, panel := r.revision, r.outputRevision, r.panel
	var data struct{ Conversation detail }
	m.api("GET", "/api/conversations/"+url.PathEscape(e.ConversationID), nil, &data, func(err error) {
		if m.pane != "relay" || rev != r.revision || output != r.outputRevision || panel != r.panel {
			return
		}
		if err != nil {
			m.fail(err)
			return
		}
		d := data.Conversation
		if !e.matches(d) {
			m.notice(tr("原文已变化，请刷新项目后重新定位"))
			return
		}
		m.showLoadedMessage(d, e.Seq)
	})
}

func (e *relayEntry) matches(d detail) bool {
	if d.ID != e.ConversationID || e.Seq < 0 || e.Seq >= len(d.Messages) {
		return false
	}
	msg := d.Messages[e.Seq]
	return msg.Seq == e.Seq && msg.ID == e.ID && msg.Role == e.Role && msg.Content == e.Content
}

func (m *model) relayCancel() {
	r := &m.relayState
	if r.writing {
		return
	}
	r.revision++
	if r.delay != nil {
		r.delay()
		r.delay = nil
	}
	if r.read != 0 {
		m.invoke(-3, "cancelRelaySearch", r.read)
		r.read = 0
	}
	r.busy, r.refining = false, false
}

func (m *model) relaySearch() {
	r := &m.relayState
	if r.writing {
		r.dirty = true
		return
	}
	m.relayCancel()
	r.page, r.limit = 0, relayBatch
	r.busy = true
	r.delay = m.application.PostAfter(240*time.Millisecond, func() {
		r.delay = nil
		m.relayEnter()
	})
}

func (m *model) relayLoad(req map[string]any) {
	if relayChangesMemory(req) {
		m.relayGuardDraft(tr("更新记忆后会重新生成交接稿，清空当前手写稿。"), func() { m.relayRequest(req) })
		return
	}
	m.relayRequest(req)
}

func relayChangesMemory(req map[string]any) bool {
	switch req["type"] {
	case "mark", "retire", "confirmRules":
		return true
	case "review":
		return req["approve"] == true
	}
	return false
}

// 同一时间只提交一次写入。键入新查询可取消旧读取，已提交的标记和审核要等后端确认。
func (m *model) relayRequest(req map[string]any) {
	r := &m.relayState
	op := req["type"].(string)
	if r.writing {
		if op == "read" {
			r.dirty = true
		}
		return
	}
	m.relayCancel()
	r.busy, r.writing, r.dirty, r.errorText = true, op != "read", false, ""
	rev := r.revision
	if _, ok := req["project"]; !ok {
		req["project"] = r.project
	}
	restore := req["project"] != r.project || req["snapshot"] != nil || r.privacy == nil
	req["limit"], req["query"], req["conversationIdFilter"] = r.limit, r.query, r.filter
	req["includeRecent"] = true
	if restore {
		req["limit"], req["query"], req["conversationIdFilter"] = relayBatch, "", ""
	}
	if r.target != nil && (op == "read" || op == "attach" && r.target.ConversationID == req["conversationId"]) {
		req["focusId"] = r.target.ID
	}
	ids := r.selectedIDs
	if r.target != nil {
		ids = append([]string{r.target.ID}, ids...)
	}
	req["include"] = ids
	var preview func(json.RawMessage)
	if op == "read" && !restore && r.target == nil && strings.TrimSpace(r.query) != "" {
		preview = func(raw json.RawMessage) {
			if rev != r.revision || m.pane != "relay" {
				return
			}
			var b relayBoard
			if json.Unmarshal(raw, &b) != nil || b.Project != r.project {
				return
			}
			r.busy, r.refining = false, true
			m.relayApply(b, req, false)
		}
	}
	id := m.backend("relay", []any{req}, preview, func(raw json.RawMessage, err error) {
		if rev != r.revision {
			return
		}
		r.busy, r.writing, r.refining, r.read = false, false, false, 0
		if m.pane != "relay" {
			// 写入不能取消，等其返回最终快照后再释放后端缓存。
			if op != "read" {
				m.releaseRelayBoard()
			}
			return
		}
		var b relayBoard
		if err == nil {
			err = json.Unmarshal(raw, &b)
		}
		if err != nil {
			r.errorText = err.Error()
		} else {
			m.relayApply(b, req, restore)
		}
		if r.dirty || err == nil && op != "read" && b.Embedding && strings.TrimSpace(r.query) != "" {
			m.relayEnter()
		}
	})
	if op == "read" && r.busy {
		r.read = id
	}
}

func (m *model) relayApply(b relayBoard, req map[string]any, restore bool) {
	r := &m.relayState
	op := req["type"].(string)
	// 解绑后的快照已经没有对应原文，沿用确认时的选区判断，避免误删同时被同步影响的手写稿。
	detachID, _ := req["conversationId"].(string)
	discardDraft := op == "detach" && r.detachClearsDraft(detachID)
	r.board = b
	r.entries = make(map[string]*relayEntry, len(b.Entries))
	for _, e := range b.Entries {
		if e.Source.Project == b.Project {
			r.entries[e.Stamp] = e
		}
	}
	if restore || r.project != b.Project {
		r.resetContext()
		r.contextTab, r.contextPage, r.editFrom, r.editContextID = "", 0, "", ""
		r.project = b.Project
		r.goal, r.query, r.filter, r.tab, r.panel, r.memoryFilter = "", "", "", "全部", "", ""
		r.looseID, r.directory, r.linkQuery, r.otherDirectory = "", "", "", false
		r.privacy = map[string]bool{"paths": false, "links": false, "thinking": false, "files": false, "sources": true}
		r.page, r.limit, r.memoryPage = 0, relayBatch, 0
		r.clearDraft()
		r.selected = nil
		if len(b.Snapshots) > 0 {
			r.goal = b.Snapshots[0].Goal
			for _, s := range b.Snapshots {
				if s.ID == req["snapshot"] {
					r.goal = s.Goal
				}
			}
			for _, s := range b.Saved {
				r.selected = append(r.selected, s.Stamp)
			}
		} else {
			r.selected = b.Recent
		}
		r.savedGoal = r.goal
	}
	if op != "read" && op != "embedding" {
		if r.panel == "edit" {
			m.relayBack()
		} else {
			r.panel = ""
		}
		r.looseID, r.directory, r.otherDirectory = "", "", false
		if op == "save" {
			r.savedGoal, _ = req["goal"].(string)
			r.tab = "全部"
			m.notice(tr("进度已保存在本机，可从进度记录恢复"))
		} else if op == "confirmRules" {
			m.notice(tr("已确认用户要求"))
		}
		if relayChangesMemory(req) {
			r.clearDraft()
		}
	}
	if r.filter != "" && !slices.ContainsFunc(b.Conversations, func(c relayConversation) bool { return c.ID == r.filter }) {
		r.filter = ""
		r.dirty = true
	}
	n := len(r.selected)
	r.selected = slices.DeleteFunc(r.selected, func(s string) bool { e := r.entries[s]; return e == nil || e.RetiredBy != "" })
	if n != len(r.selected) {
		// 更换原文、更新记忆和解绑有独立确认。其他操作返回的快照只能移除失效引用，不能覆盖手写内容。
		if r.reviewDraft == "" {
			if !discardDraft && r.editedDraft() && r.draft != "" {
				r.reviewDraft, r.draft, r.draftBase = r.draft, "", ""
				r.manual, r.hasDraft = false, false
			} else {
				r.clearDraft()
			}
		}
		if r.panel == "privacy" {
			m.relayBack()
		}
		m.notice(tr("已排除被替代、失效或已解绑的原文"))
	}
	var focused string
	if target := r.target; target != nil && req["focusId"] == target.ID {
		if slices.ContainsFunc(b.Loose, func(c relayConversation) bool { return c.ID == target.ConversationID }) {
			r.looseID, r.panel, r.linkQuery = target.ConversationID, "links", ""
		} else {
			for _, e := range b.Entries {
				if e.Source.Project == r.project && e.ConversationID == target.ConversationID && e.ID == target.ID && e.Seq == target.Seq &&
					e.Content == target.Content && e.Role == target.Role && e.RetiredBy == "" {
					focused = e.Stamp
					r.selected = slices.DeleteFunc(r.selected, func(stamp string) bool { return stamp == focused })
					r.selected = append([]string{focused}, r.selected...)
					if len(r.selected) > 40 {
						r.selected = r.selected[:40]
						m.notice(tr("最多选择40条，已移除末条"))
					}
					r.clearDraft()
					r.tab, r.panel = "全部", ""
					break
				}
			}
			if focused == "" {
				r.errorText = tr("原文已变化或已被替代，请重新选择")
			}
			r.target = nil
		}
	}
	if r.panel == "skill" {
		if e := r.entries[r.selectedSkill]; e == nil || e.Kind != "skill" || e.ChangedAt != r.skillVersion || e.RetiredBy != "" {
			r.panel, r.output = "overview", relayOutput{}
		}
	}
	r.rebuild()
	if focused != "" {
		if i := slices.Index(r.items, r.entries[focused]); i >= 0 {
			r.page = i / relayPageSize
		}
	}
	m.relayCompose(false)
	if r.panel == "context" && !r.contextBusy {
		m.contextRequest("read", nil)
	} else if r.panel == "edit" && r.editContextID != "" && r.entries[r.editStamp] == nil {
		// 上下文中的旧消息可能不在动态列表内，按原条目标识重新核对，不占用交接选区。
		m.contextRequest("entry", map[string]any{"id": r.editContextID})
	}
}

func (r *relayState) rebuild() {
	r.items, r.rules = nil, nil
	b := &r.board
	since := ""
	if len(b.Snapshots) > 0 {
		since = b.Snapshots[0].CreatedAt
	}
	ranked := strings.TrimSpace(r.query) != "" && b.Search.Query == strings.TrimSpace(r.query)
	entries := b.Entries
	if ranked {
		entries = make([]*relayEntry, 0, len(b.Search.Order))
		for _, stamp := range b.Search.Order {
			if e := r.entries[stamp]; e != nil {
				entries = append(entries, e)
			}
		}
	}
	today := time.Now().Format("2006-01-02")
	for _, e := range entries {
		if e.Source.Project != r.project || r.filter != "" && e.ConversationID != r.filter {
			continue
		}
		if r.tab == "上次之后" {
			if since == "" || e.Fresh == 0 && e.ChangedAt <= since {
				continue
			}
		} else if r.tab != "含历史" && e.RetiredBy != "" {
			continue
		}
		if r.tab == "项目记忆" && e.Summary == "" && e.Suggestion.Kind == "" {
			continue
		}
		if r.tab == "今天" && relayTime(e.CreatedAt, "2006-01-02") != today && relayTime(e.ChangedAt, "2006-01-02") != today {
			continue
		}
		r.items = append(r.items, e)
	}
	if !ranked {
		sort.SliceStable(r.items, func(i, j int) bool {
			a, b := r.items[i], r.items[j]
			return a.date() > b.date() || a.date() == b.date() && a.Seq > b.Seq
		})
	}
	proposed := map[string]bool{}
	for _, p := range b.Proposals {
		proposed[p.Stamp] = true
	}
	for _, e := range r.items {
		if e.Role == "user" && e.Suggestion.Kind == "rule" && !proposed[e.Stamp] && len(r.rules) < 40 {
			r.rules = append(r.rules, e)
		}
	}
	r.page = min(r.page, max(0, (len(r.items)-1)/relayPageSize))
}

func relayTime(s, format string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.Local().Format(format)
}

func (r *relayState) clearDraft() {
	r.draft, r.draftBase, r.manual, r.hasDraft = "", "", false, false
	r.reviewDraft = ""
	r.draftFiles = nil
}

func (r *relayState) editedDraft() bool { return r.hasDraft && r.draft != r.draftBase }

func (r *relayState) detachClearsDraft(id string) bool {
	return id != "" && r.editedDraft() && slices.ContainsFunc(r.selected, func(stamp string) bool {
		return r.entries[stamp] != nil && r.entries[stamp].ConversationID == id
	})
}

// 切回自动版并不表示放弃手写稿，只有用户实际编辑过才需要确认。
func (m *model) relayGuardDraft(reason string, proceed func()) {
	r := &m.relayState
	if !r.editedDraft() && r.reviewDraft == "" {
		proceed()
		return
	}
	pane, project, revision := m.pane, r.project, r.revision
	m.confirm(tr("替换手写稿？"), reason, func() {
		if m.pane == pane && r.project == project && r.revision == revision {
			proceed()
		}
	})
}

func (m *model) relayPick(stamps []string) {
	r := &m.relayState
	var next []string
	for _, stamp := range stamps {
		if e := r.entries[stamp]; e != nil && e.Source.Project == r.project && e.RetiredBy == "" {
			if len(next) == 40 {
				m.notice(tr("接力最多选取40条，已保留前40条"))
				break
			}
			next = append(next, stamp)
		}
	}
	if slices.Equal(r.selected, next) {
		return
	}
	if r.reviewDraft != "" {
		r.selected = next
		m.relayCompose(false)
		return
	}
	m.relayGuardDraft(tr("更换所选原文会清空当前手写稿。"), func() {
		r.clearDraft()
		r.selected = next
		if len(next) == 0 && r.panel == "privacy" {
			m.relayBack()
		}
		m.relayCompose(false)
	})
}

func (m *model) relayToggle(stamp string) {
	selected := slices.Clone(m.relayState.selected)
	if i := slices.Index(selected, stamp); i >= 0 {
		m.relayPick(slices.Delete(selected, i, i+1))
	} else {
		m.relayPick(append(selected, stamp))
	}
}

func (m *model) relayCompose(debounce bool) {
	r := &m.relayState
	r.composeRevision++
	rev := r.composeRevision
	if r.composeDelay != nil {
		r.composeDelay()
		r.composeDelay = nil
	}
	r.composed = nil
	r.selectedIDs = nil
	for _, stamp := range r.selected {
		if e := r.entries[stamp]; e != nil {
			r.selectedIDs = append(r.selectedIDs, e.ID)
		}
	}
	if len(r.selected) == 0 || r.reviewDraft != "" {
		return
	}
	run := func() {
		r.composeDelay = nil
		req := map[string]any{"type": "compose", "project": r.project, "stamps": r.selected, "goal": r.goal, "privacy": r.privacy, "english": useEnglish.Load()}
		if r.manual {
			req["draft"] = r.draft
			req["draftFiles"] = r.draftFiles
		}
		m.backend("relayNative", []any{req}, nil, func(raw json.RawMessage, err error) {
			if r.composeRevision != rev || m.pane != "relay" {
				return
			}
			var out relayOutput
			if err == nil {
				err = json.Unmarshal(raw, &out)
			}
			if err != nil {
				r.errorText = err.Error()
				return
			}
			if r.manual {
				r.draftFiles = out.DraftFiles
			}
			r.composed = &out
		})
	}
	if debounce {
		r.composeDelay = m.application.PostAfter(120*time.Millisecond, run)
	} else {
		run()
	}
}

func (m *model) relayTool(action string, entries []*relayEntry) {
	r := &m.relayState
	stamps := make([]string, 0, len(entries))
	for _, e := range entries {
		stamps = append(stamps, e.Stamp)
	}
	req := map[string]any{"type": action, "project": r.project, "stamps": stamps}
	if action == "digest" && r.tab != "全部" {
		req["title"] = tr(r.tab) + tr(" · 复盘")
	}
	if action == "skill" {
		req["changedAt"] = entries[0].ChangedAt
	}
	r.outputRevision++
	rev := r.outputRevision
	project, panel, revision := r.project, r.panel, r.revision
	m.backend("relayNative", []any{req}, nil, func(raw json.RawMessage, err error) {
		if rev != r.outputRevision || revision != r.revision || project != r.project || panel != r.panel || m.pane != "relay" {
			return
		}
		if err != nil {
			m.fail(err)
			return
		}
		if action == "recent" {
			var ids []string
			if err := json.Unmarshal(raw, &ids); err != nil {
				m.fail(err)
				return
			}
			m.relayPick(ids)
			return
		}
		var out relayOutput
		if err := json.Unmarshal(raw, &out); err != nil {
			m.fail(err)
			return
		}
		if action == "prepare" {
			if r.editStamp == entries[0].Stamp && r.editSummary == "" {
				r.editSummary = out.Value
			}
			return
		}
		if action == "skill" {
			e := r.entries[entries[0].Stamp]
			if e == nil || e.ChangedAt != entries[0].ChangedAt {
				m.notice(tr("操作步骤已变化，请重试"))
				return
			}
			r.selectedSkill, r.skillVersion = e.Stamp, e.ChangedAt
		}
		r.output, r.panel = out, action
	})
}

func (m *model) relayCommit() {
	r := &m.relayState
	refs := make([]map[string]string, 0, len(r.selected))
	for _, stamp := range r.selected {
		if e := r.entries[stamp]; e != nil {
			refs = append(refs, e.ref())
		}
	}
	m.relayLoad(map[string]any{"type": "save", "goal": r.goal, "refs": refs})
}

func (m *model) relayCopy(text string) {
	if copyText(text) {
		m.notice(fmt.Sprintf(tr("已复制 %d 字"), len([]rune(text))))
	} else {
		m.notice(tr("复制失败，请重新尝试"))
	}
}
