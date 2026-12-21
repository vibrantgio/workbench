package main

import (
	"image"
	"image/color"
	"sort"
	"strconv"
	"sync/atomic"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/keyed"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/components/toast"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/notifications"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/popover"
	patsidebar "github.com/vibrantgio/patterns/sidebar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/system/naming"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// The rail claims the pane plus the margin of the window's own plane on its
// leading side. The pane's own width is patsidebar.ExpandedWidth and not a
// number of this application's: patterns/sidebar took the reading and owns it.
const (
	feedsPaneColumnDp = pane.MarginDp + patsidebar.ExpandedWidth
	trashColWDp       = 24 // trailing trash-icon hit area, hover-revealed
)

// A row keeps this air between the end of its name and whatever stands at its
// trailing end, so a long name never runs into the count.
const feedsRowTailGapDp = 8

// The order is the one the platform's file browser sorts names in, so a feed
// added during the session stands where its name puts it rather than at the
// end of its group.
func sortRailEntries(groups []feedGroup) {
	for gi := range groups {
		entries := groups[gi].Entries
		sort.SliceStable(entries, func(i, j int) bool {
			return naming.Less(entries[i].Title, entries[j].Title)
		})
	}
}

func feedsSidebar(
	th rx.Observable[theme.Theme],
	openSectionsObs rx.Observable[map[int]bool],
	feedsObs rx.Observable[[]feedGroup],
	selectedFeedObs rx.Observable[FeedID],
	confirmDeleteObs rx.Observable[FeedID],
	popArb *popover.Arbiter,
	post func(layout.Context, mvu.Message),
	bars desktop.ScrollBarSetting,
) rx.Observable[layout.Widget] {
	// The set of groups (titles, count) never changes; only their Entries do.
	groups := hardCodedGroups()
	sectionCells := make([]atomic.Value, len(groups))
	for i := range sectionCells {
		sectionCells[i].Store(groups[i].Entries)
	}

	// A section's rows are a static layout.Widget slot, so they cannot be
	// handed the selection in-band; they read it from this cell at frame time.
	// The cell is written in the fold below, before the emitted layout.Widget
	// can be laid out, so no frame paints last selection's pill.
	var selectedCell atomic.Value
	selectedCell.Store(FeedID(""))
	loadSelected := func() FeedID {
		id, _ := selectedCell.Load().(FeedID)
		return id
	}

	// The open delete-confirm is the model's, so the frame that takes the
	// trash click posts a message and the frame the loop then asks for reads
	// the answer here.
	var confirmCell atomic.Value
	confirmCell.Store(FeedID(""))
	loadConfirming := func() FeedID {
		id, _ := confirmCell.Load().(FeedID)
		return id
	}

	// The keyboard is allocated once per subscription and read on every frame:
	// this function body is the window.
	keys := newRailKeys()

	sections := make([]railSection, len(groups))
	for i, g := range groups {
		cell := &sectionCells[i]
		sections[i] = railSection{
			Title: g.Title,
			Rows: feedEntryRows(th, func() []feedEntry {
				if e, ok := cell.Load().([]feedEntry); ok {
					return e
				}
				return nil
			}, loadSelected, loadConfirming, keys, popArb, post),
		}
	}

	// The section count never changes, so a plain slice of heading click
	// targets is stable across every emission.
	headings := make([]gesture.Click, len(groups))

	railScroll := list.NewState()

	colorsObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	typObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Typography] {
		return t.Typography
	})
	// rx.CombineLatest5 takes five streams, and this rail has six, so the two
	// rail selections travel as one.
	railObs := rx.CombineLatest2(selectedFeedObs, confirmDeleteObs)
	return rx.Map(
		rx.CombineLatest5(openSectionsObs, feedsObs, colorsObs, railObs, typObs),
		func(n rx.Tuple5[map[int]bool, []feedGroup, tokens.PlatformColors, rx.Tuple2[FeedID, FeedID], tokens.Typography]) layout.Widget {
			open, feeds, c, typ := n.First, n.Second, n.Third, n.Fifth
			listing := n.Fourth.First
			selectedCell.Store(listing)
			confirmCell.Store(n.Fourth.Second)
			for i := range sectionCells {
				if i < len(feeds) {
					sectionCells[i].Store(feeds[i].Entries)
				} else {
					sectionCells[i].Store([]feedEntry(nil))
				}
			}
			kb := railKeyboard{Keys: keys, Rows: railRowRun(len(sections), feeds, open), Listing: listing}
			return func(gtx layout.Context) layout.Dimensions {
				return drawRailColumn(gtx, c, typ, bars, sections, headings, open, railScroll, kb)
			}
		},
	)
}

