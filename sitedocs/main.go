package main

import (
	"fmt"
	"image"
	stdcolor "image/color"
	"os"
	"strconv"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/pane"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/brand"
	specsystem "github.com/vibrantgio/theme/system"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
	specwin "github.com/vibrantgio/theme/window"
)

const (
	windowW = 1200
	windowH = 800
)

func main() {
	go run()
	app.Main()
}

func run() {
	// app.Title stays even though FullSizeContent hides the title text: Mission
	// Control, the Dock and VoiceOver read it all the same.
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("Site Docs"),
		app.Size(unit.Dp(windowW), unit.Dp(windowH)),
	)...)
	// Gio re-hides the standard window buttons on every configuration rebuild,
	// so StandWindowButtons registers a re-assertion on the mvu OnConfigure seam.
	shell.StandWindowButtons(mvuWin, nil)

	// SITEDOCS_RETITLE_MS=<n> retitles the window through mvuWin.Option n
	// milliseconds after launch. A runtime title change is the exact sequence
	// that re-hides the traffic lights without the OnConfigure re-assertion, so
	// this keeps the invariant reproducible: run with the variable set and watch
	// the buttons survive.
	if ms := os.Getenv("SITEDOCS_RETITLE_MS"); ms != "" {
		if n, err := strconv.Atoi(ms); err == nil && n > 0 {
			go func() {
				time.Sleep(time.Duration(n) * time.Millisecond)
				mvuWin.Option(app.Title("Site Docs — retitled"))
			}()
		}
	}

	// A window asks the platform for its "Show scroll bars" setting when it is
	// built, never on a frame.
	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, themeObservable(brand.Kept()))

	init := func() (Model, mvu.Command) { return initialModel(), mvu.DoNothing() }
	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)
	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), menu.Messages()), init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(models, bars)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// The 5 s poll interval is the intended low-CPU default, not a workaround:
// each darwin Appearance read is a `defaults` fork+exec (~5.5 ms), so 5 s
// polling costs ~0.1% CPU at idle while keeping dark-mode response well under
// a second of a toggle.
func themeObservable(b brand.Brand) rx.Observable[theme.Theme] {
	return specsystem.LiveTheme(5*time.Second, b.Options()...)
}

// The shaper is the theme's cached Typography shaper: the app builds none of
// its own, so the typefaces come from the theme.
type themeTokens struct {
	col    tokens.PlatformColors
	typ    tokens.Typography
	shaper *text.Shaper
}

func buildLayers(modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		guide, guideFail := loadGuide()
		post := func(gtx layout.Context, msg mvu.Message) { mvu.MessageOp{Message: msg}.Add(gtx.Ops) }
		content, _, _ := docsWindow(th, modelObs, guide, guideFail, bars, post)
		return []rx.Observable[layout.Widget]{
			backdropLayer(th),
			content,
		}
	}
}

// MEASURED at 1x: the toolbar search recess runs x 867–1191 in
// mail-window.png and x 643–967 in voicememos-window.png, 325 wide in both.
const toolbarSearchWDp = 325

func toolbarDepth() unit.Dp { return shell.ChromeTop(shell.ToolbarDepth) }

// The strip has no fill of its own. Over the outline rail it shows the
// rail's fill and seam, so the rail's fill reaches the window's top edge.
func withToolbar(depth func() unit.Dp, c tokens.PlatformColors, field, page layout.Widget) layout.Widget {
	inset := desktop.InsetTop(depth, page)
	return func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(depth())
		w := gtx.Constraints.Max.X
		rail := min(gtx.Dp(unit.Dp(docsOutlineWidthDp)), w)
		if h > 0 {
			paint.FillShape(gtx.Ops, pageFill(c), clip.Rect{Max: image.Pt(w, h)}.Op())
			paintOutlineRail(gtx, image.Pt(rail, h), c)

			rgtx := gtx
			rgtx.Constraints = layout.Exact(image.Pt(rail, h))
			desktop.DragTop(rgtx, depth)

			st := op.Offset(image.Pt(rail, 0)).Push(gtx.Ops)
			tgtx := typeset.WithFill(gtx, pageFill(c))
			tgtx.Constraints = layout.Exact(image.Pt(w-rail, h))
			layoutToolbar(tgtx, field)
			st.Pop()
		}
		return inset(gtx)
	}
}

