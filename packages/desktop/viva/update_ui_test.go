package main

import (
	"context"
	"fmt"
	"memodock/desktop/internal/update"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestUpdateRestartGuard(t *testing.T) {
	m := &model{pane: "settings"}
	m.adminState.settings.tab = "常规"
	d := &continueDraft{prompt: "预览", original: "预览"}
	m.reading.draft = d
	if !m.canRestart("") {
		t.Fatal("仅生成过预览不应阻止升级")
	}
	m.relayState.goal = "新交接目标"
	if m.canRestart("") || m.updateEdits() != m.relayState.goal {
		t.Fatal("未保存的交接目标不能在重启时丢失")
	}
	m.relayState.savedGoal = m.relayState.goal
	if !m.canRestart("") {
		t.Fatal("读回的已保存目标无需反复确认")
	}
	m.relayState.reviewDraft = "待核对手写稿"
	if m.canRestart("") || m.updateEdits() != m.relayState.reviewDraft {
		t.Fatal("待核对稿仍需另存")
	}
	m.relayState.reviewDraft = ""
	d.goal, d.prompt = "目标", "手写续聊稿"
	m.relayState.hasDraft, m.relayState.draft = true, "手写接力稿"
	edits := m.updateEdits()
	if edits != "目标\n\n手写续聊稿\n\n手写接力稿" || m.canRestart("") || !m.canRestart(edits) {
		t.Fatal("手写内容必须可以复制且已确认才能重启")
	}
	for _, busy := range []*bool{&m.syncing, &m.importing, &m.recovering, &m.relayState.writing, &d.busy} {
		*busy = true
		if m.canRestart(edits) {
			t.Fatal("同步或写入期间不允许重启")
		}
		*busy = false
	}
	m.pane = "relay"
	if m.canRestart(edits) {
		t.Fatal("离开设置后不可自动重启")
	}
	m.pane, d.prompt = "settings", "下载时的新编辑"
	if m.canRestart(edits) {
		t.Fatal("下载前的确认不应覆盖下载期间的编辑")
	}
	u := &m.adminState.settings.upgrade
	edits = m.updateEdits()
	for _, action := range []string{"取消", "重新进入", "开始同步", "启动失败"} {
		ctx, cancel := context.WithCancel(t.Context())
		u.release.Version, u.cancel = "0.0.3", cancel
		rev := m.adminState.rev
		switch action {
		case "取消":
			cancel()
		case "重新进入":
			m.adminState.rev++
		case "开始同步":
			m.syncing = true
		}
		started, discarded := false, 0
		m.runUpdate(edits)
		m.finishUpgrade(ctx, rev, edits, func() error {
			started = true
			return fmt.Errorf("temporary-download-url: %w", update.ErrAuth)
		}, func() { discarded++ }, nil)
		cancel()
		m.syncing = false
		if started != (action == "启动失败") || discarded != 1 || u.cancel != nil {
			t.Fatalf("%s 未正确清理下载或阻止重复启动", action)
		}
	}
	if !u.failed || u.release.Version != "" || !strings.Contains(u.note, "GitHub") || strings.Contains(u.note, "temporary-download-url") {
		t.Fatal("访问受限时应允许重新检查且不得显示原始下载地址")
	}
}

func TestUpdateOfferRefresh(t *testing.T) {
	next := update.Release{Version: "0.0.4", Size: 1234}
	u := updateUI{}
	u.refreshOffer(t.Context(), next, nil)
	if u.release != next || u.note == "" || u.cancel != nil {
		t.Fatal("发布变化需要再次确认")
	}
	u.refreshOffer(t.Context(), update.Release{}, nil)
	if u.release.Version != "" || u.note == "" || u.failed {
		t.Fatal("撤回后不能再安装旧版")
	}
	u.refreshOffer(t.Context(), next, update.ErrDataInApp)
	if !u.failed || u.note != tr("数据目录位于应用包内，请先移出再升级。") {
		t.Fatal("归档位置错误应有具体提示")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	u.refreshOffer(ctx, next, nil)
	if u.release.Version != "" || u.failed || u.note != "" {
		t.Fatal("取消后不应显示过期版本")
	}
}

func TestUpdateSettings(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		var restricted updateUI
		restricted.fail(update.ErrAuth)
		if restricted.note != tr("GitHub访问受限，请稍后重试或从发布页下载。") || english && !strings.Contains(restricted.note, "Try again later") {
			t.Errorf("访问受限提示应建议稍后重试，实际为 %q", restricted.note)
		}
		for _, problem := range []error{update.ErrReadOnly, update.ErrDiskFull, update.ErrStage, update.ErrStart} {
			restricted.fail(fmt.Errorf("private-location: %w", problem))
			if !restricted.failed || restricted.note == "" || strings.Contains(restricted.note, "private-location") ||
				restricted.note == tr("更新失败，请重试或从发布页下载。") {
				t.Errorf("没有给出可用且不泄露路径的提示 %q", restricted.note)
			}
		}
		for _, action := range []string{"检查更新", "升级并重启", "取消", "发布页"} {
			m := &model{pane: "settings"}
			m.service.Version = "0.0.2"
			a := &m.adminState
			a.loaded, a.settings.tab, a.config.Theme = true, "常规", "system"
			a.settings.readOnlyApp = action == "发布页"
			u := &a.settings.upgrade
			ctx, cancel := context.WithCancel(t.Context())
			if action != "检查更新" {
				u.release = update.Release{Version: "0.0.3", Size: 1 << 24}
				m.reading.draft = &continueDraft{prompt: "手写内容"}
			}
			if action == "取消" {
				u.cancel = cancel
			}
			page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.adminPage) }})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 752, Height: 610}), nil)
			if err != nil {
				cancel()
				t.Fatal(err)
			}
			if err := driver.Scroll(gfx.ScrollEvent{X: 400, Y: 300, DeltaY: 4000, Precise: true}); err != nil {
				cancel()
				driver.Close()
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				cancel()
				driver.Close()
				t.Fatal(err)
			}
			found, copyEdits := false, false
			for _, hit := range driver.Snapshot().Hits {
				if hit.IsLabel || hit.Backdrop {
					continue
				}
				if a.settings.readOnlyApp && hit.Label == tr("升级并重启") {
					t.Error("只读位置不能提供原地更新按钮")
				}
				if hit.Label == tr("复制手写内容") {
					copyEdits = true
				}
				if hit.Label == tr(action) {
					b := hit.Bounds
					found = b.Width > 0 && b.X >= 0 && b.X+b.Width <= 753 && b.Y+b.Height <= 611
					if action == "取消" {
						if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
							t.Error(err)
						}
					}
				}
			}
			driver.Close()
			if !found || action == "升级并重启" && !copyEdits || action == "取消" && ctx.Err() == nil {
				t.Errorf("更新控件状态异常 %s", tr(action))
			}
			cancel()
		}
	}
}
