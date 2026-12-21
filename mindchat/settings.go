package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"golang.org/x/exp/shiny/materialdesign/icons"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"sync/atomic"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/badge"
	"github.com/vibrantgio/components/button"
	marks "github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/picker"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/scrollbar"
	raster "github.com/vibrantgio/ivg/raster/gio"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/settings"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/textdraw"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// settingsThemed is one value of the Settings window's theme with the icons
// built in its colours, because a rasterisation built with a colour cannot
// take another.
type settingsThemed struct {
	palette Palette
	// The segmented control takes the platform's colour names, not this
	// application's palette.
	colors tokens.PlatformColors
	bar    scrollbar.Style
	typ    tokens.Typography
	shaper *text.Shaper
	// The bordered pair colours its marks from the fill of each segment, so
	// the marks are painters and not rasterisations.
	add     marks.Painter
	remove  marks.Painter
	refresh layout.Widget
	boxOn   layout.Widget
	boxOff  layout.Widget

	// badgeStyle sizes the badge's box while no verdict is in it, so the
	// key row does not move when a check completes.
	badgeStyle tokens.TextStyle
	verdictOK  layout.Widget
	verdictBad layout.Widget
}

// The fields' streams compare a settingsTarget on its epochs only: a
// keystroke changes the provider that seeds the fields, and a rebuild would
// reseed the field under the cursor.
type settingsTarget struct {
	epoch, nameEpoch int
	name, url, key   string
	hasProvider      bool
}

// settingsFields holds the three text fields of one epoch.
type settingsFields struct {
	name, url, key layout.Widget
}

// SettingsGroups returns the application's groups of the Settings window, in
// their order. models must give its latest model to each new subscriber,
// because each window that the Settings item opens subscribes again.
func SettingsGroups(models rx.Observable[Model], bars desktop.ScrollBarSetting) []settings.Group {
	return []settings.Group{
		{Title: "Providers", Content: func(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
			return providersContent(th, models, bars)
		}},
		{Title: "Default Model", Content: func(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
			return defaultModelContent(th, models, bars)
		}},
	}
}

// settingsThemedOf builds the icons and the badges from th, which is the
// Settings window's theme: its shaper is the window's own.
func settingsThemedOf(th rx.Observable[theme.Theme], bars desktop.ScrollBarSetting) rx.Observable[settingsThemed] {
	return rx.SwitchMap(th, func(t theme.Theme) rx.Observable[settingsThemed] {
		return rx.Map(rx.CombineLatest2(t.Platform, t.Typography), func(ct rx.Tuple2[tokens.PlatformColors, tokens.Typography]) settingsThemed {
			c, typ := ct.First, ct.Second
			p := PaletteFrom(c)
			mk := func(data []byte, col color.NRGBA) layout.Widget {
				w, err := raster.Widget(data, SettingsIconBtn, SettingsIconBtn, raster.WithColors(col))
				if err != nil {
					panic(err)
				}
				return w
			}
			style := badge.Style(typ, tokens.Comfortable)
			verdict := func(g badge.Symbol, status badge.Status) layout.Widget {
				return badge.Render(typ.Shaper(), "", g, status, c, tokens.Spacing,
					tokens.Radius, style, badge.RenderState{Disc: true})
			}
			return settingsThemed{
				palette:    p,
				colors:     c,
				bar:        scrollBarStyle(scrollbar.FromTokens(c, c.WindowBackground), bars),
				typ:        typ,
				shaper:     typ.Shaper(),
				add:        marks.Mark(marks.Plus),
				remove:     marks.Mark(marks.Minus),
				refresh:    mk(icons.NavigationRefresh, p.FloatingHeading),
				boxOn:      mk(icons.ToggleCheckBox, p.Accent),
				boxOff:     mk(icons.ToggleCheckBoxOutlineBlank, p.FloatingHeading),
				badgeStyle: style,
				verdictOK:  verdict(keyCheckSymbol, badge.Success),
				verdictBad: verdict(keyCrossSymbol, badge.Error),
			}
		})
	})
}

