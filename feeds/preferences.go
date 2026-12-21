package main

import (
	"image"
	"strconv"
	"sync/atomic"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/dialog"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/typeset"
)

// The row is taller than the control it holds, so a ghost control, which draws
// no fill at rest, has clear air above and below it rather than sitting
// against the next row.
const (
	prefsRowHDp     = 44
	prefsRowGapDp   = 12
	prefsBtnGapDp   = 8
	prefsSizeBtnW   = 56
	prefsToggleBtnW = 72
)

func preferencesPane(
	th rx.Observable[theme.Theme],
	prefsOpenObs rx.Observable[bool],
	rowsPerPageObs rx.Observable[int],
	unreadOnlyObs rx.Observable[bool],
	dialogArb *dialog.Arbiter,
) rx.Observable[layout.Widget] {
	loadTok := mirrorTokens(th)

	// The buttons are re-built whenever a preference changes, but their focus
	// tags and press state must not be, or Tab order and hover would reset on
	// every click.
	sizeClicks := make([]widget.Clickable, len(rowsPerPageChoices))
	var unreadClick widget.Clickable

	buttonsObs := rx.SwitchMap(
		rx.CombineLatest2(rowsPerPageObs, unreadOnlyObs),
		func(t rx.Tuple2[int, bool]) rx.Observable[[]layout.Widget] {
			rows, unread := t.First, t.Second
			emphasis := func(on bool) button.Emphasis {
				if on {
					return button.Tonal
				}
				return button.Ghost
			}
			// Surface is left unsaid on every button here: what a ghost stands
			// on in a dialog's body is WindowBackground, the fill that
			// button.Props falls back to.
			built := make([]rx.Observable[layout.Widget], 0, len(rowsPerPageChoices)+1)
			for i, n := range rowsPerPageChoices {
				n := n
				built = append(built, button.Button(th, button.Props{
					Title:     strconv.Itoa(n),
					Emphasis:  emphasis(n == rows),
					Clickable: &sizeClicks[i],
					OnClick: func(gtx layout.Context) {
						mvu.MessageOp{Message: SetRowsPerPage{Rows: n}}.Add(gtx.Ops)
					},
				}))
			}
			title := "Off"
			if unread {
				title = "On"
			}
			built = append(built, button.Button(th, button.Props{
				Title:     title,
				Emphasis:  emphasis(unread),
				Clickable: &unreadClick,
				OnClick: func(gtx layout.Context) {
					mvu.MessageOp{Message: ToggleUnreadOnly{}}.Add(gtx.Ops)
				},
			}))
			return rx.CombineLatest(built...)
		},
	)

	// dialog.Props.Body is a static slot, and the buttons are observables.
	var buttonCell atomic.Value
	body := func(gtx layout.Context) layout.Dimensions {
		tok := loadTok()
		btns, _ := buttonCell.Load().([]layout.Widget)
		w := gtx.Constraints.Max.X
		rowH := gtx.Dp(unit.Dp(prefsRowHDp))
		gap := gtx.Dp(unit.Dp(prefsRowGapDp))

		y := prefsRow(gtx, tok, 0, w, rowH, "Rows per page",
			take(btns, 0, len(rowsPerPageChoices)), gtx.Dp(unit.Dp(prefsSizeBtnW)))
		y += gap
		y = prefsRow(gtx, tok, y, w, rowH, "Unread only",
			take(btns, len(rowsPerPageChoices), len(rowsPerPageChoices)+1), gtx.Dp(unit.Dp(prefsToggleBtnW)))
		return layout.Dimensions{Size: image.Pt(w, y)}
	}

	dialogObs := dialog.Dialog(th, dialog.Props{
		Open:  prefsOpenObs,
		Title: "Preferences",
		Body:  body,
		// The Preferences dialog and the Add-feed dialog share this stack, so
		// whichever is opened last is the one that takes input.
		Arbiter: dialogArb,
		OnClose: func(gtx layout.Context) {
			mvu.MessageOp{Message: ClosePreferences{}}.Add(gtx.Ops)
		},
		DynamicFocusTags: func() []event.Tag {
			tags := make([]event.Tag, 0, len(sizeClicks)+1)
			for i := range sizeClicks {
				tags = append(tags, &sizeClicks[i])
			}
			return append(tags, &unreadClick)
		},
	})

	return rx.Map(rx.CombineLatest2(dialogObs, buttonsObs),
		func(n rx.Tuple2[layout.Widget, []layout.Widget]) layout.Widget {
			buttonCell.Store(n.Second)
			return n.First
		},
	)
}

// y is the row's vertical offset; the result is the offset just past the row.
func prefsRow(
	gtx layout.Context,
	tok themeTokens,
	y, w, rowH int,
	caption string,
	btns []layout.Widget,
	btnW int,
) int {
	labelGtx := gtx
	labelGtx.Constraints.Min = image.Point{}
	labelGtx.Constraints.Max = image.Pt(w, rowH)
	rec := op.Record(gtx.Ops)
	dims := typeset.Text(labelGtx, tok.shaper, caption, tok.typ.SystemFont,
		vgcolor.Flatten(tok.col.Label, tok.col.WindowBackground), 1)
	call := rec.Stop()
	off := op.Offset(image.Pt(0, y+(rowH-dims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()

	btnGap := gtx.Dp(unit.Dp(prefsBtnGapDp))
	x := w - (len(btns)*btnW + (len(btns)-1)*btnGap)
	for _, b := range btns {
		if b != nil {
			st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			bg := gtx
			bg.Constraints = layout.Exact(image.Pt(btnW, rowH))
			b(bg)
			st.Pop()
		}
		x += btnW + btnGap
	}
	return y + rowH
}

// ws can be shorter than hi on the first frame: the button cell is empty
// before the button streams have emitted.
func take(ws []layout.Widget, lo, hi int) []layout.Widget {
	if lo >= len(ws) {
		return make([]layout.Widget, hi-lo)
	}
	if hi > len(ws) {
		hi = len(ws)
	}
	return ws[lo:hi]
}
