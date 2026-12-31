package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type themePreset struct {
	id, label, mode                                                                string
	background, sidebar, surface, border, hover, selection, ink, mutedInk, primary ui.Color
}

// Each tile is a complete scheme rather than an accent-only change.
var themePresets = []themePreset{
	{id: "light", label: "浅色", mode: "light"},
	{id: "dark", label: "深色", mode: "dark"},
	{"cobalt", "企业蓝", "light", ui.RGB(246, 249, 255), ui.RGB(231, 239, 253), ui.RGB(255, 255, 255), ui.RGB(207, 221, 242), ui.RGB(219, 232, 251), ui.RGB(205, 224, 255), ui.RGB(24, 43, 76), ui.RGB(82, 105, 143), ui.RGB(34, 88, 180)},
	{"pine", "青松绿", "light", ui.RGB(246, 250, 247), ui.RGB(231, 241, 234), ui.RGB(255, 255, 255), ui.RGB(205, 224, 212), ui.RGB(218, 235, 224), ui.RGB(201, 229, 212), ui.RGB(28, 54, 41), ui.RGB(86, 115, 99), ui.RGB(28, 113, 72)},
	{"crimson", "中国红", "light", ui.RGB(255, 248, 247), ui.RGB(250, 234, 232), ui.RGB(255, 253, 252), ui.RGB(237, 212, 209), ui.RGB(248, 223, 220), ui.RGB(245, 208, 204), ui.RGB(75, 34, 34), ui.RGB(137, 94, 90), ui.RGB(180, 47, 45)},
	{"warm", "暖玉纸", "light", ui.RGB(251, 248, 240), ui.RGB(242, 235, 219), ui.RGB(255, 253, 247), ui.RGB(225, 215, 193), ui.RGB(236, 226, 205), ui.RGB(231, 218, 188), ui.RGB(66, 55, 39), ui.RGB(125, 110, 84), ui.RGB(139, 98, 40)},
}

func findThemePreset(id string) (themePreset, bool) {
	for _, p := range themePresets {
		if p.id == id {
			return p, true
		}
	}
	return themePreset{}, false
}

func (p themePreset) apply(t *ui.Theme) {
	if p.id == "light" || p.id == "dark" {
		return
	}
	t.Background, t.Foreground = p.background, p.ink
	t.Card, t.CardElevated, t.Popover = p.surface, p.surface, p.surface
	t.CardForeground, t.PopoverForeground = p.ink, p.ink
	t.Muted, t.MutedForeground = p.sidebar, p.mutedInk
	t.Border, t.Input, t.Hover = p.border, p.border, p.hover
	t.Selection, t.Secondary, t.Accent = p.selection, p.sidebar, p.hover
	t.SecondaryForeground, t.AccentForeground = p.ink, p.ink
	t.Primary, t.PrimaryForeground, t.Info, t.Ring = p.primary, ui.RGB(255, 255, 255), p.primary, p.primary
}

var themePaletteIcon = gfx.Icon{ViewBox: 24, Stroke: 1.7, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(12, 3), gfx.CubicTo(0, 3, 0, 21, 12, 21), gfx.CubicTo(16, 21, 10, 15, 16, 15),
	gfx.CubicTo(24, 15, 23, 3, 12, 3), gfx.ClosePath(),
	gfx.MoveTo(7, 10), gfx.LineTo(7.1, 10), gfx.MoveTo(10, 6.5), gfx.LineTo(10.1, 6.5),
	gfx.MoveTo(15, 7), gfx.LineTo(15.1, 7), gfx.MoveTo(18, 10), gfx.LineTo(18.1, 10),
}}

func (m *model) activeScheme() string {
	if m.colorScheme != "" {
		return m.colorScheme
	}
	return m.service.Theme
}

func (m *model) chooseScheme(id string) {
	p, ok := findThemePreset(id)
	if !ok && id != "system" {
		return
	}
	mode := p.mode
	if id == "system" {
		mode = "system"
	}
	// Serialize config writes so rapid clicks cannot leave an older mode on disk.
	if m.themePending {
		m.themeNext = id
		return
	}
	m.themePending = true
	m.api("PATCH", "/api/config", map[string]string{"theme": mode}, nil, func(err error) {
		m.themePending = false
		if m.themeNext != "" {
			next := m.themeNext
			m.themeNext = ""
			m.chooseScheme(next)
			return
		}
		if err != nil {
			m.fail(err)
			return
		}
		m.colorScheme = id
		if id == "system" {
			m.colorScheme = ""
		}
		m.setTheme(mode)
		m.adminState.config.Theme = mode
	})
}