// providersState is the interaction state of one Providers group. Each
// window makes its own, and only that window's goroutine uses it.
type providersState struct {
	provClicks                     map[int]*widget.Clickable
	tplClicks                      []*widget.Clickable
	add, remove, refresh, webClick widget.Clickable
	rows                           *list.State
	name                           *nameFocusWatch
}

// providersContent is the Providers group: the list of providers above the
// fields of the selected provider.
func providersContent(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	targetObs := rx.Map(modelObs, func(m Model) settingsTarget {
		t := settingsTarget{epoch: m.Settings.Epoch, nameEpoch: m.Settings.NameEpoch}
		if p, ok := m.SelectedProvider(); ok {
			t.name, t.url, t.key, t.hasProvider = p.Name, p.BaseURL, p.APIKey, true
		}
		return t
	})

	var nameTag atomic.Value
	field := func(seed, placeholder, description string, mask rune, f ProviderField, focusTag func(event.Tag)) rx.Observable[layout.Widget] {
		return input.TextField(th, input.TextFieldProps{
			Placeholder: placeholder,
			Description: description,
			Seed:        seed,
			Mask:        mask,
			FocusTag:    focusTag,
			OnChange: func(gtx layout.Context, text string) {
				mvu.MessageOp{Message: EditProvider{Field: f, Text: text}}.Add(gtx.Ops)
			},
		})
	}
	nameObs := rx.SwitchMap(targetObs.Pipe(rx.DistinctUntilChanged(func(a, b settingsTarget) bool {
		return a.epoch == b.epoch && a.nameEpoch == b.nameEpoch
	})), func(t settingsTarget) rx.Observable[layout.Widget] {
		return field(t.name, "Name", "provider name", 0, FieldName, func(tag event.Tag) { nameTag.Store(tag) })
	})
	urlKeyObs := rx.SwitchMap(targetObs.Pipe(rx.DistinctUntilChanged(func(a, b settingsTarget) bool {
		return a.epoch == b.epoch
	})), func(t settingsTarget) rx.Observable[rx.Tuple2[layout.Widget, layout.Widget]] {
		return rx.CombineLatest2(
			field(t.url, "https://api.openai.com/v1", "provider base URL", 0, FieldBaseURL, nil),
			field(t.key, "API key", "provider API key", '•', FieldAPIKey, nil),
		)
	})
	fieldsObs := rx.Map(rx.CombineLatest2(nameObs, urlKeyObs), func(next rx.Tuple2[layout.Widget, rx.Tuple2[layout.Widget, layout.Widget]]) settingsFields {
		return settingsFields{name: next.First, url: next.Second.First, key: next.Second.Second}
	})

	st := &providersState{
		provClicks: map[int]*widget.Clickable{},
		tplClicks:  make([]*widget.Clickable, len(ProviderTemplates)),
		rows:       list.NewState(),
		name:       &nameFocusWatch{tag: &nameTag},
	}
	for i := range st.tplClicks {
		st.tplClicks[i] = new(widget.Clickable)
	}
	return rx.Map(rx.CombineLatest3(settingsThemedOf(th, bars), modelObs, fieldsObs), func(next rx.Tuple3[settingsThemed, Model, settingsFields]) layout.Widget {
		t, m, f := next.First, next.Second, next.Third
		return func(gtx layout.Context) layout.Dimensions {
			return providersGroup(gtx, t, m, f, st)
		}
	})
}

