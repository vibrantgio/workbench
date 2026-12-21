package main

import (
	"fmt"
	"image"
	"image/color"
	"sync/atomic"

	"golang.org/x/exp/shiny/materialdesign/icons"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/progress"
	raster "github.com/vibrantgio/ivg/raster/gio"

	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/dialog"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/splitter"
	"github.com/vibrantgio/patterns/tabs"
	"github.com/vibrantgio/textdraw"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
	fx "golang.org/x/image/math/fixed"
)

// In strip order.
var tabScreens = []string{"monitor", "presets", "device"}

// In tabScreens order.
var tabTitles = []string{"Monitor", "Presets", "Device"}

// The platform's colours and type set the emission carried stay beside the
// palette for the patterns that take them as they are.
type themed struct {
	palette    Palette
	typ        Type
	ic         statIcons
	platform   tokens.PlatformColors
	typography tokens.Typography
	density    tokens.Density
	// Read once when the window is composed and passed here, so that no frame
	// asks the platform and no still render depends on the machine it runs on.
	scrollBars desktop.ScrollBarSetting
}

func (t themed) listBar() scrollbar.Style {
	s := scrollbar.FromTokens(t.platform, pageFill(t.platform))
	if t.scrollBars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

type statIcons struct {
	Bolt     layout.Widget // input voltage
	BoltOn   layout.Widget // the amp row's output bolt, lit
	BoltOff  layout.Widget // the amp row's output bolt, disabled
	Flame    layout.Widget // internal temperature
	FlameHot layout.Widget // internal temperature, running hot
	Battery  layout.Widget // accumulated charge
	Flare    layout.Widget // accumulated energy
	Clock    layout.Widget // output-on time
	PowerOn  layout.Widget // the header's toggle symbol while the output is on
	PowerOff layout.Widget // the header's toggle symbol while it is off
}

// The zero colour means the button is at rest and nothing is painted.
func pointerFill(p Palette, click *widget.Clickable) color.NRGBA {
	switch {
	case click.Pressed():
		return p.Press
	case click.Hovered():
		return p.Hover
	}
	return color.NRGBA{}
}

// The drawn size of a dashboard stat's symbol.
const statIconDp = 20

func iconsFrom(p Palette) statIcons {
	mk := func(data []byte, col color.NRGBA, sz unit.Dp) layout.Widget {
		w, err := raster.Widget(data, sz, sz, raster.WithColors(col))
		if err != nil {
			panic(err)
		}
		return w
	}
	return statIcons{
		Bolt:     mk(icons.ImageFlashOn, p.SecondaryLabel, statIconDp),
		BoltOn:   mk(icons.ImageFlashOn, p.Accent, boltDp),
		BoltOff:  mk(icons.ImageFlashOn, p.Dim, boltDp),
		Flame:    mk(icons.SocialWhatsHot, p.SecondaryLabel, statIconDp),
		FlameHot: mk(icons.SocialWhatsHot, p.Danger, statIconDp),
		Battery:  mk(icons.DeviceBatteryChargingFull, p.SecondaryLabel, statIconDp),
		Flare:    mk(icons.ImageFlare, p.SecondaryLabel, statIconDp),
		Clock:    mk(icons.DeviceAccessTime, p.SecondaryLabel, statIconDp),
		PowerOn:  mk(icons.ActionPowerSettingsNew, p.Accent, 28),
		PowerOff: mk(icons.ActionPowerSettingsNew, p.SecondaryLabel, 28),
	}
}

// Every component is constructed once at subscription scope: a TextField
// rebuilt per model emission would drop the user's typing on every poll.
type slotSet struct {
	list  []layout.Widget
	index map[string]int
}

func (slots slotSet) get(key string) layout.Widget {
	if i, ok := slots.index[key]; ok && i < len(slots.list) {
		return slots.list[i]
	}
	return func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
}

type registry struct {
	obs   []rx.Observable[layout.Widget]
	index map[string]int
}

func (r *registry) add(key string, o rx.Observable[layout.Widget]) {
	r.index[key] = len(r.obs)
	r.obs = append(r.obs, o)
}

// patterns/tabs captures Content layout.Widgets at construction (a static
// slice), so the closures cannot receive the model in-band; they read this
// cell. The final combine stores it synchronously before the emitted layer
// can be laid out, so a frame never renders a stale snapshot.
type pageState struct {
	t     themed
	m     Model
	slots slotSet
	hc    hintCells
}

// bars is the platform's "Show scroll bars" setting, read once where the
// window is composed.
func buildLayers(modelObs rx.Observable[Model], post func(gtx layout.Context, msg mvu.Message), bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		return []rx.Observable[layout.Widget]{
			BackdropLayer(th),
			ContentLayer(th, modelObs, post, bars),
		}
	}
}

