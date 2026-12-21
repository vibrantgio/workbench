package main

// The platform set's ControlBackground differs from both its
// WindowBackground and its TextBackground, so a fill that only landed right
// because two platform names happened to match shows up as a failure.

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// Wide enough that the field's trailing end is clear of the placeholder,
// and one row tall.
var promptFieldSize = image.Pt(320, 44)

// The interior is read at the trailing end of the row, clear of the
// placeholder and the rounded corners.
func promptFieldFill(t *testing.T, live tokens.PlatformColors) color.RGBA {
	t.Helper()
	th := theme.Default()
	th.Platform = rx.Of(live)

	widgets := make(chan layout.Widget, 1)
	sub := input.TextField(rx.Of(th), input.TextFieldProps{
		Placeholder: "Send a message",
		Description: "chat prompt",
		Surface:     promptFieldSurface,
		Submit:      true,
	}).Subscribe(rx.GoroutineContext(), func(w layout.Widget, err error, done bool) {
		if err != nil || done || w == nil {
			return
		}
		select {
		case widgets <- w:
		default:
		}
	})
	defer sub.Unsubscribe()

	var field layout.Widget
	select {
	case field = <-widgets:
	case <-time.After(2 * time.Second):
		t.Fatal("the prompt field emitted nothing to lay out — it is waiting on a stream that never carried it a value")
	}
	img := golden.Capture(t, promptFieldSize, func(gtx layout.Context) layout.Dimensions {
		return field(gtx)
	})
	return img.RGBAAt(promptFieldSize.X-14, promptFieldSize.Y/2)
}

// Alpha is ignored: every colour this field is handed is opaque.
func sameRGB(got color.RGBA, want color.NRGBA) bool {
	return got.R == want.R && got.G == want.G && got.B == want.B
}

func TestThePromptFieldStatesTheSurfaceItStandsOn(t *testing.T) {
	live := tokens.PlatformLight
	live.ControlBackground = color.NRGBA{R: 0x11, G: 0x66, B: 0xaa, A: 0xff}

	got := promptFieldFill(t, live)
	if !sameRGB(got, live.ControlBackground) {
		t.Fatalf("the prompt field's interior is %v, want the stated surface (ControlBackground) %v — Surface is not reaching the field", got, live.ControlBackground)
	}
	if sameRGB(got, live.TextBackground) {
		t.Fatalf("the prompt field's interior is the platform's text background %v — it is standing there only because the two names used to coincide, not because Surface states it", live.TextBackground)
	}
	if sameRGB(got, live.WindowBackground) {
		t.Fatalf("the prompt field's interior is the window's own plane %v — Surface is falling back to the default instead of stating ControlBackground", live.WindowBackground)
	}
}
