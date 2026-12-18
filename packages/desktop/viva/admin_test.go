package main

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestAdminConfigurationSafety(t *testing.T) {
	if adminDefaultTransport(true, adminClient{DefaultTransport: "http"}) != "stdio" ||
		adminDefaultTransport(false, adminClient{DefaultTransport: "stdio"}) != "stdio" ||
		adminDefaultTransport(false, adminClient{DefaultTransport: "http"}) != "http" {
		t.Fatal("严格配对或客户端默认传输方式不符")
	}
	for _, remove := range []bool{false, true} {
		proposal := adminInstallBody("codex", "stdio", false, remove, true)
		if proposal["dryRun"] != true || proposal["target"] != "codex" {
			t.Fatal("未按目标预览")
		}
		if remove && (proposal["removeSkill"] != false || proposal["installSkill"] != nil || proposal["transport"] != nil) {
			t.Fatal("移除选项不应隐式删除技能")
		}
		if !remove && (proposal["installSkill"] != false || proposal["transport"] != "stdio" || proposal["removeSkill"] != nil) {
			t.Fatal("预览未保留选定传输方式和技能选项")
		}
	}
	for _, text := range []string{"0", "1023", "65536", "1.5", "1e4", "43127abc"} {
		if _, ok := adminPort(text); ok {
			t.Fatalf("接受了无效端口 %q", text)
		}
	}
	if n, ok := adminPort(" 43127 "); !ok || n != 43127 {
		t.Fatal("未接受带空格的有效端口")
	}
	if adminSnippet(json.RawMessage(`"[mcp_servers.memodock]\n"`)) != "[mcp_servers.memodock]\n" {
		t.Fatal("TOML 配置没有正确还原换行")
	}
	if !json.Valid([]byte(adminSnippet(json.RawMessage(`{"mcpServers":{"memodock":{}}}`)))) {
		t.Fatal("JSON 配置格式错误")
	}
	if got := adminAlternatives(" 索引，中文 ， ,alias\nlocal"); !slices.Equal(got, []string{"索引", "中文", "alias", "local"}) {
		t.Fatal("检索别名解析错误")
	}
}

func TestAdminEvidenceRequiresMatchingVersionAndRange(t *testing.T) {
	const stamp = "2026-12-18T03:12:00Z"
	var src detail
	if err := json.Unmarshal([]byte(`{"id":"a","syncedAt":"2026-12-18T03:11:00Z","updatedAt":"v2","messages":[{"seq":0},{"seq":1},{"seq":2}]}`), &src); err != nil {
		t.Fatal(err)
	}
	valid := adminEvidence{ConversationID: "a", UpdatedAt: "v2", SeqStart: 1, SeqEnd: 2}
	if !adminEvidenceMatches(src, valid, stamp) {
		t.Fatal("应能定位连续原文")
	}
	if adminEvidenceMatches(src, valid, "2026-12-18T03:10:00Z") || adminEvidenceMatches(src, valid, "") {
		t.Fatal("重同步后不能沿用旧序号")
	}
	for _, e := range []adminEvidence{
		{ConversationID: "b", SeqEnd: 1},
		{ConversationID: "a", UpdatedAt: "v1", SeqEnd: 1},
		{ConversationID: "a", SeqStart: 2, SeqEnd: 1},
		{ConversationID: "a", SeqStart: 1, SeqEnd: 3},
	} {
		if adminEvidenceMatches(src, e, stamp) {
			t.Fatal("应拒绝错位的证据")
		}
	}
	src.Messages = src.Messages[1:]
	if !adminEvidenceMatches(src, valid, stamp) {
		t.Fatal("应按消息序号而非数组下标匹配")
	}
	src.Messages[1].Seq = 3
	if adminEvidenceMatches(src, valid, stamp) {
		t.Fatal("应拒绝序号不连续的证据")
	}
}

