package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/event"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/popover"
	patsidebar "github.com/vibrantgio/patterns/sidebar"
	"github.com/vibrantgio/theme/tokens"
)

// The keys are the rail's and not any row's, so nothing about the reading
// depends on what the column is wide or tall enough to draw.
var railKeyFrameSize = image.Pt(200, 400)

func TestTheRailsArrowsWalkItsRowsAndReturnOpensOne(t *testing.T) {
	groups := hardCodedGroups()
	open := map[int]bool{0: true, 2: true}
	run := railRowRun(len(groups), groups, open)
	if len(run) < 3 {
		t.Fatalf("the fixture's open sections carry %d rows; the walk below needs three", len(run))
	}
	for _, r := range run {
		if r.Section == 1 {
			t.Fatalf("the run carries %q from the collapsed section; the arrows would walk a row the rail does not draw", r.ID)
		}
		if r.ID == "" {
			t.Fatalf("the run carries a row for no feed: section %d's heading is a stop of the walk", r.Section)
		}
	}
	if run[0].Section == run[len(run)-1].Section {
		t.Fatalf("every row in the run stands in section %d; the walk never crosses a section", run[0].Section)
	}

	keys := newRailKeys()
	r := new(gioinput.Router)
	var focused bool
	var answer railAnswer
	frame := func() {
		ops := new(op.Ops)
		gtx := layout.Context{
			Constraints: layout.Exact(railKeyFrameSize),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         ops,
			Source:      r.Source(),
		}
		area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, keys.Focus())
		area.Pop()
		if !focused {
			gtx.Execute(key.FocusCmd{Tag: keys.Focus()})
			focused = true
		}
		answer = keys.update(gtx, run, "")
		r.Frame(ops)
	}
	press := func(name key.Name) {
		r.Queue(key.Event{Name: name, State: key.Press})
		frame()
	}
	frame() // registers the tag and asks for the keyboard
	frame() // the keyboard has arrived

	for _, c := range []struct {
		what string
		name key.Name
		want railRow
	}{
		{"Down with nothing walked to lands on the first feed row", key.NameDownArrow, run[0]},
		{"Down again walks one row on", key.NameDownArrow, run[1]},
		{"End lands on the last row, past the collapsed section's rows", key.NameEnd, run[len(run)-1]},
		{"Down at the last row stays there, as nothing wraps", key.NameDownArrow, run[len(run)-1]},
		{"Up walks back one row", key.NameUpArrow, run[len(run)-2]},
		{"Home lands on the first feed row", key.NameHome, run[0]},
		{"Up at the first row stays there", key.NameUpArrow, run[0]},
		{"Down walks one row on again", key.NameDownArrow, run[1]},
	} {
		press(c.name)
		if keys.cursor != c.want.ID {
			t.Errorf("%s: the cursor reads %q, want %q", c.what, keys.cursor, c.want.ID)
		}
	}

	press(key.NameReturn)
	if !answer.Opened {
		t.Fatal("Return opened no feed; the rail answers the keys but not the one that opens a row")
	}
	if answer.Feed != run[1].ID {
		t.Errorf("Return opened %q, want the row the cursor stands on, %q", answer.Feed, run[1].ID)
	}
	if keys.cursor != run[1].ID {
		t.Errorf("Return moved the cursor to %q; opening a feed does not walk the rail", keys.cursor)
	}
}

// The frame keeps the sections' disclosure as the window does: a key's answer
// flips the section it names, and the next frame walks the run that flip
// leaves.
type railFoldFrame struct {
	t       *testing.T
	keys    *railKeys
	router  *gioinput.Router
	groups  []feedGroup
	open    map[int]bool
	run     []railRow
	focused bool
	answer  railAnswer
}

func newRailFoldFrame(t *testing.T) *railFoldFrame {
	t.Helper()
	groups := hardCodedGroups()
	open := map[int]bool{}
	for i := range groups {
		open[i] = true
	}
	f := &railFoldFrame{
		t:      t,
		keys:   newRailKeys(),
		router: new(gioinput.Router),
		groups: groups,
		open:   open,
	}
	f.run = railRowRun(len(groups), groups, open)
	return f
}

