package main

import "testing"

func TestTheBarHoldsNoItemOfTheWindow(t *testing.T) {
	if items := MenuItems(); len(items) != 0 {
		t.Errorf("the menu declares %d items, want none: %+v", len(items), items)
	}
}
