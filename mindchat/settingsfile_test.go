package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
)

// runSettings drives the real mvu.Loop over a catalogue with no key, so no
// message reaches the network, and returns the config file's path.
func runSettings(t *testing.T, messages ...mvu.Message) string {
	t.Helper()
	dir := t.TempDir()
	seed := Model{
		DataDir:   dir,
		Providers: []Provider{{Name: "Local", BaseURL: "http://localhost:1/v1"}},
	}
	in := make(chan mvu.Message, len(messages))
	init := func() (Model, mvu.Command) { return seed, mvu.DoNothing() }
	models, runner := mvu.Loop(rx.Recv(in), init, Update)
	t.Cleanup(func() { runner.Unsubscribe(); runner.Wait() })
	sub := models.Subscribe(rx.GoroutineContext(), func(Model, error, bool) {})
	t.Cleanup(sub.Unsubscribe)
	for _, m := range messages {
		in <- m
	}
	return filepath.Join(dir, "config.json")
}

// keptName polls the config file until the deadline and returns the first
// provider's name it holds, or "" when the file holds none.
func keptName(file string, until time.Time) string {
	name := ""
	for time.Now().Before(until) {
		var c Config
		if data, err := os.ReadFile(file); err == nil && json.Unmarshal(data, &c) == nil && len(c.Providers) > 0 {
			name = c.Providers[0].Name
			if name == "Renamed" {
				return name
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return name
}

func TestTheFileHoldsAnEditWithNoSave(t *testing.T) {
	file := runSettings(t, OpenSettings{}, EditProvider{Field: FieldName, Text: "Renamed"})
	if got := keptName(file, time.Now().Add(EditSettleDelay+2*time.Second)); got != "Renamed" {
		t.Fatalf("config file names %q, want the typed name once the typing stops", got)
	}
}

func TestTheCloseWritesAnEditBeforeTheTypingSettles(t *testing.T) {
	file := runSettings(t, OpenSettings{}, EditProvider{Field: FieldName, Text: "Renamed"}, CloseSettings{})
	if got := keptName(file, time.Now().Add(EditSettleDelay/2)); got != "Renamed" {
		t.Fatalf("config file names %q, want the typed name written at the close", got)
	}
}
