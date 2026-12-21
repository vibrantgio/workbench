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

type Palette struct {
	Backdrop       color.NRGBA // the window's own plane
	Dialog         color.NRGBA // the dialog's own plane
	Field          color.NRGBA // the dialog's text-entry fill
	FieldEdge      color.NRGBA // the hairline a field draws around itself
	Label          color.NRGBA // a todo's text
	SecondaryLabel color.NRGBA // a completed todo's text
	Editing        color.NRGBA // the editor's text, on the field
	Placeholder    color.NRGBA // the empty field's prompt
	Selection      color.NRGBA // the fill behind selected text
	// The platform tints the delete mark in the accent, measured from
	// Reminders'.
	RowControl color.NRGBA
	// It is the content list selection flattened onto the window's own plane.
	RowSelection color.NRGBA
	Cover        color.NRGBA // the dim over the page the dialog interrupts
}

// Every alpha-carrying name is flattened onto the fill it lands on, so what
// reaches Gio is opaque. Scrim is the exception: it covers whatever the
// window happens to be showing, so there is no one fill to flatten it onto.
func PaletteFrom(p tokens.PlatformColors) Palette {
	return Palette{
		Backdrop:       p.WindowBackground,
		Dialog:         p.WindowBackground,
		Field:          p.TextBackground,
		FieldEdge:      p.FieldEdge,
		Label:          vgcolor.Flatten(p.Label, p.WindowBackground),
		SecondaryLabel: vgcolor.Flatten(p.SecondaryLabel, p.WindowBackground),
		Editing:        vgcolor.Flatten(p.Label, p.TextBackground),
		Placeholder:    vgcolor.Flatten(p.PlaceholderText, p.TextBackground),
		Selection:      p.SelectedTextBackground,
		RowControl:     p.ControlAccent,
		RowSelection:   vgcolor.Flatten(p.ContentListSelection, p.WindowBackground),
		Cover:          p.Scrim,
	}
}

// The app builds no shaper and bundles no font of its own: the typeface
// arrives through the theme.
type Type struct {
	Shaper *text.Shaper
	Field  textdraw.TextStyle // SystemFont: the dialog's editor text and its placeholder
	Row    textdraw.TextStyle // SystemFont: a list row's text
}

func TypeFrom(t tokens.Typography) Type {
	return Type{
		Shaper: t.Shaper(),
		Field:  textStyle(t.SystemFont),
		Row:    textStyle(t.SystemFont),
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
	DialogWidth  unit.Dp = 650
	DialogHeight unit.Dp = 200

	// MEASURED in the stored reference under "What the dialog captures
	// measure", save-dialog-{light,dark}.png: "Cancel" spans x 359-432 and
	// "Save" x 441-514, 74 px apiece with 8 between them, both appearances
	// agreeing to the pixel. The width is the platform's minimum for a dialog
	// button, which every title in this dialog is under, so the two stand
	// equal.
	DialogButtonWidth unit.Dp = 74
	DialogButtonGap   unit.Dp = 8
	BorderRadius      unit.Dp = 5
	BorderWidth       unit.Dp = 2
	Padding           unit.Dp = 12
)

// It draws at the stem weight of fg against the fill gtx carries. Every line
// of text this window draws with its own font goes through it.
func fillText(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, r image.Rectangle, ax, ay float32, fg color.NRGBA, s string) {
	style.Font = typeset.StemFontOn(gtx, style.Font, float32(style.Size), fg)
	textdraw.FillText(gtx, shaper, style, r, ax, ay, fg, s)
}
