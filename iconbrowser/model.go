package main

import (
	"strings"

	marks "github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/mvu"
)

type Model struct {
	Query string

	// The page gives the keyboard to the search field on the first frame after the
	// count changes.
	Finds int
}

func Init() (Model, mvu.Command) {
	return Model{}, mvu.DoNothing()
}

// An empty query matches everything. Indices (not copies) keep the per-theme
// prebuilt icons addressable.
func FilterIcons(query string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	matches := make([]int, 0, len(IconTable))
	for i, icon := range IconTable {
		if query == "" || strings.Contains(strings.ToLower(icon.Name), query) {
			matches = append(matches, i)
		}
	}
	return matches
}

// An empty query matches every mark. The names are what a call site writes, so
// they are what the search matches against.
func FilterMarks(query string) []marks.Name {
	query = strings.ToLower(strings.TrimSpace(query))
	all := marks.Names()
	matches := make([]marks.Name, 0, len(all))
	for _, name := range all {
		if query == "" || strings.Contains(strings.ToLower(string(name)), query) {
			matches = append(matches, name)
		}
	}
	return matches
}
