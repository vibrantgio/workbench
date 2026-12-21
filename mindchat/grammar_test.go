package main

// These assertions are the app's, not the token set's: the window fails them
// if somebody fills a resting expanse of it with a fill the platform keeps
// for something else, or paints a selection of its own where a pattern
// already draws the platform's.

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/sidebar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

func schemeThemed(t *testing.T, c tokens.PlatformColors) themed {
	t.Helper()
	p := PaletteFrom(c)
	typ := tokens.DefaultTypography
	avatar, err := avatarMark(p)
	if err != nil {
		t.Fatalf("avatar raster: %v", err)
	}
	return themed{
		palette: p,
		col:     c,
		avatar:  avatar,
		md:      messageMarkdownStyle(c, typ),
		typ:     typ,
		shaper:  typ.DeterministicShaper(),
		sp:      tokens.Spacing,
		rad:     tokens.Radius,
	}
}

var schemes = []struct {
	name string
	c    tokens.PlatformColors
}{
	{"light", tokens.PlatformLight},
	{"dark", tokens.PlatformDark},
}

// The weights are Rec. 601's.
func luma(c color.NRGBA) float32 {
	return 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
}

// It is the one place the mapping is stated, so a region repainted with the
// wrong name fails here rather than in a golden nobody reads.
func TestEveryRegionIsDrawnInItsPlatformFill(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			p := PaletteFrom(c)
			for _, f := range []struct {
				what string
				got  color.NRGBA
				want color.NRGBA
			}{
				{"the transcript", p.Transcript, c.ControlBackground},
				{"the conversation pane", p.Sidebar, c.SidebarMaterial},
				{"a floating surface", p.Toast, c.WindowBackground},
				{"a dialog's inset pane", p.Pane, c.CardFill},
				{"a dialog's chip", p.DialogChip, c.PushButtonFill},
				{"the open conversation's pill", p.RowSelected, sidebar.SelectionFill(c, false)},
				{"a content list's selected row", p.ListSelected, c.SelectedContentBackground},
				{"the Undo action's text", p.Accent, c.ControlAccent},
				{"a failed fetch's words", p.Error, c.SystemRed},
			} {
				if f.got != f.want {
					t.Errorf("%s is %v, want the platform's %v", f.what, f.got, f.want)
				}
			}
		})
	}
}

func TestEveryForegroundIsFlattenedOntoWhatItStandsOn(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			p := PaletteFrom(c)
			for _, f := range []struct {
				what string
				got  color.NRGBA
				want color.NRGBA
			}{
				{"a chat row's title", p.Row, vgcolor.Flatten(c.Label, c.SidebarMaterial)},
				{"the pane's heading", p.Heading, vgcolor.Flatten(c.SecondaryLabel, c.SidebarMaterial)},
				{"the pane's seam", p.Separator, vgcolor.Flatten(c.Separator, c.SidebarMaterial)},
				{"a turn's prose", p.TurnText, vgcolor.Flatten(c.Label, c.ControlBackground)},
				{"a system note", p.Note, vgcolor.Flatten(c.SecondaryLabel, c.ControlBackground)},
				{"a dialog's prose", p.FloatingText, vgcolor.Flatten(c.Label, c.WindowBackground)},
				{"a dialog's caption", p.FloatingHeading, vgcolor.Flatten(c.SecondaryLabel, c.WindowBackground)},
			} {
				if f.got != f.want {
					t.Errorf("%s is %v, want %v", f.what, f.got, f.want)
				}
				if f.got.A != 0xff {
					t.Errorf("%s carries alpha %d; a flattened foreground is opaque", f.what, f.got.A)
				}
			}
		})
	}
}

func TestTheChromeIsToldFromTheContent(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			p := PaletteFrom(tc.c)
			if p.Sidebar == p.Transcript && p.Separator == p.Sidebar {
				t.Errorf("the pane %v and the transcript %v are one fill with no seam between them; nothing tells the two regions apart", p.Sidebar, p.Transcript)
			}
		})
	}
}