func (f *railFoldFrame) frame() {
	ops := new(op.Ops)
	gtx := layout.Context{
		Constraints: layout.Exact(railKeyFrameSize),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Ops:         ops,
		Source:      f.router.Source(),
	}
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, f.keys.Focus())
	area.Pop()
	if !f.focused {
		gtx.Execute(key.FocusCmd{Tag: f.keys.Focus()})
		f.focused = true
	}
	f.answer = f.keys.update(gtx, f.run, "")
	if f.answer.Section >= 0 {
		f.open[f.answer.Section] = !f.open[f.answer.Section]
		f.run = railRowRun(len(f.groups), f.groups, f.open)
	}
	f.router.Frame(ops)
}

func (f *railFoldFrame) focus() {
	f.t.Helper()
	f.frame() // registers the tag and asks for the keyboard
	f.frame() // the keyboard has arrived
}

func (f *railFoldFrame) press(name key.Name) {
	f.t.Helper()
	f.router.Queue(key.Event{Name: name, State: key.Press})
	f.frame()
}

func (f *railFoldFrame) firstFeed(section int) FeedID {
	f.t.Helper()
	if section >= len(f.groups) || len(f.groups[section].Entries) == 0 {
		f.t.Fatalf("section %d carries no feed for the walk to land on", section)
	}
	return f.groups[section].Entries[0].ID
}

func (f *railFoldFrame) lastFeed(section int) FeedID {
	f.t.Helper()
	if section >= len(f.groups) || len(f.groups[section].Entries) == 0 {
		f.t.Fatalf("section %d carries no feed for the walk to land on", section)
	}
	return f.groups[section].Entries[len(f.groups[section].Entries)-1].ID
}

func (f *railFoldFrame) readsCursor(what string, want FeedID) {
	f.t.Helper()
	if f.keys.cursor != want {
		f.t.Errorf("%s: the cursor reads %q, want %q", what, f.keys.cursor, want)
	}
}

func (f *railFoldFrame) readsOpen(what string, section int, want bool) {
	f.t.Helper()
	if f.open[section] != want {
		f.t.Errorf("%s: section %d reads open=%v, want %v", what, section, f.open[section], want)
	}
}

func TestLeftCollapsesARailSectionAndLandsOnTheNearestRow(t *testing.T) {
	f := newRailFoldFrame(t)
	f.focus()

	f.press(key.NameDownArrow)
	f.readsCursor("Down once from nothing", f.firstFeed(0))

	// The first section's rows stand at the head of the run, so there is no
	// row above them: the cursor lands on the row below instead, which is
	// the next open section's first.
	f.press(key.NameLeftArrow)
	f.readsOpen("Left on a row of the first open section", 0, false)
	f.readsCursor("Left on a row of the first open section", f.firstFeed(1))
	for _, r := range f.run {
		if r.Section == 0 {
			t.Fatalf("the run still carries %q from the section Left collapsed", r.ID)
		}
	}

	f.press(key.NameLeftArrow)
	f.readsOpen("Left again, the run now heading the second section", 1, false)
	f.readsCursor("Left again, the run now heading the second section", f.firstFeed(2))

	// The last open section: nothing stands above its rows and nothing
	// below, so the cursor stands nowhere.
	f.press(key.NameLeftArrow)
	f.readsOpen("Left on the rail's last open section", 2, false)
	f.readsCursor("Left on the rail's last open section", "")
	if len(f.run) != 0 {
		t.Fatalf("the run carries %d rows with every section collapsed", len(f.run))
	}

	// No key reopens a section: the rail's disclosures are the pointer's.
	for _, name := range []key.Name{key.NameRightArrow, key.NameDownArrow, key.NameReturn} {
		f.press(name)
		f.readsOpen("a key pressed over a rail with every section collapsed", 0, false)
		f.readsCursor("a key pressed over a rail with every section collapsed", "")
	}
}

func TestLeftLandsOnTheRowAboveTheCollapsedSection(t *testing.T) {
	f := newRailFoldFrame(t)
	f.focus()

	for range len(f.groups[0].Entries) + 1 {
		f.press(key.NameDownArrow)
	}
	f.readsCursor("Down past the first section's rows", f.firstFeed(1))

	f.press(key.NameLeftArrow)
	f.readsOpen("Left on a row of the second section", 1, false)
	f.readsOpen("Left on a row of the second section", 0, true)
	f.readsCursor("Left on a row of the second section", f.lastFeed(0))
}

