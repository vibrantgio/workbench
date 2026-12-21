package main

// The empty state is read off a render of the whole window, because the frame
// the group centres in is the arrangement's.

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/mvu"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

func unconnectedModel() Model {
	return Model{Screen: "monitor", Status: "no serial adapter found", EditPreset: noEdit}
}

// Two frames are drawn and the second kept, for the reason renderWindow does.
func renderUnconnected(t *testing.T, c tokens.PlatformColors) *image.RGBA {
	t.Helper()
	w := windowFrame(t, c, unconnectedModel())
	golden.Capture(t, windowSize, w)
	return golden.Capture(t, windowSize, w)
}

func monitorFrame(t *testing.T, img *image.RGBA, c tokens.PlatformColors) image.Rectangle {
	t.Helper()
	return monitorFrameIn(t, img, c, windowSize)
}

func monitorFrameIn(t *testing.T, img *image.RGBA, c tokens.PlatformColors, windowSize image.Point) image.Rectangle {
	t.Helper()
	fill := pageFill(c)
	trim := vgcolor.Flatten(c.Separator, fill)
	mid := windowSize.X / 2
	row := -1
	for y := 0; y < windowSize.Y; y++ {
		if sameColour(at(img, mid, y), trim) {
			row = y
			break
		}
	}
	if row < 0 {
		t.Fatal("no tab strip trim crosses the window's middle column")
	}
	left, right := -1, -1
	for x := 0; x < windowSize.X; x++ {
		if !sameColour(at(img, x, row), fill) {
			if left < 0 {
				left = x
			}
			right = x + 1
		}
	}
	return image.Rect(left, row+1, right, windowSize.Y-int(Padding))
}

func sameColour(a, b color.NRGBA) bool { return a.R == b.R && a.G == b.G && a.B == b.B }

// The runs are the line and the button, in that order, because the gap between
// the group's parts is bare rows.
func paintedRuns(img *image.RGBA, frame image.Rectangle, fill color.NRGBA) []image.Rectangle {
	var runs []image.Rectangle
	open := false
	for y := frame.Min.Y; y < frame.Max.Y; y++ {
		box := image.Rectangle{}
		for x := frame.Min.X; x < frame.Max.X; x++ {
			if sameColour(at(img, x, y), fill) {
				continue
			}
			px := image.Rect(x, y, x+1, y+1)
			if box.Empty() {
				box = px
			} else {
				box = box.Union(px)
			}
		}
		switch {
		case box.Empty():
			open = false
		case open:
			runs[len(runs)-1] = runs[len(runs)-1].Union(box)
		default:
			runs, open = append(runs, box), true
		}
	}
	return runs
}

// The block's top is the line's glyphs and not its line box, so the block read
// off the pixels stands a few pixels lower than the group that the pattern
// centres.
func TestMonitorEmptyStateCentresInTheTabsFrame(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderUnconnected(t, tc.c)
			frame := monitorFrame(t, img, tc.c)
			runs := paintedRuns(img, frame, pageFill(tc.c))
			if len(runs) != 2 {
				t.Fatalf("the tab's frame %v holds %d runs of painted rows %v, want the line and the button", frame, len(runs), runs)
			}
			block := runs[0].Union(runs[1])
			if got, want := block.Min.X+block.Max.X, frame.Min.X+frame.Max.X; abs(got-want) > 2 {
				t.Errorf("the group centres at %.1f across, want the tab frame's %.1f", float64(got)/2, float64(want)/2)
			}
			if got, want := block.Min.Y+block.Max.Y, frame.Min.Y+frame.Max.Y; abs(got-want) > 6 {
				t.Errorf("the group centres at %.1f down, want the tab frame's %.1f", float64(got)/2, float64(want)/2)
			}
			for i, r := range runs {
				if c := r.Min.X + r.Max.X; abs(c-(frame.Min.X+frame.Max.X)) > 2 {
					t.Errorf("part %d centres at %.1f across, want the frame's %.1f", i, float64(c)/2, float64(frame.Min.X+frame.Max.X)/2)
				}
			}
		})
	}
}

