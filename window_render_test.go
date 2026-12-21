package main

// The assertions read a frame drawn without the animated field: the field is
// driven by the clock, and with it gone every pixel that is not the window's
// own plane is paint the page put there. The dumped frames carry the field,
// since a composition shown to a reviewer without its most prominent layer is
// not the window.

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

var windowDump = flag.String("window.dump", "", "directory to write whole-window renders into")

// A test binary has no live window to measure. The number is the stored
// reference's plain title bar band, 32 px.
const titleBandDp = 32

// band 0 draws the window as every platform but macOS shows it, with the page
// at the window's own top edge.
func windowFrame(tok themed, model Model, band unit.Dp) layout.Widget {
	return golden.OnWindow(tok.color, golden.Stack(backdrop.Widget(windowPlane(tok.color)), cappedPage(tok, model, band)))
}

func cappedPage(tok themed, model Model, band unit.Dp) layout.Widget {
	return desktop.CapTop(func() unit.Dp { return band }, pageContent(tok, model))
}

func renderWindow(t *testing.T, colors tokens.PlatformColors, band unit.Dp) *image.RGBA {
	t.Helper()
	return golden.Capture(t, windowFrameSize, windowFrame(roundedThemed(colors), Model{}, band))
}

// The goldens pin radius to zero so a pixel-exact diff survives GPU-dependent
// corner anti-aliasing; these frames store nothing and are drawn to be looked
// at, so they keep the real corners.
func roundedThemed(colors tokens.PlatformColors) themed {
	tok := staticThemed(colors)
	tok.components.Radius = rx.Of(tokens.Radius)
	tok.radius = tokens.Radius
	return tok
}

// The assertions do not read this frame: the field's vertices are displaced
// from a clock. An app.Window that is never run absorbs the invalidations the
// field uses to drive its frames. The palette is applied here rather than left
// to the animation tick, or the capture would photograph the pre-theme
// placeholder.
func livingWindowFrame(tok themed, model Model, band unit.Dp) layout.Widget {
	field := NewField(new(app.Window), winW, winH)
	field.SetColors(tok.color)
	field.applyPending()
	return golden.OnWindow(tok.color, golden.Stack(backdrop.Widget(windowPlane(tok.color)), field.Widget(), cappedPage(tok, model, band)))
}

var windowSchemes = []struct {
	name   string
	colors tokens.PlatformColors
}{
	{"light", tokens.PlatformLight},
	{"dark", tokens.PlatformDark},
}

// Opaque, because every alpha-carrying platform name this window draws is
// flattened onto what it lands on before it is painted.
func pixelAt(img *image.RGBA, p image.Point) color.NRGBA {
	r, g, b, _ := img.At(p.X, p.Y).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff}
}