// It subscribes modelObs three times (the CombineLatest4 below, the tab
// strip's Selected and the override dialog's Open), and each subscription
// reads the model in force when it attaches.
//
// post receives the controls' messages: the frame's message op in the
// window, a recorder in a test that drives the control.
func ContentLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], post func(gtx layout.Context, msg mvu.Message), bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	var stateCell atomic.Value
	loadState := func() (pageState, bool) {
		st, ok := stateCell.Load().(pageState)
		return st, ok
	}

	// The field owns the editor state; the model never echoes it back.
	cells := map[string]*atomic.Value{}
	cell := func(key string) *atomic.Value {
		if c, ok := cells[key]; ok {
			return c
		}
		var c atomic.Value
		c.Store("")
		cells[key] = &c
		return &c
	}
	text := func(key string) string {
		s, _ := cell(key).Load().(string)
		return s
	}

	hc := hintCells{}
	reg := &registry{index: map[string]int{}}
	// The demo button's tooltip and every hint cell's are members of arb, so
	// one shows at a time.
	arb := tooltip.NewArbiter()
	// Return in a field submits it through onSubmit; the component clears the
	// editor afterwards, so the cell is cleared with it. editors are kept by
	// key for clearing a whole form at once; the component hands them out
	// through FocusTag.
	editors := map[string]*widget.Editor{}
	field := func(key, placeholder string, onSubmit func(gtx layout.Context, s string)) {
		c := cell(key)
		reg.add(key+".field", input.TextField(th, input.TextFieldProps{
			Placeholder: placeholder,
			Description: placeholder,
			FocusTag: func(tag event.Tag) {
				if e, ok := tag.(*widget.Editor); ok {
					editors[key] = e
				}
			},
			OnChange: func(_ layout.Context, s string) {
				c.Store(s)
			},
			Submit: true,
			OnSubmit: func(gtx layout.Context, s string) {
				c.Store(s)
				onSubmit(gtx, s)
				c.Store("")
			},
		}))
	}
	// The Set buttons' clickables are also their focus tags.
	setClicks := map[string]*widget.Clickable{}
	setButton := func(key string, mk func(string) any) {
		click := new(widget.Clickable)
		setClicks[key] = click
		reg.add(key+".set", button.Button(th, button.Props{
			Title:     "Set",
			Emphasis:  button.Tonal,
			Clickable: click,
			OnClick: func(gtx layout.Context) {
				mvu.MessageOp{Message: mk(text(key))}.Add(gtx.Ops)
			},
		}))
	}

	reg.add("set.active", button.Button(th, button.Props{
		Title: "Set", Emphasis: button.Tonal, Message: EditActivePreset{},
	}))
	for _, f := range deviceFields {
		f := f
		field(f.spec().Key, f.spec().Unit, func(gtx layout.Context, s string) {
			mvu.MessageOp{Message: ApplyDevice{F: f, Text: s}}.Add(gtx.Ops)
		})
		setButton(f.spec().Key, func(s string) any { return ApplyDevice{F: f, Text: s} })
	}
	// One Save reads every preset editor field, from the button or from Return
	// in any of them, so every typed field lands together.
	savePreset := func(gtx layout.Context, stay bool) {
		st, ok := loadState()
		if !ok {
			return
		}
		texts := map[Field]string{}
		for _, f := range presetFields {
			texts[f] = text("p." + f.spec().Key)
		}
		post(gtx, SavePresetEdit{N: st.m.EditPreset, Texts: texts, Stay: stay})
	}
	for _, f := range presetFields {
		field("p."+f.spec().Key, f.spec().Unit, func(gtx layout.Context, _ string) { savePreset(gtx, true) })
	}
	// The fields empty on the frame after the model counts a save accepted or
	// the editor closed, so a rejected save keeps what was typed.
	clearsSeen := 0
	clearPresetFields := func(m Model) {
		if m.EditClears == clearsSeen {
			return
		}
		clearsSeen = m.EditClears
		for _, f := range presetFields {
			key := "p." + f.spec().Key
			if e, ok := editors[key]; ok {
				e.SetText("")
			}
			cell(key).Store("")
		}
	}
	// The Save button's frame reads and writes savesSeen, and nothing else
	// does. The editor is open whenever the count changes, so the button is
	// laid out on that frame.
	savesSeen := 0
	reg.add("p.save", rx.Map(button.Button(th, button.Props{
		Title: "Save", OnClick: func(gtx layout.Context) { savePreset(gtx, false) },
	}), func(save layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if st, ok := loadState(); ok && st.m.Saves != savesSeen {
				savesSeen = st.m.Saves
				savePreset(gtx, false)
			}
			return save(gtx)
		}
	}))
	for i := 0; i <= 9; i++ {
		reg.add(fmt.Sprintf("edit.%d", i), button.Button(th, button.Props{
			Title: "Edit", Emphasis: button.Ghost, Message: EditPreset{N: i},
		}))
		reg.add(fmt.Sprintf("recall.%d", i), button.Button(th, button.Props{
			Title: "Recall", Emphasis: button.Tonal, Message: RecallPreset{N: i},
		}))
	}

	var powerClick widget.Clickable
	reg.add("power", rx.Of(powerButton(loadState, &powerClick)))
	switchClicks := make([]widget.Clickable, switchCount)
	for s := Switch(0); s < switchCount; s++ {
		s := s
		reg.add(switchSpecs[s].Key, rx.Of(switchWidget(loadState, &switchClicks[s], s)))
	}

	reg.add("clear", button.Button(th, button.Props{
		Title: "Clear", Emphasis: button.Tonal, Message: ClearProtection{},
	}))
	// The demo button's clickable is its focus tag, and the tooltip reads it to
	// be shown while the button holds the focus.
	var demoClick widget.Clickable
	reg.add("demo", rx.SwitchMap(
		button.Button(th, button.Props{
			Title: "Try demo mode", Emphasis: button.Tonal,
			Clickable: &demoClick,
			OnClick:   func(gtx layout.Context) { post(gtx, EnterDemo{}) },
		}),
		func(demo layout.Widget) rx.Observable[layout.Widget] {
			return tooltip.Tooltip(th, tooltip.Props{
				Text:          demoTooltip,
				Trigger:       fixed(160, demo),
				Placement:     tooltip.Bottom,
				Arbiter:       arb,
				TriggerTag:    &demoClick,
				AvailableRoom: attachment.AvailableRoom,
			})
		},
	))

	// Each hint tooltip is anchored to its cell, which holds the keyboard while
	// one of its controls does.
	editorTag := func(key string) event.Tag {
		if e, ok := editors[key]; ok {
			return e
		}
		return nil
	}
	hint := func(key, text string, tags func() []event.Tag) {
		reg.add("hint."+key, tooltip.Tooltip(th, tooltip.Props{
			Text:          text,
			Anchor:        hc.add(key, tags),
			Placement:     tooltip.Bottom,
			Arbiter:       arb,
			AvailableRoom: attachment.AvailableRoom,
		}))
	}
	for _, f := range presetFields {
		key := f.spec().Key
		hint("p."+key, hints[key], func() []event.Tag { return []event.Tag{editorTag("p." + key)} })
	}
	for _, f := range deviceFields {
		key := f.spec().Key
		hint(key, hints[key], func() []event.Tag { return []event.Tag{editorTag(key), setClicks[key]} })
	}
	for s := Switch(0); s < switchCount; s++ {
		key := switchSpecs[s].Key
		if text, ok := hints[key]; ok {
			click := &switchClicks[s]
			hint(key, text, func() []event.Tag { return []event.Tag{click} })
		}
	}

	// Caller-owned clickables put the dialog's footer actions in its Tab cycle.
	// Both stand on the dialog's own fill, which is the window's plane and the
	// button's own default, so neither states a surface.
	var lvpCancelClick, lvpConfirmClick widget.Clickable
	reg.add("lvp.cancel", button.Button(th, button.Props{
		Title: "Cancel", Emphasis: button.Tonal,
		Clickable: &lvpCancelClick, Message: DismissLVP{},
	}))
	reg.add("lvp.confirm", button.Button(th, button.Props{
		Title:     "Set anyway",
		Clickable: &lvpConfirmClick, Message: ConfirmLVP{},
	}))
	widgets := rx.CombineLatest(reg.obs...)
	index := reg.index

	hov := &hoverState{}

	slotW := func(key string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			st, ok := loadState()
			if !ok {
				return layout.Dimensions{}
			}
			return st.slots.get(key)(gtx)
		}
	}

	lvpBody := func(gtx layout.Context) layout.Dimensions {
		st, ok := loadState()
		if !ok {
			return layout.Dimensions{}
		}
		m, t := st.m, st.t
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(textLine(t.typ, t.typ.Body, t.palette.Label,
				fmt.Sprintf("An input cutoff of %.2f V is above the live input (%.2f V).",
					m.LVPPending, m.LVPPendingVIn))),
			vgap(4),
			layout.Rigid(textLine(t.typ, t.typ.Body, t.palette.Danger,
				"Writing it trips LVP protection as soon as the output runs, cutting it off.")),
		)
	}
	lvpDialog := dialog.Dialog(th, dialog.Props{
		Open:  rx.Map(modelObs, func(m Model) bool { return m.LVPConfirmOpen }),
		Title: "Input cutoff above live input",
		Body:  lvpBody,
		Actions: []layout.Widget{
			slotW("lvp.cancel"),
			slotW("lvp.confirm"),
		},
		ActionFocusTags: []event.Tag{&lvpCancelClick, &lvpConfirmClick},
		Decision: &dialog.Decision{
			Destructive: true,
			Confirm: func(gtx layout.Context) {
				mvu.MessageOp{Message: ConfirmLVP{}}.Add(gtx.Ops)
			},
			Cancel: func(gtx layout.Context) {
				mvu.MessageOp{Message: DismissLVP{}}.Add(gtx.Ops)
			},
		},
	})

	presetsList := list.NewState()
	deviceList := list.NewState()

	tabsObs := tabs.Tabs(th, tabs.Props{
		Tabs: []tabs.Tab{
			{Title: tabTitles[0], Content: monitorContent(loadState, hov)},
			{Title: tabTitles[1], Content: listContent(loadState, presetsList, func(m Model) unit.Dp { return 4 + pageFoot(m) }, presetsArriving, func(t themed, m Model, slots slotSet) ([]layout.Widget, []layout.Widget, []unit.Dp) {
				clearPresetFields(m)
				return presetsRows(t, m, slots, hc)
			})},
			{Title: tabTitles[2], Content: deviceContent(loadState, deviceList)},
		},
		Selected: rx.Map(modelObs, func(m Model) int {
			for i, s := range tabScreens {
				if m.Screen == s {
					return i
				}
			}
			return 0
		}),
		OnSelect: func(gtx layout.Context, idx int) {
			if idx < 0 || idx >= len(tabScreens) {
				return
			}
			mvu.MessageOp{Message: SetScreen{Screen: tabScreens[idx]}}.Add(gtx.Ops)
		},
		Fill: pageFill,
	})

	themes := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[themed] {
		return rx.Map(rx.CombineLatest3(t.Platform, t.Typography, t.Density),
			func(n rx.Tuple3[tokens.PlatformColors, tokens.Typography, tokens.Density]) themed {
				p := PaletteFrom(n.First)
				return themed{palette: p, typ: TypeFrom(n.Second), ic: iconsFrom(p),
					platform: n.First, typography: n.Second, density: n.Third, scrollBars: bars}
			})
	})

	overlays := rx.CombineLatest(tabsObs, lvpDialog)
	chords := ChordAreas(post)

	return rx.Map(rx.CombineLatest4(themes, modelObs, widgets, overlays),
		func(n rx.Tuple4[themed, Model, []layout.Widget, []layout.Widget]) layout.Widget {
			slots := slotSet{list: n.Third, index: index}
			stateCell.Store(pageState{t: n.First, m: n.Second, slots: slots, hc: hc})
			page := Page(n.First, n.Second, slots, n.Fourth[0])
			// The cap moves the available room by the inset it pushes.
			content := desktop.CapTop(topInset, page)
			dialog := n.Fourth[1]
			return func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				// The window's content area is the available room every
				// tooltip below is placed in; each layer between here and
				// a tooltip moves it by the offset it places its child at.
				gtx = shell.WithAvailableRoom(gtx, image.Rectangle{Max: size})
				gtx = typeset.WithFill(gtx, pageFill(n.First.platform))
				for _, c := range chords {
					c(gtx)
				}
				content(gtx)
				// The dialog and its scrim lie over the whole window, strip included: a
				// scrim with a hole isolates nothing.
				dialog(gtx)
				return layout.Dimensions{Size: size}
			}
		})
}

