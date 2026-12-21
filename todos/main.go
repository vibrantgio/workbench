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
	"github.com/vibrantgio/patterns/shell"
	specsystem "github.com/vibrantgio/theme/system"
	specwin "github.com/vibrantgio/theme/window"
)

func main() {
	go run()
	app.Main()
}

// The whole-window render test draws the composition at exactly this size.
const (
	winW unit.Dp = 650
	winH unit.Dp = 600
)

func run() {
	// On macOS FullSizeContent extends the content behind a transparent title
	// bar with the window control buttons floating over it, so the fill this
	// window paints reaches its top edge; on every other platform it returns no
	// options and the window keeps its normal decorations. app.Title stays even
	// though the treatment hides the title text — Mission Control, the Dock and
	// VoiceOver still read it.
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("Todos"),
		app.Size(winW, winH),
	)...)
	// Gio re-hides the standard window buttons on every configuration
	// rebuild, so StandWindowButtons re-asserts them on the mvu OnConfigure
	// seam. Post-construction options must go through mvuWin.Option — never
	// mvuWin.Window().Option — or the buttons vanish.
	shell.StandWindowButtons(mvuWin, nil)

	// The setting is read once here: a window asks the platform when it is
	// built, never on a frame.
	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second))

	// Away from macOS the menu bar declaration is inert.
	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), menu.Messages()), Init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	if err := w.Render(buildLayers(models, bars)).Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "todos:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