type railSection struct {
	Title string
	Rows  railRowSet
}

type railRowSet struct {
	Count func() int
	Row   func(gtx layout.Context, i int) layout.Dimensions
	Drain func(gtx layout.Context)
}

type railRow struct {
	Section int
	// The index counts within the row's section, which is railBlock's own
	// convention for the blocks the column scrolls.
	Index int
	ID    FeedID
}

// sections is how many sections the rail draws.
func railRowRun(sections int, feeds []feedGroup, open map[int]bool) []railRow {
	run := make([]railRow, 0, len(feeds))
	for i := range sections {
		if !open[i] || i >= len(feeds) {
			continue
		}
		for j, e := range feeds[i].Entries {
			run = append(run, railRow{Section: i, Index: j, ID: e.ID})
		}
	}
	return run
}

// Keys lives as long as the window, Rows is rebuilt on every emission, and
// Listing is where a reader who has not moved the keys yet starts from.
type railKeyboard struct {
	Keys    *railKeys
	Rows    []railRow
	Listing FeedID
}

type railAnswer struct {
	Feed FeedID
	// Opened says Feed carries a feed to open.
	Opened bool
	// Section is the section a key collapsed, -1 when no key touched one.
	Section int
}

// One tag for the rail, never one per row: a row that a collapsed section does
// not draw has no tag to focus, so per-row tags can only ever reach what is on
// screen. The cursor is the feed itself rather than a position, so collapsing
// a section, adding a feed or deleting one never leaves it on a row the reader
// did not walk to; the empty feed is the cursor of a rail the keys have not
// landed on.
type railKeys struct {
	// The field holds a byte because a zero-size field can share an address
	// with its neighbour, which would break tag identity.
	tag    struct{ _ byte }
	cursor FeedID
	// The column scrolls the row into view only when the last update walked
	// the cursor. A wheel is otherwise left alone.
	moved bool
}

func newRailKeys() *railKeys { return &railKeys{} }

func (k *railKeys) Focus() event.Tag { return &k.tag }

// The column does not move: the row was visible enough to be clicked.
func (k *railKeys) Select(id FeedID) { k.cursor = id }

// When the run no longer holds the cursor's row, the cursor goes to the feed
// the table is listing: a reader who puts the keys on the rail without having
// moved them starts from the feed in front of them.
func (k *railKeys) settle(rows []railRow, listing FeedID) {
	if runIndex(rows, k.cursor) >= 0 {
		return
	}
	if runIndex(rows, listing) >= 0 {
		k.cursor = listing
		return
	}
	k.cursor = ""
}

func (k *railKeys) step(id FeedID) {
	if id != k.cursor {
		k.moved = true
	}
	k.cursor = id
}

