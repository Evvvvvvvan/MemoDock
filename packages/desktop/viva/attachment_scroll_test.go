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
	m.attachKind, m.fileView.scope = "all", "all"
	m.attachTotal = 96
	for i := range m.attachTotal {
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
	if m.fileView.position.Index < 14 || y < 90 || y > 500 {
		t.Fatal("未定位到页面中段", m.fileView.position, y)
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
	m.notice("已补全附件")
	check(driver.Paint())
	scale("24%")
	click("100%")
	scale("100%")
	click("关闭")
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
	m.attachSearch(false)
	check(driver.Paint())
	if bounds(target).Y != y {
		t.Fatal("同页刷新期间列表消失或偏移")
	}
	items := append([]attachment{{ID: "new", Filename: "新增.png"}}, m.attachList...)
	ids := append([]string{"new"}, m.fileView.ids...)
	m.fileView.replace(ids, 0)
	m.attachList, m.attachTotal = items, len(ids)
	m.attachLoading = false
	check(driver.Paint())
	if bounds(target).Y != y {
		t.Fatal("插入附件后页内锚点发生偏移")
	}
	click("图片")
	if m.fileView.position != (listPosition{}) || len(m.attachList) != 0 {
		t.Fatal("切换筛选类型没有清除上一批结果和偏移")
	}
	m.fileView.replace(ids, 0)
	m.attachList, m.attachTotal = items, len(ids)
	m.attachLoading = false
	check(driver.Paint())
	check(driver.Scroll(gfx.ScrollEvent{X: 530, Y: 225, DeltaY: 333, Precise: true}))
	check(driver.Paint())
	check(driver.Scroll(gfx.ScrollEvent{X: 530, Y: 225, DeltaY: 4150, Precise: true}))
	check(driver.Paint())
	if bounds("查看附件 69.png").Height <= 0 || m.fileView.position.Index < 64 {
		t.Fatal("连续滚动无法跨过原来的两次翻页边界")
	}
	for _, item := range driver.Snapshot().Hits {
		if item.Label == "上一页" || item.Label == "下一页" {
			t.Fatal("附件列表仍有分页控件")
		}
	}
}

func TestAttachmentActionText(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		m := &model{pane: "attachments"}
		m.attachList = []attachment{
			{ID: "image", Filename: "show.png", MimeType: "image/png", LocalPath: "show.png"},
			{ID: "file", Filename: "info.txt", MimeType: "text/plain", LocalPath: "info.txt"},
			{ID: "record", Filename: "missing.png", MimeType: "image/png"},
		}
		m.attachTotal = len(m.attachList)
		m.attachKind, m.fileView.scope = "all", "all"
		page := ui.NewPage(ui.PageConfig{View: m.page})
		canvas := new(gfx.Canvas)
		canvas.SetPixelScale(2)
		canvas.SetTextEngine(app.PlatformTextEngine())
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1240, Height: 790, Invalidator: &m.wake}), canvas)
		if err != nil {
			t.Fatal(err)
		}
		for _, width := range []int{1240, 980} {
			if err := driver.Resize(width, 610); err != nil {
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			expected := map[string]int{tr("查看原文"): 3, tr("预览"): 1, tr("详情"): 1, tr("补全原件"): 1}
			for _, text := range driver.Snapshot().Texts {
				if _, ok := expected[text.Value]; !ok {
					continue
				}
				expected[text.Value]--
				// 点击区域完整时，按钮内边距仍可能裁掉首尾字形，按实际字重检查绘制范围。
				w := canvas.TextWidthWeight(text.Value, text.Style.Size, text.Style.Weight)
				if text.HasClip && (text.Bounds.X < text.ClipOf.X-0.01 || text.Bounds.X+w > text.ClipOf.Right()+0.01) {
					t.Errorf("窗口宽度 %d，%s 文字范围 %.2f–%.2f 超出裁剪范围 %.2f–%.2f", width, text.Value, text.Bounds.X, text.Bounds.X+w, text.ClipOf.X, text.ClipOf.Right())
				}
			}
			for label, left := range expected {
				if left != 0 {
					t.Errorf("窗口宽度 %d，%s 的绘制数量与预期相差 %d", width, label, left)
				}
			}
		}
		driver.Close()
	}
}
