package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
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
		{"settings", "常规", "登录时启动"},
		{"settings", "配对与安全", "保存端口"},
		{"settings", "配对与安全", "配对扩展"},
		{"webpair", "", "生成配对码"},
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
			{Agent: "cursor", Name: "Cursor", Enabled: true},
		}, health: map[string]adminHealth{"codex": {SuspectedGaps: 1}}}
		a.mcp = adminMCP{tab: tc.tab, target: "codex", targets: []string{"codex"}, platforms: []string{""}, budget: 9600, activities: []adminAudit{{ID: "a", Query: "检索"}}}
		a.mcp.config = adminClientConfig{Exists: true, Clients: map[string]adminClient{"codex": {Name: "Codex", ConfigPath: "/tmp/config.toml", SkillPath: "/tmp/SKILL.md", HTTPConfig: json.RawMessage(`"[mcp_servers.memodock]"`)}}}
		if tc.tab == "数据与备份" {
			a.settings.backups = []adminBackup{{Filename: "4.db"}, {Filename: "3.db"}, {Filename: "2.db"}, {Filename: "1.db"}}
		}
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
			limit := float32(56)
			if tc.pane == "mcp" {
				limit = 100
			}
			if (tc.pane == "settings" || tc.pane == "mcp") && hit.Label == tc.tab && hit.Bounds.Y+hit.Bounds.Height > limit {
				t.Errorf("%s 没有固定在标题栏", tc.tab)
			}
		}
		click := func(label string) {
			t.Helper()
			for _, h := range driver.Snapshot().Hits {
				if h.Label == label && !h.IsLabel && !h.Backdrop {
					r := h.Bounds
					if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
			t.Fatal("未找到可操作的入口", label)
		}
		if tc.tab == "数据与备份" {
			click("查看全部 4 份快照")
			click("只显示最近三份")
			if a.settings.allBackups || len(a.settings.backups) != 4 {
				t.Fatal("收起旧快照不应删除备份")
			}
		}
		if tc.pane == "agents" {
			if slices.Contains(labels, "Cursor") || !slices.Contains(labels, "Codex") {
				t.Fatal("未检测的来源应收起，有异常的来源需要保持可见")
			}
			click("其他来源 · 1")
			click("Cursor")
			click("其他来源 · 1")
			if a.sources.showMissing || !a.sources.rows[2].Enabled {
				t.Fatal("收起未检测来源不应修改同步开关")
			}
			click("DeepSeek Harness")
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
				click(title)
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

// 使用空资料库和真实本机服务，验证侧栏、分组页签和跨页返回落在同一处。
func TestWorkspaceNavigation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "CODEX_HOME"} {
		t.Setenv(key, home)
	}
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		screen := newDeviceScreen(t)
		m := screen.model
		m.backend("getRuntime", nil, nil, func(raw json.RawMessage, err error) {
			if err != nil || json.Unmarshal(raw, &m.service) != nil || m.service.Port == 0 {
				t.Fatal("未连接测试资料库", err)
			}
		})
		screen.wait()
		m.delivery, m.client = new(app.Delivery), &http.Client{}
		t.Cleanup(m.client.CloseIdleConnections)
		m.icons = map[string]gfx.Bitmap{}
		m.sidebarSplit.Pos = minSidebarWidth
		m.loadSymbols()
		page := ui.NewPage(ui.PageConfig{View: m.page})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: minWindowWidth, Height: minWindowHeight, Delivery: m.delivery, Invalidator: &m.wake}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(driver.Close)
		click := func(label string, sidebar bool, titlebar ...bool) {
			t.Helper()
			end := time.Now().Add(4 * time.Second)
			for {
				screen.wait()
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				for _, h := range driver.Snapshot().Hits {
					r := h.Bounds
					if h.Backdrop || h.IsLabel || h.Label != tr(label) || (r.X < m.sidebarWidth()) != sidebar {
						continue
					}
					wantTitlebar := len(titlebar) > 0 && titlebar[0]
					if (r.Y < titlebarHeight) != wantTitlebar {
						continue
					}
					if r.Width <= 0 || r.X < 0 || r.Right() > minWindowWidth+1 || r.Y < 0 || r.Y+r.Height > minWindowHeight+1 {
						t.Fatal("入口超出最小窗口", label, r)
					}
					if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
						t.Fatal(err)
					}
					screen.wait()
					return
				}
				if time.Now().After(end) {
					t.Fatal("未找到入口", label, m.pane, m.adminState.warning)
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
		click("设备互联", false, true)
		click("网盘同步", false)
		if m.pane != "device" || !m.device.vault.loaded || m.device.vault.Enabled {
			t.Fatal("空库不能直接配置同步，或打开页面就启动了同步")
		}
		click("导入与同步", false, true)
		click("本地同步", false)
		click("网页扩展", false)
		click("生成配对码", false)
		click("复制配对码", false)
		code := m.adminState.settings.code.Code
		if len(code) != 6 || !driver.ClipboardSensitive() || driver.Clipboard() != code {
			t.Fatal("未使用敏感剪贴板复制本机配对码")
		}
		click("快速命令", true)
		m.menuAction(11)
		if m.pane != "webpair" || m.adminState.settings.code.Code != code {
			t.Fatal("取消快速命令后丢失了有效配对码")
		}
		click("文件导入", false)
		if m.adminState.settings.code.Code != "" || driver.Clipboard() != "" {
			t.Fatal("离开扩展配对后仍保留敏感信息")
		}
		click("数据与设置", false, true)
		if m.adminState.settings.code.Code != "" {
			t.Fatal("进入设置后仍保留配对码")
		}
		click("配对与安全", false)
		click("配对扩展", false)
		if m.pane != "webpair" || m.back != "settings" {
			t.Fatal("扩展配对没有保留原入口")
		}
		click("快速命令", true)
		m.menuAction(11)
		if m.pane != "webpair" || m.back != "settings" {
			t.Fatal("取消快速命令后丢失配对与安全入口")
		}
		click("返回上一页", true)
		click("MCP接入", false)
		click("检索试跑", false)
		if m.pane != "mcp" || m.adminState.mcp.tab != "检索试跑" {
			t.Fatal("未切换到MCP检索")
		}
		click("数据与备份", false)
		click("前往设备互联", false)
		if m.pane != "device" || m.device.route != "自动同步与备份" {
			t.Fatal("备份未直达同步配置")
		}
		m.menuAction(2)
		m.runCommand("device")
		screen.wait()
		if m.pane != "device" || m.device.route != "我的设备组" || m.back != "settings" {
			t.Fatal("设备组命令未定位到设备组或丢失设置入口")
		}
		click("返回上一页", true)
		if m.pane != "settings" || m.adminState.settings.tab != "数据与备份" {
			t.Fatal("未返回数据与备份")
		}
		click("项目接力", true)
		click("设备互联", false)
		if m.device == nil || m.pane != "relay" {
			t.Fatal("未打开当前项目的设备面板")
		}
		click("快速命令", true)
		click("项目接力", true)
		if m.device != nil || m.panel != "" || m.pane != "relay" {
			t.Fatal("侧栏未返回项目接力")
		}
		m.openView("import", "")
		click("切换侧栏", true)
		click("设备互联", false, true)
		if !m.compact || m.pane != "device" {
			t.Fatal("紧凑侧栏无法打开设备页")
		}
		for query, id := range map[string]string{
			"Sync folder": "vault", "Encrypted link": "vault", "Strict pairing": "security",
			"Export full ZIP": "storage", "Rebuild index": "storage",
			"我的设备组": "device", "邀请设备": "device", "Device group": "device", "WebDAV": "vault",
			"网盘": "vault", "Pairing code": "webpair", "Web extension": "webpair", "导入与同步": "import", "Data & backup": "storage",
		} {
			actions := m.quickActions(strings.ToLower(query))
			if len(actions) == 0 || actions[0].id != id {
				t.Error("命令没有定位到相应功能", query, id)
			}
		}
	}
}
