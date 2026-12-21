package main

import (
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/tokens"
)

// The setting is read once where the window is composed, so no frame asks
// the platform and no still render depends on the machine it runs on.
func scrollBarStyle(s scrollbar.Style, bars desktop.ScrollBarSetting) scrollbar.Style {
	if bars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

func columnBar(c tokens.PlatformColors, bars desktop.ScrollBarSetting) scrollbar.Style {
	return scrollBarStyle(scrollbar.FromTokens(c, c.ControlBackground), bars)
}
