package main

import (
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/theme/theme"
)

const toolbarSearchPrompt = "Search"

// The query and the current match are frame state: the field and the page
// write them, all on the frame.
type finder struct {
	// The field's focus tag. Edit ▸ Find… gives it the keyboard.
	field event.Tag
	// nil when the guide did not load, and the find then marks nothing.
	doc   *markdown.Document
	query string
	// An index into the document's matches: the match that Enter and
	// Shift+Enter step from.
	current int
}

// The chrome variant does not read Enter. readSteps reads Return and Enter
// in the field before the field lays out, because Gio gives a key event to
// the first request in the frame that matches it.
func (f *finder) searchField(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	field := input.SearchField(th, input.SearchFieldProps{
		Placeholder: toolbarSearchPrompt,
		Description: "search the guide",
		Variant:     input.Chrome,
		Region:      input.Toolbar,
		Surface:     pageFill,
		FocusTag:    func(tag event.Tag) { f.field = tag },
		OnChange:    func(_ layout.Context, text string) { f.setQuery(text) },
		Count:       f.count,
	})
	return rx.Map(field, func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			f.readSteps(gtx)
			return w(gtx)
		}
	})
}

func (f *finder) readSteps(gtx layout.Context) {
	if f.field == nil {
		return
	}
	for _, name := range []key.Name{key.NameReturn, key.NameEnter} {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: f.field, Name: name, Optional: key.ModShift})
			if !ok {
				break
			}
			ke, isKey := ev.(key.Event)
			if !isKey || ke.State != key.Press {
				continue
			}
			if ke.Modifiers.Contain(key.ModShift) {
				f.step(-1)
			} else {
				f.step(1)
			}
		}
	}
}

// An empty query takes every mark off.
func (f *finder) setQuery(text string) {
	f.query = text
	f.current = 0
	if f.doc == nil {
		return
	}
	if text == "" {
		f.doc.ClearFind()
		return
	}
	f.doc.Find(text, 0)
	f.doc.ScrollToMatch(0)
}

func (f *finder) step(delta int) {
	if f.doc == nil || f.query == "" {
		return
	}
	n := len(f.doc.Matches())
	if n == 0 {
		return
	}
	f.current = ((f.current+delta)%n + n) % n
	f.doc.Find(f.query, f.current)
	f.doc.ScrollToMatch(f.current)
}

func (f *finder) currentMatch() int { return f.current }

// Empty while the field holds no text. The reference measures the number
// alone, with no "1 of 8".
func (f *finder) count() string {
	if f.query == "" {
		return ""
	}
	if f.doc == nil {
		return "0"
	}
	return strconv.Itoa(len(f.doc.Matches()))
}

func track(bar scrollbar.Style, doc *markdown.Document, current int) scrollbar.Style {
	if places := doc.MatchPlaces(); len(places) > 0 {
		bar.Matches = places
		bar.Current = current
	}
	return bar
}
