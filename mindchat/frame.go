package main

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/splitter"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

const (
	// The content column's own row inset is also the toolbar's leading gutter, so
	// that the conversation's title stands over the first glyphs of the messages
	// under it. It is also the leading inset of the toolbar and the pane's strip
	// where the window has no control buttons to clear.
	transcriptInsetDp unit.Dp = 12

	// The cap is far enough that a real name fits whole, and near enough that no
	// name can crowd the picker at the row's other end.
	titleMaxDp unit.Dp = 360

	// Below the minimum a conversation's name is nothing but an ellipsis; above
	// the maximum the pane is no longer a column beside the transcript but a
	// second one competing with it. The stored reference has no reading for how
	// narrow a sidebar may be dragged, so these bounds are the window's own.
	paneMinWidthDp = 160
	paneMaxWidthDp = 480

	// The 432 must equal the prose width in UserCardMeasure, and the rest is
	// the air a turn keeps either side of itself. Narrower than this the
	// transcript is no longer a column of prose. It bounds the splitter and
	// nothing else, so a window is free to be narrower than it.
	transcriptMinWidthDp = 432 + 2*TurnInset
)

// There is no inspector in this window, so the inspector's clamp stays empty.
var frameLimits = shell.Limits{
	Pane: shell.Clamp{Min: paneMinWidthDp, Max: paneMaxWidthDp},
}

func defaultArrangement() shell.Arrangement {
	return shell.Arrangement{PaneWidth: SidebarWidth, PaneShown: true}
}

type windowFrame struct {
	// The arrangement draws the Toggle Sidebar button in two places. The two
	// places are one control, so they are one clickable and one message.
	toggleClick widget.Clickable

	paneSplitter splitter.State
	paneW        unit.Dp

	// It is nil in a stored render, so that it does not write over the file of a
	// real window.
	sent *shell.SentArrangement

	// The last frame's arrangement is kept so the composition can be measured
	// after the fact rather than recomputed from the tokens that placed it.
	geom shell.PaneLayout

	// A nil post leaves the frame's message op; a recorder is used where a frame
	// is laid out without a window to post to.
	post func(gtx layout.Context, msg mvu.Message)
}

func newWindowFrame(widths *shell.ArrangementMemory) *windowFrame {
	if widths == nil {
		return &windowFrame{paneW: defaultArrangement().PaneWidth}
	}
	return &windowFrame{paneW: widths.Arrangement().PaneWidth, sent: new(shell.SentArrangement)}
}

func (f *windowFrame) send(gtx layout.Context, msg mvu.Message) {
	if f.post != nil {
		f.post(gtx, msg)
		return
	}
	mvu.MessageOp{Message: msg}.Add(gtx.Ops)
}

func (f *windowFrame) layout(gtx layout.Context, m Model, t themed, col shell.PaneColumn, main, menu layout.Widget) layout.Dimensions {
	two := shell.TwoColumn{
		PaneWidth:  f.paneW,
		PaneHidden: m.SidebarHidden,
		Pane:       col,
		PaneResize: &shell.PaneResize{
			State: &f.paneSplitter,
			Min:   frameLimits.Pane.Min, Max: frameLimits.Pane.Max,
			Floor:    transcriptMinWidthDp,
			OnChange: func(w unit.Dp) { f.paneW = w },
		},
		Surface:     t.col.WindowBackground,
		ContentFill: t.palette.Transcript,
		Toolbar:     f.toolbar(m, t),
		Toggle: &shell.ToggleSidebar{
			Click:        &f.toggleClick,
			Mark:         icons.Mark(icons.SidebarLeft),
			PaneTitle:    "Hide the conversations",
			ToolbarTitle: "Show the conversations",
			OnPress:      func(gtx layout.Context) { f.send(gtx, ToggleSidebar{}) },
		},
		Radius:           tokens.Radius,
		Density:          t.den,
		Main:             main,
		Over:             f.picker(menu),
		WindowButtonsEnd: windowButtonsEnd,
		Sent:             f.sent,
		Report:           func(g shell.PaneLayout) { f.geom = g },
	}
	dims, _ := two.Layout(gtx, t.col)
	return dims
}

