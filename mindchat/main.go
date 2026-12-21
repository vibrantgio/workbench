// Command mindchat is a ChatGPT-style chat client on the Vibrant Gio stack:
// mvu.NewWindow wrapped in a theme window with a live OS theme, a Model
// observable driven by mvu.Loop — whose command runner feeds side-effect
// messages (config/history I/O, the streaming OpenAI completion) back into
// the update scan — and layout.Widgets that route every event through
// mvu.MessageOp.
//
// A message says two things separately: its role, the chat API's word for
// who it is from (user or assistant), and its kind — a turn, a turn still
// arriving, a failed turn, or a note the application itself wrote.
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

// MindChat drives the MindChat window; one function per window, so further
// windows get sibling functions with their own theme and loop.
func MindChat() {
	// The full-size-content treatment: on macOS the window's content extends
	// behind a transparent title bar, so the sidebar's surface and the
	// transcript's fill each reach the window's top edge and there is no
	// native white strip standing above either of them. Everywhere else the
	// treatment contributes no options and the window keeps the decorations
	// its platform gives it. The title is passed all the same — the treatment
	// hides the text, but Mission Control, the Dock and VoiceOver read it.
	mvuWin := mvu.NewWindow(shell.PaneWindow(
		app.Title("MindChat"),
		app.Size(unit.Dp(1024), unit.Dp(768)),
		app.MinSize(unit.Dp(575), unit.Dp(256)),
	)...)
	// Gio re-hides the standard window buttons on every rebuild of the
	// window's configuration; the shell registers the re-assertion on the
	// mvu configure seam and places them where the pane's own strip keeps
	// them, measured from the window's glass and from nothing drawn beneath
	// them — which is what lets the pane be sent away without the window's
	// own controls moving.
	shell.StandWindowButtons(mvuWin, nil)

	// The arrangement inside the window is this application's own to keep:
	// how wide the conversation pane stands, and whether it stands at all.
	// A nil memory is a working one — the window opens on the defaults and
	// keeps nothing.
	widths, err := shell.RememberArrangement(filepath.Join(appOrg, appName), defaultArrangement(), frameLimits)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mindchat: the window will not remember its pane:", err)
	}

	// The platform's "Show scroll bars" setting, read once here and handed
	// to the composition: a window asks the platform when it is built,
	// never on a frame.
	bars := desktop.ScrollBars()

	live := specsystem.LiveTheme(time.Second, brand.Kept().Options()...)
	w := specwin.New(mvuWin, live)

	// The Settings window exists before the loop, and the loop makes the
	// models: the groups subscribe only when the window opens, after the
	// loop has started.
	var models rx.Observable[Model]
	prefs := settings.New(live, SettingsGroups(rx.Defer(func() rx.Observable[Model] { return models }), bars)...)
	// The items post the same messages as the window's own chords, from the
	// same table (menu.go), except Settings, which is the library's item; away from macOS the declaration is inert and the
	// chords carry the actions alone.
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

// opensOn seats the window's first model on the arrangement that was kept:
// the pane stands where the reader left it, which is what the kept shown
// state is for — a reader who sent the pane away and found it back on the
// next launch would be reading a defect.
//
// The width is the shell's own to apply and is not the model's; the shown
// state is the model's, because the pane is sent away by a message and
// nothing but the model may say whether it stands.
func opensOn(init func() (Model, mvu.Command), a shell.Arrangement) func() (Model, mvu.Command) {
	return func() (Model, mvu.Command) {
		m, cmd := init()
		m.SidebarHidden = !a.PaneShown
		return m, cmd
	}
}
