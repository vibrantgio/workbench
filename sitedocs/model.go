package main

import "github.com/vibrantgio/mvu"

type Model struct {
	// ## entry index → disclosed. Sections fold independently: an outline is a
	// map of the document, not an accordion with a single-open policy.
	outlineOpen map[int]bool
	// The document block index of the selected outline row, -1 when nothing is
	// selected yet.
	selectedHeading int
	// A count rather than a flag: the window compares it on each frame and gives
	// the keyboard to the search field once per change.
	searchRequests int
}

func initialModel() Model {
	return Model{
		outlineOpen:     map[int]bool{0: true},
		selectedHeading: -1,
	}
}

type ToggleOutline struct{ Idx int }

// The scroll itself is the markdown Document's (ScrollToBlock), fired by the
// same click.
type SelectHeading struct{ Block int }

type FocusSearch struct{}

// The copy keeps Update pure.
func copyOpenMap(m map[int]bool) map[int]bool {
	cp := make(map[int]bool, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

func Update(model Model, msg mvu.Message) (Model, mvu.Command) {
	switch m := msg.(type) {
	case ToggleOutline:
		next := copyOpenMap(model.outlineOpen)
		if next[m.Idx] {
			delete(next, m.Idx)
		} else {
			next[m.Idx] = true
		}
		model.outlineOpen = next
	case SelectHeading:
		model.selectedHeading = m.Block
	case FocusSearch:
		model.searchRequests++
	}
	return model, mvu.DoNothing()
}
