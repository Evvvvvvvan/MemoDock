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

func TestImportProblemKeepsFileNames(t *testing.T) {
	defer useEnglish.Store(useEnglish.Load())
	for zh, en := range map[string]string{
		"个人：附件: 导入文件缺少附件原件，已保留原对话。请导入包含原件的完整ZIP。": "个人：附件: Some attachment files are missing. The saved chat was kept. Import a complete ZIP with the original files.",
		"个人：记录: 对话没有有效正文或附件，已跳过。":                 "个人：记录: Skipped a chat with no message text or attachments.",

		"地图：一: 归档缺少附件 资料：图.txt":    "地图：一: Missing attachment · 资料：图.txt",
		"地图：二: 附件内容与归档摘要不一致：图.txt": "地图：二: Attachment checksum mismatch · 图.txt",
	} {
		useEnglish.Store(false)
		if got := importProblem(zh); got != zh {
			t.Errorf("中文原名被改变 %q", got)
		}
		useEnglish.Store(true)
		if got := importProblem(zh); got != en {
			t.Errorf("英文提示或原名不符 %q", got)
		}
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
