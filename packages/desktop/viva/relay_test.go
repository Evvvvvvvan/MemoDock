package main

import (
	"encoding/json"
	"memodock/desktop/backend"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func relayFixture(t *testing.T) *model {
	t.Helper()
	m := &model{pane: "relay"}
	r := &m.relayState
	const board = `{
        "project":"/workspace/项目","projects":[{"key":"/workspace/项目","count":1}],
        "conversations":[{"id":"c1","platform":"codex","title":"确认交接"}],
        "entries":[
            {"id":"original","stamp":"a","seq":0,"role":"user","content":"请禁止覆盖现有配置","conversationId":"c1","kind":"note","fresh":1,"suggestion":{"kind":"rule","summary":"禁止覆盖配置"}},
            {"id":"steps","stamp":"b","seq":1,"role":"assistant","content":"检查现有配置","conversationId":"c1","kind":"skill","summary":"核对配置","masked":"核对配置","changedAt":"2026-12-11T01:30:00Z"},
            {"id":"old","stamp":"c","seq":2,"kind":"decision","retiredBy":"d","summary":"旧决定","changedAt":"2026-12-11T03:30:00Z"},
            {"id":"next","stamp":"d","seq":3,"kind":"decision","summary":"可切换","changedAt":"2026-12-11T03:35:00Z"}
        ],
        "proposals":[{"id":"candidate","stamp":"d","kind":"rule","summary":"待核对"}],
        "stats":{"sources":[{"platform":"codex","conversations":1}],"days":[{"day":"2026-12-11","messages":3}]},
        "loose":[{"id":"loose","platform":"claude","title":"未关联"}],
        "snapshots":[{"id":1,"count":1,"createdAt":"2026-12-11T02:00:00Z","goal":"继续核对"}]
    }`
	if err := json.Unmarshal([]byte(board), &r.board); err != nil {
		t.Fatal(err)
	}
	r.tab, r.project = "全部", r.board.Project
	r.entries = map[string]*relayEntry{}
	for _, e := range r.board.Entries {
		e.Source = r.board.Conversations[0]
		e.Source.Project = r.project
		r.entries[e.Stamp] = e
	}
	r.selected = []string{"a"}
	r.privacy = map[string]bool{"sources": true}
	r.composed = &relayOutput{Value: "项目接力", Lines: []string{"项目接力", "出处"}, Origins: map[int]string{1: "a"}}
	r.rebuild()
	return m
}

func TestRelayEvidenceAndReview(t *testing.T) {
	m := relayFixture(t)
	r := &m.relayState
	e := r.entries["a"]
	d := detail{summary: summary{ID: e.ConversationID}, Messages: []message{{ID: e.ID, Role: e.Role, Content: e.Content}}}
	if !e.matches(d) {
		t.Fatal("定位应复用核对过的原文")
	}
	d.Messages[0].Content = "已被替换"
	if e.matches(d) {
		t.Fatal("同序号、同 ID 但正文变化的引用不能定位")
	}
	if len(r.items) != 3 || len(r.rules) != 1 {
		t.Fatal("已替代项应从动态排除，保留可确认的用户要求")
	}
	r.tab = "上次之后"
	r.rebuild()
	if !slices.Equal(r.items, []*relayEntry{r.entries["d"], r.entries["c"], r.entries["a"]}) {
		t.Fatal("应包含替代记录、再次标记和晚到的原文")
	}
	r.tab, r.query, r.board.Search.Query = "全部", "配置", "配置"
	r.board.Search.Order = []string{"a", "b", "c"}
	r.rebuild()
	if !slices.Equal(r.items, []*relayEntry{r.entries["a"], r.entries["b"]}) {
		t.Fatal("未保留后端相关度或混入已替代的证据")
	}
	r.memoryFilter = "skill"
	rows, counts := r.memories()
	if len(rows) != 1 || rows[0].Stamp != "b" || counts[""] != 2 {
		t.Fatal("记忆概览不能混入自动建议和已替代记录")
	}
	r.board.Proposals = append(r.board.Proposals, relayProposal{ID: "one", Stamp: "a"}, relayProposal{ID: "two", Stamp: "a"})
	r.checked = map[string]bool{"one": true, "two": true}
	if _, available, conflict := r.reviewSelection(); len(available) != 0 || !conflict {
		t.Fatal("同一原文的冲突项不能批量通过")
	}
	delete(r.checked, "two")
	if _, _, conflict := r.reviewSelection(); conflict {
		t.Fatal("冲突项应可逐条核对")
	}
}

func TestRelaySourceTitleSearch(t *testing.T) {
	m := relayFixture(t)
	r := &m.relayState
	prefix := strings.Repeat("同一项目的较长对话标题", 16)
	r.board.Loose = []relayConversation{
		{ID: "first", Platform: "codex", Title: prefix + "记录  Alpha"},
		{ID: "second", Platform: "codex", Title: prefix + "记录\nBeta"},
	}
	r.linkQuery = "记录   beta"
	choices, titles := m.relayLinkChoices()
	if !slices.Equal(choices, []string{"second"}) || !strings.HasSuffix(titles["second"], prefix+"记录 Beta") {
		t.Fatal("待关联来源必须按完整标题匹配，保留相同前缀后的内容")
	}
}

func TestRelayEditedDraftGuard(t *testing.T) {
	m := relayFixture(t)
	r := &m.relayState
	m.pending = map[int64]callback{}
	m.requests = make(chan []byte, 8)
	r.hasDraft, r.draftBase, r.draft = true, r.composed.Value, "保留这段手写结论"
	r.selected = []string{"a", "b"}
	// 离屏环境不提交原生确认，自动版下也不能提前改动选择、预览或发出写请求。
	before := r.composed
	m.relayToggle("a")
	m.relayPick(nil)
	m.relayMark(r.entries["a"], "decision", "已确认")
	m.relayRestore(map[string]any{"type": "read", "snapshot": 1})
	if !r.editedDraft() || !slices.Equal(r.selected, []string{"a", "b"}) || r.composed != before || len(m.requests) != 0 {
		t.Fatal("确认前不应更换原文或丢弃手写稿")
	}
	m.relayLoad(map[string]any{"type": "review", "ids": []string{"candidate"}, "approve": false})
	if !r.writing {
		t.Fatal("忽略候选不改变记忆，无需丢弃手写稿")
	}
	raw, err := json.Marshal(r.board)
	if err != nil {
		t.Fatal(err)
	}
	m.dispatch(packet{ID: m.nextID, Result: raw})
	if r.writing || !r.editedDraft() || r.draft != "保留这段手写结论" {
		t.Fatal("忽略候选后应保留编辑")
	}
	r.draft = r.draftBase
	m.relayToggle("a")
	if r.hasDraft || !slices.Equal(r.selected, []string{"b"}) || r.composed != nil {
		t.Fatal("恢复原稿后应允许重新选择并清空旧预览")
	}
}

func TestRelayStaleDraftInvalidation(t *testing.T) {
	m := relayFixture(t)
	r := &m.relayState
	r.manual, r.hasDraft, r.draft = true, true, "旧手稿"
	r.selected = []string{"a", "b", "c"}
	r.entries["a"].Stamp = "new-version"
	r.entries["b"].Source.Project = "/other"
	m.relayApply(r.board, map[string]any{"type": "read"}, false)
	if len(r.selected) != 0 || r.manual || r.hasDraft || r.draft != "" || r.composed != nil {
		t.Fatal("已变更、跨项目或已被替代的来源不能沿用手写稿或复制预览")
	}
	if r.reviewDraft != "旧手稿" {
		t.Fatal("已失效的原文不能带走手写稿")
	}
}

func TestRelayDetachDuringSync(t *testing.T) {
	for _, id := range []string{"other", "c1"} {
		m := relayFixture(t)
		r := &m.relayState
		r.hasDraft, r.draftBase, r.draft = true, "原稿", "保留手写内容"
		r.draftFiles = []string{"old.pdf"}
		if r.detachClearsDraft(id) != (id == "c1") {
			t.Fatal("只在解绑所选原文时警告将清空手写稿")
		}
		r.entries["a"].Stamp = "new-version"
		m.relayApply(r.board, map[string]any{"type": "detach", "conversationId": id}, false)
		if r.composed != nil || r.hasDraft || len(r.selected) != 0 {
			t.Fatal("同步期间失效的原文不能继续用于交接")
		}
		if id == "other" {
			if r.reviewDraft != "保留手写内容" || len(r.draftFiles) != 1 {
				t.Fatal("解绑无关对话时应保留待核对手写稿和附件名遮盖范围")
			}
		} else if r.reviewDraft != "" || len(r.draftFiles) != 0 {
			t.Fatal("确认解绑已选对话后应一并清理原手写稿和附件名")
		}
	}
}

func TestRelayDraftRecovery(t *testing.T) {
	m := relayFixture(t)
	m.pending, m.requests = map[int64]callback{}, make(chan []byte, 4)
	r := &m.relayState
	r.selected = []string{"a", "b"}
	r.hasDraft, r.draftBase, r.draft = true, "原稿", "保留我的结论"
	r.draftFiles = []string{"old.pdf"}
	m.relayCompose(false)
	id := m.nextID
	r.entries["a"].Stamp = "new-version"
	m.relayApply(r.board, map[string]any{"type": "read"}, false)
	m.dispatch(packet{ID: id, Result: json.RawMessage(`{"value":"上次预览"}`)})
	if !slices.Equal(r.selected, []string{"b"}) || r.reviewDraft != "保留我的结论" || r.composed != nil || m.nextID != id {
		t.Fatal("切回自动版后仍需保留手写稿，不能沿用晚到的复制预览")
	}
	r.entries["b"].RetiredBy = "d"
	m.relayApply(r.board, map[string]any{"type": "read"}, false)
	m.relayToggle("d")
	if !slices.Equal(r.selected, []string{"d"}) || r.reviewDraft != "保留我的结论" || m.nextID != id {
		t.Fatal("再次刷新及重新选择原文期间不能覆盖待核对的编辑")
	}
	page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.relayPage) }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 760, Height: 570}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == tr("复制交接稿") {
			t.Fatal("待核对的编辑不能直接复制交接")
		}
		if hit.Label == tr("已核对，继续编辑") && !hit.IsLabel {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
		}
	}
	if r.reviewDraft != "" || !r.manual || !r.editedDraft() || r.draft != "保留我的结论" || m.nextID != id+1 {
		t.Fatal("核对后应继续编辑并按新选区重新检查交接稿")
	}
	var compose struct {
		Args []struct{ DraftFiles []string }
	}
	if len(m.requests) != 2 {
		t.Fatal("待核对期间不可发起额外预览")
	}
	<-m.requests
	if json.Unmarshal(<-m.requests, &compose) != nil || len(compose.Args) != 1 || !slices.Equal(compose.Args[0].DraftFiles, []string{"old.pdf"}) {
		t.Fatal("恢复后应继续遮盖旧附件名")
	}
	r.entries["d"].RetiredBy = "next"
	m.relayApply(r.board, map[string]any{"type": "review", "approve": false}, false)
	if r.reviewDraft != "保留我的结论" || r.composed != nil {
		t.Fatal("忽略无关候选时返回的快照不能带走受影响的编辑")
	}
	m.relayApply(relayBoard{Project: "/other"}, map[string]any{"type": "read"}, true)
	if r.reviewDraft != "" || r.hasDraft || r.composed != nil || len(r.draftFiles) != 0 {
		t.Fatal("切换项目不可保留上一个项目的手写稿")
	}
}