// A test replaces it to lay the window out under a strip, because the strip
// measures 0 with no native window.
var topInset = desktop.TopInset

func postMessage(gtx layout.Context, msg mvu.Message) {
	mvu.MessageOp{Message: msg}.Add(gtx.Ops)
}

func pageFill(c tokens.PlatformColors) color.NRGBA { return PaletteFrom(c).Backdrop }

// The flex lays the header and the gap out before the tab strip and places
// the strip under them, so the strip's offset is their depth, known by the
// time the strip is laid out; the strip is given the available room moved
// by that offset and by the inset's.
func Page(t themed, m Model, slots slotSet, tabsW layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var headH int
		gapH := gtx.Dp(12)
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := layout.Inset{Top: Padding, Left: Padding, Right: Padding}.Layout(gtx, headerRow(t, m, slots))
				headH = dims.Size.Y
				return dims
			}),
			vgap(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx = attachment.AvailableRoomAt(gtx, image.Pt(0, headH+gapH))
				return layout.Inset{Left: Padding, Right: Padding}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return tabsW(attachment.AvailableRoomAt(gtx, image.Pt(gtx.Dp(Padding), 0)))
				})
			}),
		}
		if m.Notice != "" {
			rows = append(rows, vgap(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: Padding, Right: Padding, Bottom: Padding}.Layout(gtx,
						textLine(t.typ, t.typ.Small, t.palette.SecondaryLabel, m.Notice))
				}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

// The whole Padding when the content runs to the window's bottom edge, none
// when a notice line is drawn below the content with the Padding under it.
func pageFoot(m Model) unit.Dp {
	if m.Notice != "" {
		return 0
	}
	return Padding
}

// w puts the page's Padding inside the column itself.
func pageColumn(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		pad := gtx.Dp(Padding)
		off := image.Pt(-pad, 0)
		defer op.Offset(off).Push(gtx.Ops).Pop()
		gtx = attachment.AvailableRoomAt(gtx, off)
		gtx.Constraints = layout.Exact(image.Pt(size.X+2*pad, size.Y))
		w(gtx)
		return layout.Dimensions{Size: size}
	}
}

