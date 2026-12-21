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
	specsystem "github.com/vibrantgio/theme/system"
	specwin "github.com/vibrantgio/theme/window"
)

// Wide enough for a full row of cells with a margin either side, tall enough for
// the hero plus every row the roster fills.
const winW, winH = unit.Dp(1340), unit.Dp(966)

func main() {
	go run()
	app.Main()
}

func run() {
	// app.Title stays even though the full-size content hides the title text:
	// Mission Control, the Dock and VoiceOver still read it.
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("Vibrant Gio Workbench"),
		app.Size(winW, winH),
	)...)
	// Gio re-hides the standard window buttons on every configuration rebuild.
	// Post-construction options must go through mvuWin.Option, never
	// mvuWin.Window().Option, or the buttons vanish.
	desktop.ShowWindowButtons(mvuWin)

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second))

	// Away from macOS the menu bar declaration is inert.
	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), menu.Messages()), Init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(mvuWin.Window(), models)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "workbench:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