// providersGroup lays out the list of providers and the form under it. It is
// SettingsProvidersHeight tall in every state, so the Settings window keeps
// one height while the user types.
func providersGroup(gtx layout.Context, t settingsThemed, m Model, f settingsFields, st *providersState) layout.Dimensions {
	s := m.Settings
	selected, hasProvider := m.SelectedProvider()
	for i := range m.Providers {
		if _, ok := st.provClicks[i]; !ok {
			st.provClicks[i] = new(widget.Clickable)
		}
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsProvidersHeight))
	gtx.Constraints = layout.Exact(size)
	cols := formColumns(gtx, t)
	rowGap := layout.Rigid(layout.Spacer{Height: SettingsRowGap}.Layout)
	fieldSlot := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			cg := gtx
			cg.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsFieldHeight)))
			w(cg)
			return layout.Dimensions{Size: cg.Constraints.Max}
		}
	}

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(size.X, gtx.Dp(SettingsWellHeight)))
			return providerColumn(gtx, t, m, st.provClicks, &st.add, &st.remove, st.rows)
		}),
		layout.Rigid(layout.Spacer{Height: SettingsWellGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !hasProvider {
				// The list says that it is empty, so the form's room stays
				// blank and the window keeps its height.
				return layout.Dimensions{Size: image.Pt(size.X, gtx.Dp(SettingsFormHeight))}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(formRow(t, cols, "", SettingsSegmentsHeight, func(gtx layout.Context) layout.Dimensions {
					return providerSegments(gtx, t, selected, st.tplClicks)
				})),
				rowGap,
				layout.Rigid(formRow(t, cols, "Name:", SettingsFieldHeight, func(gtx layout.Context) layout.Dimensions {
					return nameRow(gtx, t, s.NameHeld, fieldSlot(f.name), st.name)
				})),
				layout.Rigid(formRow(t, cols, "", SettingsCaptionRow, func(gtx layout.Context) layout.Dimensions {
					if s.NameHeld != NameTaken {
						return layout.Dimensions{Size: gtx.Constraints.Max}
					}
					return captionLine(gtx, t, NameTakenText, t.palette.Error)
				})),
				rowGap,
				layout.Rigid(formRow(t, cols, "Base URL:", SettingsFieldHeight, fieldSlot(f.url))),
				rowGap,
				layout.Rigid(formRow(t, cols, "API key:", SettingsFieldHeight, func(gtx layout.Context) layout.Dimensions {
					return keyRow(gtx, t, s, selected, fieldSlot(f.key), &st.refresh)
				})),
				layout.Rigid(formRow(t, cols, "", SettingsCaptionRow, func(gtx layout.Context) layout.Dimensions {
					return statusLine(gtx, t, s, selected)
				})),
				layout.Rigid(formRow(t, cols, "", SettingsCaptionRow, func(gtx layout.Context) layout.Dimensions {
					return webSearchRow(gtx, t, selected.WebSearch, &st.webClick)
				})),
			)
		}),
	)
	return layout.Dimensions{Size: size}
}

// defaultModelContent is the Default Model group: one form row with the
// picker of the default model.
func defaultModelContent(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	// The field keeps its own open state for each subscription, so a value
	// of the model that changes neither the options nor the pick must not
	// build a new field under the pointer.
	pickerObs := rx.SwitchMap(
		rx.Map(modelObs, defaultPickerKeyOf).Pipe(rx.DistinctUntilChanged(func(a, b defaultPickerKey) bool { return a.id == b.id })),
		func(k defaultPickerKey) rx.Observable[layout.Widget] {
			entries := k.entries
			return picker.Field(th, picker.FieldProps{
				Description: "Default model",
				Options:     titlesOf(entries),
				Selected:    k.selected,
				// The field is the window's last row.
				Drop: picker.DropUp,
				// A catalogue holds forty to sixty models, so the window
				// and not a number of this application bounds the menu.
				AvailableRoom: attachment.AvailableRoom,
				Scrollbar:     scrollBarsSpent(bars),
				Placeholder:   "Choose model…",
				NoOptions:     "No models",
				Disabled:      rx.Of(len(entries) == 0),
				OnSelect: func(gtx layout.Context, i int) {
					e := entries[i]
					mvu.MessageOp{Message: SetDefaultModel{Provider: e.provider, Model: e.model}}.Add(gtx.Ops)
				},
			})
		})
	return rx.Map(rx.CombineLatest2(settingsThemedOf(th, bars), pickerObs), func(next rx.Tuple2[settingsThemed, layout.Widget]) layout.Widget {
		t, field := next.First, next.Second
		return func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SelectRowHeight))
			gtx.Constraints = layout.Exact(size)
			cols := formColumns(gtx, t)
			formRow(t, cols, "Default model:", SelectRowHeight, blankRow)(gtx)
			// The picker is drawn after the row, because the menu that it
			// drops floats over the window. The menu is placed against the
			// window's edges, so the field takes the available room at its
			// own offset.
			at := image.Pt(cols.label+cols.gap, 0)
			defer op.Offset(at).Push(gtx.Ops).Pop()
			fg := attachment.AvailableRoomAt(gtx, at)
			fg.Constraints = layout.Exact(image.Pt(max(size.X-at.X, 0), size.Y))
			field(fg)
			return layout.Dimensions{Size: size}
		}
	})
}

