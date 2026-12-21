package main

import "time"

// Screen is one of tabScreens.
type SetScreen struct {
	Screen string
}

// An empty Err means that the device answered.
type Connected struct {
	Err string
}

// The poll command stamps At when the reading arrives.
type Polled struct {
	R   Reading
	At  time.Time
	Err string
}

type SettingsRead struct {
	S   Settings
	Err string
}

type PresetsRead struct {
	Presets [10]Preset
	Err     string
}

type DeviceSettingsRead struct {
	D   DeviceSettings
	Err string
}

// What names the action for the notice line; an empty What is silent on success.
// The flags say which blocks to re-read.
type Written struct {
	What     string
	Err      string
	Settings bool // the live group changed
	Presets  bool
	Device   bool
}

type Notice struct {
	Text string
}

// Restarting the app returns to real hardware.
type EnterDemo struct{}

// The Save item of the menu bar and its chord post SavePreset.
type SavePreset struct{}

// The Monitor's Set button posts EditActivePreset.
type EditActivePreset struct{}

type ApplyDevice struct {
	F    Field
	Text string
}

type SetSwitch struct {
	S  Switch
	On bool
}

// Confirming writes the pending cutoff even though it will trip protection
// immediately.
type ConfirmLVP struct{}

type DismissLVP struct{}

type ToggleOutput struct{}

type ClearProtection struct{}

// N is 0..9.
type RecallPreset struct{ N int }

// N is 0..9; noEdit closes the editor.
type EditPreset struct{ N int }

// Each field is taken from its text where one was typed, and from the stored
// group otherwise. Stay keeps the editor open afterwards (Return in a field);
// the Save button returns to the list.
type SavePresetEdit struct {
	N     int
	Texts map[Field]string
	Stay  bool
}
