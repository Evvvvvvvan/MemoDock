package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestConversationBrand(t *testing.T) {
	for _, tc := range []struct{ platform, externalID, origin, want string }{
		{"custom", "alma:thread-1", "alma", "alma"},
		{"custom", "alma:thread-1", "", "custom"},
		{"custom", "alma:thread-1", "custom", "custom"},
		{"custom", "alma:thread-1", "alma-pending", "custom"},
		{"custom", "doc:1", "alma", "custom"},
		{"custom", "alma:", "alma", "custom"},
		{"claude", "alma:thread-1", "alma", "claude"},
	} {
		var d detail
		if err := json.Unmarshal([]byte(`{"platform":"`+tc.platform+`","externalId":"`+tc.externalID+`","importOrigin":"`+tc.origin+`","tags":["Alma"]}`), &d); err != nil {
			t.Fatal(err)
		}
		if got := d.brand(); got != tc.want {
			t.Errorf("%s/%s: got %s, want %s", tc.platform, tc.externalID, got, tc.want)
		}
	}
}

// 原生页面只能从已配对的本地API读取业务数据，不能访问桌面资源和后台脚本。
func TestWorkspaceAssets(t *testing.T) {
	m := &model{}
	for _, path := range []string{"/session/index.html", "/session/assets/index.js", "/session/mcp/backend.cjs", "/index.html", "//other/api/config", "http://localhost/api/stats"} {
		if _, err := m.get(t.Context(), "GET", path); err == nil {
			t.Fatalf("允许了非业务地址 %q", path)
		}
	}
}

func TestFullPackageUsesNativeRuntime(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Helpers"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "Helpers", "node")
	if err := os.WriteFile(bin, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if stdioMode([]string{"app", bin}, dir) || !stdioMode([]string{"app", "--stdio"}, dir) || !stdioMode([]string{"app", filepath.Join(dir, "mcp", "index.cjs")}, dir) {
		t.Fatal("仅支持内置Stdio和固定旧入口")
	}
}

func TestPreviewRuneBoundary(t *testing.T) {
	for input, want := range map[string]string{"甲😀乙": "甲😀…", "甲😀": "甲😀", "a": "a"} {
		if got := short(input, 2); got != want {
			t.Errorf("%q 得到 %q", input, got)
		}
	}
}

func TestStartupConnection(t *testing.T) {
	m := &model{connected: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.get(ctx, "GET", "/api/stats"); !errors.Is(err, context.Canceled) {
		t.Fatal("校验期间请求未响应取消")
	}
	if err := m.connect(packet{Event: "ready", Data: []byte(`{"apiBaseUrl":"http://localhost:9","port":9,"authToken":"test"}`)}); err == nil {
		t.Fatal("未拒绝地址不匹配的后台")
	}
	select {
	case <-m.connected:
		t.Fatal("连接尚未建立")
	default:
	}
	if err := m.connect(packet{Event: "ready", Data: []byte(`{"apiBaseUrl":"http://127.0.0.1:9","port":9,"authToken":"test"}`)}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-m.connected:
	default:
		t.Fatal("未释放等候中的请求")
	}
}

func TestBackendDelivery(t *testing.T) {
	m := &model{pending: map[int64]callback{}, requests: make(chan []byte, 1)}
	var results []string
	id := m.backend("relay", []any{"read"}, func(p json.RawMessage) { results = append(results, string(p)) }, func(p json.RawMessage, err error) {
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, string(p))
	})
	m.dispatch(packet{ID: id, Preview: json.RawMessage("1")})
	m.dispatch(packet{ID: id, Result: json.RawMessage("2")})
	m.dispatch(packet{ID: id, Result: json.RawMessage("3")})
	if strings.Join(results, ",") != "1,2" || len(m.pending) != 0 {
		t.Fatalf("异步回调顺序错误 %v", results)
	}
}

func TestNativeExports(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "原件.md")
	if err := saveTo(path, strings.NewReader("保留")); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	go func() { w.Write([]byte("未完整写入")); w.CloseWithError(io.ErrUnexpectedEOF) }()
	if err := saveTo(path, r); err == nil {
		t.Fatal("未报告中断")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "保留" {
		t.Fatal("导出中断覆盖了原件")
	}
	base := filepath.Join(dir, "attachments")
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "文件.md")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if attachmentPath(dir, link) != "" {
		t.Fatal("不能通过附件越过数据目录")
	}
}

func TestAttachmentSaveName(t *testing.T) {
	a := attachment{Filename: "原图.png", MimeType: "image/jpeg", LocalPath: "/archive/file.jpg"}
	if a.saveName() != "原图.jpg" || a.Filename != "原图.png" {
		t.Fatal("另存时应建议真实图片格式并保留原始文件名")
	}
	a.LocalPath = ""
	if a.saveName() != a.Filename || attachmentSize(a) != "仅记录" {
		t.Fatal("仅记录的附件不应推断本机文件")
	}
}

