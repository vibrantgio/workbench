package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// No icon's name carries this query, so the grid stands empty.
const noMatchQuery = "zzzz"

var noMatchLine = NoMatchLine(noMatchQuery)

// It matches four of the design system's marks and no Material Design icon:
// their names are Go identifiers with no hyphen.
const marksOnlyQuery = "chevron-"

func TestAQueryMatchingOnlyMarksRemovesTheCatalogueSection(t *testing.T) {
	names := FilterMarks(marksOnlyQuery)
	if len(FilterIcons(marksOnlyQuery)) != 0 || len(names) == 0 {
		t.Fatalf("%q matches %d icons and %d marks, want marks only",
			marksOnlyQuery, len(FilterIcons(marksOnlyQuery)), len(names))
	}
	model := Model{Query: marksOnlyQuery}
	cols := max(1, (windowSize.X-2*int(Padding))/int(CellW))
	rows := (len(names) + cols - 1) / cols
	field := int(tokens.Comfortable.SearchFieldHeight)
	marksEnd := int(titleBandDp) + 2*int(Padding) + field + int(HeadingH) + rows*int(CellH) + int(Padding)
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			if frame := gridFrame(t, tc.c, model); !frame.Empty() {
				t.Errorf("the page gives the catalogue a region at %v; a section with no match is removed", frame)
			}
			img := renderWindow(t, tc.c, marksOnlyQuery, titleBandDp)
			plane := tc.c.WindowBackground
			below := image.Rect(0, marksEnd, windowSize.X, windowSize.Y)
			if box := gridTextBox(img, below, plane); !box.Empty() {
				t.Errorf("the page paints %v under the marks section, which ends at row %d; the Material Design icons heading and its count are removed",
					box, marksEnd)
			}
			above := image.Rect(0, marksEnd-int(CellH), windowSize.X, marksEnd)
			if box := gridTextBox(img, above, plane); box.Empty() {
				t.Errorf("the marks section's last row %v is bare; the row arithmetic does not find the marks", above)
			}
		})
	}
}

func TestAQueryMatchingNothingDrawsOneEmptyStateLine(t *testing.T) {
	top := int(titleBandDp) + 2*int(Padding) + int(tokens.Comfortable.SearchFieldHeight)
	style := tokens.DefaultTypography.EmptyStateLine
	style.LineHeight = 0
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWindow(t, tc.c, noMatchQuery, titleBandDp)
			plane := tc.c.WindowBackground
			got := gridTextBox(img, image.Rect(0, top, windowSize.X, windowSize.Y), plane)
			if got.Empty() {
				t.Fatal("the page under the field is bare, want the empty state's line")
			}
			if h, want := got.Dy(), gridLineHeight(t, tc.c, style); h != want {
				t.Errorf("the paint under the field stands %d pixels tall at %v, want one line of %d", h, got, want)
			}
			frame := gridFrame(t, tc.c, Model{Query: noMatchQuery})
			ref := gridEmptyStateProbe(t, tc.c, frame.Size())
			if want := gridTextBox(ref, ref.Bounds(), plane).Add(frame.Min); got != want {
				t.Errorf("the paint under the field is %v, want the empty state's one line at %v", got, want)
			}
		})
	}
}

