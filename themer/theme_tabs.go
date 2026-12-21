package main

import (
	"gioui.org/layout"

	"github.com/vibrantgio/components/gallery/inventory"
	"github.com/vibrantgio/components/gallery/palette"
	"github.com/vibrantgio/components/list"
)

// A handler made again on every emission loses the press it is in the middle
// of, so this state is kept at subscription scope.
type themePages struct {
	colours    *list.State
	typography *list.State
	scale      *inventory.Inventory
	faces      *faceChooser
	groups     [tabCount]*groupPage
}

func newThemePages() *themePages {
	tp := &themePages{
		colours:    list.NewState(),
		typography: list.NewState(),
		faces:      newFaceChooser(),
	}
	for tab := range tabGroups {
		tp.groups[tab] = &groupPage{st: list.NewState()}
	}
	return tp
}

// The colour set and the type scale are on two tabs because a tab's title names
// one kind of thing, and a colour set and a type scale are two kinds.
func TypeScaleRows(j judged, tp *themePages) []layout.Widget {
	inv := j.prepare(&tp.scale)
	return palette.TypeScaleRows(inv, colourChrome(j.col), j.col, boardType(j.shaper, j.typ))
}
