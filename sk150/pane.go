package main

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/textdraw"
	"github.com/vibrantgio/theme/typeset"
)

// The header's output cluster hands the bolt exact constraints at draw
// time, so this is only its default.
const boltDp unit.Dp = 26

// Roboto Mono's vertical metrics as fractions of the line box: where the
// digit glyphs' top (ascent minus cap height) and the baseline sit. The
// digits and unit letters are caps and numerals, so paint runs from capTop to
// the baseline exactly.
//
// Everything aligns with the digits' glyphs, not their line box: the box
// carries the font's leading, and trim placed at its edges stands visibly
// too far from the glyphs.
const (
	capTopFrac = 0.256
	baseFrac   = 0.795
)

func voltRow(t themed, r Reading) layout.Widget {
	badgeTxt := ""
	if r.On && !r.CC {
		badgeTxt = "CV"
	}
	return paneRow(t, t.palette.DisplayVolt, fmt.Sprintf("%05.2f", r.VOut), "V", badgeTxt, t.palette.DisplayVolt)
}

func presetBadge(t themed, active int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !isGroup(active) {
			return layout.Dimensions{}
		}
		typ := t.typ
		txt := fmt.Sprintf("M%d", active)
		sz := textdraw.MeasureText(gtx, typ.Shaper, typ.Unit, txt)
		r := image.Rect(0, 0, sz.X+2*gtx.Dp(8), sz.Y+2*gtx.Dp(2))
		badgeBoxStyled(gtx, t, typ.Unit, txt, t.palette.Accent, t.palette.FilledText, true, r)
		return layout.Dimensions{Size: r.Max}
	}
}

func readoutWidth(gtx layout.Context, t themed, r Reading) int {
	typ := t.typ
	digits := 0
	for _, s := range []string{fmt.Sprintf("%05.2f", r.VOut), fmt.Sprintf("%5.3f", r.IOut), fmt.Sprintf("%.3f", r.Power)} {
		digits = max(digits, textdraw.MeasureText(gtx, typ.Shaper, typ.Digits, s).X)
	}
	units := 0
	for _, u := range []string{"V", "A", "W"} {
		units = max(units, textdraw.MeasureText(gtx, typ.Shaper, typ.Unit, u).X)
	}
	return digits + gtx.Dp(8) + units
}

func ampRow(t themed, r Reading) layout.Widget {
	badgeTxt := ""
	if r.On && r.CC {
		badgeTxt = "CC"
	}
	return paneRow(t, t.palette.DisplayAmp, fmt.Sprintf("%5.3f", r.IOut), "A", badgeTxt, t.palette.DisplayAmp)
}

// Three decimals, like the device.
func wattRow(t themed, r Reading) layout.Widget {
	return paneRow(t, t.palette.DisplayWatt, fmt.Sprintf("%.3f", r.Power), "W", "", color.NRGBA{})
}

type setLimitLine struct {
	Caption string
	Volts   string
	Amps    string
}

// Shown while the live group has not been read: one dash per digit, so the
// lines hold the width the values will take.
const (
	dashVolts = "--.-- V"
	dashAmps  = "-.--- A"
)

func setLimitLines(m Model) [2]setLimitLine {
	if !m.HaveS {
		return [2]setLimitLine{{"Set", dashVolts, dashAmps}, {"Limit", dashVolts, dashAmps}}
	}
	return [2]setLimitLine{
		{"Set", fmt.Sprintf(FVSet.spec().Format, m.S.Value(FVSet)), fmt.Sprintf(FISet.spec().Format, m.S.Value(FISet))},
		{"Limit", fmt.Sprintf(FOVP.spec().Format, m.S.Value(FOVP)), fmt.Sprintf(FOCP.spec().Format, m.S.Value(FOCP))},
	}
}

