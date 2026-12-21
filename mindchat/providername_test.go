package main

// A provider name that is empty or that another provider has does not
// apply, under the Settings entry: the choice keeps its last value, and the
// Name field shows that the value did not apply.

import (
	"image"
	"testing"

	"gioui.org/io/event"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/vibrantgio/components/golden"
)

func editName(m Model, text string) Model {
	m, _ = Update(m, EditProvider{Field: FieldName, Text: text})
	return m
}

func openedOnOpenAI(t *testing.T) Model {
	t.Helper()
	m, _ := Update(demoModel(), OpenSettings{})
	if p, _ := m.SelectedProvider(); p.Name != "OpenAI" {
		t.Fatalf("the settings opened on %q, want OpenAI", p.Name)
	}
	return m
}

// checkFile fails when the file the model writes holds an empty provider
// name or one name twice.
func checkFile(t *testing.T, m Model) {
	t.Helper()
	providers := m.Config().Providers
	for i, p := range providers {
		if p.Name == "" {
			t.Errorf("the file holds an empty provider name at %d", i)
		}
		if ProviderNameTaken(providers, i, p.Name) {
			t.Errorf("the file holds the provider name %q twice", p.Name)
		}
	}
}

func TestAnEmptyProviderNameDoesNotApplyAndShowsNoReason(t *testing.T) {
	for _, text := range []string{"", "   "} {
		m := openedOnOpenAI(t)
		gen := m.Settings.WriteGen
		m = editName(m, text)
		if p, _ := m.SelectedProvider(); p.Name != "OpenAI" {
			t.Errorf("%q renamed the provider to %q", text, p.Name)
		}
		if m.Settings.NameHeld != NameEmpty {
			t.Errorf("%q held as %d, want NameEmpty", text, m.Settings.NameHeld)
		}
		if m.Settings.WriteGen != gen {
			t.Errorf("%q started a write of the file", text)
		}
		if settingsBodyHeight(m.Settings) != SettingsBodyHeight {
			t.Errorf("%q gave the Name row a sentence", text)
		}
		checkFile(t, m)
	}
}

func TestTheNameOfAnotherProviderDoesNotApplyAndShowsTheReason(t *testing.T) {
	for _, text := range []string{"xAI", "xai", " XAI "} {
		m := openedOnOpenAI(t)
		m = editName(m, text)
		if p, _ := m.SelectedProvider(); p.Name != "OpenAI" {
			t.Errorf("%q renamed the provider to %q", text, p.Name)
		}
		if m.Settings.NameHeld != NameTaken {
			t.Errorf("%q held as %d, want NameTaken", text, m.Settings.NameHeld)
		}
		if m.DefaultProvider != "OpenAI" {
			t.Errorf("%q moved the default provider to %q", text, m.DefaultProvider)
		}
		if settingsBodyHeight(m.Settings) != SettingsBodyHeight+SettingsCaptionRow {
			t.Errorf("%q gave the Name row no sentence", text)
		}
		checkFile(t, m)
	}
}

func TestTheEndOfTheEditPutsBackTheLastName(t *testing.T) {
	ends := map[string]func(Model) Model{
		"keyboard leaves":  func(m Model) Model { m, _ = Update(m, EndNameEdit{}); return m },
		"another provider": func(m Model) Model { m, _ = Update(m, SelectProvider{Index: 1}); return m },
		"dialog closes":    func(m Model) Model { m, _ = Update(m, CloseSettings{}); return m },
	}
	for name, end := range ends {
		for _, text := range []string{"", "xAI"} {
			m := editName(openedOnOpenAI(t), text)
			epochs := [2]int{m.Settings.Epoch, m.Settings.NameEpoch}
			m = end(m)
			if m.Settings.NameHeld != NameApplied {
				t.Errorf("%s with %q: the field still holds a text that did not apply", name, text)
			}
			if m.Settings.Open && epochs == [2]int{m.Settings.Epoch, m.Settings.NameEpoch} {
				t.Errorf("%s with %q: the Name field is not seeded again with the last name", name, text)
			}
			if m.Providers[0].Name != "OpenAI" {
				t.Errorf("%s with %q: the provider is named %q", name, text, m.Providers[0].Name)
			}
		}
	}

	// The keyboard leaves a field that holds an applied name: the field is
	// not seeded again, so the editor that has the text keeps it.
	m := editName(openedOnOpenAI(t), "Mine")
	before := m.Settings.NameEpoch
	m, _ = Update(m, EndNameEdit{})
	if m.Settings.NameEpoch != before {
		t.Error("the end of an applied edit seeded the Name field again")
	}
}

