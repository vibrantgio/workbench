package main

import (
	"testing"
	"time"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
)

// feedsShellLayer subscribes several of its streams more than once, and a
// stream that flattens an observable of observables re-subscribes what it
// combines the inner one with on every outer emission, so no fixed
// subscription count could be right.
func TestALateSubscriberReadsTheModelInForce(t *testing.T) {
	messages := make(chan mvu.Message, 1)
	init := func() (Model, mvu.Command) { return initialModel(), mvu.DoNothing() }
	models, runner := mvu.Loop(rx.Recv(messages), init, Update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	// One early subscriber, so the loop is connected and draining.
	early := make(chan Model, 8)
	first := models.Subscribe(rx.GoroutineContext(), func(m Model, err error, done bool) {
		if err == nil && !done {
			select {
			case early <- m:
			default:
			}
		}
	})
	defer first.Unsubscribe()
	await(t, early, func(m Model) bool { return m.selectedFeed == defaultFeedID() }, "the seed")

	messages <- SelectFeed{Feed: "bbc"}
	await(t, early, func(m Model) bool { return m.selectedFeed == "bbc" }, "the model the message left")

	late := make(chan Model, 8)
	second := models.Subscribe(rx.GoroutineContext(), func(m Model, err error, done bool) {
		if err == nil && !done {
			select {
			case late <- m:
			default:
			}
		}
	})
	defer second.Unsubscribe()
	await(t, late, func(m Model) bool { return m.selectedFeed == "bbc" }, "the model in force at a late subscription")
}

func await(t *testing.T, values <-chan Model, cond func(Model) bool, what string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case m := <-values:
			if cond(m) {
				return
			}
		case <-deadline:
			t.Fatalf("the model stream never carried %s", what)
		}
	}
}