// A fully covered pixel is painted the flattened colour exactly.
func TestMonitorEmptyStateLineSpendsTertiaryLabel(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderUnconnected(t, tc.c)
			fill := pageFill(tc.c)
			frame := monitorFrame(t, img, tc.c)
			runs := paintedRuns(img, frame, fill)
			if len(runs) == 0 {
				t.Fatal("the tab's frame is bare, want the empty state's line")
			}
			var got color.NRGBA
			far := -1
			for y := runs[0].Min.Y; y < runs[0].Max.Y; y++ {
				for x := runs[0].Min.X; x < runs[0].Max.X; x++ {
					c := at(img, x, y)
					if d := abs(int(c.R)-int(fill.R)) + abs(int(c.G)-int(fill.G)) + abs(int(c.B)-int(fill.B)); d > far {
						far, got = d, c
					}
				}
			}
			want := vgcolor.Flatten(tc.c.TertiaryLabel, fill)
			if !sameColour(got, want) {
				t.Errorf("the line's glyphs plateau at #%02x%02x%02x, want TertiaryLabel over the tab's fill, #%02x%02x%02x",
					got.R, got.G, got.B, want.R, want.G, want.B)
			}
		})
	}
}

func TestMonitorEmptyStateDemoButtonPostsEnterDemo(t *testing.T) {
	c := tokens.PlatformLight
	img := renderUnconnected(t, c)
	runs := paintedRuns(img, monitorFrame(t, img, c), pageFill(c))
	if len(runs) != 2 {
		t.Fatalf("the tab's frame holds %d runs of painted rows, want the line and the button", len(runs))
	}
	button := runs[1]

	var posted []mvu.Message
	w := windowFramePosting(t, c, unconnectedModel(), func(_ layout.Context, msg mvu.Message) {
		posted = append(posted, msg)
	})
	var (
		ops op.Ops
		r   gioinput.Router
	)
	frame := func() {
		ops.Reset()
		w(layout.Context{
			Constraints: layout.Exact(windowSize),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         &ops,
			Source:      r.Source(),
		})
		r.Frame(&ops)
	}
	frame()
	frame()
	mid := f32.Pt(float32(button.Min.X+button.Max.X)/2, float32(button.Min.Y+button.Max.Y)/2)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: mid, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: mid, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
	)
	frame()
	frame()
	found := false
	for _, msg := range posted {
		if _, ok := msg.(EnterDemo); ok {
			found = true
		}
	}
	if !found {
		t.Errorf("a press on the demo button at %v posted %v, want a main.EnterDemo", mid, posted)
	}
}

func TestMonitorEmptyStateWaitsWithoutActions(t *testing.T) {
	for _, m := range []Model{
		{Screen: "monitor", Online: true, Status: "connected", EditPreset: noEdit},
		{Screen: "monitor", Demo: true, Status: "starting demo…", EditPreset: noEdit},
	} {
		p := monitorEmptyState(m, slotSet{})
		if p.Line != "Waiting for the first reading…" || p.Description != "" || len(p.Actions) != 0 {
			t.Errorf("online %v demo %v: the empty state is %q / %q with %d actions, want the waiting line alone",
				m.Online, m.Demo, p.Line, p.Description, len(p.Actions))
		}
	}
}

func TestMonitorEmptyStateHasNoDescription(t *testing.T) {
	m := unconnectedModel()
	p := monitorEmptyState(m, slotSet{})
	if p.Line != "No SK150 Connected" || p.Description != "" || len(p.Actions) != 1 {
		t.Errorf("with the status %q the empty state is %q / %q with %d actions, want the line, no description and the demo button",
			m.Status, p.Line, p.Description, len(p.Actions))
	}
}

