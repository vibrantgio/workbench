package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/group"
	"github.com/vibrantgio/patterns/settings"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// firstOf returns the first value of obs.
func firstOf[T any](t *testing.T, obs rx.Observable[T]) T {
	t.Helper()
	got := make(chan T, 1)
	sub := obs.Subscribe(rx.GoroutineContext(), func(v T, _ error, done bool) {
		if !done {
			select {
			case got <- v:
			default:
			}
		}
	})
	defer sub.Unsubscribe()
	select {
	case v := <-got:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("the stream gave no value")
		panic("unreachable")
	}
}

// groupContents resolves the first content of each of the application's
// groups in the theme th.
func groupContents(t *testing.T, th theme.Theme, m Model) []layout.Widget {
	t.Helper()
	groups := SettingsGroups(rx.Of(m), desktop.ScrollBarsWhenScrolling)
	contents := make([]layout.Widget, len(groups))
	for i, g := range groups {
		w, err := golden.Resolve(g.Content(rx.Of(th)))
		if err != nil {
			t.Fatal(err)
		}
		contents[i] = w
	}
	return contents
}

// drawnWindow is the application's groups drawn as the Settings window draws
// them. height is the content height in dp that the groups ask for. name is
// the centre of the Name field, in the window's pixels at 1x.
type drawnWindow struct {
	w      layout.Widget
	height int
	name   f32.Point
}

// settingsWindow draws the application's groups in the colours c. The
// library does not export the window's own layout, so this layout uses the
// window's tokens: an S5 margin, an S5 gap, and a group of the group pattern
// that fits its content.
func settingsWindow(t *testing.T, c tokens.PlatformColors, m Model) drawnWindow {
	t.Helper()
	th := golden.StaticTheme(c)
	groups := SettingsGroups(rx.Of(m), desktop.ScrollBarsWhenScrolling)
	contents := groupContents(t, th, m)
	typ := firstOf(t, th.Typography)
	sp, rad := tokens.Spacing, tokens.Radius
	d := drawnWindow{}
	// The available room is the window, so its origin seen from the content
	// gives the content's place in the window.
	providers := contents[0]
	contents[0] = func(gtx layout.Context) layout.Dimensions {
		at := attachment.AvailableRoom(gtx).Min.Mul(-1)
		y := gtx.Dp(SettingsWellHeight + SettingsWellGap + SettingsSegmentsHeight + SettingsRowGap + SettingsFieldHeight/2)
		d.name = f32.Pt(float32(at.X)+float32(gtx.Constraints.Max.X)*0.6, float32(at.Y+y))
		return providers(gtx)
	}
	d.w = func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		gtx = attachment.WithAvailableRoom(gtx, image.Rectangle{Max: size})
		paint.FillShape(gtx.Ops, c.WindowBackground, clip.Rect{Max: size}.Op())
		gtx = typeset.WithFill(gtx, c.WindowBackground)
		margin := gtx.Dp(unit.Dp(sp.S5))
		y := margin
		for i, content := range contents {
			if i > 0 {
				y += gtx.Dp(unit.Dp(sp.S5))
			}
			ggtx := attachment.AvailableRoomAt(gtx, image.Pt(margin, y))
			ggtx.Constraints = layout.Constraints{
				Min: image.Pt(size.X-2*margin, 0),
				Max: image.Pt(size.X-2*margin, 1<<20),
			}
			props := group.Props{Title: groups[i].Title, Content: []layout.Widget{content}, Surface: c.WindowBackground, Fit: true}
			off := op.Offset(image.Pt(margin, y)).Push(gtx.Ops)
			y += group.Render(typ.Shaper(), props, c, sp, rad, group.TitleStyle(typ))(ggtx).Size.Y
			off.Pop()
		}
		d.height = int(math.Ceil(float64(y+margin) / float64(gtx.Metric.PxPerDp)))
		return layout.Dimensions{Size: size}
	}
	golden.Capture(t, image.Pt(settings.Width, 900), d.w)
	return d
}

// twoProviders is the window with two providers and the first selected. A
// refused model holds the name of the second provider in the Name field.
func twoProviders(refused bool) Model {
	m, _ := Update(demoModel(), settings.Message{})
	if refused {
		m = editName(m, "xAI")
	}
	return m
}

