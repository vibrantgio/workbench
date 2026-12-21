package main

// The layers the window renders are plain observables of layout.Widget, so
// composing them over a frozen theme and drawing them into a headless image
// produces the frame the window would show. Run it with -window.dump=<dir> to
// write the frames out. Without the flag it still renders every frame, which
// makes it a smoke test of the whole layer stack.

import (
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/tokens"
)

var windowDump = flag.String("window.dump", "", "directory to write whole-window renders into")

// Equal to the size the window opens at in main.go.
var windowSize = image.Pt(1024, 768)

// Both list kinds are here because the document draws their markers, hanging
// indent and item rhythm itself, and only a composition can judge that rhythm
// against the prose around it.
func demoModel() Model {
	return Model{
		CurrentChat: Chat{
			Name:   "reactive layouts.jsonl",
			Loaded: true,
			History: []Message{
				{Role: RoleUser, Kind: KindTurn, Content: "In MVU, how does a button click reach the update function?"},
				{Role: RoleAssistant, Kind: KindTurn, Content: "The component records a `MessageOp`; after the frame, " +
					"the window drains the operation list into the loop:\n\n" +
					"```go\nfor _, msg := range frame.Messages() {\n\tmodel = Update(model, msg)\n}\n```"},
				{Role: RoleUser, Kind: KindTurn, Content: "So state never lives in the component?"},
				{Role: RoleAssistant, Kind: KindTurn, Content: "Only ephemeral gesture state:\n\n" +
					"- press tracking\n" +
					"- an editor's cursor\n" +
					"    - the caret's blink phase\n" +
					"    - the live selection\n\n" +
					"Everything else reduces into the Model:\n\n" +
					"1. the message reaches `Update`\n" +
					"2. `Update` returns the next Model\n" +
					"3. the view re-renders from it\n",
					Citations: []Citation{
						{URL: "https://gioui.org/doc/architecture", Title: "Gio — Architecture"},
					}},
			},
		},
		ChatList: ChatList{
			"reactive layouts.jsonl",
			"cassowary layout.jsonl",
			"simplex noise.jsonl",
			"popover dismissal.jsonl",
		},
		Providers: []Provider{
			{Name: "OpenAI", Models: []string{"gpt-5.5", "gpt-5.5-codex"}},
			{Name: "xAI", BaseURL: "https://api.x.ai/v1", Models: []string{"grok-4"}},
		},
		DefaultProvider: "OpenAI",
		DefaultModel:    "gpt-5.5",
		Streams:         map[int]StreamState{},
	}
}

// The history is its own rather than demoModel's because the four kinds of
// line have to fit one viewport together.
func streamingModel() Model {
	m := demoModel()
	m.CurrentChat.History = []Message{
		{Role: RoleUser, Kind: KindTurn, Content: "In MVU, how does a button click reach the update function?"},
		{Role: RoleAssistant, Kind: KindTurn, Content: "The component records a `MessageOp`; after the frame, " +
			"the window drains the operation list into the loop:\n\n" +
			"```go\nfor _, msg := range frame.Messages() {\n\tmodel = Update(model, msg)\n}\n```"},
		{Role: RoleUser, Kind: KindTurn, Content: "So state never lives in the component? I mean the gesture state as well, or only what the model would have to reduce."},
		{Role: RoleAssistant, Kind: KindFailed, Content: "HTTP 410: Gone"},
		{Role: RoleUser, Kind: KindTurn, Content: "Show me the current release notes."},
	}
	m.Streams = map[int]StreamState{1: {Chat: m.CurrentChat.Name, Status: "Searching the web…"}}
	return m
}

// The nil arrangement memory opens on this window's defaults and writes over
// nothing a real window kept. The scroll bar setting is stated rather than read
// off the platform, so a still picture holds the overlay bar whatever the
// machine running the test asked for.
func frame(t *testing.T, c tokens.PlatformColors, model Model) layout.Widget {
	t.Helper()
	return golden.ThemeLayers(t, golden.StaticTheme(c), buildLayers(rx.Of(model), nil, desktop.ScrollBarsWhenScrolling))
}

// A headless frame has no window behind it: LeadingInset reports 0, and the
// buttons the OS draws do not exist. These stand-ins are plain discs at the
// measured geometry, not the platform's own controls.
const (
	buttonLeadDp     = 19
	buttonDiameterDp = 14
	buttonPitchDp    = 23
	buttonsEndDp     = buttonLeadDp + buttonDiameterDp + 2*buttonPitchDp
)

var buttonHues = []color.NRGBA{
	{R: 0xff, G: 0x5f, B: 0x57, A: 0xff},
	{R: 0xfe, G: 0xbc, B: 0x2e, A: 0xff},
	{R: 0x28, G: 0xc8, B: 0x40, A: 0xff},
}

func withWindowControls(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		dims := w(gtx)
		d := gtx.Dp(buttonDiameterDp)
		r := d / 2
		for i, hue := range buttonHues {
			x := gtx.Dp(buttonLeadDp) + i*gtx.Dp(buttonPitchDp)
			y := gtx.Dp(WindowButtonCenter) - r
			circle := clip.RRect{
				Rect: image.Rect(x, y, x+d, y+d),
				NE:   r, NW: r, SE: r, SW: r,
			}
			paint.FillShape(gtx.Ops, hue, circle.Op(gtx.Ops))
		}
		return dims
	}
}

