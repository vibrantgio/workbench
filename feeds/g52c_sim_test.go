package main

import (
	"fmt"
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

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// A single send fans out through CombineLatest chains and the pagination
// SwitchMap into several intermediate emissions, so pixel assertions run
// against the settled one.
func awaitStableWidget(t *testing.T, emissions <-chan layout.Widget, what string) layout.Widget {
	t.Helper()
	const silence = 150 * time.Millisecond
	var last layout.Widget
	deadline := time.Now().Add(2 * time.Second)
	for {
		select {
		case w := <-emissions:
			last = w
		case <-time.After(silence):
			if last != nil {
				return last
			}
			if time.Now().After(deadline) {
				t.Fatalf("no layout.Widget emission after %s", what)
				return nil
			}
		}
	}
}

// a and b must have equal bounds; it panics if they do not.
func regionDiff(a, b *image.RGBA, r image.Rectangle) int {
	if a.Bounds() != b.Bounds() {
		panic(fmt.Sprintf("regionDiff: images must have equal bounds, got %v and %v",
			a.Bounds(), b.Bounds()))
	}
	r = r.Intersect(a.Bounds())
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			off := (y-a.Bounds().Min.Y)*a.Stride + (x-a.Bounds().Min.X)*4
			if a.Pix[off] != b.Pix[off] ||
				a.Pix[off+1] != b.Pix[off+1] ||
				a.Pix[off+2] != b.Pix[off+2] ||
				a.Pix[off+3] != b.Pix[off+3] {
				n++
			}
		}
	}
	return n
}

// The content column starts at the rail pane's trailing rim with the list
// column's platform width beside it, and the toolbar occupies the top strip.
var rightPaneRegion = image.Rect(840, 100, shellFrameW-10, shellFrameH-20)

// The messages are applied to the model directly; mvu's own collector tests
// exercise the message loop.
func TestG52cDetailPopoverStatesHeadless(t *testing.T) {
	send, modelObs := rx.Subject[Model](0, 1, 256)
	layer := feedsShellLayer(rx.Of(theme.Default()), modelObs, nil, desktop.ScrollBarsWhenScrolling)

	emissions := make(chan layout.Widget, 64)
	sub := layer.Subscribe(rx.GoroutineContext(), func(w layout.Widget, _ error, done bool) {
		if !done && w != nil {
			select {
			case emissions <- w:
			default:
			}
		}
	})
	defer sub.Unsubscribe()

	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	size := image.Pt(shellFrameW, shellFrameH)
	snap := func(what string) *image.RGBA {
		w := awaitStableWidget(t, emissions, what)
		img := golden.Capture(t, size, scene(w, bg))
		return img
	}

	m := initialModel()
	send.Next(m)
	placeholder := snap("initial model")

	m, _ = Update(m, SelectArticle{Article: "go-blog-01"})
	send.Next(m)
	reader := snap("SelectArticle")
	if n := regionDiff(placeholder, reader, rightPaneRegion); n <= 0 {
		t.Errorf("detail pane unchanged after SelectArticle (diff=%d); pane did not populate", n)
	}

	m, _ = Update(m, SelectTab{Idx: tabRaw})
	send.Next(m)
	raw := snap("SelectTab(Raw)")
	if n := regionDiff(reader, raw, rightPaneRegion); n <= 0 {
		t.Errorf("detail pane unchanged after SelectTab(Raw) (diff=%d); tabs did not swap", n)
	}

	m, _ = Update(m, SelectTab{Idx: tabComments})
	send.Next(m)
	comments := snap("SelectTab(Comments)")
	if n := regionDiff(raw, comments, rightPaneRegion); n <= 0 {
		t.Errorf("detail pane unchanged after SelectTab(Comments) (diff=%d); tabs did not swap", n)
	}

	// CloseShare must restore the pre-open frame exactly, because every layer is a
	// pure function of model and theme.
	m, _ = Update(m, ToggleShare{})
	send.Next(m)
	shareOpen := snap("ToggleShare")
	if n := golden.PixelDiff(comments, shareOpen); n <= 0 {
		t.Errorf("frame unchanged after ToggleShare (diff=%d); popover did not open", n)
	}

	m, _ = Update(m, CloseShare{})
	send.Next(m)
	shareClosed := snap("CloseShare")
	if n := golden.PixelDiff(comments, shareClosed); n != 0 {
		t.Errorf("frame after CloseShare differs from pre-open frame by %d pixel(s); popover did not dismiss cleanly", n)
	}
}