func monitorContent(load func() (pageState, bool), hov *hoverState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st, ok := load()
		if !ok {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		return layout.Inset{Bottom: pageFoot(st.m)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return monitorPane(st, hov)(gtx)
		})
	}
}

func monitorPane(st pageState, hov *hoverState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		t, m, slots := st.t, st.m, st.slots
		if !m.HaveR {
			return shell.EmptyState(gtx, t.typ.Shaper, t.platform, t.typography,
				pageFill(t.platform), monitorEmptyState(m, slots))
		}
		return layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				vgap(10),
				layout.Rigid(monitorBlock(t, m, slots)),
				vgap(16),
				layout.Flexed(1, chartPanes(t, m, hov)),
			)
		})
	}
}

// build returns a head and the rows. The head is drawn above the list at
// the column's full width and does not scroll; only the rows scroll. foot
// gives the padding below the last row.
//
// When build returns heights, heights[i] is the height row i is laid out
// at, and the list reads the content's length from them before it lays a
// row out. A build that returns nil heights leaves the list to record the
// rows' heights as it lays them out.
//
// While the tab's content is arriving, arriving returns the application's
// own sentence for it, and "" once it has arrived.
func listContent(load func() (pageState, bool), state *list.State, foot func(Model) unit.Dp, arriving func(Model) string, build func(themed, Model, slotSet) (head, rows []layout.Widget, heights []unit.Dp)) layout.Widget {
	return pageColumn(func(gtx layout.Context) layout.Dimensions {
		st, ok := load()
		if !ok {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		if line := arriving(st.m); line != "" {
			frame := gtx.Constraints.Max
			egtx := gtx
			egtx.Constraints = layout.Exact(shell.EmptyStateFrame(gtx, frame, st.t.listBar()))
			progress.Region(egtx, progress.Props{Platform: st.t.platform, Fill: pageFill(st.t.platform),
				Text: line, Shaper: st.t.typ.Shaper, Typography: st.t.typography})
			return layout.Dimensions{Size: frame}
		}
		head, body, bodyHeights := build(st.t, st.m, st.slots)
		side := layout.Inset{Left: Padding + 4, Right: Padding + 4}
		const topH unit.Dp = 4 + 10
		top := vspace(topH)
		footH := foot(st.m)
		var (
			rows    []layout.Widget
			heights []unit.Dp
		)
		if len(head) == 0 {
			rows = append(rows, top)
			heights = append(heights, topH)
		}
		rows = append(append(rows, body...), vspace(footH))
		heights = append(append(heights, bodyHeights...), footH)
		if bodyHeights == nil {
			state.SetHeightOfRow(nil)
		} else {
			state.SetHeightOfRow(func(m unit.Metric, i int) int { return m.Dp(heights[i]) })
		}
		bar := st.t.listBar()
		// The list places its rows only after measuring them, and places
		// the rows' tooltip surfaces in the available room moved by each
		// row's offset; each row moves it on by the inset it places its
		// content at.
		scroll := func(gtx layout.Context) layout.Dimensions {
			return list.LayoutScrollbar(gtx, state, bar, list.AnchorFor(bar), rows,
				func(gtx layout.Context, row layout.Widget) layout.Dimensions {
					gtx = attachment.AvailableRoomAt(gtx, image.Pt(gtx.Dp(side.Left), gtx.Dp(side.Top)))
					return side.Layout(gtx, row)
				})
		}
		if len(head) == 0 {
			return scroll(gtx)
		}
		// The flex lays the head out before the list and places the list
		// under it, so the list's offset is the head's depth, known by the
		// time the list is laid out.
		var headH int
		measured := func(w layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				dims := w(gtx)
				headH += dims.Size.Y
				return dims
			}
		}
		children := []layout.FlexChild{layout.Rigid(measured(top))}
		for _, h := range head {
			children = append(children, layout.Rigid(measured(func(gtx layout.Context) layout.Dimensions {
				return side.Layout(gtx, h)
			})))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return scroll(attachment.AvailableRoomAt(gtx, image.Pt(0, headH)))
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func powerButton(load func() (pageState, bool), click *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st, ok := load()
		if !ok {
			return layout.Dimensions{}
		}
		if click.Clicked(gtx) {
			mvu.MessageOp{Message: ToggleOutput{}}.Add(gtx.Ops)
		}
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Dp(28)
			pad := gtx.Dp(6)
			total := sz + 2*pad
			box := image.Rectangle{Max: image.Pt(total, total)}
			// A toolbar button is where the platform answers the pointer
			// with an overlay, and this is one.
			if over := pointerFill(st.t.palette, click); over != (color.NRGBA{}) {
				paint.FillShape(gtx.Ops, over, clip.UniformRRect(box, total/2).Op(gtx.Ops))
			}
			// The content is replayed inside the Clickable's own clip area, so a bare
			// Add binds the cursor to exactly that area. A second nested input area
			// here would occlude the clickable underneath it.
			pointershape.Over(gtx.Ops, box, pointer.CursorPointer)
			tr := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
			icon := st.t.ic.PowerOff
			if st.m.R.On {
				icon = st.t.ic.PowerOn
			}
			igtx := gtx
			igtx.Constraints = layout.Exact(image.Pt(sz, sz))
			icon(igtx)
			tr.Pop()
			return layout.Dimensions{Size: box.Max}
		})
	}
}

func switchWidget(load func() (pageState, bool), click *widget.Clickable, s Switch) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st, ok := load()
		if !ok {
			return layout.Dimensions{}
		}
		on := s.state(st.m)
		if click.Clicked(gtx) {
			mvu.MessageOp{Message: SetSwitch{S: s, On: !on}}.Add(gtx.Ops)
		}
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			p := st.t.palette
			w, h := gtx.Dp(40), gtx.Dp(22)
			pad := gtx.Dp(4)
			box := image.Rectangle{Max: image.Pt(w+2*pad, h+2*pad)}
			if over := pointerFill(p, click); over != (color.NRGBA{}) {
				paint.FillShape(gtx.Ops, over, clip.UniformRRect(box, box.Max.Y/2).Op(gtx.Ops))
			}
			pointershape.Over(gtx.Ops, box, pointer.CursorPointer)
			track := image.Rect(pad, pad, pad+w, pad+h)
			trackCol, knobCol := p.Seam, p.SecondaryLabel
			knobX := track.Min.X + gtx.Dp(3)
			if on {
				trackCol, knobCol = p.Accent, p.FilledText
				knobX = track.Max.X - gtx.Dp(3) - (h - 2*gtx.Dp(3))
			}
			paint.FillShape(gtx.Ops, trackCol, clip.UniformRRect(track, h/2).Op(gtx.Ops))
			kd := h - 2*gtx.Dp(3)
			knob := image.Rect(knobX, track.Min.Y+gtx.Dp(3), knobX+kd, track.Min.Y+gtx.Dp(3)+kd)
			paint.FillShape(gtx.Ops, knobCol, clip.UniformRRect(knob, kd/2).Op(gtx.Ops))
			return layout.Dimensions{Size: box.Max}
		})
	}
}