// settingsRowLabels are the form's labels, written as the platform writes a
// row label: a noun and a colon. They are listed together because the label
// column is as wide as the widest of them and every row shares it.
var settingsRowLabels = []string{"Name:", "Base URL:", "API key:", "Default model:"}

// settingsColumns is the two columns the dialog's form stands in, as the save
// dialog's rows do: the labels right-aligned in one column, the fields
// beginning on one column beside it.
//
// MEASURED at 1x, save-dialog-{light,dark}.png, identical in both
// appearances: the sheet's row labels "Save As:", "Tags:" and "Where:" all
// end at column x=255 whatever their length, and every field and pop-up
// beside them begins its box at x=264 — eight clear columns between the two.
// The label column is as wide as its widest label needs, which is what the
// sheet's own column is: "File Format:" reaches x=185 where "Tags:" reaches
// only x=225.
type settingsColumns struct{ label, gap int }

// formColumns measures that pair for one frame.
func formColumns(gtx layout.Context, t settingsThemed) settingsColumns {
	mg := gtx
	mg.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	widest := 0
	for _, label := range settingsRowLabels {
		if w := textdraw.MeasureText(mg, t.shaper, roleText(t.typ.SystemFont), label).X; w > widest {
			widest = w
		}
	}
	return settingsColumns{label: widest, gap: gtx.Dp(SettingsLabelGap)}
}

// formRow lays one row of the form: the label right-aligned in the label
// column, its cap band centred on the control's box, and the content
// beginning on the field column beside it. MEASURED,
// save-dialog-{light,dark}.png: the "Save As:" label's cap band runs y
// 215-224 in a field box running y 207-232, so the two centres are the same
// row. An empty label is the content alone on the field column, which is
// where the sheet stands its "Options:" checkboxes.
func formRow(t settingsThemed, cols settingsColumns, label string, height unit.Dp, content layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
		if label != "" {
			fillText(gtx, t.shaper, roleText(t.typ.SystemFont),
				image.Rect(0, 0, cols.label, size.Y), 1, 0.5, t.palette.FloatingHeading, label)
		}
		x := cols.label + cols.gap
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(max(size.X-x, 0), size.Y))
		func() {
			defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
			content(cg)
		}()
		return layout.Dimensions{Size: size}
	}
}