func TestANameThatAppliesAgainRemovesTheBadge(t *testing.T) {
	m := editName(openedOnOpenAI(t), "xAI")
	m = editName(m, "xAI 2")
	if m.Settings.NameHeld != NameApplied {
		t.Errorf("held as %d after a name that applies", m.Settings.NameHeld)
	}
	if p, _ := m.SelectedProvider(); p.Name != "xAI 2" {
		t.Errorf("the provider is named %q, want xAI 2", p.Name)
	}
	if settingsBodyHeight(m.Settings) != SettingsBodyHeight {
		t.Error("the Name row keeps its sentence")
	}

	// A change of case of the provider's own name is no other provider's.
	m = editName(openedOnOpenAI(t), "openai")
	if p, _ := m.SelectedProvider(); p.Name != "openai" || m.Settings.NameHeld != NameApplied {
		t.Errorf("the provider's own name in another case: %q, held %d", p.Name, m.Settings.NameHeld)
	}
}

func TestARenameMovesEveryPlaceThatNamesTheProvider(t *testing.T) {
	m := openedOnOpenAI(t)
	m.CurrentChat.Provider, m.CurrentChat.Model = "OpenAI", "gpt-5.5"
	m.Streams = map[int]StreamState{1: {Chat: m.CurrentChat.Name, Provider: "OpenAI", Model: "gpt-5.5"}}
	m.Settings.Errors = map[string]string{"OpenAI": "", "xAI": "HTTP 401"}
	for _, text := range []string{"O", "Op", "Open", "Open ", "Open Lab"} {
		m = editName(m, text)
	}
	if m.DefaultProvider != "Open Lab" {
		t.Errorf("the default provider is %q", m.DefaultProvider)
	}
	if err, ok := m.Settings.Errors["Open Lab"]; !ok || err != "" {
		t.Errorf("the check result did not follow: %v", m.Settings.Errors)
	}
	if _, ok := m.Settings.Errors["OpenAI"]; ok {
		t.Errorf("the old name keeps a check result: %v", m.Settings.Errors)
	}
	if m.CurrentChat.Provider != "Open Lab" {
		t.Errorf("the open chat's provider is %q", m.CurrentChat.Provider)
	}
	if m.Streams[1].Provider != "Open Lab" {
		t.Errorf("the open exchange's provider is %q", m.Streams[1].Provider)
	}
	if p, id, _ := m.EffectiveModel(); p.Name != "Open Lab" || id != "gpt-5.5" {
		t.Errorf("the chat uses %q %q", p.Name, id)
	}

	// A template is a rename too.
	m, _ = Update(m, ApplyTemplate{Index: 2})
	if m.CurrentChat.Provider != "OpenRouter" || m.DefaultProvider != "OpenRouter" {
		t.Errorf("a template left the chat on %q and the default on %q", m.CurrentChat.Provider, m.DefaultProvider)
	}
}

func TestTheFileNeverHoldsAnEmptyNameOrANameTwice(t *testing.T) {
	m := openedOnOpenAI(t)
	steps := []any{
		EditProvider{Field: FieldName, Text: ""},
		EditProvider{Field: FieldName, Text: "x"},
		EditProvider{Field: FieldName, Text: "xA"},
		EditProvider{Field: FieldName, Text: "xAI"},
		CloseSettings{},
		OpenSettings{},
		AddProvider{},
		EditProvider{Field: FieldName, Text: "OPENAI"},
		EditProvider{Field: FieldName, Text: ""},
		ApplyTemplate{Index: 1},
		EditProvider{Field: FieldName, Text: "xa"},
		RemoveProvider{},
	}
	for i, step := range steps {
		m, _ = Update(m, step)
		t.Run(string(rune('a'+i)), func(t *testing.T) { checkFile(t, m) })
	}
}

// typedInto drives the window through its opening frames and then the
// events, so that the Name field, which holds the keyboard when the dialog
// opens, holds the typed text.
func typedInto(w layout.Widget, size image.Point, events ...event.Event) layout.Widget {
	r := new(gioinput.Router)
	drive := func() {
		var ops op.Ops
		w(layout.Context{
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(size),
			Ops:         &ops,
			Source:      r.Source(),
		})
		r.Frame(&ops)
	}
	drive()
	drive()
	for _, e := range events {
		r.Queue(e)
		drive()
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Source = r.Source()
		return w(gtx)
	}
}

// TestTheNameTakenGolden records the dialog while its Name field holds the
// name of another provider: the Error badge beside the field and the
// sentence under the row.
func TestTheNameTakenGolden(t *testing.T) {
	saved := windowButtonsEnd
	defer func() { windowButtonsEnd = saved }()
	windowButtonsEnd = func() unit.Dp { return buttonsEndDp }

	m := settingsWithKey("")
	m = editName(m, "xAI")
	if m.Settings.NameHeld != NameTaken {
		t.Fatalf("held as %d, want NameTaken", m.Settings.NameHeld)
	}
	for _, tc := range schemes {
		name := "window-settings-name-taken-" + tc.name
		t.Run(name, func(t *testing.T) {
			w := typedInto(withWindowControls(frame(t, tc.c, m)), windowSize,
				key.EditEvent{Range: key.Range{Start: 0, End: len("OpenAI")}, Text: "xAI"},
				key.SelectionEvent{Start: len("xAI"), End: len("xAI")},
			)
			golden.Render(t, name, windowSize, w)
		})
	}
}
