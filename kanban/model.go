package main

import (
	"strings"

	"github.com/vibrantgio/mvu"
)

type Model struct {
	Name  string
	Board Board
	// It is the content as the app last read it or last gave it to the
	// write.
	Text string
	// A write carries the Seq of its content, so an older content never
	// replaces a newer one on disk.
	Seq int
	// It names a card only while HasSelected is true.
	Selected    Selection
	HasSelected bool
	// It names a column only while IsAdding is true.
	Adding    int
	IsAdding  bool
	AddTyping Typing
	// A new count gives a new card with an empty title.
	Opened int
	// It names a card only while IsEditing is true.
	Editing   Selection
	IsEditing bool
	// A new count gives a new field that holds the card's title.
	Edits      int
	EditTyping Typing
	// Undo holds the last change last, and each of its steps holds the board
	// before its change. Redo holds the last undone change last, and each of
	// its steps holds the board after its change.
	Undo, Redo []Step
	// A new count moves the keyboard to the column that holds the selected
	// card when another column holds the keyboard.
	Follows int
}

// The field takes Cmd-Z while it holds typing for Undo, and Shift-Cmd-Z
// while it holds typing for Redo. While RedoEnded is true, the field drops
// Shift-Cmd-Z. The field gives each other press to the board.
type Typing struct{ Undo, Redo, RedoEnded bool }

// A field posts it when the user types in it after the last Undo, because
// typing is a new change. A field that loses the keyboard drops its typing,
// so a field that gets the keyboard again holds no typing and posts no
// EndRedo.
type EndRedo struct{}

type Step struct {
	Board Board
	Name  string
}

const (
	stepAdd      = "Add Card"
	stepDelete   = "Delete Card"
	stepComplete = "Mark as Completed"
	stepReopen   = "Mark as Not Completed"
	stepEdit     = "Edit Title"
	stepMove     = "Move Card"
)

type Undo struct{}

type Redo struct{}

// Card is the card's index among the column's cards.
type Selection struct {
	Column, Card int
}

type SelectCard struct{ Selection }

type DeleteCard struct{ Selection }

type OpenAdd struct{ Column int }

type CloseAdd struct{}

type NewCardField struct {
	Opened int
	Typing Typing
}

type EditField struct {
	Edit   int
	Typing Typing
}

// A line break in Title becomes a space, because a card's title is one line
// of the file.
type AddCard struct{ Title string }

type ToggleCard struct{ Selection }

type EditCard struct{ Selection }

// It ends edit number Edit. An empty title keeps the card's title. A line
// break in Title becomes a space.
type KeepEdit struct {
	Edit  int
	Title string
}

type CancelEdit struct{ Edit int }

// To.Card is the card's index after the move.
type MoveCard struct{ From, To Selection }

type MoveUp struct{}

type MoveDown struct{}

type MoveToColumn struct{ Column int }

// It reports false when msg moves no card now. The update and the Card menu
// both read it, so an item is enabled exactly when its message moves the
// card. The menu lags the model, so the update reads the selection when it
// runs.
func moveTarget(m Model, msg mvu.Message) (Selection, bool) {
	if !m.HasSelected || !m.Board.has(m.Selected) {
		return Selection{}, false
	}
	s := m.Selected
	switch msg := msg.(type) {
	case MoveUp:
		if s.Card > 0 {
			return Selection{Column: s.Column, Card: s.Card - 1}, true
		}
	case MoveDown:
		if s.Card < len(m.Board.Columns[s.Column].Cards())-1 {
			return Selection{Column: s.Column, Card: s.Card + 1}, true
		}
	case MoveToColumn:
		if msg.Column >= 0 && msg.Column < len(m.Board.Columns) && msg.Column != s.Column {
			return Selection{Column: msg.Column, Card: len(m.Board.Columns[msg.Column].Cards())}, true
		}
	}
	return Selection{}, false
}

