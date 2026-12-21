package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	patsidebar "github.com/vibrantgio/patterns/sidebar"
	"github.com/vibrantgio/patterns/splitter"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

const (
	// The table's own cell padding, so the open feed's name in the toolbar stands
	// over the first glyph of the titles under it.
	listInsetDp = unit.Dp(cellPadDp)

	// The leading gutter of the toolbar's share over the content column.
	articleInsetDp = unit.Dp(detailPadDp)

	// Below the minimum a feed's name is nothing but an ellipsis; above the
	// maximum the pane competes with the list. The stored platform reference has
	// no reading for how narrow a sidebar may be dragged, so these bounds are the
	// window's own; they are the pair mindchat states.
	paneMinWidthDp = 160
	paneMaxWidthDp = 480

	// Wide enough for a query of a few words between the looking glass and the
	// clear mark, and narrow enough that the open feed's name keeps the leading
	// half of the share.
	searchFieldWDp = 180

	// Reserved for the Share button, which is drawn afterwards over the article:
	// the 24 dp mark box with the platform's measured 7 dp clear on each side.
	shareCapDp = 38

	// A long feed name is truncated at this width, so it runs out of room before it
	// runs into the search field.
	titleMaxDp unit.Dp = 220
)

// There is no inspector in this window, so the inspector's clamp stays empty.
// The list column states no maximum because the platform states none: the
// column grows until the article beside it reaches the content floor.
var frameLimits = shell.Limits{
	Pane: shell.Clamp{Min: paneMinWidthDp, Max: paneMaxWidthDp},
	List: shell.Clamp{Min: listColMinWDp},
}

func defaultArrangement() shell.Arrangement {
	return shell.Arrangement{
		PaneWidth: patsidebar.ExpandedWidth,
		ListWidth: shell.PlatformList.Width,
		PaneShown: true,
	}
}

// A render with no window behind it is told zero, as is every platform that
// keeps its own decorations, where there are no such buttons to clear. It is a
// variable so that a test can state a measurement it has no window to take.
var windowButtonsEnd = desktop.LeadingInset

type windowFrame struct {
	// One gesture source serves the Toggle Sidebar button in both places the
	// arrangement draws it.
	toggleClick widget.Clickable

	addClick widget.Clickable

	paneSplitter splitter.State
	listSplitter splitter.State
	paneW        unit.Dp
	listW        unit.Dp

	// sent is nil in a stored render, so that it does not write over the
	// file of a real window.
	sent *shell.SentArrangement

	// Kept so the composition can be measured after the fact rather than
	// recomputed from the tokens that placed it.
	geom shell.ThreeColumnLayout

	// A nil post sends to the frame's message op; a frame laid out without a
	// window posts to a recorder.
	post func(gtx layout.Context, msg mvu.Message)
}

func newWindowFrame(widths *shell.ArrangementMemory) *windowFrame {
	if widths == nil {
		a := defaultArrangement()
		return &windowFrame{paneW: a.PaneWidth, listW: a.ListWidth}
	}
	a := widths.Arrangement()
	return &windowFrame{paneW: a.PaneWidth, listW: a.ListWidth, sent: new(shell.SentArrangement)}
}

func (f *windowFrame) send(gtx layout.Context, msg mvu.Message) {
	if f.post != nil {
		f.post(gtx, msg)
		return
	}
	mvu.MessageOp{Message: msg}.Add(gtx.Ops)
}

// A reader who sent the pane away and found it back on the next launch would
// be reading a defect.
func openedOn(init func() (Model, mvu.Command), a shell.Arrangement) func() (Model, mvu.Command) {
	return func() (Model, mvu.Command) {
		m, cmd := init()
		m.sidebarHidden = !a.PaneShown
		return m, cmd
	}
}

type frameSlots struct {
	Rail   layout.Widget
	Rows   layout.Widget
	Pager  layout.Widget
	Search layout.Widget
	Main   layout.Widget
	Share  layout.Widget
}

