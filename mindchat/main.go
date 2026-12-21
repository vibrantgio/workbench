package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/settings"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/brand"
	specsystem "github.com/vibrantgio/theme/system"
	specwin "github.com/vibrantgio/theme/window"
)

func main() {
	go MindChat()
	app.Main()
}

func MindChat() {
	// On macOS the window's content extends behind a transparent title bar, so
	// the sidebar's surface and the transcript's fill each reach the window's top
	// edge. Everywhere else the treatment contributes no options. The title is
	// passed all the same: the treatment hides the text, but Mission Control, the
	// Dock and VoiceOver read it.
	mvuWin := mvu.NewWindow(shell.PaneWindow(
		app.Title("MindChat"),
		app.Size(unit.Dp(1024), unit.Dp(768)),
		app.MinSize(unit.Dp(575), unit.Dp(256)),
	)...)
	// Gio re-hides the standard window buttons on every rebuild of the window's
	// configuration; the shell registers the re-assertion on the mvu configure
	// seam.
	shell.StandWindowButtons(mvuWin, nil)

	// A nil memory is a working one: the window opens on the defaults and keeps
	// nothing.
	widths, err := shell.RememberArrangement(filepath.Join(appOrg, appName), defaultArrangement(), frameLimits)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mindchat: the window will not remember its pane:", err)
	}

	// A window asks the platform for its "Show scroll bars" setting when it is
	// built, never on a frame.
	bars := desktop.ScrollBars()

	live := specsystem.LiveTheme(time.Second, brand.Kept().Options()...)
	w := specwin.New(mvuWin, live)

	// The Settings window exists before the loop, and the loop makes the
	// models: the groups subscribe only when the window opens, after the
	// loop has started.
	var models rx.Observable[Model]
	prefs := settings.New(live, SettingsGroups(rx.Defer(func() rx.Observable[Model] { return models }), bars)...)
	// Settings is the library's item. Away from macOS the declaration is inert
	// and the chords carry the actions alone.
	menu := desktop.NewMenuBar(mvuWin, MenuItems(prefs.Item())...)

	update := func(m Model, msg mvu.Message) (Model, mvu.Command) {
		switch msg := msg.(type) {
		case shell.ArrangementMessage:
			return m, widths.Update(msg)
		case settings.Message:
			prefs.Update(msg)
		}
		return Update(m, msg)
	}
	models, runner := mvu.Loop(rx.Merge(widths.Messages(mvuWin.Messages()), menu.Messages(), prefs.Messages()), opensOn(Init, widths.Arrangement()), update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	renderErr := w.Render(buildLayers(models, widths, bars)).Wait()
	// os.Exit below ends the process before the update could write an
	// arrangement that changed inside the delay.
	if !widths.Wait() {
		fmt.Fprintln(os.Stderr, "mindchat: the update did not take the window's close, and the last arrangement may be lost")
	}
	if renderErr != nil {
		fmt.Fprintln(os.Stderr, "mindchat:", renderErr)
		os.Exit(1)
	}
	os.Exit(0)
}

// The width is the shell's own to apply and is not the model's. The shown
// state is the model's, because the pane is sent away by a message and
// nothing but the model may say whether it stands.
func opensOn(init func() (Model, mvu.Command), a shell.Arrangement) func() (Model, mvu.Command) {
	return func() (Model, mvu.Command) {
		m, cmd := init()
		m.SidebarHidden = !a.PaneShown
		return m, cmd
	}
}