// Nothing wraps, as nothing wraps in a platform list. A section's disclosure
// is model state and opening a feed is the caller's semantics, so both are
// answered here rather than acted on.
func (k *railKeys) update(gtx layout.Context, rows []railRow, listing FeedID) railAnswer {
	k.settle(rows, listing)
	k.moved = false
	tag := k.Focus()
	answer := railAnswer{Section: -1}
	// A flipped disclosure leaves a run this frame does not have, so one
	// disclosure a frame is all the outline keys can honestly answer: a
	// second would be answered against the run the first replaced.
	folded := false
	for {
		e, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameLeftArrow},
			key.Filter{Focus: tag, Name: key.NameHome},
			key.Filter{Focus: tag, Name: key.NameEnd},
			key.Filter{Focus: tag, Name: key.NameReturn},
			key.Filter{Focus: tag, Name: key.NameEnter},
		)
		if !ok {
			return answer
		}
		ke, isKey := e.(key.Event)
		if !isKey || ke.State != key.Press || len(rows) == 0 {
			continue
		}
		at := runIndex(rows, k.cursor)
		switch ke.Name {
		case key.NameUpArrow:
			switch {
			case at < 0:
				at = len(rows) - 1
			case at > 0:
				at--
			}
		case key.NameDownArrow:
			switch {
			case at < 0:
				at = 0
			case at < len(rows)-1:
				at++
			}
		case key.NameHome:
			at = 0
		case key.NameEnd:
			at = len(rows) - 1
		case key.NameLeftArrow:
			if at < 0 || folded {
				continue
			}
			answer.Section, folded = rows[at].Section, true
			k.step(railLanding(rows, rows[at].Section))
			continue
		case key.NameReturn, key.NameEnter:
			if at < 0 {
				continue
			}
			answer.Feed, answer.Opened = rows[at].ID, true
			continue
		default:
			continue
		}
		k.step(rows[at].ID)
	}
}

// A rail whose only rows were that section's leaves the cursor nowhere, which
// is the empty feed.
func railLanding(rows []railRow, section int) FeedID {
	for i, r := range rows {
		if r.Section != section {
			continue
		}
		if i > 0 {
			return rows[i-1].ID
		}
		for _, below := range rows[i:] {
			if below.Section != section {
				return below.ID
			}
		}
		return ""
	}
	return ""
}

// The result is -1 when the run does not hold the feed; the empty feed stands
// nowhere.
func runIndex(rows []railRow, id FeedID) int {
	if id == "" {
		return -1
	}
	for i, r := range rows {
		if r.ID == id {
			return i
		}
	}
	return -1
}

// The strip above this column, cut to clear the window's control buttons, is
// the arrangement's and is already taken off what this function is handed: the
// buttons it clears do not move when the reader scrolls. The sections scroll
// because a rail with every section open is taller than the window it stands
// in, and a column whose foot never comes into view has entries the reader
// cannot open.
func drawRailColumn(
	gtx layout.Context,
	colors tokens.PlatformColors,
	typ tokens.Typography,
	bars desktop.ScrollBarSetting,
	sections []railSection,
	headings []gesture.Click,
	open map[int]bool,
	scroll *list.State,
	kb railKeyboard,
) layout.Dimensions {
	size := gtx.Constraints.Max
	// Every heading answers its click here rather than inside the scroll
	// area: a section scrolled out of view lays out no block at all, and a
	// click it has already taken would be dropped with it.
	for i := range headings {
		for {
			e, ok := headings[i].Update(gtx.Source)
			if !ok {
				break
			}
			if e.Kind == gesture.KindClick {
				mvu.MessageOp{Message: ToggleSection{Idx: i}}.Add(gtx.Ops)
			}
		}
	}
	// The rail's own keys are drained here as well: a row scrolled out of view
	// is not laid out, and the keys are the rail's and not any one row's.
	answer := kb.Keys.update(gtx, kb.Rows, kb.Listing)
	if answer.Opened {
		mvu.MessageOp{Message: SelectFeed{Feed: answer.Feed}}.Add(gtx.Ops)
	}
	if answer.Section >= 0 {
		mvu.MessageOp{Message: ToggleSection{Idx: answer.Section}}.Add(gtx.Ops)
	}
	// Every row's click is drained here too: a row the column scrolled past
	// lays out nothing this frame, and a click it took before it went would be
	// dropped with it.
	for i := range sections {
		if sections[i].Rows.Drain != nil {
			sections[i].Rows.Drain(gtx)
		}
	}
	if size.Y <= 0 {
		return layout.Dimensions{Size: size}
	}
	headH := gtx.Dp(patsidebar.SectionHeight)
	blocks := railBlocks(sections, open)
	// The bar is drawn over the pane's own fill, which is what shows through a
	// fading thumb.
	bar := scrollBarStyle(scrollbar.FromTokens(colors, pane.Surface(colors)), bars)

	gtx = typeset.WithFill(gtx, pane.Surface(colors))
	cgtx := gtx
	cgtx.Constraints = layout.Exact(size)
	// The rail's focus target is registered under the rows so a row's own
	// pointer target keeps priority over it.
	area := clip.Rect{Max: cgtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, kb.Keys.Focus())
	area.Pop()
	if kb.Keys.moved {
		if at, ok := railRowBlock(blocks, kb.Rows, kb.Keys.cursor); ok {
			scroll.Reveal(at)
		}
	}
	list.LayoutScrollbar(cgtx, scroll, bar, list.AnchorFor(bar), blocks,
		func(gtx layout.Context, b railBlock) layout.Dimensions {
			if b.Row >= 0 {
				if sections[b.Section].Rows.Row == nil {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				return sections[b.Section].Rows.Row(gtx, b.Row)
			}
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, headH))
			return drawRailHeading(gtx, colors, typ, sections[b.Section].Title,
				open[b.Section], &headings[b.Section])
		})
	return layout.Dimensions{Size: size}
}

