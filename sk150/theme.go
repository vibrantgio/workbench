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

// MEASURED off the brightest lit-segment pixels of the photograph in the
// stored reference's sk150-display.png.
var (
	displayVolt = color.NRGBA{R: 0x2b, G: 0xf4, B: 0x2f, A: 0xff}
	displayAmp  = color.NRGBA{R: 0xfe, G: 0xfb, B: 0x43, A: 0xff}
	displayWatt = color.NRGBA{R: 0xf9, G: 0x28, B: 0xfa, A: 0xff}
	displayPane = color.NRGBA{R: 0x09, G: 0x09, B: 0x05, A: 0xff}

	// The pane's titles carry no hue. Over the photograph's lit area
	// every lit pixel falls in the green, the yellow or the magenta above,
	// and six pixels in twenty-one thousand are unsaturated, so the
	// display has no fourth colour for a word. This is the pane's
	// own black lifted two fifths of the way to white, a brightness rather
	// than a colour, which leaves the three-hue code the readings teach
	// intact.
	displayCaption = color.NRGBA{R: 0x6b, G: 0x6b, B: 0x69, A: 0xff}

	// MEASURED off the OWON SPE6103 photograph the boxes come from, the stored
	// reference's sk150-display-2026-09-23.jpeg read upright: the median of
	// 41139 pixels on both boxes' four edges with every pixel the camera blew
	// out dropped — the left box's left edge at x 378-394 y 1930-2030, its
	// bottom at y 2042-2052, the right box's right edge at x 2222-2238 and its
	// bottom, and the two top edges. The photograph's exposure falls off across
	// the display, so the same edge reads #2B83EF at the bright left and
	// #303BB1 at the dim right; the median stands between them. The edge is a
	// line and not a lit value, so the three-hue code the readings teach is
	// untouched.
	displayRim = color.NRGBA{R: 0x1d, G: 0x58, B: 0xe9, A: 0xff}
)

// Every alpha-carrying platform name is flattened onto the fill it lands on
// here, so what reaches Gio is opaque.
type Palette struct {
	Backdrop       color.NRGBA
	Label          color.NRGBA // body text
	SecondaryLabel color.NRGBA // captions and text at the second strength
	Dim            color.NRGBA // a disabled symbol and an idle badge's title
	// Every on-and-active mark outside the readout pane: the lit bolt, the power
	// symbol, a closed switch, the active memory group and the preset badge.
	Accent     color.NRGBA
	VoltSeries color.NRGBA // the output-voltage history's stroke
	AmpSeries  color.NRGBA // the output-current history's stroke
	Danger     color.NRGBA // protection trips and errors
	FilledText color.NRGBA // text drawn on a platform fill
	ChartPane  color.NRGBA // a chart pane's fill
	Grid       color.NRGBA // the chart's recessive grid lines
	Seam       color.NRGBA // a switch's track while it is off
	Hover      color.NRGBA // a header button under the pointer
	Press      color.NRGBA // a header button held down

	DisplayVolt color.NRGBA // the voltage readout, its unit and the CV badge
	DisplayAmp  color.NRGBA // the current readout, its unit, the CC badge and the ON badge
	DisplayWatt color.NRGBA // the power readout and its unit
	DisplayPane color.NRGBA // the pane the readouts are lit on, and the title cut out of a lit badge

	// The Set and Limit titles inside the two boxes at the pane's foot.
	DisplayCaption color.NRGBA
	// The edge of each of the two boxes at the pane's foot.
	DisplayRim color.NRGBA
}

