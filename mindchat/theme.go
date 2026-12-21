package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/sidebar"
	"github.com/vibrantgio/textdraw"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// Every alpha-carrying name is flattened onto the fill it lands on, in encoded
// sRGB, so what Gio is handed is opaque.
type Palette struct {
	Sidebar   color.NRGBA // conversation-pane fill — the chrome material
	Separator color.NRGBA // the pane header's seam, over the chrome
	Heading   color.NRGBA // pane heading and chrome symbols
	Row       color.NRGBA // chat-row text on the chrome
	RowActive color.NRGBA // text on the selected row's pill
	// The chat row's mark is drawn in it, except on the selected row, where the
	// mark takes RowActive with the name.
	RowSymbol color.NRGBA
	// patterns/sidebar draws this pill, and this app does not paint it itself. A
	// sidebar row does not tint under the pointer on this platform, so there is no
	// hovered fill beside it.
	RowSelected color.NRGBA
	// The grey pill and its accent foreground while the rail does not hold the
	// keyboard. patterns/sidebar draws them.
	RowSelectedUnfocused color.NRGBA
	RowActiveUnfocused   color.NRGBA
	// The Undo action's text and the checked box in the Settings window use it.
	Accent     color.NRGBA
	Transcript color.NRGBA
	// Both turns' text and the assistant's avatar symbol use it. One colour serves
	// both turns, because the card, not a second grey, tells them apart.
	TurnText color.NRGBA
	// The system note's foreground.
	Note color.NRGBA
	// The title over the dialog's template chips, on the dialog's plane.
	ChipText color.NRGBA
	// The fill of a chip inside the settings dialog. It does not tint under the
	// pointer.
	DialogChip color.NRGBA
	// The undo bar's fill. The caller draws its shadow.
	Toast color.NRGBA
	// The fill of a small inset region inside a form. It has no hairline and no
	// shadow.
	Pane color.NRGBA
	// Text over a floating surface, flattened onto that surface's plane and not
	// onto the chrome that Row and Heading are flattened onto.
	FloatingText    color.NRGBA
	FloatingHeading color.NRGBA
	// The selected row of a content list. A content list's selected row and a
	// sidebar's are two different colours on this platform.
	ListSelected     color.NRGBA
	ListSelectedText color.NRGBA
	Error            color.NRGBA // settings fetch-error text
}

func PaletteFrom(c tokens.PlatformColors) Palette {
	chrome := c.SidebarMaterial
	content := c.ControlBackground
	floating := c.WindowBackground
	return Palette{
		Sidebar:              chrome,
		Separator:            vgcolor.Flatten(c.Separator, chrome),
		Heading:              vgcolor.Flatten(c.SecondaryLabel, chrome),
		Row:                  vgcolor.Flatten(c.Label, chrome),
		RowActive:            vgcolor.Flatten(sidebar.SelectionLabel(c, false), sidebar.SelectionFill(c, false)),
		RowSymbol:            vgcolor.Flatten(sidebar.SymbolForeground(c, false, false), chrome),
		RowSelected:          sidebar.SelectionFill(c, false),
		RowSelectedUnfocused: sidebar.SelectionFill(c, true),
		RowActiveUnfocused: vgcolor.Flatten(
			sidebar.SelectionLabel(c, true), sidebar.SelectionFill(c, true)),
		Accent:          c.ControlAccent,
		Transcript:      content,
		TurnText:        vgcolor.Flatten(c.Label, content),
		Note:            vgcolor.Flatten(c.SecondaryLabel, content),
		ChipText:        vgcolor.Flatten(c.Label, c.PushButtonFill),
		DialogChip:      c.PushButtonFill,
		Toast:           floating,
		Pane:            c.CardFill,
		FloatingText:    vgcolor.Flatten(c.Label, floating),
		FloatingHeading: vgcolor.Flatten(c.SecondaryLabel, floating),

		ListSelected:     c.SelectedContentBackground,
		ListSelectedText: vgcolor.Flatten(c.AlternateSelectedControlText, c.SelectedContentBackground),

		Error: c.SystemRed,
	}
}

// Stated rather than left to coincide with the field's platform default.
func promptFieldSurface(c tokens.PlatformColors) color.NRGBA { return c.ControlBackground }

// A zero weight means unset.
func roleFont(role tokens.TextStyle) font.Font {
	return typeset.Font(role, font.Normal)
}

// The single-line ellipsis truncation is the app's own convention for chrome
// text.
func roleText(role tokens.TextStyle) textdraw.TextStyle {
	return textdraw.TextStyle{
		Font:      roleFont(role),
		Alignment: textdraw.Start,
		Size:      unit.Sp(role.Size),
		MaxLines:  1,
		Truncator: "…",
	}
}

// Rec. 601 luma below mid-grey selects the dark chroma style for code
// highlighting.
func isDarkColor(c color.NRGBA) bool {
	luma := 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
	return luma < 128
}

