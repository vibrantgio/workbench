package main

import (
	"image"
	stdcolor "image/color"

	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/theme/imagecolor"
)

// It carries the preview rather than the original: the original may be
// twenty megapixels, and nothing after this point needs a pixel of it.
type ImageLoaded struct {
	Path       string
	Preview    *image.NRGBA
	Candidates []imagecolor.Candidate
}

// Reason is in the words the window shows. It is a message rather than a
// command error: a file the user dropped by mistake must not end the
// application.
type ImageRejected struct {
	Path   string
	Reason string
}

type SelectCandidate struct {
	Index int
}

type SelectTab struct {
	Index int
}

// It is not a candidate index because it is not a candidate: the colour it
// chooses is whatever the platform is set to at the moment it is drawn, and
// it goes on changing under a window that has chosen it.
type FollowSystem struct{}

// The appearance stream sends it once at startup and again on every change.
// A zero alpha means this platform reports no such colour: from it, a window
// on a desktop that publishes none learns not to offer the choice.
type PlatformColorChanged struct {
	Color stdcolor.NRGBA
}

// It is sent on every change, because a field that only answered on a key
// nobody knows to press would be a field that does nothing.
type HexTyped struct {
	Text string
}

// Dark is the appearance the row was clicked under: the sun's list sets the
// light style and the moon's the dark one. The row knows which list it is on;
// the reducer does not.
type SelectStyle struct {
	Index int
	Dark  bool
}

type SelectMono struct {
	Name string
}

type KeepColor struct{}

// Follows is the file holding the instruction to follow the system rather
// than a colour, in which case ThemeColor is the zero colour.
type ColorKept struct {
	ThemeColor stdcolor.NRGBA
	Follows    bool
	Styles     highlight.StylePair
	Mono       string
}

// Reason is in the words the window shows. It is a message and not a command
// error: a full disk is not a reason to close the window on somebody
// mid-decision.
type KeepFailed struct {
	Reason string
}

type OpenDialog struct{}

type CloseDialog struct{}

// It carries the side to move to rather than a "flip it" instruction, because
// which side is showing depends on a set the reducer never sees: the switch
// knows what it is drawn on, so it says where to go.
type SetScheme struct {
	Dark bool
}
