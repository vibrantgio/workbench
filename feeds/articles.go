package main

import (
	"image"
	"image/color"
	"sort"
	"strings"
	"sync/atomic"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/keyed"
	"github.com/vibrantgio/components/pagination"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/table"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/system/naming"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Model.rowsPerPage holds the live page size, which the Preferences dialog
// edits.
const defaultRowsPerPage = 10

// A short closed set makes the preference a row of buttons rather than a
// number field with a validation story.
var rowsPerPageChoices = []int{5, 10, 25}

const (
	colTitle     = 0
	colAuthor    = 1
	colPublished = 2
	colUnread    = 3
)

// The table draws its header internally and exposes no per-header
// layout.Widget hook, so the tooltip hit area is positioned by arithmetic over
// these constants.
const (
	// Both the Unread column's pinned width and the width of the tooltip's hit
	// area over its header.
	unreadColWDp = 40
	// Equal to Density.RowHeight at Comfortable, the height patterns/table draws
	// its header band at; this overlay's arithmetic is pinned to that density.
	tableHeaderHDp = 20
)

// Equal to patterns/table's own cell padding, so app-built cells sit flush
// with the table's stock geometry.
const cellPadDp = 12

// Each width holds at least cellPadDp either side of what the column has to
// show, MEASURED at 1x against the fixture and the header strings in the roles
// the table draws them in:
//
//   - Author: the longest name in the fixture, "BBC Newsroom", is 92 wide in
//     SystemFont and the "Author" header 39.
//   - Published: the date "Sep 30 2026" is 73 in SystemFont; the
//     "Published" header is 58 and the sort chevron it carries while the
//     table is sorted on it takes 10 more with half a cell pad before it,
//     74 in all.
//   - Unread: the bullet is 5 wide and so is the header that mirrors it.
//   - Title: it flexes, so what is stated is its floor — a 96 dp run of a
//     headline, which is the shortest run a title still reads as one in.
const (
	authorColWDp    = 124
	publishedColWDp = 112
	titleColMinWDp  = 2*cellPadDp + 96
)

// The list column's floor; the column opens at shell.PlatformList, which is
// wider.
const listColMinWDp = titleColMinWDp + authorColWDp + publishedColWDp + unreadColWDp

func filterAndSortArticles(all []article, feed FeedID, query string, sk table.Sort) []article {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]article, 0, len(all))
	for _, a := range all {
		if feed != "" && a.FeedID != feed {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(a.Title), q) &&
			!strings.Contains(strings.ToLower(a.Author), q) {
			continue
		}
		out = append(out, a)
	}
	switch sk.Column {
	case colTitle:
		// Titles are names, so they sort in the platform's collation, as the
		// platform's own file lists do, rather than by a byte comparison of lowered
		// strings.
		sort.SliceStable(out, func(i, j int) bool {
			if sk.Asc {
				return naming.Less(out[i].Title, out[j].Title)
			}
			return naming.Less(out[j].Title, out[i].Title)
		})
	case colPublished:
		sort.SliceStable(out, func(i, j int) bool {
			if sk.Asc {
				return out[i].Published.Before(out[j].Published)
			}
			return out[i].Published.After(out[j].Published)
		})
	}
	return out
}

// A separate pass rather than a fifth parameter to filterAndSortArticles,
// because the preference outlives the session while the query is
// per-keystroke UI state.
func unreadOnlyArticles(arts []article, unreadOnly bool) []article {
	if !unreadOnly {
		return arts
	}
	out := make([]article, 0, len(arts))
	for _, a := range arts {
		if a.Unread {
			out = append(out, a)
		}
	}
	return out
}

// It returns the [start, end) window of arts for the 1-indexed page. An
// out-of-range page returns an empty slice; the caller
// clamps its page state.
func pageSlice(arts []article, page, size int) []article {
	if page < 1 || size < 1 {
		return nil
	}
	start := (page - 1) * size
	if start >= len(arts) {
		return nil
	}
	end := start + size
	if end > len(arts) {
		end = len(arts)
	}
	return arts[start:end]
}