// withVerdict gives the selected provider a key with a check that gave
// failure: an empty failure is a key that works.
func withVerdict(m Model, failure string) Model {
	sel, _ := m.SelectedProvider()
	sel.APIKey = "sk-demo-key"
	m.Providers = withProvider(m.Providers, m.Settings.Selected, sel)
	m.Settings.Errors = map[string]string{sel.Name: failure}
	return m
}

// driven gives the window to a router of its own and drives it one frame. A
// click at at, when at is not nil, comes in a frame of its own. Then each
// event comes in a frame of its own.
func driven(w layout.Widget, size image.Point, at *f32.Point, events ...event.Event) layout.Widget {
	r := new(gioinput.Router)
	drive := func() {
		var ops op.Ops
		w(layout.Context{
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(size),
			Ops:         &ops,
			Source:      r.Source(),
		})
		r.Frame(&ops)
	}
	drive()
	if at != nil {
		r.Queue(
			pointer.Event{Kind: pointer.Press, Position: *at, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
			pointer.Event{Kind: pointer.Release, Position: *at, Source: pointer.Mouse},
		)
		drive()
	}
	for _, e := range events {
		queueAsTheWindow(r, e)
		drive()
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Source = r.Source()
		return w(gtx)
	}
}

// queueAsTheWindow gives r the event e as Gio's app.Window gives it: the
// window and not the router moves the keyboard on a Tab that no control
// takes.
func queueAsTheWindow(r *gioinput.Router, e event.Event) {
	dir := key.FocusDirection(-1)
	if k, ok := e.(key.Event); ok && k.State == key.Press && k.Name == key.NameTab {
		switch k.Modifiers {
		case 0:
			dir = key.FocusForward
		case key.ModShift:
			dir = key.FocusBackward
		}
	}
	if dir == -1 {
		r.Queue(e)
		return
	}
	// The window reads the wakeup after each event, so a wakeup from an
	// earlier event does not count as a Tab that a control took.
	r.WakeupTime()
	r.Queue(gioinput.SystemEvent{Event: e})
	if _, handled := r.WakeupTime(); !handled {
		r.MoveFocus(dir)
	}
}

// The Name row keeps the room of its sentence, so the window asks for one
// height with a name that applies and with a name that does not.
func TestTheSettingsWindowHasOneHeight(t *testing.T) {
	applied := settingsWindow(t, tokens.PlatformLight, twoProviders(false)).height
	refused := twoProviders(true)
	if refused.Settings.NameHeld != NameTaken {
		t.Fatalf("held as %d, want NameTaken", refused.Settings.NameHeld)
	}
	taken := settingsWindow(t, tokens.PlatformLight, refused).height
	t.Logf("the groups ask for %d dp with the name applied and %d dp with the name refused", applied, taken)
	if applied != taken {
		t.Errorf("the window asks for %d dp with the name applied and %d dp with the name refused", applied, taken)
	}
}

// Goldens of the Settings window with the application's groups, in light and
// dark. The selected provider's key has a check that passed, so the key row
// shows its verdict. The name-taken goldens have the Name field focused, with
// the name of the other provider typed in it: the Error badge is beside the
// field and the sentence is under it.
func TestTheSettingsWindowGolden(t *testing.T) {
	for _, state := range []struct {
		name    string
		refused bool
	}{{"groups", false}, {"name-taken", true}} {
		for _, tc := range schemes {
			name := "settings-window-" + state.name + "-" + tc.name
			t.Run(name, func(t *testing.T) {
				m := withVerdict(twoProviders(false), "")
				if !state.refused {
					d := settingsWindow(t, tc.c, m)
					size := image.Pt(settings.Width, d.height)
					golden.Render(t, name, size, driven(d.w, size, nil))
					return
				}
				d := settingsWindow(t, tc.c, editName(m, "xAI"))
				size := image.Pt(settings.Width, d.height)
				golden.Render(t, name, size, driven(d.w, size, &d.name,
					key.EditEvent{Range: key.Range{Start: 0, End: len("OpenAI")}, Text: "xAI"},
					key.SelectionEvent{Start: len("xAI"), End: len("xAI")},
				))
			})
		}
	}
}

// The key row shows the verdict of the last check: a key that works and a
// key that failed draw two different windows.
func TestTheWindowShowsTheVerdictOfTheKey(t *testing.T) {
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			ok := settingsWindow(t, tc.c, withVerdict(twoProviders(false), ""))
			bad := settingsWindow(t, tc.c, withVerdict(twoProviders(false), "HTTP 401: invalid_api_key"))
			size := image.Pt(settings.Width, ok.height)
			if golden.PixelDiff(golden.Capture(t, size, ok.w), golden.Capture(t, size, bad.w)) == 0 {
				t.Error("a key that works and a key that failed draw the same window")
			}
		})
	}
}

