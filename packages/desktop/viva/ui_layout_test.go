package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"memodock/desktop/backend"
	"memodock/desktop/internal/devicelink"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// 点击区存在并不说明文字完整。按平台实际字重核对操作文字，滚出视口的正文和文件名允许省略。
func TestDesktopLayoutBounds(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		for _, size := range []struct {
			w, h int
			side float32
		}{{980, 610, 184}, {1090, 670, 300}, {1240, 790, 216}, {1440, 900, 248}} {
			t.Run(fmt.Sprintf("%t-%d", english, size.w), func(t *testing.T) {
				m := relayFixture(t)
				m.icons = map[string]gfx.Bitmap{}
				m.loadSymbols()
				m.sidebarSplit.Pos = size.side
				m.listSplit.Pos = 262
				m.palette = ui.LightTheme()
				m.stats.TotalConversations = 12874
				m.stats.ByPlatform = map[string]int{"deepseek_harness": 1091}
				m.platforms = []platform{{ID: "deepseek_harness", Name: "DeepSeek Harness", Category: "agent"}}
				m.selected = "atlas"
				m.rows = []summary{{ID: "atlas", Title: strings.Repeat("Atlas · Offline map ", 10), Platform: "codex", MessageCount: 972}}
				m.total = 1
				m.reader = detail{summary: m.rows[0], Messages: []message{{ID: "1", Role: "user", Content: "Atlas"}}}
				m.prepareReaderDetails()
				page := ui.NewPage(ui.PageConfig{View: m.page, Theme: &m.palette})
				c := new(gfx.Canvas)
				c.SetTextEngine(app.PlatformTextEngine())
				c.SetPixelScale(2)
				driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: size.w, Height: size.h, Invalidator: &m.wake}), c)
				if err != nil {
					t.Fatal(err)
				}
				defer driver.Close()
				check := func(want ...string) {
					t.Helper()
					if err := driver.Paint(); err != nil {
						t.Fatal(err)
					}
					snap := driver.Snapshot()
					for _, label := range want {
						found := false
						for _, line := range snap.Texts {
							if line.Value != label {
								continue
							}
							found = true
							l, r := line.Bounds.X, line.Bounds.X+c.TextWidthWeight(label, line.Style.Size, line.Style.Weight)
							if l < -0.1 || r > float32(size.w)+.1 || line.HasClip && (l < line.ClipOf.X-.1 || r > line.ClipOf.Right()+.1) {
								t.Errorf("文字被裁切 %q %.2f..%.2f, %+v", label, l, r, line.ClipOf)
							}
						}
						if !found {
							t.Errorf("文字缺失或被省略 %q", label)
						}
					}
				}
				heading := tr("项目动态")
				if english && float32(size.w)-size.side < 980 {
					heading = tr("动态")
				}
				check(heading, fmt.Sprintf(tr("%d 段对话"), 1), tr("上下文"), tr("关联对话"), tr("记忆概览"), tr("进度记录"), tr("设备互联"), tr("刷新"))
				r := &m.relayState
				devices := &devicePanel{route: "我的设备组"}
				r.panel, r.device = "device", devices
				devices.group.tab = "管理设备"
				check(tr("一键开启同步"), tr("我有邀请"), tr("高级设置"), tr("网盘同步"))
				devices.group.setup = "我有邀请"
				check(tr("返回快速连接"), tr("加入并同步"), tr("粘贴"))
				devices.group.setup = "建立中心"
				check(tr("局域网直连"), tr("我的设备组"), tr("自动同步与备份"), tr("监听地址"), tr("连接地址"), tr("建立并启动中心"))
				devices.group.Role, devices.group.ID = "host", "hub"
				devices.group.Peers = []devicelink.Peer{{ID: "hub", Name: "Atlas"}, {ID: "laptop", Name: strings.Repeat("Atlas", 9)}}
				check(tr("管理设备"), tr("组内发送"), tr("收件箱"), tr("移除设备"), tr("解散设备组"))
				devices.group.tab, devices.group.selected = "组内发送", map[string]bool{"laptop": true}
				check(tr("发送到 1 台设备"), tr("包含项目记忆"), tr("离线"))
				devices.route, devices.vault = "自动同步与备份", deviceVault{loaded: true, kind: "folder", mode: "双向同步", path: strings.Repeat("/Atlas", 40)}
				check(tr("同步文件夹"), tr("选择目录"), tr("仅备份"), tr("仅拉取"), tr("生成恢复码"), tr("保存并开始同步"))
				devices.vault.kind = "url"
				check(tr("加密链接"), tr("复制恢复码"), tr("保存并开始同步"))
				r.device = nil
				r.panel, r.contextTab = "context", "自动装载"
				r.context = backend.ProjectContext{ProjectID: "sample", Hidden: 1, Conversations: 2345, Messages: 123456}
				check(tr("导入记忆"), tr("导出记忆"), tr("自动提炼本项目"), tr("接收共享的个人偏好"), tr("恢复已隐藏项"), tr("接入Agent"))
				r.contextTab = "目录管理"
				r.context.Folders = []string{r.project, "/projects/long folder name/another component/long folder name/another component/client"}
				check(tr("添加目录"), tr("主目录"), tr("移出项目"))
				r.contextTab = "接入Agent"
				check(tr("反重力开场"), tr("导出开场脚本并复制配置"))
				r.resetContext()
				m.pane = "settings"
				m.adminState.loaded = true
				m.adminState.settings.tab = "常规"
				m.adminState.config.Theme = "light"
				appearance := func() gfx.Rect {
					t.Helper()
					for _, line := range driver.Snapshot().Texts {
						if line.Value == tr("外观") {
							return line.Bounds
						}
					}
					t.Fatal("找不到外观设置")
					return gfx.Rect{}
				}
				check(tr("外观"))
				before := appearance()
				m.notice(tr("外观已更新"))
				check(tr("外观已更新"), tr("关闭"))
				if appearance() != before {
					t.Fatal("显示提示后外观设置发生偏移")
				}
				for _, hit := range driver.Snapshot().Hits {
					if !hit.IsLabel && hit.Label == tr("关闭") {
						r := hit.Bounds
						if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
							t.Fatal(err)
						}
						break
					}
				}
				check(tr("外观"))
				if m.toast != "" || appearance() != before {
					t.Fatal("提示未关闭或关闭后外观设置发生偏移")
				}
				m.pane = "import"
				check(tr("导入与同步"), tr("文件导入"), tr("本地同步"), tr("网页扩展"), tr("本地文档"), tr("Pi 会话文件…"), tr("oh-my-pi 会话文件…"), tr("Trae CN 导出文件…"), tr("选择TXT或MD…"), tr("从剪贴板预览"))
				m.pane = "webpair"
				check(tr("生成配对码"), tr("复制地址"))
				m.pane, m.adminState.settings.tab = "settings", "配对与安全"
				check(tr("配对扩展"), tr("我的设备组"), tr("MCP接入"), tr("数据与备份"))
				m.adminState.settings.cli = cliStatus{enabled: true, canSuggest: true}
				m.adminState.settings.cliInstructions = cliInstructionUI{loaded: true, targets: []backend.CLIInstructionTarget{
					{Name: "Codex", Path: "/sample/.codex/AGENTS.md"},
					{Name: "Claude Code", Path: "/sample/.claude/CLAUDE.md", Installed: true},
				}}
				check()
				if err := driver.Scroll(gfx.ScrollEvent{X: 510, Y: 260, DeltaY: 2400, Precise: true}); err != nil {
					t.Fatal(err)
				}
				check(tr("全局 AI 指令"), tr("复制声明"), tr("注入声明…"), tr("移除声明…"), tr("检测环境"))
				m.pane = "import"
				m.format = "alma-link"
				check(tr("Alma 关联"), tr("选择原始 Alma 导出"))
				m.format = "auto"
				m.doc = documentPreview{Text: "Atlas", Format: "Pi CLI · 4", ConversationID: "pi-sample"}
				check(tr("确认导入对话"), tr("内容预览"))
				m.doc = documentPreview{}
				m.pane = "agents"
				m.adminState.sources = adminSources{expanded: "trae_cn", rows: []adminAgent{
					{Agent: "trae_cn", Name: "Trae CN", Exists: true, RootPath: "~/.trae-cn/memodock"},
					{Agent: "pi", Name: "Pi CLI", Exists: true, RootPath: "~/.pi/agent/sessions"},
				}}
				check(tr("本地Agent"), tr("同步已启用来源"), "Trae CN", "Pi CLI", tr("开启新对话收录"), tr("导入历史对话…"))
				m.adminState.sources.traeOn = true
				m.adminState.sources.traeAccess = "available"
				check(tr("待写入"), tr("关闭新对话收录"), tr("授权收录目录"))
				m.adminState.sources.rows[0].DetectedFiles = 1
				m.adminState.sources.traeAccess = "managed"
				check(fmt.Sprintf(tr("%d 个"), 1), tr("撤销目录授权"))
				m.adminState.sources.traeOn = false
				check(tr("开启新对话收录"), tr("撤销目录授权"))
				m.adminState.sources = adminSources{expanded: "codex", rows: []adminAgent{
					{Agent: "codex", Name: "Codex", Exists: true, DetectedFiles: 32, RecognizedSessions: 3,
						MatchedSessions: 3, SyncedConversations: 3, ScanCheckedAt: "2026-01-01T01:02:00Z", UncollectedReasons: map[string]int{"joinedFiles": 29}},
				}}
				check(tr("可识别"), tr("已收录"), tr("本轮未变化"), tr("重扫此来源"))
				m.pane = ""
				m.manage.filterOpen, m.manage.sourceArchive = true, "archived"
				m.rows[0].SourceArchive = "archived"
				check(tr("来源归档状态"), tr("已归档"), tr("来源已归档"))
				m.rows[0].SourceArchive = ""
				m.resetFilters()
				m.starred = true
				check(tr("记忆坞"), tr("我的收藏"), tr("导入与续聊"))
				m.starred = false
				m.filter = "deepseek_harness"
				check("DeepSeek Harness", "1091")
				m.filter = ""
				m.reading.panel = "continue"
				d := &continueDraft{transferState: transferState{tab: "导入会话", target: "deepseek_harness", info: transferInfo{Count: 972, Turns: 133, Masked: 19, Cwd: "/Atlas", Codex: true}}}
				m.reading.draft = d
				for _, cat := range []string{"agent", "web"} {
					var labels []string
					for _, p := range backend.Platforms() {
						if p["category"] == cat {
							labels = append(labels, tr(p["name"].(string)))
						}
					}
					if cat == "agent" {
						labels = append(labels, tr("一键导入"), tr("保存 ZIP…"))
					} else {
						d.chooseTarget("chatgpt")
						labels = append(labels, tr("填入网页"))
					}
					check(labels...)
					hits := map[string]gfx.Rect{}
					for _, hit := range driver.Snapshot().Hits {
						if hit.IsLabel || hit.Backdrop || !strings.HasPrefix(hit.Label, tr("导入目标 · ")) {
							continue
						}
						b := hit.Bounds
						if b.Width <= 0 || b.Height <= 0 || b.X < 0 || b.Right() > float32(size.w)+.1 {
							t.Error("目标不可操作", hit.Label)
						}
						for other, r := range hits {
							if min(r.Right(), b.Right()) > max(r.X, b.X)+.1 && min(r.Y+r.Height, b.Y+b.Height) > max(r.Y, b.Y)+.1 {
								t.Error("目标重叠", other, hit.Label)
							}
						}
						hits[hit.Label] = b
					}
					if len(hits) != map[string]int{"agent": 15, "web": 15}[cat] {
						t.Error("导入目标数量不符", cat, len(hits))
					}
				}
				d.chooseTarget("trae_cn")
				check(tr("复制并打开 Trae CN"), tr("编辑短稿"))
				d.chooseTarget("grok_bot")
				check(tr("填入 Grok Bot"), tr("Grok 网页"), tr("编辑短稿"))
				for _, target := range []string{"workbuddy", "deepseek_harness", "cursor", "qwen_work", "opencode", "gemini_cli", "zcode", "antigravity", "hermes", "pi", "omp"} {
					d.chooseTarget(target)
					d.sessionPath, d.sessionID, d.sessionTitle = "sample.json", "local-id", "Atlas"
					d.sessionReceipt = tr("已写入本机") + " · " + d.sessionTitle
					labels := []string{tr("会话位置"), tr("已写入本机")}
					switch target {
					case "antigravity":
						home := t.TempDir()
						t.Setenv("HOME", home)
						t.Setenv("USERPROFILE", home)
						d.sessionPath = filepath.Join(home, "profiles", "other", "conversations", "local-id.db")
						check(append(labels, tr("复制标题"))...)
						for _, line := range driver.Snapshot().Texts {
							if line.Value == tr("打开应用") || line.Value == tr("复制恢复命令") {
								t.Fatal("自定义账号不能提供默认库的跳转")
							}
						}
						d.sessionPath = filepath.Join(home, ".gemini", "antigravity", "conversations", "local-id.db")
						labels = append(labels, tr("复制标题"), tr("打开应用"))
					case "hermes":
						labels = []string{tr("已写入本机"), tr("复制标题"), tr("复制恢复命令"), tr("打开会话")}
					case "gemini_cli", "opencode", "pi", "omp":
						labels = append(labels, tr("复制恢复命令"))
					case "workbuddy":
						labels = append(labels, tr("复制标题"), tr("打开会话"))
					case "cursor", "zcode":
						labels = append(labels, tr("复制标题"), tr("打开项目"))
					default:
						labels = append(labels, tr("复制标题"), tr("打开应用"))
					}
					check(labels...)
				}
				d.chooseTarget("claude_code")
				if d.sessionID != "" || d.sessionTitle != "" {
					t.Fatal("切换应用后保留了上一个会话的入口")
				}
				check(tr("一键导入"), tr("保存 JSONL…"))
				m.requests = make(chan []byte, 2)
				m.pending = map[int64]callback{}
				m.startTransfer(d)
				m.dispatch(packet{ID: m.nextID, Result: []byte(`{"id":"sample","path":"sample.jsonl","count":972,"desktopId":"local_sample","desktopNeedsRefresh":true}`)})
				if d.claudeStatus == "" || d.claudeID == "" {
					t.Fatal("未提示桌面端刷新")
				}
				check(tr("已加入 Code 列表"), tr("会话位置"), tr("复制恢复命令"), tr("打开 Claude"))
				d.chooseTarget("codex")
				if d.claudeStatus != "" || d.claudeID != "" {
					t.Fatal("切换目标后仍显示旧的桌面会话")
				}
				d.chooseTarget("claude_code")
				m.startTransfer(d)
				m.dispatch(packet{ID: m.nextID, Result: []byte(`{"id":"sample","path":"sample.jsonl","count":972}`)})
				check(tr("仅命令行"), tr("复制恢复命令"))
				if d.claudeStatus == "" || d.claudeID != "" {
					t.Fatal("命令行记录不能当作桌面会话")
				}
			})
		}
	}
}