// A row is a block of its own because the column scrolls by blocks: a block
// holding a section's whole run brings the section's head into view when the
// cursor walks to a row at its foot, which is a row the reader cannot see.
type railBlock struct {
	Section int
	// Row is where in its section the row stands, or -1 when the block is
	// the section's heading.
	Row int
}

func railBlocks(sections []railSection, open map[int]bool) []railBlock {
	blocks := make([]railBlock, 0, 2*len(sections))
	for i := range sections {
		blocks = append(blocks, railBlock{Section: i, Row: -1})
		if !open[i] || sections[i].Rows.Count == nil {
			continue
		}
		for r := range sections[i].Rows.Count() {
			blocks = append(blocks, railBlock{Section: i, Row: r})
		}
	}
	return blocks
}

// The bool says whether the column holds the cursor's row at all.
func railRowBlock(blocks []railBlock, rows []railRow, cursor FeedID) (int, bool) {
	at := runIndex(rows, cursor)
	if at < 0 {
		return 0, false
	}
	row := rows[at]
	for i, b := range blocks {
		if b.Row == row.Index && b.Section == row.Section {
			return i, true
		}
	}
	return 0, false
}

// The whole block answers the click, because a heading and the control that
// collapses it are one thing. Its target is a pointer gesture like a row's, so
// the rail stays one focus target and Tab steps past the whole column rather
// than through its headings.
func drawRailHeading(
	gtx layout.Context,
	colors tokens.PlatformColors,
	typ tokens.Typography,
	title string,
	open bool,
	click *gesture.Click,
) layout.Dimensions {
	size := gtx.Constraints.Max
	fg := vgcolor.Flatten(patsidebar.SectionForeground(colors), pane.Surface(colors))
	mark := patsidebar.PaintDisclosure(gtx, open, size,
		vgcolor.Flatten(patsidebar.DisclosureForeground(colors), pane.Surface(colors)))
	room := size.X - mark.Size.X
	if room < 0 {
		room = 0
	}
	patsidebar.PaintSection(gtx, typ.Shaper(), title, patsidebar.SectionStyle(typ),
		image.Pt(room, size.Y), fg)
	patsidebar.RowTarget(gtx, click, size, title)
	return layout.Dimensions{Size: size}
}

