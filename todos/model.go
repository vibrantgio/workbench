package main

type Model struct {
	// "" is the list; "add.todo" and "edit.todo" are the dialog.
	Route string

	// It is the Id of the list's selected todo while HasSelected is true. The
	// edit dialog edits this todo.
	Selected int

	// Its zero value is no selection, so a Model literal selects no row.
	HasSelected bool

	List TodoList
}

type TodoList []Todo

type Todo struct {
	Id        int
	Text      string
	Completed bool
}

// Todos are identified by Id, never by slice index: indexes shift when
// earlier todos are deleted.
func (l TodoList) Find(id int) (Todo, bool) {
	for _, todo := range l {
		if todo.Id == id {
			return todo, true
		}
	}
	return Todo{}, false
}

// The Id is one past the largest in use, so deletions never cause Id reuse
// within a session.
func (l TodoList) NextId() int {
	next := 0
	for _, todo := range l {
		if todo.Id >= next {
			next = todo.Id + 1
		}
	}
	return next
}
