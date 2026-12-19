package main

import (
	"runtime"
	"strconv"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestAttachmentScrollAndZoom(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m := &model{pane: "attachments"}
	m.attachTotal = pageSize + 2
	for i := range pageSize {
		id := strconv.Itoa(i)
		m.attachList = append(m.attachList, attachment{ID: id, Filename: id + ".png", MimeType: "image/png"})
	}
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	check(err)
	defer driver.Close()
	bounds := func(label string) gfx.Rect {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Backdrop && hit.Label == label && hit.Bounds.Height > 0 {
				return hit.Bounds
			}
		}
		t.Fatalf("缺少控件 %s", label)
		return gfx.Rect{}
	}
	click := func(label string) {
		t.Helper()
		b := bounds(label)
		check(driver.Click(b.X+b.Width/2, b.Y+b.Height/2))
		check(driver.Paint())
	}
	check(driver.Scroll(gfx.ScrollEvent{X: 530, Y: 225, DeltaY: 1123, Precise: true}))
	check(driver.Paint())
	const target = "查看附件 19.png"
	y := bounds(target).Y
	if m.attachScroll < 1000 || y < 90 || y > 500 {
		t.Fatal("未定位到页面中段", m.attachScroll, y)
	}
	click(target)
	m.attachmentPreview.LocalPath = "fixture.png"
	m.picture = gfx.Bitmap{ID: 1234, Width: 410, Height: 1600, Stride: 1640, Pix: make([]byte, 1640*1600)}
	check(driver.Paint())
	scale := func(expected string) {
		t.Helper()
		for _, text := range driver.Snapshot().Texts {
			if text.Style.Size == 12 && text.Value == expected {
				return
			}
		}
		t.Fatalf("预览比例应为 %s", expected)
	}
	scale("24%")
	click("100%")
	scale("100%")
	check(driver.Resize(1200, 826))
	check(driver.Paint())
	scale("100%")
	click("适合窗口")
	scale("38%")
	click("返回")
	if bounds(target).Y != y {
		t.Fatal("预览返回丢失滚动位置")
	}
	m.showLoadedMessage(detail{summary: summary{ID: "chat"}, Messages: []message{{ID: "m", Seq: 3, Content: "原文"}}}, 3)
	check(driver.Paint())
	m.goBack()
	check(driver.Paint())
	if m.pane != "attachments" || bounds(target).Y != y {
		t.Fatal("从附件原文返回丢失滚动位置")
	}
	m.attachSearch(m.attachOffset)
	check(driver.Paint())
	if bounds(target).Y != y {
		t.Fatal("同页刷新期间列表消失或偏移")
	}
	items := append([]attachment{{ID: "new", Filename: "新增.png"}}, m.attachList[:pageSize-1]...)
	m.setAttachmentRows(items, m.attachTotal+1)
	m.attachLoading = false
	check(driver.Paint())
	if bounds(target).Y != y {
		t.Fatal("插入附件后页内锚点发生偏移")
	}
	click("图片")
	if m.attachScroll != 0 || len(m.attachList) != 0 {
		t.Fatal("切换筛选类型没有清除上一批结果和偏移")
	}
	m.setAttachmentRows(items, m.attachTotal)
	m.attachLoading = false
	check(driver.Paint())
	check(driver.Scroll(gfx.ScrollEvent{X: 530, Y: 225, DeltaY: 333, Precise: true}))
	check(driver.Paint())
	click("下一页")
	if m.attachOffset != pageSize || m.attachScroll != 0 || len(m.attachList) != 0 {
		t.Fatal("翻页时使用了旧页偏移或记录")
	}
}
