package main

import (
	stdcolor "image/color"

	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/textdraw"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

func isDark(c tokens.PlatformColors) bool {
	return vgcolor.RelativeLuminance(c.WindowBackground) < 0.5
}

// The set for the appearance the desktop is not on cannot be read live, and
// every platform but macOS has only the recorded set. The recorded set is given
// the live accent, so a window flipped to the other appearance keeps the accent
// the machine is set to.
func SchemeColors(live tokens.PlatformColors, dark bool) tokens.PlatformColors {
	if dark == isDark(live) {
		return live
	}
	recorded := tokens.PlatformLight
	if dark {
		recorded = tokens.PlatformDark
	}
	return recorded.WithAccent(live.ControlAccent)
}

// Every choice below the switch is made for one appearance: a theme colour is
// judged on the plane it lands on, and a highlighter style is fitted to a
// background. So the window draws in the appearance being chosen and not in the
// desktop's.
func WindowSet(live tokens.PlatformColors, m Model) tokens.PlatformColors {
	return SchemeColors(live, m.Dark(live))
}

// With nothing chosen, and on a desktop that reports no accent, the result is
// the platform's set as it stands.
func PreviewSet(live tokens.PlatformColors, m Model, dark bool) tokens.PlatformColors {
	set := SchemeColors(live, dark)
	if col, ok := m.Color(); ok {
		return set.WithAccent(col)
	}
	return set
}

// Each colour is flattened onto the fill it lands on.
type Palette struct {
	Backdrop         stdcolor.NRGBA // the window's own plane, and the picture's mat
	Surface          stdcolor.NRGBA // a group's box
	Edge             stdcolor.NRGBA // a hairline in a box: the frame round a swatch
	Text             stdcolor.NRGBA // a group's title, on the plane
	Muted            stdcolor.NRGBA // a title row's hint, on the plane
	CardText         stdcolor.NRGBA // a row's own words, in the box
	CardMuted        stdcolor.NRGBA // a caption and a swatch's label, in the box
	Hover            stdcolor.NRGBA // a row or a card under the pointer
	Accent           stdcolor.NRGBA // the theme colour in force
	AccentForeground stdcolor.NRGBA // what reads on the selection
	Selection        stdcolor.NRGBA // the chosen row's or card's fill
	ChosenRing       stdcolor.NRGBA // the ring round the chosen swatch
	Problem          stdcolor.NRGBA // a drop that produced nothing
}

// A swatch is a graphic the pointer operates, which is where the platform lays
// its hover overlay. The ring round a chosen swatch is the default button's
// fill, and both follow the accent: System Settings draws that ring in
// `#157efb` in both schemes, opaque, and the stored reference measures the
// default button's fill at that value to the byte.
func PaletteFrom(c tokens.PlatformColors) Palette {
	return Palette{
		Backdrop:         c.WindowBackground,
		Surface:          c.CardFill,
		Edge:             vgcolor.Flatten(c.Separator, c.CardFill),
		Text:             vgcolor.Flatten(c.Label, c.WindowBackground),
		Muted:            vgcolor.Flatten(c.SecondaryLabel, c.WindowBackground),
		CardText:         vgcolor.Flatten(c.Label, c.CardFill),
		CardMuted:        vgcolor.Flatten(c.SecondaryLabel, c.CardFill),
		Hover:            vgcolor.Flatten(c.HoverOverlay, c.CardFill),
		Accent:           c.ControlAccent,
		AccentForeground: c.AlternateSelectedControlText,
		Selection:        c.SelectedContentBackground,
		ChosenRing:       c.DefaultButtonFill,
		Problem:          c.SystemRed,
	}
}

// The application builds no shaper and bundles no font of its own.
type Type struct {
	Shaper  *text.Shaper
	Head    textdraw.TextStyle // Headline: a window's name in its title row
	Title   textdraw.TextStyle // SectionHeading: a group's title
	Body    textdraw.TextStyle // SystemFont: a row's text
	Small   textdraw.TextStyle // Subheadline: hints, a problem line and a style's tag
	Caption textdraw.TextStyle // Caption1: a swatch's hex value and share
	// For the controls here that a published component draws: the component
	// lays the role out itself, in the line box the role names.
	Role tokens.TextStyle
}

func TypeFrom(t tokens.Typography) Type {
	return Type{
		Shaper:  t.Shaper(),
		Head:    textStyle(t.Headline),
		Title:   textStyle(t.SectionHeading),
		Body:    textStyle(t.SystemFont),
		Small:   textStyle(t.Subheadline),
		Caption: textStyle(t.Caption1),
		Role:    t.SystemFont,
	}
}

// The shaper's truncator and this window's own cutting use the same mark, so a
// reader meets one sign for one fact wherever a line stopped early.
const Ellipsis = "…"

// The font is the role's as shipped: [fillText] gives it the stem weight of the
// text against its fill where the text is drawn.
func textStyle(ts tokens.TextStyle) textdraw.TextStyle {
	f := font.Font{Typeface: font.Typeface(ts.Typeface)}
	if ts.Weight != 0 {
		f.Weight = tokens.FontWeight(ts.Weight)
	}
	return textdraw.TextStyle{Font: f, Alignment: textdraw.Start, Size: unit.Sp(ts.Size), MaxLines: 1, Truncator: Ellipsis}
}
