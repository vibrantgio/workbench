package main

import (
	"image"
	"image/color"
	"testing"

	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/dialog"
	"github.com/vibrantgio/patterns/table"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// Read out of menu.go's table, so the chord the window binds and the chord this
// test drives are one declaration.
var prefsAccelerator = commandKey(OpenPreferences{})

// A real input.Router proves the modifier requirement rather than reading it.
func driveShortcut(t *testing.T, events ...key.Event) int {
	t.Helper()
	fired := 0
	area := shortcutArea(prefsAccelerator, func(layout.Context) { fired++ })

	r := new(gioinput.Router)
	frame := func() {
		ops := new(op.Ops)
		gtx := layout.Context{
			Constraints: layout.Exact(image.Pt(400, 300)),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         ops,
			Source:      r.Source(),
		}
		area(gtx)
		r.Frame(ops)
	}
	// Frame 1 registers the key area; the events are then queued and drained
	// by frame 2.
	frame()
	for _, e := range events {
		r.Queue(e)
	}
	frame()
	return fired
}

// key.ModShortcut resolves to Cmd on darwin and Ctrl elsewhere, so the same
// event literal is the right chord on every platform feeds runs on.
func TestPrefsAcceleratorFiresOnShortcutModifier(t *testing.T) {
	if n := driveShortcut(t, key.Event{
		Name:      prefsAccelerator,
		Modifiers: key.ModShortcut,
		State:     key.Press,
	}); n != 1 {
		t.Errorf("shortcut+, fired %d times, want 1", n)
	}
}

// Without Filter.Required the dialog would open every time someone typed a
// comma into the article search field.
func TestPrefsAcceleratorIgnoresBareComma(t *testing.T) {
	if n := driveShortcut(t, key.Event{
		Name:  prefsAccelerator,
		State: key.Press,
	}); n != 0 {
		t.Errorf("bare , fired %d times, want 0", n)
	}
}

// Only the Press edge counts, or the dialog would toggle twice per keypress.
func TestPrefsAcceleratorIgnoresRelease(t *testing.T) {
	if n := driveShortcut(t, key.Event{
		Name:      prefsAccelerator,
		Modifiers: key.ModShortcut,
		State:     key.Release,
	}); n != 0 {
		t.Errorf("release fired %d times, want 0", n)
	}
}

func TestUpdateOpenClosePreferences(t *testing.T) {
	m := initialModel()
	if m.prefsOpen {
		t.Fatal("seed model has the Preferences dialog open")
	}
	m, _ = Update(m, OpenPreferences{})
	if !m.prefsOpen {
		t.Fatal("OpenPreferences did not open the dismissible dialog")
	}
	// This message stands in for the close X, Escape and a backdrop press, which
	// all reach it through dialog.Props.OnClose.
	m, _ = Update(m, ClosePreferences{})
	if m.prefsOpen {
		t.Fatal("ClosePreferences did not close the dismissible dialog")
	}
}

func TestUpdateSetRowsPerPageAppliesLiveAndResetsPage(t *testing.T) {
	m := initialModel()
	if m.rowsPerPage != defaultRowsPerPage {
		t.Fatalf("seed rowsPerPage = %d, want %d", m.rowsPerPage, defaultRowsPerPage)
	}
	m, _ = Update(m, OpenPreferences{})
	m, _ = Update(m, SetPage{Page: 3})
	m, _ = Update(m, SetRowsPerPage{Rows: 25})
	if m.rowsPerPage != 25 {
		t.Errorf("rowsPerPage = %d, want 25", m.rowsPerPage)
	}
	if m.currentPage != 1 {
		t.Errorf("currentPage = %d, want 1 (a bigger page size shrinks the page count)", m.currentPage)
	}
	if !m.prefsOpen {
		t.Error("changing a preference closed the dismissible dialog; a dismissible dialog's preferences apply under it")
	}
}

func TestUpdateSetRowsPerPageRejectsNonPositive(t *testing.T) {
	m := initialModel()
	for _, n := range []int{0, -5} {
		got, _ := Update(m, SetRowsPerPage{Rows: n})
		if got.rowsPerPage != defaultRowsPerPage {
			t.Errorf("SetRowsPerPage{%d} set rowsPerPage = %d; a non-positive page size would divide by zero downstream", n, got.rowsPerPage)
		}
	}
}

func TestUpdateToggleUnreadOnlyResetsPage(t *testing.T) {
	m := initialModel()
	m, _ = Update(m, SetPage{Page: 2})
	m, _ = Update(m, ToggleUnreadOnly{})
	if !m.unreadOnly {
		t.Error("ToggleUnreadOnly did not turn the preference on")
	}
	if m.currentPage != 1 {
		t.Errorf("currentPage = %d, want 1", m.currentPage)
	}
	m, _ = Update(m, ToggleUnreadOnly{})
	if m.unreadOnly {
		t.Error("ToggleUnreadOnly did not turn the preference back off")
	}
}

func TestUnreadOnlyArticlesFilters(t *testing.T) {
	all := hardCodedArticles()
	if got := unreadOnlyArticles(all, false); len(got) != len(all) {
		t.Fatalf("unreadOnly off dropped articles: %d of %d", len(got), len(all))
	}
	got := unreadOnlyArticles(all, true)
	if len(got) == 0 || len(got) == len(all) {
		t.Fatalf("unreadOnly on kept %d of %d articles; the fixture needs a mix to make this test meaningful", len(got), len(all))
	}
	for _, a := range got {
		if !a.Unread {
			t.Fatalf("read article %q survived the unread-only filter", a.Title)
		}
	}
}

// Built from the static Render paths of the same button calls preferencesPane
// composes, at the default preferences. Sharp radii keep the golden
// deterministic.
func staticPreferencesBody(shaper *text.Shaper, colors tokens.PlatformColors) layout.Widget {
	render := func(title string, emph button.Emphasis) layout.Widget {
		return button.Render(shaper, title, colors, tokens.Spacing, dialogSharpRadius,
			tokens.DefaultTypography.SystemFont, tokens.Comfortable,
			button.RenderState{Emphasis: emph})
	}
	tok := themeTokens{col: colors, typ: tokens.DefaultTypography, shaper: shaper}
	return func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		rowH := gtx.Dp(unit.Dp(prefsRowHDp))
		sizes := []layout.Widget{
			render("5", button.Ghost),
			render("10", button.Tonal),
			render("25", button.Ghost),
		}
		y := prefsRow(gtx, tok, 0, w, rowH, "Rows per page", sizes, gtx.Dp(unit.Dp(prefsSizeBtnW)))
		y += gtx.Dp(unit.Dp(prefsRowGapDp))
		y = prefsRow(gtx, tok, y, w, rowH, "Unread only",
			[]layout.Widget{render("Off", button.Ghost)}, gtx.Dp(unit.Dp(prefsToggleBtnW)))
		return layout.Dimensions{Size: image.Pt(w, y)}
	}
}

