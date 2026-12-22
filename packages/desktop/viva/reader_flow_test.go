package main

import (
	"encoding/json"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestReaderWordWrap(t *testing.T) {
	const text = "检查数据再写SQL，然后验证结果。"
	var canvas gfx.Canvas
	canvas.SetMeasurer(func(value string, size, weight float32) float32 {
		return float32(utf8.RuneCountInString(value)) * size
	})
	var doc markdown.Document
	readerParse(&doc, text)
	for _, size := range []float32{12, 15, 22} {
		var view components.MarkdownView
		// 行末刚好能放下 SQL，逗号需要换行时应与单词一起移动。
		view.Layout(&canvas, components.MarkdownStyle{Size: size}, &doc, 9*size)
		view.Paint(&canvas, components.MarkdownPaint{Clip: gfx.Rect{Width: 9 * size, Height: 500}})
		word, ok := view.CaretAt(strings.Index(text, "SQL"))
		last, good := view.CaretAt(strings.Index(text, "，"))
		if !ok || !good || word.Y != last.Y || word.Y == 0 || view.PlainText() != text {
			t.Fatalf("字号 %v 的标点断词或改变了正文，单词 %+v，标点 %+v，正文 %q", size, word, last, view.PlainText())
		}
	}
	const raw = "# 读取SQL，验证API。\n\n- 项目Codex，**核对SQL。**\n\n[文档](https://example.test)\n\n```sql\n-- 内容SQL，\n```"
	var original markdown.Document
	original.Parse(raw)
	readerParse(&doc, raw)
	var native, result components.MarkdownView
	native.Layout(&canvas, components.MarkdownStyle{}, &original, 280)
	result.Layout(&canvas, components.MarkdownStyle{}, &doc, 280)
	if native.PlainText() != result.PlainText() || result.Link(0) != "https://example.test" || len(result.Codes()) != 1 || result.Codes()[0].Text != "-- 内容SQL，" {
		t.Fatalf("断词处理改变了正文、链接或代码块 %q", result.PlainText())
	}
}

func TestReaderListMarkers(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{}
	m.reader.summary = summary{ID: "list", Platform: "codex"}
	m.reader.Messages = []message{{ID: "1", Role: "assistant", Content: "99. 对比两个来源的记录，再检查SQL，核对结果。"}}
	m.zoom = 7
	page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.read) }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 522, Height: 610}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	for _, text := range driver.Snapshot().Texts {
		if text.Value == "99." {
			if text.HasClip && text.Bounds.X < text.ClipOf.X-0.5 {
				t.Fatal("放大字号后序号左侧被裁切")
			}
			return
		}
	}
	t.Fatal("未显示有序列表序号")
}