// entriesFn yields the section's current entries each frame. Per-entry view
// state is keyed by FeedID so add and delete never re-bind state to the wrong
// row; which row's confirm stands open is the model's, read through
// confirmingFn at frame time.
func feedEntryRows(
	th rx.Observable[theme.Theme],
	entriesFn func() []feedEntry,
	selectedFn func() FeedID,
	confirmingFn func() FeedID,
	keys *railKeys,
	popArb *popover.Arbiter,
	post func(layout.Context, mvu.Message),
) railRowSet {
	loadTok := mirrorTokens(th)

	rowClicks := keyed.Defer(func(FeedID) *gesture.Click { return &gesture.Click{} })
	trashClicks := keyed.Defer(func(FeedID) *widget.Clickable { return &widget.Clickable{} })
	confirmClicks := keyed.Defer(func(FeedID) *widget.Clickable { return &widget.Clickable{} })
	// gesture.Hover only filters Enter and Leave, never Press, so it does not
	// swallow the select press the way a full-row widget.Clickable would.
	hovers := keyed.Defer(func(FeedID) *gesture.Hover { return &gesture.Hover{} })
	// The popovers share this window's Arbiter, so opening one row's confirm
	// dismisses whichever row had it open.
	popovers := keyed.Defer(func(id FeedID) *deleteConfirm {
		return newDeleteConfirm(th, id, confirmingFn, trashClicks.For(id), confirmClicks.For(id), popArb, post)
	})

	return railRowSet{
		Count: func() int { return len(entriesFn()) },
		Drain: func(gtx layout.Context) {
			for _, e := range entriesFn() {
				rc := rowClicks.For(e.ID)
				for {
					ev, ok := rc.Update(gtx.Source)
					if !ok {
						break
					}
					if ev.Kind != gesture.KindClick {
						continue
					}
					keys.Select(e.ID)
					// A row's target is a pointer gesture and takes no
					// keyboard of its own, so the click asks for the rail's.
					gtx.Execute(key.FocusCmd{Tag: keys.Focus()})
					mvu.MessageOp{Message: SelectFeed{Feed: e.ID}}.Add(gtx.Ops)
				}
			}
		},
		Row: func(gtx layout.Context, i int) layout.Dimensions {
			entries := entriesFn()
			rowH := gtx.Dp(patsidebar.RowHeight)
			if i < 0 || i >= len(entries) {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}
			e := entries[i]
			// The rail is one focus target, so its own tag is the whole answer
			// to which of the two pills a row has.
			onCursor := gtx.Focused(keys.Focus()) && e.ID == keys.cursor
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowH))
			return drawFeedEntryRow(gtx, loadTok(), e, e.ID == selectedFn() || onCursor, !onCursor,
				rowClicks.For(e.ID), hovers.For(e.ID), popovers.For(e.ID), confirmingFn() == e.ID,
				gtx.Dp(unit.Dp(trashColWDp)))
		},
	}
}

func drawFeedEntryRow(
	gtx layout.Context,
	tok themeTokens,
	e feedEntry,
	filled bool,
	unemphasized bool,
	click *gesture.Click,
	hover *gesture.Hover,
	dc *deleteConfirm,
	confirming bool,
	trashW int,
) layout.Dimensions {
	size := gtx.Constraints.Max

	// Register the hover area first so it sits under the title and trash
	// content. The icon paints only while hovered, or while its confirm
	// popover is open, so the popover never floats over an un-hovered row.
	hovered := hover.Update(gtx.Source) || confirming
	hoverClip := clip.Rect{Max: size}.Push(gtx.Ops)
	hover.Add(gtx.Ops)
	hoverClip.Pop()

	surface := tok.col.SidebarMaterial
	if filled {
		patsidebar.PaintSelection(gtx, size, tok.col, unemphasized)
		surface = patsidebar.SelectionFill(tok.col, unemphasized)
	}
	gtx = typeset.WithFill(gtx, surface)

	// The row's parts stand in the rail's own columns, measured off the
	// platform's pane, not against the pill.
	drawFeedSymbol(gtx, size,
		vgcolor.Flatten(patsidebar.SymbolForeground(tok.col, filled, unemphasized), surface))

	trail := gtx.Dp(patsidebar.CountInset)
	tailW := 0
	switch {
	case hovered:
		trX := size.X - trail - trashW
		if trX < 0 {
			trX = 0
		}
		trStk := op.Offset(image.Pt(trX, 0)).Push(gtx.Ops)
		trGtx := gtx
		trGtx.Constraints = layout.Exact(image.Pt(trashW, size.Y))
		dc.layout(trGtx, true)
		trStk.Pop()
		tailW = trashW
	case e.Unread > 0:
		tailW = patsidebar.PaintCount(gtx, tok.shaper, strconv.Itoa(e.Unread),
			tok.typ.SystemFont, size,
			vgcolor.Flatten(patsidebar.CountForeground(tok.col, filled, unemphasized), surface))
	}

	// The SelectFeed click target runs from the row's leading edge, so the
	// symbol is part of what the reader clicks.
	gap := 0
	if tailW > 0 {
		gap = gtx.Dp(unit.Dp(feedsRowTailGapDp))
	}
	labelW := size.X - trail - tailW - gap
	if labelW < 0 {
		labelW = 0
	}
	labelGtx := gtx
	labelGtx.Constraints = layout.Exact(image.Pt(labelW, size.Y))
	drawFeedEntry(labelGtx, tok, e.Title, filled, unemphasized, click)

	return layout.Dimensions{Size: size}
}

