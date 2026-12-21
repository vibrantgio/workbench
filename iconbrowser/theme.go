package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/textdraw"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Every alpha-carrying name is flattened onto the fill it lands on, in encoded
// sRGB, so what is passed to Gio is opaque.
type Palette struct {
	Backdrop color.NRGBA // the window's own plane, full-bleed
	Text     color.NRGBA // the symbols, their captions and the section labels
	Muted    color.NRGBA // section notes
}

func PaletteFrom(c tokens.PlatformColors) Palette {
	plane := c.WindowBackground
	return Palette{
		Backdrop: plane,
		Text:     vgcolor.Flatten(c.Label, plane),
		Muted:    vgcolor.Flatten(c.SecondaryLabel, plane),
	}
}

type Type struct {
	Shaper  *text.Shaper
	Caption textdraw.TextStyle // Caption1: icon captions and a heading's note
	Section textdraw.TextStyle // Title3: the headings over the two sets
}

func TypeFrom(t tokens.Typography) Type {
	return Type{
		Shaper:  t.Shaper(),
		Caption: textStyle(t.Caption1),
		Section: textStyle(t.Title3),
	}
}

func textStyle(ts tokens.TextStyle) textdraw.TextStyle {
	f := font.Font{Typeface: font.Typeface(ts.Typeface)}
	if ts.Weight != 0 {
		f.Weight = tokens.FontWeight(ts.Weight)
	}
	return textdraw.TextStyle{Font: f, Alignment: textdraw.Start, Size: unit.Sp(ts.Size), MaxLines: 1, Truncator: "…"}
}

const (
	Padding  unit.Dp = 12
	CellW    unit.Dp = 160 // grid cell width: symbol + caption both fit
	CellH    unit.Dp = 84  // 40 dp symbol, gap, one caption line, padding
	IconSize unit.Dp = 40
	HeadingH unit.Dp = 28 // one section label on its own line

	// MEASURED, systemsettings-add-input-source-search-{light,dark}.png:
	// the platform's field on a sheet's own fill runs x 19-227, 209 px
	// outer edge to outer edge, in both appearances.
	SearchFieldWidth unit.Dp = 209
)

// Every line of text this window draws with its own font goes through it.
func fillText(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, r image.Rectangle, ax, ay float32, fg color.NRGBA, s string) {
	style.Font = typeset.StemFontOn(gtx, style.Font, float32(style.Size), fg)
	textdraw.FillText(gtx, shaper, style, r, ax, ay, fg, s)
}