// 使用 Viva 的离屏驱动验证最小窗口，覆盖未绑定原生控件身份等编译期无法发现的异常。
func TestRelayNativePanels(t *testing.T) {
	for _, panel := range []string{"", "review", "edit", "overview", "privacy", "links", "skill", "history", "digest", "replace"} {
		t.Run("relay-"+panel, func(t *testing.T) {
			m := relayFixture(t)
			r := &m.relayState
			r.panel, r.editStamp, r.editKind = panel, "d", "decision"
			r.output = *r.composed
			page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.relayPage) }})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 760, Height: 610}), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer driver.Close()
			for _, hit := range driver.Snapshot().Hits {
				if !hit.IsLabel && !hit.Backdrop && hit.Label != "" && (hit.Bounds.X < 0 || hit.Bounds.X+hit.Bounds.Width > 761) {
					t.Errorf("接力控件 %q 超出窗口 %#v", hit.Label, hit.Bounds)
				}
			}
		})
	}
}

func TestRelayCompactActions(t *testing.T) {
	// 最小窗口扣除展开的侧栏和顶部提示，长原文不应挤出主要操作。
	for _, tt := range []struct {
		state   string
		actions []string
	}{
		{"empty", []string{"关联对话", "导入到记忆坞"}},
		{"links", []string{"查找对话", "关联到此项目"}},
		{"manual", []string{"交接目标", "手写稿", "目录", "出处", "逐条检查", "复制交接稿"}},
		{"edit", []string{"记忆摘要", "取消", "确认记忆"}},
		{"skill", []string{"复制", "保存 SKILL.md"}},
		{"digest", []string{"复制", "保存 项目复盘.md"}},
	} {
		t.Run(tt.state, func(t *testing.T) {
			m := relayFixture(t)
			r := &m.relayState
			long := strings.Repeat("长项目名称和原文需要在窗口内阅读。", 180)
			r.board.Projects[0].Key = "/" + long
			r.project = r.board.Projects[0].Key
			switch tt.state {
			case "empty":
				*r = relayState{}
			case "links":
				r.panel, r.looseID = "links", r.board.Loose[0].ID
				r.board.Loose[0].Title = long
			case "manual":
				r.manual, r.hasDraft, r.draft = true, true, long
				r.composed.Value, r.composed.Counts.Secrets = long, 20
				r.errorText = long
			case "edit":
				r.panel, r.editStamp, r.editKind = "edit", "d", "decision"
				r.entries["d"].Content = long
			default:
				r.panel, r.output.Value = tt.state, long
			}
			page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.relayPage) }})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 760, Height: 570}), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer driver.Close()
			counts := map[string]int{}
			for _, hit := range driver.Snapshot().Hits {
				if hit.IsLabel || hit.Backdrop || !slices.Contains(tt.actions, hit.Label) {
					continue
				}
				b := hit.Bounds
				counts[hit.Label]++
				if b.Width <= 0 || b.Height <= 0 || b.X < 0 || b.Y < 0 || b.X+b.Width > 761 || b.Y+b.Height > 571 {
					t.Errorf("接力控件 %q 被遮挡 %#v", hit.Label, b)
				}
			}
			for _, label := range tt.actions {
				if counts[label] != 1 {
					t.Errorf("预期一个可用控件 %q，实际 %d 个", label, counts[label])
				}
			}
		})
	}
}