// While a protection is tripped, the trip badge is centred on the WINDOW,
// not the space between the side blocks, and the way out stands under it:
// the recovery hint for LVP, which heals itself and takes no Clear, or the
// Clear button for the trips that latch.
func headerRow(t themed, m Model, slots slotSet) layout.Widget {
	statusCol := t.palette.SecondaryLabel
	if !m.Online {
		statusCol = t.palette.Danger
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(textLine(t.typ, t.typ.Title, t.palette.Label, "XY-SK150")),
					layout.Rigid(textLine(t.typ, t.typ.Small, statusCol, m.Status)),
				)
			}),
			layout.Flexed(1, spacer),
		}
		if m.HaveR {
			children = append(children,
				layout.Rigid(outputCluster(t, m.R)),
				hgap(10),
				layout.Rigid(slots.get("power")),
			)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return layout.Stack{}.Layout(gtx,
				layout.Stacked(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				}),
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, tripBadge(t, m.R))
				}),
			)
		}
		if !m.HaveR || m.R.Protect == 0 {
			return row(gtx)
		}
		hint := textLine(t.typ, t.typ.Small, t.palette.SecondaryLabel,
			fmt.Sprintf("lower the input cutoff below the %.2f V input to recover", m.R.VIn))
		if m.R.Protect != protectLVP {
			hint = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(textLine(t.typ, t.typ.Small, t.palette.SecondaryLabel,
						"the trip holds the output off until cleared")),
					hgap(12),
					layout.Rigid(fixed(90, slots.get("clear"))),
				)
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(row),
			vgap(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, hint)
			}),
		)
	}
}

func monitorEmptyState(m Model, slots slotSet) shell.EmptyStateProps {
	if !m.Online && !m.Demo {
		// No description: the header's status line already shows the
		// connection status.
		return shell.EmptyStateProps{
			Line:    "No SK150 Connected",
			Actions: []layout.Widget{slots.get("demo")},
		}
	}
	return shell.EmptyStateProps{Line: "Waiting for the first reading…"}
}