func TestDesktopTools(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := &model{platforms: []platform{{"codex", "Codex", "agent"}}, tags: []tagSummary{{"测试", 1}}}
	m.service.Theme = "light"
	m.filename = strings.Repeat("项目交接资料", 28) + ".md"
	m.attachList = []attachment{{ID: "p", Filename: strings.Repeat("项目截图", 40) + ".png", Platform: "codex", ConversationTitle: strings.Repeat("测试项目", 30)}}
	m.attachList = append(m.attachList, attachment{ID: "doc", Filename: "说明.txt", Platform: "codex", SizeBytes: 12, LocalPath: "说明.txt"})
	m.attachList = append(m.attachList, attachment{ID: "clip", Filename: "codex-clipboard-aabbccdd-1234-4567-89ab-0123456789ab.png", MimeType: "image/png", Platform: "codex", ConversationTitle: "路线测试", LocalPath: "clip.png"})
	m.attachTotal = len(m.attachList)
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 980, Height: 610, Invalidator: &m.wake}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for _, pane := range []string{"import", "导入结果", "重复文档", "文档预览", "attachments", "附件预览", "图片预览", "附件空态", "commands", "命令空态"} {
		m.pane = pane
		m.clearImage()
		var required []string
		switch pane {
		case "import":
			required = []string{"选择文件…"}
		case "导入结果":
			m.pane = "import"
			m.imported = &importSummary{DetectedFormat: "memodock", Imported: 7, Skipped: 1, Errors: []string{"附件缺失"}}
			required = []string{"返回全部对话"}
		case "重复文档":
			m.pane = "import"
			m.imported = &importSummary{DetectedFormat: "本地文档", Skipped: 1, existingID: "original"}
			required = []string{"查看原文"}
		case "文档预览":
			m.pane = "import"
			m.doc = documentPreview{Text: "正文", Format: "纯文本"}
			required = []string{"取消", "确认导入文档"}
		case "attachments":
			required = []string{"搜索附件", "查看原文", "预览", "详情", "补全原件"}
		case "附件预览":
			m.pane = "attachments"
			m.attachmentPreview = m.attachList[0]
			required = []string{"查看原文", "返回"}
		case "图片预览":
			m.pane = "attachments"
			m.attachmentPreview = m.attachList[0]
			m.attachmentPreview.LocalPath = "fixture.png"
			m.attachmentPreview.SourceURL = "https://example.invalid/fixture.png"
			m.picture = gfx.Bitmap{ID: 1234, Width: 800, Height: 600, Stride: 3200, Pix: make([]byte, 3200*600)}
			m.imageZoom = 2
			required = []string{"另存为…", "用默认应用查看", "打开来源链接", "缩小", "放大", "适合窗口"}
		case "附件空态":
			m.pane = "attachments"
			m.attachList, m.attachTotal = nil, 0
			required = []string{"搜索附件"}
		case "commands":
			required = []string{"搜索对话或命令", "同步本地对话"}
		case "命令空态":
			m.pane = "commands"
			m.command = "不匹配的操作"
			required = []string{"搜索对话或命令"}
		}
		for _, compact := range []bool{true, false} {
			m.compact = compact
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			visible := map[string]bool{}
			for _, h := range driver.Snapshot().Hits {
				if h.Backdrop || h.IsLabel || h.Label == "" {
					continue
				}
				b := h.Bounds
				visible[h.Label] = b.Width > 0 && b.Height > 0 && b.Y >= 0 && b.Y+b.Height <= 611
				if b.Width > 0 && (b.X < 0 || b.X+b.Width > 981) {
					t.Errorf("%s 横向越界 %s %+v", pane, h.Label, b)
				}
			}
			for _, label := range required {
				if !visible[label] {
					t.Errorf("%s 窄窗口中无法操作 %s，侧栏收起 %t", pane, label, compact)
				}
			}
			if pane == "命令空态" && m.commandCount != 0 {
				t.Error("空搜索仍可执行命令")
			}
			if pane == "图片预览" && !compact {
				for _, step := range []struct {
					label string
					zoom  float32
				}{{"适合窗口", 1}, {"放大", 1.25}, {"缩小", 1}} {
					for _, hit := range driver.Snapshot().Hits {
						if hit.Label == step.label && !hit.IsLabel && !hit.Backdrop {
							r := hit.Bounds
							if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
								t.Fatal(err)
							}
							break
						}
					}
					if m.imageZoom != step.zoom {
						t.Errorf("%s 后缩放为 %v，预期 %v", step.label, m.imageZoom, step.zoom)
					}
				}
			}
		}
	}
}
