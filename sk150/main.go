package main

import (
	"fmt"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	themesystem "github.com/vibrantgio/theme/system"
	themewin "github.com/vibrantgio/theme/window"
)

func main() {
	go run()
	app.Main()
}

// The two history charts under the Monitor tab take whatever height is left
// under the header, the tab strip and the readout pane, so the height is set
// by them: 110 dp each is the least at which both read as charts, and the
// native title-bar strip caps 32 dp off the top before any of the page is laid
// out (desktop.TopInset measures 32 on current macOS). 471 is the narrowest
// width that still holds the readout pane at its own 431 dp between the page's
// 20 dp insets. Shorter than this height the charts are crushed.
const (
	winW unit.Dp = 720
	winH unit.Dp = 903
	minW unit.Dp = 471
	minH unit.Dp = 903
)

func run() {
	for _, arg := range os.Args[1:] {
		if arg == "demo" {
			startDemo = true
			setBus(newSimDevice())
			continue
		}
		if len(arg) == 2 && arg[0] == 'M' && arg[1] >= '0' && arg[1] <= '9' {
			startScreen = "presets"
			startEditPreset = int(arg[1] - '0')
			continue
		}
		for _, s := range tabScreens {
			if arg == s {
				startScreen = s
			}
		}
	}
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("SK150 Control"),
		app.Size(winW, winH),
		app.MinSize(minW, minH),
	)...)
	desktop.ShowWindowButtons(mvuWin)

	// A window asks the platform for the "Show scroll bars" setting when it is
	// built, never on a frame.
	bars := desktop.ScrollBars()

	w := themewin.New(mvuWin, themesystem.LiveTheme(time.Second))

	// Away from macOS the menu bar declaration is inert.
	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), menu.Messages()), Init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(models, postMessage, bars)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "sk150:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
