package main

import (
	"context"
	"encoding/json"
	"fmt"
	"memodock/desktop/internal/bundle"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestReaderScopeAndMessageMatching(t *testing.T) {
	m := &model{}
	m.manage.tag = "工作"
	m.manage.timeRange = "今天"
	params := url.Values{"q": {"MemoDock"}}
	m.extraFilters(params)
	m.manage.selection = map[string]bool{"a": true}
	params.Set("offset", "32")
	m.extraFilters(params)
	if !m.manage.selection["a"] || params.Get("tag") != "工作" || params.Get("from") == "" {
		t.Fatal("翻页丢失已选内容或筛选条件")
	}
	params.Set("platform", "codex")
	m.extraFilters(params)
	if m.manage.selection != nil {
		t.Fatal("跨来源残留批量操作目标")
	}
	messages := []message{
		{Seq: 0, Content: "正文 Foo", Role: "user"},
		{Seq: 1, Thinking: "foo", Role: "assistant"},
		{Seq: 5, Attachments: []json.RawMessage{json.RawMessage(`{"filename":"FOO.pdf"}`)}, Role: "user"},
		{Seq: 6, Role: "assistant"},
	}
	if got := readerHits(messages, "foo", nil); !slices.Equal(got, []int{0, 1, 2}) {
		t.Fatalf("索引不可用时应按正文、思考和文件名查找 %v", got)
	}
	if got := readerHits(messages, "foo pdf", []int{5}); !slices.Equal(got, []int{2}) {
		t.Fatalf("不应把只包含部分关键词的消息加回定位结果 %v", got)
	}
	if got := readerHits(messages, "foo bar", []int{}); len(got) != 0 {
		t.Fatalf("索引正常返回空结果时不应按任一词查找 %v", got)
	}
	d := &continueDraft{}
	d.selectMessages(messages, "关键消息")
	if len(d.selected) != 3 || !d.selected[0] || !d.selected[5] || !d.selected[6] {
		t.Fatalf("自选续聊使用错误消息 %v", d.selected)
	}
}

func TestReaderFormulaBoundaries(t *testing.T) {
	for _, raw := range []string{
		"预算 $19-$29，公式 $x^2$",
		"费用 $10，见 $x^2$",
		"echo $HOME/bin:$PATH; $x^2$",
		"printf \"$HOME\" \"$PWD\"，$x^2$",
		"$bad \n$x^2$",
		"\x60$a$\x60 和 \\$5，$x^2$",
	} {
		matches := readerEquations(raw)
		if len(matches) != 1 || matches[0].source != "x^2" || raw[matches[0].start:matches[0].end] != "$x^2$" {
			t.Fatalf("金额、命令或代码影响了公式边界 %q %+v", raw, matches)
		}
	}
	if matches := readerEquations("$$y$$ $|x|$ $a/b$ \\(\\beta\\)"); len(matches) != 4 {
		t.Fatal("遗漏有效公式", matches)
	}
}

func TestSyncKeepsEditedDraft(t *testing.T) {
	m := &model{}
	m.reader.summary = summary{ID: "same", SyncedAt: "v1"}
	m.reader.Messages = []message{{ID: "a", Seq: 1, Role: "user", Content: "第一问"}}
	m.prepareReaderDetails()
	m.reading.panel = "continue"
	d := &continueDraft{mode: 0, selected: map[int]bool{99: true}, draftReady: true, prompt: "编辑后", original: "原始预览", goal: "保留目标", hideSource: true}
	d.tab, d.info.Cwd, d.thread, d.editing = "续聊稿", "/project", "old", true
	d.chosenCwd = d.info.Cwd
	m.reading.draft = d
	m.reader.SyncedAt = "v2"
	m.prepareReaderDetails()
	got := m.reading.draft
	if got == nil || got == d || got.thread != "" || !got.preserved || !got.editing || got.prompt != "编辑后" || got.goal != d.goal || !got.hideSource || got.info.Cwd != "/project" || got.selected[99] || m.reading.panel != "continue" {
		t.Fatal("需保留手写稿，不能沿用旧目标会话或选择序号")
	}
	m.reader.ID = "other"
	m.prepareReaderDetails()
	if m.reading.draft != nil || m.reading.panel != "" {
		t.Fatal("其他会话不应看到上次的草稿")
	}
}

func TestReaderFormulaAndLinks(t *testing.T) {
	raw := "\x60$x$\x60 \n\x60\x60\x60js\n$ignored$\n\x60\x60\x60\n$x^2$ + \\(\\frac{a}{b}\\) + $broken$"
	equations := readerEquations(raw)
	if len(equations) != 3 || equations[0].source != "x^2" || equations[1].source != `\frac{a}{b}` {
		t.Fatal(equations)
	}
	output := renderReaderMath(raw, equations, []string{
		`<math><semantics><msup><mi>x</mi><mn>2</mn></msup><annotation>x^2</annotation></semantics></math>`,
		`<math><mfrac><mi>a</mi><mi>b</mi></mfrac></math>`, "",
	})
	if !strings.Contains(output, "$ignored$") || !strings.HasSuffix(output, "\x60x²\x60 + \x60a⁄b\x60 + $broken$") {
		t.Fatalf("公式转换或原文回退异常 %s", output)
	}
	if !safeReaderLink("https://example.test/") || safeReaderLink("file:///private/tmp") || safeReaderLink("javascript:void(0)") {
		t.Fatal("消息链接仅允许 http(s)")
	}
}

func TestDraftChangesNeedReview(t *testing.T) {
	m := &model{requests: make(chan []byte, 2), pending: map[int64]callback{}}
	d := &continueDraft{mode: 0, prompt: "仅两条", original: "仅两条", goal: "继续", draftReady: true, selected: map[int]bool{1: true, 2: true}}
	fresh := d.afterSync([]message{{Seq: 1}, {Seq: 2}, {Seq: 3}})
	if len(fresh.selected) != 0 || fresh.prompt != d.prompt || !fresh.preserved {
		t.Fatal("同步后不可自动扩大自选范围")
	}
	m.reading.draft = fresh
	fresh.selected[2] = true
	fresh.prompt = "保留编辑"
	m.updateContinue(false)
	if len(m.requests) != 0 || fresh.prompt != "保留编辑" {
		t.Fatal("修改选项不能直接覆盖编辑")
	}
	m.generateContinue(false)
	if fresh.prompt != "保留编辑" || !fresh.loading {
		t.Fatal("成功之前须保留原稿")
	}
	fresh.hideSource = true
	m.updateContinue(false)
	m.pending[1].done(json.RawMessage(`{"prompt":"旧请求"}`), nil)
	if fresh.prompt != "保留编辑" || fresh.loading {
		t.Fatal("旧请求覆盖了手写稿")
	}
	m.generateContinue(false)
	m.pending[2].done(json.RawMessage(`{"prompt":"新预览","included":1,"masked":2}`), nil)
	if fresh.prompt != "新预览" || fresh.preserved || !strings.Contains(fresh.status, "遮盖 2 处") {
		t.Fatal("已确认的预览应显示遮盖数量")
	}
	pending := (&continueDraft{mode: 0, loading: true}).afterSync(nil)
	if pending.preserved || len(pending.selected) != 0 {
		t.Fatal("同步打断的空预览不应锁定后续生成")
	}
}

func TestEditedDraftPrivacy(t *testing.T) {
	m := &model{pane: "settings", requests: make(chan []byte, 2), pending: map[int64]callback{}}
	m.adminState.settings.tab = "常规"
	header := "Atlas\n- **Project** /project/private\n- **Original link** https://example.test\n\n"
	private := "Atlas\n\n"
	body := "正文\n- **Project** 保留原始引用\n"
	d := &continueDraft{mode: 12, draftReady: true}
	m.reading.draft = d
	m.generateContinue(false)
	result, err := json.Marshal(map[string]string{"prompt": header + body, "sourceHeader": header, "privateHeader": private})
	if err != nil {
		t.Fatal(err)
	}
	m.pending[1].done(result, nil)
	d.prompt += "我的编辑"
	d.hideSource = true
	m.changeDraftSource(d)
	if d.prompt != private+body+"我的编辑" || d.original != private+body || d.headerConflict || strings.Contains(m.updateEdits(), "/project/private") {
		t.Fatal("隐藏来源应同步保护预览、还原和升级前的手写副本，且保留正文")
	}
	d = d.afterSync([]message{{Seq: 1}})
	m.reading.draft = d
	d.hideSource = false
	m.changeDraftSource(d)
	if d.prompt != header+body+"我的编辑" || !d.preserved {
		t.Fatal("同步后应能还原来源，不能丢弃编辑")
	}
	d.prompt = "自定义标题\n" + d.prompt
	d.hideSource = true
	m.changeDraftSource(d)
	d = d.afterSync(nil)
	m.reading.draft = d
	if !d.headerConflict || !strings.Contains(d.prompt, "自定义标题") || m.canRestart(m.updateEdits()) {
		t.Fatal("人工修改的页眉不得静默删除、复制或随升级丢失")
	}
	d.hideSource = false
	m.changeDraftSource(d)
	if d.headerConflict || !strings.Contains(d.prompt, "我的编辑") {
		t.Fatal("取消隐藏后原编辑应仍然可用")
	}
}

func TestBlankMessageActions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, body := range []string{"", "  \n", "hello"} {
		m := &model{}
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Row().FillWidth().Children(func() {
				m.readerActions(message{Content: body, Thinking: "只含思考"}, 0, time.Now())
			})
		}})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 540, Height: 180}), nil)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel {
				found[hit.Label] = true
			}
		}
		driver.Close()
		if !found[tr("思考")] || found[tr("复制")] != (body == "hello") || found[tr("加入接力")] != (body == "hello") {
			t.Fatalf("没有正文时只保留思考入口，实际控件 %v", found)
		}
	}
}

