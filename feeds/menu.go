package main

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
)

// The platform's shortcut modifier is implied with the key: Cmd on macOS, Ctrl
// elsewhere.
type Chord struct {
	Key key.Name
	Msg mvu.Message
}

// The chord and the menu item are one declaration: an item that posts a
// different message from the chord printed beside it is unwriteable.
type MenuCommand struct {
	Chord

	// The application's own menu is desktop.ApplicationMenu.
	Menu string

	Title string
}

// Neither action is an edit of the text under the cursor, which is what makes
// it safe for the menu to answer their key equivalents first: a menu key
// equivalent is taken before the key reaches the window. With the pane sent
// away, the window offers Add Feed… through no control at all. Preferences…
// has no control anywhere in the window.
var MenuCommands = []MenuCommand{
	{Chord: Chord{Key: "N", Msg: OpenAddFeed{}}, Menu: "File", Title: "Add Feed…"},
	{Chord: Chord{Key: ",", Msg: OpenPreferences{}}, Menu: desktop.ApplicationMenu, Title: "Preferences…"},
}

// The window declares every chord even where the menu carries the same key:
// away from macOS the menu declaration is inert, and the chord is then the
// only way to the action.
func Chords() []Chord {
	chords := make([]Chord, 0, len(MenuCommands))
	for _, c := range MenuCommands {
		chords = append(chords, c.Chord)
	}
	return chords
}

// post is a parameter so that a test can drive the areas the window lays out
// and read what they post.
func ChordAreas(post func(gtx layout.Context, msg mvu.Message)) []layout.Widget {
	chords := Chords()
	areas := make([]layout.Widget, 0, len(chords))
	for _, c := range chords {
		msg := c.Msg
		areas = append(areas, shortcutArea(c.Key, func(gtx layout.Context) {
			post(gtx, msg)
		}))
	}
	return areas
}

// The key crosses lowercased: a chord is named by the key's own name here and
// in Gio ("N"), while a menu's key equivalent is the character it stands for,
// and an upper-case one would ask for Shift as well.
func MenuItems() []desktop.MenuItem {
	items := make([]desktop.MenuItem, 0, len(MenuCommands))
	for _, c := range MenuCommands {
		items = append(items, desktop.MenuItem{
			Menu:  c.Menu,
			Title: c.Title,
			Key:   strings.ToLower(string(c.Key)),
			Msg:   c.Msg,
		})
	}
	return items
}