// The mark is the document: the icon set holds no mark that says a feed, and a
// feed is one piece of content this window lists, the way a note is.
func drawFeedSymbol(gtx layout.Context, size image.Point, fg color.NRGBA) {
	// The rail's own painter fills the square with the mark, which is what
	// brings it out at the platform's own weight beside the name.
	patsidebar.PaintSymbol(gtx, icons.Mark(icons.Document), size, fg)
}

// On the open feed the foreground is the one the platform pairs with the
// selection pill. Both foregrounds are flattened onto the fill they land on.
func feedRowForeground(c tokens.PlatformColors, selected, unemphasized bool) color.NRGBA {
	if selected {
		return vgcolor.Flatten(patsidebar.SelectionLabel(c, unemphasized), patsidebar.SelectionFill(c, unemphasized))
	}
	return vgcolor.Flatten(c.Label, c.SidebarMaterial)
}

func drawFeedEntry(
	gtx layout.Context,
	tok themeTokens,
	title string,
	selected bool,
	unemphasized bool,
	click *gesture.Click,
) layout.Dimensions {
	size := gtx.Constraints.Max
	inner := func(gtx layout.Context) layout.Dimensions {
		lead := gtx.Dp(patsidebar.TitleInset)
		room := size.X - lead
		if room < 0 {
			room = 0
		}
		titleGtx := gtx
		titleGtx.Constraints.Min = image.Point{}
		titleGtx.Constraints.Max = image.Pt(room, size.Y)
		mTitle := op.Record(gtx.Ops)
		titleDims := typeset.Text(titleGtx, tok.shaper, title, tok.typ.SystemFont, feedRowForeground(tok.col, selected, unemphasized), 1)
		titleCall := mTitle.Stop()
		offY := (size.Y - titleDims.Size.Y) / 2
		if offY < 0 {
			offY = 0
		}
		stk := op.Offset(image.Pt(lead, offY)).Push(gtx.Ops)
		titleCall.Add(gtx.Ops)
		stk.Pop()
		return layout.Dimensions{Size: size}
	}
	gtx.Constraints = layout.Exact(size)
	inner(gtx)
	patsidebar.RowTarget(gtx, click, size, title)
	return layout.Dimensions{Size: size}
}

// Which row's confirm stands open is the model's: a flag of this struct's own
// would not do, because the popover reads OpenNow at the top of its layout,
// above the anchor the trash click is drained inside, so a flag the click
// flipped is read past in the frame that took the click and nothing asks for
// the next one. The atomic cell holds the theme's re-emissions, which arrive
// from another goroutine. The popover is wrapped in an Exact space (the trash
// gutter) so its anchor centres on the trash icon and the confirm surface sits
// below it.
type deleteConfirm struct {
	id   FeedID
	open func() bool
	cell atomic.Value
}

