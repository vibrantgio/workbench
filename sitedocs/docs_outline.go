package main

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/sidebar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// The tree column is wide because the guide's ## titles are full sentences;
// a one-line row truncates what still does not fit.
const (
	docsOutlineWidthDp   = 300
	docsOutlineRowHDp    = sidebar.RowHeight
	docsOutlineInsetDp   = 8  // shared horizontal inset: row fills sit on it
	docsOutlineMarkDp    = 12 // the disclosure mark's own square
	docsOutlineMarkColDp = 20 // fixed column holding it, so titles align
	// MEASURED, preview-toc-{light,dark}.png, the reference's table of
	// contents, "the nesting": the chevron covers x 23–30 and the title
	// starts at x=35, so the chevron's centre stands 8 before the title.
	docsOutlineMarkLeadDp = 8
	docsOutlineIndentDp   = 14 // additional inset for ### children
	docsOutlineTopPadDp   = 8
)

// selected is -1 when no heading block is selected.
type outlineState struct {
	open     map[int]bool
	selected int
}

type outlineRow struct {
	Title       string
	Block       int  // heading block index in the parsed document
	Top         int  // index of the owning ## entry
	Child       bool // a ### row
	HasChildren bool // ## rows only: has a disclosure triangle
	Open        bool // ## rows only: the fold is open
}

func outlineRows(entries []outlineEntry, open map[int]bool) []outlineRow {
	var out []outlineRow
	for i, e := range entries {
		isOpen := open[i]
		out = append(out, outlineRow{
			Title:       e.Title,
			Block:       e.Block,
			Top:         i,
			HasChildren: len(e.Children) > 0,
			Open:        isOpen && len(e.Children) > 0,
		})
		if !isOpen {
			continue
		}
		for _, c := range e.Children {
			out = append(out, outlineRow{Title: c.Title, Block: c.Block, Top: i, Child: true})
		}
	}
	return out
}

// Allocated once at subscription scope so clicks and scroll survive
// re-emissions. Rows come and go with disclosure, so clickables are keyed by
// identity (the heading's block index for row activation, the ## entry index
// for the triangles), never by visible position.
type outlineView struct {
	entries    []outlineEntry
	scrollTo   func(int)
	list       layout.List
	rowClicks  map[int]*widget.Clickable
	discClicks map[int]*widget.Clickable
}

func newOutlineView(entries []outlineEntry, scrollTo func(int)) *outlineView {
	return &outlineView{
		entries:    entries,
		scrollTo:   scrollTo,
		list:       layout.List{Axis: layout.Vertical},
		rowClicks:  map[int]*widget.Clickable{},
		discClicks: map[int]*widget.Clickable{},
	}
}

func ensureClick(m map[int]*widget.Clickable, key int) *widget.Clickable {
	c := m[key]
	if c == nil {
		c = &widget.Clickable{}
		m[key] = c
	}
	return c
}

// The column is an outline rail, which on this platform is a sidebar, so it
// is drawn in the chrome material. In the light appearance that chrome
// material is the content's own white exactly, so the seam along the rail's
// trailing edge is the whole of what parts the rail from the document there.
func (v *outlineView) layout(gtx layout.Context, st outlineState, tok themeTokens) layout.Dimensions {
	w := gtx.Dp(unit.Dp(docsOutlineWidthDp))
	if w > gtx.Constraints.Max.X {
		w = gtx.Constraints.Max.X
	}
	size := image.Pt(w, gtx.Constraints.Max.Y)
	paintOutlineRail(gtx, size, tok.col)
	gtx = typeset.WithFill(gtx, tok.col.SidebarMaterial)

	rows := outlineRows(v.entries, st.open)
	pad := gtx.Dp(unit.Dp(docsOutlineTopPadDp))
	defer op.Offset(image.Pt(0, pad)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-pad, 0)))
	v.list.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return v.row(gtx, rows[i], st, tok)
	})
	return layout.Dimensions{Size: size}
}

