package main

import (
	"fmt"
	"image"
	stdcolor "image/color"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/gallery/inventory"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/textdraw"
	"github.com/vibrantgio/theme/imagecolor"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
	specwin "github.com/vibrantgio/theme/window"
)

// None of these dimensions varies with the colour scheme.
const (
	Pad      unit.Dp = 20 // window margin
	Gap      unit.Dp = 14 // between the title row and the first group
	Radius   unit.Dp = 12 // the picture's mat, a swatch card, the code plate
	Hairline unit.Dp = 1  // a resting outline
	Ring     unit.Dp = 2  // the drag highlight

	// MEASURED: the plain title bar band that TextEdit's window buttons are
	// centred in, `textedit-titlebar.png` in the stored reference.
	TitleH unit.Dp = 32
	// Measured from the window's top edge. The window's own control buttons are
	// centred on it too.
	TitleCenter = Pad + TitleH/2
)

// MEASURED at 1x off System Settings' Appearance pane,
// `system-settings-grouped-box-{light,dark}.png`, the whole 723x720 window,
// with column scans for the edges between the pane's plane and its boxes. A
// box's bottom edge to the next box's top edge is 56 (the plane runs 225-280
// and 521-576); the group's title is in that run, its cap band 33 under the box
// above and 14 over its own. GroupAbove, GroupTitleH and GroupBelow add back to
// that 56, with the title's cap centred in the row.
const (
	GroupAbove  unit.Dp = 18
	GroupTitleH unit.Dp = 28
	GroupBelow  unit.Dp = 10

	// The corner is fitted to the box's contour at y 577 in the light capture:
	// the fill reaches the box's leading edge 9 rows down, a continuous corner
	// a hair wider than the circle of that radius. For BoxInset, the seam
	// between two rows spans x 253-692 inside a box spanning 243-702, and a
	// row's leading text starts on the same line.
	BoxRadius unit.Dp = 10
	BoxInset  unit.Dp = 10
	// The platform's own rows carry their air inside a 38 row pitch; these
	// boxes hold objects taller than a line of text, so the box states the air
	// and the content states its height.
	BoxPad unit.Dp = 10
)

// On the Code tab the style group's box and the preview's box take the height
// that is left, so the tab fills the window at any height the window opens at.
const (
	PictureBoxH unit.Dp = 84
	ColourBoxH  unit.Dp = 48
	FaceBoxH    unit.Dp = 46
	FooterH     unit.Dp = 28
)

const (
	PictureLabel = "Picture"
	ColourLabel  = "Theme colour"
)

const (
	// The picture's mat is square; ThumbPad is the air inside it.
	ThumbW   unit.Dp = 64
	ThumbPad unit.Dp = 4
	// Fixed so the keep affordance keeps its size whichever of its two words is
	// on it; HexW is the colour field's width.
	KeepW unit.Dp = 150
	HexW  unit.Dp = 132
	// The chip shows the colour in force beside the field that can replace it.
	ChipW unit.Dp = 44
	ChipH unit.Dp = 20
)

const (
	KeepTitle = "Keep this theme"
	KeptTitle = "Kept"
)

// The placeholder shows the spelling the field reads, so nobody has to guess at
// the form.
const HexPlaceholder = "#RRGGBB"

// Used on the window's own title and at the head of its title row, which are
// the same claim made in two places.
const AppName = "Themer"

// The application has no second drop target, so the index is a constant.
const dropZone = 0

// One per colour the extraction can return, and one more for the platform's
// own.
const rowSlots = imagecolor.DefaultMax + 1

// Both values are in dp from the window's top-leading corner. The buttons keep
// their own size and their own spacing, which are the platform's.
type ButtonPlacement struct{ Leading, Center unit.Dp }

func WindowButtons() ButtonPlacement {
	return ButtonPlacement{Leading: Pad, Center: TitleCenter}
}

// The edge is measured from the buttons themselves, because their size and
// spacing are the platform's and a number written here would drift with its
// next release. A render with no window behind it is told zero: every render in
// the test suite, and every platform that keeps its decorations. It is a
// variable so that a test can state a measurement it has no window to take.
var windowButtonsEnd = desktop.LeadingInset