// blankRow reserves the height a row asks for and draws nothing: the
// default-model row's trigger is painted over it, after the body, because
// the menu it drops floats.
func blankRow(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// providerSegments draws the four provider templates as the platform's
// segmented control, with the template the edited provider already matches
// drawn as the chosen segment. Clicking a segment prefills that provider's
// Name and Base URL.
//
// It is one control and not four push buttons: four detached pills carrying
// the push button's fill say four things are about to happen, where a
// segmented control says one of four is in force. The chosen segment has
// the patch the platform fills it with, measured off Finder's view control.
func providerSegments(gtx layout.Context, t settingsThemed, prov Provider, tplClicks []*widget.Clickable) layout.Dimensions {
	chosen := matchingTemplate(prov)
	segs := make([]button.BorderedSegment, len(ProviderTemplates))
	for i := range ProviderTemplates {
		index := i
		click := tplClicks[i]
		for click.Clicked(gtx) {
			mvu.MessageOp{Message: ApplyTemplate{Index: index}}.Add(gtx.Ops)
		}
		segs[i] = button.BorderedSegment{
			Title: ProviderTemplates[i].Name,
			State: button.RenderState{
				Variant: button.Form,
				Hovered: click.Hovered(),
				Pressed: click.Pressed(),
				Checked: index == chosen,
			},
			Target: func(gtx layout.Context) layout.Dimensions {
				return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Max
					pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
					semantic.ClassOp(semantic.Button).Add(gtx.Ops)
					semantic.LabelOp(ProviderTemplates[index].Name).Add(gtx.Ops)
					semantic.SelectedOp(index == chosen).Add(gtx.Ops)
					return layout.Dimensions{Size: size}
				})
			},
		}
	}
	// No drop shadow: it is the chrome variant's, measured on a band, and
	// this control stands in the sheet's body. What tells it from the sheet
	// is its rim and the patch on the segment in force.
	//
	// The row hands over the fields' column exactly, and a segmented control
	// divides the width it is asked for evenly, so the four segments span
	// that column as a field spans it.
	return button.BorderedSegments(gtx, t.shaper, t.colors, tokens.Radius, t.typ.SystemFont, tokens.Comfortable, segs)
}

// matchingTemplate is the template the edited provider already stands for —
// the segment drawn as chosen — or -1 while it stands for none of them. A
// template is its name and its base URL together, which is what applying one
// writes.
func matchingTemplate(prov Provider) int {
	for i, tpl := range ProviderTemplates {
		if tpl.Name == prov.Name && tpl.BaseURL == prov.BaseURL {
			return i
		}
	}
	return -1
}

// keyRow is the API-key line: the key field, the key-check verdict badge
// (a Success disc with a check = the last /models fetch succeeded, an Error
// disc with a cross = it failed, empty while unchecked), and the manual
// re-check affordance.
func keyRow(gtx layout.Context, t settingsThemed, s SettingsState, prov Provider, field layout.Widget, refreshClick *widget.Clickable) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsFieldHeight))
	gtx.Constraints = layout.Exact(size)
	// The badge's own box is reserved whether or not there is a verdict in
	// it: a slot that appeared with the answer would shift the field and the
	// re-check control every time a check completed.
	var sign layout.Widget
	switch s.KeyStatus(prov) {
	case KeyOK:
		sign = t.verdictOK
	case KeyBad:
		sign = t.verdictBad
	}
	verdict := func(gtx layout.Context) layout.Dimensions {
		return badgeSlot(gtx, t, sign)
	}
	for refreshClick.Clicked(gtx) {
		mvu.MessageOp{Message: RefreshModels{}}.Add(gtx.Ops)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, field),
		layout.Rigid(layout.Spacer{Width: SettingsControlGap}.Layout),
		layout.Rigid(verdict),
		layout.Rigid(layout.Spacer{Width: SettingsControlGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return IconButton(gtx, refreshClick, SettingsIconBtn, func(gtx layout.Context, sz int) {
				t.refresh(gtx)
			})
		}),
	)
}

// keyCheckSymbol and keyCrossSymbol are the two verdict signs the key-check
// badge speaks with, stroked as vectors rather than rasterised from the icon
// set: a Symbol is handed the colour the badge derived for its variant, and a
// pre-coloured rasterisation cannot take a colour it was not built with.
//
// Each spans most of the square it is handed and is centred on it, which is
// what the Symbol contract asks — the badge reserves the box, and a sign that
// under-fills it reads as a gap in the line. Both span the same 0.16 to 0.84
// of that square, so the pair reads as one shape varying rather than as two
// icon sets.
func keyCheckSymbol(gtx layout.Context, sizePx int, col color.NRGBA) {
	w := float32(sizePx)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(w*0.16, w*0.52))
	p.LineTo(f32.Pt(w*0.42, w*0.76))
	p.LineTo(f32.Pt(w*0.84, w*0.24))
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: symbolStroke(gtx)}.Op())
}

