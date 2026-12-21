package main

import (
	"strings"

	"github.com/vibrantgio/patterns/settings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
)

// The platform's shortcut modifier is implied: Cmd on macOS, Ctrl elsewhere.
type Chord struct {
	Key key.Name
	Msg mvu.Message
}

// The chord and the menu item are one declaration: an item that posts a
// different message from the chord printed beside it is unwriteable.
type MenuCommand struct {
	Chord

	// desktop.ApplicationMenu names the application's own menu.
	Menu string

	Title string
}

// Each action is something the window does to itself rather than to the text
// under the cursor, which is what makes it safe for the menu to answer the
// chord first: a menu key equivalent is taken before the key reaches the
// window, so whatever has focus never sees these.
var MenuCommands = []MenuCommand{
	{Chord: Chord{Key: "N", Msg: NewChat{}}, Menu: "File", Title: "New Chat"},
	// The switch is operable from the keyboard and the menu in both of its
	// states.
	{Chord: Chord{Key: "\\", Msg: ToggleSidebar{}}, Menu: "View", Title: "Hide/Show Conversations"},
	{Chord: Chord{Key: ",", Msg: settings.Message{}}, Menu: desktop.ApplicationMenu, Title: "Settings…"},
}

var WindowChords = []Chord{
	{Key: "Z", Msg: UndoDelete{}},
}

// The window declares every chord even where the menu carries the same key:
// away from macOS the menu declaration is inert, and the chord is then the
// only way to the action.
func Chords() []Chord {
	chords := make([]Chord, 0, len(MenuCommands)+len(WindowChords))
	for _, c := range MenuCommands {
		chords = append(chords, c.Chord)
	}
	return append(chords, WindowChords...)
}

// post is a parameter so a test can drive the very items the window lays out
// and read what they post: the message a chord posts and the message the
// menu item beside it posts have to be the same one.
func ChordAreas(post func(gtx layout.Context, msg mvu.Message)) []layout.Widget {
	chords := Chords()
	areas := make([]layout.Widget, 0, len(chords))
	for _, c := range chords {
		msg := c.Msg
		areas = append(areas, OnShortcutKey(c.Key, func(gtx layout.Context) {
			post(gtx, msg)
		}))
	}
	return areas
}

// The key crosses lowercased: a chord is named by the key's own name here and
// in Gio ("N"), while a menu's key equivalent is the character it stands for,
// and an upper-case one would ask for Shift as well. settingsItem is the item
// that the library's Settings window owns.
func MenuItems(settingsItem desktop.MenuItem) []desktop.MenuItem {
	items := make([]desktop.MenuItem, 0, len(MenuCommands))
	for _, c := range MenuCommands {
		if _, ok := c.Msg.(settings.Message); ok {
			items = append(items, settingsItem)
			continue
		}
		items = append(items, desktop.MenuItem{
			Menu:  c.Menu,
			Title: c.Title,
			Key:   strings.ToLower(string(c.Key)),
			Msg:   c.Msg,
		})
	}
	return items
}