// The count is at least 1, so pagination always shows page 1.
func pageCountFor(arts []article, size int) int {
	if size < 1 {
		return 1
	}
	n := (len(arts) + size - 1) / size
	if n < 1 {
		return 1
	}
	return n
}

// The arrangement paints ControlBackground the list column's whole height,
// under the toolbar's share too, so the field's marks and its focus ring
// composite onto the fill they land on.
func searchFieldSurface(c tokens.PlatformColors) color.NRGBA { return c.ControlBackground }

// The table and the pager travel together because one pipeline settles both:
// the page count the pager draws is the filtered run's.
type articleSlots struct{ Rows, Pager layout.Widget }

// The recess is the one measured for a toolbar band rather than for a
// sidebar. post is a parameter so a test can drive the very field the window
// lays out and read back what it posted.
func articlesSearch(th rx.Observable[theme.Theme], post func(gtx layout.Context, msg mvu.Message)) rx.Observable[layout.Widget] {
	return input.SearchField(th, input.SearchFieldProps{
		Placeholder: "Search",
		Description: "search articles by title or author",
		Variant:     input.Chrome,
		Region:      input.Toolbar,
		Surface:     searchFieldSurface,
		OnChange: func(gtx layout.Context, s string) {
			// The reducer stores the query and resets to page 1, because narrowing the run
			// would otherwise strand the user on an out-of-range slice.
			post(gtx, SetQuery{Text: s})
		},
	})
}

