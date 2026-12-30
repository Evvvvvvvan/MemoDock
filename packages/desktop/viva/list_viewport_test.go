package main

import (
	"encoding/json"
	"runtime"
	"slices"
	"strconv"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestListResume(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func(insert int) (*model, *app.Driver) {
		t.Helper()
		m := &model{requests: make(chan []byte, 2), pending: map[int64]callback{}}
		for i := -insert; i < 90; i++ {
			id := strconv.Itoa(i)
			m.rows = append(m.rows, summary{ID: "c" + id, Title: "对话" + id})
			m.attachList = append(m.attachList, attachment{ID: "f" + id, Filename: id + ".txt"})
		}
		m.total, m.attachTotal = len(m.rows), len(m.attachList)
		m.reader.summary = m.rows[insert]
		m.selected = m.reader.ID
		check(m.restoreLayout(dir))
		page := ui.NewPage(ui.PageConfig{View: m.page})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1240, Height: 790, Invalidator: &m.wake}), nil)
		check(err)
		check(driver.Paint())
		return m, driver
	}
	m, driver := open(0)
	scroll := func(x, delta float32) {
		t.Helper()
		check(driver.Scroll(gfx.ScrollEvent{X: x, Y: 285, DeltaY: delta, Precise: true}))
		check(driver.Paint())
	}
	scroll(345, 61*60+33)
	m.openView("attachments", "")
	check(driver.Paint())
	scroll(705, 67*50+17)
	chat := listPosition{ID: "c60", Index: 60, Inset: 33}
	file := listPosition{ID: "f50", Index: 50, Inset: 17}
	assert := func() {
		t.Helper()
		if m.chatView.position != chat || m.fileView.position != file || m.selected != "c0" {
			t.Fatalf("列表位置或独立选中状态不符 %+v %+v %s", m.chatView.position, m.fileView.position, m.selected)
		}
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == "下一页" || hit.Label == "上一页" {
				t.Fatalf("列表仍包含翻页按钮 %q", hit.Label)
			}
		}
	}
	assert()
	m.goBack()
	check(driver.Paint())
	assert()
	m.openView("attachments", "")
	check(driver.Paint())
	assert()
	check(m.flushLayout())
	driver.Close()
	m, driver = open(1)
	defer driver.Close()
	if m.pane != "attachments" || m.layout.saved.Conversation != "c0" {
		t.Fatal("未恢复关闭时的页面或会话")
	}
	file.Index++
	if m.fileView.position != file {
		t.Fatalf("重启后附件列表未跟随原记录 %+v", m.fileView.position)
	}
	m.goBack()
	check(driver.Paint())
	chat.Index++
	assert()
}

func TestListWindow(t *testing.T) {
	m := &model{requests: make(chan []byte, 2), pending: map[int64]callback{}}
	v := &m.chatView
	ids := make([]string, listWindowSize*3)
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}
	v.replace(ids, 0)
	rows := slices.Clone(ids[:listWindowSize])
	read := func(first int) func() {
		t.Helper()
		v.observe(float32(first)*61, 61)
		for range 2 {
			loadListWindow(m, v, first, first+10, &rows, "searchConversations", "")
		}
		if !v.fetching || len(m.requests) != 1 {
			t.Fatal("缺少预取或重复请求")
		}
		var req struct {
			ID   int64
			Args []struct{ IDs []string }
		}
		if err := json.Unmarshal(<-m.requests, &req); err != nil {
			t.Fatal(err)
		}
		items := req.Args[0].IDs
		if len(items) == 0 || len(items) >= listWindowSize {
			t.Fatalf("未复用相邻窗口 %d", len(items))
		}
		raw, err := json.Marshal(map[string]any{"items": items})
		if err != nil {
			t.Fatal(err)
		}
		return func() { m.dispatch(packet{ID: req.ID, Result: raw}) }
	}
	for _, first := range []int{80, 119, 84, 44, 6} {
		read(first)()
		if v.fetching || v.failed || !slices.Equal(rows, ids[v.start:v.start+listWindowSize]) || first < v.start || first+10 > v.start+len(rows) {
			t.Fatalf("双向补齐后顺序不符 %d/%d", first, v.start)
		}
	}
	reversed := read(80)
	v.observe(0, 61)
	reversed()
	if v.start != 0 || rows[0] != ids[0] {
		t.Fatal("折返后丢失了仍在屏幕上的记录")
	}
	stale := read(80)
	v.changeScope("codex", "")
	rows = []string{"new"}
	v.replace(rows, 0)
	stale()
	if !slices.Equal(rows, []string{"new"}) || v.start != 0 {
		t.Fatal("旧响应覆盖了新筛选")
	}
	v.position = listPosition{ID: "gone", Index: 4, Inset: 7}
	v.replace([]string{"a", "b", "c"}, 0)
	if v.position != (listPosition{ID: "c", Index: 2, Inset: 7}) {
		t.Fatal("记录已删除时没有退到最近的有效位置")
	}
	m.starred, m.selected = true, "b"
	m.listFilters()
	m.manage.selection = map[string]bool{"a": true, "b": true, "offscreen": true}
	m.search(false, true)
	m.dispatch(packet{ID: m.nextID, Result: json.RawMessage(`{"ids":["b","offscreen"],"items":[{"id":"b"}],"selected":{"id":"b"}}`)})
	if len(m.manage.selection) != 2 || !m.manage.selection["b"] || !m.manage.selection["offscreen"] {
		t.Fatal("刷新收藏应排除已取消收藏的对话并保留屏幕外的有效选择")
	}
	m.search(false, true)
	m.dispatch(packet{ID: m.nextID, Error: "failed"})
	if !m.chatView.failed {
		t.Fatal("刷新失败后不得沿用旧结果批量操作")
	}
	before := m.nextID
	m.applyBatch("star")
	if m.nextID != before || m.manage.busy {
		t.Fatal("检索失败时仍提交了批量操作")
	}
}

