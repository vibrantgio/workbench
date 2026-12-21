package main

import "github.com/vibrantgio/mvu"

// The page has no fields: scroll position lives in the view subscription.
type Model struct{}

func Init() (Model, mvu.Command) {
	return Model{}, mvu.DoNothing()
}
