package main

import (
	"strings"
	"sync/atomic"
)

// 界面各处的文案和后台回调都读取同一个语言状态。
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

func (m *model) applyLanguage() {
	useEnglish.Store(englishFor(m.language, m.preferredLanguages))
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
