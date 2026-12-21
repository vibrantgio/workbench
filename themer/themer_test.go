package main

import (
	"encoding/json"
	"image"
	stdcolor "image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/brand"
	"github.com/vibrantgio/theme/imagecolor"
	"github.com/vibrantgio/theme/tokens"
)

// systemBlue, which is what macOS paints an application that has chosen no
// colour.
var fixturePlatform = stdcolor.NRGBA{R: 0x00, G: 0x7a, B: 0xff, A: 0xff}

// The extraction must lead with this colour: a small share of the frame, and
// the only vivid thing in it.
var sceneAccent = stdcolor.NRGBA{R: 0xe8, G: 0x11, B: 0x2d, A: 0xff}

// The scene stands in for a photograph without one being stored: a stored
// photograph is a set of colours nobody can check.
func scene(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			var c stdcolor.NRGBA
			if v < 0.58 {
				c = stdcolor.NRGBA{R: uint8(90 + 70*v + 25*u), G: uint8(150 + 60*v), B: uint8(210 - 35*v), A: 0xff}
			} else {
				c = stdcolor.NRGBA{R: uint8(150 - 25*v), G: uint8(120 + 45*u), B: uint8(75 + 25*v), A: 0xff}
			}
			if x > w*66/100 && x < w*78/100 && y > h*28/100 && y < h*44/100 {
				c = sceneAccent
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// A real extraction of a painted scene, so the swatches under test are the ones
// the pipeline produces.
func dropped(t *testing.T) Model {
	t.Helper()
	img := scene(480, 360)
	candidates := imagecolor.Extract(img)
	if len(candidates) < 3 {
		t.Fatalf("the fixture scene yielded %d candidates, want a row to test", len(candidates))
	}
	m := withStyles()
	m.Preview, m.Name = preview(img), "scene.png"
	m.Candidates, m.From = candidates, FromImage
	m.Platform = fixturePlatform
	return m
}

func withStyles() Model {
	m := Model{Styles: styleOptions()}
	return m.adoptKept(brand.Brand{})
}

func judging() Model {
	m := withStyles()
	m.Platform = fixturePlatform
	return m
}

func onCode(m Model) Model {
	m.Tab = TabCode
	return m
}

func TestThePlatformsColourIsTheDefault(t *testing.T) {
	m := ReduceModel(Model{}, PlatformColorChanged{Color: fixturePlatform})
	if !m.Follows() {
		t.Fatal("a window with nothing chosen is not following the platform")
	}
	col, ok := m.Color()
	if !ok || col != fixturePlatform {
		t.Errorf("the theme colour is %v (%t), want the platform's %v", col, ok, fixturePlatform)
	}
}

func TestADesktopReportingNoColourOffersNone(t *testing.T) {
	m := ReduceModel(Model{}, FollowSystem{})
	if _, ok := m.Color(); ok {
		t.Error("a colour was offered on a desktop reporting none")
	}
	if got := len(rowCells(m)); got != 0 {
		t.Errorf("the row drew %d cells with no colour to draw, want none", got)
	}
}

func TestAPictureOffersItsColours(t *testing.T) {
	m := dropped(t)
	if m.From != FromImage || m.Selected != 0 {
		t.Fatalf("a drop left the window on %v at %d, want the picture's leading colour", m.From, m.Selected)
	}
	col, ok := m.Color()
	if !ok || col != m.Candidates[0].Color {
		t.Errorf("the theme colour is %v, want the leading candidate %v", col, m.Candidates[0].Color)
	}
	if got := len(rowCells(m)); got != len(m.Candidates)+1 {
		t.Errorf("the row drew %d cells for %d colours and a platform colour", got, len(m.Candidates))
	}
	if cells := rowCells(m); cells[systemSlot].col != fixturePlatform {
		t.Errorf("the leading cell is %v, want the platform's own %v", cells[systemSlot].col, fixturePlatform)
	}
}

func TestASwatchChoosesItsColour(t *testing.T) {
	m := ReduceModel(dropped(t), SelectCandidate{Index: 2})
	if m.Follows() {
		t.Error("choosing a colour out of a picture left the window following the platform")
	}
	col, _ := m.Color()
	if want := m.Candidates[2].Color; col != want {
		t.Errorf("the theme colour is %v, want the chosen swatch's %v", col, want)
	}
}

// The row is drawn from the same list the reducer clamps against, so an index
// outside it is a message nothing on screen could have sent.
func TestAnIndexOutsideTheRowChangesNothing(t *testing.T) {
	m := ReduceModel(dropped(t), SelectCandidate{Index: 1})
	for _, idx := range []int{-1, len(m.Candidates), len(m.Candidates) + 7} {
		if got := ReduceModel(m, SelectCandidate{Index: idx}).Selected; got != 1 {
			t.Errorf("index %d moved the choice to %d, want it left on 1", idx, got)
		}
	}
}

func TestAColourWrittenInIsTaken(t *testing.T) {
	want := stdcolor.NRGBA{R: 0xe8, G: 0x11, B: 0x2d, A: 0xff}
	for _, typed := range []string{"#e8112d", "E8112D", " #E8112d "} {
		m := ReduceModel(judging(), HexTyped{Text: typed})
		col, ok := m.Color()
		if !ok || col != want {
			t.Errorf("%q became %v (%t), want %v", typed, col, ok, want)
		}
		if m.From != FromHex {
			t.Errorf("%q left the window on %v, want the written colour", typed, m.From)
		}
	}
}

// A field is empty, then one character long, then five, on the way to being
// six, and re-theming the preview at each step would show colours nobody asked
// for.
func TestAFieldHalfTypedLeavesTheColourAlone(t *testing.T) {
	m := ReduceModel(judging(), HexTyped{Text: "#e8112d"})
	for _, typed := range []string{"", "#", "#e81", "#e8112", "#gggggg"} {
		got := ReduceModel(m, HexTyped{Text: typed})
		col, _ := got.Color()
		if want, _ := m.Color(); col != want {
			t.Errorf("%q moved the theme colour to %v, want it left on %v", typed, col, want)
		}
		if got.Text != typed {
			t.Errorf("the field holds %q, want what was written, %q", got.Text, typed)
		}
	}
}

// The three ways of choosing are one choice, so the last act wins.
func TestADropReplacesAWrittenColour(t *testing.T) {
	m := ReduceModel(judging(), HexTyped{Text: "#e8112d"})
	m = ReduceModel(m, ImageLoaded{Path: "/tmp/scene.png", Candidates: dropped(t).Candidates})
	if m.From != FromImage {
		t.Fatalf("a drop over a written colour left the window on %v", m.From)
	}
	if got := IdentityHint(m); got != "from scene.png" {
		t.Errorf("the caption says %q, want the picture it came out of", got)
	}
}

func TestAFailedDropKeepsWhatIsOnScreen(t *testing.T) {
	m := dropped(t)
	got := ReduceModel(m, ImageRejected{Path: "/tmp/notes.txt", Reason: "notes.txt is not an image this reads"})
	if len(got.Candidates) != len(m.Candidates) {
		t.Errorf("a failed drop left %d colours, want the %d already there", len(got.Candidates), len(m.Candidates))
	}
	if got.Problem == "" {
		t.Error("a failed drop said nothing about why")
	}
}

func TestTheSwitchMovesTheWholeWindow(t *testing.T) {
	m := judging()
	for _, live := range []tokens.PlatformColors{tokens.PlatformLight, tokens.PlatformDark} {
		if got := WindowSet(live, m); got.WindowBackground != live.WindowBackground {
			t.Errorf("before the switch is pressed the window is drawn in %v on a desktop set to %v",
				got.WindowBackground, live.WindowBackground)
		}
	}
	for _, tc := range []struct {
		name string
		dark bool
		want tokens.PlatformColors
	}{{"pressed for dark", true, tokens.PlatformDark}, {"pressed for light", false, tokens.PlatformLight}} {
		t.Run(tc.name, func(t *testing.T) {
			on := ReduceModel(m, SetScheme{Dark: tc.dark})
			for _, live := range []tokens.PlatformColors{tokens.PlatformLight, tokens.PlatformDark} {
				if on.Dark(live) != tc.dark {
					t.Errorf("the switch was pressed and the window answers %v on a desktop set the other way", on.Dark(live))
				}
				got := WindowSet(live, on)
				if got.WindowBackground != tc.want.WindowBackground {
					t.Errorf("the window's plane is %v on a %v desktop, want %v",
						got.WindowBackground, live.WindowBackground, tc.want.WindowBackground)
				}
				// Flipping the appearance is not a change of accent.
				if got.ControlAccent.R != live.ControlAccent.R ||
					got.ControlAccent.G != live.ControlAccent.G ||
					got.ControlAccent.B != live.ControlAccent.B {
					t.Errorf("the window's accent became %v, want the live %v", got.ControlAccent, live.ControlAccent)
				}
			}
		})
	}
}

func TestThePreviewStandsTheColourInForTheAccent(t *testing.T) {
	m := ReduceModel(judging(), HexTyped{Text: "#e8112d"})
	got := PreviewSet(tokens.PlatformLight, m, false)
	if want := (stdcolor.NRGBA{R: 0xe8, G: 0x11, B: 0x2d, A: 0xff}); got.ControlAccent != want {
		t.Errorf("the previewed accent is %v, want the theme colour %v", got.ControlAccent, want)
	}
	style := tokens.PlatformLight
	for _, row := range []struct {
		name      string
		got, want stdcolor.NRGBA
	}{
		{"the window's plane", got.WindowBackground, style.WindowBackground},
		{"the content's fill", got.ControlBackground, style.ControlBackground},
		{"the chrome material", got.SidebarMaterial, style.SidebarMaterial},
		{"a seam", got.Separator, style.Separator},
		{"the label", got.Label, style.Label},
		{"the error colour", got.SystemRed, style.SystemRed},
		{"a link", got.Link, style.Link},
	} {
		if row.got != row.want {
			t.Errorf("%s moved to %v when the theme colour was chosen, want %v", row.name, row.got, row.want)
		}
	}
	if got.SelectedContentBackground == style.SelectedContentBackground {
		t.Error("the selection did not follow the theme colour")
	}
}

// The live reader answers for the appearance the desktop is on and no other.
func TestThePreviewedSideIsTheRecordedOneWhenItIsNotTheDesktops(t *testing.T) {
	m := Model{}
	if got := PreviewSet(tokens.PlatformLight, m, true); got.WindowBackground != tokens.PlatformDark.WindowBackground {
		t.Errorf("the dark preview on a light desktop is %v, want the recorded dark set's %v",
			got.WindowBackground, tokens.PlatformDark.WindowBackground)
	}
	if got := PreviewSet(tokens.PlatformDark, m, false); got.WindowBackground != tokens.PlatformLight.WindowBackground {
		t.Errorf("the light preview on a dark desktop is %v, want the recorded light set's %v",
			got.WindowBackground, tokens.PlatformLight.WindowBackground)
	}
}

func TestTheWindowsColoursAreThePlatformsNames(t *testing.T) {
	for _, c := range []tokens.PlatformColors{tokens.PlatformLight, tokens.PlatformDark} {
		p := PaletteFrom(c)
		for _, row := range []struct {
			name      string
			got, want stdcolor.NRGBA
		}{
			{"the plane", p.Backdrop, c.WindowBackground},
			{"a card", p.Surface, c.CardFill},
			{"the accent", p.Accent, c.ControlAccent},
			{"the selection", p.Selection, c.SelectedContentBackground},
			{"what reads on it", p.AccentForeground, c.AlternateSelectedControlText},
			{"a problem", p.Problem, c.SystemRed},
		} {
			if row.got != row.want {
				t.Errorf("%s is %v, want %v", row.name, row.got, row.want)
			}
		}
		for _, row := range []struct {
			name string
			got  stdcolor.NRGBA
		}{
			{"a hairline in a box", p.Edge},
			{"the text", p.Text}, {"the muted step", p.Muted},
			{"the text on a card", p.CardText}, {"the muted step on a card", p.CardMuted},
			{"a card under the pointer", p.Hover},
		} {
			if row.got.A != 0xff {
				t.Errorf("%s carries a coverage (%v) — every alpha name is flattened before it reaches the rasterizer", row.name, row.got)
			}
		}
	}
}

func TestKeepWritesTheColour(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	want := stdcolor.NRGBA{R: 0xe8, G: 0x11, B: 0x2d, A: 0xff}
	msg := keepTheme(path, want, false, highlight.DefaultStyles(), "", "scene.png")
	kept, ok := msg.(ColorKept)
	if !ok {
		t.Fatalf("keeping answered %#v, want the colour kept", msg)
	}
	if kept.ThemeColor != want || kept.Follows {
		t.Errorf("keeping answered %v (follows %t), want %v", kept.ThemeColor, kept.Follows, want)
	}
	back := brand.KeptFrom(path)
	if back.ThemeColor != want {
		t.Errorf("the file came back as %v, want %v", back.ThemeColor, want)
	}
	if back.Source != "scene.png" {
		t.Errorf("the file credits %q, want the picture it came out of", back.Source)
	}
}

// A theme that follows the system records no colour, because the colour is the
// platform's and changes after the file is written.
func TestKeepingTheSystemsColourWritesNoColour(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	if _, ok := keepTheme(path, stdcolor.NRGBA{}, true, highlight.DefaultStyles(), "", "").(ColorKept); !ok {
		t.Fatal("keeping the system's colour failed")
	}
	back := brand.KeptFrom(path)
	if !back.FollowSystem || back.Chosen() {
		t.Errorf("the file holds follows=%t colour=%v, want the instruction and no colour", back.FollowSystem, back.ThemeColor)
	}
	var raw map[string]any
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["themeColour"]; ok {
		t.Error("the file carries a theme-colour key, which a reader written before the flag would pin")
	}
}

// The kept file is shared by every application that adopts a brand. Settling a
// colour here must write the choices the window opened on back, not replace
// them with defaults nobody picked.
func TestKeepingTheColourKeepsTheCodeChoicesTheWindowOpenedOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	before := brand.Brand{
		ThemeColor: stdcolor.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff},
		Style:      brand.StylePair{Light: "catppuccin-latte", Dark: "catppuccin-mocha"},
		Mono:       tokens.CodeFaceJetBrains,
	}
	if err := brand.SaveTo(path, before); err != nil {
		t.Fatal(err)
	}
	m := withStyles().adoptKept(brand.KeptFrom(path))
	m.KeepPath = path
	want := stdcolor.NRGBA{R: 0xe8, G: 0x11, B: 0x2d, A: 0xff}
	m = ReduceModel(m, HexTyped{Text: "#e8112d"})
	_, cmd := Update(m, KeepColor{})
	msg, err := cmd.First()
	if err != nil {
		t.Fatalf("the keep command failed: %v", err)
	}
	m = ReduceModel(m, msg)
	back := brand.KeptFrom(path)
	if back.ThemeColor != want {
		t.Errorf("the colour is %v, want %v", back.ThemeColor, want)
	}
	if back.Style != before.Style {
		t.Errorf("the syntax styles came back as %v, want the %v that were there", back.Style, before.Style)
	}
	if back.Mono != before.Mono {
		t.Errorf("the code face came back as %q, want the %q that was there", back.Mono, before.Mono)
	}
	if !m.IsKept() {
		t.Error("the window does not report the kept theme as kept")
	}
}

