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
	"github.com/vibrantgio/patterns/shell"
	specsystem "github.com/vibrantgio/theme/system"
	specwin "github.com/vibrantgio/theme/window"
)

func main() {
	go run()
	app.Main()
}

// The stored renders are drawn at this size too.
var (
	winW = 2*boardInset + 3*columnWidth + 2*columnGap
	winH = unit.Dp(600)
)

func defaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Documents", "Kanban.md"), nil
}

func run() {
	if err := runWindow(); err != nil {
		fmt.Fprintln(os.Stderr, "kanban:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runWindow() error {
	path := ""
	if len(os.Args) > 1 {
		path = os.Args[1]
	} else {
		p, err := defaultPath()
		if err != nil {
			return err
		}
		path = p
	}
	data, seen, err := openBoard(path)
	if err != nil {
		return err
	}
	file := newBoardFile(path, seen)
	name := filepath.Base(path)

	// On macOS FullSizeContent extends the content behind a transparent
	// title bar with the window control buttons over it, so the content
	// fill reaches the window's top edge. app.Title stays: Mission Control,
	// the Dock and VoiceOver read it.
	mvuWin := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title(name),
		app.Size(winW, winH),
	)...)
	// Options after construction go through mvuWin.Option, never
	// mvuWin.Window().Option, or the control buttons vanish.
	shell.StandWindowButtons(mvuWin, nil)

	bars := desktop.ScrollBars()

	w := specwin.New(mvuWin, specsystem.LiveTheme(time.Second))
	init := func() (Model, mvu.Command) { return newModel(name, data), mvu.DoNothing() }
	// Away from macOS the menu declaration is inert, and the board's keys
	// are the only way to undo and to move a card by keyboard.
	menu := desktop.NewMenuBar(mvuWin, menuBar()...)
	models, runner := mvu.Loop(rx.Merge(mvuWin.Messages(), watch(file, pollInterval), menu.Messages()), init, newUpdate(file))
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	shown := models.Subscribe(rx.GoroutineContext(), func(m Model, err error, done bool) {
		if !done {
			showMenus(menu, m)
		}
	})
	defer shown.Unsubscribe()

	return w.Render(buildLayers(models, bars)).Wait()
}
