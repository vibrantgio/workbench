package main

import "time"

// The command layer stamps At; the reducer never reads the clock.
type Sample struct {
	At   time.Time
	V, I float64
}

type Model struct {
	// "monitor", "presets" or "device".
	Screen string

	Status string

	// True while polls are succeeding.
	Online bool

	// The slower re-reads of the profile, device settings and presets count
	// from it, so edits made on the unit's own pane show up in the app.
	PollCount int

	Demo bool

	// HaveR reports whether a poll has arrived yet.
	R     Reading
	HaveR bool

	// HaveS reports whether S has arrived yet.
	S     Settings
	HaveS bool

	// HaveD reports whether D has arrived yet.
	D     DeviceSettings
	HaveD bool

	// Oldest first.
	History []Sample

	// HavePresets reports whether the read after connect has landed.
	Presets     [10]Preset
	HavePresets bool

	// 0..9, or noEdit while the Presets tab shows the list.
	EditPreset int
	// Counts the moments the editor's fields are emptied: a save accepted, or
	// the editor closed. The view compares it frame to frame; the fields' text
	// is in the view, not here.
	EditClears int
	// Counts the Save requests made while the editor is open. The editor's Save
	// button saves on the first frame after the count changes, because the
	// fields' text is in the view.
	Saves int

	// The LVP override decision: setting the input cutoff above the live
	// input voltage trips protection and cuts the output the moment it is
	// written, so that write waits here for explicit confirmation.
	// LVPPending is the value awaiting the decision and LVPPendingVIn the
	// input voltage it was judged against (snapshotted so the dialog text
	// holds still while polls continue).
	LVPConfirmOpen bool
	LVPPending     float64
	LVPPendingVIn  float64
	LVPPendingSet  Preset
	LVPPendingN    int  // the memory group it goes to
	LVPPendingStay bool // whether the editor stays open once written

	Notice string
}