func TitleLead() unit.Dp {
	return desktop.BandLeadFrom(windowButtonsEnd(), Gap, Pad)
}

func buildLayers(modelObs rx.Observable[Model], zones *desktop.ZoneGroup, bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		keys := new(keyboardReturn)
		return onSchemeBackground(th, modelObs,
			BackdropLayer(th, modelObs),
			contentLayer(th, modelObs, zones, bars, keys),
			DialogLayer(th, modelObs, keys, closeDialog),
		)
	}
}

// That fill replaces the desktop's window background, which the window gives
// every layer.
func onSchemeBackground(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], layers ...rx.Observable[layout.Widget]) []rx.Observable[layout.Widget] {
	return specwin.OnWindowBackground(WindowTheme(th, modelObs), layers...)
}

// The colours are the platform's live reading of the appearance the desktop is
// on; the window draws in [WindowSet] of them.
type themed struct {
	col tokens.PlatformColors
	// typo is the theme's typography. Its shaper holds Roboto at both stem
	// weights, and each text picks one by its fill.
	typo tokens.Typography
	// pinned says the faces are the test suite's rather than the machine's.
	pinned bool
	// Read once when the window is composed, so that no frame asks the platform
	// and no still render depends on the machine it runs on. The zero value is
	// the platform's Automatic, the fading bar.
	scrollBars desktop.ScrollBarSetting
}

func scrollBarStyle(s scrollbar.Style, bars desktop.ScrollBarSetting) scrollbar.Style {
	if bars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

// The live path appends emoji as a kept brand's own typography does, so a fence
// cannot flash tofu before the stream emits. Tests pin the faces so a render
// here cannot depend on the machine's font set, and they stay off the
// colour-emoji face, which no pinned render parses.
func (t themed) codeType(m Model) (tokens.Typography, *text.Shaper) {
	applied := tokens.CodeFace(m.AppliedMono())
	if t.pinned {
		return applied, applied.DeterministicShaper()
	}
	applied = applied.WithEmoji()
	return applied, applied.Shaper()
}

func (t themed) typeAt() Type {
	ty := TypeFrom(t.typo)
	if t.pinned {
		ty.Shaper = t.typo.DeterministicShaper()
	}
	return ty
}

// The theme being chosen has two appearances, and a person settling one has to
// see both without waiting for the desktop to change its mind.
func BackdropLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model]) rx.Observable[layout.Widget] {
	colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	return rx.Map(rx.CombineLatest2(colors, modelObs),
		func(n rx.Tuple2[tokens.PlatformColors, Model]) layout.Widget {
			return backdrop.Widget(WindowSet(n.First, n.Second).WindowBackground)
		})
}

// A component flattens the theme, so it re-subscribes what the set is combined
// with every time the theme re-emits. The model stream is [mvu.Loop]'s, which
// carries the current model to a subscriber whenever it attaches; a stream
// without that replay would leave the component with no colours until the next
// message.
func WindowTheme(th rx.Observable[theme.Theme], modelObs rx.Observable[Model]) rx.Observable[theme.Theme] {
	return rx.Map(th, func(t theme.Theme) theme.Theme {
		live := t.Platform
		t.Platform = rx.Map(rx.CombineLatest2(live, modelObs),
			func(n rx.Tuple2[tokens.PlatformColors, Model]) tokens.PlatformColors {
				return WindowSet(n.First, n.Second)
			})
		return t
	})
}

// The field stands in the theme colour group's box, so its fill is the box's:
// the platform draws a field as a hairline around the surface beneath it, as
// the save dialog's field measures in both appearances (`save-dialog-light.png`
// and `save-dialog-dark.png`). Left unsaid, the field would fill with
// TextBackground, which is not the plane this one stands on.
func HexField(th rx.Observable[theme.Theme], modelObs rx.Observable[Model]) rx.Observable[layout.Widget] {
	return hexField(th, modelObs, nil)
}

