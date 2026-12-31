package main

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestLayoutResumeReading(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	d := detail{summary: summary{ID: "resume", Platform: "codex", Title: "恢复长会话"}}
	for i := range 33 {
		d.Messages = append(d.Messages, message{ID: strconv.Itoa(i), Seq: i, Role: "assistant", Content: "第 " + strconv.Itoa(i+1) + " 条"})
	}
	d.Messages[20].Content = strings.Repeat("长消息的阅读位置。\n", 820)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func() (*model, *app.Driver) {
		t.Helper()
		m := &model{
			ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery),
			reader: d, selected: d.ID, rows: []summary{{ID: "other", Title: "另一条对话"}, d.summary},
		}
		check(m.restoreLayout(dir))
		page := ui.NewPage(ui.PageConfig{View: m.page})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{
			Width: m.layout.width, Height: m.layout.height, Invalidator: &m.wake,
		}), nil)
		check(err)
		t.Cleanup(driver.Close)
		return m, driver
	}
	m, driver := open()
	check(driver.Resize(1320, 735))
	m.focusReader(20)
	check(driver.Paint())
	check(driver.Paint())
	check(driver.Scroll(gfx.ScrollEvent{X: 760, Y: 270, DeltaY: 16200, Precise: true}))
	check(driver.Paint())
	start, offset := m.readingPosition()
	marker, found := m.reading.documents["20"].view.OffsetAt(gfx.Point{X: 695, Y: 258})
	before, ok := m.reading.documents["20"].view.CaretAt(marker)
	if start != 20 || offset < 15000 || !found || !ok || before.Y < 220 || before.Y > 290 {
		t.Fatalf("未滚动到长消息内的预期位置 %d/%v %+v", start, offset, before)
	}
	check(m.flushLayout())

	// 关闭后同步补入一条更早的消息，原先的段首下标已不再指向同一条原文。
	d.Messages = append([]message{{ID: "earlier", Role: "user", Content: "更早的问题"}}, d.Messages...)
	for i := range d.Messages {
		d.Messages[i].Seq = i
	}
	m, driver = open()
	p := m.layout.saved
	if p.Width != 1320 || p.Height != 735 || p.Conversation != d.ID || p.Start != start || p.Anchor != "20" || p.Offset != offset || p.Expanded != 1 {
		t.Fatalf("窗口或阅读偏好未保留 %+v", p)
	}
	for range 4 {
		check(driver.Paint())
		if i, y := m.readingPosition(); i != start+1 || y != offset || m.readingExpanded() != 1 {
			t.Fatalf("恢复后的段落或滚动位置不符 %d/%v", i, y)
		}
	}
	if after, ok := m.reading.documents["20"].view.CaretAt(marker); !ok || after.Y < before.Y-1 || after.Y > before.Y+1 {
		t.Fatalf("重新打开后同一行原文的可见位置不同，原先 %+v，实际 %+v", before, after)
	}
	m.selected = ""
	check(m.flushLayout())
	if p := m.layout.saved; p.Conversation != d.ID || p.Anchor != "20" || p.Start != start+1 || p.Offset != offset {
		t.Fatalf("过滤结果为空时丢失了最后阅读位置 %+v", p)
	}
	m.selected = "other"
	check(m.flushLayout())
	if p := m.layout.saved; p.Conversation != m.selected || p.Anchor != "" || p.Start != 0 || p.Offset != 0 || p.Expanded != 0 {
		t.Fatalf("切换会话尚未加载正文时沿用了旧位置 %+v", p)
	}
}

