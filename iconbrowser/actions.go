package main

// The search field's OnChange posts it as an mvu.MessageOp on every
// keystroke.
type SetQuery struct {
	Text string
}

// Posted by the Find item of the menu bar and by its chord.
type Find struct{}
