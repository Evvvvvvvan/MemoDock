package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

func TestDesktopLanguage(t *testing.T) {
	if !englishFor("en", []string{"zh-CN"}) || englishFor("zh", []string{"en-US"}) ||
		!englishFor("", []string{"en-GB", "zh"}) || englishFor("", []string{"zh-Hans"}) || englishFor("", nil) {
		t.Fatal("语言偏好或系统回退异常")
	}
	dir := t.TempDir()
	m := new(model)
	if err := m.restoreLayout(dir); err != nil {
		t.Fatal(err)
	}
	m.language = "en"
	if err := m.flushLayout(); err != nil {
		t.Fatal(err)
	}
	n := new(model)
	if err := n.restoreLayout(dir); err != nil || n.language != "en" {
		t.Fatal("重启后语言发生变化", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Fatal("桌面语言不应写入服务配置")
	}
}

func TestEnglishPlaceholders(t *testing.T) {
	fields := regexp.MustCompile(`%[-+ #0-9.]*[a-zA-Z%]`)
	for zh, en := range englishText {
		if en == "" || !slices.Equal(fields.FindAllString(zh, -1), fields.FindAllString(en, -1)) {
			t.Errorf("英文占位符不匹配 %q、%q", zh, en)
		}
	}
}

func TestLocalizedSourceNotes(t *testing.T) {
	defer useEnglish.Store(useEnglish.Load())
	useEnglish.Store(true)
	for id, note := range sourceNotes {
		if tr(note) == note {
			t.Errorf("来源说明缺少翻译 %s", id)
		}
	}
}