func TestReaderPromptPreview(t *testing.T) {
	six := message{Role: "user", Content: "one\ntwo\nthree\nfour\nfive\nsix\n"}
	if readerPreview(six) != six.Content {
		t.Fatal("末尾的换行不应触发折叠")
	}
	padded := message{Role: "user", Content: strings.Repeat("\r\n", 8) + strings.Repeat("地图", 160)}
	if preview := readerPreview(padded); !strings.HasPrefix(preview, "地图") || !strings.HasSuffix(preview, "…") {
		t.Fatal("开头的空行遮住了提问预览")
	}
	for _, tc := range []struct{ name, code string }{
		{"lines", "one\ntwo\nthree\nfour\nfive\nsix\nseven\nlast"},
		{"characters", strings.Repeat("x", 300) + "\nlast"},
		{"latest", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			m := &model{platforms: []platform{{ID: "codex", Name: "Codex"}}}
			m.reader.summary = summary{ID: "chat", Platform: "codex", Title: "预览"}
			raw := "```text\n" + tc.code + "\n```"
			if tc.name == "latest" {
				raw = strings.Repeat("提问\n", 49) + "末行"
			}
			m.reader.Messages = []message{{ID: "q", Role: "user", Content: raw}}
			if tc.name != "latest" {
				m.reader.Messages = append(m.reader.Messages, message{ID: "a", Seq: 1, Role: "assistant", Content: "回复"})
			}
			m.reading.openLatest = tc.name == "latest"
			theme := ui.LightTheme()
			page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() { ui.Row().Fill().Children(m.read) }})
			d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 780, Height: 900, Invalidator: &m.wake}), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			paint := func() {
				t.Helper()
				for range 3 {
					if err := d.Paint(); err != nil {
						t.Fatal(err)
					}
				}
			}
			button := func(label string, click bool) bool {
				for _, hit := range d.Snapshot().Hits {
					if !hit.IsLabel && hit.Label == label {
						if click {
							b := hit.Bounds
							if err := d.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
								t.Fatal(err)
							}
						}
						return true
					}
				}
				return false
			}
			paint()
			if m.reading.documents["q"].raw != readerPreview(m.reader.Messages[0]) || !button("展开原文", false) {
				t.Fatal("未默认折叠长提问")
			}
			if button("复制代码", false) {
				t.Fatal("预览提供了截断代码的复制入口")
			}
			if tc.name == "latest" {
				view := &m.reading.documents["q"].view
				pos := strings.Index(view.PlainText(), "…")
				if caret, ok := view.CaretAt(pos); pos < 0 || !ok || caret.Y <= 0 || caret.Y >= 900 || m.reading.position.latest {
					t.Fatalf("未完成末条预览定位: %+v", caret)
				}
				m.jumpReader(0)
			} else {
				button("展开原文", true)
			}
			paint()
			doc := m.reading.documents["q"]
			if doc.raw != raw {
				t.Fatal("未恢复全文")
			}
			if tc.code != "" {
				codes := doc.view.Codes()
				if !button("复制代码", false) || len(codes) != 1 || codes[0].Text != tc.code {
					t.Fatalf("完整代码不可复制: %v", codes)
				}
			}
		})
	}
}

