//go:build darwin && vivahead

package main

import (
	"encoding/json"
	"fmt"
	"memodock/desktop/backend"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// 用独立演示数据驱动实际窗口。文档配图不得读取用户归档、客户端或本机配置。
func TestHandoffScreens(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, code := range []string{"en", "zh"} {
		useEnglish.Store(code == "en")
		t.Run(code, func(t *testing.T) {
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			copyFor := func(zh, en string) string {
				if useEnglish.Load() {
					return en
				}
				return zh
			}
			m := &model{ctx: t.Context(), assets: "../dist/native-assets", pending: map[int64]callback{}, requests: make(chan []byte, 12)}
			check(m.loadAssets())
			if m.icons["alma"].Width != 40 {
				t.Fatal("未加载 Alma 导入图标")
			}
			if m.icons["memodock"].Width == 0 {
				t.Fatal("演示图缺少应用图标")
			}
			m.service.Port = 1
			m.palette = ui.LightTheme()
			m.stats.ByPlatform = map[string]int{}
			data := [][3]string{
				{"antigravity", copyFor("Atlas · 离线地图", "Atlas · Offline maps"), copyFor("地铁里没有信号怎么办？", "What if we lose signal on the train?")},
				{"codex", copyFor("修复路线预览", "Route preview"), copyFor("骑行路线需要避开台阶", "Avoid stairs on bike routes")},
				{"claude_code", copyFor("车站无障碍信息", "Station accessibility"), copyFor("电梯检修时提示替代出口", "Show alternative exits")},
				{"chatgpt", copyFor("车票价格对比", "Compare ticket prices"), copyFor("月票和单程票的分界点", "When does a pass pay off?")},
				{"deepseek_harness", copyFor("简化图层选择器", "Map layers"), copyFor("只保留常用的图层", "Keep the most useful filters")},
				{"codex", copyFor("缓存过期策略", "Cache refresh policy"), copyFor("地图更新时保留收藏夹", "Preserve bookmarks on refresh")},
				{"claude", copyFor("测试出发提醒", "Departure reminders"), copyFor("去机场的末班车", "Last train to the airport")},
				{"antigravity", copyFor("切换地图主题", "Night mode"), copyFor("日落后自动切换到深色", "Switch themes at sunset")},
			}
			for i, row := range data {
				m.stats.ByPlatform[row[0]]++
				m.rows = append(m.rows, summary{ID: strconv.Itoa(i + 1), Title: row[1], Preview: row[2], Platform: row[0]})
			}
			m.total, m.stats.TotalConversations = len(data), len(data)
			// 与README共用可下载的示例。入库和附件关联必须真实成功，才能展示结果。
			m.filename = "atlas-" + code + ".json"
			sample, err := os.ReadFile(filepath.Join("../../../docs/examples", m.filename))
			check(err)
			db, err := backend.OpenStore(t.TempDir())
			check(err)
			defer db.Close()
			counts, err := db.Import(m.filename, "auto", sample)
			check(err)
			dataJSON, err := json.Marshal(counts)
			check(err)
			check(json.Unmarshal(dataJSON, &m.imported))
			if m.imported.Imported != 1 || m.imported.DetectedFormat != "memodock" {
				t.Fatalf("样例归档导入失败 %+v", m.imported)
			}
			conv, err := db.Conversation(backend.StableID("antigravity", "memodock-example-atlas-"+code))
			check(err)
			raw, err := json.Marshal(conv)
			check(err)
			check(json.Unmarshal(raw, &m.reader))
			messages := m.reader.Messages
			if len(messages) != 4 || len(messages[2].Attachments) != 1 {
				t.Fatal("样例必须保留四条消息和第三条消息的附件")
			}
			m.stats.TotalAttachments = 1
			m.selected, m.rows[0] = m.reader.ID, m.reader.summary
			q, a := messages[2].Content, messages[3].Content
			m.resetReader()
			page := ui.NewPage(ui.PageConfig{Theme: &m.palette, View: func() {
				if m.service.Theme == "" {
					m.setTheme("light")
				}
				m.page()
			}})
			session, err := headless.Open(desktop.Configure(page, app.Config{Title: "MemoDock", Width: 1220, Height: 716, Invalidator: &m.wake}), nil, headless.Options{Scale: 2})
			check(err)
			defer session.Close()
			paint := func() {
				check(session.Frame())
				check(session.Advance(300 * time.Millisecond))
				check(session.Frame())
			}
			control := func(label string, click bool) {
				t.Helper()
				snap := session.Snapshot()
				for _, h := range snap.Hits {
					if h.IsLabel || h.Label != label || h.Backdrop {
						continue
					}
					b := h.Bounds
					if b.X < 0 || b.Y < 0 || b.Width < 16 || b.X+b.Width > float32(snap.Width)+1 || b.Y+b.Height > float32(snap.Height)+1 {
						t.Fatalf("控件越界 %s %+v", label, b)
					}
					if click {
						check(session.Click(b.X+b.Width/2, b.Y+b.Height/2))
						paint()
					}
					return
				}
				t.Fatalf("未找到 %s", label)
			}
			capture := func(name string) {
				t.Helper()
				for _, text := range session.Snapshot().Texts {
					if strings.Contains(text.Value, db.Dir) {
						t.Fatalf("%s 配图包含临时归档路径", name)
					}
					if useEnglish.Load() && strings.ContainsFunc(text.Value, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
						t.Errorf("%s 英文界面中出现未翻译的控件 %q", name, text.Value)
					}
				}
				if out := os.Getenv("MEMODOCK_DOC_IMAGES"); out != "" {
					// 英文长说明会把最后一轮问答推到滚动区下方，配图需要完整展示这轮对话。
					if code == "en" && (name == "handoff" || name == "local-import" || name == "web-import") {
						check(session.Resize(1220, 784))
						paint()
						defer func() {
							check(session.Resize(1220, 716))
							paint()
						}()
					}
					check(session.Screenshot(filepath.Join(out, name+"-"+code+".png")))
				}
			}
			visible := func(value string) {
				t.Helper()
				for _, text := range session.Snapshot().Texts {
					if text.Value == value {
						return
					}
				}
				t.Fatalf("配图未显示预期文字 %q", value)
			}
			paint()
			var file attachment
			check(json.Unmarshal(messages[2].Attachments[0], &file))
			if file.Filename != "route-test.txt" || file.LocalPath == "" {
				t.Fatal("示例缺少附件原件")
			}
			m.showAttachmentSource(file)
			if m.reading.target != 2 {
				t.Fatal("示例附件未定位到第三条消息")
			}
			paint()
			capture("source")
			control(tr("导入与续聊"), true)
			available := map[string]bool{"deepseek_harness": true, "antigravity": true, "claude_code": true, "workbuddy": true, "opencode": true, "cursor": true, "gemini_cli": true, "hermes": true, "pi": true, "omp": true}
			for i := range m.platforms {
				m.platforms[i].Name = tr(m.platforms[i].Name)
			}
			raw, err = json.Marshal(transferInfo{Cwd: "/Projects/Atlas", Count: 4, Users: 2, Turns: 2, LastUser: q, LastReply: a, Codex: true, Targets: available})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			control(tr("导入 Codex"), false)
			capture("handoff")
			control(tr("导入目标 · ")+"DeepSeek Harness", true)
			control(tr("一键导入"), false)
			capture("local-import")
			control(tr("导入目标 · ")+"Claude Code", true)
			control(tr("一键导入"), true)
			// 演示桌面端已在运行时的回执，不打开本机客户端。
			raw, err = json.Marshal(map[string]any{
				"id": "atlas", "path": "atlas.jsonl", "count": 4, "title": "MemoDock · Antigravity · " + m.reader.Title,
				"desktopId": "local_atlas", "desktopNeedsRefresh": true,
			})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			control(tr("复制恢复命令"), false)
			control(tr("打开 Claude"), false)
			capture("claude-import")
			control(tr("导入目标 · ")+"WorkBuddy", true)
			control(tr("一键导入"), true)
			raw, err = json.Marshal(map[string]any{
				"id": "atlas", "path": "atlas.jsonl", "count": 4, "title": "MemoDock · Antigravity · " + m.reader.Title,
			})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			control(tr("复制标题"), false)
			control(tr("打开会话"), false)
			capture("workbuddy-import")
			control(tr("导入目标 · ")+"Hermes", true)
			control(tr("一键导入"), true)
			raw, err = json.Marshal(map[string]any{
				"id": "20261220_093000_a1b2c3d4e5f6a1b2c3d4e5f6", "path": "state.db", "count": 4, "title": "MemoDock · Antigravity · " + m.reader.Title,
			})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			control(tr("复制标题"), false)
			control(tr("复制恢复命令"), false)
			control(tr("打开会话"), false)
			capture("hermes-import")
			for _, target := range []struct{ name, id string }{{"Pi CLI", "pi"}, {"oh-my-pi", "omp"}} {
				control(tr("导入目标 · ")+target.name, true)
				control(tr("一键导入"), true)
				raw, err = json.Marshal(map[string]any{
					"id": "atlas-" + target.id, "path": "atlas-" + target.id + ".jsonl", "count": 4, "title": "MemoDock · Antigravity · " + m.reader.Title,
				})
				check(err)
				m.dispatch(packet{ID: m.nextID, Result: raw})
				paint()
				control(tr("复制恢复命令"), false)
				capture(target.id + "-import")
			}
			control(tr("导入目标 · ")+"Trae CN", true)
			control(tr("复制并打开 Trae CN"), false)
			capture("trae-draft")
			control(tr("导入目标 · ")+"Grok Bot", true)
			control(tr("填入 Grok Bot"), false)
			capture("bot-draft")
			control(fmt.Sprintf(tr("网页AI · %d"), 15), true)
			control(tr("填入网页"), false)
			capture("web-import")
			control(fmt.Sprintf(tr("本地Agent · %d"), len(backend.LocalAgents)), true)
			control(tr("填入 Grok Bot"), false)
			control(tr("导入目标 · ")+"Codex", true)
			control(tr("核对正文"), true)
			review := []map[string]string{}
			for _, msg := range messages {
				review = append(review, map[string]string{"role": msg.Role, "text": msg.Content})
			}
			raw, err = json.Marshal(map[string]any{"cwd": "/Projects/Atlas", "count": 4, "users": 2, "turns": 2, "lastUser": q, "lastReply": a, "codex": true, "review": review})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			capture("review")
			control(tr("返回导入"), true)
			control(tr("导入 Codex"), false)
			check(session.Resize(980, 610))
			paint()
			control(tr("导入目标 · ")+"DeepSeek Harness", true)
			control(tr("保存 ZIP…"), false)
			control(tr("导入目标 · ")+"Claude Code", true)
			control(tr("保存 JSONL…"), false)
			d := m.reading.draft
			d.mode = 0
			control(tr("续聊稿"), true)
			control(tr("复制续聊稿"), false)
			check(session.Resize(1280, 808))
			d.selected = map[int]bool{messages[2].Seq: true, messages[3].Seq: true}
			d.goal = copyFor("补一条断网重连的回归测试", "Write a regression test for reconnecting offline maps")
			d.hideSource = true
			m.updateContinue(false)
			raw, err = json.Marshal(map[string]any{"included": 2, "prompt": q + "\n\n" + a})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			control(tr("编辑预览"), true)
			d.prompt = copyFor("Atlas · 离线地图\n\n", "Atlas · Offline maps\n\n") + q + "\n\n" + a + "\n\n" + d.goal
			paint()
			control(tr("完成编辑"), true)
			capture("draft")
			edited := d.prompt
			control(tr("全选"), true)
			if len(d.selected) != len(messages) || !d.preserved || d.prompt != edited {
				t.Fatal("从末两条切换到全部消息时应保留手写稿")
			}
			visible(tr("选项已变，预览仍是原稿"))
			control(tr("重新生成"), false)
			capture("preserved")
			control(tr("返回阅读"), true)
			control(tr("导入到记忆坞"), true)
			control(tr("返回全部对话"), false)
			capture("archive")
			m.pane, m.attachQuery = "attachments", file.Filename
			result, err := db.Attachments(backend.M{"q": m.attachQuery})
			check(err)
			raw, err = json.Marshal(result["items"])
			check(err)
			check(json.Unmarshal(raw, &m.attachList))
			if result["total"] != 1 || len(m.attachList) != 1 || m.attachList[0].ID != file.ID || m.attachList[0].ConversationTitle != m.reader.Title {
				t.Fatal("文件名搜索未命中示例原文的附件")
			}
			m.attachTotal = len(m.attachList)
			m.service.DataDir = db.Dir
			check(session.Resize(1080, 610))
			paint()
			control(tr("查看原文"), false)
			capture("attachment")
			control(tr("详情"), true)
			control(tr("另存为…"), false)
			m.clearImage()
			m.attachKind, m.attachList = "image", nil
			paint()
			control(tr("清除筛选"), true)
			if m.attachQuery != "" || m.attachKind != "all" || !m.attachLoading {
				t.Fatal("附件无结果时应能一次清除文件类型和查询词")
			}
			m.pane, m.command = "commands", file.Filename
			result, err = db.Search(backend.M{"q": m.command, "limit": 8})
			check(err)
			raw, err = json.Marshal(result["items"])
			check(err)
			check(json.Unmarshal(raw, &m.commands))
			if len(m.commands) != 1 || m.commands[0].ID != m.reader.ID || m.commands[0].MatchedField != "attachment" {
				t.Fatal("快速命令应按文件名找到示例对话")
			}
			paint()
			visible(tr("附件命中：") + file.Filename)
			control(m.reader.Title, false)
			capture("commands")
			control(tr("清除"), true)
			if m.command != "" || !m.commandPending {
				t.Fatal("清除命令搜索后应重新加载最近对话")
			}
			again, err := db.Import(m.filename, "auto", sample)
			check(err)
			if again["updated"] != 1 || again["imported"] != 0 {
				t.Fatalf("示例重复导入不应新增对话 %+v", again)
			}
		})
	}
}
