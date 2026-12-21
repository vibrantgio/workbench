package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// The tall article fits and draws no bar, so at Always it is laid out a lane
// narrower, at the width the scrolled region's rows have.
func TestTheArticleColumnScrollsToTheArticlesEnd(t *testing.T) {
	tok := themeTokens{
		col:    tokens.PlatformLight,
		typ:    tokens.DefaultTypography,
		den:    tokens.Comfortable,
		shaper: tokens.DefaultTypography.Shaper(),
	}
	a := hardCodedArticles()[0]
	fill := tok.col.ControlBackground
	const width, tall, short = 320, 2000, 160

	render := func(bars desktop.ScrollBarSetting, w, h int, toEnd bool) *image.RGBA {
		scroll := list.NewState()
		size := image.Pt(w, h)
		frame := func(gtx layout.Context) layout.Dimensions {
			gtx.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
			gtx.Constraints = layout.Exact(size)
			paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
			return drawBody(typeset.WithFill(gtx, fill), tok, detailBar(tok, bars), scroll, a, tok.typ.Body)
		}
		img := golden.Capture(t, size, frame)
		if toEnd {
			scroll.ScrollToEnd(1)
			img = golden.Capture(t, size, frame)
		}
		return img
	}
	isFill := func(c color.RGBA) bool { return c.R == fill.R && c.G == fill.G && c.B == fill.B }
	lane := int(detailBar(tok, desktop.ScrollBarsAlways).Width())
	cmpW := width - lane

	for _, bars := range []desktop.ScrollBarSetting{desktop.ScrollBarsWhenScrolling, desktop.ScrollBarsAlways} {
		t.Run(bars.String(), func(t *testing.T) {
			fullW := width
			if bars == desktop.ScrollBarsAlways {
				fullW = cmpW
			}
			full := render(bars, fullW, tall, false)
			last := -1
			for y := range tall {
				for x := range cmpW {
					if !isFill(full.RGBAAt(x, y)) {
						last = y
					}
				}
			}
			if last < short {
				t.Fatalf("the article's last line is at y %d, want an article taller than the %d px region", last, short)
			}
			got := render(bars, width, short, true)
			at := -1
			for k := 1; k+short <= tall && at < 0; k++ {
				same := true
				for y := 0; y < short && same; y++ {
					for x := range cmpW {
						if !near(got.RGBAAt(x, y), full.RGBAAt(x, k+y)) {
							same = false
							break
						}
					}
				}
				if same {
					at = k
				}
			}
			if at < 0 {
				t.Fatal("the scrolled region shows no run of the article's rows, want its foot")
			}
			if at+short <= last {
				t.Errorf("the scrolled region ends at the article's row %d, want its last line at row %d drawn", at+short, last)
			}
			if bars != desktop.ScrollBarsAlways {
				return
			}
			barPixels := 0
			proseEnd := 0
			for y := range short {
				for x := range width {
					if isFill(got.RGBAAt(x, y)) {
						continue
					}
					if x >= cmpW {
						barPixels++
					} else {
						proseEnd = max(proseEnd, x+1)
					}
				}
			}
			if barPixels == 0 {
				t.Error("at Always no bar was drawn in the lane")
			}
			if proseEnd > cmpW-detailPadDp {
				t.Errorf("at Always the prose ends at x %d, want it to end before the %d px lane and the column's inset, at x %d at most",
					proseEnd, lane, cmpW-detailPadDp)
			}
		})
	}
}

// Glyph edges differ by a few levels when the same text is rasterized at
// different heights.
func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int { return abs(int(x) - int(y)) }
	return d(a.R, b.R) <= 8 && d(a.G, b.G) <= 8 && d(a.B, b.B) <= 8
}