// The focus tag goes to keys so that the keyboard can go back to the field when
// the dialog closes. A nil keys keeps the tag to the field.
func hexField(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], keys *keyboardReturn) rx.Observable[layout.Widget] {
	return input.TextField(WindowTheme(th, modelObs), input.TextFieldProps{
		Placeholder: HexPlaceholder,
		Description: "Theme colour, written as a hex triplet",
		Surface:     func(c tokens.PlatformColors) stdcolor.NRGBA { return PaletteFrom(c).Surface },
		OnChange: func(gtx layout.Context, txt string) {
			mvu.MessageOp{Message: HexTyped{Text: txt}}.Add(gtx.Ops)
		},
		FocusTag: keys.watch,
	})
}

// A gesture handler made again on every emission loses the press it is in the
// middle of, and every selection re-emits, so the handlers, the colour field,
// the scroll positions, the inventories and the tab cells are at subscription
// scope. There is one click handler per swatch slot, not per colour, so the
// handlers outlive a picture being replaced by another.
func ContentLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], zones *desktop.ZoneGroup, bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	return contentLayer(th, modelObs, zones, bars, nil)
}

func contentLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], zones *desktop.ZoneGroup, bars desktop.ScrollBarSetting, keys *keyboardReturn) rx.Observable[layout.Widget] {
	clicks := make([]gesture.Click, rowSlots)
	bar := new(topClicks)
	code := newCodeState()
	pages := newThemePages()
	cells := new(tabCells)
	hex := hexField(th, modelObs, keys)
	strip := TabStrip(th, modelObs, cells)
	themes := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[themed] {
		return rx.Map(rx.CombineLatest2(t.Platform, t.Typography),
			func(n rx.Tuple2[tokens.PlatformColors, tokens.Typography]) themed {
				return themed{col: n.First, typo: n.Second, scrollBars: bars}
			})
	})
	return rx.Map(rx.CombineLatest4(themes, modelObs, hex, strip),
		func(n rx.Tuple4[themed, Model, layout.Widget, layout.Widget]) layout.Widget {
			return Page(n.First, n.Second, zones, clicks, bar, code, pages, n.Third, cells, n.Fourth)
		})
}

// They are one value rather than two parameters because they have one lifetime:
// subscription scope, so a press in flight survives an emission.
type topClicks struct {
	keep   gesture.Click
	scheme [2]gesture.Click
	swatch gesture.Click
}

// The title row and the footer are outside the tabs, so the scheme control and
// the Keep button are at the same place on every tab. Only the selected tab's
// content is made, because an inventory tab makes every row of its group. Page
// stores that content in cells, and strip is the tab strip that draws it.
func Page(t themed, m Model, zones *desktop.ZoneGroup, clicks []gesture.Click, bar *topClicks, code *codeState, pages *themePages, hex layout.Widget, cells *tabCells, strip layout.Widget) layout.Widget {
	dark := m.Dark(t.col)
	win := WindowSet(t.col, m)
	p := PaletteFrom(win)
	shown := PreviewSet(t.col, m, dark)
	ty := t.typeAt()
	typo, shaper := t.codeType(m)
	docStyle := CodeStyle(shown, typo, p.Backdrop, m.AppliedStyles())
	docStyle.CodeScrollbar = scrollBarStyle(docStyle.CodeScrollbar, t.scrollBars)
	var picture paint.ImageOp
	if m.Preview != nil {
		picture = paint.NewImageOp(m.Preview)
	}
	j := judged{col: shown, typ: typo, shaper: shaper, styles: m.AppliedStyles(), bars: t.scrollBars, pinned: t.pinned}
	var content layout.Widget
	switch m.Tab {
	case TabColours:
		content = ColoursTab(p, ty, m,
			PictureRow(p, ty, m, picture, clicks),
			ColourRow(p, ty, m, hex, &bar.swatch),
			ColourRows(shown, typo, shaper), pages.colours, j)
	case TabTypography:
		content = TypographyTab(p, ty,
			FaceChoices(p, ty, m, pages.faces),
			TypeScaleRows(j, pages), pages.typography, j)
	case TabCode:
		content = CodeTab(p, ty,
			FaceChoices(p, ty, m, code.faces),
			ColumnBox(p, StylePane(p, win, ty, m, dark, code.styles, t.scrollBars)),
			Preview(code.view, code.block, shaper, docStyle))
	default:
		content = GroupTab(j, pages.groups[m.Tab], tabGroups[m.Tab])
	}
	cells.store(m.Tab, content)
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		// Recorded once per frame, before anything is laid out inside the
		// window.
		zones.Update(gtx)
		zones.Record(dropZone, image.Rectangle{Max: size})

		// The title row draws no fill of its own, so it takes the window's top
		// margin from the page like every other row. Its leading edge starts
		// past the window's control buttons: the content extends behind the
		// title bar, and the buttons are in this row.
		layout.UniformInset(Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				rigid(reserve(TitleLead()-Pad, TitleRow(p, ty, SchemeToggle(win, dark, &bar.scheme)))),
				spacer(Gap),
				layout.Flexed(1, strip),
				spacer(GroupAbove),
				rigid(fixedH(FooterH, Footer(p, win, ty, m, &bar.keep))),
			)
		})

		// The drag highlight rings the window itself, not a pane inside it,
		// because the window itself is what accepts the drop.
		if m.DragOver {
			strokeRRect(gtx, image.Rectangle{Max: size}, gtx.Dp(Radius+Pad/2), gtx.Dp(Ring+1), p.Accent)
		}
		return layout.Dimensions{Size: size}
	}
}