func paintOutlineRail(gtx layout.Context, size image.Point, col tokens.PlatformColors) {
	paint.FillShape(gtx.Ops, col.SidebarMaterial, clip.Rect{Max: size}.Op())
	// Two flush regions, so the one drawn first says where it ends: the
	// platform's seam, laid on the chrome material it is drawn inside.
	hair := max(gtx.Dp(unit.Dp(1)), 1)
	paint.FillShape(gtx.Ops, vgcolor.Flatten(col.Separator, col.SidebarMaterial), clip.Rect{
		Min: image.Pt(size.X-hair, 0), Max: size,
	}.Op())
}

const outlineEmptyLine = "No Headings"

// The line is set in the style of the column's top-level rows, because it
// is drawn in place of those rows.
func drawOutlineUnavailable(gtx layout.Context, tok themeTokens) layout.Dimensions {
	w := min(gtx.Dp(unit.Dp(docsOutlineWidthDp)), gtx.Constraints.Max.X)
	size := image.Pt(w, gtx.Constraints.Max.Y)
	paintOutlineRail(gtx, size, tok.col)
	gtx.Constraints = layout.Exact(size)
	shell.EmptyState(gtx, tok.shaper, tok.col, tok.typ, tok.col.SidebarMaterial, shell.EmptyStateProps{
		Line:      outlineEmptyLine,
		LineStyle: outlineRowStyle(tok.typ),
	})
	return layout.Dimensions{Size: size}
}

// A ## row and a ### row are both a sidebar's row text.
func outlineRowStyle(typ tokens.Typography) tokens.TextStyle {
	return typ.SystemFont
}

func (v *outlineView) row(gtx layout.Context, row outlineRow, st outlineState, tok themeTokens) layout.Dimensions {
	rowH := gtx.Dp(docsOutlineRowHDp)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowH))
	size := gtx.Constraints.Max

	click := ensureClick(v.rowClicks, row.Block)
	if click.Clicked(gtx) {
		if v.scrollTo != nil {
			v.scrollTo(row.Block)
		}
		mvu.MessageOp{Message: SelectHeading{Block: row.Block}}.Add(gtx.Ops)
	}

	// The pill is the sidebar pattern's — its inset, its corner and its two
	// colours — so a rail in this window is a rail on this platform. The
	// window drawing it is the frontmost one, so the selected row is drawn in the
	// emphasized fill.
	surface := tok.col.SidebarMaterial
	if st.selected == row.Block {
		sidebar.PaintSelection(gtx, size, tok.col, false)
		surface = sidebar.SelectionFill(tok.col, false)
	}
	gtx = typeset.WithFill(gtx, surface)

	indent := float32(docsOutlineInsetDp)
	if row.Child {
		indent += docsOutlineIndentDp
	}
	style := outlineRowStyle(tok.typ)

	title := tok.col.Label
	discloseMark := tok.col.SecondaryLabel
	if st.selected == row.Block {
		title = sidebar.SelectionLabel(tok.col, false)
		discloseMark = title
	}
	title = vgcolor.Flatten(title, surface)
	discloseMark = vgcolor.Flatten(discloseMark, surface)

	children := []layout.FlexChild{
		layout.Rigid(hSpacer(indent)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			// The mark column is held whether or not the row has a
			// triangle, so titles align per level.
			col := gtx.Dp(unit.Dp(docsOutlineMarkColDp))
			mark := gtx.Dp(unit.Dp(docsOutlineMarkDp))
			if !row.Child && row.HasChildren {
				disc := ensureClick(v.discClicks, row.Top)
				if disc.Clicked(gtx) {
					mvu.MessageOp{Message: ToggleOutline{Idx: row.Top}}.Add(gtx.Ops)
				}
				dgtx := gtx
				dgtx.Constraints = layout.Exact(image.Pt(col, mark))
				return disc.Layout(dgtx, func(gtx layout.Context) layout.Dimensions {
					semantic.LabelOp("disclose " + row.Title).Add(gtx.Ops)
					semantic.EnabledOp(true).Add(gtx.Ops)
					pointershape.OverSize(gtx.Ops, image.Pt(col, mark), pointer.CursorPointer)
					x := max(col-gtx.Dp(docsOutlineMarkLeadDp)-mark/2, 0)
					stk := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
					drawOutlineDisclosure(gtx, row.Open, unit.Dp(docsOutlineMarkDp), discloseMark)
					stk.Pop()
					return layout.Dimensions{Size: image.Pt(col, mark)}
				})
			}
			return layout.Dimensions{Size: image.Pt(col, mark)}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(gtx.Constraints.Max)
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(row.Title).Add(gtx.Ops)
				semantic.EnabledOp(true).Add(gtx.Ops)
				// The row's constraints are exact here, so the one line
				// centres in the row's own height.
				dims := typeset.Text(gtx, tok.shaper, row.Title, style, title, 1)
				pointershape.OverSize(gtx.Ops, dims.Size, pointer.CursorPointer)
				return dims
			})
		}),
		layout.Rigid(hSpacer(docsOutlineInsetDp)),
	}
	layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	return layout.Dimensions{Size: size}
}