// There is no footer under the content column: this window reports nothing
// about the article it is showing, so it has no status bar.
func (f *windowFrame) layout(gtx layout.Context, m Model, tok themeTokens, s frameSlots) layout.Dimensions {
	three := shell.ThreeColumn{
		PaneWidth:  f.paneW,
		PaneHidden: m.sidebarHidden,
		Pane: shell.PaneColumn{
			Marks: []layout.Widget{
				func(gtx layout.Context) layout.Dimensions {
					return f.paneAddFeed(gtx, tok)
				},
			},
			Rows: s.Rail,
		},
		PaneResize: &shell.PaneResize{
			State: &f.paneSplitter,
			Min:   frameLimits.Pane.Min, Max: frameLimits.Pane.Max,
			OnChange: func(w unit.Dp) { f.paneW = w },
		},
		ListWidth: f.listW,
		List: shell.ListColumn{
			Rows:   s.Rows,
			Footer: s.Pager,
		},
		ListResize: &shell.ListResize{
			State:    &f.listSplitter,
			Min:      frameLimits.List.Min,
			OnChange: func(w unit.Dp) { f.listW = w },
		},
		// The window's own surface is the backdrop layer's, so the arrangement paints
		// none. The list and the article are one reading surface parted by the seam,
		// which is Mail's reading.
		ContentFill: tok.col.ControlBackground,
		ListToolbar: f.listShare(m, tok, s.Search),
		Toolbar:     f.contentShare(),
		Toggle: &shell.ToggleSidebar{
			Click:        &f.toggleClick,
			Mark:         icons.Mark(icons.SidebarLeft),
			PaneTitle:    "Hide the feeds",
			ToolbarTitle: "Show the feeds",
			OnPress:      func(gtx layout.Context) { f.send(gtx, ToggleSidebar{}) },
		},
		Radius:  tokens.Radius,
		Density: tok.den,
		Main:    s.Main,
		// The empty state centres in the column's full frame, so it is laid out in a
		// box reaching a toolbar's share above the slot. Replaying the slot under the
		// toolbar's ops leaves what stands in the toolbar painting over that strip.
		MainFirst:        true,
		Over:             f.overlay(s.Share),
		WindowButtonsEnd: windowButtonsEnd,
		Sent:             f.sent,
		Report:           func(g shell.ThreeColumnLayout) { f.geom = g },
	}
	dims, _ := three.Layout(gtx, tok.col)
	return dims
}

// The name stands in Center rather than in the leading group: it is what the
// share says the column is showing, not a control, and with no leading group in
// front of it the two lay out in the same window column.
func (f *windowFrame) listShare(m Model, tok themeTokens, search layout.Widget) shell.Toolbar {
	return shell.Toolbar{
		ButtonFallback: listInsetDp,
		Lead:           listInsetDp,
		Center: func(gtx layout.Context) layout.Dimensions {
			return feedTitle(gtx, m, tok)
		},
		Trailing: []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return searchRoom(gtx, search)
		}},
	}
}

// The field reports its own depth so the row centres it.
func searchRoom(gtx layout.Context, w layout.Widget) layout.Dimensions {
	box := gtx.Dp(unit.Dp(searchFieldWDp))
	if w == nil {
		return layout.Dimensions{Size: image.Pt(box, 0)}
	}
	fgtx := gtx
	fgtx.Constraints.Min = image.Pt(box, 0)
	fgtx.Constraints.Max.X = box
	dims := w(fgtx)
	return layout.Dimensions{Size: image.Pt(box, dims.Size.Y)}
}

// The share carries no title, because the article's own name is the first
// thing the document draws. The Share anchor is drawn after the document,
// because a popover's surface has to win the paint and the hit test against
// everything it hangs over. The toolbar's drag must stop before it, since a
// move action swallows the press before any control beneath it sees one.
func (f *windowFrame) contentShare() shell.Toolbar {
	return shell.Toolbar{
		ButtonFallback: articleInsetDp,
		Lead:           articleInsetDp,
		Trailing: []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Dp(unit.Dp(shareCapDp)), 0)}
			},
		},
	}
}

func (f *windowFrame) paneAddFeed(gtx layout.Context, tok themeTokens) layout.Dimensions {
	if f.addClick.Clicked(gtx) {
		f.send(gtx, OpenAddFeed{})
	}
	return shell.PaneMark(gtx, tok.col, &f.addClick, icons.Mark(icons.Plus), "Add feed")
}

// The whole toolbar row less its trailing gutter is patterns/popover's room
// for the open surface; a box cut to the anchor would leave the list running
// off the window's trailing edge with nothing to clamp against.
func (f *windowFrame) overlay(share layout.Widget) layout.Widget {
	if share == nil {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		trail := gtx.Dp(shell.PlatformToolbar.Trail)
		depth := min(gtx.Dp(shell.ToolbarDepth), gtx.Constraints.Max.Y)
		room := gtx.Constraints.Max.X - trail
		if room <= 0 || depth <= 0 {
			return layout.Dimensions{}
		}
		sgtx := gtx
		sgtx.Constraints = layout.Exact(image.Pt(room, depth))
		return share(sgtx)
	}
}

// The feed's name is the window's one orientation cue for the list column
// once the pane is away.
func feedTitle(gtx layout.Context, m Model, tok themeTokens) layout.Dimensions {
	name := feedName(m.feeds, m.selectedFeed)
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(titleMaxDp))
	if gtx.Constraints.Max.X <= 0 {
		return layout.Dimensions{}
	}
	gtx = typeset.WithFill(gtx, tok.col.ControlBackground)
	return typeset.Text(gtx, tok.shaper, name, tok.typ.Headline,
		vgcolor.Flatten(tok.col.Label, tok.col.ControlBackground), 1)
}

// With no feed open it is the collection's name.
func feedName(groups []feedGroup, id FeedID) string {
	for _, g := range groups {
		for _, e := range g.Entries {
			if e.ID == id {
				return e.Title
			}
		}
	}
	return "Articles"
}