// The row carries no section label: the strip's line is for controls and
// identities, and a category is neither.
func (f *windowFrame) toolbar(m Model, t themed) shell.Toolbar {
	return shell.Toolbar{
		ButtonFallback: transcriptInsetDp,
		Lead:           transcriptInsetDp,
		Center: func(gtx layout.Context) layout.Dimensions {
			return chatTitle(gtx, m, t)
		},
		// The picker's cap is reserved here and drawn after the transcript, because a
		// popover's surface has to win the paint and the hit test against everything
		// it hangs over. The reservation stands in the group so that the toolbar's
		// drag stops before the control: a move action swallows the press before any
		// control beneath it sees one.
		Trailing: []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Dp(ToolbarWidth), gtx.Constraints.Max.Y)}
		}},
	}
}

// The picker gets the whole toolbar row, not a box cut to the control, and
// the control stands at the popover's trailing alignment, so it lands on the
// toolbar's trailing gutter whatever the model is called. The window's
// available room is moved here by the gutter the row is offset by.
func (f *windowFrame) picker(menu layout.Widget) layout.Widget {
	if menu == nil {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		lead, trail := gtx.Dp(transcriptInsetDp), gtx.Dp(shell.PlatformToolbar.Trail)
		depth := min(gtx.Dp(shell.ToolbarDepth), gtx.Constraints.Max.Y)
		room := gtx.Constraints.Max.X - lead - trail
		if room <= 0 || depth <= 0 {
			return layout.Dimensions{}
		}
		defer op.Offset(image.Pt(lead, 0)).Push(gtx.Ops).Pop()
		mgtx := attachment.AvailableRoomAt(gtx, image.Pt(lead, 0))
		mgtx.Constraints = layout.Constraints{Max: image.Pt(room, depth)}
		return menu(mgtx)
	}
}

// A chat that has not earned a name yet shows a muted placeholder rather than
// the filename it is stored under: the toolbar says what is open, and
// "new.jsonl" is not that.
func chatTitle(gtx layout.Context, m Model, t themed) layout.Dimensions {
	text, verdict := chatTitleText(m.CurrentChat.Name)
	// The toolbar stands over the transcript, so its title is the
	// platform's label over that content. The sidebar's selected-row
	// foreground is white, and on the light content it paints nothing.
	colour := t.palette.TurnText
	if verdict == titleMuted {
		colour = t.palette.Note
	}
	semantic.LabelOp(text).Add(gtx.Ops)
	// The title takes its own width and no more, so the drag between it and the
	// picker is as long as the name is short. The cap makes a long name run out
	// of room before it runs into the chip.
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(titleMaxDp))
	if gtx.Constraints.Max.X <= 0 {
		return layout.Dimensions{}
	}
	gtx = typeset.WithFill(gtx, t.palette.Transcript)
	return typeset.Text(gtx, t.shaper, text, t.typ.Headline, colour, 1)
}

type titleVerdict int

const (
	titleNamed titleVerdict = iota
	titleMuted
)

// The untitled chats are the ones the application itself named: new.jsonl
// and its numbered siblings.
func chatTitleText(name string) (string, titleVerdict) {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" || base == "new" || strings.HasPrefix(base, "new-") {
		return "Untitled chat", titleMuted
	}
	return strings.ToUpper(base[:1]) + base[1:], titleNamed
}

func paneNewChat(gtx layout.Context, t themed, click *widget.Clickable, post func(layout.Context, mvu.Message)) layout.Dimensions {
	for click.Clicked(gtx) {
		post(gtx, NewChat{})
	}
	return shell.PaneMark(gtx, t.col, click, icons.Mark(icons.Plus), "New chat")
}
