package main

import (
	"fmt"
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	raster "github.com/vibrantgio/ivg/raster/gio"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

func buildLayers(modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		return []rx.Observable[layout.Widget]{
			BackdropLayer(th),
			ContentLayer(th, modelObs, bars),
		}
	}
}

// Prebuilding is cheap, because `raster.Widget` only decodes the viewBox up
// front and rasterises lazily, caching per size. A keystroke then narrows the
// grid to prebuilt icons instead of reconstructing them.
type themed struct {
	palette Palette
	typ     Type
	icons   []layout.Widget

	// Carried beside the app's view of them because patterns/shell reads them
	// directly: the grid's empty state is the pattern's, and it resolves its
	// colour and its line's typeface from these.
	platform   tokens.PlatformColors
	typography tokens.Typography

	// Read once when the window is composed and passed here, so that no frame
	// asks the platform and no still render depends on the machine it runs on.
	scrollBars desktop.ScrollBarSetting
}

func scrollBarStyle(s scrollbar.Style, bars desktop.ScrollBarSetting) scrollbar.Style {
	if bars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

func gridBar(t themed) scrollbar.Style {
	return scrollBarStyle(scrollbar.FromTokens(t.platform, t.palette.Backdrop), t.scrollBars)
}

// No icon here is selected, so the accent is passed to none of them.
func symbols(p Palette) []layout.Widget {
	widgets := make([]layout.Widget, len(IconTable))
	for i, icon := range IconTable {
		w, err := raster.Widget(icon.Data, IconSize, IconSize, raster.WithColors(p.Text))
		if err != nil {
			panic(fmt.Sprintf("icon %s: %v", icon.Name, err))
		}
		widgets[i] = w
	}
	return widgets
}

// The grid's scroll position and the search field are kept at subscription
// scope, outside the per-emission Map: constructing either per emission would
// reset scroll or typing on every keystroke. The field's editor state is
// Defer-scoped inside the component and subscribed exactly once by the
// CombineLatest3 below.
func ContentLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	grid := list.NewState()

	post := func(gtx layout.Context, msg mvu.Message) { mvu.MessageOp{Message: msg}.Add(gtx.Ops) }

	// The frame reads and writes field and findsSeen, and nothing else does.
	var field event.Tag
	findsSeen := 0
	search := searchField(th, input.SearchFieldProps{FocusTag: func(tag event.Tag) { field = tag }},
		func(gtx layout.Context, msg SetQuery) { post(gtx, msg) })
	chords := ChordAreas(post)

	themes := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[themed] {
		return rx.Map(rx.CombineLatest2(t.Platform, t.Typography),
			func(n rx.Tuple2[tokens.PlatformColors, tokens.Typography]) themed {
				p := PaletteFrom(n.First)
				return themed{palette: p, typ: TypeFrom(n.Second), icons: symbols(p),
					platform: n.First, typography: n.Second, scrollBars: bars}
			})
	})

	return underTitleBar(rx.Map(rx.CombineLatest3(themes, search, modelObs),
		func(next rx.Tuple3[themed, layout.Widget, Model]) layout.Widget {
			page := Page(next.First, next.Second, next.Third, grid)
			finds := next.Third.Finds
			return func(gtx layout.Context) layout.Dimensions {
				for _, c := range chords {
					c(gtx)
				}
				if finds != findsSeen && field != nil {
					findsSeen = finds
					gtx.Execute(key.FocusCmd{Tag: field})
				}
				// The page stands on the window's own plane, which
				// BackdropLayer paints under it.
				return page(typeset.WithFill(gtx, next.First.palette.Backdrop))
			}
		}))
}

// The field is the form variant: it stands at the top of the page on the
// window's own fill, which is content and not chrome. Surface is left nil
// because the fill the field is drawn on is the window's own. extra states
// what a render made outside the window has to: the Seed, the Shaper, a
// FocusTag of its own. The rest of the props are set here, so the static
// render and the live window build one field.
func searchField(th rx.Observable[theme.Theme], extra input.SearchFieldProps, post func(layout.Context, SetQuery)) rx.Observable[layout.Widget] {
	props := extra
	props.Placeholder = "Search"
	props.Description = "search icons by name"
	props.Variant = input.Form
	props.OnChange = func(gtx layout.Context, text string) {
		post(gtx, SetQuery{Text: text})
	}
	return input.SearchField(th, props)
}

// The strip carries no fill of its own: BackdropLayer already fills the
// window's plane full-bleed. The field is the page's topmost paint, so the
// inset is what lets it clear the platform's three control buttons. Without
// desktop.CapTop's claim the window could not be moved by its top edge. The
// claim is recorded before the page, so every region the page declares below
// it keeps its own presses. desktop.TopInset is read at frame time, so away
// from the full-size-content treatment the whole cap is an exact no-op.
func underTitleBar(pageObs rx.Observable[layout.Widget]) rx.Observable[layout.Widget] {
	return rx.Map(pageObs, func(w layout.Widget) layout.Widget {
		return desktop.CapTop(desktop.TopInset, w)
	})
}