func newDeleteConfirm(
	th rx.Observable[theme.Theme],
	id FeedID,
	confirmingFn func() FeedID,
	trashClick *widget.Clickable,
	confirmClick *widget.Clickable,
	popArb *popover.Arbiter,
	post func(layout.Context, mvu.Message),
) *deleteConfirm {
	dc := &deleteConfirm{id: id, open: func() bool { return confirmingFn() == id }}

	loadTok := mirrorTokens(th)

	anchor := func(gtx layout.Context) layout.Dimensions {
		if trashClick.Clicked(gtx) {
			post(gtx, ToggleDeleteConfirm{Feed: id})
		}
		return trashClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			s := loadTok()
			semantic.LabelOp("Delete feed").Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			sz := gtx.Constraints.Max
			pointershape.OverSize(gtx.Ops, sz, pointer.CursorPointer)
			drawTrashIcon(gtx, sz, feedRowForeground(s.col, false, false))
			return layout.Dimensions{Size: sz}
		})
	}

	content := func(gtx layout.Context) layout.Dimensions {
		s := loadTok()
		if confirmClick.Clicked(gtx) {
			notifications.Notify(gtx, toast.Success, "Feed deleted")
			post(gtx, ConfirmDelete{Feed: dc.id})
		}
		// Override the incoming half-space constraints: the popover sized
		// the anchor space to the tiny trash gutter, so half of it cannot
		// hold a confirm prompt. Size the content ourselves; popover pads it.
		w := gtx.Dp(unit.Dp(deleteConfirmWDp))
		promptH := gtx.Dp(unit.Dp(deleteConfirmRowHDp))
		btnH := gtx.Dp(unit.Dp(deleteConfirmRowHDp))
		typeset.Text(gtx, s.shaper, "Delete this feed?", s.typ.SystemFont,
			vgcolor.Flatten(s.col.Label, s.col.WindowBackground), 1)
		btnStk := op.Offset(image.Pt(0, promptH)).Push(gtx.Ops)
		btnGtx := gtx
		btnGtx.Constraints = layout.Exact(image.Pt(w, btnH))
		confirmClick.Layout(btnGtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp("Confirm delete").Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			pointershape.OverSize(gtx.Ops, image.Pt(w, btnH), pointer.CursorPointer)
			typeset.Text(gtx, s.shaper, "Delete", s.typ.SystemFont, s.col.SystemRed, 1)
			return layout.Dimensions{Size: image.Pt(w, btnH)}
		})
		btnStk.Pop()
		return layout.Dimensions{Size: image.Pt(w, promptH+btnH)}
	}

	popObs := popover.Popover(th, popover.Props{
		OpenNow:       dc.open,
		Anchor:        anchor,
		Content:       content,
		Placement:     popover.Bottom,
		Arbiter:       popArb,
		AvailableRoom: attachment.AvailableRoom,
		OnDismiss:     func(gtx layout.Context) { post(gtx, CloseDeleteConfirm{}) },
	})
	dc.cell.Store(layout.Widget(nil))
	_ = popObs.Subscribe(rx.GoroutineContext(), func(w layout.Widget, _ error, done bool) {
		if !done && w != nil {
			dc.cell.Store(w)
		}
	})
	return dc
}

func (dc *deleteConfirm) layout(gtx layout.Context, visible bool) layout.Dimensions {
	size := gtx.Constraints.Max
	if !visible {
		return layout.Dimensions{Size: size}
	}
	if w, ok := dc.cell.Load().(layout.Widget); ok && w != nil {
		w(gtx)
	}
	return layout.Dimensions{Size: size}
}

const (
	deleteConfirmWDp    = 132
	deleteConfirmRowHDp = 28
)

// The icon is drawn with clip.Path and Stroke only, so it stays
// golden-deterministic.
func drawTrashIcon(gtx layout.Context, box image.Point, col color.NRGBA) {
	side := box.X
	if box.Y < side {
		side = box.Y
	}
	pad := gtx.Dp(unit.Dp(6))
	x0 := (box.X-side)/2 + pad
	x1 := box.X - (box.X-side)/2 - pad
	y0 := (box.Y-side)/2 + pad
	y1 := box.Y - (box.Y-side)/2 - pad
	stroke := float32(gtx.Dp(unit.Dp(1)))
	if stroke < 1 {
		stroke = 1
	}
	lidY := y0 + (y1-y0)/5
	rect(gtx, image.Rect(x0, lidY, x1, lidY+int(stroke)+1), col)
	rect(gtx, image.Rect(x0, lidY, x0+int(stroke)+1, y1), col)
	rect(gtx, image.Rect(x1-int(stroke)-1, lidY, x1, y1), col)
	rect(gtx, image.Rect(x0, y1-int(stroke)-1, x1, y1), col)
}

func rect(gtx layout.Context, r image.Rectangle, col color.NRGBA) {
	paint.FillShape(gtx.Ops, col, clip.Rect(r).Op())
}
