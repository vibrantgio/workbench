package main

import (
	"image"
	"math"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/vibrantgio/noise"
	"github.com/vibrantgio/theme/tokens"

	"github.com/vibrantgio/seen"
	seencolor "github.com/vibrantgio/seen/color"
	seengio "github.com/vibrantgio/seen/context/gio"
	"github.com/vibrantgio/seen/face"
	"github.com/vibrantgio/seen/layer/nsort"
	"github.com/vibrantgio/seen/quaternion"
	"github.com/vibrantgio/seen/shape"
)

// The patch is centred, so its symmetric overfill margins cover every window
// edge even under noise displacement.

// Tuned by eye at every window size from 1000×680 up to a 3008×1692 (6K)
// display.
const (
	triangleSizePx = 70.0 // world size of one triangle; on-screen size is constant at every window size

	// The perspective distance is fixed instead of following the window height,
	// and the patch centre is pinned at a constant depth past the tilted patch's
	// half-depth, so the near edge never crosses the near plane and regrowing the
	// field never rescales it.
	cameraDist = 2200.0
	pushback   = -700.0

	// Perspective foreshortens the tilted patch's far (top) edge, so the world
	// must extend past the screen for that narrowed edge to still span the top
	// corners, also under the ±noiseAmplitude vertex drift.
	coverMarginX = 1.4
	coverMarginY = 1.5
	growStep     = 256.0 // dp of slack per regrow, so a resize drag rebuilds in chunks

	// Visible shimmer scales with screen-space travel per frame, which
	// amplitude dominates rather than speed: a low amplitude keeps each
	// vertex's projected motion sub-pixel, so even a brisk time scale reads
	// smooth.
	noiseSpeed     = 5e-4
	noiseAmplitude = 0.15
)

type fieldPalette struct {
	hue    float64
	spread float64
	sat    float64
	lit    float64
}

// The value range keeps the field a faint backdrop, deep colours on a dark
// plane and pastel on a light one, so the hero text and the groups floating on
// it stay readable.
func paletteFrom(c tokens.PlatformColors) fieldPalette {
	hue, _, _ := rgbToHSL(c.ControlAccent)
	_, _, backLit := rgbToHSL(c.WindowBackground)
	// sat 0.55 dark and 0.70 light are the owner's choice; lightness is
	// untouched.
	if backLit < 0.5 {
		return fieldPalette{hue: hue, spread: 0.10, sat: 0.55, lit: 0.30}
	}
	return fieldPalette{hue: hue, spread: 0.10, sat: 0.70, lit: 0.80}
}

// Only the events thread touches the fields other than pending: construction
// runs before the first frame, and later changes run in the animation tick and
// the `seengio.Widget`'s resize callback. SetColors may be called from any rx
// goroutine, because it only stores into pending.
type Field struct {
	ctx     *seengio.Context
	scene   *seen.Scene
	view    layout.Widget
	pending atomic.Pointer[fieldPalette]

	pal                fieldPalette
	patch              seen.Object
	halfNx, halfNy     float64
	coveredW, coveredH float64
	hueField           *noise.Simplex3D
}

// window is the same app.Window that mvu's event loop pumps: seen invalidates
// it to drive frames.
func NewField(window *app.Window, width, height unit.Dp) *Field {
	f := &Field{
		ctx:      seengio.NewContext(window),
		scene:    seen.NewDefaultScene(),
		pal:      fieldPalette{hue: 0.58, spread: 0.10, sat: 0.40, lit: 0.40}, // pre-theme placeholder
		hueField: noise.NewSimplex3D(1),
	}
	f.scene.ShowBackfaces = true
	f.fit(float64(width), float64(height))

	// The noise is indexed from the patch centre, so regrowth never makes the
	// ripple pattern jump.
	noiser := noise.NewSimplex3D(0)
	f.ctx.Animate().OnBefore(func(t, dt time.Duration) {
		f.applyPending()
		tms := float64(t.Milliseconds())
		faces := f.patch.Faces()
		for i, surf := range faces {
			for j, p := range surf.Points {
				faces[i].Points[j].Z = noiser.Noise((p.X-f.halfNx)/8.0, (p.Y-f.halfNy)/8.0, tms*noiseSpeed) * noiseAmplitude
			}
			// Direct point mutation must mark the face dirty or the coordinate
			// cache ignores the change.
			faces[i].Dirty = true
		}
	}).Start()

	view := seengio.Widget(f.ctx, func(w, h unit.Dp) {
		f.scene.FitCenter(0, 0, float64(w), float64(h), cameraDist)
		if float64(w)*coverMarginX > f.coveredW || float64(h)*coverMarginY > f.coveredH {
			f.fit(float64(w), float64(h))
		}
	})

	// The identity Offset push/pop discards anything `seengio.Widget` adds to
	// the op list, so the background can never disturb the layers drawn above
	// it.
	f.view = func(gtx layout.Context) layout.Dimensions {
		defer op.Offset(image.Point{}).Push(gtx.Ops).Pop()
		return view(gtx)
	}
	return f
}