// A stand-in table pane the size of the real one.
const (
	tipFrameW = 800
	tipFrameH = 400
)

// This is the same overlay composition articlesMain builds: overlayUnreadTooltip
// and tooltip.Tooltip.
func TestUnreadTooltipHoverHeadless(t *testing.T) {
	// The props are the window's own; only the shaper is the test's.
	if got := unreadTipProps(nil).Text; got != "Unread" {
		t.Errorf("Unread tooltip text = %q, want %q", got, "Unread")
	}
	unreadTip := func() tooltip.Props {
		p := unreadTipProps(tooltip.NewArbiter())
		p.Shaper = tokens.DefaultTypography.DeterministicShaper()
		return p
	}
	tipObs := tooltip.Tooltip(rx.Of(theme.Default()), unreadTip())
	tip, err := golden.Resolve(tipObs)
	if err != nil || tip == nil {
		t.Fatalf("tooltip layout.Widget: %v", err)
	}

	stubTable := func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, tokens.PlatformLight.ControlBackground, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	overlay := overlayUnreadTooltip(stubTable, tip)

	size := image.Pt(tipFrameW, tipFrameH)
	r := new(gioinput.Router)
	t0 := time.Unix(100, 0)
	frame := func(now time.Time) {
		ops := new(op.Ops)
		gtx := layout.Context{
			Constraints: layout.Exact(size),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         ops,
			Now:         now,
			Source:      r.Source(),
		}
		overlay(gtx)
		r.Frame(ops)
	}

	// Frame 1 registers the hover area; frame 2 records hover entry at t0, and
	// frame 3, past the delay, flips the tooltip shown.
	frame(t0)
	r.Queue(pointer.Event{
		Kind:     pointer.Move,
		Position: f32.Pt(tipFrameW-unreadColWDp/2, tableHeaderHDp/2),
		Source:   pointer.Mouse,
	})
	frame(t0)
	tShown := t0.Add(tooltip.DefaultDelay + time.Millisecond)
	frame(tShown)

	renderAt := func(now time.Time, src gioinput.Source, w layout.Widget) *image.RGBA {
		img := captureAt(t, size, w, now, src)
		return img
	}
	hovered := renderAt(tShown.Add(time.Millisecond), r.Source(), overlay)

	freshTip, err := golden.Resolve(tooltip.Tooltip(rx.Of(theme.Default()), unreadTip()))
	if err != nil || freshTip == nil {
		t.Fatalf("baseline tooltip layout.Widget: %v", err)
	}
	baseline := renderAt(t0, gioinput.Source{}, overlayUnreadTooltip(stubTable, freshTip))

	surfaceRegion := image.Rect(tipFrameW-3*unreadColWDp, tableHeaderHDp, tipFrameW, tableHeaderHDp+80)
	if n := regionDiff(baseline, hovered, surfaceRegion); n <= 0 {
		t.Errorf("no pixels changed below the • header after hover + delay (diff=%d); tooltip did not show", n)
	}
}

// Unlike golden.Capture, this threads Now and an input Source into the layout
// context, which the live tooltip path needs.
func captureAt(t *testing.T, size image.Point, draw layout.Widget, now time.Time, src gioinput.Source) *image.RGBA {
	t.Helper()
	return captureCtx(t, size, func(gtx layout.Context) layout.Dimensions {
		gtx.Now = now
		gtx.Source = src
		paint.FillShape(gtx.Ops, color.NRGBA{R: 240, G: 240, B: 240, A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return draw(gtx)
	})
}

func captureCtx(t *testing.T, size image.Point, draw layout.Widget) *image.RGBA {
	t.Helper()
	return golden.Capture(t, size, draw)
}
