package main

import (
	"image"
	stdcolor "image/color"

	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

const (
	StyleW = 2*FaceChipW + CellGap + 2*BoxInset
	// The platform's own list row height puts as much of the set on screen at
	// once as the column has room for.
	StyleRowH unit.Dp = unit.Dp(tokens.ComfortableRowHeight)
	// StylePad runs from a row's leading edge to the name, and StyleIndent is the
	// further run the name is set in from, so a row reads as a list's row rather
	// than as a word against the box's edge.
	StylePad    unit.Dp = 8
	StyleIndent unit.Dp = 6
	// It runs from each of the row's ends to the selected fill, the name and the
	// tag. The value is MEASURED: System Settings' Preferred Languages list, a
	// list inside a grouped box, lays its selected fill over the box's full width
	// (systemsettings-languages-row-selected-{light,dark}.png).
	StyleRowInset unit.Dp = 0
)

// They are the coverage a style row's selected fill lays over the box's fill,
// MEASURED from systemsettings-languages-row-unfocused-{light,dark}.png: the
// Preferred Languages list with the keyboard elsewhere lands #dfdfdf over the
// box's #f7f7f7 light and #5b5b5b over #252525 dark. The style column takes no
// keyboard focus, so this is the state it is always in.
var (
	styleSelectionLight = stdcolor.NRGBA{A: 25}
	styleSelectionDark  = stdcolor.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 63}
)

type rowLook struct {
	fill, text stdcolor.NRGBA
	corner     unit.Dp
	hover      bool
}

func StyleSelection(p Palette, c tokens.PlatformColors) (fill, text stdcolor.NRGBA) {
	cover := styleSelectionLight
	if isDark(c) {
		cover = styleSelectionDark
	}
	fill = vgcolor.Flatten(cover, p.Surface)
	return fill, vgcolor.Flatten(c.Label, fill)
}

func styleLook(p Palette, c tokens.PlatformColors) rowLook {
	fill, text := StyleSelection(p, c)
	return rowLook{fill: fill, text: text}
}

// Landing the applied style on the first line would make a list that starts
// at G look like a list of styles that start at G; a couple of rows above it
// show the cut for what it is.
const styleLead = 2

// The group's title row carries no caption: the title names the thing and
// the group is a list of its names, and a sentence cut short after four
// words says less than nothing.
const (
	StyleLabel  = "Syntax highlighter style"
	StyleHint   = ""
	StyleAdded  = "added"  // a style read from the styles folder
	StyleEither = "either" // a style that named no background, so it is on both lists
)

// The handlers are one per style and not one per visible row: a name keeps its
// handler when half the list goes, so a press in flight cannot be handed to
// another style by the appearance changing under it. The slice is allocated
// once, on the first emission that knows how long it has to be: the set of
// names does not change after startup.
type styleChooser struct {
	st     *list.State
	clicks []gesture.Click
	shown  bool
	dark   bool
}

func newStyleChooser() *styleChooser { return &styleChooser{st: list.NewState()} }

func (b *styleChooser) handlers(n int) []gesture.Click {
	if len(b.clicks) < n {
		b.clicks = make([]gesture.Click, n)
	}
	return b.clicks
}

// It brings the applied style into view only when its list has just been
// replaced: the first emission, and every flip of the appearance. Between
// those, the column is left where the reader put it: scrolling it on every
// emission would drag it back under whoever is reading it.
func (b *styleChooser) reveal(dark bool, row int) {
	if b.shown && b.dark == dark {
		return
	}
	b.shown, b.dark = true, dark
	if row >= 0 {
		b.st.ScrollTo(max(0, row-styleLead))
	}
}