func TestTheGridsEmptyStateCentresInItsFrame(t *testing.T) {
	model := Model{Query: noMatchQuery}
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			frame := gridFrame(t, tc.c, model)
			if frame.Empty() {
				t.Fatal("the page gave its content region no frame")
			}
			plane := tc.c.WindowBackground
			got := gridTextBox(renderWindow(t, tc.c, noMatchQuery, titleBandDp), frame, plane)
			if got.Empty() {
				t.Fatal("the grid is bare, want the line the empty state draws")
			}

			ref := gridEmptyStateProbe(t, tc.c, frame.Size())
			refBox := gridTextBox(ref, ref.Bounds(), plane)
			if want := refBox.Add(frame.Min); got != want {
				t.Errorf("the grid draws its line at %v, want %v — the frame the line centres in is the grid's own",
					got, want)
			}
			// The box read here is the painted text's own and the line
			// box is what the pattern centres, so the two centres differ
			// by what the descenders reach below the box's middle: a
			// pixel across and two down at this size.
			if c, want := refBox.Min.X+refBox.Max.X, frame.Dx(); abs(c-want) > 2 {
				t.Errorf("the line's text centres at %.1f across, want the grid's %.1f",
					float64(c)/2, float64(want)/2)
			}
			if c, want := refBox.Min.Y+refBox.Max.Y, frame.Dy(); abs(c-want) > 4 {
				t.Errorf("the line's text centres at %.1f down, want the grid's %.1f",
					float64(c)/2, float64(want)/2)
			}

			style := tokens.DefaultTypography.EmptyStateLine
			style.LineHeight = 0
			if h, want := got.Dy(), gridLineHeight(t, tc.c, style); h != want {
				t.Errorf("the line stands %d pixels tall, want the %d sp reading's %d",
					h, int(style.Size), want)
			}

			want := vgcolor.Flatten(tc.c.TertiaryLabel, plane)
			if p := gridPlateau(renderWindow(t, tc.c, noMatchQuery, titleBandDp), plane, frame); p != want {
				t.Errorf("the line's text plateaus at #%02x%02x%02x, want TertiaryLabel over the plane, #%02x%02x%02x",
					p.R, p.G, p.B, want.R, want.G, want.B)
			}
		})
	}
}

// A probe stands in for the icon grid: the probe paints every pixel of the
// frame it is given, so the picture says where that frame was.
func gridFrame(t *testing.T, c tokens.PlatformColors, model Model) image.Rectangle {
	t.Helper()
	tok := staticThemed(t, c)
	mark := color.NRGBA{R: 0xff, B: 0xff, A: 0xff}
	probe := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		paint.FillShape(gtx.Ops, mark, clip.Rect{Max: size}.Op())
		return layout.Dimensions{Size: size}
	}
	page := desktop.CapTop(func() unit.Dp { return titleBandDp },
		pageOver(tok, staticSearch(t, c, model.Query), model, len(FilterIcons(model.Query)), probe))
	paintBackdrop := backdrop.Widget(tok.palette.Backdrop)
	img := golden.Capture(t, windowSize, func(gtx layout.Context) layout.Dimensions {
		paintBackdrop(gtx)
		return page(gtx)
	})
	box := image.Rectangle{}
	first := true
	size := img.Bounds().Size()
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if pixelAt(img, image.Pt(x, y)) != mark {
				continue
			}
			if first {
				box, first = image.Rect(x, y, x+1, y+1), false
				continue
			}
			box = box.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	return box
}

// The window's own plane is the fill the grid stands on.
func gridEmptyStateProbe(t *testing.T, c tokens.PlatformColors, size image.Point) *image.RGBA {
	t.Helper()
	plane := c.WindowBackground
	typo := tokens.DefaultTypography
	return golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, plane, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return shell.EmptyState(gtx, typo.DeterministicShaper(), c, typo, plane,
			shell.EmptyStateProps{Line: noMatchLine})
	})
}

func gridLineHeight(t *testing.T, c tokens.PlatformColors, style tokens.TextStyle) int {
	t.Helper()
	plane := c.WindowBackground
	size := image.Pt(1200, 200)
	img := golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, plane, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return typeset.Text(typeset.WithFill(gtx, plane), tokens.DefaultTypography.DeterministicShaper(), noMatchLine,
			style, vgcolor.Flatten(c.TertiaryLabel, plane), 1)
	})
	return gridTextBox(img, img.Bounds(), plane).Dy()
}

func gridTextBox(img *image.RGBA, region image.Rectangle, fill color.NRGBA) image.Rectangle {
	box := image.Rectangle{}
	first := true
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if pixelAt(img, image.Pt(x, y)) == fill {
				continue
			}
			if first {
				box, first = image.Rect(x, y, x+1, y+1), false
				continue
			}
			box = box.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	return box
}

// The colour furthest from the fill is the colour of the pixels the text
// covers wholly.
func gridPlateau(img *image.RGBA, fill color.NRGBA, region image.Rectangle) color.NRGBA {
	var found color.NRGBA
	far := -1
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			c := pixelAt(img, image.Pt(x, y))
			d := abs(int(c.R)-int(fill.R)) + abs(int(c.G)-int(fill.G)) + abs(int(c.B)-int(fill.B))
			if d > far {
				far, found = d, c
			}
		}
	}
	return found
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
