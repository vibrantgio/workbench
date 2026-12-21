package main

import (
	"image"
	stdcolor "image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/layout"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/theme/brand"
	"github.com/vibrantgio/theme/tokens"
)

func pick(m Model, name string, dark bool) Model {
	return ReduceModel(m, SelectStyle{Index: styleIndex(m.Styles, name, dark), Dark: dark})
}

func applyPair(p highlight.StylePair, c tokens.PlatformColors) markdown.Style {
	return CodeStyle(c, tokens.DefaultTypography, c.ControlBackground, p)
}

func applyAlone(name string, c tokens.PlatformColors) markdown.Style {
	return applyPair(highlight.StylePair{Light: name, Dark: name}, c)
}

// In window pixels, from the same constants the page lays out with.
func stripTop() int { return int(Pad) + int(TitleH) + int(Gap) }

func stripH() int { return int(tokens.Comfortable.ControlHeight) }

func contentTop() int { return stripTop() + stripH() + int(TabGap) }

func boxTopAfter(titleTop int) int { return titleTop + int(GroupTitleH) + int(GroupBelow) }

func pictureTitleTop() int { return contentTop() }

func pictureBoxTop() int { return boxTopAfter(pictureTitleTop()) }

func colourTitleTop() int { return pictureBoxTop() + int(PictureBoxH) + int(GroupAbove) }

func colourBoxTop() int { return boxTopAfter(colourTitleTop()) }

func faceTitleTop() int { return contentTop() }

func faceBoxTop() int { return boxTopAfter(faceTitleTop()) }

func styleTitleTop() int { return faceBoxTop() + int(FaceBoxH) + int(GroupAbove) }

func styleBoxTop() int { return boxTopAfter(styleTitleTop()) }

func previewBoxTop() int { return boxTopAfter(contentTop()) }

// The footer is pinned to the page's bottom margin, and the tabs above it take
// what is left.
func footerTop() int { return windowH - int(Pad) - int(FooterH) }

func codeBoxBottom() int { return footerTop() - int(GroupAbove) }

func boxLead() int { return int(Pad) + int(BoxInset) }

func boxTrail() int { return windowW - int(Pad) - int(BoxInset) }

func previewBoxLead() int { return int(Pad) + int(StyleW) + int(Gap) }

// The point faceFillX is clear of both the marker and the name, so the row's
// own fill can be read there.
func faceChipX(i int) int { return boxLead() + i*(int(FaceChipW)+int(CellGap)) }

func faceMarkX(i int) int { return faceChipX(i) + int(StyleIndent)/2 }

func faceFillX(i int) int { return faceChipX(i) + int(StyleIndent) + 4 }

// The box's content is one row tall, so both code faces are on one centre line.
func faceRowY() int { return faceBoxTop() + int(BoxPad) + int(FaceRowH)/2 }

func styleListTop() int { return styleBoxTop() + int(BoxPad) }

func styleListBottom() int { return codeBoxBottom() - int(BoxPad) }

func styleRowY(i int) int { return styleListTop() + i*int(StyleRowH) + int(StyleRowH)/2 }

// The column's first item is its top padding row, so name k is item k+1, and
// the box's padding scrolls with the names.
func styleNameY(k int, q layout.Position) int {
	top := func(item int) int {
		if item == 0 {
			return 0
		}
		return int(BoxPad) + (item-1)*int(StyleRowH)
	}
	return styleBoxTop() + top(k+1) - top(q.First) - q.Offset + int(StyleRowH)/2
}

func styleMarkX() int { return boxLead() + int(StyleIndent)/2 }

// This point is clear of both the row's marker and its name, so the row's own
// fill can be read there.
func rowFillX() int { return boxLead() + int(StyleIndent) + 4 }

// The code block fills all of the preview's box.
func previewRect() image.Rectangle {
	return image.Rect(previewBoxLead(), previewBoxTop(), windowW-int(Pad), codeBoxBottom())
}