func TestNativeReader(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{requests: make(chan []byte, 4), pending: map[int64]callback{}}
	m.reader.summary = summary{ID: "c", Title: strings.Repeat("真实窄窗口标题", 20), Platform: "codex", URL: "https://example.test", Tags: []string{"工作"}, WorkspaceCwd: "/tmp", SyncedAt: "2026-12-18"}
	for i := 0; i < 800; i++ {
		role := "user"
		if i%2 != 0 {
			role = "assistant"
		}
		m.reader.Messages = append(m.reader.Messages, message{Seq: i * 2, Role: role, ID: fmt.Sprint(i), Content: "第 " + fmt.Sprint(i+1) + " 条消息"})
	}
	m.reader.Messages[0].Content = "# 任务\n\n[链接](https://example.test/)\n\n\x60\x60\x60go\nfunc test() {}\n\x60\x60\x60\n\n|一|二|\n|---|---|\n|甲|乙|"
	m.reader.Messages[798].Content = strings.Repeat("长消息段落。\n\n", 960) + "唯一目标"
	m.reader.Messages[0].Thinking = "思考过程"
	m.reader.Messages[0].Attachments = []json.RawMessage{json.RawMessage(`{"id":"a","filename":"图片.png"}`)}
	m.rows = []summary{m.reader.summary}
	m.manage.selection = map[string]bool{"c": true}
	m.manage.filterOpen = true
	m.manage.tags = []string{"", "工作"}
	view := func() { ui.Row().Fill().Children(func() { m.list(); m.read() }) }
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 754, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(label string, click bool) {
		t.Helper()
		var labels []string
		for _, h := range driver.Snapshot().Hits {
			if h.IsLabel || h.Backdrop || h.Label == "" {
				continue
			}
			labels = append(labels, h.Label)
			if h.Label == label {
				b := h.Bounds
				if b.Width <= 0 || b.X < 0 || b.X+b.Width > 755 || b.Y+b.Height > 611 {
					t.Fatalf("%s 被裁切 %+v", label, b)
				}
				if click {
					if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
		}
		t.Fatalf("没有找到 %s，当前控件为 %v", label, labels)
	}
	paint()
	check("添加标签", false)
	check("更多", true)
	check("导出 Markdown", false)
	check("完成", true)
	check("查找", true)
	check("关闭", true)
	check("目录", true)
	check("第 3 条消息", true)
	if m.reading.target != 2 {
		t.Fatal("提问目录没有跳转")
	}
	m.focusReader(1596)
	paint()
	if m.reading.target != 798 || m.reading.start != 798 || len(m.reading.documents) > 10 {
		t.Fatalf("长对话定位错误 %d", m.reading.target)
	}
	m.reading.text = "唯一目标"
	m.reading.matches = []int{798}
	m.jumpReader(798)
	paint()
	paint()
	paint()
	long := m.reading.documents["798"]
	if long.view.SelectedText() != "唯一目标" {
		t.Fatal("长消息深处命中词未高亮")
	}
	if caret, ok := long.view.CaretAt(long.view.Selection.Anchor); !ok || caret.Y < 90 || caret.Y > 570 {
		t.Fatalf("长消息命中词未进入可见区域 %+v", caret)
	}
	check("回到开头", true)
	if m.reading.start != 0 {
		t.Fatal("未回到开头")
	}
	m.focusReader(0)
	paint()
	paint()
	doc := m.reading.documents["0"]
	if doc == nil || doc.view.LinkCount() != 1 || len(doc.view.Codes()) != 1 || !strings.Contains(doc.view.PlainText(), "甲") {
		t.Fatal("Markdown 表格、代码和链接渲染异常")
	}
	check("复制代码", false)
	check("收起思考", true)
	check("思考", true)
	paint()
	if m.reading.documents["0:thought"] == nil {
		t.Fatal("思考未展开")
	}
	check("导入与续聊", true)
	d := m.reading.draft
	if d == nil || d.draftReady || d.tab != "导入会话" || !d.checking {
		t.Fatal("应先核对完整正文，不生成续聊稿")
	}
	m.pending[1].done(json.RawMessage(`{"count":800,"codex":true,"cwd":"/tmp","turns":400}`), nil)
	paint()
	check("导入目标 · Codex", false)
	check("导入 Codex", false)
	check("导入目标 · DeepSeek Harness", true)
	paint()
	check("保存 ZIP…", false)
	check("导入目标 · Claude Code", true)
	paint()
	check("保存 JSONL…", false)
	d.jsonlPath = "/tmp/对话.jsonl"
	paint()
	check("在"+fileManagerName+"显示", false)
	check("复制命令", false)
	check("另存…", false)
	check("导入目标 · Codex", true)
	paint()
	m.startTransfer(d)
	m.pending[2].done(json.RawMessage(`{"id":"thread","count":800,"existing":true,"named":true}`), nil)
	paint()
	check("打开 Codex 会话", false)
	check("续聊稿", true)
	paint()
	if d == nil || !d.loading {
		t.Fatal("未请求续聊预览")
	}
	d.mode = 0
	m.updateContinue(false)
	m.pending[3].done(json.RawMessage(`{"prompt":"过期"}`), nil)
	if d.prompt != "" {
		t.Fatal("旧预览覆盖新选择")
	}
	m.pending[4].done(json.RawMessage(`{"prompt":"当前","included":6}`), nil)
	paint()
	paint()
	check("第 800 条消息", false)
	check("‹", true)
	paint()
	if d.page != 38 || len(d.selected) != 6 || !d.selected[1598] {
		t.Fatal("翻页不应改变末页的选中消息")
	}
	check("›", true)
	paint()
	check("复制并打开", false)
	d.prompt = "已编辑"
	check("导入会话", true)
	paint()
	check("打开 Codex 会话", false)
	if !strings.Contains(d.instructions(), "800 条文字") || d.status != "含 6 条" {
		t.Fatal("导入结果与续聊稿选取数量相互覆盖")
	}
	check("续聊稿", true)
	paint()
	check("返回阅读", true)
	if m.reading.panel != "" || d.prompt != "已编辑" {
		t.Fatal("续聊状态异常")
	}
}

func TestReopenTransfer(t *testing.T) {
	m := &model{requests: make(chan []byte, 3), pending: map[int64]callback{}}
	m.reader.summary = summary{ID: "a", SyncedAt: "v1"}
	m.openContinue()
	m.pending[1].done(json.RawMessage(`{"count":21,"codex":false}`), nil)
	d := m.reading.draft
	d.chosenCwd, d.target, d.prompt = "/chosen", "codex", "手写内容"
	d.applyTransferInfo(d.info)
	m.exitReader()
	m.openContinue()
	m.openContinue()
	if !d.checking || d.info.Count != 0 || m.nextID != 2 {
		t.Fatal("重新打开应复查不可用的目标，且不能重复发送请求")
	}
	m.pending[2].done(nil, fmt.Errorf("检查失败"))
	if d.problem == "" || d.info.Count != 0 {
		t.Fatal("检查失败时不可继续使用旧预览")
	}
	m.exitReader()
	m.openContinue()
	m.pending[3].done(json.RawMessage(`{"count":21,"codex":true,"cwd":"/default"}`), nil)
	if !d.info.Codex || d.problem != "" || d.info.Cwd != "/chosen" || d.target != "codex" || d.prompt != "手写内容" {
		t.Fatal("重新检测应保留选定的项目、平台和手写稿")
	}
}

func TestTransferScope(t *testing.T) {
	m := &model{requests: make(chan []byte, 3), pending: map[int64]callback{}}
	m.reader.summary = summary{ID: "a", SyncedAt: "v1"}
	m.openContinue()
	m.resetReader()
	m.reader.summary = summary{ID: "b", SyncedAt: "v2"}
	m.openContinue()
	d := m.reading.draft
	m.pending[1].done(json.RawMessage(`{"count":12,"codex":true}`), nil)
	if !d.checking || d.info.Count != 0 {
		t.Fatal("历史请求覆盖了当前会话")
	}
	m.pending[2].done(json.RawMessage(`{"count":7,"codex":false,"intro":1}`), nil)
	if d.target != "deepseek_harness" || d.quoteIntro || d.info.Intro != 1 {
		t.Fatal("未安装 Codex 时应提供文件选项，开场引用须主动选择")
	}
	want := `cd -- '/a b' && claude --resume '/tmp/x'\''y.jsonl' --fork-session`
	if runtime.GOOS == "windows" {
		want = `Set-Location -LiteralPath '/a b' -ErrorAction Stop; if ($?) { claude --resume '/tmp/x''y.jsonl' --fork-session }`
	}
	if cmd := claudeResumeCommand("/a b", "/tmp/x'y.jsonl", true); cmd != want {
		t.Fatal("路径中的空格和单引号必须保留")
	}
	if cmd := claudeResumeCommand("/a b", "existing-id", false); !strings.Contains(cmd, "claude --resume 'existing-id'") || strings.Contains(cmd, "--fork-session") {
		t.Fatal("恢复已登记会话不能创建副本")
	}
}

func TestNativeReaderKeyboard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// 原文异步加载停在连接就绪前，只验证键盘事件的路由与选择。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &model{ctx: ctx, connected: make(chan struct{}), delivery: new(app.Delivery), selected: "a", rows: []summary{{ID: "a", Title: "第一项"}, {ID: "b", Title: "第二项"}}}
	var edit string
	var editing bool
	view := func() {
		ui.Row().Fill().Children(func() {
			if m.pane == "commands" {
				m.commandsPage()
			} else {
				m.list()
				if editing {
					ui.TextField(&edit, "测试编辑输入", "").Width(250).AutoFocus()
				}
			}
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 754, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	key := func(k gfx.Key, ch string) {
		t.Helper()
		if err := driver.KeyDown(k, ch); err != nil {
			t.Fatal(err)
		}
		if err := driver.KeyUp(k, ch); err != nil {
			t.Fatal(err)
		}
	}
	key(gfx.KeyDown, "")
	if m.selected != "b" {
		t.Fatalf("向下未切换对话，选中 %q", m.selected)
	}
	key(gfx.KeyUnknown, "k")
	if m.selected != "a" {
		t.Fatal("k 未切回上一条")
	}
	editing = true
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "测试编辑输入" {
			if err := driver.Click(hit.Bounds.X+4, hit.Bounds.Y+4); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	key(gfx.KeyUnknown, "j")
	if m.selected != "a" || edit != "j" {
		t.Fatalf("编辑时误触导航 %q %q", m.selected, edit)
	}
	m.pane = "commands"
	m.commandFocus = true
	m.commands = append(m.commands, m.rows...)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	key(gfx.KeyDown, "")
	if m.commandCursor != 1 || m.selected != "a" {
		t.Fatalf("快速命令下移失败 %d", m.commandCursor)
	}
	key(gfx.KeyUp, "")
	key(gfx.KeyUp, "")
	foundLast := false
	for _, h := range driver.Snapshot().Hits {
		if h.Label == "数据与设置" && h.Bounds.Y >= titlebarHeight && h.Bounds.Y+h.Bounds.Height <= 611 {
			foundLast = true
		}
	}
	if !foundLast {
		t.Fatal("键盘循环选中末项时未滚动到视口内")
	}
	if m.commandCursor != m.commandCount-1 {
		t.Fatalf("命令循环选择失败 %d/%d", m.commandCursor, m.commandCount)
	}
}

func TestCommandResultNavigation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery), query: "列表词", filter: "codex", pane: "commands"}
	d := detail{summary: summary{ID: "chat", Title: "从快速命令打开"}}
	for i := range 13 {
		d.Messages = append(d.Messages, message{ID: fmt.Sprint(i), Seq: i, Role: "user", Content: "命令词"})
	}
	m.commandFrom = "import"
	m.commands = []summary{d.summary}
	page := ui.NewPage(ui.PageConfig{View: func() {
		if m.pane == "commands" {
			ui.Row().Fill().Children(m.commandsPage)
		}
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 800, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for _, term := range []string{"命令词", ""} {
		m.command, m.commandPending = term, false
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, h := range driver.Snapshot().Hits {
			if h.Label == d.Title && !h.IsLabel {
				if err := driver.Click(h.Bounds.X+8, h.Bounds.Y+8); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
		if m.pane != "" || m.back != "commands" || m.selected != d.ID {
			t.Fatal("未打开命令结果")
		}
		m.reader = d
		m.prepareReader()
		m.prepareReader()
		if m.reading.text != term || m.query != "列表词" || m.filter != "codex" {
			t.Fatal("命令词与列表筛选串用")
		}
		if term == "" && (!m.reading.position.latest || m.reading.start != len(d.Messages)-1 || m.reading.searching) {
			t.Fatal("最近对话应直接定位到末尾并取消上一次检索")
		}
		m.goBack()
		if m.pane != "commands" || m.command != term || !m.commandPending || m.commandFrom != "import" {
			t.Fatal("返回时丢失快速命令搜索或来源")
		}
		if m.stopCommand != nil {
			m.stopCommand()
		}
	}
	m.goBack()
	if m.pane != "import" {
		t.Fatal("再次返回应回到打开快速命令前的页面")
	}
	m.pane, m.back = "", "attachments"
	m.menuAction(2)
	m.menuAction(11)
	if m.pane != "" || m.back != "attachments" {
		t.Fatal("取消快速命令后应仍能从原文返回附件")
	}
	m.stopCommand()
}

func mathTestAssets() string {
	if bundle.Embedded {
		return "Resources/assets"
	}
	if assets := os.Getenv("MEMODOCK_TEST_ASSETS"); assets != "" {
		return assets
	}
	return "../assets/math"
}

func TestOfflineMathLayout(t *testing.T) {
	raw := `$\frac{x^2}{\sqrt{y}}$ 与 $\badcommand{z}$`
	matches := readerEquations(raw)
	formulas := []string{matches[0].source, matches[1].source}
	results := layoutExpressions(mathTestAssets(), formulas)
	rendered := renderReaderMath(raw, matches, results)
	if !strings.Contains(rendered, "x²") || !strings.Contains(rendered, "√y") || !strings.Contains(rendered, matches[1].source) {
		t.Fatalf("公式或原文未能显示 %q", rendered)
	}
}

func TestArchiveLayoutFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-layout.json")
	bad := []byte(`{"sidebarWidth":`)
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	m := &model{}
	if err := m.restoreLayout(dir); err == nil {
		t.Fatal("损坏的布局没有提示")
	}
	m.compact = true
	if err := m.flushLayout(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(bad) {
		t.Fatal("布局损坏后不应被退出保存覆盖", err)
	}
	if err := os.WriteFile(path, []byte(`{"sidebarWidth":-7,"listWidth":320,"compact":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.restoreLayout(dir); err != nil {
		t.Fatal(err)
	}
	if !m.compact || m.sidebarSplit.Pos != sidebarWidth || m.listSplit.Pos != 320 {
		t.Fatalf("越界宽度影响了其他偏好 %+v", m.layout.saved)
	}
	m.compact = false
	if err := m.flushLayout(); err != nil {
		t.Fatal(err)
	}
	// Windows用访问控制列表管理权限，FileMode只反映只读属性。
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0200 == 0 {
		t.Fatal("布局文件应为可写的普通文件", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("布局文件权限应为仅本人可读写，实际为 %o", info.Mode().Perm())
	}
	reopened := &model{}
	if err := reopened.restoreLayout(dir); err != nil || reopened.compact || reopened.listSplit.Pos != 320 || reopened.sidebarSplit.Pos != sidebarWidth {
		t.Fatal("重新打开后未恢复保存的布局", err)
	}
}

func TestArchivePreview(t *testing.T) {
	m := &model{}
	r := summary{Title: strings.Repeat("查找原文", 40) + "标题尾部", MessageCount: 8, WorkspaceCwd: "/Users/demo/MemoDock"}
	r.Preview = r.Title
	title := conversationTitle(r.Title)
	if !strings.HasSuffix(title, "标题尾部") || m.listPreview(r, title) != "MemoDock  ·  8 条消息" {
		t.Fatal("长标题丢失或摘要重复")
	}
	r.Preview = "这是另外一条摘要"
	if m.listPreview(r, title) != r.Preview {
		t.Fatal("独立摘要应保留")
	}
	m.query, r.Snippet = "搜索", "搜索命中原文"
	if m.listPreview(r, title) != r.Snippet {
		t.Fatal("搜索结果应优先显示命中原文")
	}
	defer useEnglish.Store(useEnglish.Load())
	useEnglish.Store(true)
	r.Snippet, r.MatchedField = "附件命中：route.txt", "attachment"
	if m.listPreview(r, title) != "Attachment: route.txt" {
		t.Fatal("英文界面未翻译附件命中提示")
	}
	r.MatchedField = "content"
	if m.listPreview(r, title) != r.Snippet {
		t.Fatal("不应翻译用户消息里的相同前缀")
	}
}

func TestArchiveLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &model{
		ctx: ctx, connected: make(chan struct{}), delivery: new(app.Delivery),
		platforms: []platform{{ID: "codex", Name: "Codex", Category: "agent"}, {ID: "pi", Name: "Pi CLI", Category: "agent"}, {ID: "claude", Name: "Claude", Category: "web"}, {ID: "chatgpt", Name: "ChatGPT", Category: "web"}},
		stats:     stats{ByPlatform: map[string]int{"codex": 2, "claude": 1}},
		selected:  "a", rows: []summary{{ID: "a", Title: strings.Repeat("长标题", 40), UpdatedAt: "2000-05-02T12:00:00Z"}, {ID: "b", Title: "第二条"}},
		icons: map[string]gfx.Bitmap{},
	}
	dir := t.TempDir()
	if err := m.restoreLayout(dir); err != nil {
		t.Fatal(err)
	}
	m.loadSymbols()
	m.reader.summary = m.rows[0]
	m.reader.Messages = []message{
		{ID: "2", Role: "assistant", Content: "回复应使用可用的阅读宽度"},
		{ID: "1", Role: "user", Content: "缩放时保留阅读位置"},
	}
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1240, Height: 790, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) gfx.Rect {
		t.Helper()
		for _, h := range driver.Snapshot().Hits {
			if !h.IsLabel && !h.Backdrop && h.Label == label {
				return h.Bounds
			}
		}
		t.Fatalf("控件不可用 %s", label)
		return gfx.Rect{}
	}
	click := func(label string) {
		t.Helper()
		b := find(label)
		check(driver.Click(b.X+b.Width/2, b.Y+b.Height/2))
	}
	if body := find("消息正文"); body.Width < 666 {
		t.Fatalf("默认窗口正文过窄 %+v", body)
	}
	for _, label := range []string{"调整侧栏宽度", "调整对话列表宽度"} {
		b := find(label)
		x := b.X + b.Width/2
		check(driver.Press(x, 220, gfx.PointerButtonPrimary))
		check(driver.Move(x+40, 220))
		check(driver.Release(x+40, 220, gfx.PointerButtonPrimary))
		check(driver.Paint())
		if find(label).X <= b.X {
			t.Fatalf("未响应分栏拖动 %s", label)
		}
	}
	side, list := m.sidebarSplit.Pos, m.listSplit.Pos
	check(driver.Resize(980, 610))
	check(driver.Paint())
	// 停在窄窗口退出也要保留拖动时的宽度，不能记录被窗口压缩后的数值。
	restart := func(compact bool, sidebar, conversations float32) {
		t.Helper()
		check(m.flushLayout())
		next := &model{}
		check(next.restoreLayout(dir))
		if next.compact != compact || next.sidebarSplit.Pos != sidebar || next.listSplit.Pos != conversations ||
			next.folded != m.folded || next.showEmpty != m.showEmpty {
			t.Fatalf("窗口布局恢复错误 %+v", next.layout.saved)
		}
	}
	restart(false, side, list)
	if body := find("消息正文"); body.Width < 474 {
		t.Fatalf("最小窗口正文过窄 %+v", body)
	}
	for _, label := range []string{"目录", "查找", "复制全文", "专注", "更多", "导入与续聊"} {
		b := find(label)
		if b.Width < 20 || b.X+b.Width > 980 || b.X < 458 {
			t.Fatalf("窄窗工具栏被裁切 %s %+v", label, b)
		}
	}
	click("多选")
	check(driver.Paint())
	checkDate := func() {
		t.Helper()
		snap := driver.Snapshot()
		for i, text := range snap.Texts {
			if strings.HasPrefix(text.Value, "2000/05/") && text.Bounds.X < m.sidebarWidth()+m.listSplit.Pos {
				if text.Bounds.X+snap.TextWidths[i] > m.sidebarWidth()+m.listSplit.Pos-8 {
					t.Fatal("窄窗长标题挤掉了日期")
				}
				return
			}
		}
		t.Fatal("日期不可见")
	}
	checkDate()
	func() {
		defer useEnglish.Store(useEnglish.Load())
		useEnglish.Store(true)
		m.rows[0].UpdatedAt = time.Now().AddDate(0, 0, -1).Format(time.RFC3339)
		check(driver.Paint())
		snap := driver.Snapshot()
		for i, text := range snap.Texts {
			if text.Value == "Yesterday" && text.Bounds.X+snap.TextWidths[i] <= m.sidebarWidth()+m.listSplit.Pos-8 {
				return
			}
		}
		t.Fatal("窄窗列表未能完整显示英文日期")
	}()
	check(driver.Paint())
	click("选择对话：第二条")
	if !m.manage.selection["b"] || m.selected != "a" {
		t.Fatal("多选点击与打开对话的区域重叠")
	}
	click("完成")
	check(driver.Resize(1240, 790))
	check(driver.Paint())
	if side != m.sidebarSplit.Pos || list != m.listSplit.Pos {
		t.Fatal("重新放大后没有恢复拖动宽度")
	}
	// 行内收藏必须独立响应，不能顺带打开另一条对话。
	row := find("第二条")
	check(driver.Move(row.X+20, row.Y+20))
	var star gfx.Rect
	for _, h := range driver.Snapshot().Hits {
		b := h.Bounds
		if h.Label == "收藏" && b.Y >= row.Y && b.Y < row.Y+row.Height && b.X < row.X+row.Width {
			star = b
			break
		}
	}
	if star.Width == 0 {
		t.Fatal("悬停未显示收藏入口")
	}
	check(driver.Move(star.X+10, star.Y+10))
	check(driver.Click(star.X+10, star.Y+10))
	if !m.starring || m.selected != "a" {
		t.Fatal("行内收藏操作未生效或改变了选中的对话")
	}
	click("专注")
	if !m.readerOnly() {
		t.Fatal("未隐藏对话列表")
	}
	m.manage.filterOpen = true
	if !m.exitReader() || m.wideReading || !m.manage.filterOpen {
		t.Fatal("应先退出专注，再关闭筛选")
	}
	check(driver.Paint())
	click("专注")
	click("我的收藏")
	if m.wideReading || !m.starred {
		t.Fatal("切换收藏后没有恢复列表")
	}
	m.loading = false
	m.pane = "import"
	check(driver.Paint())
	click("更多Agent (1)")
	if !m.showEmpty[0] || m.showEmpty[1] {
		t.Fatal("展开Agent不应改变网页列表")
	}
	click("本地Agent")
	click("更多网站 (1)")
	if !m.folded[0] || !m.showEmpty[0] || !m.showEmpty[1] {
		t.Fatal("分组状态未生效")
	}
	click("切换侧栏")
	check(driver.Paint())
	restart(true, side, list)
	click("返回上一页")
	if !m.compact || m.pane != "" {
		t.Fatal("折叠后无法返回阅读")
	}
	check(driver.Paint())
	click("调整对话列表宽度")
	check(driver.Key(gfx.KeyRight, 0))
	check(driver.Paint())
	restart(true, side, list+16)
	click("搜索")
	revision := m.generation
	m.back = "relay"
	check(driver.Type("关键词"))
	if m.query != "关键词" || m.generation == revision || m.back != "" {
		t.Fatal("输入关键词未触发检索")
	}
	click("清除")
	if m.query != "" {
		t.Fatal("未清空搜索")
	}
}

func TestLocalSessionLinks(t *testing.T) {
	d := &continueDraft{transferState: transferState{info: transferInfo{Cwd: "/Atlas & maps"}, sessionID: "20261220_102030_abcdef"}}
	for target, link := range map[string]string{
		"hermes":    "hermes://open/20261220_102030_abcdef",
		"workbuddy": "workbuddy://chat/20261220_102030_abcdef",
		"zcode":     "zcode://workspace/open?path=%2FAtlas+%26+maps",
	} {
		d.target = target
		if d.sessionLink() != link || openPath(link, true) {
			t.Fatal("会话跳转入口与普通网页链接应分开处理", target)
		}
	}
	d.chooseTarget("codex")
	d.chooseTarget("hermes")
	if d.sessionLink() != "" {
		t.Fatal("切换目标后不能跳转到旧会话")
	}
}

func TestResumeDestination(t *testing.T) {
	t.Run("account", testResumeAccount)
	t.Run("store-removed", testResumeRemovedStore)
	d := &continueDraft{transferState: transferState{target: "gemini_cli", info: transferInfo{Cwd: "/Atlas' maps"}, sessionID: "qa-id"}}
	cmd := d.resumeCommand()
	if !strings.Contains(cmd, "gemini --resume 'qa-id'") || !strings.Contains(cmd, `'\''`) && !strings.Contains(cmd, "''") {
		t.Fatal("恢复命令没有保留路径边界", cmd)
	}
	d.target = "opencode"
	if !strings.Contains(d.resumeCommand(), "opencode --session 'qa-id'") {
		t.Fatal("没有指定要恢复的会话")
	}
	d.target = "hermes"
	if !strings.Contains(d.resumeCommand(), "hermes --resume 'qa-id' --profile 'default'") {
		t.Fatal("Hermes 恢复命令未指向已导入会话")
	}
	d.sessionPath = filepath.Join("profiles", "atlas-team", "state.db")
	if !strings.Contains(d.resumeCommand(), "--profile 'atlas-team'") {
		t.Fatal("恢复命令应使用导入时的配置")
	}
	d.applyTransferInfo(transferInfo{Cwd: "/other"})
	if d.resumeCommand() != "" || d.sessionID != "" {
		t.Fatal("切换项目后不能沿用旧的恢复命令")
	}
	d.chooseTarget("grok_bot")
	if d.webTarget() || d.destinationGroup() != "agent" {
		t.Fatal("桌面草稿不应交给网页扩展")
	}
	for _, text := range []string{"", "   ", "x\x00y", strings.Repeat("🚀", 501)} {
		if grokDraftLink(text) != "" {
			t.Fatal("不能截断或填入空白内容")
		}
	}
	for _, text := range []string{"A + B\n路径?x=1&send=true#test", strings.Repeat("🚀", 500)} {
		u, err := url.Parse(grokDraftLink(text))
		if err != nil || u.Scheme != "grokbot" || u.Host != "app" || u.Path != "/v1/prompt" || u.Fragment != "" || len(u.Query()) != 1 || u.Query().Get("text") != text {
			t.Fatal("草稿必须作为一个完整字段传给桌面端", err)
		}
	}
}

func testResumeAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	d := &continueDraft{transferState: transferState{target: "antigravity", info: transferInfo{Cwd: home}, sessionID: "qa-id"}}
	for _, dir := range []string{"antigravity-cli", "antigravity"} {
		d.sessionPath = filepath.Join(home, "profiles", "B", ".gemini", dir, "conversations", "qa-id.db")
		if d.resumeCommand() != "" || d.defaultAntigravityStore("antigravity") {
			t.Fatal("额外账号不能使用默认账号的恢复入口")
		}
		d.sessionPath = filepath.Join(home, ".gemini", dir, "conversations", "qa-id.db")
		if (dir == "antigravity-cli") != strings.Contains(d.resumeCommand(), "agy --resume 'qa-id'") {
			t.Fatal(dir, d.resumeCommand())
		}
	}
	if targetRootLabel("claude_code", "/a/person/profile/.claude/projects", "") == targetRootLabel("claude_code", "/b/person/profile/.claude/projects", "") {
		t.Fatal("同名末级目录必须能区分")
	}
}

func testResumeRemovedStore(t *testing.T) {
	m := &model{requests: make(chan []byte, 3), pending: map[int64]callback{}}
	m.reader.summary = summary{ID: "chat", SyncedAt: "v1"}
	m.openContinue()
	m.pending[1].done(json.RawMessage(`{"count":2,"cwd":"/work","targets":{"claude_code":true},"targetRoots":{"claude_code":["B","A"]}}`), nil)
	d := m.reading.draft
	d.sessionPath, d.sessionID, d.sessionReceipt, d.claudeID = "old.jsonl", "id", "saved", "desktop"
	m.checkTransfer(d)
	m.pending[2].done(json.RawMessage(`{"count":2,"cwd":"/work","targets":{"claude_code":false},"targetRoots":{"claude_code":["A"]}}`), nil)
	if !d.targetUnavailable() || d.selectedTargetRoot() != "B" || d.sessionPath != "" || d.sessionID != "" || d.claudeID != "" || d.sessionReceipt != "" {
		t.Fatal("原始目标失效时不能沿用回执或写入剩余账号")
	}
	m.startTransfer(d)
	if m.nextID != 2 {
		t.Fatal("重新选择账号前不应允许发起导入")
	}
	d.rememberTargetRoot("A")
	if d.targetUnavailable() || d.selectedTargetRoot() != "A" {
		t.Fatal("无法重新选择仍可用的会话库")
	}
}

func TestWorkBuddyTransferChoice(t *testing.T) {
	d := &continueDraft{}
	d.target = "workbuddy"
	d.info.TargetRoots = map[string][]string{"workbuddy": {"a", "b"}}
	if d.selectedTargetRoot() != "" || d.targetState(d.target) != tr("请选择账号") {
		t.Fatal("不能默认导入第一个账号")
	}
	d.rememberTargetRoot("b")
	d.sessionPath, d.sessionID = "file", "before"
	d.applyTransferInfo(transferInfo{TargetRoots: map[string][]string{"workbuddy": {"a"}}})
	if !d.targetUnavailable() || d.sessionPath != "" || d.sessionID != "" || d.selectedTargetRoot() != "b" {
		t.Fatal("原账号失效后，必须清理旧回执并重新选择")
	}
}
