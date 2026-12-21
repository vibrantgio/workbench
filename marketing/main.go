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
	"github.com/vibrantgio/theme/brand"
	specsystem "github.com/vibrantgio/theme/system"
	specwin "github.com/vibrantgio/theme/window"
)

const (
	windowW = 1200
	windowH = 1040
)

func main() {
	go run()
	app.Main()
}

func run() {
	// app.Title stays even though FullSizeContent hides the title text: Mission
	// Control, the Dock and VoiceOver still read it.
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("SimpleApps"),
		app.Size(unit.Dp(windowW), unit.Dp(windowH)),
	)...)
	// Gio re-hides the standard window buttons on every configuration rebuild,
	// so ShowWindowButtons re-asserts them on the mvu OnConfigure seam.
	desktop.ShowWindowButtons(mvuWin)

	// A window asks the platform for its "Show scroll bars" setting when it is
	// built, never on a frame.
	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second, brand.Kept().Options()...))

	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), menu.Messages()), Init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(mvuWin.Window(), models, bars)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "marketing:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
