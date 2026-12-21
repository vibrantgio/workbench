package main

import (
	stdcolor "image/color"
	"time"

	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/brand"
)

// It never fails the command: a disk that will not take the file comes back
// as a KeepFailed message, because the window is still worth looking at
// afterwards.
//
// A style is written as its name, not its colours: a style is a registry
// entry read exactly as it was written, and recording the colours beside it
// would freeze a set somebody else is still entitled to improve. Both styles
// are written, because keeping half of the pair would leave the other
// appearance on a default nobody picked.
//
// When follows is true, the colour and the source go unwritten, because
// neither is true of a colour the platform is still free to change.
func KeepTheme(path string, col stdcolor.NRGBA, follows bool, styles highlight.StylePair, mono, source string) mvu.Command {
	return mvu.Do(func() (mvu.Message, error) {
		return keepTheme(path, col, follows, styles, mono, source), nil
	})
}

// It is KeepTheme's body as a plain function, so the whole path from a press
// to a file is testable without a message loop.
func keepTheme(path string, col stdcolor.NRGBA, follows bool, styles highlight.StylePair, mono, source string) mvu.Message {
	if path == "" {
		return KeepFailed{Reason: "nowhere to keep it: this machine has no config directory"}
	}
	kept := brand.KeptFrom(path)
	kept.ThemeColor, kept.FollowSystem, kept.Source = col, follows, source
	kept.Style = brand.StylePair{Light: styles.Light, Dark: styles.Dark}
	kept.Mono = mono
	// A keep is a new writing of the file, so the timestamp is this one's
	// rather than the one the file came with.
	kept.Saved = time.Time{}
	if err := brand.SaveTo(path, kept); err != nil {
		return KeepFailed{Reason: "could not keep " + keptName(col, follows) + ": " + err.Error()}
	}
	return ColorKept{ThemeColor: col, Follows: follows, Styles: styles, Mono: mono}
}

func keptName(col stdcolor.NRGBA, follows bool) string {
	if follows {
		return "the system's colour"
	}
	return hexOf(col)
}