func TestPreferencesPaneGolden(t *testing.T) {
	shaper := tokens.DefaultTypography.DeterministicShaper()
	cases := []struct {
		name   string
		colors tokens.PlatformColors
		bg     color.NRGBA
	}{
		{"preferences-pane-light", tokens.PlatformLight, color.NRGBA{R: 240, G: 240, B: 240, A: 255}},
		{"preferences-pane-dark", tokens.PlatformDark, color.NRGBA{R: 20, G: 20, B: 20, A: 255}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			props := dialog.Props{
				Title:  "Preferences",
				Body:   staticPreferencesBody(shaper, tc.colors),
				Shaper: shaper,
			}
			if props.Purpose() != dialog.PurposeDismissible {
				t.Fatalf("Preferences dialog purpose = %v, want %v", props.Purpose(), dialog.PurposeDismissible)
			}
			m := dialog.Render(shaper, props, true, tc.colors, tokens.Spacing, dialogSharpRadius,
				tokens.DefaultTypography.Title2, tokens.Comfortable)
			golden.Render(t, tc.name, image.Pt(dialogFrameW, dialogFrameH), scene(m, tc.bg))
		})
	}
}

// At 1000 dp the dialog surface is its 560 dp maximum, centred, so it spans
// x∈[220,780) and leaves a clean strip of table either side.
const (
	prefsFrameW = 1000
	prefsFrameH = 700
)

// The region excludes the dialog's surface, whose buttons change emphasis when
// a preference changes. go-blog holds 14 articles, so ten to a page fills these
// rows and five to a page empties them.
var prefsArticlesRegion = image.Rect(20, 60, 216, prefsFrameH-20)

var prefsScrimRegion = image.Rect(prefsFrameW/2-260, prefsFrameH/2-120, prefsFrameW/2+260, prefsFrameH/2+120)