// 在真实设置行点击，观察系统调用是否跨过布局边界，随后验证页面仍能绘制。
func TestDataDirectoryAfterLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{delivery: new(app.Delivery)}
	directory := filepath.Join(t.TempDir(), "本地 数据")
	m.service.DataDir = directory
	duringLayout := false
	page := ui.NewPage(ui.PageConfig{View: func() {
		old := m.toast
		ui.Column().Fill().Children(m.dataDirectoryLine)
		if m.toast != old {
			duringLayout = true
		}
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 700, Height: 300, Delivery: m.delivery, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	click := func() {
		t.Helper()
		for _, h := range driver.Snapshot().Hits {
			if h.Label == tr("打开目录") && !h.IsLabel {
				if err := driver.Click(h.Bounds.X+8, h.Bounds.Y+8); err != nil {
					t.Fatal(err)
				}
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatal("未找到打开目录按钮")
	}
	click()
	if duringLayout || m.toast != tr("无法打开数据目录") {
		t.Fatal("打开目录在绘制中执行或错误没有反馈", m.toast)
	}
	if runtime.GOOS == "windows" && os.Getenv("MEMODOCK_TEST_ASSETS") != "" && os.Getenv("RUNNER_ENVIRONMENT") == "github-hosted" {
		// 仅在一次性GitHub验收机实际打开目录，本机测试不能弹出资源管理器。
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
		m.toast = ""
		click()
		if m.toast != "" || duringLayout {
			t.Fatal("Windows未接受打开目录请求", m.toast)
		}
	}
}

func TestLayoutResumeDefaults(t *testing.T) {
	dir := t.TempDir()
	read := func(data string) *model {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "desktop-layout.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		m := &model{reader: detail{summary: summary{ID: "a"}, Messages: []message{{ID: "first"}, {ID: "second"}}}}
		if err := m.restoreLayout(dir); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := read(`{"windowWidth":979,"windowHeight":99999,"conversationId":"a","readingStart":1,"readingOffset":-50}`)
	if i, y := m.readingPosition(); m.layout.width != defaultWindowWidth || m.layout.height != defaultWindowHeight || i != 1 || y != 0 {
		t.Fatalf("旧布局缺少消息标识或尺寸越界时的恢复异常 %+v %d/%v", m.layout, i, y)
	}
	for _, data := range []string{
		`{"conversationId":"a","readingAnchor":"gone","readingStart":1,"readingOffset":260,"expanded":1}`,
		`{"conversationId":"a","readingStart":2,"readingOffset":260,"expanded":1}`,
		`{"conversationId":"b","readingAnchor":"second","readingStart":1,"readingOffset":260,"expanded":1}`,
	} {
		m := read(data)
		if i, y := m.readingPosition(); i != 0 || y != 0 || m.readingExpanded() != 0 {
			t.Fatalf("失效的消息或不同会话不应恢复旧位置 %d/%v %s", i, y, data)
		}
	}
}

func TestLayoutResumeVisibleRow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m := &model{
		ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery),
		total: 96,
	}
	for i := range m.total {
		id := strconv.Itoa(i + 1)
		m.rows = append(m.rows, summary{ID: id, Title: "列表会话 " + id})
	}
	m.reader.summary = m.rows[24]
	m.selected = m.reader.ID
	dir := t.TempDir()
	check(os.WriteFile(filepath.Join(dir, "desktop-layout.json"), []byte(`{"conversationId":"`+m.selected+`"}`), 0600))
	check(m.restoreLayout(dir))
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	check(err)
	defer driver.Close()
	bounds := func(label string) gfx.Rect {
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == label {
				return hit.Bounds
			}
		}
		return gfx.Rect{}
	}
	assertVisible := func(index int) {
		t.Helper()
		check(driver.Paint())
		check(driver.Paint())
		item := m.rows[index]
		b := bounds(item.Title)
		if m.selected != item.ID || b.Height < 55 || b.Y < 85 || b.Bottom() > 568 {
			t.Fatalf("第 %d 行未完整显示，选中 %s，行区域 %+v", index+1, m.selected, b)
		}
	}
	assertVisible(24)
	// 首屏绘制早于服务就绪，随后普通刷新不能重建列表并把滚动位置重置到顶部。
	m.extraFilters(url.Values{})
	assertVisible(24)
	// 手动滚动离开选中行后不能一直吸回旧位置，下一次键盘选择才跟随。
	check(driver.Scroll(gfx.ScrollEvent{X: 300, Y: 280, DeltaY: -4000, Precise: true}))
	check(driver.Paint())
	if bounds(m.rows[0].Title).Height < 55 {
		t.Fatal("手动滚动被上次选中位置覆盖")
	}
	key := func(code gfx.Key, ch string) {
		t.Helper()
		check(driver.KeyDown(code, ch))
		check(driver.KeyUp(code, ch))
	}
	key(gfx.KeyUnknown, "j")
	assertVisible(25)
	search := bounds("搜索")
	if search.Width == 0 {
		t.Fatal("未找到搜索框")
	}
	check(driver.Click(search.X+20, search.Y+10))
	for i := 26; i < 38; i++ {
		key(gfx.KeyDown, "")
		assertVisible(i)
	}
	for i := 36; i >= 20; i-- {
		key(gfx.KeyUp, "")
		assertVisible(i)
	}
	key(gfx.KeyUnknown, "k")
	if m.query != "k" || m.selected != m.rows[20].ID {
		t.Fatal("列表跟随滚动时抢走了搜索框的输入焦点")
	}
}

func (m *model) restoreLayout(dir string) error {
	if err := m.loadLayout(dir); err != nil {
		return err
	}
	m.applyLayout()
	return nil
}