func ColoursTab(p Palette, ty Type, m Model, picture, colour layout.Widget, board []layout.Widget, st *list.State, j judged) layout.Widget {
	items := []layout.Widget{
		fixedH(GroupTitleH, GroupTitle(p, ty, PictureLabel, RowHintFor(m), nil)),
		gapRow(GroupBelow),
		fixedH(PictureBoxH, GroupBox(p, picture)),
		gapRow(GroupAbove),
		fixedH(GroupTitleH, GroupTitle(p, ty, ColourLabel, ColourHint, nil)),
		gapRow(GroupBelow),
		fixedH(ColourBoxH, GroupBox(p, colour)),
		gapRow(GroupAbove),
	}
	return scrollingColumn(st, j.col, j.bars, append(items, board...))
}

func TypographyTab(p Palette, ty Type, faces layout.Widget, scale []layout.Widget, st *list.State, j judged) layout.Widget {
	items := []layout.Widget{
		fixedH(GroupTitleH, GroupTitle(p, ty, FaceLabel, FaceHint, nil)),
		gapRow(GroupBelow),
		fixedH(FaceBoxH, GroupBox(p, faces)),
		gapRow(GroupAbove),
	}
	return scrollingColumn(st, j.col, j.bars, append(items, scale...))
}

func gapRow(h unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(h))}
	}
}

func CodeTab(p Palette, ty Type, faces, list, preview layout.Widget) layout.Widget {
	column := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			rigid(fixedH(GroupTitleH, GroupTitle(p, ty, FaceLabel, FaceHint, nil))),
			spacer(GroupBelow),
			rigid(fixedH(FaceBoxH, GroupBox(p, faces))),
			spacer(GroupAbove),
			layout.Flexed(1, TitledBox(p, ty, StyleLabel, StyleHint, list)),
		)
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			rigid(fixedW(StyleW, column)),
			layout.Rigid(layout.Spacer{Width: Gap}.Layout),
			layout.Flexed(1, TitledBox(p, ty, PreviewLabel, PreviewHint, preview)),
		)
	}
}

func TitledBox(p Palette, ty Type, title, hint string, box layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			rigid(fixedH(GroupTitleH, GroupTitle(p, ty, title, hint, nil))),
			spacer(GroupBelow),
			layout.Flexed(1, box),
		)
	}
}

// The picture's and the syntax style's hints are answers about the state on
// screen and are worked out per emission. Every hint is a sentence.
const (
	ColourHint     = "Where the platform paints its accent, this colour stands."
	ColourRowLabel = "Colour"
	FaceHint       = "The typeface a code block is set in."
)

// The hint stands beside the title and not at the trailing edge: the platform
// never separates the two, and its own captions stand inside the box under the
// title they explain.
func GroupTitle(p Palette, ty Type, title, hint string, control layout.Widget) layout.Widget {
	slots := []slot{{leading, 0, Line(ty, ty.Title, p.Text, title)}}
	if control != nil {
		slots = append(slots, slot{at: trailing, w: control})
	}
	if hint != "" {
		slots = append(slots, slot{leading, 0, Line(ty, ty.Small, p.Muted, hint)})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return centreRow(gtx, gtx.Dp(GroupTitleH), gtx.Dp(Gap), slots...)
	}
}