// The geometry is DERIVED from the OWON SPE6103 photograph, the stored
// reference's sk150-display-2026-09-23.jpeg read upright:
//
//   - The boxes take equal halves of the width they are given. On the
//     photograph they are 929 px and 930 px wide inside a display 2250 px
//     across, so they fill it edge to edge.
//   - The gap is 8 dp, the pane's own gap between a digit column and its
//     unit letter, the smallest separation the pane already reads as a gap.
//   - The box edges are square on the photograph and the recessed value
//     area inside them is chamfered by about 5 px on a 929 px box. The two
//     shapes are drawn here as one, so the corner takes that chamfer: 2 dp.
//   - The titles are centred over their boxes, as the photograph centres
//     Set and Limit over theirs: a title centred over a box names the whole
//     box, which is what a two-value box needs.
//   - Each value is centred in its half of the box. On the photograph the
//     left box's volts centre 6 px from the centre of its half and its amps
//     15 px from the centre of theirs, on a 929 px box. Both boxes are the
//     same width, so the four values stand at the same two offsets inside
//     their boxes and line up between them.
//   - Nothing pads the lines away from the rims: the mono face's own
//     leading stands 5 px above the capitals at this size against the
//     photograph's 5.4 px scaled to it.
func setLimitBoxes(t themed, lines [2]setLimitLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p, typ := t.palette, t.typ
		rim := max(1, gtx.Dp(1))
		h := textdraw.MeasureText(gtx, typ.Shaper, typ.Set, "0").Y
		boxH := 2*h + 2*rim
		room := gtx.Constraints.Max.X
		gap := gtx.Dp(8)
		boxW := (room - gap) / 2
		padH := gtx.Dp(6)
		radius := gtx.Dp(2)

		for i, l := range lines {
			x := 0
			if i == 1 {
				x = room - boxW
			}
			box := image.Rect(x, 0, x+boxW, boxH)
			// The pane's black is cut back inside the box's shape, so the edge is
			// exactly rim wide on every side, which a stroke centred on a whole-pixel
			// path is not.
			paint.FillShape(gtx.Ops, p.DisplayRim, clip.UniformRRect(box, radius).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, p.DisplayPane,
				clip.UniformRRect(box.Inset(rim), max(0, radius-rim)).Op(gtx.Ops))

			in := image.Rect(box.Min.X+rim+padH, box.Min.Y+rim, box.Max.X-rim-padH, box.Max.Y-rim)
			lit := typeset.WithFill(gtx, p.DisplayPane)
			fillText(lit, typ.Shaper, typ.Set,
				image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+h), 0.5, 0.5, p.DisplayCaption, l.Caption)
			half := in.Dx() / 2
			fillText(lit, typ.Shaper, typ.Set,
				image.Rect(in.Min.X, in.Min.Y+h, in.Min.X+half, in.Min.Y+2*h), 0.5, 0.5, p.DisplayVolt, l.Volts)
			fillText(lit, typ.Shaper, typ.Set,
				image.Rect(in.Max.X-half, in.Min.Y+h, in.Max.X, in.Min.Y+2*h), 0.5, 0.5, p.DisplayAmp, l.Amps)
		}
		return layout.Dimensions{Size: image.Pt(room, boxH)}
	}
}

// The unlit margin on every side of the pane's segments.
const readoutPaneInset unit.Dp = 12

func readoutPane(t themed, rowGap unit.Dp, rows ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(rows))
		for i, w := range rows {
			if i > 0 {
				children = append(children, vgap(rowGap))
			}
			children = append(children, layout.Rigid(w))
		}
		// The fill is painted under the lines, so it is recorded first and
		// replayed after the pane's own size is known.
		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(readoutPaneInset).Layout(typeset.WithFill(gtx, t.palette.DisplayPane), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
		lines := macro.Stop()
		paint.FillShape(gtx.Ops, t.palette.DisplayPane,
			clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
		lines.Add(gtx.Ops)
		return dims
	}
}

