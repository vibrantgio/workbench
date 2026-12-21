package main

// The app has no offscreen mode of its own, but the layers the window renders
// are plain observables of layout.Widget, so composing them over a frozen
// theme and drawing them into a headless image produces the same frame the
// window would show. The tests sample the rendered frame rather than the token
// set, because this app holds no palette: each region paints its own fill at
// the point it draws.

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/shell"
	patsidebar "github.com/vibrantgio/patterns/sidebar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

var windowDump = flag.String("window.dump", "", "directory to write whole-window renders into")

// The Feeds window opens at this size (main.go).
var windowSize = image.Pt(1200, 800)

var schemes = []struct {
	name string
	c    tokens.PlatformColors
}{
	{"light", tokens.PlatformLight},
	{"dark", tokens.PlatformDark},
}

// The live theme emits Comfortable and nothing else, so Compact appears here
// rather than in the window: the strip has to hold whatever depth
// patterns/shell pins the toolbar to, which a single density cannot show.
var densities = []struct {
	name string
	d    tokens.Density
}{
	{"comfortable", tokens.Comfortable},
	{"compact", tokens.Compact},
}

// The chosen-item fill has nothing to paint until something is chosen.
func settledModel() Model {
	m := initialModel()
	m, _ = Update(m, SelectArticle{Article: settledArticle})
	return m
}

// The article is the first row of the default feed's first page under the seed
// sort (Published, descending), so the detail pane shows the top row of the
// table beside it.
var settledArticle = func() ArticleID {
	seed := initialModel()
	rows := filterAndSortArticles(hardCodedArticles(), seed.selectedFeed, "", seed.sort)
	if len(rows) == 0 {
		return ""
	}
	return rows[0].ID
}()

// The arrangement memory is nil, which is a working one: a frame laid out for
// a picture opens on this window's defaults and writes over nothing a real
// window kept.
func frame(t *testing.T, c tokens.PlatformColors, d tokens.Density, model Model) layout.Widget {
	t.Helper()
	return golden.ThemeLayers(t, golden.StaticTheme(c, golden.WithDensity(d)), buildLayers(rx.Of(model), nil, desktop.ScrollBarsWhenScrolling))
}

// The leading inset, diameter and pitch of the macOS window controls, as the
// stored platform reference measured them. A headless frame has no window
// behind it, so every frame in this package is told the run the platform's
// buttons will claim. The circles themselves are the window's and are not
// drawn: what the pane reserves for them is.
const (
	buttonLeadDp     = 19
	buttonDiameterDp = 14
	buttonPitchDp    = 23
	buttonsEndDp     = buttonLeadDp + buttonDiameterDp + 2*buttonPitchDp
)

func TestMain(m *testing.M) {
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }
	os.Exit(m.Run())
}

// Two frames are drawn and the second is kept: the first registers the pointer
// and click tags the layout tree needs before any of them can report state.
func renderWindow(t *testing.T, c tokens.PlatformColors) *image.RGBA {
	t.Helper()
	return renderWindowAt(t, c, tokens.Comfortable)
}

func renderWindowAt(t *testing.T, c tokens.PlatformColors, d tokens.Density) *image.RGBA {
	t.Helper()
	w := frame(t, c, d, settledModel())
	golden.Capture(t, windowSize, w)
	return golden.Capture(t, windowSize, w)
}

// Every token in the set is opaque.
func at(img *image.RGBA, x, y int) color.NRGBA {
	r, g, b, _ := img.At(x, y).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff}
}

// The brightness is Rec. 601's, the axis "lighter" and "darker" are measured
// on below.
func luma(c color.NRGBA) float32 {
	return 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
}