func GroupBox(p Palette, inner layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		fillRRect(gtx, image.Rectangle{Max: size}, gtx.Dp(BoxRadius), p.Surface)
		gtx = typeset.WithFill(gtx, p.Surface)
		return layout.Inset{
			Top: BoxPad, Bottom: BoxPad, Left: BoxInset, Right: BoxInset,
		}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			inner(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
}

// The column is the box's full size and draws the box's padding inside itself,
// so its bar is drawn at the box's trailing edge, never inset by the padding.
func ColumnBox(p Palette, column layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		r := image.Rectangle{Max: size}
		fillRRect(gtx, r, gtx.Dp(BoxRadius), p.Surface)
		gtx = typeset.WithFill(gtx, p.Surface)
		defer clip.UniformRRect(r, gtx.Dp(BoxRadius)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(size)
		column(gtx)
		return layout.Dimensions{Size: size}
	}
}

// Nothing above the row belongs to the platform, so three of the window's
// controls are in it, on its centre line, with the row starting past them. The
// run of the row that holds nothing is what the window is dragged by: the press
// that would have gone to a title bar has nowhere else to go.
func TitleRow(p Palette, ty Type, control layout.Widget) layout.Widget {
	slots := []slot{{leading, 0, AppTitle(p, ty)}}
	if control != nil {
		slots = append(slots, slot{at: trailing, w: control})
	}
	return func(gtx layout.Context) layout.Dimensions {
		dims, free := centreRowFree(gtx, gtx.Dp(TitleH), gtx.Dp(Gap), slots...)
		desktop.DragBand(gtx, free)
		return dims
	}
}

// Nothing is drawn in that run and no drag is declared over it: the window's
// control buttons are there, and a move action over them would fight them for
// the press.
func reserve(d unit.Dp, w layout.Widget) layout.Widget {
	if d <= 0 {
		return w
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: d}.Layout(gtx, w)
	}
}

func AppTitle(p Palette, ty Type) layout.Widget {
	return Line(ty, ty.Head, p.Text, AppName)
}

// The line takes the row's full height rather than a line box of its own, so a
// role set larger than the running text is centred in the row instead of
// clipped by a height written down beside it.
func Line(ty Type, style textdraw.TextStyle, col stdcolor.NRGBA, s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := min(natural(gtx, ty.Shaper, style, s), gtx.Constraints.Max.X)
		if w <= 0 || s == "" {
			return layout.Dimensions{}
		}
		size := image.Pt(w, gtx.Constraints.Max.Y)
		fillText(gtx, ty.Shaper, style, image.Rectangle{Max: size}, 0, 0.5, col, s)
		return layout.Dimensions{Size: size}
	}
}

// The mat leads because it is what the cards are read against: a colour pulled
// out of a picture is judged by looking from the swatch back to the thing it
// came from.
func PictureRow(p Palette, ty Type, m Model, src paint.ImageOp, clicks []gesture.Click) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		mat := gtx.Dp(ThumbW)
		at(gtx, image.Point{}, func(gtx layout.Context) {
			gtx.Constraints = layout.Exact(image.Pt(mat, size.Y))
			Thumbnail(p, ty, m, src)(gtx)
		})
		lead := mat + gtx.Dp(BoxInset)
		if lead >= size.X {
			return layout.Dimensions{Size: size}
		}
		at(gtx, image.Pt(lead, 0), func(gtx layout.Context) {
			gtx.Constraints = layout.Exact(image.Pt(size.X-lead, size.Y))
			SwatchRow(p, ty, m, clicks)(gtx)
		})
		return layout.Dimensions{Size: size}
	}
}

