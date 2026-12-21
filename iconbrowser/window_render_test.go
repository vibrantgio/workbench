package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

var windowDump = flag.String("window.dump", "", "directory to write whole-window renders into")

// golden.Capture renders at one pixel per dp, so every dp figure below is also
// a pixel figure.
var windowSize = image.Pt(int(winW), int(winH))

// desktop.TopInset reports 0 without a live macOS window behind it. The number
// is the stored reference's plain title bar band, 32 px.
const titleBandDp unit.Dp = 32

// The frames carry the theme's real radius scale, so the stored window goldens
// hold the search field's anti-aliased corners as the window draws them, and
// every assertion below counts pixels with room to spare for a few
// anti-aliased ones.

// Every stream is rx.Of, so the components built from it resolve
// synchronously through First().
func staticTheme(c tokens.PlatformColors, typo tokens.Typography) theme.Theme {
	return theme.Theme{
		Platform:   rx.Of(c),
		Typography: rx.Of(typo),
		Density:    rx.Of(tokens.Comfortable),
		Motion:     rx.Of(tokens.Motion),
		Spacing:    rx.Of(tokens.Spacing),
		Radius:     rx.Of(tokens.Radius),
	}
}

// Not through TypeFrom, which would take the theme's own cached shaper:
// whatever typeface the host happens to own. A render made outside the window
// has to name the one it shapes with.
func staticTypo(typo tokens.Typography) Type {
	return Type{
		Shaper:  typo.DeterministicShaper(),
		Caption: textStyle(typo.Caption1),
		Section: textStyle(typo.Title3),
	}
}

// The prebuilt icons are cached across frames, so that four renders of a
// 961-symbol catalogue cost one pass over it.
func staticThemed(t *testing.T, c tokens.PlatformColors) themed {
	t.Helper()
	p := PaletteFrom(c)
	if cached, ok := prebuilt[p.Text]; ok {
		return staticSnapshot(c, p, cached)
	}
	widgets := symbols(p)
	prebuilt[p.Text] = widgets
	return staticSnapshot(c, p, widgets)
}

func staticSnapshot(c tokens.PlatformColors, p Palette, icons []layout.Widget) themed {
	typo := tokens.DefaultTypography
	return themed{palette: p, typ: staticTypo(typo), icons: icons,
		platform: c, typography: typo}
}

// Keyed by text colour, which is the only thing about a scheme the icons
// depend on.
var prebuilt = map[color.NRGBA][]layout.Widget{}

// The field's text is set to the query, as the running window's field holds
// the text the user typed. A render that set the query on the model alone
// would draw the filtered grid under an empty field with its placeholder, a
// frame the window never shows.
func staticSearch(t *testing.T, c tokens.PlatformColors, query string) layout.Widget {
	t.Helper()
	w, _ := staticSearchEditor(t, c, query)
	return w
}

func staticSearchEditor(t *testing.T, c tokens.PlatformColors, query string) (layout.Widget, *widget.Editor) {
	t.Helper()
	typo := tokens.DefaultTypography
	var editor *widget.Editor
	w, err := searchField(rx.Of(staticTheme(c, typo)), input.SearchFieldProps{
		Seed: query,
		FocusTag: func(tag event.Tag) {
			editor, _ = tag.(*widget.Editor)
		},
		Shaper: typo.DeterministicShaper(),
	}, func(layout.Context, SetQuery) {}).First()
	if err != nil {
		t.Fatalf("search field: %v", err)
	}
	if editor == nil {
		t.Fatal("search field: FocusTag was not given the field's editor")
	}
	return w, editor
}

// band 0 draws the window as every platform but macOS shows it, with the page
// at the window's own top edge.
func windowFrame(t *testing.T, c tokens.PlatformColors, model Model, band unit.Dp) layout.Widget {
	t.Helper()
	tok := staticThemed(t, c)
	paintBackdrop := backdrop.Widget(tok.palette.Backdrop)
	page := desktop.CapTop(
		func() unit.Dp { return band },
		Page(tok, staticSearch(t, c, model.Query), model, list.NewState()),
	)
	return func(gtx layout.Context) layout.Dimensions {
		paintBackdrop(gtx)
		return page(gtx)
	}
}

func renderWindow(t *testing.T, c tokens.PlatformColors, query string, band unit.Dp) *image.RGBA {
	t.Helper()
	return golden.Capture(t, windowSize, windowFrame(t, c, Model{Query: query}, band))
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

// Opaque, which is what every token in the set is.
func pixelAt(img *image.RGBA, p image.Point) color.NRGBA {
	r, g, b, _ := img.At(p.X, p.Y).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff}
}

func countFill(img *image.RGBA, r image.Rectangle, want color.NRGBA) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if pixelAt(img, image.Pt(x, y)) == want {
				n++
			}
		}
	}
	return n
}

var windowSchemes = []struct {
	name string
	c    tokens.PlatformColors
}{
	{"light", tokens.PlatformLight},
	{"dark", tokens.PlatformDark},
}

// "folder" matches two marks and five icons of the grid; "chevron-" matches
// only marks, so the Material section is removed; "zzzz" matches nothing, so
// both sections are removed.
var windowQueries = []struct {
	name  string
	query string
}{
	{"all", ""},
	{"filtered", "folder"},
	{"marksonly", marksOnlyQuery},
	{"nomatch", noMatchQuery},
}