func TestReaderMessageFlow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{platforms: []platform{{ID: "codex", Name: "Codex"}}}
	start := time.Date(2026, 10, 1, 13, 59, 0, 0, time.Local)
	stamp := func(minutes int) string { return start.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339) }
	m.reader.summary = summary{ID: "chat", Platform: "codex", Title: strings.Repeat("很长的中英文 SQL 标题", 22), Model: strings.Repeat("test-model", 9), UpdatedAt: stamp(2)}
	for i, n := range []int{0, 0, 1, 0, 2} {
		role := "assistant"
		if i == 0 {
			role = "user"
		}
		m.reader.Messages = append(m.reader.Messages, message{Role: role, Seq: i * 2, ID: strconv.Itoa(i), CreatedAt: stamp(n), Content: "测试消息 " + strconv.Itoa(i)})
	}
	if readerAdjacent(m.reader.Messages[0], m.reader.Messages[1]) ||
		!readerAdjacent(m.reader.Messages[2], m.reader.Messages[3]) ||
		readerAdjacent(m.reader.Messages[1], message{Role: "assistant", CreatedAt: stamp(90)}) {
		t.Fatal("角色变化、短暂倒序或间隔过长的分组错误")
	}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() { ui.Row().Fill().Children(m.read) }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 474, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for _, w := range []int{474, 666, 690} {
		if w == 666 {
			theme = ui.DarkTheme()
			m.zoom = 7
		}
		if w == 690 {
			m.zoom = 0
		}
		if err := driver.Resize(w, 610); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		snap := driver.Snapshot()
		var titles, headers, dates int
		for _, text := range snap.Texts {
			if text.Style.Size == 19 {
				titles++
			}
			if text.Value == "Codex" {
				headers++
			}
			if text.Value == localStamp(stamp(2), time.Now(), true) {
				dates++
			}
		}
		if titles == 0 || titles > 2 || headers != 1 || dates != 1 {
			t.Fatalf("宽度 %d 标题行数 %d、同组消息标题 %d、更新时间 %d", w, titles, headers, dates)
		}
		counts := map[string]int{}
		for _, hit := range snap.Hits {
			if hit.IsLabel || hit.Backdrop || hit.Label == "" {
				continue
			}
			counts[hit.Label]++
			b := hit.Bounds
			if b.X < 0 || b.X+b.Width > float32(w)+1 || b.Width <= 0 || b.Y+b.Height > 611 {
				t.Fatalf("宽度 %d 的控件 %q 被裁切 %+v", w, hit.Label, b)
			}
		}
		for _, action := range []string{"目录", "查找", "复制全文", "专注", "更多", "导入与续聊"} {
			if counts[action] != 1 {
				t.Errorf("宽度 %d 标题区缺少 %s", w, action)
			}
		}
		if counts["复制"] != 5 || counts["加入接力"] != 5 {
			t.Fatalf("宽度 %d 分组后未保留单条操作 %+v", w, counts)
		}
		if counts["回到开头"] != 0 {
			t.Fatal("首屏仍显示回到开头")
		}
		var previous float32
		for i, msg := range m.reader.Messages {
			d := m.reading.documents[msg.ID]
			caret, ok := d.view.CaretAt(0)
			if !ok || caret.Y <= previous || i >= 2 && caret.Y-previous > 48 || d.view.PlainText() != msg.Content {
				t.Fatalf("宽度 %d 第 %d 条位置错误 %+v，上一条 %v", w, i, caret, previous)
			}
			if i == 0 && caret.X < float32(w)/2 {
				t.Fatalf("宽度 %d 短提问未靠右 %+v", w, caret)
			}
			previous = caret.Y
		}
	}
	m.focusReader(6)
	if m.reading.target != 3 || m.reading.start != 3 {
		t.Fatal("分组后无法按原序号定位")
	}
	m.reader.Messages[0].Content = strings.Repeat("滚动后返回原文开头。\n", 40)
	m.seekReader(0)
	for range 2 {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	if got := m.reading.documents["0"].raw; got != strings.Repeat("滚动后返回原文开头。\n", 5)+"滚动后返回原文开头。…" {
		t.Fatalf("长提问预览不符 %q", got)
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "展开原文" && !hit.IsLabel {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	for range 2 {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	if got := m.reading.documents["0"].raw; got != strings.Repeat("滚动后返回原文开头。\n", 40) {
		t.Fatal("展开后没有恢复完整提问")
	}
	if err := driver.Scroll(gfx.ScrollEvent{X: 180, Y: 275, DeltaY: 260, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "回到开头" {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			if caret, ok := m.reading.documents["0"].view.CaretAt(0); !ok || caret.Y < 100 || caret.Y > 200 {
				t.Fatalf("未回到首条正文 %+v", caret)
			}
			return
		}
	}
	t.Fatal("离开首屏后仍缺少回到开头")
}

func TestReaderResumeLongPage(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := detail{summary: summary{ID: "resume", Platform: "codex"}}
	for i := range 23 {
		d.Messages = append(d.Messages, message{ID: strconv.Itoa(i), Seq: i, Role: "assistant", Content: "第 " + strconv.Itoa(i+1) + " 条"})
	}
	d.Messages[10].Content = strings.Repeat("本机阅读位置验证。\n", 820)
	newReader := func() (*model, *app.Driver) {
		t.Helper()
		m := &model{reader: d}
		m.prepareReaderDetails()
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Row().Fill().Children(func() {
				if m.pane == "" {
					m.read()
				}
			})
		}})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 666, Height: 610, Invalidator: &m.wake}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(driver.Close)
		return m, driver
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m, driver := newReader()
	// 准确定位会展开超长原文，滚轮进入默认 6000 字预览之外的正文。
	m.focusReader(10)
	check(driver.Paint())
	check(driver.Paint())
	check(driver.Scroll(gfx.ScrollEvent{X: 160, Y: 270, DeltaY: 16200, Precise: true}))
	check(driver.Paint())
	start, offset := m.readingPosition()
	mask := m.readingExpanded()
	marker, found := m.reading.documents["10"].view.OffsetAt(gfx.Point{X: 110, Y: 258})
	before, ok := m.reading.documents["10"].view.CaretAt(marker)
	if start != 10 || offset < 15000 || mask != 1 || !found || !ok || before.Y < 220 || before.Y > 290 {
		t.Fatalf("没有采样真实滚动位置 %d %v %b %+v", start, offset, mask, before)
	}
	m, driver = newReader()
	m.restoreReadingPosition(start, offset)
	m.restoreReadingExpanded(mask)
	assertPosition := func(want int) {
		t.Helper()
		if i, y := m.readingPosition(); i != want || y != offset {
			t.Fatalf("恢复位置被覆盖，预期 %d/%v，实际 %d/%v", want, offset, i, y)
		}
	}
	assertPosition(start)
	for range 4 {
		check(driver.Paint())
		assertPosition(start)
	}
	if after, ok := m.reading.documents["10"].view.CaretAt(marker); !ok || after.Y != before.Y || m.reading.position.restoring {
		t.Fatalf("恢复后的原文位置不一致，原先 %+v，恢复后 %+v", before, after)
	}
	m.pane = "settings"
	check(driver.Paint())
	m.pane = ""
	check(driver.Paint())
	assertPosition(start)
	m.reader.Messages = append([]message{{ID: "earlier", Role: "user", Content: "更早的对话"}}, m.reader.Messages...)
	m.reader.SyncedAt = "update"
	for range 3 {
		check(driver.Paint())
		assertPosition(start + 1)
	}
	m.reader.Messages[11].Attachments = []json.RawMessage{json.RawMessage(`{"id":"backfill","filename":"追加附件.txt"}`)}
	m.reader.AttachmentCount++
	for range 3 {
		check(driver.Paint())
		assertPosition(start + 1)
	}
	if len(m.reading.page.files["10"]) != 1 {
		t.Fatal("仅附件变化时仍使用旧页面缓存")
	}
	m.restoreReadingPosition(start+1, offset)
	m.focusReader(1)
	check(driver.Paint())
	if i, y := m.readingPosition(); i != 2 || y != 0 || m.reading.target != 2 {
		t.Fatalf("手动跳转被旧位置覆盖 %d/%v", i, y)
	}
	m.restoreReadingPosition(start+1, offset)
	m.reader.ID = "other"
	check(driver.Paint())
	if i, y := m.readingPosition(); i != 0 || y != 0 || m.readingExpanded() != 0 {
		t.Fatalf("切换会话后仍沿用旧位置 %d/%v", i, y)
	}
	// 旧布局从一段的第一条开始记录偏移，可能落在多条消息之后。
	m.restoreReadingPosition(0, 260)
	for range 20 {
		check(driver.Paint())
	}
	if i, y := m.readingPosition(); i < 2 || m.reading.position.restoring || m.reading.list.RowOffset(i)+y < 259 || m.reading.list.RowOffset(i)+y > 261 {
		t.Fatalf("跨消息偏移未换算为当前阅读位置 %d/%v", i, y)
	}
	// 原文缩短后只能滚到新的内容末尾，不持续重试或锁住后续滚动。
	m.restoreReadingPosition(len(m.reader.Messages)-1, offset)
	for range 3 {
		check(driver.Paint())
	}
	if !m.reading.list.AtEnd() || m.reading.position.restoring {
		t.Fatal("原文缩短后未按可用高度停止恢复")
	}
	m.restoreReadingPosition(len(m.reader.Messages)+1, offset)
	if i, y := m.readingPosition(); i != 0 || y != 0 {
		t.Fatalf("失效的页首仍用于恢复 %d/%v", i, y)
	}
}

func TestReaderResumeBeforeMarkdownLayout(t *testing.T) {
	m := &model{reader: detail{summary: summary{ID: "startup"}, Messages: []message{{ID: "first"}}}}
	m.prepareReaderDetails()
	m.restoreReadingPosition(0, 314)
	scroll := &ui.ScrollState{}
	// 首屏和后台就绪可能先后排版同一份单行占位，随后正文才给出真实高度。
	for _, height := range []float32{449, 449, 1961} {
		m.beginReaderScroll(scroll)
		scroll.Viewport, scroll.Content = 518, height
		scroll.Offset = min(scroll.Offset, scroll.Max())
		m.finishReaderScroll(scroll)
		if _, offset := m.readingPosition(); offset != 314 {
			t.Fatalf("首屏占位覆盖阅读位置，内容高度 %v，偏移 %v", height, offset)
		}
	}
	if scroll.Offset != 314 || m.reading.position.restoring {
		t.Fatal("正文排版后未完成定位")
	}
	scroll.Offset = 0
	m.beginReaderScroll(scroll)
	if _, y := m.readingPosition(); y != 0 {
		t.Fatal("用户回到顶部后位置被恢复逻辑覆盖")
	}
}

func TestReaderOpenLatest(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := detail{summary: summary{ID: "latest", Platform: "codex", Title: "接着读最后一轮"}}
	for i := range 32 {
		role := "assistant"
		if i%2 == 0 {
			role = "user"
		}
		d.Messages = append(d.Messages, message{ID: strconv.Itoa(i), Seq: i, Role: role, Content: "第 " + strconv.Itoa(i+1) + " 条"})
	}
	const marker = "最新回复的最后一行"
	d.Messages[31].Content = strings.Repeat("末尾原文很长。\n\n", 850) + marker
	d.Messages[31].Thinking = "不自动展开的思考"
	m := &model{
		ctx: t.Context(), connected: make(chan struct{}), delivery: new(app.Delivery),
		rows: []summary{{ID: "other", Title: "其他会话"}, d.summary}, selected: "other",
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	check(err)
	defer driver.Close()
	click := func(label string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel {
				check(driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2))
				return
			}
		}
		t.Fatal("未找到 " + label)
	}
	assertEnd := func() {
		t.Helper()
		for range 5 {
			check(driver.Paint())
		}
		r := &m.reading
		doc := r.documents["31"]
		if doc == nil || r.start != len(m.reader.Messages)-1 || r.target != -1 || r.thoughts["31"] || r.position.latest {
			t.Fatalf("未按顺序打开最后一段 %d/%d，位置 %+v", r.start, r.target, r.position)
		}
		pos := strings.Index(doc.view.PlainText(), marker)
		if caret, ok := doc.view.CaretAt(pos); pos < 0 || !ok || caret.Y < 400 || caret.Y > 555 {
			t.Fatalf("最后一行不可见，文本位置 %d，坐标 %+v，滚动 %+v", pos, caret, r.position)
		}
	}
	click(d.Title)
	// 详情加载前会有空帧，不能提前消费本次打开请求。
	check(driver.Paint())
	m.reader = d
	assertEnd()
	click("回到开头")
	check(driver.Paint())
	if start, y := m.readingPosition(); start != 0 || y != 0 {
		t.Fatalf("回到开头后仍吸附在末尾 %d/%v", start, y)
	}
	m.query, m.reading.inherited, m.reading.text = "列表词", "列表词", "原文"
	m.reading.searching = true
	cancelled := false
	m.reading.stopSearch = func() { cancelled = true }
	check(driver.Paint())
	click("回到最新")
	assertEnd()
	if !cancelled || m.reading.searching || m.reading.text != "" || m.query != "列表词" {
		t.Fatal("回到最新应结束未完成的检索并保留列表条件")
	}
	m.query, m.reading.inherited = "", ""
	click("回到开头")
	check(driver.Paint())
	click(d.Title)
	assertEnd()

	_, bottom := m.readingPosition()
	check(driver.Scroll(gfx.ScrollEvent{X: 710, Y: 220, DeltaY: -510, Precise: true}))
	check(driver.Paint())
	start, offset := m.readingPosition()
	if offset >= bottom {
		t.Fatalf("打开后仍强制滚动到末尾 %v/%v", offset, bottom)
	}
	m.reader.Messages = append(m.reader.Messages, message{ID: "next", Seq: 32, Role: "user", Content: "同步补入的新消息"})
	for range 4 {
		check(driver.Paint())
	}
	if i, y := m.readingPosition(); i != start || y != offset {
		t.Fatalf("同步覆盖了手动阅读位置 %d/%v → %d/%v", start, offset, i, y)
	}
	m.openReaderRow(d.ID)
	m.focusReader(4)
	check(driver.Paint())
	if m.reading.start != 4 || m.reading.target != 4 {
		t.Fatal("原文跳转被待处理的末尾定位覆盖")
	}
	m.query, m.reading.inherited, m.reading.text = "定位", "定位", "定位"
	click(d.Title)
	check(driver.Paint())
	if m.reading.start != 4 || m.reading.target != 4 {
		t.Fatal("再次点击搜索结果时覆盖了搜索定位")
	}
	m.query = ""
	click("其他会话")
	m.reader = detail{summary: m.rows[0], Messages: d.Messages[30:]}
	assertEnd()
	m.openReaderRow(m.selected)
	m.restoreReadingPosition(0, 260)
	check(driver.Paint())
	if _, y := m.readingPosition(); y != 260 {
		t.Fatalf("恢复阅读时既有位置被末尾覆盖 %v", y)
	}
}