func TestMonitorEmptyStateDemoButtonTooltip(t *testing.T) {
	if demoTooltip != "Shows demo readings until you quit" {
		t.Errorf("the demo button's tooltip text is %q, want %q", demoTooltip, "Shows demo readings until you quit")
	}
	c := tokens.PlatformLight
	fill := pageFill(c)
	img := renderUnconnected(t, c)
	runs := paintedRuns(img, monitorFrame(t, img, c), fill)
	if len(runs) != 2 {
		t.Fatalf("the tab's frame holds %d runs of painted rows, want the line and the button", len(runs))
	}
	button := runs[1]

	w := windowFrame(t, c, unconnectedModel())
	var (
		ops op.Ops
		r   gioinput.Router
	)
	start := time.Unix(1_700_000_000, 0)
	now := start
	ctx := func(ops *op.Ops) layout.Context {
		return layout.Context{
			Constraints: layout.Exact(windowSize),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         ops,
			Source:      r.Source(),
			Now:         now,
		}
	}
	frame := func() {
		ops.Reset()
		w(ctx(&ops))
		r.Frame(&ops)
	}
	below := image.Rect(button.Min.X, button.Max.Y+1, button.Max.X, button.Max.Y+40)
	painted := func() bool {
		shot := golden.Capture(t, windowSize, func(gtx layout.Context) layout.Dimensions {
			gtx.Source = r.Source()
			gtx.Now = now
			return w(gtx)
		})
		for y := below.Min.Y; y < below.Max.Y; y++ {
			for x := below.Min.X; x < below.Max.X; x++ {
				if !sameColour(at(shot, x, y), fill) {
					return true
				}
			}
		}
		return false
	}

	frame()
	frame()
	mid := f32.Pt(float32(button.Min.X+button.Max.X)/2, float32(button.Min.Y+button.Max.Y)/2)
	r.Queue(pointer.Event{Kind: pointer.Move, Position: mid, Source: pointer.Mouse})
	frame()
	frame()
	now = start.Add(tooltip.DefaultDelay - 10*time.Millisecond)
	frame()
	if painted() {
		t.Errorf("before the tooltip's delay the band under the demo button %v holds painted pixels, want it bare", below)
	}
	now = start.Add(tooltip.DefaultDelay + 10*time.Millisecond)
	frame()
	if !painted() {
		t.Errorf("after the tooltip's delay the band under the demo button %v is bare, want the tooltip's surface", below)
	}
}

// The tooltip is drawn whole inside the window, because the window's content
// area is set as the available room at the root and moved by every layer down
// to the empty state. The window cuts the edge and the shadow at its sides, so
// only the surface can paint past the window.
func TestMonitorEmptyStateDemoTooltipIsDrawnWholeInANarrowWindow(t *testing.T) {
	size := image.Pt(180, windowSize.Y)
	tip := demoTooltipDrawn(t, size)
	if !tip.past.Empty() {
		t.Errorf("the demo button's tooltip paints columns %d..%d in a window %d wide; its surface is cut off by the window's edges",
			tip.past.Min.X, tip.past.Max.X-1, size.X)
	}
	if tip.text.Min.X < 1 || tip.text.Max.X > size.X-1 {
		t.Errorf("the demo button's tooltip text spans columns %d..%d in a window %d wide; it is cut off by the window's edges",
			tip.text.Min.X, tip.text.Max.X-1, size.X)
	}
}

// The tooltip is drawn whole inside the window, because the cap moves the
// available room by the inset it pushes. The shadow under the surface runs into
// the button's rows, which the scan leaves out, so the text's rows are the
// measure of a whole tooltip.
func TestMonitorEmptyStateDemoTooltipIsDrawnWholeUnderTheStrip(t *testing.T) {
	tall := demoTooltipDrawn(t, image.Pt(180, windowSize.Y))

	defer func(f func() unit.Dp) { topInset = f }(topInset)
	topInset = func() unit.Dp { return 32 }
	size := image.Pt(180, 280)
	tip := demoTooltipDrawn(t, size)
	if tip.text.Dy() != tall.text.Dy() {
		t.Errorf("the demo button's tooltip text is %d rows high under the strip, want %d: it is cut off", tip.text.Dy(), tall.text.Dy())
	}
	if !tip.past.Empty() {
		t.Errorf("the demo button's tooltip paints rows %d..%d in a window %d high; its surface is cut off by the window's edges",
			tip.past.Min.Y, tip.past.Max.Y-1, size.Y)
	}
	if tip.drawn.Min.Y < 32 {
		t.Errorf("the demo button's tooltip spans rows %d..%d in a window %d high under a 32 dp strip; it is outside the content area",
			tip.drawn.Min.Y, tip.drawn.Max.Y-1, size.Y)
	}
	if tip.text.Max.Y > tip.button.Min.Y {
		t.Errorf("the demo button's tooltip text spans rows %d..%d and the button begins at row %d; it has no room under the button, so it is placed above",
			tip.text.Min.Y, tip.text.Max.Y-1, tip.button.Min.Y)
	}
}