// The row centres the field on the strip's middle, so the field stands on
// the line of the window's control buttons.
func layoutToolbar(gtx layout.Context, field layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints.Min.Y = 0
	layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, pane.DragFill),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			box := gtx.Dp(toolbarSearchWDp)
			gtx.Constraints.Min = image.Pt(box, 0)
			gtx.Constraints.Max.X = box
			dims := field(gtx)
			return layout.Dimensions{Size: image.Pt(box, dims.Size.Y)}
		}),
		layout.Rigid(pane.DragSpacer(shell.PlatformToolbar.Trail)),
	)
	return layout.Dimensions{Size: size}
}

// The document column and the guide's empty state are drawn on this fill.
func pageFill(c tokens.PlatformColors) stdcolor.NRGBA {
	return c.ControlBackground
}

func backdropLayer(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
		return t.Platform
	})
	return rx.Map(colors, func(c tokens.PlatformColors) layout.Widget {
		return backdrop.Widget(c.WindowBackground)
	})
}

// The document column draws no fill of its own, so the fill past its
// reading measure is this one.
func onPageFill(c tokens.PlatformColors, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, pageFill(c), clip.Rect{Max: gtx.Constraints.Max}.Op())
		return w(typeset.WithFill(gtx, pageFill(c)))
	}
}

// The document and its parse are built once, so an outline click's
// ScrollToBlock moves the same reader.
//
// The source parameter is the injection seam: tests hand it a fixture.
//
// post is how the window's chords post their messages; it is a parameter so
// a test can read what they post. docsWindow also returns the document and
// the finder, so a test can read the find and where the keyboard is.
func docsWindow(
	th rx.Observable[theme.Theme],
	modelObs rx.Observable[Model],
	source []byte,
	fail *guideFailure,
	bars desktop.ScrollBarSetting,
	post func(gtx layout.Context, msg mvu.Message),
) (rx.Observable[layout.Widget], *markdown.Document, *finder) {
	f := &finder{}
	var page rx.Observable[layout.Widget]
	if fail != nil {
		page = guideUnavailableObservable(th, fail, bars)
	} else {
		blocks := markdown.Parse(source)
		f.doc = markdown.NewDocument(blocks)
		page = docsPage(th, modelObs, blocks, f.doc, bars, f.currentMatch)
	}
	field := f.searchField(th)
	colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] { return t.Platform })

	chords := ChordAreas(post)
	// The frame reads and writes the count it last answered, and nothing else
	// does.
	requestsSeen := 0

	full := rx.CombineLatest4(page, field, colors, modelObs)
	return rx.Map(full, func(n rx.Tuple4[layout.Widget, layout.Widget, tokens.PlatformColors, Model]) layout.Widget {
		c, m := n.Third, n.Fourth
		strip := withToolbar(toolbarDepth, c, n.Second, onPageFill(c, n.First))
		return func(gtx layout.Context) layout.Dimensions {
			for _, a := range chords {
				a(gtx)
			}
			if m.searchRequests != requestsSeen {
				requestsSeen = m.searchRequests
				if f.field != nil {
					gtx.Execute(key.FocusCmd{Tag: f.field})
				}
			}
			return strip(gtx)
		}
	}), f.doc, f
}

// current is asked on each frame which match is current, for the scroll
// bar's track.
func docsPage(
	th rx.Observable[theme.Theme],
	modelObs rx.Observable[Model],
	blocks []markdown.Block,
	doc *markdown.Document,
	bars desktop.ScrollBarSetting,
	current func() int,
) rx.Observable[layout.Widget] {
	stateObs := rx.Map(modelObs, func(m Model) outlineState {
		return outlineState{open: m.outlineOpen, selected: m.selectedHeading}
	})
	sidebarObs := docsOutline(th, guideOutline(blocks), stateObs, doc.ScrollToBlock)
	mainObs := guideDocObservable(th, doc, bars, current)
	return rx.Map(rx.CombineLatest2(sidebarObs, mainObs), func(n rx.Tuple2[layout.Widget, layout.Widget]) layout.Widget {
		tree, column := n.First, n.Second
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(tree),
				layout.Flexed(1, column),
			)
		}
	})
}
