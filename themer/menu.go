package main

import (
	"github.com/vibrantgio/mvu/desktop"
)

// The window binds no chord, so no item has a key equivalent. The window opens
// a picture by a drop or from the command line and has no control for it, so
// the bar has no Open item.
func MenuItems() []desktop.MenuItem {
	return []desktop.MenuItem{
		{Menu: "File", Title: "Keep", Msg: KeepColor{}},
		{Menu: "View", Title: "Light", Msg: SetScheme{Dark: false}},
		{Menu: "View", Title: "Dark", Msg: SetScheme{Dark: true}},
	}
}