// A tooltip surface placed past the window's edge paints into the band.
const tipBandMargin = 64

// The window and the tooltip never paint this colour.
var tipBandMarker = color.NRGBA{R: 0xff, G: 0x00, B: 0xff, A: 0xff}

// The rectangles are in window coordinates and leave out the button's rows.
type tooltipDrawn struct {
	button image.Rectangle
	drawn  image.Rectangle
	// The edge and the shadow darken a light pixel by less than a third, so they
	// never turn it dark.
	text image.Rectangle
	// The tooltip cuts its edge and its shadow to the window, so only its surface
	// paints in the band.
	past image.Rectangle
}

// The window is captured inside a marked band, so a surface that runs past the
// window's edge is read in the band.
func demoTooltipDrawn(t *testing.T, size image.Point) tooltipDrawn {
	t.Helper()
	c := tokens.PlatformLight
	fill := pageFill(c)
	w := windowFrame(t, c, unconnectedModel())
	golden.Capture(t, size, w)
	img := golden.Capture(t, size, w)
	// The line is set on more lines in a frame this narrow, so the button is
	// the last run of painted rows and the line is every run above it.
	runs := paintedRuns(img, monitorFrameIn(t, img, c, size), fill)
	if len(runs) < 2 {
		t.Fatalf("the tab's frame holds %d runs of painted rows, want the line and the button", len(runs))
	}
	tip := tooltipDrawn{button: runs[len(runs)-1]}
	button := tip.button

	var (
		ops op.Ops
		r   gioinput.Router
	)
	start := time.Unix(1_700_000_000, 0)
	now := start
	frame := func() {
		ops.Reset()
		w(layout.Context{
			Constraints: layout.Exact(size),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         &ops,
			Source:      r.Source(),
			Now:         now,
		})
		r.Frame(&ops)
	}
	outer := size.Add(image.Pt(2*tipBandMargin, 2*tipBandMargin))
	shot := func() *image.RGBA {
		return golden.Capture(t, outer, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, tipBandMarker, clip.Rect{Max: outer}.Op())
			st := op.Offset(image.Pt(tipBandMargin, tipBandMargin)).Push(gtx.Ops)
			wgtx := gtx
			wgtx.Constraints = layout.Exact(size)
			wgtx.Source = r.Source()
			wgtx.Now = now
			w(wgtx)
			st.Pop()
			return layout.Dimensions{Size: outer}
		})
	}

	frame()
	frame()
	mid := f32.Pt(float32(button.Min.X+button.Max.X)/2, float32(button.Min.Y+button.Max.Y)/2)
	r.Queue(pointer.Event{Kind: pointer.Move, Position: mid, Source: pointer.Mouse})
	frame()
	frame()
	now = start.Add(tooltip.DefaultDelay - 10*time.Millisecond)
	frame()
	waiting := shot()
	now = start.Add(tooltip.DefaultDelay + 10*time.Millisecond)
	frame()
	shown := shot()

	// The button's own rows are left out: its hover state still changes
	// between the two shots.
	grey := func(p color.RGBA) int { return (int(p.R) + int(p.G) + int(p.B)) / 3 }
	window := image.Rectangle{Max: size}
	for y := -tipBandMargin; y < size.Y+tipBandMargin; y++ {
		if y >= button.Min.Y && y < button.Max.Y {
			continue
		}
		for x := -tipBandMargin; x < size.X+tipBandMargin; x++ {
			before := waiting.RGBAAt(x+tipBandMargin, y+tipBandMargin)
			after := shown.RGBAAt(x+tipBandMargin, y+tipBandMargin)
			if before == after {
				continue
			}
			px := image.Rect(x, y, x+1, y+1)
			if !image.Pt(x, y).In(window) {
				tip.past = tip.past.Union(px)
				continue
			}
			tip.drawn = tip.drawn.Union(px)
			if grey(before) >= 0xc0 && grey(after) < 0x80 {
				tip.text = tip.text.Union(px)
			}
		}
	}
	if tip.drawn.Empty() {
		t.Fatal("the delay ran out and no tooltip was drawn by the demo button")
	}
	if tip.text.Empty() {
		t.Fatal("the delay ran out and the demo button's tooltip shows no text")
	}
	return tip
}
