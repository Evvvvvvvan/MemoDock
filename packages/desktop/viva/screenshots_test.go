//go:build darwin && vivahead

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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
			m := &model{ctx: t.Context(), assets: "../dist/native-assets", pending: map[int64]callback{}, requests: make(chan []byte, 4)}
			check(m.loadAssets())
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
			m.selected, m.reader.summary = m.rows[0].ID, m.rows[0]
			q := copyFor("离线模式下先显示上次保存的路线。恢复联网后，能保留用户放大的位置吗？", "Show the last saved route offline. Can we keep the same zoom level when the connection returns?")
			a := copyFor("可以。地图视角已单独保存。下一步是在地铁里模拟断网，确认重新连接后地图不会跳回起点。", "The map now stores its view separately. Next, simulate a dropped connection and check that the map stays put when the route refreshes.")
			m.reader.Messages = []message{{ID: "q", Role: "user", Content: q}, {ID: "a", Role: "assistant", Content: a}}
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
			paint()
			control(tr("导入与续聊"), true)
			raw, err := json.Marshal(transferInfo{Cwd: "/Projects/Atlas", Count: 2, Users: 1, Turns: 1, LastUser: q, LastReply: a, Codex: true})
			check(err)
			m.dispatch(packet{ID: m.nextID, Result: raw})
			paint()
			control(tr("导入 Codex…"), false)
			if useEnglish.Load() {
				for _, text := range session.Snapshot().Texts {
					for _, r := range text.Value {
						if unicode.Is(unicode.Han, r) {
							t.Errorf("英文界面中出现未翻译的控件 %q", text.Value)
							break
						}
					}
				}
			}
			if out := os.Getenv("MEMODOCK_DOC_IMAGES"); out != "" {
				check(session.Screenshot(filepath.Join(out, "handoff-"+code+".png")))
			}
			check(session.Resize(980, 610))
			paint()
			control(tr("导入目标 · ")+"DeepSeek Harness", true)
			control(tr("保存 ZIP…"), false)
			control(tr("导入目标 · ")+"Claude Code", true)
			control(tr("保存 JSONL…"), false)
			control(tr("续聊稿"), true)
			control(tr("复制续聊稿"), false)
			control(tr("返回阅读"), true)
		})
	}
}