// The design system's own marks come first, because they are the ones a
// control should reach for.
const (
	MarksHeading     = "Vibrant Gio marks"
	CatalogueHeading = "Material Design icons"
)

func Page(t themed, search layout.Widget, model Model, grid *list.State) layout.Widget {
	visible := FilterIcons(model.Query)
	return pageOver(t, search, model, len(visible), Grid(t, visible, model.Query, grid))
}

// Page hands it the icon grid; a render that has to know the frame that
// region is given hands in a probe reporting it.
func pageOver(t themed, search layout.Widget, model Model, count int, gridWidget layout.Widget) layout.Widget {
	names := FilterMarks(model.Query)
	markWidget := MarkGrid(t, names)
	marksHeading := Heading(t, MarksHeading, MarkSizeNote(names))
	catalogueHeading := Heading(t, CatalogueHeading, fmt.Sprintf("%d icons", count))
	sides := layout.Inset{Left: Padding, Right: Padding}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 5)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(Padding).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				w := min(gtx.Dp(SearchFieldWidth), gtx.Constraints.Max.X)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				return search(gtx)
			})
		}))
		if len(names) > 0 {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return sides.Layout(gtx, marksHeading)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: Padding, Right: Padding, Bottom: Padding}.Layout(gtx, markWidget)
				}),
			)
		}
		switch {
		case count > 0:
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return sides.Layout(gtx, catalogueHeading)
				}),
				layout.Flexed(1, gridWidget),
			)
		case len(names) == 0:
			// Neither section matches: the content region under the field
			// is given whole to the grid, which draws the one empty state.
			children = append(children, layout.Flexed(1, gridWidget))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// A standing bar's lane is taken off the width only when the rows overflow
// the column's height, because a lane exists only for a bar that is drawn.
// Fewer columns make more rows, so rows that overflow at the full width
// overflow short of the lane too.
func gridColumns(size image.Point, pad, lane, cellW, cellH, count int) int {
	cols := max(1, (size.X-2*pad)/cellW)
	rows := (count + cols - 1) / cols
	if lane > 0 && rows*cellH+pad > size.Y {
		cols = max(1, (size.X-2*pad-lane)/cellW)
	}
	return cols
}

func NoMatchLine(query string) string {
	return "No Icons Match \u201c" + query + "\u201d"
}

// The region that scrolls is the page's column, the window's full width down
// to its bottom edge, with the page's Padding inside it. The bar is drawn at
// the column's trailing edge, which is the window's, never inset by the
// Padding.
func Grid(t themed, visible []int, query string, grid *list.State) layout.Widget {
	p := t.palette
	bar := gridBar(t)
	anchor := list.AnchorFor(bar)
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		pad := gtx.Dp(Padding)

		if len(visible) == 0 {
			// The grid is the page's content region, so it draws the content
			// column's empty state in the column's full frame: an empty grid
			// draws no bar, so it takes no lane.
			egtx := gtx
			egtx.Constraints = layout.Exact(shell.EmptyStateFrame(gtx, size, bar))
			shell.EmptyState(egtx, t.typ.Shaper, t.platform, t.typography, p.Backdrop,
				shell.EmptyStateProps{Line: NoMatchLine(query)})
			return layout.Dimensions{Size: size}
		}

		cellW, cellH := gtx.Dp(CellW), gtx.Dp(CellH)
		iconPx := gtx.Dp(IconSize)
		lane := 0
		if anchor == list.Occupy {
			lane = gtx.Dp(bar.Width())
		}
		cols := gridColumns(size, pad, lane, cellW, cellH, len(visible))
		// padRow is the last row, which is the column's bottom Padding.
		const padRow = -1
		n := (len(visible) + cols - 1) / cols
		rows := make([]int, n+1)
		for i := range n {
			rows[i] = i
		}
		rows[n] = padRow

		return list.LayoutScrollbar(gtx, grid, bar, anchor, rows, func(gtx layout.Context, row int) layout.Dimensions {
			if row == padRow {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, pad)}
			}
			lead := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
			defer lead.Pop()
			for col := 0; col < cols; col++ {
				i := row*cols + col
				if i >= len(visible) {
					break
				}
				icon := visible[i]
				cell := image.Rect(col*cellW, 0, (col+1)*cellW, cellH)

				cl := clip.Rect(cell).Push(gtx.Ops)

				off := op.Offset(image.Pt(cell.Min.X+(cellW-iconPx)/2, gtx.Dp(8))).Push(gtx.Ops)
				cgtx := gtx
				cgtx.Constraints = layout.Exact(image.Pt(iconPx, iconPx))
				t.icons[icon](cgtx)
				off.Pop()

				captionRect := image.Rect(cell.Min.X, gtx.Dp(8)+iconPx+gtx.Dp(4), cell.Max.X, cellH)
				fillText(gtx, t.typ.Shaper, t.typ.Caption, captionRect, 0.5, 0.0, p.Text, IconTable[icon].Name)

				cl.Pop()
			}
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, cellH)}
		})
	}
}