// (-1, -1) for a row that is all that fill.
func drawnSpan(img *image.RGBA, y int, fill color.NRGBA) (int, int) {
	first, last := -1, -1
	size := img.Bounds().Size()
	for x := 0; x < size.X; x++ {
		if pixelAt(img, image.Pt(x, y)) != fill {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	return first, last
}

// Gio blends in linear space, so a flat fill does not always survive the round
// trip to 8-bit sRGB exactly: in the dark scheme a fill comes back speckled a
// value or two off its own colour.
const fillTolerance = 4

type namedFill struct {
	name  string
	value color.NRGBA
}

// The two fills are further apart than fillTolerance in both schemes, so a
// sampled pixel answers to at most one.
func pageFills(c tokens.PlatformColors) []namedFill {
	return []namedFill{
		{"the window's own plane", windowPlane(c)},
		{"the platform's box", c.CardFill},
	}
}

// The bool is false for foreground drawn over a fill. Ties go to the earlier
// row.
func nearestFill(c color.NRGBA, table []namedFill) (namedFill, bool) {
	best, dist := namedFill{}, fillTolerance+1
	for _, f := range table {
		if d := channelGap(c, f.value); d < dist {
			best, dist = f, d
		}
	}
	return best, dist <= fillTolerance
}

// fillTolerance is stated in this distance.
func channelGap(a, b color.NRGBA) int {
	d := channelDiff(a.R, b.R)
	if g := channelDiff(a.G, b.G); g > d {
		d = g
	}
	if bl := channelDiff(a.B, b.B); bl > d {
		d = bl
	}
	return d
}

func channelDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// The cells are measured off the frame instead of recomputed from the layout's
// arithmetic. The hero's lines are the only other paint on the page and match
// no row of cells. Each stretch is shortened top and bottom by the same corner
// radius, so its midpoint is the cells' midpoint.
func cellRects(t *testing.T, img *image.RGBA, fill color.NRGBA) []image.Rectangle {
	t.Helper()
	size := img.Bounds().Size()
	var rects []image.Rectangle
	for y := 0; y < size.Y; y++ {
		first, last := drawnSpan(img, y, fill)
		n := cellsAcross(last - first + 1)
		if n == 0 {
			continue
		}
		top := y
		for y+1 < size.Y {
			f, l := drawnSpan(img, y+1, fill)
			if f != first || cellsAcross(l-f+1) != n {
				break
			}
			y++
		}
		if y-top+1 < int(CellH)/2 {
			continue
		}
		mid := (top + y) / 2
		for c := 0; c < n && len(rects) < len(Apps); c++ {
			x := first + c*(int(CellW)+int(RowGap))
			rects = append(rects, image.Rect(x, mid-int(CellH)/2, x+int(CellW), mid+int(CellH)/2))
		}
	}
	return rects
}

// Zero when the span is no row of cells. A group's hairline lies wholly inside
// the bounds it draws, so a row of n cells paints exactly the n cells' own
// width; the couple of pixels of slack absorb the corner radius's
// antialiasing.
func cellsAcross(width int) int {
	for n := 1; n <= perRow; n++ {
		w := n*int(CellW) + (n-1)*int(RowGap)
		if width >= w-1 && width <= w+2 {
			return n
		}
	}
	return 0
}

// When no row is drawn, it reports how many rows were scanned.
func topmostDrawn(img *image.RGBA, fill color.NRGBA) int {
	size := img.Bounds().Size()
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if pixelAt(img, image.Pt(x, y)) != fill {
				return y
			}
		}
	}
	return size.Y
}

// Without -window.dump it is still a smoke test of the whole stack: a panic
// anywhere in the background fill, the strip, the hero or the app grid fails
// it.
func TestWholeWindowRender(t *testing.T) {
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.colors, titleBandDp)
			if img.Bounds().Size() != windowFrameSize {
				t.Fatalf("frame size = %v, want %v", img.Bounds().Size(), windowFrameSize)
			}
			if *windowDump == "" {
				return
			}
			img = golden.Capture(t, windowFrameSize, livingWindowFrame(roundedThemed(tc.colors), Model{}, titleBandDp))
			if err := os.MkdirAll(*windowDump, 0o755); err != nil {
				t.Fatalf("dump dir: %v", err)
			}
			path := filepath.Join(*windowDump, "workbench-"+tc.name+".png")
			f, err := os.Create(path)
			if err != nil {
				t.Fatalf("create %s: %v", path, err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatalf("encode %s: %v", path, err)
			}
			t.Logf("wrote %s", path)
		})
	}
}

func TestTheBackdropReachesTheWindowsTopEdge(t *testing.T) {
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.colors, titleBandDp)
			plane := windowPlane(tc.colors)
			for _, x := range []int{0, windowFrameSize.X / 2, windowFrameSize.X - 1} {
				for _, y := range []int{0, titleBandDp / 2, titleBandDp - 1} {
					if got := pixelAt(img, image.Pt(x, y)); got != plane {
						t.Errorf("strip pixel at (%d,%d) = %v, want the window's own plane %v", x, y, got, plane)
					}
				}
			}
		})
	}
}

// Read off the frame rather than off the inset, so that a page which grew a
// layer of its own outside the cap would fail here.
func TestThePageStartsBelowTheStrip(t *testing.T) {
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.colors, titleBandDp)
			if top := topmostDrawn(img, windowPlane(tc.colors)); top < titleBandDp {
				t.Errorf("the page paints row %d, inside the %d dp title-bar strip; only the window's own plane belongs there", top, titleBandDp)
			}
		})
	}
}