func TestListClearFilters(t *testing.T) {
	dir := t.TempDir()
	m := &model{}
	if err := m.restoreLayout(dir); err != nil {
		t.Fatal(err)
	}
	chat := listPosition{ID: "chat", Index: 110, Inset: 19}
	file := listPosition{ID: "file", Index: 82, Inset: 16}
	m.chatView.position, m.fileView.position = chat, file
	m.query, m.attachQuery, m.attachKind = "query", "png", "image"
	m.manage.sourceArchive = "archived"
	m.manage.project = "/Atlas"
	m.manage.selection = map[string]bool{"chat": true}
	m.listFilters()
	if m.manage.selection != nil || m.listFilters().Get("sourceArchive") != "archived" {
		t.Fatal("更换归档筛选应清除原范围的多选")
	}
	m.chatView.changeScope(m.manage.scope, m.query)
	m.fileView.changeScope(m.attachKind, m.attachQuery)
	m.chatView.position = listPosition{ID: "match", Index: 4, Inset: 9}
	m.fileView.position = listPosition{ID: "match.png", Index: 12, Inset: 11}
	if err := m.flushLayout(); err != nil {
		t.Fatal(err)
	}
	next := &model{}
	if err := next.restoreLayout(dir); err != nil {
		t.Fatal(err)
	}
	if next.query != m.query || next.attachQuery != m.attachQuery || next.attachKind != m.attachKind || next.manage.sourceArchive != "archived" || next.manage.project != "/Atlas" || next.projects.tab != "projects" ||
		next.chatView.position != m.chatView.position || next.fileView.position != m.fileView.position {
		t.Fatal("筛选条件和对应位置需要一起恢复")
	}
	next.query, next.attachQuery, next.attachKind = "", "", "all"
	next.resetFilters()
	next.listFilters()
	next.chatView.changeScope(next.manage.scope, "")
	next.fileView.changeScope(next.attachKind, "")
	if next.chatView.position != chat || next.fileView.position != file {
		t.Fatal("重启后清除筛选应返回原列表位置")
	}
	p := next.currentLayout()
	if p.ChatQuery != "" || p.AgentArchive != "" || p.ChatProject != "" || p.FileQuery != "" || p.AllChats.ID != "" || p.AllFiles.ID != "" {
		t.Fatal("清除筛选后仍会写入旧查询或冗余位置")
	}
}

func TestProjectTree(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		m := &model{ctx: t.Context(), icons: map[string]gfx.Bitmap{}, pending: map[int64]callback{}, requests: make(chan []byte, 12)}
		m.sidebarSplit.Pos = 184
		m.loadSymbols()
		page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.sidebar) }})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
		if err != nil {
			t.Fatal(err)
		}
		find := func(label string) gfx.Rect {
			t.Helper()
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			for _, h := range driver.Snapshot().Hits {
				if !h.Backdrop && !h.IsLabel && h.Label == label {
					return h.Bounds
				}
			}
			return gfx.Rect{}
		}
		click := func(label string) {
			t.Helper()
			b := find(label)
			if b.Width < 12 || b.Height < 12 || b.X+b.Width > m.sidebarSplit.Pos {
				t.Fatal("缺失项目操作", label, b)
			}
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
		}
		click(tr("按项目"))
		if m.projects.tab != "projects" || m.pending[1].done == nil {
			t.Fatal("未按需读取项目")
		}
		m.pending[1].done(json.RawMessage(`[{"directory":"/one/Atlas","count":3},{"directory":"/two/Atlas","count":2},{"directory":"","count":1}]`), nil)
		if find("/one/Atlas").X <= find("/one/").X {
			t.Fatal("子项目没有缩进")
		}
		click("/one/")
		if find("/one/Atlas").Width != 0 || find("/two/Atlas").Width == 0 {
			t.Fatal("同名项目不能联动折叠")
		}
		m.query, m.filter = "map", "codex"
		m.manage.selection = map[string]bool{"old": true}
		click("/two/Atlas")
		if m.listFilters().Get("workspaceCwd") != "/two/Atlas" || m.manage.selection != nil || m.filter != "codex" || m.query != "map" {
			t.Fatal("切换项目应保留检索条件并清除旧选择")
		}
		click(tr("未指定项目"))
		if !m.listFilters().Has("workspaceCwd") || m.listFilters().Get("workspaceCwd") != "" {
			t.Fatal("未指定项目不同于全部项目")
		}
		click(tr("全部项目"))
		if m.listFilters().Has("workspaceCwd") {
			t.Fatal("未清除项目条件")
		}
		driver.Close()
	}
}