func (b Board) has(s Selection) bool {
	return s.Column >= 0 && s.Column < len(b.Columns) &&
		s.Card >= 0 && s.Card < len(b.Columns[s.Column].Cards())
}

// The result shares no slice that it changes with b, so a model that holds b
// keeps its board as it was.
func withoutCard(b Board, s Selection) Board {
	next := b
	next.Columns = append([]Column(nil), b.Columns...)
	old := b.Columns[s.Column].Entries
	entries := make([]Entry, 0, len(old))
	n := 0
	for _, e := range old {
		if e.Card != nil {
			n++
			if n-1 == s.Card {
				continue
			}
		}
		entries = append(entries, e)
	}
	next.Columns[s.Column].Entries = entries
	return next
}

// Shift-Return and a paste can put a line break in a title that a field
// gives.
var oneLine = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

func newModel(name, data string) Model {
	return Model{Name: name, Board: Parse(data), Text: data}
}

func newUpdate(f *boardFile) func(Model, mvu.Message) (Model, mvu.Command) {
	return func(m Model, message mvu.Message) (Model, mvu.Command) {
		switch msg := message.(type) {
		case FileChanged:
			if msg.Data == m.Text {
				return m, mvu.DoNothing()
			}
			// The stacks hold boards of the older file, so a change on
			// disk clears them.
			m.Board, m.Text = Parse(msg.Data), msg.Data
			m.Undo, m.Redo = nil, nil
			return corrected(m), mvu.DoNothing()
		case Undo:
			if len(m.Undo) == 0 {
				return m, mvu.DoNothing()
			}
			step := m.Undo[len(m.Undo)-1]
			m.Undo = m.Undo[: len(m.Undo)-1 : len(m.Undo)-1]
			m.Redo = pushed(m.Redo, Step{Board: m.Board, Name: step.Name})
			return restore(f, m, step.Board)
		case Redo:
			if len(m.Redo) == 0 {
				return m, mvu.DoNothing()
			}
			step := m.Redo[len(m.Redo)-1]
			m.Redo = m.Redo[: len(m.Redo)-1 : len(m.Redo)-1]
			m.Undo = pushed(m.Undo, Step{Board: m.Board, Name: step.Name})
			return restore(f, m, step.Board)
		case EndRedo:
			m.Redo = nil
			return m, mvu.DoNothing()
		case EditCard:
			if !m.Board.has(msg.Selection) {
				return m, mvu.DoNothing()
			}
			m.Selected, m.HasSelected = msg.Selection, true
			m.Editing, m.IsEditing, m.Edits = msg.Selection, true, m.Edits+1
			m.EditTyping = Typing{}
			return m, mvu.DoNothing()
		case KeepEdit:
			if !m.IsEditing || msg.Edit != m.Edits {
				return m, mvu.DoNothing()
			}
			s := m.Editing
			m.Editing, m.IsEditing = Selection{}, false
			title := strings.TrimSpace(oneLine.Replace(msg.Title))
			if title == "" || !m.Board.has(s) {
				return m, mvu.DoNothing()
			}
			return change(f, m, retitled(m.Board, s, title), stepEdit)
		case CancelEdit:
			if m.IsEditing && msg.Edit == m.Edits {
				m.Editing, m.IsEditing = Selection{}, false
			}
			return m, mvu.DoNothing()
		case OpenAdd:
			if msg.Column < 0 || msg.Column >= len(m.Board.Columns) {
				return m, mvu.DoNothing()
			}
			m.Adding, m.IsAdding, m.Opened = msg.Column, true, m.Opened+1
			m.AddTyping = Typing{}
			return m, mvu.DoNothing()
		case CloseAdd:
			m.Adding, m.IsAdding, m.AddTyping = 0, false, Typing{}
			return m, mvu.DoNothing()
		case NewCardField:
			if m.IsAdding && msg.Opened == m.Opened {
				m.AddTyping = msg.Typing
			}
			return m, mvu.DoNothing()
		case EditField:
			if m.IsEditing && msg.Edit == m.Edits {
				m.EditTyping = msg.Typing
			}
			return m, mvu.DoNothing()
		case AddCard:
			title := strings.TrimSpace(oneLine.Replace(msg.Title))
			if !m.IsAdding || title == "" {
				return m, mvu.DoNothing()
			}
			m.Opened, m.AddTyping = m.Opened+1, Typing{}
			return change(f, m, withCard(m.Board, m.Adding, title), stepAdd)
		case ToggleCard:
			if !m.Board.has(msg.Selection) {
				return m, mvu.DoNothing()
			}
			name := stepComplete
			if m.Board.Columns[msg.Selection.Column].Cards()[msg.Selection.Card].Done() {
				name = stepReopen
			}
			return change(f, m, toggled(m.Board, msg.Selection), name)
		case SelectCard:
			if !m.Board.has(msg.Selection) {
				return m, mvu.DoNothing()
			}
			m.Selected, m.HasSelected = msg.Selection, true
			return m, mvu.DoNothing()
		case MoveCard:
			return move(f, m, msg)
		case MoveUp, MoveDown, MoveToColumn:
			to, ok := moveTarget(m, msg)
			if !ok {
				return m, mvu.DoNothing()
			}
			m.Follows++
			return move(f, m, MoveCard{From: m.Selected, To: to})
		case DeleteCard:
			if !m.Board.has(msg.Selection) {
				return m, mvu.DoNothing()
			}
			m.Selected, m.HasSelected = Selection{}, false
			return change(f, m, withoutCard(m.Board, msg.Selection), stepDelete)
		}
		return m, mvu.DoNothing()
	}
}