func monitorBlock(t themed, m Model, slots slotSet) layout.Widget {
	p, typ := t.palette, t.typ
	r := m.R

	tempIcon, tempCol := t.ic.Flame, p.Label
	if r.TempIn >= 60 {
		tempIcon, tempCol = t.ic.FlameHot, p.Danger
	}
	charge := fmt.Sprintf("%d mAh", r.MilliAh)
	if r.MilliAh >= 1000 {
		charge = fmt.Sprintf("%.2f Ah", float64(r.MilliAh)/1000)
	}
	energy := fmt.Sprintf("%d mWh", r.MilliWh)
	if r.MilliWh >= 1000 {
		energy = fmt.Sprintf("%.1f Wh", float64(r.MilliWh)/1000)
	}
	statLine := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(statItem(typ, t.ic.Bolt, fmt.Sprintf("IN %.2f V", r.VIn), p.Label, 0)),
			hgap(12),
			layout.Rigid(statItem(typ, tempIcon, fmt.Sprintf("%.1f °C", r.TempIn), tempCol, 4)),
			hgap(12),
			layout.Rigid(statItem(typ, t.ic.Battery, charge, p.Label, 4)),
			hgap(12),
			layout.Rigid(statItem(typ, t.ic.Flare, energy, p.Label, 4)),
			hgap(12),
			layout.Rigid(statItem(typ, t.ic.Clock,
				fmt.Sprintf("%02d:%02d:%02d", r.Hours, r.Mins, r.Secs), p.Label, 4)),
		)
	}
	active := activeGroup(m)

	return func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		sgtx := gtx
		sgtx.Constraints.Min.X = 0
		statDims := statLine(sgtx)
		statCall := macro.Stop()
		statW := func(gtx layout.Context) layout.Dimensions {
			statCall.Add(gtx.Ops)
			return statDims
		}
		col := min(statDims.Size.X, gtx.Constraints.Max.X)

		readW := min(readoutWidth(gtx, t, r), col-2*gtx.Dp(readoutPaneInset))
		centered := func(w layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = readW
					gtx.Constraints.Max.X = readW
					return w(gtx)
				})
			}
		}
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(presetBadge(t, active)),
					layout.Flexed(1, spacer),
					layout.Rigid(fixed(72, slots.get("set.active"))),
				)
			}),
			vgap(8),
			layout.Rigid(readoutPane(t, 2,
				centered(voltRow(t, r)),
				centered(ampRow(t, r)),
				centered(wattRow(t, r)),
				// A box's own rim does the fencing, so this one gap takes the place of a
				// hairline and the two margins around it. The pane keeps its height and
				// nothing below it moves.
				vspace(47),
				setLimitBoxes(t, setLimitLines(m)),
				vspace(12))),
			vgap(14),
			layout.Rigid(statW),
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = col
			gtx.Constraints.Max.X = col
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
}

func presetsArriving(m Model) string {
	if m.HavePresets {
		return ""
	}
	return "Reading the memory slots…"
}

func deviceArriving(m Model) string {
	if m.HaveD {
		return ""
	}
	return "Reading the device settings…"
}

func presetsRows(t themed, m Model, slots slotSet, hc hintCells) (head, rows []layout.Widget, heights []unit.Dp) {
	p, typ := t.palette, t.typ
	if !m.HavePresets {
		return nil, nil, nil
	}
	if n := m.EditPreset; isGroup(n) {
		pr := m.Presets[n]
		rows := []layout.Widget{
			presetBadge(t, n),
			vspace(6),
			textLine(typ, typ.Small, p.SecondaryLabel, "Blank keeps the stored value. Return writes whole group, leaving the tab cancels, Save writes and returns."),
			vspace(10),
		}
		// Two columns filled row by row: Tab follows layout order, so it walks the
		// fields in reading order.
		cell := func(f Field) layout.Widget {
			key := f.spec().Key
			return hc.wrap("p."+key, slots,
				compactField(t, f, pr.Value(f), slots.get("p."+key+".field")))
		}
		pon := switchSpecs[SwPresetPowerOn]
		blank := vspace(0)
		cells := []layout.Widget{
			cell(FVSet), cell(FISet),
			cell(FLVP), blank,
			cell(FOVP), cell(FOCP),
			cell(FOPP), cell(FOTP),
			cell(FOHPH), cell(FOHPM),
			cell(FOAH), cell(FOWH),
			hc.wrap(pon.Key, slots,
				compactSwitch(t, textLine(typ, typ.Body, p.Label, pon.Short), pr.PowerOn, slots.get(pon.Key))), blank,
		}
		left, right := []layout.Widget{}, []layout.Widget{}
		for i, c := range cells {
			if i%2 == 0 {
				left = append(left, c)
			} else {
				right = append(right, c)
			}
		}
		rows = append(rows, gridRows(presetColWidth, left, right)...)
		rows = append(rows,
			vspace(10),
			fixed(2*presetColWidth+compactGap, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, spacer),
					layout.Rigid(fixed(90, slots.get("p.save"))),
				)
			}),
			vspace(10),
		)
		return nil, rows, nil
	}
	head = []layout.Widget{
		textLine(typ, typ.Section, p.Label, "Memory slots"),
		vspace(4),
		textLine(typ, typ.Small, p.SecondaryLabel,
			"Recall makes a slot the active profile and switches the output off until you turn it on."),
		vspace(8),
		textLine(typ, typ.Table, p.SecondaryLabel, presetTableHeader),
		vspace(3),
	}
	// Each row and each gap is laid out at its own height, so the heights the
	// list reads are the heights drawn.
	add := func(h unit.Dp, w layout.Widget) {
		rows = append(rows, exactHeight(h, w))
		heights = append(heights, h)
	}
	slotH := unit.Dp(t.density.ContentListRowHeight)
	for n := 0; n <= 9; n++ {
		txt := presetTableRow(n, m.Presets[n])
		col := p.Label
		if n == activeGroup(m) {
			col = p.Accent
		}
		edit, recall := slots.get(fmt.Sprintf("edit.%d", n)), slots.get(fmt.Sprintf("recall.%d", n))
		add(slotH, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(textLine(typ, typ.Table, col, txt)),
				layout.Flexed(1, spacer),
				layout.Rigid(fixed(58, edit)),
				hgap(4),
				layout.Rigid(fixed(76, recall)),
			)
		})
		add(2, nil)
	}
	return head, rows, heights
}

const presetTableHeader = "M    V      A   LVP   OVP   OCP   OPP  °C  h:mm    Ah     Wh  PWR"

