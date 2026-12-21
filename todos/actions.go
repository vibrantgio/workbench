package main

// Ids are assigned by the reducer, never by the view.

type SetRoute struct {
	Route string
}

type AddTodo struct {
	Text string
}

type UpdateTodo struct {
	Id   int
	Text string
}

type ToggleTodo struct {
	Id int
}

type SelectTodo struct {
	Id int
}

type DeleteTodo struct {
	Id int
}

// The update resolves the todo from Model, so a menu item can post this fixed
// message. It does nothing while no todo is selected or while a dialog is
// open.
type DeleteSelected struct{}
