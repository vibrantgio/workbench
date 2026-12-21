package main

import (
	"image"
	"strconv"
	"strings"
	"sync/atomic"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/picker"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/popover"
	"github.com/vibrantgio/theme/theme"
)

// An empty provider and model is the Default entry, which clears the
// override.
type menuEntry struct {
	title    string
	provider string
	model    string
}

// A chrome-variant menu is a floating surface placed against the window,
// and patterns/popover places it, so the trigger and the menu meet here and
// not inside the component. The popover gets the whole toolbar row as its
// room, because that room is what the open menu may use and the popover
// keeps its surface inside it.
func ModelMenu(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], popArb *popover.Arbiter, bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	// The anchor's click handler reads the open state here: the anchor's mark
	// does not flip, so the open state is not part of what the anchor is a
	// function of and must not rebuild it.
	var menuOpen atomic.Bool

	openObs := rx.Map(modelObs, func(m Model) bool {
		menuOpen.Store(m.ModelMenu)
		return m.ModelMenu
	}).Pipe(rx.DistinctUntilChanged(func(a, b bool) bool { return a == b }))

	// The anchor's clickable is held outside the switch below, so that hover,
	// press and focus survive a rebuild.
	var anchorClick widget.Clickable

	// The anchor and content are static popover props, so the live streams
	// reach them through cells.
	var anchorCell, contentCell atomic.Value
	slot := func(cell *atomic.Value) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if w, ok := cell.Load().(layout.Widget); ok && w != nil {
				return w(gtx)
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}

	// Each half is a stream of its own: components/picker takes its props once
	// per subscription, so a control whose value is data needs a new
	// subscription when that data changes. Each key is deduplicated first:
	// Model emits on every streamed token, and a component is not built for a
	// subscription per token.
	anchorObs := rx.Map(rx.SwitchMap(
		rx.Map(modelObs, anchorKeyOf).
			Pipe(rx.DistinctUntilChanged(func(a, b anchorKey) bool { return a == b })),
		func(k anchorKey) rx.Observable[layout.Widget] {
			return picker.Toolbar(th, picker.ToolbarProps{
				Title:       k.title,
				Description: "Model for this chat",
				// The anchor reports the shape it drew and nothing wider: the popover aims
				// its tail at that rect, and a widened report would point the tail at the
				// middle of a box with nothing drawn in it. The popover's alignment below
				// reaches the edge.
				Clickable: &anchorClick,
				OnClick: func(gtx layout.Context) {
					if menuOpen.Load() {
						mvu.MessageOp{Message: CloseModelMenu{}}.Add(gtx.Ops)
					} else {
						mvu.MessageOp{Message: OpenModelMenu{}}.Add(gtx.Ops)
					}
				},
			})
		}), func(w layout.Widget) int {
		anchorCell.Store(w)
		return 0
	})

	contentObs := rx.Map(rx.SwitchMap(
		rx.Map(modelObs, menuKeyOf).Pipe(rx.DistinctUntilChanged(func(a, b menuKey) bool { return a.id == b.id })),
		func(k menuKey) rx.Observable[layout.Widget] {
			entries := k.entries
			return rx.Map(picker.Menu(th, picker.MenuProps{
				Options:  titlesOf(entries),
				Selected: k.selected,
				// The popover makes room for whatever it is handed, so an uncapped
				// catalogue is taller than the window it floats in.
				MaxHeight: MenuMaxHeight,
				Scrollbar: scrollBarsSpent(bars),
				OnSelect: func(gtx layout.Context, i int) {
					e := entries[i]
					mvu.MessageOp{Message: SetChatModel{Provider: e.provider, Model: e.model}}.Add(gtx.Ops)
				},
			}), func(w layout.Widget) layout.Widget { return menuSurface(w, MenuWidth) })
		}), func(w layout.Widget) int {
		contentCell.Store(w)
		return 0
	})

	popObs := popover.Popover(th, popover.Props{
		Open:          openObs,
		Anchor:        anchorBox(slot(&anchorCell), ToolbarWidth),
		Content:       slot(&contentCell),
		Placement:     popover.Bottom,
		Align:         popover.AlignTrailing,
		Arbiter:       popArb,
		AvailableRoom: attachment.AvailableRoom,
		OnDismiss: func(gtx layout.Context) {
			mvu.MessageOp{Message: CloseModelMenu{}}.Add(gtx.Ops)
		},
	})

	// The anchor and content streams join the popover stream so that their
	// updates repaint it.
	return rx.Map(rx.CombineLatest3(popObs, anchorObs, contentObs), func(next rx.Tuple3[layout.Widget, int, int]) layout.Widget {
		return next.First
	})
}

// The popover offers the anchor the whole room it has, and the name of a
// model is not entitled to the width of the toolbar.
func anchorBox(anchor layout.Widget, width unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
		return anchor(gtx)
	}
}

// The popover measures its content at half the room it was handed, and half
// a toolbar is neither the width of this app's floating surfaces nor tall
// enough for a catalogue.
func menuSurface(menu layout.Widget, width unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(width), 1<<20)}
		return menu(gtx)
	}
}

// The open state is not in the key: the mark is the component's and does
// not move, so opening the menu does not rebuild the control. The fill the
// anchor stands on is not in the key either: the platform gives its toolbar
// control a fill of its own, so a scheme change reaches the trigger through
// the theme it is already subscribed to.
type anchorKey struct {
	title string
}

// The anchor shows the same name whether the model comes from the chat's
// own override or from the global default. The menu tells the two apart:
// its Default row is selected exactly when no override is set.
func anchorKeyOf(m Model) anchorKey {
	title := "No model configured"
	if provider, id, ok := m.EffectiveModel(); ok {
		title = provider.Name + " · " + id
	}
	return anchorKey{title: title}
}

// A rebuild of a menu whose rows and selection are unchanged would be a
// rebuild for an identical frame, so the deduplication compares the
// identity.
type menuKey struct {
	id       string
	entries  []menuEntry
	selected int
}

// Each model row carries its provider's name, because the surface is a flat
// option list and which provider a model belongs to is part of what the row
// has to say.
func menuKeyOf(m Model) menuKey {
	defaultTitle := "Default"
	if p, ok := m.ProviderNamed(m.DefaultProvider); ok {
		defaultTitle = "Default (" + p.Name + " · " + m.DefaultModel + ")"
	}
	entries := []menuEntry{{title: defaultTitle}}
	selected := 0
	if m.CurrentChat.Provider != "" {
		selected = -1
	}
	for _, p := range m.Providers {
		for _, id := range p.Models {
			if m.CurrentChat.Provider == p.Name && m.CurrentChat.Model == id {
				selected = len(entries)
			}
			entries = append(entries, menuEntry{
				title:    p.Name + " · " + id,
				provider: p.Name,
				model:    id,
			})
		}
	}
	return menuKey{id: identityOf(entries, selected), entries: entries, selected: selected}
}

func titlesOf(entries []menuEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.title
	}
	return out
}

// The identity lets a stream of Models be deduplicated down to the
// emissions that change what the menu offers.
func identityOf(entries []menuEntry, selected int) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.title)
		b.WriteByte(0)
	}
	b.WriteString(strconv.Itoa(selected))
	return b.String()
}