func keyCrossSymbol(gtx layout.Context, sizePx int, col color.NRGBA) {
	w := float32(sizePx)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(w*0.16, w*0.16))
	p.LineTo(f32.Pt(w*0.84, w*0.84))
	p.MoveTo(f32.Pt(w*0.84, w*0.16))
	p.LineTo(f32.Pt(w*0.16, w*0.84))
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: symbolStroke(gtx)}.Op())
}

// symbolStroke is the verdict signs' stroke width in pixels, floored at one:
// a sub-pixel stroke leaves a smear rather than a sign.
func symbolStroke(gtx layout.Context) float32 {
	if s := float32(gtx.Dp(unit.Dp(1.5))); s >= 1 {
		return s
	}
	return 1
}

// webSearchRow is the provider's server-side search opt-in. With the box
// checked every request attaches the web_search tool, which xAI and
// OpenAI execute on their servers (citations come back as annotations);
// providers that reject unknown tools should leave it off.
func webSearchRow(gtx layout.Context, t settingsThemed, on bool, click *widget.Clickable) layout.Dimensions {
	for click.Clicked(gtx) {
		mvu.MessageOp{Message: ToggleWebSearch{}}.Add(gtx.Ops)
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsCaptionRow))
	gtx.Constraints = layout.Exact(size)
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
		sz := gtx.Dp(SettingsIconBtn)
		func() {
			defer op.Offset(image.Pt(0, (size.Y-sz)/2)).Push(gtx.Ops).Pop()
			ig := gtx
			ig.Constraints = layout.Exact(image.Pt(sz, sz))
			if on {
				t.boxOn(ig)
			} else {
				t.boxOff(ig)
			}
		}()
		r := image.Rect(sz+gtx.Dp(8), 0, size.X, size.Y)
		fillText(gtx, t.shaper, roleText(t.typ.SystemFont), r, 0, 0.5, t.palette.FloatingText, "Server-side web search (xAI, OpenAI)")
		return layout.Dimensions{Size: size}
	})
}

// defaultPickerKey holds the options and the pick of the default-model
// field, and id is what the deduplication compares.
type defaultPickerKey struct {
	id       string
	entries  []menuEntry
	selected int
}

// defaultPickerKeyOf flattens the providers' cached models into the field's
// options. Each row carries its provider's name, because the option list is
// flat and which provider a model belongs to is part of what the row says.
func defaultPickerKeyOf(m Model) defaultPickerKey {
	var entries []menuEntry
	selected := -1
	for _, prov := range m.Providers {
		for _, id := range prov.Models {
			if m.DefaultProvider == prov.Name && m.DefaultModel == id {
				selected = len(entries)
			}
			entries = append(entries, menuEntry{
				title:    prov.Name + " · " + id,
				provider: prov.Name,
				model:    id,
			})
		}
	}
	return defaultPickerKey{
		id:       identityOf(entries, selected),
		entries:  entries,
		selected: selected,
	}
}

// providerColumn is the list of providers on its own pane, with the
// add/remove pair under the rows.
func providerColumn(gtx layout.Context, t settingsThemed, m Model,
	provClicks map[int]*widget.Clickable, addClick, removeClick *widget.Clickable, rows *list.State,
) layout.Dimensions {
	p := t.palette
	for addClick.Clicked(gtx) {
		mvu.MessageOp{Message: AddProvider{}}.Add(gtx.Ops)
	}
	for removeClick.Clicked(gtx) {
		mvu.MessageOp{Message: RemoveProvider{}}.Add(gtx.Ops)
	}
	size := gtx.Constraints.Max
	FillRect(gtx, image.Rectangle{Max: size}, gtx.Dp(SettingsPaneInset), p.Pane)
	gtx = typeset.WithFill(gtx, p.Pane)
	defer op.Offset(image.Pt(gtx.Dp(SettingsPaneInset), gtx.Dp(SettingsPaneInset))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X-2*gtx.Dp(SettingsPaneInset), size.Y-2*gtx.Dp(SettingsPaneInset)))
	indices := make([]int, len(m.Providers))
	for i := range indices {
		indices[i] = i
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(indices) == 0 {
				return providerWellEmpty(gtx, t)
			}
			return list.LayoutScrollbar(gtx, rows, t.bar, list.AnchorFor(t.bar), indices,
				func(gtx layout.Context, i int) layout.Dimensions {
					return providerRow(gtx, t, m.Providers[i], i == m.Settings.Selected, i, provClicks[i])
				})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: SettingsPaneInset}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return addRemovePair(gtx, t, addClick, removeClick)
			})
		}),
	)
	return layout.Dimensions{Size: size}
}

