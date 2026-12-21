package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/sidebar"
	"github.com/vibrantgio/theme/tokens"
)

// The pane's own width, tall enough for every row of the fixture.
var railKeyFrameSize = image.Pt(220, 400)

// The first conversation is open, and the cursor starts on it.
var railKeyChats = ChatList{"Alpha.jsonl", "Beta.jsonl", "Gamma.jsonl"}

// The rail's column is laid out directly and not through the window: what
// is under test is the rail's one focus tag and the rows' pointer targets,
// and neither depends on what else the window draws.
type railFrame struct {
	t      *testing.T
	rail   *railState
	th     themed
	router *gioinput.Router
	posted []mvu.Message

	// It stands where the pane's next control stands: a forward focus move must
	// reach it once the rail lets go.
	sentinel struct{ _ byte }

	// The focus command runs inside a frame that lays the rail out: a focus
	// command naming a tag the frame never registered reaches nothing.
	takeKeys bool

	onRail     bool
	onSentinel bool
}

func newRailFrame(t *testing.T) *railFrame {
	t.Helper()
	return &railFrame{
		t:      t,
		rail:   newRailState(),
		th:     railThemed(t, tokens.PlatformLight),
		router: new(gioinput.Router),
	}
}

func (f *railFrame) frame() {
	ops := new(op.Ops)
	gtx := layout.Context{
		Constraints: layout.Exact(railKeyFrameSize),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Ops:         ops,
		Source:      f.router.Source(),
	}
	f.rail.layout(gtx, f.th, railKeyChats, railKeyChats[0], nil,
		func(_ layout.Context, msg mvu.Message) { f.posted = append(f.posted, msg) })
	area := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &f.sentinel)
	area.Pop()
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: &f.sentinel}); !ok {
			break
		}
	}
	if f.takeKeys {
		gtx.Execute(key.FocusCmd{Tag: f.rail.list.Focus()})
		f.takeKeys = false
	}
	f.onRail = gtx.Focused(f.rail.list.Focus())
	f.onSentinel = gtx.Focused(&f.sentinel)
	f.router.Frame(ops)
}

func (f *railFrame) focusRail() {
	f.t.Helper()
	f.frame() // registers the rail's tags
	f.takeKeys = true
	f.frame() // asks for the keyboard
	f.frame() // the keyboard has arrived
	if !f.onRail {
		f.t.Fatal("the rail did not take the keyboard it was handed")
	}
}

func (f *railFrame) press(name key.Name) {
	f.router.Queue(key.Event{Name: name, State: key.Press})
	f.frame()
}

// The cursor starts on the conversation on screen: a reader who puts the
// keys on the rail without having walked them starts from the one in front
// of them.
func TestTheRailsArrowsWalkItsConversationsAndReturnOpensOne(t *testing.T) {
	f := newRailFrame(t)
	f.focusRail()

	if got := f.rail.cursor; got != railKeyChats[0] {
		t.Errorf("the rail opened with the cursor on %q, want the conversation on screen %q", got, railKeyChats[0])
	}

	for _, c := range []struct {
		what string
		name key.Name
		want string
	}{
		{"Down walks one row on", key.NameDownArrow, railKeyChats[1]},
		{"Down again walks one row on", key.NameDownArrow, railKeyChats[2]},
		{"Down at the last row stays there, as nothing wraps", key.NameDownArrow, railKeyChats[2]},
		{"Up walks back one row", key.NameUpArrow, railKeyChats[1]},
		{"Home lands on the first row", key.NameHome, railKeyChats[0]},
		{"Up at the first row stays there", key.NameUpArrow, railKeyChats[0]},
		{"End lands on the last row", key.NameEnd, railKeyChats[2]},
	} {
		f.press(c.name)
		if f.rail.cursor != c.want {
			t.Errorf("%s: the cursor reads %q, want %q", c.what, f.rail.cursor, c.want)
		}
	}

	f.posted = nil
	f.press(key.NameReturn)
	if len(f.posted) != 1 {
		t.Fatalf("Return posted %v; want the one message that opens the conversation the cursor stands on", f.posted)
	}
	sel, ok := f.posted[0].(SelectChat)
	if !ok || sel.Name != railKeyChats[2] {
		t.Errorf("Return posted %#v, want SelectChat{Name: %q}", f.posted[0], railKeyChats[2])
	}
	if f.rail.cursor != railKeyChats[2] {
		t.Errorf("Return moved the cursor to %q; opening a conversation does not walk the rail", f.rail.cursor)
	}
}

