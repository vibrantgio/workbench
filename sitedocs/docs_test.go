package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/tokens"
)

const (
	docsFrameW = 1000
	docsFrameH = 700
)

var docsFrameSize = image.Pt(docsFrameW, docsFrameH)

// The Go fence gives the mono-face proof real code pixels to move.
const monoProofSource = "# Mono proof\n\nProse before the fence.\n\n```go\nfunc main() {\n\twiiim := \"{mono[0] != prose}\"\n\t_ = wiiim\n}\n```\n"

// The app's shaper holds no system fonts, so glyphs coming back proves that
// the typeface resolves. 'w', 'i', 'm' and '.' collapse to one width only
// under a mono face. A Gio GlyphID packs the face index, so differing glyph
// IDs prove face identity, not just metrics.
func TestDocsCodeShapesInMonoFace(t *testing.T) {
	typ := tokens.DefaultTypography
	style := docsMarkdownStyle(tokens.PlatformLight, typ)
	shaper := typ.DeterministicShaper()

	if got, want := string(style.Mono), typ.Code.Typeface; got != want {
		t.Fatalf("Style.Mono = %q, want the theme Code role's %q", got, want)
	}
	if got, want := style.CodeSize, unit.Sp(typ.Code.Size); got != want {
		t.Errorf("Style.CodeSize = %v, want the Code role's %v", got, want)
	}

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

	propStyle := style
	propStyle.Mono = "Roboto"
	monoDoc := markdown.NewDocument(markdown.Parse([]byte(monoProofSource)))
	propDoc := markdown.NewDocument(markdown.Parse([]byte(monoProofSource)))
	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	bar := columnBar(tokens.PlatformLight, desktop.ScrollBarsWhenScrolling)
	a := golden.Capture(t, docsFrameSize, scene(func(gtx layout.Context) layout.Dimensions {
		return drawGuideDoc(gtx, monoDoc, shaper, style, bar)
	}, bg))
	b := golden.Capture(t, docsFrameSize, scene(func(gtx layout.Context) layout.Dimensions {
		return drawGuideDoc(gtx, propDoc, shaper, propStyle, bar)
	}, bg))
	if n := golden.PixelDiff(a, b); n <= 0 {
		t.Errorf("guide document renders identically with Mono forced to Roboto (%d pixels differ); code is not shaping in the mono face", n)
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