func presetTableRow(n int, p Preset) string {
	pwr := "off"
	if p.PowerOn {
		pwr = "on"
	}
	return fmt.Sprintf("M%d %5.2f %5.3f %5.2f %5.2f %5.3f %5.1f %3.0f %02d:%02d %6.2f %6.1f  %s",
		n, p.VSet, p.ISet, p.LVP, p.OVP, p.OCP, p.OPP, p.OTP, p.OHPH, p.OHPM,
		p.Value(FOAH), p.Value(FOWH), pwr)
}

func deviceRows(t themed, m Model, slots slotSet, hc hintCells) []layout.Widget {
	p, typ := t.palette, t.typ
	if !m.HaveD {
		return nil
	}
	sw := func(s Switch, on bool) layout.Widget {
		spec := switchSpecs[s]
		return hc.wrap(spec.Key, slots,
			compactSwitch(t, textLine(typ, typ.Body, p.Label, spec.Short), on, slots.get(spec.Key)))
	}
	fr := func(f Field) layout.Widget {
		spec := f.spec()
		return hc.wrap(spec.Key, slots,
			compactCell(t, textLine(typ, typ.Body, p.Label, spec.Short),
				fmt.Sprintf(spec.Format, m.D.Value(f)), slots.get(spec.Key+".field"), slots.get(spec.Key+".set")))
	}
	d := m.D
	left := []layout.Widget{sw(SwMPPT, d.MPPTOn), fr(FMPPTPct), fr(FBatCutoff), sw(SwCP, d.CPOn), fr(FCPWatts)}
	right := []layout.Widget{sw(SwBeeper, d.Beeper), sw(SwFahrenheit, d.Fahrenheit), sw(SwLock, d.KeyLock), fr(FBacklight), fr(FSleep)}
	rows := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(fixed(deviceColWidth, textLine(typ, typ.Section, p.Label, "Input and charging"))),
				hgap(compactGap),
				layout.Rigid(fixed(deviceColWidth, textLine(typ, typ.Section, p.Label, "Pane"))),
			)
		},
		vspace(8),
	}
	rows = append(rows, gridRows(deviceColWidth, left, right)...)
	return append(rows, vspace(8))
}

// Keyed by the control's slot key.
var hints = map[string]string{
	"vset":    "Voltage setpoint — the output voltage held in CV mode",
	"iset":    "Current limit — the output current held in CC mode",
	"lvp":     "Low-voltage protection — output off when the input falls below this",
	"ovp":     "Over-voltage protection — output off if the output exceeds this",
	"ocp":     "Over-current protection — output off if the output current exceeds this",
	"opp":     "Over-power protection — output off if the output power exceeds this",
	"otp":     "Over-temperature protection — output off above this internal temperature",
	"ohph":    "Output time limit, hours — with the minutes, output off after this long on; 0:00 = no limit. Clear resets the clock",
	"ohpm":    "Output time limit, minutes — with the hours, output off after this long on; 0:00 = no limit. Clear resets the clock",
	"oah":     "Charge limit — output off once this many Ah have been delivered; 0 = off",
	"owh":     "Energy limit — output off once this many Wh have been delivered; 0 = off",
	"sw.pini": "Power-on state — whether the output comes on by itself at power-up while this preset is active",
	"sw.ini":  "Power-on state — whether the output comes on by itself at power-up",
	"sw.mppt": "MPPT — solar tracking: holds the input at a share of the solar array's open-circuit voltage",
	"mppt":    "MPPT set point — the share of open-circuit voltage to hold the input at",
	"batcut":  "Battery-full cutoff — output off once charge current drops below this; 0 = off",
	"sw.cp":   "Constant power — caps the output power, folding the current back instead of tripping",
	"cpw":     "Constant power set point — the wattage the output is held to",
	"sw.beep": "Beeper — key clicks and the alarm on a protection trip",
	"sw.fahr": "Show temperatures in °F instead of °C",
	"sw.lock": "Key lock — the pane buttons ignore presses",
	"bled":    "Backlight level, 0–5",
	"sleep":   "Screen sleep — blank the display after this many minutes; 0 = never",
}

func linkStatus() string {
	return fmt.Sprintf("Link: %d baud, Modbus address %d", baudRate, slaveAddr)
}

func deviceFooter(t themed, m Model) layout.Widget {
	return statusFooter(t.typ, t.palette.SecondaryLabel, linkStatus())
}

func statusFooter(typ Type, col color.NRGBA, txt string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		gtx.Constraints.Min.X = 0
		sz := textdraw.MeasureText(gtx, typ.Shaper, typ.Status, txt)
		sz.X = min(sz.X, w)
		x := (w - sz.X) / 2
		top := gtx.Dp(StatusFooterBaseline) - firstAscent(gtx, typ.Shaper, typ.Status, txt)
		rect := image.Rect(x, top, x+sz.X, top+sz.Y)
		fillText(gtx, typ.Shaper, typ.Status, rect, 0, 0, col, txt)
		return layout.Dimensions{Size: image.Pt(w, gtx.Dp(StatusFooterHeight))}
	}
}

// In pixels, rounded up as textdraw.FillText places the first baseline
// under a rectangle's top.
func firstAscent(gtx layout.Context, shaper *text.Shaper, style textdraw.TextStyle, txt string) int {
	shaper.LayoutString(text.Parameters{
		Font:      style.Font,
		PxPerEm:   fx.I(gtx.Metric.Sp(style.Size)),
		MaxLines:  style.MaxLines,
		Truncator: style.Truncator,
		MaxWidth:  gtx.Constraints.Max.X,
		Locale:    gtx.Locale,
	}, txt)
	asc := 0
	for g, ok := shaper.NextGlyph(); ok; g, ok = shaper.NextGlyph() {
		if asc == 0 {
			asc = g.Ascent.Ceil()
		}
	}
	return asc
}

