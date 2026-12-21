package main

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/tokens"
)

// A name is a chip beside its alternative, not a row of a list.
const FaceRowH unit.Dp = 26

// It is a fixed width rather than a share of the row because the two names are
// a pair of alternatives and not a table: the longer name sets the size and
// the shorter one takes it, so neither reads as the more important of the two.
const FaceChipW unit.Dp = 150

const FaceLabel = "Code face"

var codeFaces = []string{tokens.CodeFaceRoboto, tokens.CodeFaceJetBrains}

type faceChooser struct {
	clicks [2]gesture.Click
}

func newFaceChooser() *faceChooser { return &faceChooser{} }

func FaceChoices(p Palette, ty Type, m Model, faces *faceChooser) layout.Widget {
	if faces == nil {
		faces = newFaceChooser()
	}
	chosen := m.AppliedMono()
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		w, gap := gtx.Dp(FaceChipW), gtx.Dp(CellGap)
		for i, face := range codeFaces {
			x := i * (w + gap)
			if x+w > size.X {
				break
			}
			at(gtx, image.Pt(x, 0), func(gtx layout.Context) {
				gtx.Constraints = layout.Exact(image.Pt(w, size.Y))
				FaceRow(gtx, p, ty, face, face == chosen, &faces.clicks[i])
			})
		}
		return layout.Dimensions{Size: size}
	}
}

func faceLook(p Palette) rowLook {
	return rowLook{fill: p.Selection, text: p.AccentForeground, corner: InnerR, hover: true}
}

func FaceRow(gtx layout.Context, p Palette, ty Type, name string, chosen bool, click *gesture.Click) layout.Dimensions {
	dims := ChoiceRow(gtx, p, ty, faceLook(p), name, "", FaceRowH, 0, chosen, click)
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			mvu.MessageOp{Message: SelectMono{Name: name}}.Add(gtx.Ops)
		}
	}
	return dims
}
