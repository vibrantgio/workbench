package main

import (
	"gioui.org/layout"
	"gioui.org/text"

	"github.com/vibrantgio/components/gallery/inventory"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/tokens"
)

// They are the lookup key rather than an index, so a group reordered upstream
// still lands on the tab that names it. TabItems returns nothing for a name no
// group has, and TestEveryTabNamesALiveGroup turns that into a failure.
const (
	groupComponents  = "Components"
	groupPatterns    = "Patterns"
	groupMarkdown    = "Markdown"
	groupFoundations = "Foundations"
)

// The Colours, Typography and Code tabs are not cut from the inventory's
// groups. The Foundations group has no tab of its own: its colour section is
// the board on the Colours tab, and its type scale is the Typography tab.
var tabGroups = map[int]string{
	TabComponents: groupComponents,
	TabPatterns:   groupPatterns,
	TabMarkdown:   groupMarkdown,
}

type judged struct {
	col    tokens.PlatformColors
	typ    tokens.Typography
	shaper *text.Shaper
	styles highlight.StylePair
	// It is read once, when the window is composed.
	bars desktop.ScrollBarSetting
	// Each inventory draws the macOS control marks when pinned, so a still render
	// gives the same bytes on every machine.
	pinned bool
}

func (j judged) prepare(inv **inventory.Inventory) *inventory.Inventory {
	switch {
	case *inv == nil && j.pinned:
		*inv = inventory.NewForOS(j.shaper, "darwin")
	case *inv == nil:
		*inv = inventory.New(j.shaper)
	default:
		// A code face change needs the matching font collection. The
		// parsed documents stay.
		(*inv).SetShaper(j.shaper)
	}
	(*inv).SetTypography(j.typ)
	(*inv).SetCodeStyles(j.styles)
	(*inv).SetScrollbar(columnBar(j.col, j.bars))
	return *inv
}

// Each tab has its own inventory, so each tab keeps its own scroll positions
// and its own control states.
type groupPage struct {
	inv *inventory.Inventory
	st  *list.State
}

func GroupTab(j judged, page *groupPage, group string) layout.Widget {
	inv := j.prepare(&page.inv)
	return scrollingColumn(page.st, j.col, j.bars, inv.TabItems(j.col, group))
}

func columnBar(c tokens.PlatformColors, bars desktop.ScrollBarSetting) scrollbar.Style {
	return scrollBarStyle(scrollbar.FromTokens(c, inventory.SectionSurface(c)), bars)
}

func scrollingColumn(st *list.State, c tokens.PlatformColors, bars desktop.ScrollBarSetting, items []layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		gtx.Constraints = layout.Exact(size)
		bar := columnBar(c, bars)
		list.LayoutScrollbar(gtx, st, bar, list.AnchorFor(bar), items,
			func(gtx layout.Context, w layout.Widget) layout.Dimensions {
				return w(gtx)
			})
		return layout.Dimensions{Size: size}
	}
}
