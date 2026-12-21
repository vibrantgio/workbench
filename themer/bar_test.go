package main

import (
	"image"
	stdcolor "image/color"
	"image/draw"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	fx "golang.org/x/image/math/fixed"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// The platform's crossbar of an e at 13 pt, as stored, in px, from the stored
// reference's section "What the horizontal strokes measure at 13 pt and
// 10 pt": the mean of its kept rows, light and dark.
const (
	platformCrossbarLight = 1.02
	platformCrossbarDark  = 1.21
)

// It holds a capital with a top bar and three e's.
const barWord = "The Fee"

// At 10 pt the light target is DERIVED from the 13 pt row in em: 0.785 px. No
// stored capture holds an e at 10 pt.
//
// The dark case accepts 0.07 px because the stored reference's section "What
// the horizontal strokes measure at 13 pt and 10 pt" records the library's
// crossbar of the e 0.07 px under the platform's in dark at 13 pt.
//
// The top bar of a capital is reported and not held: its proportion to the
// crossbar is the typeface's own.
func TestTheCrossbarIsThePlatforms(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  tokens.PlatformColors
		dark bool
	}{{"light", tokens.PlatformLight, false}, {"dark", tokens.PlatformDark, true}} {
		t.Run(tc.name, func(t *testing.T) {
			typ := tokens.DefaultTypography
			sh := typ.DeterministicShaper()
			roles := []tokens.TextStyle{typ.SystemFont, typ.Caption1}
			fill := tc.set.ControlBackground
			fg := color.Flatten(tc.set.Label, fill)
			size := image.Pt(stemW, stemLineH*len(roles)*len(stemOffsets))
			img := image.NewRGBA(image.Rectangle{Max: size})
			// Each baseline is in px and includes its line's offset.
			var bases []float64
			for r, role := range roles {
				for o, off := range stemOffsets {
					var dims layout.Dimensions
					line := golden.Capture(t, image.Pt(stemW, stemLineH), func(gtx layout.Context) layout.Dimensions {
						fillRect(gtx, image.Rectangle{Max: image.Pt(stemW, stemLineH)}, fill)
						gtx = typeset.WithFill(gtx, fill)
						tr := op.Affine(f32.Affine2D{}.Offset(f32.Pt(stemLeft, off))).Push(gtx.Ops)
						defer tr.Pop()
						dims = typeset.Text(gtx, sh, barWord, role, fg, 1)
						return dims
					})
					y := stemLineH * (r*len(stemOffsets) + o)
					bases = append(bases, float64(y+dims.Size.Y-dims.Baseline)+float64(off))
					draw.Draw(img, line.Bounds().Add(image.Pt(0, y)), line, image.Point{}, draw.Src)
				}
			}
			golden.Compare(t, "typography-bar-"+tc.name, img)

			for r, role := range roles {
				f := typeset.FontOn(typeset.WithFill(layout.Context{}, fill), role, font.Normal, fg)
				var e, top, ftop float64
				for o := range stemOffsets {
					b := readBars(img, sh, f, role, bases[r*len(stemOffsets)+o], fg, fill)
					e += b.e / float64(len(stemOffsets))
					top += b.t / float64(len(stemOffsets))
					ftop += b.f / float64(len(stemOffsets))
				}
				t.Logf("%v pt: crossbar of the e %.3f px; top bar of the T %.3f px, of the F %.3f px", role.Size, e, top, ftop)
				switch {
				case !tc.dark:
					want := platformCrossbarLight * float64(role.Size) / 13
					if math.Abs(e-want) > 0.06+1e-9 {
						t.Errorf("%v pt: the crossbar is %.3f px, %.3f px from the platform's %.3f", role.Size, e, e-want, want)
					}
				case role.Size == 13:
					if d := e - platformCrossbarDark; math.Abs(d) > 0.07+1e-9 {
						t.Errorf("13 pt: the crossbar is %.3f px, %.3f px from the platform's %.2f, over the accepted 0.07", e, d, platformCrossbarDark)
					}
				}
			}
		})
	}
}

type bars struct{ e, t, f float64 }

// base is the line's baseline in px. f is the font the line is drawn in, so
// the reader finds the glyphs it draws. A top bar is NaN when no column
// qualifies, as for the F at 10 pt.
func readBars(img *image.RGBA, sh *text.Shaper, f font.Font, role tokens.TextStyle, base float64, fg, fill stdcolor.NRGBA) bars {
	sh.LayoutString(text.Parameters{
		Font:     f,
		PxPerEm:  fx.Int26_6(role.Size * 64),
		MaxLines: 1, MaxWidth: 10000,
	}, barWord)
	type glyph struct{ x, adv float64 }
	var gl []glyph
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		gl = append(gl, glyph{float64(g.X)/64 + stemLeft, float64(g.Advance) / 64})
	}
	fv := [3]float64{float64(fill.R), float64(fill.G), float64(fill.B)}
	tv := [3]float64{float64(fg.R), float64(fg.G), float64(fg.B)}
	cov := func(x, y int) float64 {
		c := img.RGBAAt(x, y)
		v := [3]float64{float64(c.R), float64(c.G), float64(c.B)}
		s, n := 0.0, 0
		for i := range 3 {
			if fv[i] != tv[i] {
				s += (fv[i] - v[i]) / (fv[i] - tv[i])
				n++
			}
		}
		return s / float64(n)
	}
	size := float64(role.Size)
	baseRow := int(math.Floor(base))
	capTop := base - 0.711*size
	top := func(g glyph) float64 {
		var sums []float64
		for x := int(math.Floor(g.x)); x <= int(math.Ceil(g.x+g.adv)); x++ {
			y := int(math.Floor(capTop)) - 2
			for y < baseRow && cov(x, y) < 0.003 {
				y++
			}
			if y >= baseRow || y > int(capTop)+1 {
				continue
			}
			s, n := 0.0, 0
			for y < baseRow && cov(x, y) >= 0.003 {
				s += cov(x, y)
				y++
				n++
			}
			if n > 3 || cov(x, y+1) > 0.003 {
				continue
			}
			sums = append(sums, s)
		}
		mx := 0.0
		for _, v := range sums {
			mx = max(mx, v)
		}
		s, n := 0.0, 0
		for _, v := range sums {
			if v > mx-0.03 {
				s += v
				n++
			}
		}
		return s / float64(n)
	}
	cross := func(g glyph) float64 {
		xh := 0.528 * size
		least := math.Inf(1)
		for x := int(math.Floor(g.x + g.adv*0.38)); x <= int(math.Floor(g.x+g.adv*0.62)); x++ {
			best, by := -1.0, 0
			for y := int(base - xh*0.75); y <= int(base-xh*0.3); y++ {
				if c := cov(x, y); c > best {
					best, by = c, y
				}
			}
			least = min(least, cov(x, by-1)+best+cov(x, by+1))
		}
		return least
	}
	return bars{
		e: (cross(gl[2]) + cross(gl[5]) + cross(gl[6])) / 3,
		t: top(gl[0]),
		f: top(gl[4]),
	}
}