// Each move goes through move, so each is one "Move Card" step.
func move(f *boardFile, m Model, msg MoveCard) (Model, mvu.Command) {
	if !m.Board.has(msg.From) || msg.To.Column < 0 || msg.To.Column >= len(m.Board.Columns) {
		return m, mvu.DoNothing()
	}
	room := len(m.Board.Columns[msg.To.Column].Cards())
	if msg.To.Column == msg.From.Column {
		room--
	}
	if msg.To.Card < 0 || msg.To.Card > room || msg.To == msg.From {
		return m, mvu.DoNothing()
	}
	board := moved(m.Board, msg.From, msg.To)
	if m.IsEditing {
		m.Editing, m.IsEditing = followed(m.Board, board, m.Editing)
	}
	m.Selected, m.HasSelected = msg.To, true
	return change(f, m, board, stepMove)
}

// Each message that changes the board goes through change.
func change(f *boardFile, m Model, board Board, name string) (Model, mvu.Command) {
	text := Format(board)
	if text == m.Text {
		m.Board = board
		return m, mvu.DoNothing()
	}
	m.Undo = pushed(m.Undo, Step{Board: m.Board, Name: name})
	m.Redo = nil
	m.Board, m.Text, m.Seq = board, text, m.Seq+1
	return m, save(f, m.Seq, text)
}

// When the step changes the edited card's title, a new edit begins, so the
// field holds the card's title. The field holds no typing then, because a
// field with typing takes Cmd-Z itself.
func restore(f *boardFile, m Model, board Board) (Model, mvu.Command) {
	if m.HasSelected {
		m.Selected, m.HasSelected = followed(m.Board, board, m.Selected)
	}
	if m.IsEditing {
		was := titleAt(m.Board, m.Editing)
		m.Editing, m.IsEditing = followed(m.Board, board, m.Editing)
		if m.IsEditing && titleAt(board, m.Editing) != was {
			m.Edits, m.EditTyping = m.Edits+1, Typing{}
		}
	}
	m.Board, m.Text, m.Seq = board, Format(board), m.Seq+1
	m.Follows++
	return corrected(m), save(f, m.Seq, m.Text)
}