func TestWholeWindowRender(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			if img.Bounds().Size() != windowSize {
				t.Fatalf("frame size = %v, want %v", img.Bounds().Size(), windowSize)
			}
			if *windowDump == "" {
				return
			}
			if err := os.MkdirAll(*windowDump, 0o755); err != nil {
				t.Fatalf("dump dir: %v", err)
			}
			path := filepath.Join(*windowDump, "feeds-"+tc.name+".png")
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

// The points are in the pixels the frame is drawn at (PxPerDp is 1, so a dp is
// a pixel), each chosen well clear of paint.
var (
	atSidebar     = image.Pt(96, 20)    // the pane's own strip, above its first section
	atListToolbar = image.Pt(400, 12)   // the toolbar's share over the list, past the feed's name
	atToolbar     = image.Pt(900, 12)   // the toolbar's share over the article, before its acts
	atListColumn  = image.Pt(400, 640)  // the list column, clear of the toolbar's own content
	atListPane    = image.Pt(500, 640)  // the list column, under the last row
	atListRow     = image.Pt(655, 121)  // a body row the stripe skips, past its last column's text
	atReadingPane = image.Pt(1000, 600) // the article's column, below its body
	atPaneHead    = image.Pt(1100, 100) // the article's column, beside its title
	atTabStrip    = image.Pt(1150, 132) // the tab strip band, past the last title
	// Both feed samples are taken in the air between the row's symbol box and
	// the column its name starts in, which every row keeps clear whatever it
	// is called.
	atOpenFeed    = image.Pt(52, 100) // the open feed's pill
	atRestingFeed = image.Pt(52, 132) // the feed under it, unchosen
	atOpenRow     = image.Pt(660, 81) // the open article's row, past its last column's text

	// Only the page the table is showing is filled; the others hold the
	// column's own fill, so the resting sample is taken in the gap between two
	// squares.
	atCurrentPage = image.Pt(278, 780) // the page the table is showing
	atRestingPage = image.Pt(302, 780) // the pager beside it, unfilled
)

// The test reads the frame rather than the token set because the regions are
// painted by different pieces of code (this app's rail, patterns/shell's
// arrangement, patterns/table, patterns/tabs' strip), and a frame with all of
// them in it is the only place they can be seen agreeing.
func TestWindowRegionsAreDrawnInThePlatformNames(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			for _, r := range []struct {
				name string
				at   image.Point
				want color.NRGBA
			}{
				{"list column", atListPane, tc.c.ControlBackground},
				{"article row", atListRow, tc.c.ControlBackground},
				{"the toolbar's share over the list", atListToolbar, tc.c.ControlBackground},
				{"the toolbar's share over the article", atToolbar, tc.c.ControlBackground},
				{"reading pane", atReadingPane, tc.c.ControlBackground},
				{"reading pane header", atPaneHead, tc.c.ControlBackground},
				{"tab strip", atTabStrip, tc.c.ControlBackground},
				{"sidebar", atSidebar, tc.c.SidebarMaterial},
			} {
				if got := at(img, r.at.X, r.at.Y); got != r.want {
					t.Errorf("%s at %v = %v, want %v", r.name, r.at, got, r.want)
				}
			}
		})
	}
}

// The three marks are three different names on this platform, which is the
// point of asserting them together. Both schemes are sampled, because a window
// may not answer one question in two ways.
func TestChosenItemsAreDrawnInThePlatformsSelection(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			for _, r := range []struct {
				name string
				at   image.Point
				want color.NRGBA
			}{
				// The rail holds no keyboard in a still render, so the open
				// feed has the platform's other pill: the grey one.
				{"open feed", atOpenFeed, patsidebar.SelectionFill(tc.c, true)},
				{"open article row", atOpenRow, tc.c.SelectedContentBackground},
				{"current page", atCurrentPage, tc.c.ControlAccent},
			} {
				if got := at(img, r.at.X, r.at.Y); got != r.want {
					t.Errorf("%s at %v = %v, want %v", r.name, r.at, got, r.want)
				}
			}
			// A resting row takes no fill of its own: the platform tints
			// neither a sidebar row nor a list row.
			if got, want := at(img, atRestingFeed.X, atRestingFeed.Y), tc.c.SidebarMaterial; got != want {
				t.Errorf("resting feed at %v = %v, want the pane's own fill under it %v", atRestingFeed, got, want)
			}
			if got, want := at(img, atRestingPage.X, atRestingPage.Y), tc.c.ControlBackground; got != want {
				t.Errorf("the pager beside the current page at %v = %v, want the pane's own fill %v", atRestingPage, got, want)
			}
		})
	}
}

// The result is -1 for a box that is nothing but the region's fill.
func topmostDrawnIn(img *image.RGBA, surface color.NRGBA, x0, x1, y0, y1 int) int {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if at(img, x, y) != surface {
				return y
			}
		}
	}
	return -1
}