func (m *model) themePicker() {
	trigger := ui.Button(tr("切换主题")).Icon(themePaletteIcon).IconOnly().Ghost().Size(28, 28).Tooltip(tr("切换主题"))
	if trigger.Clicked() {
		m.themeOpen = !m.themeOpen
	}
	ui.Popover(trigger, &m.themeOpen, ui.PopoverSpec{Width: 288, Align: ui.End, Padding: 10, Instant: true}, func() {
		ui.Column().Gap(8).Children(func() {
			m.themePresetGrid(3, false)
			divider()
			m.systemThemeSwitch(false)
		})
	})
}

var themeCheckIcon = gfx.Icon{ViewBox: 16, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(3, 8), gfx.LineTo(6.5, 11.5), gfx.LineTo(13, 4.5),
}}

func (m *model) themePresetGrid(columns int, disabled bool) {
	ui.Column().FillWidth().Gap(8).Children(func() {
		for start := 0; start < len(themePresets); start += columns {
			ui.Row().FillWidth().Gap(8).Children(func() {
				for _, p := range themePresets[start:min(start+columns, len(themePresets))] {
					ui.Key(p.id)
					active := m.activeScheme() == p.id
					border, background := ui.PageTheme().Border, ui.PageTheme().Card
					if active {
						border, background = ui.PageTheme().Primary, ui.PageTheme().Selection
					}
					tile := ui.Column().Width(0).Grow(1).Height(76).Pad(6).Gap(5).Items(ui.Center).Justify(ui.Center).
						Background(background).Border(1, border).Radius(8).Disabled(disabled).
						Hover(ui.Look{}.Background(ui.PageTheme().Hover)).HitWith(ui.ID(), tr(p.label), gfx.HitOptions{Role: gfx.RoleButton, Selected: active})
					tile.Children(func() {
						left, right := p.background, p.primary
						if p.id == "light" {
							left, right = ui.RGB(255, 255, 255), ui.RGB(39, 100, 220)
						}
						if p.id == "dark" {
							left, right = ui.RGB(27, 30, 37), ui.RGB(137, 188, 255)
						}
						ui.Stack().Size(28, 28).Radius(14).Clip().Background(left).Border(1, ui.PageTheme().Border).Children(func() {
							ui.Row().Absolute().Left(14).Top(0).Size(14, 28).Background(right)
							if active {
								ui.Row().Absolute().Left(7).Top(7).Size(14, 14).Radius(7).Background(ui.PageTheme().Primary).
									Items(ui.Center).Justify(ui.Center).Children(func() { ui.Icon(themeCheckIcon).Size(10, 10).Color(ui.PageTheme().PrimaryForeground) })
							}
						})
						ui.Text(tr(p.label)).FontSize(11)
					})
					if tile.Clicked() {
						m.chooseScheme(p.id)
					}
				}
			})
		}
	})
}

func (m *model) systemThemeSwitch(disabled bool) {
	follow := m.service.Theme == "system"
	ui.Row().FillWidth().Height(32).Items(ui.Center).Gap(12).Children(func() {
		ui.Text(tr("跟随系统")).FontSize(12)
		ui.Spacer()
		if ui.Switch(&follow, "").Label(tr("跟随系统")).Disabled(disabled || m.themePending).Changed() {
			if follow {
				m.chooseScheme("system")
			} else {
				mode := "light"
				// Keep the currently displayed mode when automatic following is disabled.
				if m.palette.Background.Red+m.palette.Background.Green+m.palette.Background.Blue < 1.5 {
					mode = "dark"
				}
				m.chooseScheme(mode)
			}
		}
	})
}

func (m *model) themeSettings(disabled bool) {
	columns := 6
	if ui.PageBounds().Width-m.sidebarWidth() < 850 {
		columns = 3
	}
	ui.Column().FillWidth().PadY(12).Gap(12).Children(func() {
		ui.Column().FillWidth().Gap(2).Children(func() {
			ui.Text(tr("外观")).FontSize(13)
			adminHint(tr("跟随系统时，明暗模式会自动切换。"))
		})
		m.themePresetGrid(columns, disabled)
		m.systemThemeSwitch(disabled)
	})
}
