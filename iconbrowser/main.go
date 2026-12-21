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

func main() {
	go run()
	app.Main()
}

// Wide enough for six catalogue cells across, tall enough that the first
// screenful of the Material grid stands under both section labels. Named so a
// render made outside the running window draws the frame at the size the
// window actually shows.
const (
	winW unit.Dp = 1000
	winH unit.Dp = 700
)

func run() {
	// app.Title stays even though the full-size content hides the title text:
	// Mission Control, the Dock and VoiceOver still read it.
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("Icon browser"),
		app.Size(winW, winH),
	)...)
	// Gio re-hides the standard window buttons on every configuration rebuild.
	// Post-construction options must go through mvuWin.Option, never
	// mvuWin.Window().Option, or the buttons vanish.
	desktop.ShowWindowButtons(mvuWin)

	// A window asks the platform for the "Show scroll bars" setting when it is
	// built, never on a frame.
	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second))

	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), menu.Messages()), Init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(models, bars)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "iconbrowser:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