func (f *Field) Widget() layout.Widget { return f.view }

// Safe from any goroutine; the animation tick applies the palette on the events
// thread.
func (f *Field) SetColors(c tokens.PlatformColors) {
	pal := paletteFrom(c)
	f.pending.Store(&pal)
}

// The animation tick calls it before displacing the patch, because recolouring
// belongs to the events thread. A render taken outside a running window, where
// no tick ever fires, calls it to key the field to a theme before capturing it.
func (f *Field) applyPending() {
	if pal := f.pending.Swap(nil); pal != nil {
		f.pal = *pal
		f.recolor()
	}
}

// Called once up front and again whenever the viewport grows.
func (f *Field) fit(w, h float64) {
	pw := w*coverMarginX + growStep
	ph := h*coverMarginY + growStep
	nx := math.Round(pw / triangleSizePx / shape.ALTITUDE)
	ny := math.Round(ph / triangleSizePx)

	p := shape.Patch(nx, ny)

	// shape.Patch scales X by ALTITUDE and staggers Y, so the patch's centre is
	// NOT (nx/2, ny/2). Measure the actual bounding box centre.
	fs := p.Faces()
	minX, maxX := fs[0].Points[0].X, fs[0].Points[0].X
	minY, maxY := fs[0].Points[0].Y, fs[0].Points[0].Y
	for _, face := range fs {
		for _, pt := range face.Points {
			minX, maxX = math.Min(minX, pt.X), math.Max(maxX, pt.X)
			minY, maxY = math.Min(minY, pt.Y), math.Max(maxY, pt.Y)
		}
	}
	cx, cy := (minX+maxX)/2, (minY+maxY)/2

	// The tilt is applied before the translation (T·R·S), so translate by the
	// rotated centre and add the fixed pushback in Z: the centre stays at one
	// constant depth however the field regrows, so regrowth never rescales the
	// triangles.
	rot := quaternion.RotX(-0.35)
	bx, by, bz := rot.Transform(cx*triangleSizePx, cy*triangleSizePx, 0)
	p.SetScale(triangleSizePx, triangleSizePx, triangleSizePx)
	p.SetRotation(rot)
	p.SetTranslation(-bx, -by, pushback-bz)

	f.patch, f.halfNx, f.halfNy = p, cx, cy
	f.coveredW, f.coveredH = pw, ph
	f.recolor()

	f.scene.Group.Children = []seen.Node{p}
	// A fresh layer, so the previous patch's cached fragments don't linger. nsort
	// never cuts a polygon unless an occlusion cycle is on screen, and a height
	// field has none, so the field renders seam-free at plain depth-sort cost.
	f.ctx.SetLayers(nsort.NewLayerForScene(f.scene))
}

const colorFreq = 0.10 // spatial frequency; lower = larger colour regions

// Colour is keyed to the face's stable position, the same basis the Z-noise is
// indexed by, so a triangle keeps its colour however the field regrows. Face
// order is no key: shape.Patch emits faces column-major, so growing the field
// in height remaps every column's face indices.
func (f *Field) recolor() {
	faces := f.patch.Faces()
	colorFaces(faces, f.halfNx, f.halfNy, f.pal, f.hueField)
}

func colorFaces(faces face.Faces, originX, originY float64, pal fieldPalette, hueField *noise.Simplex3D) {
	for i := range faces {
		var bx, by float64
		for _, p := range faces[i].Points {
			bx += p.X
			by += p.Y
		}
		bx, by = bx/3-originX, by/3-originY
		h := pal.hue + pal.spread*hueField.Noise(bx*colorFreq, by*colorFreq, 0)
		h -= math.Floor(h)
		faces[i].SetFill(seencolor.ColorHSL(h, pal.sat, pal.lit, 1.0))
		faces[i].Dirty = true
	}
}