// 直接使用 Viva 的无窗口驱动检查窄窗口中的真实控件，测试不访问本机配置或数据。
func TestNativeAdminViews(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, tc := range []struct{ pane, tab, button string }{
		{"agents", "", "重试"},
		{"settings", "常规", "保存端口"},
		{"settings", "配对与安全", "生成配对码"},
		{"settings", "数据与备份", "新建快照"},
		{"mcp", "客户端", "预览并写入…"},
		{"mcp", "检索试跑", "试跑"},
		{"mcp", "取用记录", "查看证据"},
	} {
		m := &model{pane: tc.pane}
		a := &m.adminState
		a.loaded = true
		a.config = adminConfig{Theme: "system", SyncIntervalSec: 60, Port: 43127, EnabledAgents: map[string]bool{"codex": true}}
		a.settings = adminSettings{report: &adminDiagnosis{OK: true, FTSConsistent: true}, port: "43127", tab: tc.tab}
		a.sources = adminSources{rows: []adminAgent{
			{Agent: "deepseek_harness", Name: "DeepSeek Harness", Exists: true, RootPath: "/tmp/deepseek/sessions", DetectedFiles: 1234, SyncedConversations: 321},
			{Agent: "codex", Name: "Codex"},
		}, health: map[string]adminHealth{"codex": {SuspectedGaps: 1}}}
		a.mcp = adminMCP{tab: tc.tab, target: "codex", targets: []string{"codex"}, platforms: []string{""}, budget: 9600, activities: []adminAudit{{ID: "a", Query: "检索"}}}
		a.mcp.config = adminClientConfig{Exists: true, Clients: map[string]adminClient{"codex": {Name: "Codex", ConfigPath: "/tmp/config.toml", SkillPath: "/tmp/SKILL.md", HTTPConfig: json.RawMessage(`"[mcp_servers.memodock]"`)}}}
		page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.adminPage) }})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 752, Height: 610}), nil)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		var labels []string
		for _, hit := range driver.Snapshot().Hits {
			if hit.IsLabel || hit.Backdrop || hit.Label == "" {
				continue
			}
			labels = append(labels, hit.Label)
			if hit.Bounds.Width <= 0 || hit.Bounds.X < 0 || hit.Bounds.X+hit.Bounds.Width > 753 {
				t.Errorf("%s 的 %s 在窄窗口被裁切 %+v", tc.tab, hit.Label, hit.Bounds)
			}
			if hit.Label == tc.button {
				found = true
			}
			if (tc.pane == "settings" || tc.pane == "mcp") && hit.Label == tc.tab && hit.Bounds.Y+hit.Bounds.Height > 56 {
				t.Errorf("%s 没有固定在标题栏", tc.tab)
			}
		}
		if tc.pane == "agents" {
			for _, h := range driver.Snapshot().Hits {
				if h.Label == "DeepSeek Harness" && !h.IsLabel && !h.Backdrop {
					r := h.Bounds
					if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
						t.Error(err)
					}
					break
				}
			}
			visible := false
			for _, h := range driver.Snapshot().Hits {
				if h.Label == "复制路径" && !h.IsLabel && !h.Backdrop {
					visible = h.Bounds.Width > 0 && h.Bounds.X+h.Bounds.Width <= 753
				}
			}
			if a.sources.expanded != "deepseek_harness" || !visible || a.sources.rows[0].Enabled {
				t.Error("展开来源应显示目录操作，并保留同步开关")
			}
		}
		if tc.pane == "mcp" && tc.tab == "客户端" {
			for _, title := range []string{"管理技能", "Stdio", "检索试跑", "关键词检索"} {
				clicked := false
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label == title && !hit.IsLabel && !hit.Backdrop {
						r := hit.Bounds
						if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
							t.Error(err)
						}
						clicked = true
						break
					}
				}
				if !clicked {
					t.Errorf("未找到可操作的 %s", title)
				}
			}
			if !a.mcp.skill || a.mcp.transport != "stdio" || a.mcp.tab != "检索试跑" || !a.mcp.basic {
				t.Errorf("客户端、技能和检索方式未按选择切换")
			}
		}
		driver.Close()
		if !found {
			t.Errorf("%s %s 缺少 %s，实际 %s", tc.pane, tc.tab, tc.button, strings.Join(labels, "、"))
		}
	}
}