// A machine with no config directory is not a reason to refuse to start, so
// keeping says that it could not when it is asked.
func TestKeepingSaysWhereItCouldNot(t *testing.T) {
	msg := keepTheme("", fixturePlatform, false, highlight.DefaultStyles(), "", "")
	failed, ok := msg.(KeepFailed)
	if !ok {
		t.Fatalf("keeping with nowhere to write answered %#v, want a refusal", msg)
	}
	if failed.Reason == "" {
		t.Error("the refusal gave no reason")
	}
}

func TestTheAffordanceConfirmsOnlyWhatIsOnDisk(t *testing.T) {
	m := ReduceModel(judging(), HexTyped{Text: "#e8112d"})
	if m.IsKept() {
		t.Error("a colour nothing has written confirms as kept")
	}
	col, _ := m.Color()
	kept := ColorKept{ThemeColor: col, Styles: m.AppliedStyles(), Mono: m.keepMono()}
	m = ReduceModel(m, kept)
	if !m.IsKept() {
		t.Error("the colour just written does not confirm as kept")
	}
	m = ReduceModel(m, FollowSystem{})
	if m.IsKept() {
		t.Error("following the system confirms against a file holding a colour")
	}
	kept.ThemeColor, kept.Follows = stdcolor.NRGBA{}, true
	m = ReduceModel(m, kept)
	if !m.IsKept() {
		t.Error("following the system does not confirm against a file that follows too")
	}
}

func TestDragOverIsTheDropZonesState(t *testing.T) {
	m := ReduceModel(Model{}, desktop.FilesEntered{})
	if !m.DragOver {
		t.Fatal("a drag over the window did not raise the highlight")
	}
	if ReduceModel(m, desktop.FilesExited{}).DragOver {
		t.Error("a drag leaving the window left the highlight up")
	}
	after, _ := Update(m, desktop.FilesDropped{Paths: []string{"/tmp/scene.png"}})
	if after.DragOver {
		t.Error("a drop left the highlight up")
	}
}

func TestPreviewIsBounded(t *testing.T) {
	big := preview(image.NewNRGBA(image.Rect(0, 0, 4000, 2000)))
	if got := big.Bounds().Size(); got.X != previewMax || got.Y != previewMax/2 {
		t.Errorf("preview of a 4000x2000 picture is %v, want %d wide at half the height", got, previewMax)
	}
	small := preview(image.NewNRGBA(image.Rect(0, 0, 40, 30)))
	if got := small.Bounds().Size(); got != image.Pt(40, 30) {
		t.Errorf("preview of a small picture is %v, want it left alone", got)
	}
}
