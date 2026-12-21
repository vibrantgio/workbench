package main

import (
	"github.com/vibrantgio/mvu/desktop"
)

// The constants follow the declaration order: the Edit menu's items, then
// the Card menu's.
const (
	undoItem = iota
	redoItem
	moveItem
	moveToColumnItem
)

// The items are as a board with no change and no selected card shows them.
func menuBar() []desktop.MenuItem {
	return append(editMenu(), cardMenu(Model{})...)
}

// An enabled item takes its key before the window sees it. A disabled item
// gives its key to the window. There, a field that holds the keyboard reads
// the key first.
func editMenu() []desktop.MenuItem {
	return []desktop.MenuItem{
		undoItem: {Menu: "Edit", Title: "Undo", Key: "z", Disabled: true, Msg: Undo{}},
		redoItem: {Menu: "Edit", Title: "Redo", Key: "Z", Disabled: true, Msg: Redo{}},
	}
}

type menuItem struct {
	Title    string
	Disabled bool
}

// The Undo item is also disabled when the field that holds the keyboard
// holds typing for Undo: that field takes Cmd-Z and changes its own text.
// The Redo item is also disabled when the user typed in that field after
// the last Undo: the field then drops Shift-Cmd-Z.
//
// The board's last undone change comes first for Redo, also when the field
// holds typing for Redo. Typing empties the redo stack, so each step on it
// comes from an Undo after the field's Undo.
func editMenuState(m Model) []menuItem {
	var field Typing
	if m.IsAdding {
		field = m.AddTyping
	}
	if m.IsEditing {
		field.Undo = field.Undo || m.EditTyping.Undo
		field.RedoEnded = field.RedoEnded || m.EditTyping.RedoEnded
	}
	item := func(verb string, stack []Step, held bool) menuItem {
		if held || len(stack) == 0 {
			return menuItem{Title: verb, Disabled: true}
		}
		return menuItem{Title: verb + " " + stack[len(stack)-1].Name}
	}
	return []menuItem{
		undoItem: item("Undo", m.Undo, field.Undo),
		redoItem: item("Redo", m.Redo, field.RedoEnded),
	}
}

// The items are as the Notes and Reminders menu files hold them. [menuBar]
// puts the result after [editMenu], so its first item is moveItem.
//
// A column whose heading has no text has no item: a menu item needs a title,
// and the board invents no text. The other items keep their columns' indices
// in their messages.
func cardMenu(m Model) []desktop.MenuItem {
	_, upOK := moveTarget(m, MoveUp{})
	_, downOK := moveTarget(m, MoveDown{})
	var columns []desktop.MenuItem
	for i, c := range m.Board.Columns {
		if c.Title == "" {
			continue
		}
		_, ok := moveTarget(m, MoveToColumn{Column: i})
		columns = append(columns, desktop.MenuItem{Title: c.Title, Disabled: !ok, Msg: MoveToColumn{Column: i}})
	}
	return []desktop.MenuItem{
		{Menu: "Card", Title: "Move Item", Submenu: true, Disabled: !m.HasSelected, Items: []desktop.MenuItem{
			{Title: "Up", Key: desktop.UpArrow, Control: true, Disabled: !upOK, Msg: MoveUp{}},
			{Title: "Down", Key: desktop.DownArrow, Control: true, Disabled: !downOK, Msg: MoveDown{}},
		}},
		{Menu: "Card", Title: "Move to Column", Submenu: true, Disabled: !m.HasSelected, Items: columns},
	}
}

func showMenus(bar *desktop.MenuBar, m Model) {
	for i, it := range editMenuState(m) {
		bar.Set(i, it.Title, it.Disabled)
	}
	for j, it := range cardMenu(m) {
		bar.Set(moveItem+j, it.Title, it.Disabled)
		bar.SetItems(moveItem+j, it.Items...)
	}
}
