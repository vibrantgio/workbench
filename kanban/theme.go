package main

import (
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// Each LiveTheme emission is a static snapshot, so every field resolves at
// once.
type themed struct {
	components theme.Theme
	platform   tokens.PlatformColors
	typ        tokens.Typography
	shaper     *text.Shaper
	spacing    tokens.SpacingScale
	radius     tokens.RadiusScale
	density    tokens.Density
	// It is read once when the window is composed, so that no frame asks the
	// platform.
	scrollBars desktop.ScrollBarSetting
}

func (t themed) bar() scrollbar.Style {
	s := scrollbar.FromTokens(t.platform, t.platform.ControlBackground)
	if t.scrollBars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

// DERIVED: the platform has no board and gives no column width. The current
// kanban apps give a column a fixed width near 270 dp.
const columnWidth unit.Dp = 272

// The platform gives no gap between a board's columns or cards.
var (
	// DERIVED: the spacing scale's S3.
	columnGap = unit.Dp(tokens.Spacing.S3)
	// DERIVED: the spacing scale's S4, the card's own inset.
	boardInset = unit.Dp(tokens.Spacing.S4)
	// DERIVED: the spacing scale's S2, which keeps each card apart and the
	// cards of one column together as one run.
	cardGap = unit.Dp(tokens.Spacing.S2)
)

func themes(th rx.Observable[theme.Theme], bars desktop.ScrollBarSetting) rx.Observable[themed] {
	return rx.SwitchMap(th, func(t theme.Theme) rx.Observable[themed] {
		return rx.Map(rx.CombineLatest5(t.Platform, t.Typography, t.Spacing, t.Radius, t.Density),
			func(n rx.Tuple5[tokens.PlatformColors, tokens.Typography, tokens.SpacingScale, tokens.RadiusScale, tokens.Density]) themed {
				return themed{components: t, platform: n.First, typ: n.Second, shaper: n.Second.Shaper(),
					spacing: n.Third, radius: n.Fourth, density: n.Fifth, scrollBars: bars}
			})
	})
}

func BackdropLayer(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	return rx.Map(colors, func(c tokens.PlatformColors) layout.Widget {
		return backdrop.Widget(c.ControlBackground)
	})
}