func deviceContent(load func() (pageState, bool), state *list.State) layout.Widget {
	// The footer is below the list and is the page's foot: its own height
	// gives the room under its text, so the page's bottom Padding is not
	// added under it. The list keeps the tab's 4 dp below its last row.
	grid := listContent(load, state, func(Model) unit.Dp { return 4 }, deviceArriving, func(t themed, m Model, slots slotSet) ([]layout.Widget, []layout.Widget, []unit.Dp) {
		st, _ := load()
		return nil, deviceRows(t, m, slots, st.hc), nil
	})
	return func(gtx layout.Context) layout.Dimensions {
		st, ok := load()
		if !ok {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		above := grid
		if st.m.HaveD {
			above = seamAtFoot(st.t.platform, grid)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, above),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !st.m.HaveD {
					return vspace(4 + pageFoot(st.m))(gtx)
				}
				return deviceFooter(st.t, st.m)(gtx)
			}),
		)
	}
}

func seamAtFoot(c tokens.PlatformColors, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		pad := gtx.Dp(Padding)
		line := min(splitter.SeamWidth(gtx), size.Y)
		foot := size.Y - line
		cl := clip.Rect(image.Rect(-pad, 0, size.X+pad, foot)).Push(gtx.Ops)
		w(gtx)
		cl.Pop()
		paint.FillShape(gtx.Ops, c.StatusFooterSeam, clip.Rect(image.Rect(-pad, foot, size.X+pad, size.Y)).Op())
		return layout.Dimensions{Size: size}
	}
}

// left and right are of equal length.
func gridRows(colW unit.Dp, left, right []layout.Widget) []layout.Widget {
	rows := []layout.Widget{}
	for i := range left {
		l, r := left[i], right[i]
		rows = append(rows,
			func(gtx layout.Context) layout.Dimensions {
				// The flex centres each cell in the row's height, known
				// only once both are measured, so it places the cells'
				// tooltip surfaces once it has placed the cells.
				return attachment.PlacingFlex(gtx, layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle},
					attachment.PlacedRigid(fixed(colW, l)),
					attachment.PlacedRigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(compactGap), 0)}
					}),
					attachment.PlacedRigid(fixed(colW, r)),
				)
			},
			vspace(4))
	}
	return rows
}

// The value column is fixed, so the grid's right edge is the values' right
// edge and the Save button can align to it.
const (
	compactLabelWidth unit.Dp = 64
	compactValueWidth unit.Dp = 80
	compactGap        unit.Dp = 16
	presetColWidth            = compactLabelWidth + 120 + 10 + compactValueWidth
	deviceColWidth            = compactLabelWidth + 104 + 6 + 56 + 10 + compactValueWidth
)

func compactField(t themed, f Field, current float64, field layout.Widget) layout.Widget {
	spec := f.spec()
	return compactCell(t, textLine(t.typ, t.typ.Body, t.palette.Label, spec.Short), fmt.Sprintf(spec.Format, current), field, nil)
}

func compactCell(t themed, label layout.Widget, current string, field, apply layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(fixed(compactLabelWidth, label)),
		}
		if apply == nil {
			children = append(children, layout.Rigid(fixed(120, field)))
		} else {
			children = append(children,
				layout.Rigid(fixed(104, field)),
				hgap(6),
				layout.Rigid(fixed(56, apply)))
		}
		children = append(children, hgap(10),
			layout.Rigid(fixed(compactValueWidth, textLine(t.typ, t.typ.Body, t.palette.SecondaryLabel, current))))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func compactSwitch(t themed, label layout.Widget, on bool, sw layout.Widget) layout.Widget {
	state := "off"
	if on {
		state = "on"
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(fixed(compactLabelWidth, label)),
			layout.Rigid(sw),
			hgap(10),
			layout.Rigid(textLine(t.typ, t.typ.Body, t.palette.SecondaryLabel, state)),
		)
	}
}

func fieldRow(t themed, label, current string, field, apply layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(fixed(LabelWidth, textLine(t.typ, t.typ.Body, t.palette.Label, label))),
			layout.Rigid(fixed(FieldWidth, field)),
		}
		if apply != nil {
			children = append(children, hgap(8), layout.Rigid(fixed(72, apply)))
		}
		children = append(children, hgap(12),
			layout.Rigid(textLine(t.typ, t.typ.Body, t.palette.SecondaryLabel, current)))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func switchRow(t themed, label string, on bool, sw layout.Widget) layout.Widget {
	state := "off"
	if on {
		state = "on"
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(fixed(LabelWidth, textLine(t.typ, t.typ.Body, t.palette.Label, label))),
			layout.Rigid(sw),
			hgap(10),
			layout.Rigid(textLine(t.typ, t.typ.Body, t.palette.SecondaryLabel, state)),
		)
	}
}

func statItem(typ Type, icon layout.Widget, value string, valCol color.NRGBA, gap unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(icon),
			hgap(gap),
			layout.Rigid(textLine(typ, typ.Small, valCol, value)),
		)
	}
}

func textLine(typ Type, style textdraw.TextStyle, col color.NRGBA, txt string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		sz := textdraw.MeasureText(gtx, typ.Shaper, style, txt)
		sz.X = min(sz.X, gtx.Constraints.Max.X)
		rect := image.Rectangle{Max: sz}
		fillText(gtx, typ.Shaper, style, rect, 0, 0.5, col, txt)
		return layout.Dimensions{Size: rect.Max}
	}
}

const demoTooltip = "Shows demo readings until you quit"

func fixed(dp unit.Dp, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := min(gtx.Dp(dp), gtx.Constraints.Max.X)
		gtx.Constraints.Max.X = width
		gtx.Constraints.Min.X = width
		dims := w(gtx)
		dims.Size.X = width
		return dims
	}
}

func spacer(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
}

// A nil w is a gap h tall.
func exactHeight(h unit.Dp, w layout.Widget) layout.Widget {
	if w == nil {
		return vspace(h)
	}
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(h)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = px, px
		dims := w(gtx)
		dims.Size.Y = px
		return dims
	}
}

func vspace(dp unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(dp))}
	}
}

func vgap(dp unit.Dp) layout.FlexChild {
	return layout.Rigid(vspace(dp))
}

func hgap(dp unit.Dp) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(dp), 0)}
	})
}