// The name leads because that is where the platform puts one.
func ColourRow(p Palette, ty Type, m Model, hex layout.Widget, swatch *gesture.Click) layout.Widget {
	name, hint, hintColor := IdentityName(m), IdentityHint(m), p.CardMuted
	if m.Problem != "" {
		hint, hintColor = m.Problem, p.Problem
	}
	slots := []slot{
		{leading, 0, Line(ty, ty.Body, p.CardText, ColourRowLabel)},
		{trailing, 0, fixed(HexW, hex)},
		{trailing, 0, Chip(p, m, swatch)},
		{leading, 0, Line(ty, ty.Body, p.CardText, name)},
		{leading, 0, Line(ty, ty.Small, hintColor, hint)},
	}
	return func(gtx layout.Context) layout.Dimensions {
		return centreRow(gtx, gtx.Constraints.Max.Y, gtx.Dp(Gap), slots...)
	}
}

// The chip has a hairline of its own: a picture's palest colour is a legal
// choice, and a near-white chip on a near-white box with no boundary looks like
// a box that failed to draw.
func Chip(p Palette, m Model, click *gesture.Click) layout.Widget {
	col, ok := m.Color()
	return func(gtx layout.Context) layout.Dimensions {
		if !ok {
			return layout.Dimensions{}
		}
		size := image.Pt(gtx.Dp(ChipW), gtx.Dp(ChipH))
		r := image.Rectangle{Max: size}
		fillRRect(gtx, r, gtx.Dp(InnerR), col)
		strokeRRect(gtx, r, gtx.Dp(InnerR), gtx.Dp(Hairline), p.Edge)
		// A rounded clip is a path, and with that path the text drawn after it
		// on the Colours tab is antialiased one or two levels differently.
		area := clip.Rect(r).Push(gtx.Ops)
		click.Add(gtx.Ops)
		area.Pop()
		pointershape.Over(gtx.Ops, r, pointer.CursorPointer)
		for {
			e, ok := click.Update(gtx.Source)
			if !ok {
				break
			}
			if e.Kind == gesture.KindClick {
				mvu.MessageOp{Message: OpenDialog{}}.Add(gtx.Ops)
			}
		}
		return layout.Dimensions{Size: size}
	}
}

func Footer(p Palette, c tokens.PlatformColors, ty Type, m Model, click *gesture.Click) layout.Widget {
	slots := []slot{{trailing, 0, KeepButton(c, ty, m, click)}}
	if m.Problem != "" {
		slots = append(slots, slot{leading, 0, Line(ty, ty.Small, p.Problem, m.Problem)})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return centreRow(gtx, gtx.Dp(FooterH), gtx.Dp(Gap), slots...)
	}
}

func fixedH(h unit.Dp, inner layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(h))
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return inner(gtx)
	}
}

// A titled group beside another one needs its child to fill the width: a child
// left to ask for its own width would report the widest word in it.
func fixedW(w unit.Dp, inner layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(w))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return inner(gtx)
	}
}

func fixed(w unit.Dp, inner layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(w))
		return inner(gtx)
	}
}

// It is the published button component rather than something drawn here,
// because it is the one control in this window that is not part of the frame:
// it is the thing the window is for once the looking is done.
func KeepButton(c tokens.PlatformColors, ty Type, m Model, click *gesture.Click) layout.Widget {
	title, emphasis := KeepTitle, button.Filled
	if m.IsKept() {
		title, emphasis = KeptTitle, button.Tonal
	}
	draw := button.Render(ty.Shaper, title, c, tokens.Spacing, tokens.Radius, ty.Role, tokens.Comfortable,
		button.RenderState{Emphasis: emphasis, Hovered: click.Hovered(), Pressed: click.Pressed(),
			Surface: c.WindowBackground})
	return func(gtx layout.Context) layout.Dimensions {
		// The component fills the width it is offered, so it is given a fixed
		// width and keeps its size whichever of the two words is on it.
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(KeepW))
		dims := draw(gtx)
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		click.Add(gtx.Ops)
		area.Pop()
		for {
			e, ok := click.Update(gtx.Source)
			if !ok {
				break
			}
			if e.Kind == gesture.KindClick {
				mvu.MessageOp{Message: KeepColor{}}.Add(gtx.Ops)
			}
		}
		return dims
	}
}

