package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func tintIcon(bitmap *gfx.Bitmap, color ui.Color) {
	for i := 0; i < len(bitmap.Pix); i += 4 {
		alpha := float32(bitmap.Pix[i+3])
		bitmap.Pix[i] = byte(color.Blue * alpha)
		bitmap.Pix[i+1] = byte(color.Green * alpha)
		bitmap.Pix[i+2] = byte(color.Red * alpha)
	}
	bitmap.Version++
}

// The toolbar keeps the platform glyph shapes, including their familiar
// settings gear, while giving resting and active states separate theme tints.
func (m *model) titlebarSymbol(name string, active bool) gfx.Icon {
	key := "titlebar:" + name
	color := m.palette.Foreground
	if active {
		key += ":active"
		color = m.palette.Info
	}
	pic, ok := m.icons[key]
	if !ok {
		base := m.icons["tool:"+name]
		if base.Width == 0 {
			return m.symbol(name)
		}
		pic = base
		pic.Pix = append([]byte(nil), base.Pix...)
		pic.ID = uint64(len(m.icons) + 1)
		tintIcon(&pic, color)
		m.icons[key] = pic
	}
	return gfx.Icon{ViewBox: float32(pic.Width), Bitmap: &pic}
}