func hSpacer(dp float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(unit.Dp(dp)), 0)}
	}
}

func drawOutlineDisclosure(gtx layout.Context, open bool, sizeDp unit.Dp, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(sizeDp)
	name := icons.ChevronRight
	if open {
		name = icons.ChevronDown
	}
	if mark := icons.Mark(name); mark != nil {
		mark(gtx, px, c)
	}
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// Combining the state stream with the token streams keeps the returned layer
// re-emitting on both model and theme changes, which is what drives
// theme/window's Invalidate and the same-frame repaint after a click.
func docsOutline(
	th rx.Observable[theme.Theme],
	entries []outlineEntry,
	stateObs rx.Observable[outlineState],
	scrollTo func(int),
) rx.Observable[layout.Widget] {
	v := newOutlineView(entries, scrollTo)
	colObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] { return t.Platform })
	typObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Typography] { return t.Typography })
	tokensObs := rx.CombineLatest2(colObs, typObs)
	full := rx.CombineLatest2(stateObs, tokensObs)
	return rx.Map(full, func(t rx.Tuple2[outlineState, rx.Tuple2[tokens.PlatformColors, tokens.Typography]]) layout.Widget {
		st := t.First
		typ := t.Second.Second
		tok := themeTokens{col: t.Second.First, typ: typ, shaper: typ.Shaper()}
		return func(gtx layout.Context) layout.Dimensions {
			return v.layout(gtx, st, tok)
		}
	})
}

// Goldens and review captures use this static counterpart of the page. The
// scroll bar setting is stated here as the overlay bar, which a resting frame
// holds nothing of, so the same bytes come out on any machine whatever its
// reader asked for.
//
// query is the search field's text. An empty query marks nothing.
func renderDocsPage(
	shaper *text.Shaper,
	source []byte,
	st outlineState,
	colors tokens.PlatformColors,
	typo tokens.Typography,
	query string,
) layout.Widget {
	blocks := markdown.Parse(source)
	// A selected heading means the reader is there: the static render
	// seats the document at that block (NewDocumentAt), so tree selection
	// and document position agree the way they do after a live click.
	var doc *markdown.Document
	if st.selected >= 0 {
		doc = markdown.NewDocumentAt(blocks, st.selected)
	} else {
		doc = markdown.NewDocument(blocks)
	}
	v := newOutlineView(guideOutline(blocks), doc.ScrollToBlock)
	tok := themeTokens{col: colors, typ: typo, shaper: shaper}
	style := docsMarkdownStyle(colors, typo)
	bar := columnBar(colors, desktop.ScrollBarsWhenScrolling)
	if query != "" {
		doc.Find(query, 0)
		bar = track(bar, doc, 0)
	}
	column := func(gtx layout.Context) layout.Dimensions {
		return drawGuideDoc(gtx, doc, shaper, style, bar)
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.layout(gtx, st, tok)
			}),
			layout.Flexed(1, column),
		)
	}
}