// The voltage series takes the accent and the current series one more of
// the platform's named colours, neither of them one of the four the platform
// reserves for a status, so a series can never be mistaken for a warning.
func PaletteFrom(c tokens.PlatformColors) Palette {
	return Palette{
		Backdrop:       c.WindowBackground,
		Label:          vgcolor.Flatten(c.Label, c.WindowBackground),
		SecondaryLabel: vgcolor.Flatten(c.SecondaryLabel, c.WindowBackground),
		Dim:            vgcolor.Flatten(c.DisabledControlText, c.WindowBackground),
		Accent:         c.ControlAccent,
		VoltSeries:     c.ControlAccent,
		AmpSeries:      c.SystemTeal,
		Danger:         c.SystemRed,
		FilledText:     c.AlternateSelectedControlText,
		ChartPane:      c.CardFill,
		Grid:           c.Grid,
		Seam:           vgcolor.Flatten(c.Separator, c.WindowBackground),
		Hover:          vgcolor.Flatten(c.HoverOverlay, c.WindowBackground),
		Press:          vgcolor.Flatten(c.PressOverlay, c.WindowBackground),

		DisplayVolt: displayVolt,
		DisplayAmp:  displayAmp,
		DisplayWatt: displayWatt,
		DisplayPane: displayPane,

		DisplayCaption: displayCaption,
		DisplayRim:     displayRim,
	}
}

// Digits is the Code role at pane size: the mono face keeps the three
// readouts' digit columns aligned, the way the device's own seven-segment
// pane does.
type Type struct {
	Shaper  *text.Shaper
	Digits  textdraw.TextStyle // the V/A/W readouts: Code face at 56 sp
	Unit    textdraw.TextStyle // the unit letters
	Set     textdraw.TextStyle // the Set and Limit lines under the readouts
	Stack   textdraw.TextStyle // the CV/CC and ON/OFF badge titles
	Title   textdraw.TextStyle // the header's name of the device
	Section textdraw.TextStyle // SectionHeading: a section's heading in the main pane
	Body    textdraw.TextStyle // status lines and field captions
	Small   textdraw.TextStyle // the notice and connection lines
	Status  textdraw.TextStyle // a footer of status text
	Mono    textdraw.TextStyle // aligned digit columns at body size
	Table   textdraw.TextStyle // the preset table: aligned columns in the Code role
}

// The window draws with the platform's fonts as fallback, which varies by
// machine; a stored render replaces this with the pinned collection so the
// same text shapes to the same pixels everywhere.
var appShaper = func(t tokens.Typography) *text.Shaper { return t.Shaper() }

func TypeFrom(t tokens.Typography) Type {
	digits := t.Code
	digits.Size = 56
	digits.Weight = 700
	unit := t.Code
	unit.Size = 24
	unit.Weight = 700
	set := t.Code
	set.Size = 16
	set.Weight = 700
	stack := t.Code
	stack.Weight = 700
	// The platform's status bar draws its text in the small system font with
	// monospaced digits, read off Finder's in the stored reference's "What the
	// status bar measures". Roboto's default digits are monospaced.
	status := t.SmallSystemFont
	return Type{
		Shaper:  appShaper(t),
		Digits:  textStyle(digits),
		Unit:    textStyle(unit),
		Set:     textStyle(set),
		Stack:   textStyle(stack),
		Title:   textStyle(t.Title1),
		Section: textStyle(t.SectionHeading),
		Body:    textStyle(t.SystemFont),
		Small:   textStyle(t.Callout),
		Status:  textStyle(status),
		Mono:    textStyle(t.Code),
		Table:   textStyle(t.Code),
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
	Padding    unit.Dp = 16
	RowGap     unit.Dp = 8
	FieldWidth unit.Dp = 140
	LabelWidth unit.Dp = 190
)

// MEASURED off Finder's status bar in the stored reference's "What the
// status bar measures": 27 px of fill under the 1 px seam, the text's
// baseline 17 px under the fill's top and 10 px above its foot.
const (
	StatusFooterHeight   unit.Dp = 27
	StatusFooterBaseline unit.Dp = 17
)

// fg is drawn at its stem weight against the fill gtx carries. Every line of
// text this window draws with its own font goes through fillText.
func fillText(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, r image.Rectangle, ax, ay float32, fg color.NRGBA, s string) {
	style.Font = typeset.StemFontOn(gtx, style.Font, float32(style.Size), fg)
	textdraw.FillText(gtx, shaper, style, r, ax, ay, fg, s)
}
