package main

import "github.com/vibrantgio/mvu"

func Update(model Model, message mvu.Message) (Model, mvu.Command) {
	return ReduceModel(model, message), mvu.DoNothing()
}

func ReduceModel(m Model, message any) Model {
	switch msg := message.(type) {
	case SetQuery:
		m.Query = msg.Text
	case Find:
		m.Finds++
	}
	return m
}