// 在原生点击区域检查父子层级，选中空来源时不能把它从分组里抽走。
func TestSidebarDisclosure(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		for _, width := range []float32{184, 216, 300} {
			t.Run(fmt.Sprintf("%t-%d", english, int(width)), func(t *testing.T) {
				m := &model{ctx: t.Context(), icons: map[string]gfx.Bitmap{}, pending: map[int64]callback{}, requests: make(chan []byte, 8)}
				m.sidebarSplit.Pos = width
				m.loadSymbols()
				m.platforms = []platform{{"codex", "Codex", "agent"}, {"gemini_cli", "Gemini CLI", "agent"}, {"cursor", "Cursor", "agent"}, {"opencode", "OpenCode", "agent"}, {"chatgpt", "ChatGPT", "web"}, {"claude", "Claude", "web"}}
				m.stats.ByPlatform = map[string]int{"codex": 4, "chatgpt": 1}
				page := ui.NewPage(ui.PageConfig{View: func() { ui.Row().Fill().Children(m.sidebar) }})
				d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 760, Invalidator: &m.wake}), nil)
				if err != nil {
					t.Fatal(err)
				}
				defer d.Close()
				find := func(label string) gfx.Rect {
					t.Helper()
					if err := d.Paint(); err != nil {
						t.Fatal(err)
					}
					for _, h := range d.Snapshot().Hits {
						if !h.IsLabel && !h.Backdrop && h.Label == label {
							return h.Bounds
						}
					}
					return gfx.Rect{}
				}
				click := func(label string) {
					t.Helper()
					b := find(label)
					if b.Width < 16 || b.X+b.Width > width || b.Height == 0 {
						t.Fatal("父项或子项不可用", label, b)
					}
					if err := d.Click(b.X+8, b.Y+b.Height/2); err != nil {
						t.Fatal(err)
					}
				}
				parent := tr("更多Agent") + " (3)"
				row := find(parent)
				click(parent)
				item := find("Cursor")
				if item.X <= row.X || item.Y <= row.Y || item.X+item.Width > width {
					t.Fatal("来源没有嵌套在父节点中", row, item)
				}
				click("Cursor")
				if m.filter != "cursor" || find("Cursor") != item || find(parent) != row {
					t.Fatal("选择来源改变了行位置")
				}
				for range 2 {
					click(parent)
					if find("Cursor").Width != 0 || find("Gemini CLI").Width != 0 || find("OpenCode").Width != 0 || find("Codex").Width == 0 || find(parent) != row || m.filter != "cursor" || m.showEmpty[1] {
						t.Fatal("收起未完整隐藏当前分组，或改变了筛选")
					}
					click(parent)
					if find("Cursor") != item || find(parent) != row {
						t.Fatal("再次展开改变了位置")
					}
				}
				click(tr("本地Agent"))
				if find(parent).Width != 0 || find("Cursor").Width != 0 || find("ChatGPT").Width == 0 {
					t.Fatal("父级折叠范围错误")
				}
				click(tr("本地Agent"))
				if find("Cursor") != item || !m.showEmpty[0] {
					t.Fatal("外层开关重置了内层状态")
				}
			})
		}
	}
}
