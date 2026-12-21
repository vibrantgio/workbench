package main

import "github.com/vibrantgio/mvu"

func Update(model Model, message mvu.Message) (Model, mvu.Command) {
	return model, mvu.DoNothing()
}