// tipArb is this window's tooltip arbitration set, so that at most one tooltip
// in the window is up. bars is the platform's Show scroll bars setting.
func articlesMain(
	th rx.Observable[theme.Theme],
	selectedFeedObs rx.Observable[FeedID],
	selectedArticleObs rx.Observable[ArticleID],
	currentPageObs rx.Observable[int],
	sortObs rx.Observable[table.Sort],
	rowsPerPageObs rx.Observable[int],
	unreadOnlyObs rx.Observable[bool],
	queryObs rx.Observable[string],
	tipArb *tooltip.Arbiter,
	bars desktop.ScrollBarSetting,
) rx.Observable[articleSlots] {
	all := hardCodedArticles()

	// The table column Cell closures run outside any rx.Defer scope, so they read
	// the tokens and the shaper through this mirror on each frame.
	loadTok := mirrorTokens(th)

	// onSort reads the current sort from this cell to decide whether to flip the
	// Asc bit or start a fresh Asc on a different column.
	var sortCell atomic.Value
	sortCell.Store(table.Sort{Column: colPublished, Asc: false})
	_ = sortObs.Subscribe(rx.GoroutineContext(), func(s table.Sort, _ error, done bool) {
		if !done {
			sortCell.Store(s)
		}
	})

	// The table's Current predicate is called per visible row during layout,
	// outside any rx scope, so it reads the latest model value from this cell. The
	// row the detail pane shows must be marked, or the reader has no way back from
	// the article to its place.
	var currentCell atomic.Value
	currentCell.Store(ArticleID(""))
	_ = selectedArticleObs.Subscribe(rx.GoroutineContext(), func(id ArticleID, _ error, done bool) {
		if !done {
			currentCell.Store(id)
		}
	})

	// The Deferred lives for the program lifetime: feeds is a single-window app
	// and articlesMain is called once from feedsShellLayer, so no rx.Defer scope
	// is required.
	rowClicks := keyed.Defer(func(_ ArticleID) *widget.Clickable {
		return &widget.Clickable{}
	})

	// This asks the same way the table's own Current predicate asks, so a cell's
	// foreground and its row's fill cannot disagree.
	isCurrent := func(id ArticleID) bool {
		cur, _ := currentCell.Load().(ArticleID)
		return cur != "" && id == cur
	}
	columns := articleColumns(loadTok, isCurrent, rowClicks)

	onSort := func(gtx layout.Context, col int) {
		cur, _ := sortCell.Load().(table.Sort)
		if cur.Column == col {
			mvu.MessageOp{Message: SetSort{Sort: table.Sort{Column: col, Asc: !cur.Asc}}}.Add(gtx.Ops)
			return
		}
		mvu.MessageOp{Message: SetSort{Sort: table.Sort{Column: col, Asc: true}}}.Add(gtx.Ops)
	}

	// The reading preferences are model state, so changing one in the Preferences
	// dialog repaginates the table on the same frame with the dialog still open,
	// and the dialog needs no Save.
	filtered := rx.Map(
		rx.CombineLatest4(selectedFeedObs, queryObs, sortObs, unreadOnlyObs),
		func(t rx.Tuple4[FeedID, string, table.Sort, bool]) []article {
			return unreadOnlyArticles(filterAndSortArticles(all, t.First, t.Second, t.Third), t.Fourth)
		},
	)
	paged := rx.Map(
		rx.CombineLatest3(filtered, currentPageObs, rowsPerPageObs),
		func(t rx.Tuple3[[]article, int, int]) []article {
			return pageSlice(t.First, t.Second, t.Third)
		},
	)
	pageCountObs := rx.Map(
		rx.CombineLatest2(filtered, rowsPerPageObs),
		func(t rx.Tuple2[[]article, int]) int {
			return pageCountFor(t.First, t.Second)
		},
	)

	unreadTipObs := tooltip.Tooltip(th, unreadTipProps(tipArb))

	tableObs := table.Table(th, table.Props[article]{
		Columns: columns,
		Items:   paged,
		Sort:    sortObs,
		OnSort:  onSort,
		Current: func(a article) bool { return isCurrent(a.ID) },
		Scrollbar: func(s scrollbar.Style) scrollbar.Style {
			return scrollBarStyle(s, bars)
		},
	})
	// pagination.Props takes Page and PageCount as static ints, so the row is
	// rebuilt on each emission and the active highlight tracks model state.
	paginationObs := rx.SwitchMap(
		rx.CombineLatest2(currentPageObs, pageCountObs),
		func(t rx.Tuple2[int, int]) rx.Observable[layout.Widget] {
			return pagination.Pagination(th, pagination.Props{
				Page:      t.First,
				PageCount: t.Second,
				OnSelect:  func(gtx layout.Context, p int) { mvu.MessageOp{Message: SetPage{Page: p}}.Add(gtx.Ops) },
			})
		},
	)

	return rx.Map(
		rx.CombineLatest3(tableObs, paginationObs, unreadTipObs),
		func(t rx.Tuple3[layout.Widget, layout.Widget, layout.Widget]) articleSlots {
			return articleSlots{
				Rows:  overlayUnreadTooltip(t.First, t.Third),
				Pager: pagerRow(t.Second),
			}
		},
	)
}

// The hairline above the row is the column's, drawn by the arrangement, so
// nothing is drawn here but the row.
func pagerRow(pag layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{
			Left: unit.Dp(cellPadDp), Right: unit.Dp(cellPadDp),
			Top: unit.Dp(8), Bottom: unit.Dp(8),
		}.Layout(gtx, pag)
	}
}

// current says that patterns/table filled the row with the platform's
// selection colour. A cell that always drew the ordinary label would put dark
// text on that fill.
func themedTextCell(tok themeTokens, s string, current bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		padH := gtx.Dp(unit.Dp(cellPadDp))
		labelMaxW := size.X - 2*padH
		if labelMaxW <= 0 {
			return layout.Dimensions{Size: size}
		}
		labelGtx := gtx
		labelGtx.Constraints.Min = image.Point{}
		labelGtx.Constraints.Max.X = labelMaxW
		labelGtx.Constraints.Max.Y = size.Y

		mLabel := op.Record(gtx.Ops)
		labelDims := typeset.Text(labelGtx, tok.shaper, s, tok.typ.SystemFont, cellForeground(tok.col, current), 1)
		labelCall := mLabel.Stop()

		offY := (size.Y - labelDims.Size.Y) / 2
		if offY < 0 {
			offY = 0
		}
		st := op.Offset(image.Pt(padH, offY)).Push(gtx.Ops)
		labelCall.Add(gtx.Ops)
		st.Pop()
		return layout.Dimensions{Size: size}
	}
}