func previewFill(m Model, c tokens.PlatformColors) stdcolor.NRGBA {
	shown := PreviewSet(c, m, m.Dark(c))
	return CodeStyle(shown, tokens.DefaultTypography, PaletteFrom(WindowSet(c, m)).Backdrop, m.AppliedStyles()).CodeBackground
}

// The window shapes its text through one shaper with a cache inside it, so two
// frames whose captions differ by a word come out a level or two of
// antialiasing apart in glyphs neither frame changed. The tolerance is above
// that and far below a recolour.
const pixelJitter = 8

func movedIn(a, b *image.RGBA, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if apart(p.R, q.R) > pixelJitter || apart(p.G, q.G) > pixelJitter ||
				apart(p.B, q.B) > pixelJitter || apart(p.A, q.A) > pixelJitter {
				n++
			}
		}
	}
	return n
}

func apart(a, b uint8) int {
	if a > b {
		return int(a) - int(b)
	}
	return int(b) - int(a)
}

// A surface filled in a colour and composited over nothing keeps that colour
// exactly, so the count is how much of the window a fill reached.
func exactly(img *image.RGBA, c stdcolor.NRGBA) int {
	n, b := 0, img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if p := img.RGBAAt(x, y); p.R == c.R && p.G == c.G && p.B == c.B {
				n++
			}
		}
	}
	return n
}

// The column brings the applied style into view when its list is new, and a
// test that reads rows by position needs the rows where it left them.
func settled(dark bool) *codeState {
	cs := newCodeState()
	cs.styles.shown, cs.styles.dark = true, dark
	return cs
}

func pageWith(t *testing.T, m Model, c tokens.PlatformColors, cs *codeState) *image.RGBA {
	t.Helper()
	return pageState(t, m, c, image.Pt(windowW, windowH), cs)
}

// The two are compared as sets: the column's order is the window's own
// decision, and it is asserted where that decision is made.
func TestEveryStyleIsOnOffer(t *testing.T) {
	got := styleOptions()
	names := make([]string, len(got))
	for i, b := range got {
		names[i] = b.Name
	}
	want := highlight.Styles()
	if offered := slices.Sorted(slices.Values(names)); !slices.Equal(offered, want) {
		t.Errorf("the chooser offers %d names, the highlighting package has %d", len(offered), len(want))
	}
	if len(names) < 70 {
		t.Errorf("only %d styles on offer — the embedded set alone is larger than that", len(names))
	}
	if !slices.Contains(names, highlight.DefaultStyle) {
		t.Errorf("the default style %q is not on offer", highlight.DefaultStyle)
	}
}

