package main

import (
	"strings"
	"sync/atomic"
)

// 语言在启动时确定。后台回调、系统菜单和已经打开的面板使用同一套文案。
var useEnglish atomic.Bool

func englishFor(choice string, preferred []string) bool {
	if choice == "en" || choice == "zh" {
		return choice == "en"
	}
	if len(preferred) == 0 {
		return false
	}
	lang, _, _ := strings.Cut(strings.ToLower(preferred[0]), "-")
	return lang != "zh"
}

func tr(label string) string {
	if useEnglish.Load() {
		if text, ok := englishText[label]; ok {
			return text
		}
	}
	return label
}

func relayPathLabel() string {
	if useEnglish.Load() {
		return "Paths"
	}
	return "目录"
}