func cellForeground(c tokens.PlatformColors, current bool) color.NRGBA {
	if current {
		return vgcolor.Flatten(c.AlternateSelectedControlText, c.SelectedContentBackground)
	}
	return vgcolor.Flatten(c.Label, c.ControlBackground)
}

// Title hosts the per-row click registration, because patterns/table has no
// whole-row click affordance.
func articleColumns(
	loadTok func() themeTokens,
	isCurrent func(ArticleID) bool,
	rowClicks *keyed.Deferred[ArticleID, *widget.Clickable],
) []table.Column[article] {
	cellText := func(get func(a article) string) func(article) layout.Widget {
		return func(a article) layout.Widget {
			s := get(a)
			id := a.ID
			return func(gtx layout.Context) layout.Dimensions {
				return themedTextCell(loadTok(), s, isCurrent(id))(gtx)
			}
		}
	}
	titleCell := func(a article) layout.Widget {
		click := rowClicks.For(a.ID)
		return func(gtx layout.Context) layout.Dimensions {
			if click.Clicked(gtx) {
				mvu.MessageOp{Message: SelectArticle{Article: a.ID}}.Add(gtx.Ops)
			}
			body := themedTextCell(loadTok(), a.Title, isCurrent(a.ID))
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(a.Title).Add(gtx.Ops)
				semantic.EnabledOp(true).Add(gtx.Ops)
				dims := body(gtx)
				pointershape.OverSize(gtx.Ops, dims.Size, pointer.CursorPointer)
				return dims
			})
		}
	}
	return []table.Column[article]{
		{Header: "Title", Sortable: true, Cell: titleCell},
		{Header: "Author", Width: unit.Dp(authorColWDp), Cell: cellText(func(a article) string { return a.Author })},
		{Header: "Published", Width: unit.Dp(publishedColWDp), Sortable: true, Cell: cellText(func(a article) string {
			return a.Published.Format("Jan 2 2006")
		})},
		// The hover tooltip over this header names the icon-only column.
		{Header: "•", Width: unit.Dp(unreadColWDp), Cell: cellText(func(a article) string {
			if a.Unread {
				return "•"
			}
			return ""
		})},
	}
}

// The headless hover test builds its tooltip from these same props.
func unreadTipProps(arb *tooltip.Arbiter) tooltip.Props {
	return tooltip.Props{
		Text:          "Unread",
		Placement:     tooltip.Bottom,
		Arbiter:       arb,
		AvailableRoom: attachment.AvailableRoom,
		Trigger: func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		},
	}
}

// Positioning is arithmetic over unreadColWDp and tableHeaderHDp because
// patterns/table exposes no per-header layout.Widget slot. The available room
// is moved by the region's offset, so the surface is placed against the
// window's edges and not against the region's.
func overlayUnreadTooltip(table, tip layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		dims := table(gtx)
		w := gtx.Dp(unit.Dp(unreadColWDp))
		h := gtx.Dp(unit.Dp(tableHeaderHDp))
		if w > dims.Size.X {
			w = dims.Size.X
		}
		if h > dims.Size.Y {
			h = dims.Size.Y
		}
		off := image.Pt(dims.Size.X-w, 0)
		st := op.Offset(off).Push(gtx.Ops)
		tipGtx := attachment.AvailableRoomAt(gtx, off)
		tipGtx.Constraints = layout.Exact(image.Pt(w, h))
		tip(tipGtx)
		st.Pop()
		return dims
	}
}
