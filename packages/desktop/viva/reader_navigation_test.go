package main

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestReaderNavigationLabels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		m := &model{icons: map[string]gfx.Bitmap{}, requests: make(chan []byte, 4), pending: map[int64]callback{}}
		m.loadSymbols()
		m.sidebarSplit.Pos, m.listSplit.Pos = minSidebarWidth, minListWidth
		page := ui.NewPage(ui.PageConfig{View: m.page})
		canvas := new(gfx.Canvas)
		canvas.SetTextEngine(app.PlatformTextEngine())
		canvas.SetPixelScale(2)
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: minWindowWidth, Height: minWindowHeight, Invalidator: &m.wake}), canvas)
		if err != nil {
			t.Fatal(err)
		}
		defer driver.Close()
		check := func(labels ...string) {
			t.Helper()
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			texts := driver.Snapshot().Texts
			for _, label := range labels {
				found := false
				for _, line := range texts {
					if line.Value != label {
						continue
					}
					width := canvas.TextWidthWeight(label, line.Style.Size, line.Style.Weight)
					if line.HasClip && (line.Bounds.X < line.ClipOf.X-.1 || line.Bounds.X+width > line.ClipOf.Right()+.1) {
						t.Errorf("窄窗口文字被裁切 %q %+v", label, line.ClipOf)
					}
					found = true
				}
				if !found {
					t.Errorf("窄窗口缺少操作或说明 %q", label)
				}
			}
		}
		click := func(label string) {
			t.Helper()
			for _, hit := range driver.Snapshot().Hits {
				b := hit.Bounds
				if !hit.IsLabel && !hit.Backdrop && hit.Label == label && b.X >= m.sidebarWidth() {
					if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
			t.Fatalf("主区域找不到操作 %q", label)
		}
		check(tr("同步本地来源"), tr("从文件导入"))
		click(tr("设备互联"))
		if m.pane != "device" || m.relayState.device == nil {
			t.Fatal("新资料库应可直接打开设备互联")
		}
		m.goBack()
		m.starred = true
		check(tr("还没有收藏的对话"), tr("返回全部对话"), tr("筛选"), tr("多选"))
		m.manage.timeRange, m.manage.tag = "近7天", "Atlas"
		check(tr("没有匹配的对话"), tr("已筛选"), tr("近7天")+"  ·  #Atlas", tr("重置"))
		m.rows = []summary{{ID: "atlas", Title: "Atlas", Platform: "codex", Starred: true}}
		m.reader = detail{summary: m.rows[0], Messages: []message{{ID: "1", Role: "user", Content: "Atlas"}}}
		check(tr("目录"), tr("查找"), tr("复制全文"), tr("专注"), tr("更多"))
		m.reading.panel = "continue"
		m.reading.draft = &continueDraft{transferState: transferState{tab: "续聊稿"}, draftReady: true, editing: true, destination: "ChatGPT", prompt: "Atlas", original: "Atlas"}
		check(tr("续聊预览"), tr("完成编辑"), tr("网页AI")+" · ChatGPT", tr("复制续聊稿"), tr("复制并打开"))
		m.pane, m.attachKind, m.attachQuery = "attachments", "doc", "Atlas"
		m.attachList = []attachment{{ID: "1", Filename: "Atlas.txt"}}
		m.attachTotal = 1
		m.fileView.scope, m.fileView.query = m.attachKind, m.attachQuery
		check(tr("清除筛选"), tr("大小")+" · "+tr("时间"), tr("查看原文"))
		click(tr("清除筛选"))
		if m.attachQuery != "" || m.attachKind != "all" || !m.attachLoading || len(m.attachList) != 0 {
			t.Fatal("有匹配结果时应能一次清除关键词和文件类型并刷新列表")
		}
	}
}
