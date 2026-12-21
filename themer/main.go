package main

import (
	"fmt"
	stdcolor "image/color"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/brand"
	specsystem "github.com/vibrantgio/theme/system"
	specwin "github.com/vibrantgio/theme/window"
)

func main() {
	go run()
	app.Main()
}

// The size of the sitedocs window. The Code tab's style group and preview take
// the height that is left under the face group, so the tab fills the window
// without a scroll.
const (
	windowW = 1200
	windowH = 800
)

// On macOS the content extends behind a transparent title bar, so the title
// row stands at the very top of the window; everywhere else the treatment
// contributes no options and the window keeps the decorations the platform
// gives it. The name is passed even where the treatment hides the title text,
// because Mission Control, the Dock and the screen reader all still read it.
func WindowOptions() []app.Option {
	return append(desktop.FullSizeContent(),
		app.Title(AppName),
		app.Size(unit.Dp(windowW), unit.Dp(windowH)),
	)
}

func platformColors(interval time.Duration) rx.Observable[mvu.Message] {
	return rx.Map(specsystem.Live(interval), func(a specsystem.Appearance) mvu.Message {
		col, ok := specsystem.PlatformColor(a)
		if !ok {
			col = stdcolor.NRGBA{}
		}
		return PlatformColorChanged{Color: col}
	})
}

func run() {
	mvuWin := mvu.NewWindow(WindowOptions()...)

	// The treatment hides the three standard window buttons and Gio re-hides them
	// on every rebuild of the window's configuration, so this call is a
	// re-assertion rather than a one-off unhide. The placement uses that same
	// re-assertion, so stating it once at startup holds for the window's life,
	// across a resize too.
	desktop.ShowWindowButtons(mvuWin)
	buttons := WindowButtons()
	desktop.PlaceWindowButtonsAt(buttons.Leading, buttons.Center)

	// The drop target is constructed before the window renders a frame: it claims
	// the window's view-event stream.
	zones := &desktop.ZoneGroup{}
	drops := desktop.NewDropTarget(mvuWin, zones)

	// The platform's "Show scroll bars" setting is read once here: a window asks
	// the platform when it is built, never on a frame.
	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second, brand.Kept().Options()...))

	// Away from macOS the menu bar declaration is inert.
	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), drops.Messages(), menu.Messages(), platformColors(time.Second)), Init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(models, zones, bars)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "themer:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