// from and to differ by one step: one card added, deleted or changed in one
// column, or one card moved to another place in any column. A step copies
// the card that it changes and a card that gains a line end, and each other
// card keeps its pointer, so the same pointer is the same card, in whichever
// column to holds it. A card that to holds under a pointer that from does
// not hold, with the same marker, title and notes, is the same card: a move
// copies a card that gains a line end at its new place. That match skips a
// candidate that another card of from matches, when to does not hold the
// other card's pointer: the candidate is then that other card's copy.
func followed(from, to Board, s Selection) (Selection, bool) {
	if !from.has(s) {
		return Selection{}, false
	}
	card := cardsOf(from.Columns[s.Column])[s.Card]
	held := make(map[*Card]bool)
	for _, c := range from.Columns {
		for _, p := range cardsOf(c) {
			held[p] = true
		}
	}
	for col, c := range to.Columns {
		for i, p := range cardsOf(c) {
			if p == card {
				return Selection{Column: col, Card: i}, true
			}
		}
	}
	kept := make(map[*Card]bool)
	for _, c := range to.Columns {
		for _, p := range cardsOf(c) {
			kept[p] = true
		}
	}
	twin := func(p *Card) bool {
		for _, c := range from.Columns {
			for _, q := range cardsOf(c) {
				if q != card && !kept[q] && sameCard(q, p) {
					return true
				}
			}
		}
		return false
	}
	for col, c := range to.Columns {
		for i, p := range cardsOf(c) {
			if !held[p] && sameCard(p, card) && !twin(p) {
				return Selection{Column: col, Card: i}, true
			}
		}
	}
	if s.Column >= len(to.Columns) {
		return Selection{}, false
	}
	was, now := cardsOf(from.Columns[s.Column]), cardsOf(to.Columns[s.Column])
	before := 0
	for before < len(was) && before < len(now) && sameCard(was[before], now[before]) {
		before++
	}
	after := 0
	for after < len(was)-before && after < len(now)-before &&
		sameCard(was[len(was)-1-after], now[len(now)-1-after]) {
		after++
	}
	switch {
	case s.Card < before, s.Card >= len(was)-after:
		if s.Card >= before {
			s.Card += len(now) - len(was)
		}
		return s, true
	case len(was) == len(now):
		return s, true
	}
	return Selection{}, false
}

func cardsOf(c Column) []*Card {
	var cards []*Card
	for _, e := range c.Entries {
		if e.Card != nil {
			cards = append(cards, e.Card)
		}
	}
	return cards
}

// A card's last line gains a line end when a line comes after it, so no line
// end counts.
func sameCard(a, b *Card) bool {
	if a == b {
		return true
	}
	if a.Marker != b.Marker || a.Title != b.Title || len(a.Notes) != len(b.Notes) {
		return false
	}
	for i := range a.Notes {
		x, _ := cutEnd(a.Notes[i])
		y, _ := cutEnd(b.Notes[i])
		if x != y {
			return false
		}
	}
	return true
}

// The result shares no array with stack, because an earlier model holds
// stack, and its steps stay as they were.
func pushed(stack []Step, step Step) []Step {
	next := make([]Step, len(stack), len(stack)+1)
	copy(next, stack)
	return append(next, step)
}

func titleAt(b Board, s Selection) string {
	return b.Columns[s.Column].Cards()[s.Card].Title
}

// A change on disk, an undo and a redo can each take that card or column
// away.
func corrected(m Model) Model {
	if m.HasSelected && !m.Board.has(m.Selected) {
		m.Selected, m.HasSelected = Selection{}, false
	}
	if m.IsAdding && m.Adding >= len(m.Board.Columns) {
		m.Adding, m.IsAdding, m.AddTyping = 0, false, Typing{}
	}
	if m.IsEditing && !m.Board.has(m.Editing) {
		m.Editing, m.IsEditing = Selection{}, false
	}
	return m
}