// settingsNoProvidersLine is what the providers well says when the
// catalogue holds nothing. It is the sheet's own line and names no
// control: the add segment under the well is the action, and a line
// spelling that control out would name a thing the reader can already see.
const settingsNoProvidersLine = "No Providers"

// providerWellEmpty draws the well's empty state in the frame the rows
// would have occupied — not the well's whole box, which carries the
// caption above those rows and the add/remove pair below them — at the
// size the rows are set at, which is the sheet's reading rather than a
// content column's.
//
// Actions stay empty. The pair under the well is the platform's own
// control for editing this list and it stands there whether the list has
// rows or not, so an add button handed to the empty state as well would
// draw the same control twice in one field.
//
// An empty well draws no bar, so the frame takes no lane.
func providerWellEmpty(gtx layout.Context, t settingsThemed) layout.Dimensions {
	size := gtx.Constraints.Max
	egtx := gtx
	egtx.Constraints = layout.Exact(shell.EmptyStateFrame(gtx, size, t.bar))
	shell.EmptyState(egtx, t.shaper, t.colors, t.typ, t.palette.Pane,
		shell.EmptyStateProps{Line: settingsNoProvidersLine, LineStyle: t.typ.SystemFont})
	return layout.Dimensions{Size: size}
}

// addRemovePair draws the well's add and remove controls as the platform
// draws them under a list it lets the reader edit: ONE bordered control of two
// momentary segments, not two bare symbols. Two detached marks on the pane say
// two unrelated things; the bordered pair says one list is being edited.
//
// It is the segmented control standing in a BODY, so it draws at the dialog
// control's measured height ([SettingsAddRemoveHeight]) in the form's own
// shape — the push button's rounded rectangle — with each mark in the room
// the Save panel's pop-up leaves its own, and it casts no shadow: the shadow
// is the chrome variant's and was measured on a band. The seam and the rim
// are the ones components/button reads off Finder's back/forward pair. The
// platform's own pair under a list is a smaller control than a toolbar's and
// no stored capture holds one, so its segment WIDTH is unmeasured; the
// capture is on the list and that number stands until it.
//
// Neither segment is ever Checked: a momentary segment performs an action and
// records no state, which is what tells this pair from the templates' control
// above, where one of four is always in force.
func addRemovePair(gtx layout.Context, t settingsThemed, addClick, removeClick *widget.Clickable) layout.Dimensions {
	seg := func(click *widget.Clickable, mark marks.Painter, title string) button.BorderedSegment {
		return button.BorderedSegment{
			Icon: mark,
			State: button.RenderState{
				Variant: button.Form,
				Hovered: click.Hovered(),
				Pressed: click.Pressed(),
			},
			Target: func(gtx layout.Context) layout.Dimensions {
				return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Max
					pointershape.OverSize(gtx.Ops, size, pointer.CursorPointer)
					semantic.ClassOp(semantic.Button).Add(gtx.Ops)
					semantic.LabelOp(title).Add(gtx.Ops)
					return layout.Dimensions{Size: size}
				})
			},
		}
	}
	segs := []button.BorderedSegment{
		seg(addClick, t.add, "Add provider"),
		seg(removeClick, t.remove, "Remove provider"),
	}
	cg := gtx
	cg.Constraints.Min = image.Point{}
	cg.Constraints.Max.Y = gtx.Dp(SettingsAddRemoveHeight)
	return button.BorderedSegments(cg, t.shaper, t.colors, tokens.Radius, t.typ.SystemFont, tokens.Comfortable, segs)
}

