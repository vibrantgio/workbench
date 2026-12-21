package main

import (
	"gioui.org/layout"
	"gioui.org/text"

	"github.com/vibrantgio/components/gallery/palette"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

// The two foregrounds are flattened onto the fill each one is drawn on: the
// board's rows are on the content's fill, which the shared section fills its
// bodies with.
func colourChrome(c tokens.PlatformColors) palette.Chrome {
	return palette.Chrome{
		Surface: c.SidebarMaterial,
		Seam:    vgcolor.Flatten(c.Separator, c.SidebarMaterial),
		Text:    vgcolor.Flatten(c.Label, c.ControlBackground),
		Muted:   vgcolor.Flatten(c.SecondaryLabel, c.ControlBackground),
	}
}

func boardType(shaper *text.Shaper, t tokens.Typography) palette.Type {
	return palette.Type{
		Shaper: shaper,
		Head:   textStyle(t.Title3),
		Label:  textStyle(t.SystemFont),
		Body:   textStyle(t.SystemFont),
		Small:  textStyle(t.Subheadline),
	}
}

// ColourRows returns this many rows: the board's heading and its body.
const ColourSectionRows = 2

func ColourRows(c tokens.PlatformColors, t tokens.Typography, shaper *text.Shaper) []layout.Widget {
	return palette.Rows(colourChrome(c), c, boardType(shaper, t))
}