// The mark is the only difference: a loaded style is applied exactly like an
// embedded one. The mark is there because "did my file load" is the first
// question of anybody who dropped a file in.
func TestAStyleFromTheFolderJoinsTheColumn(t *testing.T) {
	const style = `<style name="quayside-day">
  <entry type="Background" style="bg:#fdf6e3 #586e75"/>
  <entry type="Keyword" style="bold #d33682"/>
  <entry type="LiteralString" style="#2aa198"/>
</style>
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "quayside.xml"), []byte(style), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if names, skipped := highlight.LoadDir(dir); len(names) != 1 || len(skipped) != 0 {
		t.Fatalf("loaded %v and skipped %v, want the one style", names, skipped)
	}
	var found *StyleOption
	for _, b := range styleOptions() {
		if b.Name == "quayside-day" {
			found = &b
		}
	}
	if found == nil {
		t.Fatal("a style read from the folder is not on offer in the column")
	}
	if !found.Added {
		t.Error("a style read from the folder is not marked as one — it reads as something that ships")
	}
	for _, b := range styleOptions() {
		if b.Name == highlight.DefaultStyle && b.Added {
			t.Error("an embedded style is marked as added")
		}
	}
}

// A kept name that this build cannot resolve opens on the appearance's default,
// not on whatever sorted first. A file that predates the pair names one style
// with no appearance: the window keeps it for the appearance it was fitted to
// and opens the other on the default, so a style balanced for a light page does
// not go on a near-black slab.
func TestTheWindowOpensOnTheKeptStyles(t *testing.T) {
	m := withStyles()
	d := highlight.DefaultStyles()
	for _, tc := range []struct {
		name        string
		kept        brand.StylePair
		light, dark string
	}{
		{"a pair that resolves", brand.StylePair{Light: "github", Dark: "dracula"}, "github", "dracula"},
		{"names that do not", brand.StylePair{Light: "a-style-nobody-wrote", Dark: "another"}, d.Light, d.Dark},
		{"nothing kept", brand.StylePair{}, d.Light, d.Dark},
		{"one dark style from a file that predates the pair", brand.StylePair{Light: "dracula", Dark: "dracula"}, d.Light, "dracula"},
		{"one light style from a file that predates the pair", brand.StylePair{Light: "github", Dark: "github"}, "github", d.Dark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := m.adoptKept(brand.Brand{ThemeColor: sceneAccent, Style: tc.kept})
			if got.Style(false) != tc.light || got.Style(true) != tc.dark {
				t.Errorf("opened on %q under the sun and %q under the moon, want %q and %q",
					got.Style(false), got.Style(true), tc.light, tc.dark)
			}
			if want := (highlight.StylePair{Light: tc.light, Dark: tc.dark}); got.KeptStyles != want {
				t.Errorf("the kept styles read %+v, want %+v", got.KeptStyles, want)
			}
			if !slices.Contains(got.VisibleStyles(false), got.LightAt) ||
				!slices.Contains(got.VisibleStyles(true), got.DarkAt) {
				t.Error("an applied style is missing from the list of the appearance it colours")
			}
		})
	}
}

// Only the preview's box is counted, so a marked row moving in the column
// cannot pass for a recolour.
func TestChoosingAStyleRecoloursTheCode(t *testing.T) {
	for _, tc := range []struct {
		scheme    string
		dark      bool
		set       tokens.PlatformColors
		one, then string
	}{
		{"under the sun", false, tokens.PlatformLight, "github", "solarized-light"},
		{"under the moon", true, tokens.PlatformDark, "dracula", "monokai"},
	} {
		t.Run(tc.scheme, func(t *testing.T) {
			m := ReduceModel(onCode(judging()), SetScheme{Dark: tc.dark})
			for _, name := range []string{tc.one, tc.then} {
				if !m.Styles[styleIndex(m.Styles, name, tc.dark)].Suits(tc.dark) {
					t.Fatalf("%q is not on the list this scheme shows", name)
				}
			}
			first := pageWith(t, pick(m, tc.one, tc.dark), tc.set, settled(tc.dark))
			second := pageWith(t, pick(m, tc.then, tc.dark), tc.set, settled(tc.dark))
			if n := movedIn(first, second, previewRect()); n == 0 {
				t.Error("switching the syntax style changed no pixel of the sample — the code is not following the choice")
			} else {
				t.Logf("switching the style moved %d pixels of the sample", n)
			}
		})
	}
}

// The assertions are inside a single render, so a window that repaints
// wholesale cannot pass by accident.
func TestTheChosenStyleIsMarked(t *testing.T) {
	m := onCode(judging())
	visible := m.VisibleStyles(false)
	if len(visible) < 3 {
		t.Fatalf("the light half holds %d styles — too few to tell a marked row from its neighbours", len(visible))
	}
	for _, row := range []int{0, 1, 2} {
		img := pageWith(t, ReduceModel(m, SelectStyle{Index: visible[row], Dark: false}),
			tokens.PlatformLight, settled(false))
		at := func(r int) stdcolor.RGBA { return img.RGBAAt(styleMarkX(), styleRowY(r)) }
		for _, other := range []int{0, 1, 2} {
			if other == row {
				continue
			}
			if at(row) == at(other) {
				t.Errorf("with row %d chosen, it is drawn exactly like row %d — nothing marks the choice", row, other)
			}
		}
		if a, b := (row+1)%3, (row+2)%3; at(a) != at(b) {
			t.Errorf("with row %d chosen, rows %d and %d differ from each other — more than one row is marked", row, a, b)
		}
	}
}

// A name chosen from behind the thing it changes is chosen blind.
func TestTheListStandsBesideThePreview(t *testing.T) {
	c := tokens.PlatformLight
	img := pageWith(t, onCode(judging()), c, settled(false))
	p := PaletteFrom(c)
	gapX := int(Pad) + int(StyleW) + int(Gap)/2
	if got := img.RGBAAt(gapX, styleRowY(0)); !is(got, p.Backdrop) {
		t.Errorf("the run between the list and the preview drew %v, want the window's plane %v", got, p.Backdrop)
	}
	if got := img.RGBAAt(int(Pad)+int(StyleW)-1, styleRowY(0)); !is(got, p.Surface) {
		t.Errorf("the trailing edge of the list's box drew %v, want the group's box %v", got, p.Surface)
	}
	box := previewRect()
	m := onCode(judging())
	if got, want := img.RGBAAt(box.Min.X+int(BoxRadius), box.Min.Y+int(BoxRadius)), previewFill(m, c); !is(got, want) {
		t.Errorf("the preview's code block drew %v, want the style's background %v", got, want)
	}
}

func TestTheColumnScrollsToEveryNameOnIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
		set  tokens.PlatformColors
	}{{"sun", false, tokens.PlatformLight}, {"moon", true, tokens.PlatformDark}} {
		t.Run(tc.name, func(t *testing.T) {
			m := ReduceModel(onCode(judging()), SetScheme{Dark: tc.dark})
			visible := m.VisibleStyles(tc.dark)
			n := len(visible)
			if n < 3 {
				t.Fatalf("the %s lists %d styles — too few to scroll", tc.name, n)
			}
			shows := codeBoxBottom() - styleBoxTop()
			cs := settled(tc.dark)
			pageWith(t, m, tc.set, cs)
			if got := cs.styles.st.Viewport(); got > shows {
				t.Errorf("the column lays out in %d points where the window shows %d of it — %d names sit under the fold with no scroll that reaches them",
					got, shows, (got-shows)/int(StyleRowH))
			}
			t.Logf("the %s lists %d names and the window shows %d points of the column", tc.name, n, cs.styles.st.Viewport())

			// The last name is the applied one, so its marker is what says the
			// column arrived there.
			on := ReduceModel(m, SelectStyle{Index: visible[n-1], Dark: tc.dark})
			end := settled(tc.dark)
			pageWith(t, on, tc.set, end)
			// The column's items are the names and a padding row above and
			// below them.
			end.styles.st.ScrollToEnd(n + 2)
			img := pageWith(t, on, tc.set, end)
			q := end.styles.st.Position()
			if last := q.First + q.Count; last < n+2 {
				t.Fatalf("scrolled to its end the column shows items %d to %d of %d — the last %d cannot be reached",
					q.First+1, last, n+2, n+2-last)
			}
			y := styleNameY(n-1, q)
			if y >= styleListBottom() {
				t.Fatalf("the last name is laid out at y=%d, past the box's bottom padding at y=%d", y, styleListBottom())
			}
			if mark, plain := img.RGBAAt(styleMarkX(), y), img.RGBAAt(styleMarkX(), styleNameY(n-2, q)); mark == plain {
				t.Errorf("the last name is applied and its row at y=%d is drawn %v, exactly like an unmarked row — nothing on screen says the column reached it",
					y, mark)
			}
		})
	}
}

// A second control could be set to disagree with the appearance on screen; this
// test asserts that there is no second control.
func TestTheColumnFollowsTheSchemeSwitch(t *testing.T) {
	m := onCode(judging())
	light := ReduceModel(m, SetScheme{Dark: false}).VisibleStyles(false)
	dark := ReduceModel(m, SetScheme{Dark: true}).VisibleStyles(true)
	t.Logf("the sun lists %d styles and the moon %d, out of %d", len(light), len(dark), len(m.Styles))
	if len(light) == 0 || len(dark) == 0 {
		t.Fatalf("one half of the list came out empty: %d light, %d dark", len(light), len(dark))
	}
	if len(light) == len(m.Styles) || len(dark) == len(m.Styles) {
		t.Error("a half of the list is the whole list — nothing is being filtered")
	}
	for _, i := range light {
		if b := m.Styles[i]; !b.Light {
			t.Errorf("the sun lists %q, which was fitted to a dark background", b.Name)
		}
	}
	for _, i := range dark {
		if b := m.Styles[i]; !b.Dark {
			t.Errorf("the moon lists %q, which was fitted to a light background", b.Name)
		}
	}
	sun := pageWith(t, ReduceModel(m, SetScheme{Dark: false}), tokens.PlatformLight, settled(false))
	moon := pageWith(t, ReduceModel(m, SetScheme{Dark: true}), tokens.PlatformLight, settled(true))
	column := image.Rect(int(Pad), styleListTop(), int(Pad)+int(StyleW), styleRowY(4))
	if movedIn(sun, moon, column) == 0 {
		t.Error("the column drew the same pixels under both schemes — the list is not following the switch")
	}
}

// The two styles are unrelated, so no counterpart rule could reach one from the
// other.
const (
	pairLight = "github"
	pairDark  = "dracula"
)

func paired(t *testing.T) Model {
	t.Helper()
	m := pick(pick(onCode(judging()), pairLight, false), pairDark, true)
	if m.Style(false) != pairLight || m.Style(true) != pairDark {
		t.Fatalf("the model applied %q and %q, want %q and %q", m.Style(false), m.Style(true), pairLight, pairDark)
	}
	return m
}

func TestFlippingTheSwitchChangesTheAppliedStyle(t *testing.T) {
	m := paired(t)
	sun := ReduceModel(m, SetScheme{Dark: false})
	moon := ReduceModel(m, SetScheme{Dark: true})
	if sun.AppliedStyles() != moon.AppliedStyles() {
		t.Errorf("flipping the scheme edited the pair: %+v became %+v", sun.AppliedStyles(), moon.AppliedStyles())
	}
	if got := sun.Style(false); got != pairLight {
		t.Errorf("under the sun the applied style is %q, want %q", got, pairLight)
	}
	if got := moon.Style(true); got != pairDark {
		t.Errorf("under the moon the applied style is %q, want %q", got, pairDark)
	}

	// A window that went on drawing through the other member would match the
	// other plate here.
	const src = "// greet.\nfunc greet(name string) string { return name }\n"
	for _, tc := range []struct {
		name string
		dark bool
		set  tokens.PlatformColors
	}{
		{"under the sun", false, tokens.PlatformLight},
		{"under the moon", true, tokens.PlatformDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			applied := m.Style(tc.dark)
			got := applyPair(m.AppliedStyles(), tc.set)
			want := applyAlone(applied, tc.set)
			other := applyAlone(m.Style(!tc.dark), tc.set)
			gotRuns, wantRuns := got.Highlight("go", src), want.Highlight("go", src)
			otherRuns := other.Highlight("go", src)
			if len(gotRuns) == 0 || len(gotRuns) != len(wantRuns) {
				t.Fatalf("the sample split into %d runs, %s alone gives %d", len(gotRuns), applied, len(wantRuns))
			}
			if got.CodeBackground != want.CodeBackground || got.CodeColor != want.CodeColor {
				t.Fatalf("the sample sits on %v under %v foreground, %s alone gives %v under %v",
					got.CodeBackground, got.CodeColor, applied, want.CodeBackground, want.CodeColor)
			}
			coloured, differ := 0, 0
			for i := range gotRuns {
				if gotRuns[i].Color != wantRuns[i].Color {
					t.Fatalf("run %d is %v, %s alone gives %v", i, gotRuns[i].Color, applied, wantRuns[i].Color)
				}
				if gotRuns[i].Color.A != 0 {
					coloured++
				}
				if i < len(otherRuns) && gotRuns[i].Color != otherRuns[i].Color {
					differ++
				}
			}
			backgroundsDiffer := got.CodeBackground != other.CodeBackground
			if coloured == 0 || (differ == 0 && !backgroundsDiffer) {
				t.Fatalf("%d runs carry a colour, %d differ from the other member's and the backgrounds differ=%v — this pair cannot show which member is applied",
					coloured, differ, backgroundsDiffer)
			}
			t.Logf("%s: %d runs, %d coloured, %s's plate on %v", tc.name, len(gotRuns), coloured, applied, got.CodeBackground)
		})
	}
}

func TestEachSchemeRendersThroughItsOwnMember(t *testing.T) {
	style := paired(t)
	for _, tc := range []struct {
		name    string
		dark    bool
		set     tokens.PlatformColors
		other   string // the member for the appearance NOT on screen
		instead string // and the member for the one that is
	}{
		{"under the sun", false, tokens.PlatformLight, "monokai", "solarized-light"},
		{"under the moon", true, tokens.PlatformDark, "solarized-light", "monokai"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			on := ReduceModel(style, SetScheme{Dark: tc.dark})
			was := pageWith(t, on, tc.set, settled(tc.dark))
			hidden := pick(on, tc.other, !tc.dark)
			got := pageWith(t, hidden, tc.set, settled(tc.dark))
			if n := golden.PixelDiff(was, got); n != 0 {
				t.Errorf("choosing %q for the appearance that is not showing repainted %d pixels", tc.other, n)
			}
			shown := pick(on, tc.instead, tc.dark)
			if img := pageWith(t, shown, tc.set, settled(tc.dark)); golden.PixelDiff(was, img) == 0 {
				t.Errorf("choosing %q for the appearance on screen changed no pixel", tc.instead)
			}
		})
	}
}

// One family's three dark flavours are the same colours at the same strengths
// on three different backgrounds. The sample shows each style's own background,
// so the difference between them is on screen.
func TestThreeFlavoursOfOneFamilyAreThreeDifferentSamples(t *testing.T) {
	moon := ReduceModel(onCode(judging()), SetScheme{Dark: true})
	c := tokens.PlatformDark
	flavours := []string{"catppuccin-frappe", "catppuccin-macchiato", "catppuccin-mocha"}
	backgrounds := make([]stdcolor.NRGBA, len(flavours))
	for i, name := range flavours {
		backgrounds[i] = applyAlone(name, c).CodeBackground
		t.Logf("%s draws its fence on %v", name, backgrounds[i])
	}
	for i, a := range flavours {
		for j := i + 1; j < len(flavours); j++ {
			if backgrounds[i] == backgrounds[j] {
				t.Errorf("%s and %s put the same background %v under a fence — these two cannot be told apart", a, flavours[j], backgrounds[i])
			}
		}
	}
	for i, name := range flavours {
		img := pageWith(t, pick(moon, name, true), c, settled(true))
		own := exactly(img, backgrounds[i])
		if own == 0 {
			t.Errorf("%s is chosen and not one pixel of the window is its background %v", name, backgrounds[i])
		}
		for j, other := range backgrounds {
			if j == i {
				continue
			}
			if n := exactly(img, other); n >= own {
				t.Errorf("with %s chosen, %d pixels are its background and %d are %s's — the sample is not showing what was picked",
					name, own, n, flavours[j])
			}
		}
		t.Logf("%s chosen: %d pixels of its own background on screen", name, own)
	}
}

func TestAPressIsForTheAppearanceItWasMadeUnder(t *testing.T) {
	m := withStyles()
	d := highlight.DefaultStyles()
	if under := pick(m, "solarized-light", false); under.Style(false) != "solarized-light" || under.Style(true) != d.Dark {
		t.Errorf("a press under the sun left the pair %+v, want the light member alone moved", under.AppliedStyles())
	}
	if under := pick(m, "monokai", true); under.Style(true) != "monokai" || under.Style(false) != d.Light {
		t.Errorf("a press under the moon left the pair %+v, want the dark member alone moved", under.AppliedStyles())
	}
}

func TestBothMembersOfThePairAreKept(t *testing.T) {
	for _, tc := range []struct {
		scheme string
		dark   bool
	}{
		{"pressed under the sun", false},
		{"pressed under the moon", true},
	} {
		t.Run(tc.scheme, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "theme.json")
			m := ReduceModel(paired(t), SetScheme{Dark: tc.dark})
			m.KeepPath = path
			m = ReduceModel(m, HexTyped{Text: "#e8112d"})
			_, cmd := Update(m, KeepColor{})
			msg, err := cmd.First()
			if err != nil {
				t.Fatalf("the keep command failed: %v", err)
			}
			m = ReduceModel(m, msg)
			kept := brand.KeptFrom(path)
			if kept.Style.Light != pairLight || kept.Style.Dark != pairDark {
				t.Errorf("the file holds %+v, want %q under the sun and %q under the moon", kept.Style, pairLight, pairDark)
			}
			if !m.IsKept() {
				t.Error("the window does not report the kept choice as kept")
			}
			back := withStyles().adoptKept(kept)
			if back.Style(false) != pairLight || back.Style(true) != pairDark {
				t.Errorf("a window opening on the kept file landed on %q and %q", back.Style(false), back.Style(true))
			}
		})
	}
}

func TestKeepingWritesTheStylesBesideTheColour(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	m := ReduceModel(onCode(judging()), HexTyped{Text: "#e8112d"})
	m.KeepPath = path
	m = pick(m, "monokai", true)
	_, cmd := Update(m, KeepColor{})
	msg, err := cmd.First()
	if err != nil {
		t.Fatalf("the keep command failed: %v", err)
	}
	m = ReduceModel(m, msg)
	kept := brand.KeptFrom(path)
	if kept.Style.Dark != "monokai" || kept.Style.Light != highlight.DefaultStyle {
		t.Errorf("the file holds %+v, want monokai under the moon and the default under the sun", kept.Style)
	}
	if col, _ := m.Color(); kept.ThemeColor != col {
		t.Errorf("the file holds the colour %v, want %v", kept.ThemeColor, col)
	}
	if !m.IsKept() {
		t.Error("the window does not report the kept choice as kept")
	}
	if pick(m, "dracula", true).IsKept() {
		t.Error("choosing another style left the window claiming the theme on screen was kept")
	}
	if pick(m, "solarized-light", false).IsKept() {
		t.Error("choosing a style for the other appearance left the window claiming the theme on screen was kept")
	}
}

// The styles folder is a place people edit by hand.
func TestAMalformedStyleIsNamedAndNotThrown(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "half-typed.xml"), []byte("<style name=\"x\"><entry"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	names, skipped := highlight.LoadDir(dir)
	if len(names) != 0 || len(skipped) != 1 {
		t.Fatalf("loaded %v and skipped %v, want the one bad file skipped", names, skipped)
	}
	sentence := skippedSentence(skipped)
	if sentence == "" {
		t.Fatal("a skipped style produced nothing to show")
	}
	t.Logf("the caption reads: %s", sentence)
	m := onCode(judging())
	without := page(t, m, tokens.PlatformLight)
	m.Problem = sentence
	with := page(t, m, tokens.PlatformLight)
	if golden.PixelDiff(without, with) == 0 {
		t.Error("the window drew the same pixels with and without a style it could not load")
	}
}
