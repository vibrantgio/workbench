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

// This application keeps its own files in this directory, inside the OS config
// directory.
const appName = "feeds"

func main() {
	go run()
	app.Main()
}

func run() {
	// The title is passed all the same: the full-size-content treatment hides
	// the text, but Mission Control, the Dock and VoiceOver read it.
	mvuWin := mvu.NewWindow(shell.PaneWindow(
		app.Title("Feeds"),
		app.Size(unit.Dp(1200), unit.Dp(800)),
	)...)
	// Gio re-hides the standard window buttons on every rebuild of the
	// window's configuration.
	shell.StandWindowButtons(mvuWin, nil)

	// A nil memory is a working one: the window opens on the defaults and
	// keeps nothing.
	widths, err := shell.RememberArrangement(appName, defaultArrangement(), frameLimits)
	if err != nil {
		fmt.Fprintln(os.Stderr, "feeds: the window will not remember its columns:", err)
	}

	menu := desktop.NewMenuBar(mvuWin, MenuItems()...)

	// The platform's "Show scroll bars" setting is read once here: a window
	// asks the platform when it is built, never on a frame.
	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second))

	init := func() (Model, mvu.Command) { return initialModel(), mvu.DoNothing() }
	update := func(m Model, msg mvu.Message) (Model, mvu.Command) {
		switch msg := msg.(type) {
		case shell.ArrangementMessage:
			return m, widths.Update(msg)
		}
		return Update(m, msg)
	}
	models, runner := mvu.Loop(rx.Merge(widths.Messages(mvuWin.Messages()), menu.Messages()), openedOn(init, widths.Arrangement()), update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	renderErr := w.Render(buildLayers(models, widths, bars)).Wait()
	// os.Exit below ends the process before the update could write an
	// arrangement that changed inside the delay.
	if !widths.Wait() {
		fmt.Fprintln(os.Stderr, "feeds: the update did not take the window's close, and the last arrangement may be lost")
	}
	if renderErr != nil {
		fmt.Fprintln(os.Stderr, renderErr)
		os.Exit(1)
	}
	os.Exit(0)
}