// ringBox gives the bounds of the pixels in the colour of the keyboard focus
// ring over the window's fill. An empty rectangle means no ring.
func ringBox(img *image.RGBA, c tokens.PlatformColors) image.Rectangle {
	band := vgcolor.Flatten(c.KeyboardFocusIndicator, c.WindowBackground)
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if p := img.RGBAAt(x, y); p.R == band.R && p.G == band.G && p.B == band.B && p.A == band.A {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// The Settings window has no Tab cycle of its own: Gio's window moves the
// keyboard through the focusable controls in the order of the layout. A click
// gives the Name field the keyboard. Tab then moves it to the Base URL field
// and then to the API key field, each lower in the window. Shift+Tab moves it
// back to the Base URL field.
func TestTabMovesTheKeyboardDownTheFields(t *testing.T) {
	tab := key.Event{Name: key.NameTab, State: key.Press}
	shiftTab := key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Press}
	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			d := settingsWindow(t, tc.c, twoProviders(false))
			size := image.Pt(settings.Width, d.height)
			ring := func(keys ...event.Event) image.Rectangle {
				return ringBox(golden.Capture(t, size, driven(d.w, size, &d.name, keys...)), tc.c)
			}
			name, url, apiKey, back := ring(), ring(tab), ring(tab, tab), ring(tab, tab, shiftTab)
			t.Logf("ring on Name %v, after Tab %v, after two Tabs %v, after Shift+Tab %v", name, url, apiKey, back)
			if name.Empty() || !name.Inset(-1).Overlaps(image.Rectangle{Min: d.name.Round(), Max: d.name.Round().Add(image.Pt(1, 1))}) {
				t.Fatalf("the click at %v left the ring at %v, want it around the Name field", d.name, name)
			}
			if url.Empty() || url.Min.Y <= name.Max.Y {
				t.Errorf("Tab moved the ring from %v to %v, want the next field under Name", name, url)
			}
			if apiKey.Empty() || apiKey.Min.Y <= url.Max.Y {
				t.Errorf("a second Tab moved the ring from %v to %v, want the field under Base URL", url, apiKey)
			}
			if back != url {
				t.Errorf("Shift+Tab moved the ring to %v, want it back on the Base URL field at %v", back, url)
			}
		})
	}
}

// modelsOf is one provider with n models and the first one the default.
func modelsOf(n int) Model {
	models := make([]string, n)
	for i := range models {
		models[i] = fmt.Sprintf("model-%02d", i)
	}
	return Model{
		Providers:       []Provider{{Name: "Local", Models: models}},
		DefaultProvider: "Local",
		DefaultModel:    models[0],
	}
}