const (
	ChatPaneWidth unit.Dp = 794

	TurnMeasure unit.Dp = 540

	// The card's width: 432 dp of prose plus the card's S4 inset, 16 dp, on each
	// side. Its prose stops a fifth short of the answer's, so the two turns differ
	// by shape as well as by side.
	UserCardMeasure unit.Dp = 432 + 2*16

	// The air every turn keeps off the transcript's edges and its neighbours.
	TurnInset unit.Dp = 12

	// The column the assistant's mark stands in; the answer is indented past it.
	AvatarGutter unit.Dp = 50

	AvatarSize     unit.Dp = 40
	DeleteIconSize unit.Dp = 16
	AddIconSize    unit.Dp = 18
	UndoBarRadius  unit.Dp = 6
	UndoBarMargin  unit.Dp = 24

	SidebarWidth = sidebar.ExpandedWidth

	// The air the input bar keeps off the window's edges, the inset of the
	// conversation pane off the window's leading, top and bottom edges, and the air
	// the pane's top strip keeps at its trailing end.
	PaneMargin = pane.MarginDp

	RenameFieldHeight unit.Dp = 48

	// A bordered control in a window's body draws at the height of the save
	// dialog's controls and not the band's. MEASURED, save-dialog-{light,dark}.png:
	// every control on that sheet, the push buttons and both pop-ups, runs 24 px.
	SettingsSegmentsHeight = unit.Dp(tokens.ComfortableControlHeight)
	// The same bordered control in the same body, so the same 24. What the platform
	// insets the mark by inside a control that small is unmeasured: no stored
	// capture holds its own pair under a list, so the mark keeps the icon set's own
	// box.
	SettingsAddRemoveHeight = SettingsSegmentsHeight
	// DERIVED: no measurement gives the height, and four rows keep the Settings
	// window under the height of a small screen. The window does not grow when the
	// user adds a provider.
	SettingsListRows   = 4
	SettingsWellHeight = 3*SettingsPaneInset + SettingsListRows*SettingsRowHeight + SettingsAddRemoveHeight
	// The Name row's sentence has its row in every state, so the Settings window
	// does not change its height while the user types.
	SettingsFormHeight = SettingsSegmentsHeight +
		3*SettingsRowGap +
		3*SettingsFieldHeight +
		3*SettingsCaptionRow
	SettingsProvidersHeight         = SettingsWellHeight + SettingsWellGap + SettingsFormHeight
	SettingsRowHeight       unit.Dp = 28
	// MEASURED, save-dialog-{light,dark}.png: the "Tags:" field's box runs y
	// 243-269, 27 px, its edge rows included, in both appearances. The density's
	// text field height is that 27.
	SettingsFieldHeight unit.Dp = 27
	// MEASURED, save-dialog-{light,dark}.png: the focused "Save As:" field's box
	// ends at y=232 and the "Tags:" box below it begins at y=243, ten clear rows;
	// eleven stand under "Tags:" before the "Where:" pop-up, so the air is the
	// constant and the control's height varies.
	SettingsRowGap unit.Dp = 10
	// MEASURED, save-dialog-{light,dark}.png, identical in both appearances: the
	// sheet's row labels "Save As:", "Tags:" and "Where:" all end at column
	// x=255 whatever their length, and every field and pop-up beside them begins
	// its box at x=264.
	SettingsLabelGap unit.Dp = 8
	// Applied between the API-key field, its verdict and the re-check control.
	// MEASURED, save-dialog-{light,dark}.png: the sheet's two answers run x
	// 359-432 and x 441-514, eight clear columns between them, in both
	// appearances.
	SettingsControlGap unit.Dp = 8
	// The air between the list of providers and the form under it.
	SettingsWellGap    unit.Dp = 12
	SettingsCaptionRow unit.Dp = 22
	SettingsIconBtn    unit.Dp = 18
	SettingsPaneInset  unit.Dp = 6
	// The row is the closed picker's height and no more, so the label beside it
	// centres on the control and not on slack under it. MEASURED,
	// save-dialog-{light,dark}.png: the "Where:" and "File Format:" pop-up boxes
	// run y 281-304 and y 336-359, 24 px in both appearances.
	SelectRowHeight unit.Dp = 24
	// A cap and not the drawn width: the trigger is sized to its title and clamped
	// to this.
	ToolbarWidth unit.Dp = 230
	// The width of the header picker's floating surface.
	MenuWidth unit.Dp = 260
	// Only the header's model menu uses it: the Settings window's field takes the
	// window's available room. It is a share of the window rather than a count of
	// rows, so the menu fits the window with its host still visible: 320 dp is
	// under half the 768 dp window this app is drawn for.
	MenuMaxHeight unit.Dp = 320
)

// The window controls are measured from the window's own glass and from nothing
// drawn beneath them: a control that belongs to the window cannot shift because
// a pane the reader dismissed used to be behind it.
var windowButtonRun = pane.Buttons

var (
	WindowButtonDiameter = windowButtonRun.Diameter
	WindowButtonInset    = windowButtonRun.Leading
	WindowButtonCenter   = windowButtonRun.Center
)

// Every line of text this window draws with its own font goes through it.
func fillText(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, r image.Rectangle, ax, ay float32, fg color.NRGBA, s string) {
	style.Font = typeset.StemFontOn(gtx, style.Font, float32(style.Size), fg)
	textdraw.FillText(gtx, shaper, style, r, ax, ay, fg, s)
}
