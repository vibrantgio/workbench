package main

import (
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

func BackdropLayer(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	return rx.Map(colors, func(c tokens.PlatformColors) layout.Widget {
		return backdrop.Widget(c.WindowBackground)
	})
}

// The Field is subscription-scoped state, so it lives in an rx.Defer
// factory and is built exactly once per subscription; each theme emission
// re-keys the one stroke colour in place.
func FieldLayer(win *app.Window, th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	return rx.Defer(func() rx.Observable[layout.Widget] {
		field := NewField(win, unit.Dp(windowW), unit.Dp(windowH))
		return rx.Map(colors, func(c tokens.PlatformColors) layout.Widget {
			field.SetColors(c)
			return field.Widget()
		})
	})
}
