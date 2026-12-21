package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/tokens"
)

var searchFieldSize = image.Pt(int(SearchFieldWidth), int(tokens.Comfortable.SearchFieldHeight))

// The field is the live one that searchField builds, with its own editor, its
// clear mark and its Escape, not a copy of it.
func driveSearchField(t *testing.T) (func(), *[]SetQuery, *gioinput.Router) {
	t.Helper()

	var posted []SetQuery
	var w layout.Widget
	obs := searchField(
		rx.Of(golden.StaticTheme(tokens.PlatformLight)),
		input.SearchFieldProps{},
		func(_ layout.Context, msg SetQuery) { posted = append(posted, msg) },
	)
	sub := obs.Subscribe(rx.GoroutineContext(), func(next layout.Widget, err error, done bool) {
		if !done {
			w = next
		}
	})
	t.Cleanup(func() { sub.Unsubscribe() })
	sub.Wait()
	if w == nil {
		t.Fatal("the search field emitted nothing at all")
	}

	r := new(gioinput.Router)
	ops := new(op.Ops)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Constraints: layout.Exact(searchFieldSize),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         ops,
			Source:      r.Source(),
		}
		w(gtx)
		r.Frame(ops)
	}
	return frame, &posted, r
}

// A frame per step, so the field reports the edit the way a reader's typing
// does.
func typeIntoSearchField(frame func(), r *gioinput.Router, s string) {
	frame()
	mid := f32.Pt(float32(searchFieldSize.X)/2, float32(searchFieldSize.Y)/2)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: mid, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: mid, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	frame()
	r.Queue(key.EditEvent{Text: s})
	frame()
}

// The field on this page has nothing to close, so Escape does what the clear
// mark does and the keyboard stays in the field.
func TestEscapeClearsTheSearchFieldAndPostsTheEmptyQuery(t *testing.T) {
	frame, posted, r := driveSearchField(t)

	typeIntoSearchField(frame, r, "folder")
	if len(*posted) == 0 {
		t.Fatal("typing into the search field posted nothing")
	}
	if got := (*posted)[len(*posted)-1]; got.Text != "folder" {
		t.Fatalf("typing posted %#v, want SetQuery{Text: \"folder\"}", got)
	}
	typed := len(*posted)

	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()

	if len(*posted) == typed {
		t.Fatal("Escape in the search field posted nothing; it empties the field as the clear mark does")
	}
	if got := (*posted)[len(*posted)-1]; got.Text != "" {
		t.Errorf("Escape posted SetQuery{Text: %q}, want the empty query", got.Text)
	}

	// The field is empty afterwards, read off the field itself: a second
	// Escape has nothing left to empty and so posts nothing.
	emptied := len(*posted)
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()
	if len(*posted) != emptied {
		t.Errorf("a second Escape posted %v; the field was already empty", (*posted)[emptied:])
	}
}

// The clear mark is drawn inside the last 40 dp of the field, where neither
// query's text reaches.
func TestTheFilteredWindowDrawsTheClearMark(t *testing.T) {
	top := int(titleBandDp + Padding)
	right := int(Padding + SearchFieldWidth)
	mark := image.Rect(right-40, top, right, top+searchFieldSize.Y)
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			empty := renderWindow(t, tc.c, "", titleBandDp)
			for _, q := range []string{"folder", noMatchQuery} {
				img := renderWindow(t, tc.c, q, titleBandDp)
				n := 0
				for y := mark.Min.Y; y < mark.Max.Y; y++ {
					for x := mark.Min.X; x < mark.Max.X; x++ {
						if pixelAt(img, image.Pt(x, y)) != pixelAt(empty, image.Pt(x, y)) {
							n++
						}
					}
				}
				if n == 0 {
					t.Errorf("the window with %q in the field draws nothing at the field's trailing end; the clear mark is missing", q)
				}
			}
		})
	}
}

// A probe in the field's place says what the page hands it; the field's own
// edge, read across its centre row, says that the field draws there and
// nowhere else.
func TestTheSearchFieldKeepsTheMeasuredWidth(t *testing.T) {
	top := int(titleBandDp + Padding)
	height := int(tokens.Comfortable.SearchFieldHeight)
	for _, tc := range windowSchemes {
		t.Run(tc.name, func(t *testing.T) {
			tok := staticThemed(t, tc.c)
			mark := color.NRGBA{R: 0xff, B: 0xff, A: 0xff}
			probe := func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Constraints.Max.X, height)
				paint.FillShape(gtx.Ops, mark, clip.Rect{Max: size}.Op())
				return layout.Dimensions{Size: size}
			}
			model := Model{}
			page := desktop.CapTop(func() unit.Dp { return titleBandDp },
				pageOver(tok, probe, model, len(FilterIcons(model.Query)), func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}))
			img := golden.Capture(t, windowSize, page)
			given := image.Rectangle{}
			for y := 0; y < windowSize.Y; y++ {
				for x := 0; x < windowSize.X; x++ {
					if pixelAt(img, image.Pt(x, y)) == mark {
						given = given.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if given.Min.X != int(Padding) || given.Dx() != int(SearchFieldWidth) {
				t.Errorf("the page gives the field x %d-%d, want %d dp from x %d, the page's leading Padding",
					given.Min.X, given.Max.X-1, int(SearchFieldWidth), int(Padding))
			}

			drawn := renderWindow(t, tc.c, "", titleBandDp)
			plane := tc.c.WindowBackground
			row := top + height/2
			first, last := -1, -1
			for x := 0; x < windowSize.X; x++ {
				if pixelAt(drawn, image.Pt(x, row)) != plane {
					if first < 0 {
						first = x
					}
					last = x
				}
			}
			if first != int(Padding) || last-first+1 != int(SearchFieldWidth) {
				t.Errorf("the field draws x %d-%d across its centre row %d, want %d px from x %d",
					first, last, row, int(SearchFieldWidth), int(Padding))
			}
		})
	}
}