func TestRightOnARailRowIsIgnored(t *testing.T) {
	f := newRailFoldFrame(t)
	f.focus()

	f.press(key.NameDownArrow)
	f.readsCursor("Down once from nothing", f.firstFeed(0))
	rows := len(f.run)

	f.press(key.NameRightArrow)
	f.readsCursor("Right on a feed row", f.firstFeed(0))
	for i := range f.groups {
		f.readsOpen("Right on a feed row", i, true)
	}
	if len(f.run) != rows {
		t.Errorf("Right left the run at %d rows, want the %d it walked on", len(f.run), rows)
	}
	if f.answer.Opened {
		t.Errorf("Right opened feed %q; it answers nothing", f.answer.Feed)
	}
}

func TestReturnOnARailRowOpensItsFeed(t *testing.T) {
	f := newRailFoldFrame(t)
	f.focus()

	f.press(key.NameDownArrow)
	f.press(key.NameReturn)
	if !f.answer.Opened {
		t.Fatal("Return opened no feed; the rail's stops are its feed rows")
	}
	if f.answer.Feed != f.firstFeed(0) {
		t.Errorf("Return opened %q, want the row the cursor stands on, %q", f.answer.Feed, f.firstFeed(0))
	}
	f.readsOpen("Return on a feed row", 0, true)
	f.readsCursor("Return on a feed row", f.firstFeed(0))
}

// A gioui.org/widget.Clickable does not take the keyboard when it is clicked,
// so the row asks for it; without that request the arrows would land wherever
// the reader last tabbed and the rail would answer nothing.
func TestAClickOnARailRowHandsTheRailTheKeys(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			w := frame(t, tc.c, tokens.Comfortable, settledModel())
			r := new(gioinput.Router)
			ops := new(op.Ops)
			drive := func() {
				ops.Reset()
				w(layout.Context{
					Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(windowSize),
					Ops:         ops,
					Source:      r.Source(),
				})
				r.Frame(ops)
			}
			read := func(p image.Point) color.NRGBA {
				drive()
				img := golden.Capture(t, windowSize, func(gtx layout.Context) layout.Dimensions {
					gtx.Source = r.Source()
					return w(gtx)
				})
				if img == nil {
					return color.NRGBA{}
				}
				return at(img, p.X, p.Y)
			}
			accent := patsidebar.SelectionFill(tc.c, false)
			grey := patsidebar.SelectionFill(tc.c, true)

			drive() // registers the rail's tags
			on := f32.Pt(float32(atOpenFeed.X), float32(atOpenFeed.Y))
			for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
				r.Queue(pointer.Event{
					Kind:     kind,
					Source:   pointer.Mouse,
					Position: on,
					Buttons:  pointer.ButtonPrimary,
				})
				drive()
			}

			clicked := read(atOpenFeed)
			if (clicked == color.NRGBA{}) {
				return // headless unavailable; Capture called t.Skip
			}
			if clicked != accent {
				t.Errorf("after a click on its row the open feed reads %v, want the accent pill %v: the click did not hand the rail the keys", clicked, accent)
			}

			r.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
			drive()
			if got := read(atRestingFeed); got != accent {
				t.Errorf("after Down the row below reads %v, want the accent pill %v: the arrow did not walk the rail", got, accent)
			}
			if got := read(atOpenFeed); got != grey {
				t.Errorf("after Down the open feed reads %v, want the grey pill %v: the row the keys left keeps the accent", got, grey)
			}
		})
	}
}

// One more focusable after the rail stands for the control that is next in the
// window's reading order.
type railTabFrame struct {
	keys     *railKeys
	router   *gioinput.Router
	sections []railSection
	headings []gesture.Click
	open     map[int]bool
	scroll   *list.State
	kb       railKeyboard

	sentinel struct{ _ byte }

	onRail     bool
	onSentinel bool
}

// The click targets under test are the rows' own, so a stub run of rows would
// answer nothing.
func newRailTabFrame(t *testing.T) *railTabFrame {
	t.Helper()
	groups := hardCodedGroups()
	open := map[int]bool{}
	for i := range groups {
		open[i] = true
	}
	th := rx.Of(golden.StaticTheme(tokens.PlatformLight))
	keys := newRailKeys()
	sections := make([]railSection, len(groups))
	for i, g := range groups {
		entries := g.Entries
		sections[i] = railSection{
			Title: g.Title,
			Rows: feedEntryRows(th, func() []feedEntry { return entries },
				func() FeedID { return "" }, func() FeedID { return "" },
				keys, popover.NewArbiter(), postMessage),
		}
	}
	f := &railTabFrame{
		keys:     keys,
		router:   new(gioinput.Router),
		sections: sections,
		headings: make([]gesture.Click, len(sections)),
		open:     open,
		scroll:   list.NewState(),
	}
	f.kb = railKeyboard{Keys: keys, Rows: railRowRun(len(sections), groups, open)}
	return f
}