func TestReaderWheelHistory(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{ctx: t.Context()}
	m.reader.summary = summary{ID: "wheel", Platform: "codex"}
	for i := 1; i <= 36; i++ {
		role := "assistant"
		if i%4 == 1 {
			role = "user"
		}
		id := strconv.Itoa(i)
		body := "row-" + id
		if i%6 == 0 || i == 17 {
			body += strings.Repeat("\n\nlong reply", 10)
		}
		m.reader.Messages = append(m.reader.Messages, message{ID: id, Seq: i, Role: role, Content: body})
	}
	m.prepareReader()
	m.readLatest()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.read) }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 670, Height: 610, Invalidator: &m.wake}), nil)
	check(err)
	defer driver.Close()
	paint := func() {
		for range 4 {
			check(driver.Paint())
		}
	}
	paint()
	if !m.reading.list.AtEnd() {
		t.Fatal("应先看到末尾消息")
	}
	// 只统计视口内实际绘出的正文，不能把屏外预排版或尚在缓存的消息算成已读到。
	for _, delta := range []float32{-91, 97} {
		seen := map[string]bool{}
		for step := 0; step < 120; step++ {
			for _, text := range driver.Snapshot().Texts {
				y := text.Bounds.Y + text.Bounds.Height/2
				if strings.HasPrefix(text.Value, "row-") && (!text.HasClip || y >= text.ClipOf.Y && y < text.ClipOf.Y+text.ClipOf.Height) {
					seen[text.Value] = true
				}
			}
			i, y := m.readingPosition()
			if delta < 0 && i == 0 && y == 0 || delta > 0 && m.reading.list.AtEnd() {
				break
			}
			check(driver.Scroll(gfx.ScrollEvent{X: 270, Y: 302, DeltaY: delta, Precise: true}))
			paint()
		}
		for i := 1; i <= 36; i++ {
			if !seen["row-"+strconv.Itoa(i)] {
				t.Errorf("滚动方向 %v 时未看到第 %d 条消息", delta, i)
			}
		}
	}
	m.focusReader(11)
	paint()
	check(driver.Scroll(gfx.ScrollEvent{X: 270, Y: 302, DeltaY: -200, Precise: true}))
	paint()
	if r := &m.reading; r.target != 10 || r.start >= 10 {
		t.Fatalf("定位第11条后不能向上阅读，目标 %d，首行 %d", r.target, r.start)
	}
	// 命中行和手动滚到的行不同。同步后继续看手动选择的位置，保留原文高亮。
	start, offset := m.readingPosition()
	m.reader.SyncedAt = "refresh"
	paint()
	if i, y := m.readingPosition(); i != start || y != offset || m.reading.target != 10 {
		t.Fatalf("同步改变了滚动位置或原文高亮 %d/%v → %d/%v，目标 %d", start, offset, i, y, m.reading.target)
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == tr("上段") || hit.Label == tr("下段") {
			t.Fatal("对话中仍显示分页操作")
		}
	}
}