// The clearance is read inside the pane rather than over the whole window,
// because the pane's rim and the surface around it are drawing that the
// buttons stand over by design. The run is patterns/pane's statement of the
// platform's measured inset, and the clearance is asserted off the frame
// rather than trusted to the arithmetic that produced it. The run is where
// the buttons end plus the gap the strip leaves after them; what stands past
// it is the Toggle Sidebar button at the strip's trailing corner, which is the
// one thing the pane does draw up there.
func TestTheRailsStripClearsTheWindowButtons(t *testing.T) {
	margin := int(pane.MarginDp)
	rim := int(pane.RimDp)
	strip := margin + int(pane.StripDp)
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			surface := tc.c.SidebarMaterial
			x0 := margin + int(pane.RadiusDp)
			x1 := int(buttonsEndDp) + int(pane.ButtonGapDp)
			for y := margin + rim; y < strip; y++ {
				for x := x0; x < x1; x++ {
					if got := at(img, x, y); got != surface {
						t.Fatalf("the pane paints %v at (%d,%d), inside the run the window's three buttons claim, which ends at %d and runs to row %d",
							got, x, y, x1, strip)
					}
				}
			}
			top := topmostDrawnIn(img, surface, x0, x1, margin+rim, windowSize.Y)
			if top < 0 {
				t.Fatalf("the pane draws nothing at all; the clearance below the buttons cannot be judged")
			}
			if top < strip {
				t.Errorf("the pane's topmost paint under the buttons is row %d and its strip runs to row %d; the strip is not clear", top, strip)
			}
			t.Logf("the pane's topmost paint under the buttons is row %d; its strip runs rows %d to %d", top, margin+rim, strip)
		})
	}
}

// A toolbar carries no fill, so the trailing half is read where the list
// column's own content begins. The pane's own fill runs the whole column under
// the strip, so the leading half is read where the pane starts drawing. Both
// densities are checked because this window's strip is the platform's measured
// one, so a density change must move neither half.
func TestTheWindowsTopStripIsOneBand(t *testing.T) {
	band := int(shell.ToolbarDepth)
	strip := int(pane.MarginDp) + int(pane.StripDp)
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			for _, dc := range densities {
				img := renderWindowAt(t, tc.c, dc.d)

				depth := -1
				for y := 0; y < windowSize.Y; y++ {
					if at(img, atListColumn.X, y) != tc.c.ControlBackground {
						depth = y
						break
					}
				}
				if depth < band {
					t.Errorf("%s: the list column draws at row %d at x=%d, inside a toolbar %d dp deep",
						dc.name, depth, atListColumn.X, band)
				}

				top := topmostDrawnIn(img, tc.c.SidebarMaterial,
					int(pane.MarginDp)+int(pane.RadiusDp), int(buttonsEndDp)+int(pane.ButtonGapDp),
					int(pane.MarginDp)+int(pane.RimDp), windowSize.Y)
				if top < 0 {
					t.Fatalf("%s: the pane draws nothing at all; its half of the strip cannot be judged", dc.name)
				}
				if top < strip {
					t.Errorf("%s: the pane paints row %d, inside a strip %d dp deep; its half of the window's top edge is shallower than the toolbar's",
						dc.name, top, strip)
				}
				t.Logf("%s: band %d, the list column's first paint is row %d, the pane's strip ends at row %d and its first paint is row %d",
					dc.name, band, depth, strip, top)
			}
		})
	}
}

// The test states the arithmetic the frames above measure, so a failure says
// which of the two is wrong. The window control buttons stand a MEASURED
// nineteen dp in from the window's own glass on both axes, so the band that
// holds them centred is nineteen above a fourteen dp circle and nineteen below
// it.
func TestTheBandIsThePlatformsAndNotADensitys(t *testing.T) {
	band := unit.Dp(shell.ToolbarDepth)
	if got, want := band, unit.Dp(pane.BandDp); got != want {
		t.Errorf("band = %v, want the platform's measured band %v", got, want)
	}
	if pane.Buttons.Center != band/2 {
		t.Errorf("the buttons' centre line is %v in a band %v deep; they are not centred in the band they stand in",
			pane.Buttons.Center, band)
	}
	if strip := unit.Dp(pane.MarginDp) + unit.Dp(pane.StripDp)/2; strip != pane.Buttons.Center {
		t.Errorf("the pane's strip centres on %v and the band on %v; the two halves of the window's top edge stand on different lines",
			strip, pane.Buttons.Center)
	}
}

