package main

import (
	"fmt"
	"image"
	stdcolor "image/color"
	"runtime"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/typeset"
)

// The cards share the row's width, so a full row reaches the trailing edge of
// the box it is in. The bounds keep a row of two from becoming two enormous
// panes, and a row on a narrow window from becoming unreadable slivers.
const (
	CellMinW unit.Dp = 108 // narrower than this and the hex no longer fits
	CellMaxW unit.Dp = 190 // wider than this a swatch stops reading as a swatch
	CellGap  unit.Dp = 12
	CellPad  unit.Dp = 6  // card edge to the swatch inside it
	SwatchH  unit.Dp = 34 // the colour itself
	CaptionH unit.Dp = 16 // the colour written out under it
	InnerR   unit.Dp = 8  // the swatch's corners, and the picture's mat

	// MEASURED off System Settings' Appearance pane,
	// `system-settings-grouped-box-{light,dark}.png`: round the chosen accent
	// colour swatch, x 381-404, the ring spans x 377-379 and the gap x 380 in
	// both schemes. The ring round the chosen appearance thumbnail is 3 px too,
	// so the width does not follow the size of the thing chosen.
	MarkRing   unit.Dp = 3
	MarkGutter unit.Dp = 1
)

// The hint states the ordering and what the number under each swatch is: a row
// that says only "most prominent first" reads as broken the moment a vivid
// tenth of the picture outranks a drab half of it.
const RowHint = "Vivid colours first, not the largest areas; the percentage is each colour's share of the picture."

// The caption uses the platform's word for the setting, because a reader who
// wants to change it changes it there.
func SystemCaption() string { return platformName() + " accent colour" }

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	}
	return "desktop"
}

// A row with no picture says how a picture gets here: the window is the drop
// target and has no edges of its own to say so.
func RowHintFor(m Model) string {
	if len(m.Candidates) == 0 {
		return "Drop a picture on this window and its colours come back here."
	}
	return RowHint
}

// The platform's colour leads because it is the default: the colour an
// application is drawn in having chosen none.
const systemSlot = 0

func SwatchRow(p Palette, ty Type, m Model, clicks []gesture.Click) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		room := gtx.Constraints.Max
		cells := rowCells(m)
		gap := gtx.Dp(CellGap)
		size := image.Pt(gtx.Dp(unit.Dp(cellWidth(room.X, gap, len(cells)))), room.Y)
		for i, cell := range cells {
			x := i * (size.X + gap)
			if x+size.X > room.X {
				break // a window too narrow for the whole row shows what fits
			}
			at(gtx, image.Pt(x, 0), func(gtx layout.Context) {
				Cell(gtx, p, ty, cell, &clicks[i], size)
			})
		}
		return layout.Dimensions{Size: room}
	}
}

type cell struct {
	col    stdcolor.NRGBA
	label  string
	chosen bool
	choose mvu.Message
}

func rowCells(m Model) []cell {
	out := make([]cell, 0, len(m.Candidates)+1)
	if m.Platform.A != 0 {
		out = append(out, cell{
			col:    m.Platform,
			label:  hexOf(m.Platform) + " · " + platformName(),
			chosen: m.Follows(),
			choose: FollowSystem{},
		})
	}
	for i, c := range m.Candidates {
		out = append(out, cell{
			col:    c.Color,
			label:  fmt.Sprintf("%s · %s", hexOf(c.Color), share(c.Share)),
			chosen: m.From == FromImage && i == m.Selected,
			choose: SelectCandidate{Index: i},
		})
	}
	return out
}

// n cards share width dp of row, gap dp apart.
func cellWidth(width, gap, n int) int {
	if n <= 0 {
		return 0
	}
	return min(int(CellMaxW), max(int(CellMinW), (width-(n-1)*gap)/n))
}

// Under the pointer a card takes the platform's hover overlay, because a swatch
// is a graphic operated by pointing at it.
func Cell(gtx layout.Context, p Palette, ty Type, c cell, click *gesture.Click, size image.Point) {
	card := image.Rectangle{Max: size}
	if click.Hovered() {
		fillRRect(gtx, card, gtx.Dp(InnerR), p.Hover)
		gtx = typeset.WithFill(gtx, p.Hover)
	}

	inner := card.Inset(gtx.Dp(CellPad))
	swatch := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+gtx.Dp(SwatchH))
	caption := image.Rect(inner.Min.X, inner.Max.Y-gtx.Dp(CaptionH), inner.Max.X, inner.Max.Y)

	if c.chosen {
		ring, gutter := gtx.Dp(MarkRing), gtx.Dp(MarkGutter)
		strokeRRect(gtx, swatch.Inset(-(ring + gutter)), gtx.Dp(InnerR)+ring+gutter, ring, p.ChosenRing)
	}

	// A picture's palest colour is a legal choice, and a near-white swatch on a
	// near-white card with no boundary looks like a card that failed to draw.
	fillRRect(gtx, swatch, gtx.Dp(InnerR), c.col)
	strokeRRect(gtx, swatch, gtx.Dp(InnerR), gtx.Dp(Hairline), p.Edge)
	fillText(gtx, ty.Shaper, ty.Caption, caption, 0.5, 0.5, p.CardText, c.label)

	// Registered after the paint, so the hover state read above is the one the
	// previous frame recorded.
	area := clip.UniformRRect(card, gtx.Dp(InnerR)).Push(gtx.Ops)
	click.Add(gtx.Ops)
	area.Pop()
	pointershape.Over(gtx.Ops, card, pointer.CursorPointer)
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			mvu.MessageOp{Message: c.choose}.Add(gtx.Ops)
		}
	}
}

// The floor shows a vivid sliver of an image as "under 1%" and not as "0%".
func share(f float64) string {
	pct := f * 100
	if pct < 1 {
		return "<1%"
	}
	return fmt.Sprintf("%.0f%%", pct)
}