func TestWholeWindowRender(t *testing.T) {
	saved := windowButtonsEnd
	defer func() { windowButtonsEnd = saved }()
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }

	states := []struct {
		name   string
		hidden bool
	}{
		{"pane", false},
		{"hidden", true},
	}
	for _, tc := range schemes {
		for _, st := range states {
			t.Run(tc.name+"-"+st.name, func(t *testing.T) {
				renderPane(t, tc.name+"-"+st.name, tc.c, st.hidden)
			})
		}
		t.Run(tc.name+"-stream", func(t *testing.T) {
			renderWindow(t, tc.name+"-stream", tc.c, streamingModel())
		})
	}
}

// The menu is drawn open over the transcript because what the menu must clear
// is the transcript under it.
func TestWholeWindowPickerRender(t *testing.T) {
	saved := windowButtonsEnd
	defer func() { windowButtonsEnd = saved }()
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }

	menuOpen := demoModel()
	menuOpen.ModelMenu = true

	for _, tc := range schemes {
		t.Run(tc.name+"-header-menu", func(t *testing.T) {
			renderWindow(t, tc.name+"-header-menu", tc.c, menuOpen)
		})
	}
}

func renderPane(t *testing.T, name string, c tokens.PlatformColors, hidden bool) {
	t.Helper()
	m := demoModel()
	m.SidebarHidden = hidden
	renderWindow(t, name, c, m)
}

func renderWindow(t *testing.T, name string, c tokens.PlatformColors, m Model) {
	t.Helper()
	dumpFrame(t, name, withWindowControls(frame(t, c, m)))
}

// A surface whose open state lives inside a component, a picker field's menu,
// is captured standing open this way: the Model cannot be posed into it.
func clicked(w layout.Widget, size image.Point, pos f32.Point) layout.Widget {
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
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: pos, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
	)
	drive()
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Source = r.Source()
		return w(gtx)
	}
}

func dumpFrame(t *testing.T, name string, w layout.Widget) *image.RGBA {
	t.Helper()
	img := golden.Capture(t, windowSize, w)
	if img.Bounds().Size() != windowSize {
		t.Fatalf("frame size = %v, want %v", img.Bounds().Size(), windowSize)
	}
	if *windowDump == "" || name == "" {
		return img
	}
	if err := os.MkdirAll(*windowDump, 0o755); err != nil {
		t.Fatalf("dump dir: %v", err)
	}
	path := filepath.Join(*windowDump, "mindchat-"+name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	t.Logf("wrote %s", path)
	return img
}

// MEASURED, voicememos-multi-folder-2026-09-18.png and
// finder-window-untinted-dark.png: eight pixels of the window's plane stand
// between the window's bound and the pane on the leading, top and bottom
// sides.
func TestTheRailIsSetIntoTheWindow(t *testing.T) {
	saved := windowButtonsEnd
	defer func() { windowButtonsEnd = saved }()
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }

	for _, tc := range schemes {
		t.Run(tc.name, func(t *testing.T) {
			img := dumpFrame(t, "", frame(t, tc.c, demoModel()))
			// The window's middle row, clear of the pane's rounded corners.
			y := windowSize.Y / 2
			fill := tc.c.SidebarMaterial
			// The margin is the window's surface under the pane's shadow, so it is never
			// lighter than the plane. It is not told from the pane's fill: in the dark
			// appearance the chrome material and its shadowed plane are two of 255 apart,
			// so the rim below is the boundary.
			plane := tc.c.WindowBackground
			for x := 0; x < PaneMargin; x++ {
				if got := img.RGBAAt(x, y); got.R > plane.R || got.G > plane.G || got.B > plane.B {
					t.Fatalf("the window's leading margin at (%d,%d) draws %v, lighter than its own plane %v; a shadow only darkens", x, y, got, plane)
				}
			}
			rim := tc.c.PaneRim
			if got := img.RGBAAt(PaneMargin, y); got.R != rim.R || got.G != rim.G || got.B != rim.B {
				t.Fatalf("the pane's leading edge at (%d,%d) draws %v, want the platform's rim %v", PaneMargin, y, got, rim)
			}
			if got := img.RGBAAt(PaneMargin+1, y); got.R != fill.R || got.G != fill.G || got.B != fill.B {
				t.Fatalf("one pixel inside the pane's leading rim draws %v, want the chrome material %v", got, fill)
			}
		})
	}
}

// Wide enough to hold both placements of the sidebar switch: the pane's own
// marks at its top trailing corner, and the toolbar's control after the
// window's buttons.
var switchBand = image.Rect(0, 0, 320, int(shell.ToolbarDepth))

// A crop of the whole-window frame rather than a render of the control alone,
// because what is pinned is each half of the switch where it stands.
func TestTheSidebarSwitchGolden(t *testing.T) {
	saved := windowButtonsEnd
	defer func() { windowButtonsEnd = saved }()
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }

	for _, tc := range schemes {
		for _, st := range []struct {
			name   string
			hidden bool
		}{{"pane", false}, {"hidden", true}} {
			name := "switch-" + tc.name + "-" + st.name
			t.Run(name, func(t *testing.T) {
				m := demoModel()
				m.SidebarHidden = st.hidden
				full := dumpFrame(t, "", withWindowControls(frame(t, tc.c, m)))
				golden.Compare(t, name, crop(full, switchBand))
			})
		}
	}
}

// The switch crop stays beside this golden: a crop pins one run of the band at
// the byte where a whole-window image would drown it.
func TestTheWholeWindowGolden(t *testing.T) {
	saved := windowButtonsEnd
	defer func() { windowButtonsEnd = saved }()
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }

	for _, tc := range schemes {
		name := "window-" + tc.name
		t.Run(name, func(t *testing.T) {
			golden.Render(t, name, windowSize, withWindowControls(frame(t, tc.c, demoModel())))
		})
	}
}

// A golden is compared by its bounds as well as its pixels, and a sub-image
// carries the offset it was cut at.
func crop(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rectangle{Max: r.Size()})
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}