// Without -window.dump it is still a smoke test of the whole view: a panic in
// the backdrop, the search field, either grid or the no-match notice fails
// it.
func TestWholeWindowRender(t *testing.T) {
	for _, tc := range windowSchemes {
		for _, q := range windowQueries {
			t.Run(tc.name+"-"+q.name, func(t *testing.T) {
				img := renderWindow(t, tc.c, q.query, titleBandDp)
				if img.Bounds().Size() != windowSize {
					t.Fatalf("frame size = %v, want %v", img.Bounds().Size(), windowSize)
				}
				if *windowDump == "" {
					return
				}
				if err := os.MkdirAll(*windowDump, 0o755); err != nil {
					t.Fatalf("dump dir: %v", err)
				}
				path := filepath.Join(*windowDump, "iconbrowser-"+tc.name+"-"+q.name+".png")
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
}

func TestTheGridRestsOnTheWindowsPlane(t *testing.T) {
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c, "", titleBandDp)
			frame := image.Rectangle{Max: windowSize}
			plane := tc.c.WindowBackground

			for _, p := range []struct {
				name string
				at   image.Point
			}{
				{"window centre", image.Pt(windowSize.X/2, windowSize.Y/2)},
				{"window edge", image.Pt(2, windowSize.Y/2)},
			} {
				if got := pixelAt(img, p.at); got != plane {
					t.Errorf("%s at %v = %v, want the window's plane %v", p.name, p.at, got, plane)
				}
			}

			total := windowSize.X * windowSize.Y
			if n := countFill(img, frame, plane); n*4 < total*3 {
				t.Errorf("the window's plane %v covers %d of %d pixels; the thing this window exists to show is not what most of it is",
					plane, n, total)
			}
		})
	}
}

func TestTheBackdropReachesTheWindowsTopEdge(t *testing.T) {
	band := int(titleBandDp)
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c, "", titleBandDp)
			content := tc.c.WindowBackground
			if got := PaletteFrom(tc.c).Backdrop; got != content {
				t.Fatalf("the backdrop paints %v and the window's plane is %v", got, content)
			}
			for _, x := range []int{0, windowSize.X / 2, windowSize.X - 1} {
				for _, y := range []int{0, band / 2, band - 1} {
					if got := pixelAt(img, image.Pt(x, y)); got != content {
						t.Errorf("strip pixel at (%d,%d) = %v, want the window's resting fill %v", x, y, got, content)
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
			img := renderWindow(t, tc.c, "", titleBandDp)
			if top := topmostDrawn(img, tc.c.WindowBackground); top < int(titleBandDp) {
				t.Errorf("the page paints row %d, inside the %d dp title-bar strip; only the window fill belongs there", top, int(titleBandDp))
			}
		})
	}
}

// This page's first row is the search field, which starts at the very corner
// the buttons stand in. Nothing here is centred out of their way, so the
// clearance is the inset's alone and it is asserted off the frame rather than
// trusted to the arithmetic. Measured off these frames: with the strip the
// page's topmost paint is row 44 of 700, and without it row 12, while the
// buttons in a 32 dp band run rows 9 to 23 and reach 69 dp along
// (desktop.ButtonRunIn(32)). It is checked on every query state, because a
// page that reflowed under a query would still have to keep the field clear.
func TestThePageClearsTheWindowButtons(t *testing.T) {
	run := desktop.ButtonRunIn(titleBandDp)
	bottom := int(run.Leading + run.Diameter)
	for _, tc := range windowSchemes {
		for _, q := range windowQueries {
			t.Run(tc.name+"-"+q.name, func(t *testing.T) {
				img := renderWindow(t, tc.c, q.query, titleBandDp)
				content := tc.c.WindowBackground
				for y := 0; y <= bottom; y++ {
					for x := 0; x <= int(run.Trailing); x++ {
						if got := pixelAt(img, image.Pt(x, y)); got != content {
							t.Fatalf("page paint %v at (%d,%d), inside the window buttons' run (leading %v, trailing %v, centre %v)",
								got, x, y, run.Leading, run.Trailing, run.Center)
						}
					}
				}
				if top := topmostDrawn(img, content); top <= bottom {
					t.Errorf("the page's topmost paint is row %d and the buttons end at row %d; the page has no clearance under them", top, bottom)
				}
			})
		}
	}
}

func TestTheInsetIsWhatBuysTheClearance(t *testing.T) {
	run := desktop.ButtonRunIn(titleBandDp)
	bottom := int(run.Leading + run.Diameter)
	content := tokens.PlatformLight.WindowBackground

	capped := renderWindow(t, tokens.PlatformLight, "", titleBandDp)
	bare := renderWindow(t, tokens.PlatformLight, "", 0)

	if top := topmostDrawn(bare, content); top > bottom {
		t.Errorf("the uninset page's topmost paint is row %d and the buttons end at row %d; it clears them without the strip, so this window's inset is not what it is documented to be",
			top, bottom)
	}
	if top := topmostDrawn(capped, content); top <= bottom {
		t.Errorf("the inset page's topmost paint is row %d and the buttons end at row %d; the inset has stopped buying the clearance", top, bottom)
	}
	if n := golden.PixelDiff(capped, bare); n == 0 {
		t.Error("the window renders identically with and without a title-bar strip; the page is not being inset")
	}
}
