package main

import (
	stdcolor "image/color"
	"sync/atomic"

	"gioui.org/layout"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/tabs"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

const (
	TabColours = iota
	TabTypography
	TabComponents
	TabPatterns
	TabCode
	TabMarkdown
	tabCount
)

var tabTitles = [tabCount]string{"Colours", "Typography", "Components", "Patterns", "Code", "Markdown"}

// The run from the foot of the tab strip to the first row of a tab's content.
const TabGap = Gap

func tabFill(c tokens.PlatformColors) stdcolor.NRGBA { return PaletteFrom(c).Backdrop }

// The strip's tabs are fixed when the strip is made, and the contents change
// with every emission, so the cells join the two. The page stores the selected
// tab's content when it is composed, and the strip reads that cell when it is
// laid out.
type tabCells [tabCount]atomic.Value

func (c *tabCells) store(tab int, w layout.Widget) {
	c[tab].Store(w)
}

func (c *tabCells) tabs() []tabs.Tab {
	out := make([]tabs.Tab, tabCount)
	for i := range out {
		cell := &c[i]
		out[i] = tabs.Tab{Title: tabTitles[i], Content: func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			if w, ok := cell.Load().(layout.Widget); ok && w != nil {
				layout.Inset{Top: TabGap}.Layout(gtx, w)
			}
			return layout.Dimensions{Size: size}
		}}
	}
	return out
}

// The strip is drawn through [WindowTheme], so its titles and the selected
// tab's mark follow the scheme control with the rest of the window.
func TabStrip(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], cells *tabCells) rx.Observable[layout.Widget] {
	return tabs.Tabs(WindowTheme(th, modelObs), tabs.Props{
		Tabs:     cells.tabs(),
		Selected: rx.Map(modelObs, func(m Model) int { return m.Tab }),
		Fill:     tabFill,
		OnSelect: func(gtx layout.Context, idx int) {
			mvu.MessageOp{Message: SelectTab{Index: idx}}.Add(gtx.Ops)
		},
	})
}