func TestRelayNavigationAndCancel(t *testing.T) {
	m := relayFixture(t)
	r := &m.relayState
	m.pending = map[int64]callback{}
	m.requests = make(chan []byte, 8)
	page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.relayPage) }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 940, Height: 780}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	click := func(label string) {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel && !hit.Backdrop {
				rect := hit.Bounds
				if err := driver.Click(rect.X+rect.Width/2, rect.Y+rect.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("未找到接力控件 %q", label)
	}
	click("含历史")
	if len(r.items) != 4 {
		t.Fatal("切换到历史列表应能找到已替代项")
	}
	click("记忆概览")
	if r.panel != "overview" {
		t.Fatal("未进入记忆概览")
	}
	click("编辑记忆")
	click("取消")
	if r.panel != "overview" {
		t.Fatal("取消编辑后没有返回记忆概览")
	}
	click("返回")
	if r.panel != "" {
		t.Fatal("未返回接力主视图")
	}
	r.hasDraft, r.draftBase, r.draft = true, r.composed.Value, "手写稿"
	r.manual, r.board.Snapshots = true, nil
	click("进度记录")
	if r.panel != "history" {
		t.Fatal("首次保存前也应能查看如何记录进度")
	}
	click("记忆概览")
	if r.panel != "overview" {
		t.Fatal("进度记录应能直接切换到记忆概览")
	}
	click("整理交接")
	if r.panel != "" || r.tab != "含历史" || !r.manual || r.draft != "手写稿" || !slices.Equal(r.selected, []string{"a"}) || len(m.requests) != 0 {
		t.Fatal("项目内切换不应重载项目、重置筛选或清空交接稿")
	}
	for _, count := range []int{2, 3} {
		click("上下文")
		if r.panel != "context" || !r.contextBusy || r.contextTab != "自动装载" || r.context.ProjectID != "" {
			t.Fatal("每次进入上下文都应重新读取当前项目")
		}
		raw, err := json.Marshal(backend.ProjectContext{ProjectID: backend.StableID("project", r.project), Messages: count})
		if err != nil {
			t.Fatal(err)
		}
		m.dispatch(packet{ID: m.nextID, Result: raw})
		if r.context.Messages != count {
			t.Fatal("上下文未更新")
		}
		click("目录管理")
		click("整理交接")
		if r.panel != "" || r.context.ProjectID != "" || !r.manual || r.draft != "手写稿" {
			t.Fatal("离开上下文应清理项目资料并保留正在编辑的手写稿")
		}
	}
	click("待审核 2")
	if r.panel != "review" || r.read == 0 || !r.included["a"] {
		t.Fatal("待审核页应刷新候选并选中当前列表中的用户要求")
	}
	raw, err := json.Marshal(r.board)
	if err != nil {
		t.Fatal(err)
	}
	m.dispatch(packet{ID: r.read, Result: raw})
	m.dispatch(packet{ID: m.nextID, Result: json.RawMessage(`{"value":"手写稿"}`)})
	click("编辑")
	click("返回")
	if r.panel != "review" || !r.included["a"] {
		t.Fatal("查看用户要求后应回到待审核并保留勾选")
	}
	click("返回")
	if r.panel != "" || !r.manual || r.draft != "手写稿" || r.composed == nil || r.composed.Value != r.draft {
		t.Fatal("查看候选后应能继续编辑并预览原交接稿")
	}
	r.manual = false
	click("目录")
	if r.privacy["paths"] || r.composed == nil || !r.editedDraft() {
		t.Fatal("未确认时不得改变隐私选项或清除手写稿")
	}
	r.draft = r.draftBase
	click("目录")
	if !r.privacy["paths"] || r.composed != nil {
		t.Fatal("隐私选项生效前应停用旧预览")
	}
	click("刷新")
	id := r.read
	if id == 0 || !r.busy {
		t.Fatal("未发出刷新请求")
	}
	m.relayLeave()
	m.dispatch(packet{ID: id, Error: "检索已取消"})
	if r.errorText != "" || r.entries != nil || r.composed != nil || r.busy {
		t.Fatal("离开项目后旧请求仍能覆盖状态")
	}
}

func TestRelayProjectSwitchIgnoresEarlierResults(t *testing.T) {
	m := relayFixture(t)
	r := &m.relayState
	m.pending, m.requests = map[int64]callback{}, make(chan []byte, 8)
	r.panel, r.contextTab, r.contextPage = "context", "需要核对", 2
	r.context = backend.ProjectContext{ProjectID: "old"}
	m.relayRestore(map[string]any{"type": "read", "project": "/second"})
	earlier := r.read
	m.relayRestore(map[string]any{"type": "read", "project": "/third"})
	if earlier == 0 || r.read == 0 || earlier == r.read {
		t.Fatal("连续切换项目应分别请求最新项目")
	}
	m.dispatch(packet{ID: r.read, Result: json.RawMessage(`{"project":"/third"}`)})
	m.dispatch(packet{ID: earlier, Result: json.RawMessage(`{"project":"/second"}`)})
	if r.project != "/third" || r.panel != "" || r.context.ProjectID != "" || r.contextTab != "" || r.contextPage != 0 || r.contextBusy {
		t.Fatal("项目切换后不应带入旧面板或应用晚到的项目结果")
	}
}

func TestRelayLeaveWhileSaving(t *testing.T) {
	m := relayFixture(t)
	m.pending = map[int64]callback{}
	m.requests = make(chan []byte, 4)
	m.relayCommit()
	id := m.nextID
	m.relayLeave()
	m.pane = ""
	if len(m.requests) != 1 || !m.relayState.writing {
		t.Fatal("离开不能取消已提交的保存操作")
	}
	m.dispatch(packet{ID: id, Result: json.RawMessage(`{}`)})
	if len(m.requests) != 2 || m.relayState.writing {
		t.Fatal("提交后未释放接力缓存")
	}
	<-m.requests
	var release struct {
		Method string
		Args   []struct{ Type string }
	}
	if json.Unmarshal(<-m.requests, &release) != nil || release.Method != "relayNative" || len(release.Args) != 1 || release.Args[0].Type != "leave" {
		t.Fatal("提交后应通知后端丢弃原文缓存")
	}
}
