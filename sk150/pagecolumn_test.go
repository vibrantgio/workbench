package main

import (
	"image"
	"testing"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/mvu/desktop"
)

func TestTheListTabsScrollAsThePagesColumn(t *testing.T) {
	// The frame is shorter than either tab's rows.
	size := image.Pt(int(winW), 300)
	for _, tc := range schemes {
		for _, screen := range []string{"presets", "device"} {
			t.Run(tc.name+"-"+screen, func(t *testing.T) {
				m := goldenModel()
				m.Screen = screen
				m.HavePresets, m.HaveD = true, true
				w := windowFrameBars(t, tc.c, m, postMessage, desktop.ScrollBarsAlways)
				golden.Capture(t, size, w)
				img := golden.Capture(t, size, w)
				fill := pageFill(tc.c)
				drawn := func(x, y int) bool { return at(img, x, y) != fill }

				bar := themed{platform: tc.c, scrollBars: desktop.ScrollBarsAlways}.listBar()
				lane, track := int(bar.Width()), int(bar.TrackPadding)
				laneMin := size.X - lane

				// The thumb is the drawn run on the lane's middle column below
				// the tab strip.
				mid := laneMin + lane/2
				top, bot := -1, -1
				for y := size.Y / 4; y < size.Y; y++ {
					if drawn(mid, y) {
						if top < 0 {
							top = y
						}
						bot = y
					}
				}
				if top < 0 {
					t.Fatalf("at Always a resting frame drew no thumb at x %d", mid)
				}
				y := (top + bot) / 2
				right := mid
				for right+1 < size.X && drawn(right+1, y) {
					right++
				}
				if want := size.X - track - 1; right != want {
					t.Errorf("the thumb's last column is x %d; against the window's trailing edge, inside the lane's %d px padding, it is x %d", right, track, want)
				}

				if screen != "presets" {
					return
				}
				pad := int(Padding)
				for y := size.Y - pad; y < size.Y; y++ {
					for x := 0; x < laneMin; x++ {
						if drawn(x, y) {
							return
						}
					}
				}
				t.Errorf("nothing is drawn in y %d–%d left of the lane; the rows reach the window's bottom edge", size.Y-pad, size.Y)
			})
		}
	}
}