func TestReaderQuestionNavigation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		for _, width := range []int{474, 900} {
			raw := strings.Repeat("离线地图 Atlas\n", 50) + "Station42"
			q := message{Seq: 7, ID: "q", Role: "user", Content: raw, CreatedAt: "2026-01-01T00:00:00Z",
				Attachments: []json.RawMessage{json.RawMessage(`{"id":"plan","filename":"atlas-route.md"}`)}}
			d := detail{summary: summary{ID: "route", Platform: "codex", Title: "Atlas"}, Messages: []message{
				q, {Seq: 8, ID: "r", Role: "assistant", Content: strings.Repeat("Next step\n", 28)},
			}}
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			open := func() (*model, *app.Driver) {
				m := &model{ctx: t.Context(), reader: d, zoom: 4}
				m.prepareReaderDetails()
				page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.read) }})
				driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: width, Height: 680, Invalidator: &m.wake}), nil)
				check(err)
				return m, driver
			}
			m, driver := open()
			paint := func() {
				for range 6 {
					check(driver.Paint())
				}
			}
			paint()
			if m.reading.documents["q"].raw == raw || !strings.HasSuffix(m.reading.documents["q"].raw, "…") {
				t.Fatal("普通阅读应折叠长提问")
			}
			m.reading.text = "Station42"
			m.finishReaderSearch(readerHits(d.Messages, m.reading.text, nil))
			paint()
			caret := func() float32 {
				t.Helper()
				doc := m.reading.documents["q"]
				if doc == nil || doc.raw != raw || !m.reading.expanded["q"] {
					t.Fatal("未展开包含搜索词的原文")
				}
				pos, ok := doc.view.CaretAt(strings.Index(doc.view.PlainText(), "Station42"))
				if !ok || pos.Y < 50 || pos.Y > 630 {
					t.Fatalf("命中词不在视口内 %d %+v", width, pos)
				}
				return pos.Y
			}
			caret()
			// 重启时搜索栏已关闭，两次对照保持相同的可视区域。
			m.searchInside("", false)
			paint()
			before := caret()
			start, offset := m.readingPosition()
			mask := m.readingExpanded()
			driver.Close()
			m, driver = open()
			m.restoreReadingPosition(start, offset)
			m.restoreReadingExpanded(mask)
			paint()
			if after := caret(); before != after {
				t.Errorf("展开后的阅读位置漂移 %v→%v", before, after)
			}
			m.pane = "attachments"
			a := &attachment{ID: "plan", MessageID: "q", ConversationID: d.ID, MessageSeq: 2}
			m.locatingAttachment = a
			m.finishAttachmentSource(a, d, nil)
			paint()
			if m.back != "attachments" || m.reading.targetID != "q" || m.reader.Messages[0].Content != raw {
				t.Error("附件原文未定位到正确提问")
			}
			visible := false
			for _, hit := range driver.Snapshot().Hits {
				if hit.Label == tr("查看附件 ")+"atlas-route.md" && !hit.IsLabel {
					visible = hit.Bounds.Y >= 50 && hit.Bounds.Y+hit.Bounds.Height <= 640
				}
			}
			if !visible {
				t.Errorf("定位后目标附件不在阅读区，宽度 %d", width)
			}
			for _, hit := range driver.Snapshot().Hits {
				if hit.Label == tr("收起原文") && !hit.IsLabel {
					b := hit.Bounds
					check(driver.Click(b.X+b.Width/2, b.Y+b.Height/2))
					break
				}
			}
			paint()
			if doc := m.reading.documents["q"]; doc == nil || doc.raw == raw || m.reading.start != 0 {
				t.Error("收起长提问后丢失了原阅读位置")
			}
			driver.Close()
		}
	}
}
