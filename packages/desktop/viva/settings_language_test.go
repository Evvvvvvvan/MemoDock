package main

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestLanguageChoiceRepaintsImmediately(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())

	m := &model{
		ctx:                t.Context(),
		language:           "zh",
		preferredLanguages: []string{"zh-CN"},
		icons:              map[string]gfx.Bitmap{},
		pending:            map[int64]callback{},
		requests:           make(chan []byte, 8),
	}
	m.adminState.loaded = true
	m.adminState.config.Theme = "system"
	m.adminState.settings.tab = "常规"
	m.adminState.settings.login = map[string]bool{"supported": false, "openAtLogin": false}
	m.applyLanguage()

	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Pad(20).Gap(12).Children(m.settingsPage)
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 700, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	click := func(label string) {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, painted := range driver.Snapshot().Labels {
			if painted.Value == label {
				bounds := painted.Bounds
				if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		var labels []string
		for _, painted := range driver.Snapshot().Labels {
			labels = append(labels, painted.Value)
		}
		t.Fatalf("未找到文字 %q; labels=%q", label, labels)
	}

	click("简体中文")
	click("English")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}

	if m.language != "en" || !useEnglish.Load() {
		t.Fatalf("语言状态未立即更新: language=%q english=%t", m.language, useEnglish.Load())
	}
	labels := make(map[string]bool)
	for _, label := range driver.Snapshot().Labels {
		labels[label.Value] = true
	}
	for _, label := range []string{"Language", "Takes effect immediately."} {
		if !labels[label] {
			t.Errorf("切换后未立即显示英文文案 %q; labels=%v", label, labels)
		}
	}
	if labels["界面语言"] {
		t.Error("切换后仍保留中文界面语言标签")
	}
}

func TestApplyingLanguageRefreshesSourceNames(t *testing.T) {
	defer useEnglish.Store(useEnglish.Load())

	m := &model{
		language:           "zh",
		preferredLanguages: []string{"zh-CN"},
		platforms:          []platform{{ID: "doubao", Name: "豆包", Category: "web"}},
	}
	m.applyLanguage()
	if got := m.platformName("doubao"); got != "豆包" {
		t.Fatalf("中文来源名称 = %q", got)
	}
	m.language = "en"
	m.applyLanguage()
	if got := m.platformName("doubao"); got != "Doubao" {
		t.Fatalf("英文来源名称 = %q", got)
	}
	m.language = "zh"
	m.applyLanguage()
	if got := m.platformName("doubao"); got != "豆包" {
		t.Fatalf("切回中文后的来源名称 = %q", got)
	}
}
