package main

import (
	"image"
	"strings"
	"testing"

	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
)

// A message with no command in the table answers the empty name, which every
// caller here fails on.
func commandKey(msg mvu.Message) key.Name {
	for _, c := range MenuCommands {
		if c.Msg == msg {
			return c.Key
		}
	}
	return ""
}

func driveChordFrame(w layout.Widget, ops *op.Ops, r *gioinput.Router, size image.Point) {
	ops.Reset()
	gtx := layout.Context{
		Constraints: layout.Exact(size),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Ops:         ops,
		Source:      r.Source(),
	}
	w(gtx)
	r.Frame(ops)
}

func postedByChord(t *testing.T, name key.Name) []mvu.Message {
	t.Helper()

	var posted []mvu.Message
	areas := ChordAreas(func(_ layout.Context, msg mvu.Message) {
		posted = append(posted, msg)
	})
	frame := func(gtx layout.Context) layout.Dimensions {
		for _, a := range areas {
			a(gtx)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	r := new(gioinput.Router)
	ops := new(op.Ops)
	size := image.Pt(400, 300)

	driveChordFrame(frame, ops, r, size)
	r.Queue(key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Press})
	driveChordFrame(frame, ops, r, size)
	return posted
}

// This test forbids a menu that opened the dialog while the chord printed
// beside it opened the preferences.
func TestTheMenuItemsPostTheSameMessagesAsTheChords(t *testing.T) {
	items := MenuItems()
	if len(items) != 2 {
		t.Fatalf("the menu declares %d items, want the 2 this window's acts need", len(items))
	}
	for _, item := range items {
		t.Run(item.Title, func(t *testing.T) {
			if item.Key == "" {
				t.Fatalf("%q carries no chord; every item here is a chord the window already answers", item.Title)
			}
			// The menu's key equivalent is the character; the window's chord
			// is the key's name, which Gio spells upper-case.
			name := key.Name(strings.ToUpper(item.Key))
			posted := postedByChord(t, name)
			if len(posted) != 1 {
				t.Fatalf("the chord on %q posted %d messages, want exactly 1", name, len(posted))
			}
			if posted[0] != item.Msg {
				t.Fatalf("the chord on %q posts %T, while the menu item %q posts %T",
					name, posted[0], item.Title, item.Msg)
			}
		})
	}
}

// Preferences… belongs to the application's own menu on this platform, and Add
// Feed… to File, which is where the platform keeps an act that makes something
// new. Command-N and Command-comma are the platform's own chords.
func TestTheBarHoldsAddFeedAndPreferencesWithTheirChords(t *testing.T) {
	want := map[string]struct {
		menu string
		key  string
		msg  mvu.Message
	}{
		"Add Feed…":    {menu: "File", key: "n", msg: OpenAddFeed{}},
		"Preferences…": {menu: desktop.ApplicationMenu, key: ",", msg: OpenPreferences{}},
	}
	for _, item := range MenuItems() {
		w, ok := want[item.Title]
		if !ok {
			t.Fatalf("unexpected menu item %q", item.Title)
		}
		if item.Menu != w.menu {
			t.Errorf("%q sits in menu %q, want %q", item.Title, item.Menu, w.menu)
		}
		if item.Key != w.key {
			t.Errorf("%q carries the key equivalent %q, want %q", item.Title, item.Key, w.key)
		}
		if item.Msg != w.msg {
			t.Errorf("%q posts %T, want %T", item.Title, item.Msg, w.msg)
		}
		delete(want, item.Title)
	}
	for title := range want {
		t.Errorf("the menu no longer declares %q", title)
	}
}

func TestTheWindowLaysOutEveryChord(t *testing.T) {
	if got, want := len(ChordAreas(func(layout.Context, mvu.Message) {})), len(MenuCommands); got != want {
		t.Fatalf("the window lays out %d key areas, want one per chord (%d)", got, want)
	}
}