// The row spans the width it is given (readoutWidth for the natural block).
func paneRow(t themed, foreground color.NRGBA, digits, unit, badgeTxt string, badgeFill color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		typ := t.typ
		h := textdraw.MeasureText(gtx, typ.Shaper, typ.Digits, "0").Y
		w := gtx.Constraints.Max.X
		rect := image.Rectangle{Max: image.Pt(w, h)}
		capTop := int(capTopFrac * float64(h))
		baseline := int(baseFrac * float64(h))

		unitSz := textdraw.MeasureText(gtx, typ.Shaper, typ.Unit, unit)
		unitX := w - unitSz.X
		unitTop := baseline - int(baseFrac*float64(unitSz.Y))
		fillText(gtx, typ.Shaper, typ.Unit,
			image.Rect(unitX, unitTop, w, unitTop+unitSz.Y), 0.5, 0.5, foreground, unit)

		digitsRight := unitX - gtx.Dp(8)
		fillText(gtx, typ.Shaper, typ.Digits,
			image.Rectangle{Max: image.Pt(digitsRight, h)}, 1.0, 0.5, foreground, digits)

		if badgeTxt != "" {
			sz := textdraw.MeasureText(gtx, typ.Shaper, typ.Stack, badgeTxt)
			padX := gtx.Dp(6)
			// The same height as the ON/OFF boxes.
			bw, bh := sz.X+2*padX, sz.Y+gtx.Dp(1)
			badgeBox(gtx, t, badgeTxt, badgeFill, t.palette.DisplayPane, true,
				image.Rect(unitX, capTop, unitX+bw, capTop+bh))
		}

		return layout.Dimensions{Size: rect.Max}
	}
}

// Empty while nothing is tripped.
func tripBadge(t themed, r Reading) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if r.Protect == 0 {
			return layout.Dimensions{}
		}
		typ := t.typ
		txt := "PROTECTION TRIPPED: " + ProtectName(r.Protect)
		sz := textdraw.MeasureText(gtx, typ.Shaper, typ.Stack, txt)
		rect := image.Rect(0, 0, sz.X+2*gtx.Dp(8), sz.Y+2*gtx.Dp(2))
		badgeBox(gtx, t, txt, t.palette.Danger, t.palette.FilledText, true, rect)
		return layout.Dimensions{Size: rect.Max}
	}
}

func outputCluster(t themed, r Reading) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p, typ := t.palette, t.typ
		onSz := textdraw.MeasureText(gtx, typ.Shaper, typ.Stack, "ON")
		offSz := textdraw.MeasureText(gtx, typ.Shaper, typ.Stack, "OFF")
		padX := gtx.Dp(6)
		boxW := max(onSz.X, offSz.X) + 2*padX
		boxH := offSz.Y + gtx.Dp(1)
		gap := gtx.Dp(2)
		totalH := 2*boxH + gap

		icon := t.ic.BoltOff
		if r.On {
			icon = t.ic.BoltOn
		}
		igtx := gtx
		igtx.Constraints = layout.Exact(image.Pt(totalH, totalH))
		icon(igtx)

		stackX := totalH - totalH*7/24 + gtx.Dp(2)
		badgeBox(gtx, t, "ON", p.DisplayAmp, p.DisplayPane, r.On,
			image.Rect(stackX, 0, stackX+boxW, boxH))
		badgeBox(gtx, t, "OFF", p.SecondaryLabel, p.FilledText, !r.On,
			image.Rect(stackX, boxH+gap, stackX+boxW, totalH))
		return layout.Dimensions{Size: image.Pt(stackX+boxW, totalH)}
	}
}

// A badge lit in one of the display's colours draws its title in the pane's
// black, as the device's own cut-out segments do; a badge on a platform
// fill draws its title in the platform's foreground.
func badgeBox(gtx layout.Context, t themed, txt string, fill, foreground color.NRGBA, active bool, r image.Rectangle) {
	badgeBoxStyled(gtx, t, t.typ.Stack, txt, fill, foreground, active, r)
}

func badgeBoxStyled(gtx layout.Context, t themed, style textdraw.TextStyle, txt string, fill, foreground color.NRGBA, active bool, r image.Rectangle) {
	if active {
		paint.FillShape(gtx.Ops, fill, clip.UniformRRect(r, gtx.Dp(4)).Op(gtx.Ops))
		fillText(typeset.WithFill(gtx, fill), t.typ.Shaper, style, r, 0.5, 0.5, foreground, txt)
		return
	}
	fillText(gtx, t.typ.Shaper, style, r, 0.5, 0.5, t.palette.Dim, txt)
}
