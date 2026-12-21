package main

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/composite"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/textdraw"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/typeset"
	"github.com/vibrantgio/workbench/todos/internal/place"
)

// An item.Id of -1 adds a todo; any other Id edits the todo.
func UpsertDialog(typ Type, th rx.Observable[theme.Theme], p Palette, item Todo) layout.Widget {
	edit := widget.Editor{SingleLine: true, Submit: true, InputHint: key.HintText}
	edit.SetText(item.Text)
	edit.SetCaret(len(edit.Text()), len(edit.Text()))
	focusRequested := false

	navigateHome := func(gtx layout.Context) { mvu.MessageOp{Message: SetRoute{}}.Add(gtx.Ops) }
	escape := OnEscapeKey(navigateHome)

	submit := func(gtx layout.Context, entered string) {
		if item.Id == -1 {
			mvu.MessageOp{Message: AddTodo{Text: entered}}.Add(gtx.Ops)
		} else {
			mvu.MessageOp{Message: UpdateTodo{Id: item.Id, Text: entered}}.Add(gtx.Ops)
		}
		mvu.MessageOp{Message: SetRoute{}}.Add(gtx.Ops)
	}

	// Components buttons fill the width they are given and stand at the theme
	// density's control height, so each one is laid out inside a box the
	// footer's own width.
	sized := func(w unit.Dp, widget layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Max.X = gtx.Dp(w)
			return widget(gtx)
		}
	}

	// th is a static snapshot (rx.Of), so First() resolves synchronously.
	// Surface names the opaque fill these buttons stand on — the dialog's,
	// not the window's — so the seam and the press overlay they draw land
	// where they actually fall.
	// The platform fills one action in a sheet with the accent — the default
	// one — and draws the other as an ordinary push button.
	cancelBtn, _ := button.Button(th, button.Props{
		Title:    "Cancel",
		Emphasis: button.Tonal,
		Message:  SetRoute{},
		Surface:  p.Dialog,
	}).First()

	title := "Save"
	if item.Id == -1 {
		title = "Add"
	}
	var submitClicked bool
	submitWidget, _ := button.Button(th, button.Props{
		Title:   title,
		OnClick: func(_ layout.Context) { submitClicked = true },
		Surface: p.Dialog,
	}).First()
	submitBtn := func(gtx layout.Context) layout.Dimensions {
		dims := submitWidget(gtx)
		if submitClicked {
			submitClicked = false
			submit(gtx, edit.Text())
		}
		return dims
	}

	return func(gtx layout.Context) layout.Dimensions {
		if !focusRequested {
			gtx.Execute(key.FocusCmd{Tag: &edit})
			focusRequested = true
		}
		max := gtx.Constraints.Max

		escape(gtx)

		// The scrim is composited over what the page drew: the page is mixed
		// content, so there is no one fill to flatten the scrim onto.
		composite.Flatten(gtx, image.Rectangle{Max: max}, p.Cover)

		gtx.Constraints.Min = image.Point{}

		m := op.Record(gtx.Ops)
		paint.ColorOp{Color: p.Editing}.Add(gtx.Ops)
		textMaterial := m.Stop()

		m = op.Record(gtx.Ops)
		paint.ColorOp{Color: p.Selection}.Add(gtx.Ops)
		selectMaterial := m.Stop()

		return layout.UniformInset(Padding).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Dp(DialogWidth), gtx.Dp(DialogHeight))
			max := gtx.Constraints.Constrain(size)
			rect := place.Place(image.Rectangle{Max: gtx.Constraints.Max}, max, 0.5, 0.5)
			Pane(gtx, rect, gtx.Dp(BorderRadius), p.Dialog)
			defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
			gtx.Constraints.Max = rect.Size()
			return layout.UniformInset(Padding).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				max := gtx.Constraints.Max

				b := gtx.Dp(BorderWidth)
				pad := gtx.Dp(Padding) / 2
				t := textdraw.MeasureText(gtx, typ.Shaper, typ.Field, "W").Y
				r := gtx.Dp(BorderRadius)

				rect := image.Rect(0, 0, max.X, t+2*(pad+b))
				Pane(gtx, rect, r, p.FieldEdge)
				rect = rect.Inset(b)
				Pane(gtx, rect, r, p.Field)
				rect = rect.Inset(pad)

				for {
					ev, ok := edit.Update(gtx)
					if !ok {
						break
					}
					if se, ok := ev.(widget.SubmitEvent); ok {
						submit(gtx, se.Text)
					}
				}

				if edit.Text() == "" {
					fillText(typeset.WithFill(gtx, p.Field), typ.Shaper, typ.Field, rect, 0.0, 0.5, p.Placeholder, "What needs to be done?")
				}
				func(gtx layout.Context) {
					defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
					gtx.Constraints = layout.Exact(rect.Size())
					edit.Layout(gtx, typ.Shaper, typ.Field.Font, typ.Field.Size, textMaterial, selectMaterial)
				}(gtx)

				// The row is tall enough for the buttons it carries, with air
				// above and below them.
				rect = image.Rect(0, max.Y-gtx.Dp(48), max.X, max.Y)
				cs := op.Offset(rect.Min).Push(gtx.Ops)
				gtx.Constraints = layout.Exact(rect.Size())
				layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(sized(DialogButtonWidth, cancelBtn)),
					layout.Rigid(layout.Spacer{Width: DialogButtonGap}.Layout),
					layout.Rigid(sized(DialogButtonWidth, submitBtn)))
				cs.Pop()

				return layout.Dimensions{Size: max}
			})
		})
	}
}