// With nothing dropped the mat shows the invitation to drop a picture, which is
// the only way a target with no edges of its own is discovered.
func Thumbnail(p Palette, ty Type, m Model, src paint.ImageOp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		r := image.Rectangle{Max: size}
		fill, edge, width := p.Backdrop, p.Edge, gtx.Dp(Hairline)
		if m.DragOver {
			fill, edge, width = p.Selection, p.Accent, gtx.Dp(Ring)
		}
		fillRRect(gtx, r, gtx.Dp(InnerR), fill)
		gtx = typeset.WithFill(gtx, fill)
		strokeRRect(gtx, r, gtx.Dp(InnerR), width, edge)
		if m.Preview == nil {
			foreground := p.CardMuted
			if m.DragOver {
				foreground = p.AccentForeground
			}
			fillText(gtx, ty.Shaper, ty.Small, r, 0.5, 0.5, foreground, "Drop")
			return layout.Dimensions{Size: size}
		}
		defer clip.UniformRRect(r, gtx.Dp(InnerR)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(size)
		layout.UniformInset(ThumbPad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return widget.Image{
					Src:      src,
					Fit:      widget.Contain,
					Position: layout.Center,
					Scale:    1 / gtx.Metric.PxPerDp,
				}.Layout(gtx)
			})
		})
		return layout.Dimensions{Size: size}
	}
}

// Where there is no colour to write, the result says so in words.
func IdentityName(m Model) string {
	col, ok := m.Color()
	if !ok {
		return "No theme colour"
	}
	return hexOf(col)
}

func IdentityHint(m Model) string {
	switch m.From {
	case FromImage:
		if m.Name != "" {
			return "from " + m.Name
		}
		return "from a picture"
	case FromHex:
		return "written in"
	}
	if m.Platform.A == 0 {
		return "this desktop reports no accent colour"
	}
	return "the " + SystemCaption() + ", and it follows it"
}

type side int

const (
	leading side = iota
	trailing
)

// The zero value for the room is the row's own gap.
type slot struct {
	at    side
	apart unit.Dp
	w     layout.Widget
}

// The middle is arithmetic and not an alignment flag: a control dy tall goes at
// h/2 - dy/2 from the top, so its middle is the row's middle for every height,
// odd or even, and even for a control taller than the row. A Flex would hand
// its children the row's own minimum on the cross axis, and a child that
// honours that minimum comes back the full height of the row and then draws
// itself at the top of it. The slots are measured in the order they are named,
// and each is offered only what the ones before it left: the first slot named
// is the last to be squeezed, and a control handed nothing takes no room and no
// gap.
func centreRow(gtx layout.Context, h, gap int, slots ...slot) layout.Dimensions {
	dims, _ := centreRowFree(gtx, h, gap, slots...)
	return dims
}

// Only the title row asks: it is in the strip a title bar would otherwise own,
// so its empty middle is the window's drag handle. The handle has to be the
// space between the controls exactly, since a handle overlapping a control
// would take the press meant for it.
func centreRowFree(gtx layout.Context, h, gap int, slots ...slot) (layout.Dimensions, image.Rectangle) {
	width := gtx.Constraints.Max.X
	calls := make([]op.CallOp, len(slots))
	sizes := make([]image.Point, len(slots))
	apart := make([]int, len(slots))
	spent, taken := 0, 0 // the controls' own widths, and the space between them
	drawn := [2]int{}
	for i, s := range slots {
		if drawn[s.at] > 0 {
			apart[i] = gtx.Dp(s.apart)
		}
		room := width - spent - taken - apart[i]
		if drawn[leading]+drawn[trailing] > 0 {
			room -= gap
		}
		macro := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, room), h)}
		sizes[i] = s.w(cgtx).Size
		calls[i] = macro.Stop()
		if sizes[i].X <= 0 {
			apart[i] = 0
			continue
		}
		if drawn[leading]+drawn[trailing] > 0 {
			taken += gap
		}
		taken += apart[i]
		spent += sizes[i].X
		drawn[s.at]++
	}
	lead, trail := 0, width
	free := image.Rect(0, 0, width, h)
	for i, s := range slots {
		if sizes[i].X <= 0 {
			continue
		}
		origin := image.Pt(lead+apart[i], h/2-sizes[i].Y/2)
		if s.at == leading {
			lead = origin.X + sizes[i].X + gap
			free.Min.X = origin.X + sizes[i].X
		} else {
			trail -= apart[i] + sizes[i].X
			origin.X = trail
			trail -= gap
			free.Max.X = origin.X
		}
		stack := op.Offset(origin).Push(gtx.Ops)
		calls[i].Add(gtx.Ops)
		stack.Pop()
	}
	// A row too narrow for its controls has them meeting or overlapping, and
	// there is no space between them to hand back.
	free.Max.X = max(free.Max.X, free.Min.X)
	return layout.Dimensions{Size: image.Pt(width, h)}, free
}