// providerRow is one selectable provider entry, in the sidebar row idiom
// (hover fill, selected fill + accent bar).
func providerRow(gtx layout.Context, t settingsThemed, prov Provider, selected bool, index int, click *widget.Clickable) layout.Dimensions {
	p := t.palette
	for click.Clicked(gtx) {
		mvu.MessageOp{Message: SelectProvider{Index: index}}.Add(gtx.Ops)
	}
	name := prov.Name
	if strings.TrimSpace(name) == "" {
		name = "(unnamed)"
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsRowHeight))
		// The provider list is a content list, so its selected row is drawn in the
		// platform's content selection rather than the sidebar's pill, and no
		// row tints under the pointer.
		textColor := p.FloatingText
		if selected {
			FillRect(gtx, image.Rectangle{Max: size}, 0, p.ListSelected)
			gtx = typeset.WithFill(gtx, p.ListSelected)
			textColor = p.ListSelectedText
		}
		r := image.Rect(gtx.Dp(10), 0, size.X-gtx.Dp(4), size.Y)
		fillText(gtx, t.shaper, roleText(t.typ.SystemFont), r, 0, 0.5, textColor, name)
		return layout.Dimensions{Size: size}
	})
}

// statusLine spells out the selected provider's key check: the fetch
// error, a hint while the key is missing or being checked, or the size of
// the listed catalogue.
func statusLine(gtx layout.Context, t settingsThemed, s SettingsState, prov Provider) layout.Dimensions {
	p := t.palette
	// A status caption, not a field's own text: the platform sets a sheet's
	// captions in secondaryLabelColor, the same name the row labels beside
	// them take. A failed check is the one that leaves it, for the system's
	// red.
	text, col := "", p.FloatingHeading
	switch s.KeyStatus(prov) {
	case KeyBad:
		text, col = s.Errors[prov.Name], p.Error
	case KeyMissing:
		text = "Add an API key to list models"
	case KeyChecking:
		text = "Checking API key…"
	case KeyOK:
		text = fmt.Sprintf("%d chat models listed", len(prov.Models))
		if len(prov.Models) == 0 {
			text = "Key OK — no chat models listed"
		}
	}
	return captionLine(gtx, t, text, col)
}

func captionLine(gtx layout.Context, t settingsThemed, text string, col color.NRGBA) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsCaptionRow))
	fillText(gtx, t.shaper, roleText(t.typ.SmallSystemFont), image.Rectangle{Max: size}, 0, 0.5, col, text)
	return layout.Dimensions{Size: size}
}

func badgeSlot(gtx layout.Context, t settingsThemed, sign layout.Widget) layout.Dimensions {
	sz := gtx.Dp(unit.Dp(t.badgeStyle.LineHeight))
	if sign != nil {
		ig := gtx
		ig.Constraints = layout.Exact(image.Pt(sz, sz))
		sign(ig)
	}
	return layout.Dimensions{Size: image.Pt(sz, sz)}
}

func nameRow(gtx layout.Context, t settingsThemed, held NameHeld, field layout.Widget, watch *nameFocusWatch) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(SettingsFieldHeight))
	gtx.Constraints = layout.Exact(size)
	watch.check(gtx, held)
	if held != NameTaken {
		return field(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, field),
		layout.Rigid(layout.Spacer{Width: SettingsControlGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return badgeSlot(gtx, t, t.verdictBad)
		}),
	)
}

// nameFocusWatch sends EndNameEdit when the Name field loses the keyboard
// while it holds a name that did not apply. The text field reports no loss
// of the keyboard, so the row reads the focus of the field's tag each frame.
type nameFocusWatch struct {
	tag     *atomic.Value
	focused bool
}

func (w *nameFocusWatch) check(gtx layout.Context, held NameHeld) {
	tag, _ := w.tag.Load().(event.Tag)
	focused := tag != nil && gtx.Focused(tag)
	if w.focused && !focused && held != NameApplied {
		mvu.MessageOp{Message: EndNameEdit{}}.Add(gtx.Ops)
	}
	w.focused = focused
}