// The rail's conversations are one run with nothing above them to open or
// close, so the platform's outline keys have nothing to act on.
func TestTheRailIgnoresTheOutlineKeys(t *testing.T) {
	f := newRailFrame(t)
	f.focusRail()
	f.press(key.NameDownArrow)
	if f.rail.cursor != railKeyChats[1] {
		t.Fatalf("the walk left the cursor on %q, want %q", f.rail.cursor, railKeyChats[1])
	}

	f.posted = nil
	for _, name := range []key.Name{key.NameLeftArrow, key.NameRightArrow} {
		f.press(name)
		if f.rail.cursor != railKeyChats[1] {
			t.Errorf("%v moved the cursor to %q; a rail with no groups answers neither outline key", name, f.rail.cursor)
		}
	}
	if len(f.posted) != 0 {
		t.Errorf("the outline keys posted %v; a rail with no groups answers neither", f.posted)
	}
}

// A row's target is a pointer gesture and takes no keyboard of its own, so
// the click asks for the rail's keyboard. Without it, the arrows would land
// wherever the reader last tabbed.
func TestAClickOnAConversationRowHandsTheRailTheKeys(t *testing.T) {
	f := newRailFrame(t)
	f.frame() // registers the rail's tags
	if f.onRail {
		t.Fatal("the rail holds the keyboard before anything asked it to")
	}

	// The rail's rows stand at the sidebar's measured row height from the
	// column's leading edge.
	rowH := float32(sidebar.RowHeight)
	on := f32.Pt(float32(railKeyFrameSize.X)/2, 1.5*rowH)
	for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
		f.router.Queue(pointer.Event{
			Kind:     kind,
			Source:   pointer.Mouse,
			Position: on,
			Buttons:  pointer.ButtonPrimary,
		})
		f.frame()
	}
	f.frame() // the keyboard the click asked for has arrived

	if !f.onRail {
		t.Error("a click on a row left the keyboard off the rail: the click did not hand the rail the keys")
	}
	if f.rail.cursor != railKeyChats[1] {
		t.Errorf("a click on the second row left the cursor on %q, want %q", f.rail.cursor, railKeyChats[1])
	}
	var opened []string
	for _, m := range f.posted {
		if sel, ok := m.(SelectChat); ok {
			opened = append(opened, sel.Name)
		}
	}
	if len(opened) != 1 || opened[0] != railKeyChats[1] {
		t.Errorf("the click posted %v, want the one SelectChat for %q", opened, railKeyChats[1])
	}

	f.press(key.NameDownArrow)
	if f.rail.cursor != railKeyChats[2] {
		t.Errorf("Down after the click put the cursor on %q, want the row under the one clicked, %q", f.rail.cursor, railKeyChats[2])
	}
}

// A focus filter per row, which is what a widget.Clickable registers, would
// walk Tab through the rows one by one, and the arrows would go dead.
func TestTabLeavesTheRailForTheNextFocusable(t *testing.T) {
	f := newRailFrame(t)
	f.frame() // registers the tags

	moves := 0
	for !f.onRail {
		if moves == len(railKeyChats)+4 {
			t.Fatalf("no forward focus move inside %d put the keyboard on the rail", moves)
		}
		f.router.MoveFocus(key.FocusForward)
		f.frame()
		moves++
	}
	if moves != 1 {
		t.Errorf("the rail took the keyboard on move %d; it stands first in the column, so it takes them on the first", moves)
	}

	f.router.MoveFocus(key.FocusForward)
	f.frame()
	if f.onRail {
		t.Error("one move on from the rail the keys are still on it: the rail is more than one focus target, so Tab walks its rows")
	}
	if !f.onSentinel {
		t.Error("the focusable after the rail did not take the keys: the move landed on something inside the rail")
	}
}