func (f *railTabFrame) frame() {
	ops := new(op.Ops)
	gtx := layout.Context{
		Constraints: layout.Exact(railTabFrameSize),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Ops:         ops,
		Source:      f.router.Source(),
	}
	drawRailColumn(gtx, tokens.PlatformLight, tokens.DefaultTypography, desktop.ScrollBarsWhenScrolling,
		f.sections, f.headings, f.open, f.scroll, f.kb)
	area := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &f.sentinel)
	area.Pop()
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: &f.sentinel}); !ok {
			break
		}
	}
	f.onRail = gtx.Focused(f.keys.Focus())
	f.onSentinel = gtx.Focused(&f.sentinel)
	f.router.Frame(ops)
}

func (f *railTabFrame) tab() {
	f.router.MoveFocus(key.FocusForward)
	f.frame()
}

// The size is tall enough for every row the fixture's open sections hold, so
// nothing in the reading below turns on a row being scrolled out.
var railTabFrameSize = image.Pt(200, 800)

// The bound is loose so a focusable added in front of the rail fails the
// assertion rather than this loop.
const railTabStops = 20

// A focus filter per row, which is what a widget.Clickable registers, would
// walk Tab through the rows one by one, and the arrows would go dead the
// moment it did.
func TestTabLeavesTheRailForTheNextFocusable(t *testing.T) {
	f := newRailTabFrame(t)
	f.frame() // registers the tags

	moves := 0
	for !f.onRail {
		if moves == railTabStops {
			t.Fatalf("no forward focus move inside %d put the keyboard on the rail", railTabStops)
		}
		f.tab()
		moves++
	}
	if moves != 1 {
		t.Errorf("the rail took the keyboard on move %d; it stands first in the column, so it takes them on the first", moves)
	}

	f.tab()
	if f.onRail {
		t.Error("one move on from the rail the keys are still on it: the rail is more than one focus target, so Tab walks its rows")
	}
	if !f.onSentinel {
		t.Error("the focusable after the rail did not take the keys: the move landed on something inside the rail")
	}
}

func TestTheArrowsStillWalkAfterTabLeaves(t *testing.T) {
	f := newRailTabFrame(t)
	f.frame()
	for !f.onRail {
		f.tab()
	}
	f.tab()
	f.router.MoveFocus(key.FocusBackward)
	f.frame()
	if !f.onRail {
		t.Fatal("a backward move did not bring the keys back to the rail")
	}
	f.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
	f.frame()
	if f.keys.cursor != f.kb.Rows[0].ID {
		t.Errorf("Down put the cursor on %q, want the first row %q: the arrows no longer walk the rail", f.keys.cursor, f.kb.Rows[0].ID)
	}
}

func TestARailHeadingAnswersThePointer(t *testing.T) {
	f := newRailTabFrame(t)
	f.frame() // registers the tags

	head := int(patsidebar.SectionHeight)
	on := f32.Pt(float32(railTabFrameSize.X)/2, float32(head/2))
	f.router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Source:   pointer.Mouse,
		Position: on,
		Buttons:  pointer.ButtonPrimary,
	})
	f.frame()
	if !f.headings[0].Pressed() {
		t.Fatal("a press over the first heading reached nothing; the block that collapses a section has no pointer target")
	}
	f.router.Queue(pointer.Event{
		Kind:     pointer.Release,
		Source:   pointer.Mouse,
		Position: on,
		Buttons:  pointer.ButtonPrimary,
	})
	f.frame()
	if f.headings[0].Pressed() {
		t.Error("the heading is still held after the release; its click was never drained")
	}
	// The press put no keyboard anywhere: a heading is not a focus target,
	// and the rail's own tag is the only one the column carries.
	if f.onRail {
		t.Error("a press on a heading handed the rail the keys; only a row's click does that")
	}
}
