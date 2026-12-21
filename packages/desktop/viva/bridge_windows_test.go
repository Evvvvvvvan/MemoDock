package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestWindowsFileActions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	driver, err := app.NewDriver(app.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	dir := t.TempDir()
	doc := filepath.Join(dir, "项目记录.md")
	script := filepath.Join(dir, "项目记录.md.CMD")
	for _, path := range []string{doc, script} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !openPath(doc, false) || !openPath(script, false) {
		t.Fatal("文档或附件操作失败")
	}
	opened, _ := driver.LastOpenedPath()
	revealed, _ := driver.LastRevealedPath()
	if opened != doc || revealed != script || openPath("file:///C:/notes.md", true) || openPath("notes.md", false) {
		t.Fatalf("只应打开文档，脚本仅定位到资源管理器 %q %q", opened, revealed)
	}
	if err := driver.QueueSaveFile(doc, nil); err != nil {
		t.Fatal(err)
	}
	if panel(2, filepath.Base(doc)) != doc {
		t.Fatal("保存位置丢失")
	}
	if opt, ok := driver.LastSaveFileRequest(); !ok || opt.SuggestedName != filepath.Base(doc) || opt.DefaultExtension != "md" {
		t.Fatalf("文件名或后缀异常 %+v", opt)
	}
	if err := driver.QueueOpenFiles(nil, app.ErrCanceled); err != nil {
		t.Fatal(err)
	}
	if panel(0, "选择文件") != "" {
		t.Fatal("取消选择后仍然返回文件")
	}
}

func TestWindowsSymbolBounds(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, ok := app.PlatformTextEngine().(gfx.TextRasterizer)
	if !ok {
		t.Fatal("Windows文字引擎无法绘制系统图标")
	}
	const size = 40
	style := gfx.TextStyle{
		Face: gfx.FontFamily("Segoe MDL2 Assets"), Size: size,
		Color: gfx.Color{Red: 0.09, Green: 0.49, Blue: 0.95, Alpha: 1},
	}
	for name, symbol := range windowsSymbols {
		// 参考画布在字形上下留足空间，去掉透明边界后逐字节核对，避免缩小图标掩盖裁切。
		ref, err := engine.RasterizeText(symbol, style, 1, size, size*2)
		if err != nil {
			t.Fatalf("%s 参考字形绘制失败: %v", name, err)
		}
		icon := imageBitmap("symbol:"+name, 1, size)
		if icon.Width != size || icon.Height != size || icon.Stride != size*4 || len(icon.Pix) != size*size*4 {
			t.Errorf("%s 图标尺寸异常 %d×%d，行跨度%d，像素数据%d字节", name, icon.Width, icon.Height, icon.Stride, len(icon.Pix))
			continue
		}
		want, got := bytes.Trim(ref.Pix, "\x00"), bytes.Trim(icon.Pix, "\x00")
		if len(want) == 0 || !bytes.Equal(got, want) {
			t.Errorf("%s 图标与完整字形不符，实际跨度%d字节，参考跨度%d字节", name, len(got), len(want))
		}
	}
	t.Logf("核对%d个Segoe MDL2 Assets图标，输出%d×%d，参考画布%d×%d", len(windowsSymbols), size, size, size, size*2)
}

func TestWindowsSearchIconScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	icon := imageBitmap("symbol:magnifyingglass", 1, 40)
	// 用Windows原生渲染器分别绘制搜索栏和空页面的放大镜，量取实际着色的像素范围。
	config := app.Config{
		Width: 64, Height: 48, ClearColor: app.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		Paint: func(c *gfx.Canvas, _ gfx.Size) {
			c.DrawBitmap(icon, gfx.Rect{X: 4, Y: 16, Width: 16, Height: 16})
			c.DrawBitmap(icon, gfx.Rect{X: 28, Y: 8, Width: 32, Height: 32})
		},
	}
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		session, err := headless.Open(config, nil, headless.Options{Scale: scale})
		if err != nil {
			t.Fatal(err)
		}
		frame, err := session.Image()
		session.Close()
		if err != nil {
			t.Fatal(err)
		}
		for i, size := range []int{16, 32} {
			left := []int{0, 24, 64}
			var ink image.Rectangle
			for x := int(float64(left[i]) * scale); x < int(float64(left[i+1])*scale); x++ {
				for y := range frame.Bounds().Dy() {
					p := frame.RGBAAt(x, y)
					if int(p.B)-int(p.R) > 16 {
						ink = ink.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			want := int(float64(size) * scale)
			t.Logf("%.0f%% 放大镜%d，实际%d×%d像素", 100*scale, size, ink.Dx(), ink.Dy())
			if ink.Dx() < want-1 || ink.Dy() < want-1 {
				t.Errorf("放大镜边缘缺失，预期边长%d像素，实际范围%v", want, ink)
			}
		}
	}
}

func TestWindowsImagePreview(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{R: 255, A: 128}), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "预览.png")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	pic := photo(path, 4)
	if pic.Width != 4 || pic.Height != 2 || pic.Stride != 16 || !bytes.Equal(pic.Pix[:4], []byte{0, 0, 128, 128}) {
		t.Fatalf("预览比例或透明度异常 %+v", pic)
	}
}