// Every coverage in the document is flattened onto the surface markdown is
// told, so a body handed the wrong surface composites its own prose against
// a fill it is nowhere near.
func TestTheMessageBodyIsReadOnTheTranscript(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			p := PaletteFrom(c)
			md := messageMarkdownStyle(c, tokens.DefaultTypography)
			if md.ContentSurface != p.Transcript {
				t.Errorf("Style.ContentSurface = %v, but a message body is read on the transcript fill %v", md.ContentSurface, p.Transcript)
			}
		})
	}
}

// The sentinel is a colour no fill in this app resolves to: a row that
// painted nothing would leak it.
func TestAssistantRowPaintsTheFillItClaims(t *testing.T) {
	sentinel := color.NRGBA{R: 255, G: 0, B: 255, A: 255}
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			p := PaletteFrom(c)
			th := schemeThemed(t, c)
			size := image.Pt(560, 200)
			img := golden.Capture(t, size, func(gtx layout.Context) layout.Dimensions {
				paint.FillShape(gtx.Ops, sentinel, clip.Rect{Max: gtx.Constraints.Max}.Op())
				rows := newDocCache().Rows([]Message{{Role: RoleAssistant, Kind: KindTurn, Content: "A settled answer."}})
				return MessageRow(gtx, th, rows[0])
			})

			// Both samples are inside the row's own margins, well clear of any glyphs.
			for _, at := range []image.Point{{X: 2, Y: 2}, {X: size.X - 3, Y: 2}} {
				r, g, b, _ := img.At(at.X, at.Y).RGBA()
				got := color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff}
				if got == sentinel {
					t.Fatalf("pixel %v is the sentinel; the assistant row painted no fill", at)
				}
				if got != p.Transcript {
					t.Errorf("pixel %v = %v, want the transcript fill %v", at, got, p.Transcript)
				}
			}
		})
	}
}

// The pill is the pattern's to paint, so what is checked here is that the
// app asks it for the colour rather than deriving one.
func TestTheOpenConversationHasThePlatformsPill(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			p := PaletteFrom(c)
			if want := sidebar.SelectionFill(c, false); p.RowSelected != want {
				t.Errorf("the open conversation's fill = %v, want the pattern's pill %v", p.RowSelected, want)
			}
			if p.RowSelected == c.SelectedContentBackground {
				t.Errorf("the open conversation's fill = %v, the content list's selection; a sidebar row and a list row are two different fills here", p.RowSelected)
			}
			if p.RowActive != vgcolor.Flatten(sidebar.SelectionLabel(c, false), sidebar.SelectionFill(c, false)) {
				t.Errorf("the open conversation's title = %v, want the foreground the platform pairs with its pill", p.RowActive)
			}
			if want := sidebar.SelectionFill(c, true); p.RowSelectedUnfocused != want {
				t.Errorf("the open conversation's fill with the keys off the rail = %v, want the pattern's grey pill %v", p.RowSelectedUnfocused, want)
			}
			if want := vgcolor.Flatten(sidebar.SelectionLabel(c, true), sidebar.SelectionFill(c, true)); p.RowActiveUnfocused != want {
				t.Errorf("its title there = %v, want the foreground the platform pairs with that pill %v", p.RowActiveUnfocused, want)
			}
			if p.RowSelectedUnfocused == p.RowSelected {
				t.Errorf("both pills are %v: the rail says where the keyboard is in the pill's colour, so the two states cannot be one colour", p.RowSelected)
			}
		})
	}
}

// The number is the floating pane pattern's, read off the platform's own
// sidebar apps, and it is not derived from anything this window draws.
// Nothing beneath the buttons may move them: that is what makes the pane
// dismissible without the window's own chrome shifting under the reader's
// pointer.
func TestWindowButtonsAreMeasuredFromTheWindowsGlass(t *testing.T) {
	if got, want := WindowButtonInset, unit.Dp(pane.ButtonInsetDp); got != want {
		t.Errorf("WindowButtonInset = %v, want the pattern's %v", got, want)
	}
	if got, want := WindowButtonCenter, WindowButtonInset+WindowButtonDiameter/2; got != want {
		t.Errorf("WindowButtonCenter = %v, want %v — the centre line is the inset plus a radius", got, want)
	}
	// The stored reference measures the platform's sidebar windows at 19 in
	// from both edges; a derivation that agreed with itself but not with that
	// number would be self-consistent and wrong.
	if WindowButtonInset != 19 {
		t.Errorf("the buttons stand %v in, want the measured 19", WindowButtonInset)
	}
}