// The segments are the ones the inventory's own pages draw, so the control that
// changes appearance looks the same wherever the inventory is shown. There is a
// target per segment and not one over the pair: pressing the half already
// filled asks for the appearance that is already on, which the update treats as
// the no-op it is.
func SchemeToggle(c tokens.PlatformColors, dark bool, clicks *[2]gesture.Click) layout.Widget {
	segment := func(i int, wantDark bool) layout.FlexChild {
		draw := inventory.SchemeSegment(c, wantDark, dark == wantDark)
		press := func(gtx layout.Context, w layout.Widget) layout.Dimensions {
			dims := w(gtx)
			area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
			clicks[i].Add(gtx.Ops)
			area.Pop()
			for {
				e, ok := clicks[i].Update(gtx.Source)
				if !ok {
					break
				}
				if e.Kind == gesture.KindClick {
					mvu.MessageOp{Message: SetScheme{Dark: wantDark}}.Add(gtx.Ops)
				}
			}
			return dims
		}
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return press(gtx, draw)
		})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			segment(schemeLightSegment, false),
			segment(schemeDarkSegment, true),
		)
	}
}

const (
	schemeLightSegment = iota
	schemeDarkSegment
)

// Measured against a width nothing reaches, because the shaper truncates to
// whatever MaxWidth it is handed: measuring inside the available room would
// report the room back, and never that the string did not fit in it.
func natural(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, str string) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	return textdraw.MeasureText(gtx, shaper, style, str).X
}

// Every line of text this window draws itself goes through fillText.
func fillText(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, r image.Rectangle, ax, ay float32, fg stdcolor.NRGBA, s string) {
	style.Font = typeset.StemFontOn(gtx, style.Font, float32(style.Size), fg)
	textdraw.FillText(gtx, shaper, style, r, ax, ay, fg, s)
}

func rigid(w layout.Widget) layout.FlexChild { return layout.Rigid(w) }

func spacer(h unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: h}.Layout)
}

func fillRect(gtx layout.Context, r image.Rectangle, c stdcolor.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

func fillRRect(gtx layout.Context, r image.Rectangle, radius int, c stdcolor.NRGBA) {
	defer clip.UniformRRect(r, radius).Push(gtx.Ops).Pop()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// Inset by half the stroke width, so the whole line lands inside the rectangle
// rather than half outside it.
func strokeRRect(gtx layout.Context, r image.Rectangle, radius, width int, c stdcolor.NRGBA) {
	if width <= 0 {
		return
	}
	k := width / 2
	inner := image.Rect(r.Min.X+k, r.Min.Y+k, r.Max.X-k, r.Max.Y-k)
	// An odd width centres the stroke on a half pixel. The path is one pixel
	// smaller and moves half a pixel in, so the line covers whole pixels and
	// no part of it lands outside the rectangle.
	if width%2 == 1 {
		inner.Max = inner.Max.Sub(image.Pt(1, 1))
		defer op.Affine(f32.AffineId().Offset(f32.Pt(0.5, 0.5))).Push(gtx.Ops).Pop()
	}
	path := clip.UniformRRect(inner, max(0, radius-k)).Path(gtx.Ops)
	defer clip.Stroke{Path: path, Width: float32(width)}.Op().Push(gtx.Ops).Pop()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func hexOf(c stdcolor.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// The caller's coordinate system is left untouched.
func at(gtx layout.Context, origin image.Point, w func(gtx layout.Context)) {
	defer op.Offset(origin).Push(gtx.Ops).Pop()
	w(gtx)
}
