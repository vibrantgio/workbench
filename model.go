package main

type LaunchState int

const (
	Idle     LaunchState = iota
	Starting             // `go run` spawned, still compiling/opening
	Running
	Failed
)

type Status struct {
	State LaunchState
	// False when the process could not be opened. It applies only when State is
	// Failed.
	Ended  bool
	Detail string // the error text as the process gave it, when State is Failed
}

// A nil map reads as all-Idle; reducers copy-on-write.
type Model struct {
	Status map[string]Status
}

func (m Model) StatusOf(name string) Status {
	return m.Status[name]
}

func (m Model) withStatus(name string, s Status) Model {
	next := make(map[string]Status, len(m.Status)+1)
	for k, v := range m.Status {
		next[k] = v
	}
	next[name] = s
	return Model{Status: next}
}