// It composes preferencesPane over the table articlesMain builds rather than
// subscribing feedsShellLayer, which keeps the frame tight enough for the two
// regions to mean what they say.
func TestPreferencesPaneOverArticlesLive(t *testing.T) {
	send, modelObs := rx.Subject[Model](0, 1, 256)
	th := rx.Of(theme.Default())

	articlesObs := articlesMain(th,
		rx.Map(modelObs, func(m Model) FeedID { return m.selectedFeed }),
		rx.Map(modelObs, func(m Model) ArticleID { return m.selectedArticle }),
		rx.Map(modelObs, func(m Model) int { return m.currentPage }),
		rx.Map(modelObs, func(m Model) table.Sort { return m.sort }),
		rx.Map(modelObs, func(m Model) int { return m.rowsPerPage }),
		rx.Map(modelObs, func(m Model) bool { return m.unreadOnly }),
		rx.Map(modelObs, func(m Model) string { return m.query }),
		tooltip.NewArbiter(), desktop.ScrollBarsWhenScrolling,
	)
	prefsObs := preferencesPane(th,
		rx.Map(modelObs, func(m Model) bool { return m.prefsOpen }),
		rx.Map(modelObs, func(m Model) int { return m.rowsPerPage }),
		rx.Map(modelObs, func(m Model) bool { return m.unreadOnly }),
		dialog.NewArbiter(),
	)
	composed := rx.Map(rx.CombineLatest2(articlesObs, prefsObs),
		func(n rx.Tuple2[articleSlots, layout.Widget]) layout.Widget {
			rowsW, paneW := n.First.Rows, n.Second
			return func(gtx layout.Context) layout.Dimensions {
				dims := rowsW(gtx)
				if paneW != nil {
					paneW(gtx)
				}
				return dims
			}
		},
	)

	emissions := make(chan layout.Widget, 64)
	sub := composed.Subscribe(rx.GoroutineContext(), func(w layout.Widget, _ error, done bool) {
		if !done && w != nil {
			select {
			case emissions <- w:
			default:
			}
		}
	})
	defer sub.Unsubscribe()

	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	size := image.Pt(prefsFrameW, prefsFrameH)
	snap := func(what string) *image.RGBA {
		return golden.Capture(t, size, scene(awaitStableWidget(t, emissions, what), bg))
	}

	m := initialModel()
	send.Next(m)
	closed := snap("initial model")

	m, _ = Update(m, OpenPreferences{})
	send.Next(m)
	open := snap("OpenPreferences")
	if n := regionDiff(closed, open, prefsScrimRegion); n <= 0 {
		t.Errorf("frame unchanged after OpenPreferences (diff=%d in the scrim region); the dismissible dialog did not open", n)
	}

	m, _ = Update(m, SetRowsPerPage{Rows: 5})
	send.Next(m)
	resized := snap("SetRowsPerPage{5}")
	if !m.prefsOpen {
		t.Fatal("SetRowsPerPage closed the dismissible dialog")
	}
	if n := regionDiff(open, resized, prefsArticlesRegion); n <= 0 {
		t.Errorf("table unchanged beside the open dismissible dialog after SetRowsPerPage{5} (diff=%d); the preference did not apply live", n)
	}

	m, _ = Update(m, ClosePreferences{})
	send.Next(m)
	dismissed := snap("ClosePreferences")
	if n := regionDiff(open, dismissed, prefsScrimRegion); n <= 0 {
		t.Errorf("scrim still painted after ClosePreferences (diff=%d); the dismissible dialog did not dismiss", n)
	}
}

// The rail's column and the toolbar are at the leading and top edges, so a
// centred sample of the 1200×800 frame lies wholly inside the region the
// dialog covers.
var shellPrefsScrimRegion = image.Rect(shellFrameW/2-260, shellFrameH/2-120, shellFrameW/2+260, shellFrameH/2+120)

// Closing the dialog must put the shell back exactly, because every layer here
// is a pure function of model and theme.
func TestPreferencesPaneInShellLive(t *testing.T) {
	send, modelObs := rx.Subject[Model](0, 1, 256)
	layer := feedsShellLayer(rx.Of(theme.Default()), modelObs, nil, desktop.ScrollBarsWhenScrolling)

	emissions := make(chan layout.Widget, 64)
	sub := layer.Subscribe(rx.GoroutineContext(), func(w layout.Widget, err error, done bool) {
		if err != nil {
			t.Errorf("shell layer errored: %v", err)
			return
		}
		if !done && w != nil {
			select {
			case emissions <- w:
			default:
			}
		}
	})
	defer sub.Unsubscribe()

	bg := color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	size := image.Pt(shellFrameW, shellFrameH)
	snap := func(what string) *image.RGBA {
		return golden.Capture(t, size, scene(awaitStableWidget(t, emissions, what), bg))
	}

	m := initialModel()
	send.Next(m)
	closed := snap("initial model")

	m, _ = Update(m, OpenPreferences{})
	send.Next(m)
	if !m.prefsOpen {
		t.Fatal("OpenPreferences did not open the dismissible dialog in the model")
	}
	open := snap("OpenPreferences")
	if n := regionDiff(closed, open, shellPrefsScrimRegion); n <= 0 {
		t.Errorf("shell frame unchanged after OpenPreferences (diff=%d in the scrim region); the dismissible dialog never reached the composed shell", n)
	}

	m, _ = Update(m, ClosePreferences{})
	send.Next(m)
	dismissed := snap("ClosePreferences")
	if n := golden.PixelDiff(closed, dismissed); n != 0 {
		t.Errorf("shell after ClosePreferences differs from the pre-open shell by %d pixel(s); the dismissible dialog did not dismiss cleanly", n)
	}
}