// A switch whose halves stand at two different heights makes the mark jump
// out from under the pointer that just clicked it. The pane's strip centres
// its controls on the buttons' line and the toolbar on its own middle, so the
// two are the same line only if the toolbar is exactly twice the buttons'
// centre, which this window reads off the shell rather than stating itself.
func TestBothHalvesOfTheSidebarSwitchStandOnOneLine(t *testing.T) {
	// The strip's centre is in window coordinates: the pane is set one margin
	// inside the window's top edge.
	strip := unit.Dp(PaneMargin) + unit.Dp(pane.StripDp)/2
	row := unit.Dp(shell.ToolbarDepth) / 2
	if strip != row {
		t.Errorf("the pane's strip centres its controls at %v and the toolbar at %v; a switch whose halves stand at two heights makes the mark jump", strip, row)
	}
	if got := unit.Dp(WindowButtonCenter); got != row {
		t.Errorf("the toolbar centres at %v, want the window buttons' own line %v", row, got)
	}
}

// The rule is the shell's and what this window states is the gutter, so the
// reading is taken off the shell at this window's two content origins.
func TestTheToolbarClearsTheWindowControlsOnlyWhenThePaneIsAway(t *testing.T) {
	// The measured edge is the third circle's trailing side: the leading inset
	// plus a diameter plus two pitches.
	const measuredEnd = unit.Dp(19 + 14 + 2*23)

	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	lead := func(contentX int, buttonsEnd unit.Dp) int {
		buttons, gutter := shell.ToolbarLead(gtx, contentX, transcriptInsetDp, buttonsEnd, transcriptInsetDp)
		return buttons + gutter
	}
	// With the pane standing the content column begins past the pane, which
	// is already clear of the buttons.
	standing := int(PaneMargin) + int(SidebarWidth)
	if got, want := lead(standing, measuredEnd), int(transcriptInsetDp); got != want {
		t.Errorf("with the pane standing the toolbar leads at %d, want the transcript's own inset %d — the buttons are inside the pane", got, want)
	}
	if got, want := lead(0, measuredEnd), int(measuredEnd+pane.ButtonGapDp); got != want {
		t.Errorf("with the pane away the toolbar leads at %d, want %d — the measurement carries no air of its own", got, want)
	}
	if got := lead(0, measuredEnd); got <= int(measuredEnd) {
		t.Errorf("the toolbar leads at %d, which is on top of the controls ending at %v", got, measuredEnd)
	}
	// Every platform that keeps its own decorations reports no buttons at
	// all, and there the toolbar has nothing to clear.
	if got, want := lead(0, 0), int(transcriptInsetDp); got != want {
		t.Errorf("with no window controls the toolbar leads at %d, want %d", got, want)
	}
}

func TestChatTitleShowsThePlaceholderUntilAChatEarnsAName(t *testing.T) {
	for _, name := range []string{"", "new.jsonl", "new-3.jsonl"} {
		if got, verdict := chatTitleText(name); verdict != titleMuted || got != "Untitled chat" {
			t.Errorf("chatTitleText(%q) = %q/%v, want the muted placeholder", name, got, verdict)
		}
	}
	got, verdict := chatTitleText("reactive layouts.jsonl")
	if verdict != titleNamed || got != "Reactive layouts" {
		t.Errorf("chatTitleText of a named chat = %q/%v, want %q named", got, verdict, "Reactive layouts")
	}
}

// The card is not the accent, which would draw a turn of the conversation in
// a status it does not have.
func TestTheUserTurnStandsOnThePlatformsBox(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			p := PaletteFrom(c)
			if c.CardFill == c.ControlAccent {
				t.Fatalf("the platform's box and its accent are one colour; this check cannot tell them apart")
			}
			if c.CardFill == p.Transcript {
				t.Errorf("the card fills with %v, the transcript's own fill; nothing marks the prompt as a card", c.CardFill)
			}
		})
	}
}
