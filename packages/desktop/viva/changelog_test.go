package main

import (
	"encoding/json"
	"fmt"
	"memodock/desktop/internal/bundle"
	"memodock/desktop/internal/update"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func notesAssets() string {
	if bundle.Embedded {
		return "Resources/assets"
	}
	if exe := os.Getenv("MEMODOCK_TEST_APP"); exe != "" && runtime.GOOS == "darwin" {
		return filepath.Join(filepath.Dir(exe), "../Resources/assets")
	}
	return "../../.."
}

func TestReleaseHistory(t *testing.T) {
	data, err := bundle.ReadFile(filepath.Join(notesAssets(), "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	log := string(data)
	zh, en := parseNotes(log, false), parseNotes(log, true)
	if len(en) != strings.Count(log, "## MemoDock ") || len(en) != len(zh) || len(zh) < 21 || zh[len(zh)-1].version != "0.0.1" {
		t.Fatalf("双语历史不完整，中文%d版，英文%d版", len(zh), len(en))
	}
	han := func(text string) bool {
		return strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
	}
	for i, item := range zh {
		if en[i].version != item.version || !han(item.title) || han(en[i].title) || len(en[i].items) != len(item.items) ||
			i > 0 && !update.Newer(zh[i-1].version, item.version) {
			t.Fatalf("版本顺序或双语标题不匹配 %s", item.version)
		}
		if item.version == "0.0.21" {
			issues := []string{"#16", "", "#16", "#15", "#16", "#13"}
			if len(item.items) != len(issues) {
				t.Fatalf("更新说明应有六项，实际%d项", len(item.items))
			}
			for j, issue := range issues {
				for _, part := range []changeItem{item.items[j], en[i].items[j]} {
					if part.issue != issue || issue != "" && part.url != "https://github.com/Evvvvvvvan/MemoDock/issues/"+issue[1:] ||
						strings.Contains(part.detail, "](http") || strings.Contains(part.detail, "**") {
						t.Fatalf("第%d项链接或说明不匹配 %+v", j+1, part)
					}
				}
			}
			if item.items[0].category != "新增功能" || item.items[2].category != "体验优化" || item.items[3].category != "问题修复" ||
				en[i].items[0].category != "New Features" || en[i].items[2].category != "Improvements" || en[i].items[3].category != "Bug Fixes" {
				t.Fatal("双语分类或顺序不匹配")
			}
		}
		for j, part := range item.items {
			other := en[i].items[j]
			if !han(part.detail) || han(other.label+other.detail) {
				t.Errorf("%s的第%d项语言错误", item.version, j+1)
			}
		}
	}
	defer useEnglish.Store(useEnglish.Load())
	useEnglish.Store(true)
	first, _, _ := strings.Cut(strings.ReplaceAll(log, "\r\n", "\n"), "\n## MemoDock ")
	r := update.Release{Version: en[0].version, Notes: strings.ReplaceAll(first, "\n", "\r\n")}
	u := updateOffer(r)
	if u.preview.title != en[0].title || !slices.Equal(u.preview.items, en[0].items) {
		t.Fatal("在线预览应与安装包中的同版本说明一致")
	}
	for _, target := range []string{"https://example.org/issues/16", "https://github.com/Evvvvvvvan/MemoDock/issues/15"} {
		r.Notes = "## MemoDock " + r.Version + "\n### English · Test\n- **Label** [#16](" + target + ") Text"
		if item := updateOffer(r).preview.items[0]; item.issue != "" || item.url != "" {
			t.Fatal("外部地址或编号不同的链接不可点击")
		}
	}
	for _, bad := range []string{"", "## MemoDock 3.0.0\n### English · Wrong\n- **Label** Different build", "<img src=remote>", log} {
		r.Notes = bad
		u.refreshOffer(t.Context(), r, nil)
		if u.preview.version != "" || u.release.Version != r.Version {
			t.Fatal("缺失或错版说明不能复用旧预览，也不能阻止正常的升级流程")
		}
	}
}

func TestReleaseStartup(t *testing.T) {
	for _, tc := range []struct {
		name, previous string
		probe, show    bool
	}{
		{"新装", "", false, false},
		{"旧版手动替换", "legacy", false, true},
		{"旧版助手升级", "", true, true},
		{"跨版升级", "0.0.15", true, true},
		{"同版重装", "0.0.21", false, false},
		{"回到旧程序", "0.0.22", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.previous != "" {
				old := layoutPreferences{Width: 1110, Height: 670, Language: "en", ChatQuery: "Atlas"}
				if tc.previous != "legacy" {
					old.LastVersion = tc.previous
				}
				data, err := json.Marshal(old)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "desktop-layout.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			for run := range 2 {
				m := &model{assets: notesAssets()}
				if err := m.restoreLayout(dir); err != nil {
					t.Fatal(err)
				}
				m.service.Version = "0.0.21"
				m.recordRelease(tc.probe && run == 0)
				if m.changelog.open != (run == 0 && tc.show) || m.changelog.open && (!m.changelog.fresh || len(m.changelog.entries) == 0) {
					t.Fatalf("第%d次启动提示不正确", run+1)
				}
				if tc.previous != "" && (m.language != "en" || m.query != "Atlas") {
					t.Fatal("版本标记不应覆盖语言或阅读位置")
				}
				if err := m.flushLayout(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestReleaseDisplay(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		t.Run(fmt.Sprint(english), func(t *testing.T) {
			m := &model{pane: "settings", assets: notesAssets()}
			m.service.Version = "0.0.20"
			m.adminState.loaded, m.adminState.settings.tab, m.adminState.config.Theme = true, "常规", "light"
			page := ui.NewPage(ui.PageConfig{View: func() {
				ui.Row().Fill().Children(m.adminPage)
				m.releaseDialog()
			}})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 752, Height: 610}), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer driver.Close()
			click := func(label string) {
				t.Helper()
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label != label || hit.IsLabel || hit.Backdrop {
						continue
					}
					b := hit.Bounds
					if b.Width <= 0 || b.X < 0 || b.X+b.Width > 753 || b.Y < 0 || b.Y+b.Height > 611 {
						t.Fatalf("按钮越界 %q %+v", label, b)
					}
					if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
						t.Fatal(err)
					}
					if err := driver.Paint(); err != nil {
						t.Fatal(err)
					}
					return
				}
				t.Fatalf("未找到 %q", label)
			}
			visible := func(want string) {
				t.Helper()
				for _, text := range driver.Snapshot().Texts {
					if text.Value == want {
						return
					}
				}
				t.Fatalf("未显示 %q", want)
			}
			click(tr("更新日志"))
			h := &m.changelog
			if !h.open || len(h.entries) < 21 || m.canRestart("") {
				t.Fatal("查看历史时不可自动重启")
			}
			if h.entries[0].version == "0.0.21" {
				visible(h.entries[0].items[0].category)
				visible("#16")
			}
			click(h.entries[1].version)
			visible(h.entries[1].items[0].label)
			if err := driver.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			if h.open || !m.canRestart("") {
				t.Fatal("退出日志应返回原来的设置页")
			}
			m.adminState.settings.upgrade = updateUI{release: update.Release{Version: h.entries[0].version, Size: 1 << 22}, preview: h.entries[0]}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			if err := driver.Scroll(gfx.ScrollEvent{X: 400, Y: 300, DeltaY: 300, Precise: true}); err != nil {
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			visible(h.entries[0].items[0].label)
			visible(tr("升级并重启"))
			m.service.Version = h.entries[0].version
			m.recordRelease(true)
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			visible(fmt.Sprintf(tr("本次更新 · %s"), m.service.Version))
			click(tr("知道了"))
			if h.open {
				t.Fatal("升级说明未关闭")
			}
		})
	}
}
