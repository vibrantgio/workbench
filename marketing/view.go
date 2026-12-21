package main

import (
	"gioui.org/app"
	"gioui.org/layout"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/theme"
)

func buildLayers(win *app.Window, modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		return []rx.Observable[layout.Widget]{
			BackdropLayer(th),
			FieldLayer(win, th),
			ContentLayer(th, modelObs, bars),
		}
	}
}

// The page is inset by desktop.TopInset() so the Hero sits below the
// traffic lights.
func ContentLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	return underTitleBar(pageLayer(th, modelObs, bars))
}

// desktop.TopInset is read at frame time: it reports 0 until the window's
// first frame.
func underTitleBar(pageObs rx.Observable[layout.Widget]) rx.Observable[layout.Widget] {
	return rx.Map(pageObs, func(w layout.Widget) layout.Widget {
		return desktop.CapTop(desktop.TopInset, w)
	})
}
