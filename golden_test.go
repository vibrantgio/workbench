package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/patterns/hero"
	"github.com/vibrantgio/theme/tokens"
)

var windowFrameSize = image.Pt(int(winW), int(winH))

// Anti-aliased rounded corners vary slightly between GPU contexts, which is
// enough to fail a pixel-exact diff on a page of groups and buttons.
var sharpRadius = tokens.RadiusScale{}

// A stored render has to shape with the pinned shaper: Roboto and nothing the
// machine happens to own.
func staticThemed(colors tokens.PlatformColors) themed {
	typ := tokens.DefaultTypography
	return themed{
		components: golden.StaticTheme(colors, golden.WithRadius(sharpRadius)),
		color:      colors,
		spacing:    tokens.Spacing,
		radius:     sharpRadius,
		typ:        typ,
		shaper:     typ.DeterministicShaper(),
	}
}

// The animated 3D field is driven by the clock, so it has no one frame to
// store; the plane it is keyed to stands in for it.
func page(tok themed, model Model) layout.Widget {
	return golden.OnWindow(tok.color, golden.Stack(backdrop.Widget(windowPlane(tok.color)), pageContent(tok, model)))
}

// It is separate from page so the whole-window render can put the strip inset
// between the plane and the page.
func pageContent(tok themed, model Model) layout.Widget {
	props := HeroProps
	props.Shaper = tok.shaper
	// tok.components is static (rx.Of throughout), so First() resolves
	// synchronously.
	heroW, _ := hero.Hero(rx.Of(tok.components), props).First()
	clicks := make([]widget.Clickable, len(Apps))
	return View(tok, heroW, clicks, model)
}

func TestWindowGolden(t *testing.T) {
	for _, tc := range []struct {
		name   string
		colors tokens.PlatformColors
	}{
		{"light-window", tokens.PlatformLight},
		{"dark-window", tokens.PlatformDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			golden.Render(t, tc.name, windowFrameSize, page(staticThemed(tc.colors), Model{}))
		})
	}
}

// A pair of goldens recorded from the same tokens would hide two schemes that
// are one render drawn twice.
func TestSchemesDiffer(t *testing.T) {
	light := golden.Capture(t, windowFrameSize, page(staticThemed(tokens.PlatformLight), Model{}))
	dark := golden.Capture(t, windowFrameSize, page(staticThemed(tokens.PlatformDark), Model{}))
	if n := golden.PixelDiff(light, dark); n == 0 {
		t.Error("the light and dark windows render identically")
	}
}