// The library's own test proves that the Settings window gives a group's
// content the window's available room. This test proves the application's
// part: the Default Model group's content gives its picker the available
// room at the picker's own offset. The test sets the available room to a
// window's rectangle and puts the content at an offset near the foot of that
// rectangle, as the window does. The capture is larger than the window, so a
// surface that leaves the window shows where it lands.
//
// The colours give the surface's edge magenta and the shadow no coverage,
// so the edge gives the rectangle of the surface without its shadow. The
// inset of the surface from the window's edge is UNMEASURED, so the test
// asserts no inset.
func TestTheDefaultModelPickerOpensInsideTheWindow(t *testing.T) {
	const beyond, windowHeight = 300, 573
	plain := tokens.PlatformLight
	plain.Separator = color.NRGBA{R: 0xff, B: 0xff, A: 0xff}
	plain.FloatingShadow.Peak = color.NRGBA{}
	mark := func(c color.RGBA) bool { return int(c.R)-int(c.G) > 100 && int(c.B)-int(c.G) > 100 }
	win := image.Rect(beyond, beyond, beyond+settings.Width, beyond+windowHeight)
	frameSize := win.Max.Add(image.Pt(beyond, beyond))
	inset := int(tokens.Spacing.S5 + tokens.Spacing.S4)
	at := image.Pt(win.Min.X+inset, win.Max.Y-inset-int(SelectRowHeight))
	width := settings.Width - 2*inset
	for _, n := range []int{6, 60} {
		t.Run(fmt.Sprintf("%d-models", n), func(t *testing.T) {
			content := groupContents(t, golden.StaticTheme(plain), modelsOf(n))[1]
			r := new(gioinput.Router)
			scene := func(gtx layout.Context) layout.Dimensions {
				gtx.Source = r.Source()
				paint.FillShape(gtx.Ops, plain.WindowBackground, clip.Rect{Max: frameSize}.Op())
				gtx = attachment.WithAvailableRoom(gtx, win)
				cg := attachment.AvailableRoomAt(gtx, at)
				cg.Constraints = layout.Exact(image.Pt(width, int(SelectRowHeight)))
				off := op.Offset(at).Push(gtx.Ops)
				content(cg)
				off.Pop()
				r.Frame(gtx.Ops)
				return layout.Dimensions{Size: frameSize}
			}
			frame := func() *image.RGBA { return golden.Capture(t, frameSize, scene) }
			closed := frame()
			trigger := f32.Pt(float32(at.X+width-30), float32(at.Y)+float32(SelectRowHeight)/2)
			r.Queue(
				pointer.Event{Kind: pointer.Press, Position: trigger, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
				pointer.Event{Kind: pointer.Release, Position: trigger, Source: pointer.Mouse},
			)
			frame()
			open := frame()
			surface := changedWhere(closed, open, mark)
			if surface.Empty() {
				t.Fatal("the click on the trigger opened no surface")
			}
			t.Logf("window %v; surface without its shadow %v, in the window's coordinates", win.Sub(win.Min), surface.Sub(win.Min))
			if !surface.In(win) {
				t.Fatalf("the surface %v is not inside the window %v", surface.Sub(win.Min), win.Sub(win.Min))
			}
			if n < 60 {
				return
			}
			middle := surface.Min.Add(surface.Size().Div(2))
			pos := f32.Pt(float32(middle.X), float32(middle.Y))
			r.Queue(
				pointer.Event{Kind: pointer.Move, Position: pos, Source: pointer.Mouse},
				pointer.Event{Kind: pointer.Scroll, Position: pos, Scroll: f32.Pt(0, 120), Source: pointer.Mouse},
			)
			frame()
			after := frame()
			if moved := changedWhere(closed, after, mark); moved != surface {
				t.Errorf("after a scroll the surface is at %v, want %v", moved.Sub(win.Min), surface.Sub(win.Min))
			}
			if rows := changedWhere(open, after, nil); rows.Empty() || !rows.In(surface) {
				t.Errorf("a scroll over the surface changed the pixels in %v, want a change inside the surface %v", rows.Sub(win.Min), surface.Sub(win.Min))
			}
		})
	}
}

// changedWhere gives the bounds of the pixels that differ between a and b
// and, when edge is not nil, that edge accepts in b.
func changedWhere(a, b *image.RGBA, edge func(color.RGBA) bool) image.Rectangle {
	var box image.Rectangle
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			cb := b.RGBAAt(x, y)
			if a.RGBAAt(x, y) == cb || (edge != nil && !edge(cb)) {
				continue
			}
			box = box.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	return box
}

// The window's close sends the update no message, so an edit's write that
// waits is written after its delay and not before.
func TestAWriteThatWaitsIsWrittenAfterItsDelay(t *testing.T) {
	file := runSettings(t, settings.Message{}, EditProvider{Field: FieldName, Text: "Renamed"})
	if got := keptName(file, time.Now().Add(EditSettleDelay/2)); got == "Renamed" {
		t.Fatal("the config file holds the typed name before the delay ends")
	}
	if got := keptName(file, time.Now().Add(EditSettleDelay+2*time.Second)); got != "Renamed" {
		t.Fatalf("config file names %q, want the typed name after the delay", got)
	}
}

// An edit stays in the model after the window closes and when it opens again.
func TestAnEditStaysWhenTheWindowOpensAgain(t *testing.T) {
	m, _ := Update(providersModel(), settings.Message{})
	m, _ = Update(m, EditProvider{Field: FieldBaseURL, Text: "https://eu.api.openai.com/v1"})
	m, _ = Update(m, settings.Message{})
	if m.Providers[0].BaseURL != "https://eu.api.openai.com/v1" {
		t.Fatalf("Providers[0] = %+v, want the typed address after the window opens again", m.Providers[0])
	}
}