// The platform's three control buttons float over the top-leading corner of
// whatever this window drew there. The margin is generous on purpose: the page
// is centred, so its distance to the buttons is not a tuned number, and a
// regression that ate the inset would close it entirely.
func TestThePageClearsTheWindowButtons(t *testing.T) {
	run := desktop.ButtonRunIn(titleBandDp)
	bottom := int(run.Leading + run.Diameter)
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.colors, titleBandDp)
			plane := windowPlane(tc.colors)
			for y := 0; y <= bottom; y++ {
				for x := 0; x <= int(run.Trailing); x++ {
					if got := pixelAt(img, image.Pt(x, y)); got != plane {
						t.Fatalf("page paint %v at (%d,%d), inside the window buttons' run (leading %v, trailing %v, centre %v)",
							got, x, y, run.Leading, run.Trailing, run.Center)
					}
				}
			}
			if top := topmostDrawn(img, plane); top <= bottom {
				t.Errorf("the page's topmost paint is row %d and the buttons end at row %d; the page has no clearance under them", top, bottom)
			}
		})
	}
}

// Checked in both schemes, because neither is the reference one. The static
// frame stands the plane in for the window's painted backdrop, and over that
// backdrop the tile's material is the plane byte for byte. Over the live
// animated field the tile's material reads lighter in light and darker in
// dark; nothing below reads the live window.
func TestTheAppGroupsTakeThePagesOwnFill(t *testing.T) {
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.colors, titleBandDp)
			plane := windowPlane(tc.colors)
			table := pageFills(tc.colors)
			cells := cellRects(t, img, plane)
			if len(cells) != len(Apps) {
				t.Fatalf("measured %d cells in the frame, want one per app in the roster (%d)", len(cells), len(Apps))
			}
			for i, r := range cells {
				at := image.Pt(r.Min.X+int(tokens.Spacing.S4)/2, (r.Min.Y+r.Max.Y)/2)
				if got := pixelAt(img, at); got != plane {
					t.Errorf("group %d fills %v at %v; a group takes the fill of the surface it is in, which is the window's own plane %v",
						i, got, at, plane)
				}

				// One pixel is a spot check; the fill is the claim. Count the
				// whole cell, so a box raised inside the hairline would fail
				// here even though the sample above passed.
				covered := map[string]int{}
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						if fill, ok := nearestFill(pixelAt(img, image.Pt(x, y)), table); ok {
							covered[fill.name]++
						}
					}
				}
				// Walked in the table's order rather than the map's, so a tie
				// is decided by the table and not by which key came up first.
				widest, n := namedFill{}, -1
				for _, f := range table {
					if covered[f.name] > n {
						widest, n = f, covered[f.name]
					}
				}
				if area := r.Dx() * r.Dy(); widest.name != table[0].name || n*2 < area {
					t.Errorf("group %d is covered by %s over %d%% of itself; a group raises nothing, so it is the window's own plane throughout",
						i, widest.name, n*100/area)
				}

				// The hairline is read at the leading edge at mid height, where the corner
				// radius is behind and the edge is one straight column.
				edge := image.Pt(r.Min.X, (r.Min.Y+r.Max.Y)/2)
				if got, want := pixelAt(img, edge), vgcolor.Flatten(tc.colors.Separator, plane); got != want {
					t.Errorf("group %d draws %v at its leading edge %v, not the separator %v the two regions sharing the plane are parted by",
						i, got, edge, want)
				}

				// What stands beside the cell has to be that same plane, or
				// "takes the page's own fill" is a claim about nothing. Read it
				// back off the frame rather than trusting the layer's own token.
				beside := image.Pt(r.Max.X+int(RowGap)/2, (r.Min.Y+r.Max.Y)/2)
				if fill, ok := nearestFill(pixelAt(img, beside), table); !ok || fill.name != table[0].name {
					t.Errorf("the page beside group %d reads %v at %v, not the window's own plane %v",
						i, pixelAt(img, beside), beside, plane)
				}
			}
		})
	}
}

// Without this test the tests above would all still pass if the cap stopped
// insetting anything, since a centred page clears a 32 dp strip on its own.
func TestTheStripMovesThePage(t *testing.T) {
	capped := renderWindow(t, tokens.PlatformLight, titleBandDp)
	bare := renderWindow(t, tokens.PlatformLight, 0)
	if n := golden.PixelDiff(capped, bare); n == 0 {
		t.Error("the window renders identically with and without a title-bar strip; the page is not being inset")
	}
}