// A picture of a slot cannot show a defect that lives in the composition, so
// the composition gets a picture of its own; the sharp-radius trick the slot
// goldens use covers a component's own radius, not the rounded box the frame
// draws. This window has no static path, so the frames are shaped with the
// theme's own shaper. Everything drawn here is Latin and the embedded Roboto
// leads the collection, so no run reaches the platform's fonts; a window that
// grew a rune Roboto does not hold would need the static path before it could
// be stored.
func TestFeedsWindowGolden(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			golden.Compare(t, "window-"+tc.name, renderWindow(t, tc.c))
		})
	}
}

func TestTheRailIsAPaneAndDrawsNoSeam(t *testing.T) {
	margin, rim := int(pane.MarginDp), int(pane.RimDp)
	radius := int(pane.RadiusDp)
	edge := int(feedsPaneColumnDp) - rim
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			seam := vgcolor.Flatten(tc.c.Separator, tc.c.SidebarMaterial)
			for _, y := range []int{margin + radius, windowSize.Y / 2, windowSize.Y - margin - radius - 1} {
				if got := at(img, edge, y); got != tc.c.PaneRim {
					t.Errorf("the pane's trailing edge at (%d,%d) = %v, want the platform's rim %v", edge, y, got, tc.c.PaneRim)
				}
				if got := at(img, edge, y); got == seam {
					t.Errorf("the pane's trailing edge at (%d,%d) is drawn in the separator; an inset object parts from nothing with a line", edge, y)
				}
				if got := at(img, 0, y); got == tc.c.SidebarMaterial {
					t.Errorf("the window's leading margin at (0,%d) is drawn in the pane's own fill; the surface does not show around it", y)
				}
			}
			// The scan runs the pane's whole interior, so the selection pill,
			// inset ten from each of the pane's edges, never reads as a line.
			x0, x1 := margin+rim, edge
			for y := margin + int(pane.StripDp); y < windowSize.Y-margin-radius; y++ {
				first := at(img, x0, y)
				if first == tc.c.SidebarMaterial {
					continue
				}
				flat := true
				for x := x0; x < x1; x++ {
					if at(img, x, y) != first {
						flat = false
						break
					}
				}
				if flat {
					t.Fatalf("row %d runs %v across the whole rail; nothing in a sidebar is parted by a line", y, first)
				}
			}
		})
	}
}

func TestAHeadingCollapsesTheRowsBeneathIt(t *testing.T) {
	rowsTop := int(pane.MarginDp) + int(pane.StripDp) + int(patsidebar.SectionHeight)
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			open := settledModel()
			shut, _ := Update(open, ToggleSection{Idx: 0})
			if shut.openSections[0] {
				t.Fatal("ToggleSection left the first section open; the frames below would be the same")
			}
			a := golden.Capture(t, windowSize, frame(t, tc.c, tokens.Comfortable, open))
			b := golden.Capture(t, windowSize, frame(t, tc.c, tokens.Comfortable, shut))
			if a == nil || b == nil {
				t.Skip("no capture backend")
			}
			if got := at(a, atOpenFeed.X, atOpenFeed.Y); got == tc.c.SidebarMaterial {
				t.Fatalf("with the group open its first row reads the pane's own fill at %v; nothing was drawn there", atOpenFeed)
			}
			if got := at(b, atOpenFeed.X, atOpenFeed.Y); got != tc.c.SidebarMaterial {
				t.Errorf("with the group collapsed %v still reads %v; the rows beneath the heading did not go", atOpenFeed, got)
			}
			// The two frames are compared across the block's leading side
			// only: the trailing side is the control's, which turns a quarter.
			nameEnd := int(feedsPaneColumnDp) - int(patsidebar.DisclosureInset) - int(patsidebar.DisclosureBox)
			for y := int(pane.MarginDp) + int(pane.StripDp); y < rowsTop; y++ {
				for x := int(pane.MarginDp) + int(pane.RadiusDp); x < nameEnd; x++ {
					if at(a, x, y) != at(b, x, y) {
						t.Fatalf("the heading's block differs at (%d,%d) between the open and collapsed frames; a heading is not a row and does not move with its rows", x, y)
					}
				}
			}
		})
	}
}

