package main

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

type hintCell struct {
	// The hover area is registered over the cell's controls in pass-through mode,
	// so the controls still get their own events.
	hov gesture.Hover
	// The tags are read each frame: a field's editor is known only once the field
	// is laid out.
	tags func() []event.Tag
	// The anchor is the empty rectangle unless the cell is hovered or holds the
	// keyboard. It is in the cell's own coordinates.
	anchor image.Rectangle
}

// The hint cells are made at subscription scope with the tooltips that read
// them.
type hintCells map[string]*hintCell

func (hc hintCells) add(key string, tags func() []event.Tag) func(layout.Context) image.Rectangle {
	c := &hintCell{tags: tags}
	hc[key] = c
	return func(layout.Context) image.Rectangle { return c.anchor }
}

func (hc hintCells) wrap(key string, slots slotSet, w layout.Widget) layout.Widget {
	c, ok := hc[key]
	if !ok {
		return w
	}
	return func(gtx layout.Context) layout.Dimensions {
		hovered := c.hov.Update(gtx.Source)
		focused := false
		for _, tag := range c.tags() {
			if tag != nil && gtx.Focused(tag) {
				focused = true
				break
			}
		}
		dims := w(gtx)
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		c.hov.Add(gtx.Ops)
		pass.Pop()
		area.Pop()

		c.anchor = image.Rectangle{}
		if hovered || focused {
			c.anchor = image.Rectangle{Max: dims.Size}
		}
		tgtx := gtx
		tgtx.Constraints = layout.Exact(dims.Size)
		slots.get("hint." + key)(tgtx)
		return dims
	}
}