// The names are a scrolled column: chroma ships seventy-four styles before
// anybody adds one of their own, a row of cards holds six, and a menu drawing
// its full height would run off the bottom of the window.
//
// A row carries the index of the style it names in the whole list, not its
// place in the visible half, so what a press means does not depend on which
// half is on screen.
func StylePane(p Palette, c tokens.PlatformColors, ty Type, m Model, dark bool, sel *styleChooser, bars desktop.ScrollBarSetting) layout.Widget {
	if sel == nil {
		sel = newStyleChooser()
	}
	visible := m.VisibleStyles(dark)
	clicks := sel.handlers(len(m.Styles))
	look := styleLook(p, c)
	// The column's items are the first padding row, one row per name, and
	// the last padding row, so name row r is item r+1.
	rows := make([]layout.Widget, len(visible)+2)
	rows[0], rows[len(rows)-1] = stylePadRow, stylePadRow
	applied := -1
	chosen := m.StyleAt(dark)
	for row, i := range visible {
		if i == chosen {
			applied = row
		}
		rows[row+1] = func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return StyleRowWidget(gtx, p, ty, look, m.Styles[i], i, dark, i == chosen, &clicks[i])
		}
	}
	st := sel.st
	// The window opens on the style that was kept, which may be many names down a
	// sorted list, and a flip of the appearance replaces the list under it.
	// The names start at item 1, and a column scrolled to its first name is a
	// column at its start, its top padding row in view.
	item := -1
	if applied >= 0 {
		item = applied + 1
		if item-styleLead <= 1 {
			item = styleLead
		}
	}
	sel.reveal(dark, item)
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		gtx.Constraints = layout.Exact(size)
		bar := scrollBarStyle(scrollbar.FromTokens(c, p.Surface), bars)
		list.LayoutScrollbar(gtx, st, bar, list.AnchorFor(bar), rows,
			func(gtx layout.Context, row layout.Widget) layout.Dimensions {
				return row(gtx)
			})
		return layout.Dimensions{Size: size}
	}
}

func stylePadRow(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(BoxPad))}
}

func StyleRowWidget(gtx layout.Context, p Palette, ty Type, look rowLook, opt StyleOption, index int, dark, chosen bool, click *gesture.Click) layout.Dimensions {
	dims := ChoiceRow(gtx, p, ty, look, opt.Name, styleTag(opt), StyleRowH, StyleRowInset, chosen, click)
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			mvu.MessageOp{Message: SelectStyle{Index: index, Dark: dark}}.Add(gtx.Ops)
		}
	}
	return dims
}

// Pumping click is the caller's, because what a press means is the caller's.
// The selected fill, the name and the tag stay inset from each of the row's
// ends, while the click area is the whole row. The chosen row is drawn in
// look's fill and text colour, and nothing else: a second mark inside the fill,
// such as a bar at the row's leading edge, is a bite out of a rounded fill's
// corner. An unchosen row takes the platform's label colour, and not the muted
// step under it: a list in the muted step reads as a list of choices that are
// not available.
func ChoiceRow(gtx layout.Context, p Palette, ty Type, look rowLook, name, tag string, height, inset unit.Dp, chosen bool, click *gesture.Click) layout.Dimensions {
	h := gtx.Dp(height)
	size := image.Pt(gtx.Constraints.Max.X, h)
	in := gtx.Dp(inset)
	r := image.Rect(in, 0, max(size.X-in, in), h)
	switch {
	case chosen:
		fillRRect(gtx, r, gtx.Dp(look.corner), look.fill)
		gtx = typeset.WithFill(gtx, look.fill)
	case look.hover && click.Hovered():
		fillRRect(gtx, r, gtx.Dp(look.corner), p.Hover)
		gtx = typeset.WithFill(gtx, p.Hover)
	}
	pad := gtx.Dp(StylePad)
	foreground := p.CardText
	if chosen {
		foreground = look.text
	}
	text := image.Rect(r.Min.X+pad+gtx.Dp(StyleIndent), 0, r.Max.X-pad, h)
	if tag != "" {
		box := image.Rect(r.Max.X-pad-gtx.Dp(40), 0, r.Max.X-pad, h)
		fillText(gtx, ty.Shaper, ty.Small, box, 1, 0.5, foreground, tag)
		text.Max.X = box.Min.X - pad/2
	}
	fillText(gtx, ty.Shaper, ty.Body, text, 0, 0.5, foreground, name)

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	click.Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: size}
}

// Where a style came from wins when a style is both, being the more surprising
// fact.
func styleTag(o StyleOption) string {
	switch {
	case o.Added:
		return StyleAdded
	case o.Light && o.Dark:
		return StyleEither
	}
	return ""
}
