package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/theme/tokens"
)

func TestChatCodeShapesInMonoFace(t *testing.T) {
	typ := tokens.DefaultTypography
	style := messageMarkdownStyle(tokens.PlatformLight, typ)
	shaper := typ.DeterministicShaper()

	if got, want := string(style.Mono), typ.Code.Typeface; got != want {
		t.Fatalf("Style.Mono = %q, want the theme Code role's %q", got, want)
	}
	if got, want := style.CodeSize, unit.Sp(typ.Code.Size); got != want {
		t.Errorf("Style.CodeSize = %v, want the Code role's %v", got, want)
	}

	// The shaper holds no system fonts, so glyphs that come back prove that the
	// mono face resolves. A Gio GlyphID packs the face index, so different glyph
	// IDs prove a different face and not only different metrics.
	shapeRun := func(f font.Font) (fixed.Int26_6, []text.GlyphID) {
		shaper.LayoutString(text.Parameters{
			Font:     f,
			PxPerEm:  fixed.I(16),
			MaxWidth: 100000,
		}, "wiiim... {mono[0] != prose}")
		var advance fixed.Int26_6
		var ids []text.GlyphID
		for g, ok := shaper.NextGlyph(); ok; g, ok = shaper.NextGlyph() {
			advance += g.Advance
			ids = append(ids, g.ID)
		}
		return advance, ids
	}
	monoAdvance, monoIDs := shapeRun(font.Font{Typeface: style.Mono})
	if len(monoIDs) == 0 {
		t.Fatalf("Mono typeface %q shaped no glyphs; the face did not resolve in the theme shaper", style.Mono)
	}
	robotoAdvance, robotoIDs := shapeRun(font.Font{Typeface: "Roboto"})
	if monoAdvance == robotoAdvance {
		t.Errorf("mono advance %v equals proportional Roboto's; %q likely fell back to Roboto", monoAdvance, style.Mono)
	}
	if glyphIDsEqual(monoIDs, robotoIDs) {
		t.Errorf("mono and Roboto shaped to identical glyph IDs; the two requests collapsed onto one face")
	}

	body := "Try `wiiim` inline:\n\n```go\nfunc main() { wiiim := \"....\" }\n```\n"
	propStyle := style
	propStyle.Mono = "Roboto"
	size := image.Pt(640, 360)
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	a := golden.Capture(t, size, chatScene(testThemed(t, style), body, bg))
	b := golden.Capture(t, size, chatScene(testThemed(t, propStyle), body, bg))
	if n := golden.PixelDiff(a, b); n <= 0 {
		t.Errorf("the answer renders identically with Mono forced to Roboto (%d pixels differ); code is not shaping in the mono face", n)
	}
}

func TestTheChromaStyleFollowsTheAppearance(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    tokens.PlatformColors
		dark bool
	}{
		{"light", tokens.PlatformLight, false},
		{"dark", tokens.PlatformDark, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			if got := isDarkColor(c.ControlBackground); got != tc.dark {
				t.Errorf("isDarkColor(ControlBackground) = %v, want %v — the chroma style would follow the wrong appearance", got, tc.dark)
			}
			md := messageMarkdownStyle(c, tokens.DefaultTypography)
			if md.Highlight == nil {
				t.Error("messageMarkdownStyle left Highlight nil; chroma highlighting is the app's opt-in")
			}
		})
	}
}

// It builds the snapshot as ContentLayer builds it for one theme emission.
func testThemed(t *testing.T, md markdown.Style) themed {
	t.Helper()
	c := tokens.PlatformLight
	p := PaletteFrom(c)
	typ := tokens.DefaultTypography
	avatar, err := avatarMark(p)
	if err != nil {
		t.Fatalf("avatar raster: %v", err)
	}
	return themed{palette: p, col: c, avatar: avatar, md: md, typ: typ, shaper: typ.DeterministicShaper(), sp: tokens.Spacing, rad: tokens.Radius}
}

func chatScene(th themed, body string, bg color.NRGBA) layout.Widget {
	rows := newDocCache().Rows([]Message{{Role: RoleAssistant, Kind: KindTurn, Content: body}})
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return MessageRow(gtx, th, rows[0])
	}
}

func glyphIDsEqual(a, b []text.GlyphID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
