package main

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"memodock/desktop/internal/bundle"
	"os"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/iconpng"
	"github.com/vivaui/viva/gfx"
)

func (m *model) loadLogo(path string) error {
	data, err := bundle.ReadFile(path)
	if err != nil {
		return err
	}
	icon, err := iconpng.DecodeFit(data, 256)
	if err != nil {
		return err
	}
	m.windowIcon = icon
	// 托盘使用原始RGBA，Viva画布需要预乘透明度的BGRA。
	src := &image.NRGBA{Pix: icon.RGBA, Rect: image.Rect(0, 0, icon.Size, icon.Size), Stride: icon.Size * 4}
	logo := scaledBitmap(src, icon.Size)
	logo.ID = uint64(len(m.icons) + 1)
	m.icons["memodock"] = logo
	return nil
}

// 用系统自带的Segoe MDL2 Assets绘制，与侧栏和阅读器共用同一套图标名称。
var windowsSymbols = map[string]string{
	"number": "\ue8ec", "tray.full": "\ue8f2", "star": "\ue734", "paperclip": "\ue723",
	"arrow.triangle.branch": "\ue72d", "person.crop.circle.fill": "\ue77b", "externaldrive": "\ue770",
	"square.and.arrow.down": "\ue896", "point.3.connected.trianglepath.dotted": "\ue71b",
	"gearshape": "\ue713", "arrow.triangle.2.circlepath": "\ue895", "sidebar.left": "\ue89f",
	"chevron.left": "\ue76b", "chevron.right": "\ue76c", "chevron.down": "\ue70d", "chevron.up": "\ue70e",
	"command": "\ue756", "magnifyingglass": "\ue721", "xmark.circle.fill": "\ue711",
	"line.3.horizontal.decrease.circle": "\ue71c", "checkmark.circle": "\ue73a",
	"list.bullet": "\ue8fd", "doc.on.doc": "\ue8c8", "ellipsis": "\ue712", "star.fill": "\ue735",
	"arrow.up.left.and.arrow.down.right": "\ue740", "arrow.down.right.and.arrow.up.left": "\ue73f",
	"arrow.up.to.line": "\ue74a",
}

func imageBitmap(path string, id uint64, size int) gfx.Bitmap {
	symbol := windowsSymbols[strings.TrimPrefix(path, "symbol:")]
	engine, ok := app.PlatformTextEngine().(gfx.TextRasterizer)
	if !ok || symbol == "" {
		return gfx.Bitmap{}
	}
	style := gfx.TextStyle{
		Face: gfx.FontFamily("Segoe MDL2 Assets"), Size: float32(size),
		Color: gfx.Color{Red: 0.09, Green: 0.49, Blue: 0.95, Alpha: 1},
	}
	// MDL2图标占满基线上方的方框。Viva按行高居中，画布每增高两像素，基线下移一像素。
	var canvas gfx.Canvas
	canvas.SetPixelScale(1)
	baseline := int(canvas.LabelBaseline(gfx.Rect{Height: float32(size)}, style))
	icon, err := engine.RasterizeText(symbol, style, 1, size, size+2*(size-baseline))
	if err != nil {
		return gfx.Bitmap{}
	}
	icon.Height = size
	icon.Pix = icon.Pix[:size*icon.Stride]
	icon.ID = id
	return icon
}

func photo(path string, size int) gfx.Bitmap {
	file, err := os.Open(path)
	if err != nil {
		return gfx.Bitmap{}
	}
	defer file.Close()
	// 标准库会解码整张图片，先限制像素总数，避免异常大图耗尽内存。
	cfg, _, err := image.DecodeConfig(file)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16*1024*1024/cfg.Height {
		return gfx.Bitmap{}
	}
	if _, err := file.Seek(0, 0); err != nil {
		return gfx.Bitmap{}
	}
	decoded, _, err := image.Decode(file)
	src, ok := decoded.(image.RGBA64Image)
	if err != nil || !ok {
		return gfx.Bitmap{}
	}
	return scaledBitmap(src, size)
}

func scaledBitmap(src image.RGBA64Image, size int) gfx.Bitmap {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if edge := max(w, h); edge > size {
		w, h = max(1, w*size/edge), max(1, h*size/edge)
	}
	pix := make([]byte, w*h*4)
	for y := range h {
		sy := bounds.Min.Y + (2*y+1)*bounds.Dy()/(2*h)
		for x := range w {
			sx := bounds.Min.X + (2*x+1)*bounds.Dx()/(2*w)
			c := src.RGBA64At(sx, sy)
			i := (y*w + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = byte(c.B>>8), byte(c.G>>8), byte(c.R>>8), byte(c.A>>8)
		}
	}
	return gfx.Bitmap{Pix: pix, Width: w, Height: h, Stride: w * 4}
}
