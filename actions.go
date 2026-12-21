package main

type Launch struct {
	Name string
}

type Started struct {
	Name string
}

// Err is "" for a clean exit. Ended is true when the process ran, and false
// when the process could not be opened.
type Exited struct {
	Name  string
	Ended bool
	Err   string
}