// Each part is named with the band of rows its first line is drawn in, in the
// settled window. The parts are drawn by three different pieces of code (this
// window's header, patterns/tabs' strip and the tab's own pane), so the frame
// is the only place they can be seen agreeing.
var articleParts = []struct {
	name     string
	from, to int
}{
	{"the headline", 72, 90},
	{"the byline", 100, 112},
	{"the tab strip's first title", 132, 144},
	{"the prose", 171, 185},
}

// The result is -1 where the band draws nothing, which fails the caller rather
// than passing quietly.
func leadingDrawn(img *image.RGBA, from, to, colX int) int {
	lead := -1
	for y := from; y < to; y++ {
		rest := at(img, windowSize.X-10, y)
		for x := colX; x < windowSize.X-10; x++ {
			c := at(img, x, y)
			if abs(int(c.R)-int(rest.R))+abs(int(c.G)-int(rest.G))+abs(int(c.B)-int(rest.B)) > 24 {
				if lead < 0 || x < lead {
					lead = x
				}
				break
			}
		}
	}
	return lead
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// A glyph has its own left side bearing, so two parts whose boxes start on the
// same column can be drawn one pixel apart; the allowance below is that
// bearing and nothing else.
func TestTheArticlesPartsStandOnOneLeadingEdge(t *testing.T) {
	g := layoutFrame(t, settledModel())
	want := g.ContentX + detailPadDp
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			if img == nil {
				t.Skip("no capture backend")
			}
			for _, p := range articleParts {
				lead := leadingDrawn(img, p.from, p.to, g.ContentX)
				if lead < 0 {
					t.Errorf("%s drew nothing in rows %d..%d", p.name, p.from, p.to)
					continue
				}
				if lead < want || lead > want+1 {
					t.Errorf("%s begins at x=%d, want the column's own inset %d (its glyph may bear one pixel further in)",
						p.name, lead, want)
				}
			}
		})
	}
}

// The toolbar's Share is not among them: it is titled with a symbol in the
// toolbar's label colour.
var blueBoxes = []struct {
	name string
	box  image.Rectangle
	want func(tokens.PlatformColors) color.NRGBA
}{
	{"the open article's row", image.Rect(220, 70, 675, 92), func(c tokens.PlatformColors) color.NRGBA { return c.SelectedContentBackground }},
	{"the open feed's name on the pill", image.Rect(20, 92, 220, 115), func(c tokens.PlatformColors) color.NRGBA {
		return c.SidebarSelectionUnemphasizedLabel
	}},
	{"the open tab's mark", image.Rect(676, 146, 800, 156), func(c tokens.PlatformColors) color.NRGBA { return c.SelectedContentBackground }},
	{"the page the table is showing", image.Rect(268, 764, 324, 795), func(c tokens.PlatformColors) color.NRGBA { return c.ControlAccent }},
}

func isBlue(c color.NRGBA) bool {
	return int(c.B) > int(c.R)+40 && int(c.B) > int(c.G)+30
}

// Antialiasing and a shadow only ever carry a drawn colour toward the fill
// under it, so the most saturated reading in a region is the colour that
// region was drawn with.
func boldestBlue(img *image.RGBA, box image.Rectangle) (color.NRGBA, bool) {
	var best color.NRGBA
	sat := -1
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c := at(img, x, y)
			if !isBlue(c) {
				continue
			}
			if s := int(c.B) - min(int(c.R), int(c.G)); s > sat {
				sat, best = s, c
			}
		}
	}
	return best, sat >= 0
}

func TestEveryBlueThisWindowDrawsIsTheOneAccent(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c)
			if img == nil {
				t.Skip("no capture backend")
			}
			for _, b := range blueBoxes {
				got, ok := boldestBlue(img, b.box)
				if !ok {
					t.Errorf("%s draws no blue at all in %v", b.name, b.box)
					continue
				}
				if want := b.want(tc.c); got != want {
					t.Errorf("%s reads %v, want the platform's %v", b.name, got, want)
				}
			}
			for y := 0; y < windowSize.Y; y++ {
				for x := 0; x < windowSize.X; x++ {
					if !isBlue(at(img, x, y)) {
						continue
					}
					named := false
					for _, b := range blueBoxes {
						if (image.Point{X: x, Y: y}).In(b.box) {
							named = true
							break
						}
					}
					if !named {
						t.Fatalf("the window draws %v at (%d,%d), which is outside every place it has a blue to draw", at(img, x, y), x, y)
					}
				}
			}
		})
	}
}
