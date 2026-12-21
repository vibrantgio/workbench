package main

import (
	"image"
	"image/color"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"golang.org/x/exp/shiny/materialdesign/icons"

	vgicons "github.com/vibrantgio/components/icons"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/alert"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/composite"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/progress"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/effects/depth"
	"github.com/vibrantgio/ivg"
	"github.com/vibrantgio/ivg/encode"
	"github.com/vibrantgio/ivg/generate"
	raster "github.com/vibrantgio/ivg/raster/gio"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	cardpattern "github.com/vibrantgio/patterns/card"
	"github.com/vibrantgio/patterns/dialog"
	"github.com/vibrantgio/patterns/popover"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/sidebar"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"

	"slices"
)

// A nil widths opens the window on the defaults and sends no arrangement, which
// a still render needs.
func buildLayers(modelObs rx.Observable[Model], widths *shell.ArrangementMemory, bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		return []rx.Observable[layout.Widget]{
			BackdropLayer(th),
			ContentLayer(th, modelObs, widths, bars),
		}
	}
}

// The setting is read once where the window is composed, so no frame asks the
// platform and no still render depends on the machine it runs on.
func scrollBarStyle(s scrollbar.Style, bars desktop.ScrollBarSetting) scrollbar.Style {
	if bars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

// components/picker's menu asks the application for its bar, because the
// setting is read through the platform bridge, which stands above the library.
func scrollBarsSpent(bars desktop.ScrollBarSetting) func(scrollbar.Style) scrollbar.Style {
	return func(s scrollbar.Style) scrollbar.Style { return scrollBarStyle(s, bars) }
}

// The icons are prebuilt per theme emission: rebuilding the rasters per frame
// would discard their rasterisation cache.
type themed struct {
	palette Palette
	bar     scrollbar.Style
	avatar  layout.Widget
	remove  layout.Widget
	edit    layout.Widget
	// Drawn in the foreground the platform pairs with its selection pill, for the
	// row that has one.
	removeOn layout.Widget
	editOn   layout.Widget
	add      layout.Widget
	// MessageRow sets the foreground that the answer's prose is drawn in.
	md markdown.Style
	// Kept beside the derived Palette because patterns/pane resolves its own fill
	// and its own edge stroke from the set rather than taking them as colours.
	col tokens.PlatformColors
	// The app builds no shaper of its own, so the typefaces come from the theme.
	typ    tokens.Typography
	shaper *text.Shaper
	// Read off the theme rather than written down here, so a window at another
	// density moves its controls with it.
	den tokens.Density
	// The user's card and the failed turn's alert resolve their insets, gaps and
	// corners from the theme's scales rather than from numbers this app would have
	// to keep in step.
	sp  tokens.SpacingScale
	rad tokens.RadiusScale
}

// FromTokens leaves Highlight nil, so assigning these is the app's opt-in to
// syntax highlighting.
var (
	mdHighlightLight = highlight.New("github")
	mdHighlightDark  = highlight.New("github-dark")
)

// Applying a whole highlighter style (highlight.Apply) would hand the fence
// that style's own background, and a plate fitted to a white page puts a fill
// lighter than this light scheme's page under the block. So the chroma style is
// taken for its colours only (highlight.New).
func messageMarkdownStyle(c tokens.PlatformColors, typ tokens.Typography) markdown.Style {
	md := markdown.FromTokens(c, typ, c.ControlBackground)
	md.Mono = font.Typeface(typ.Code.Typeface)
	md.CodeSize = unit.Sp(typ.Code.Size)
	// The content plane is the fill the transcript, and so every fence in it,
	// actually rests on.
	if isDarkColor(c.ControlBackground) {
		md.Highlight = mdHighlightDark
	} else {
		md.Highlight = mdHighlightLight
	}
	md.Text.OnLinkClick = func(_ layout.Context, url string) { openURL(url) }
	md.Images = mdImages
	return md
}

// The view state lives at subscription scope, outside the per-emission Map:
// constructing it per emission would reset scroll or typing on every
// completion-stream delta.
func ContentLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], widths *shell.ArrangementMemory, bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	// The arbiters are plain values with no synchronisation, so they are safe only
	// at the scope they are created at: theme/window calls the build function once
	// per window, and this layer is composed exactly once inside it. A second
	// arbitrable layer would have to take them as parameters, because it would be
	// composed beside this one.
	popArb := popover.NewArbiter()
	dialogArb := dialog.NewArbiter()

	histList := list.NewState()
	msgDocs := newDocCache()
	// Allocated once per window: this function body is the window.
	rail := newRailState()

	prompt := input.TextField(th, input.TextFieldProps{
		Placeholder:   "Send a message",
		Description:   "chat prompt",
		Surface:       promptFieldSurface,
		Submit:        true,
		SubmitMessage: func(text string) any { return Prompt{Content: text} },
	})

	themes := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[themed] {
		scales := rx.CombineLatest5(t.Platform, t.Typography, t.Spacing, t.Radius, t.Density)
		return rx.Map(scales, func(ct rx.Tuple5[tokens.PlatformColors, tokens.Typography, tokens.SpacingScale, tokens.RadiusScale, tokens.Density]) themed {
			c, typ, sp, rad, den := ct.First, ct.Second, ct.Third, ct.Fourth, ct.Fifth
			p := PaletteFrom(c)
			avatar, err := avatarMark(p)
			if err != nil {
				panic(err)
			}
			remove, err := raster.Widget(icons.ContentClear, DeleteIconSize, DeleteIconSize, raster.WithColors(p.Row))
			if err != nil {
				panic(err)
			}
			edit, err := raster.Widget(icons.EditorModeEdit, DeleteIconSize, DeleteIconSize, raster.WithColors(p.Row))
			if err != nil {
				panic(err)
			}
			// A row's marks stand on the pill once the row is the open one, and the
			// chrome's own label is unreadable there.
			removeOn, err := raster.Widget(icons.ContentClear, DeleteIconSize, DeleteIconSize, raster.WithColors(p.RowActive))
			if err != nil {
				panic(err)
			}
			editOn, err := raster.Widget(icons.EditorModeEdit, DeleteIconSize, DeleteIconSize, raster.WithColors(p.RowActive))
			if err != nil {
				panic(err)
			}
			add, err := raster.Widget(icons.ContentAdd, AddIconSize, AddIconSize, raster.WithColors(p.Heading))
			if err != nil {
				panic(err)
			}
			md := messageMarkdownStyle(c, typ)
			// The bar inside an overflowing fence or a wide table takes the transcript
			// bar's setting, so a reader who asked for scroll bars always finds one there
			// too.
			md.CodeScrollbar = scrollBarStyle(md.CodeScrollbar, bars)
			md.TableScrollbar = scrollBarStyle(md.TableScrollbar, bars)
			return themed{palette: p, col: c, bar: scrollBarStyle(scrollbar.FromTokens(c, c.ControlBackground), bars), avatar: avatar, remove: remove, edit: edit, removeOn: removeOn, editOn: editOn, add: add, md: md, typ: typ, shaper: typ.Shaper(), sp: sp, rad: rad, den: den}
		})
	})

	frame := newWindowFrame(widths)

	var undoClick widget.Clickable
	// The frame holds the Toggle Sidebar button's clickable; the pane's own mark is
	// held here across frames.
	var paneNewChat widget.Clickable

	// Folding the frame and the undo bar onto one stream makes every model change
	// re-emit the whole composition, which is the same-frame repaint.
	var frameCell, undoCell atomic.Value

	// The menu's stream joins the final combine below so menu updates repaint.
	var menuCell atomic.Value
	menuSlot := func(gtx layout.Context) layout.Dimensions {
		if w, ok := menuCell.Load().(layout.Widget); ok && w != nil {
			return w(gtx)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	partsObs := rx.Map(rx.CombineLatest3(themes, prompt, modelObs),
		func(next rx.Tuple3[themed, layout.Widget, Model]) int {
			t, promptW, model := next.First, next.Second, next.Third
			streaming := make(map[string]bool, len(model.Streams))
			for _, s := range model.Streams {
				streaming[s.Chat] = true
			}
			sidebar := SidebarPane(t, model.ChatList, model.CurrentChat.Name, streaming, rail, &paneNewChat, postMessage)
			main := ChatPane(t, msgDocs.Rows(visibleHistory(model)), histList, promptW)
			frameCell.Store(layout.Widget(func(gtx layout.Context) layout.Dimensions {
				return frame.layout(gtx, model, t, sidebar, main, menuSlot)
			}))
			undoCell.Store(UndoBar(t, model.Pending, &undoClick))
			return 0
		})

	renameObs := RenameDialog(th, modelObs, dialogArb)
	menuObs := ModelMenu(th, modelObs, popArb, bars)

	// A focused text editor claims a chord it wants first, so these chords can be
	// global. Where the menu carries the same chord, the menu answers it first;
	// away from macOS the menu declaration is inert, and this area is the action's
	// only route.
	shortcuts := ChordAreas(func(gtx layout.Context, msg mvu.Message) {
		mvu.MessageOp{Message: msg}.Add(gtx.Ops)
	})

	// partsObs joins the combine so every model emission re-emits the top
	// layer; menuObs joins so the picker's chip and surface stay current.
	return rx.Map(rx.CombineLatest3(renameObs, menuObs, partsObs),
		func(next rx.Tuple3[layout.Widget, layout.Widget, int]) layout.Widget {
			renameW := next.First
			menuCell.Store(next.Second)
			return func(gtx layout.Context) layout.Dimensions {
				// Each layer between here and the model menu moves the available room by the
				// offset it places its child at.
				gtx = shell.WithAvailableRoom(gtx, image.Rectangle{Max: gtx.Constraints.Max})
				// Declared before anything is offset, so a dialog's scrim
				// composites over the frame beneath it rather than
				// blending with it.
				gtx = composite.WithFrame(gtx)
				// Key areas first, at the BOTTOM of the hit stack — they must
				// never sit over the content.
				for _, s := range shortcuts {
					s(gtx)
				}
				dims := layout.Dimensions{Size: gtx.Constraints.Max}
				if w, ok := frameCell.Load().(layout.Widget); ok && w != nil {
					dims = w(gtx)
				}
				if w, ok := undoCell.Load().(layout.Widget); ok && w != nil {
					w(gtx)
				}
				if renameW != nil {
					renameW(gtx)
				}
				return dims
			}
		})
}

// Neither the note nor the arriving row is persisted.
func visibleHistory(model Model) []Message {
	id, streaming := model.StreamFor(model.CurrentChat.Name)
	if !streaming {
		return model.CurrentChat.History
	}
	own := model.CurrentChat.History
	history := slices.Clone(own)
	if status := model.Streams[id].Status; status != "" {
		history = append(history, Message{Kind: KindNote, Content: status})
	}
	// Tested against the chat's OWN last row, not the appended note:
	// a tool running after the answer has started must not bring the
	// progress row back.
	if n := len(own); n == 0 || !own[n-1].IsAssistantTurn() {
		history = append(history, Message{Role: RoleAssistant, Kind: KindArriving})
	}
	return history
}

// A new epoch means a fresh field seeded with the target's name.
type renameTarget struct {
	epoch int
	seed  string // current name without extension
}

// Both model derivations are DistinctUntilChanged so completion-stream deltas
// cannot rebuild the field mid-typing.
func RenameDialog(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], dialogArb *dialog.Arbiter) rx.Observable[layout.Widget] {
	openObs := rx.Map(modelObs, func(m Model) bool { return m.Rename.Target != "" }).
		Pipe(rx.DistinctUntilChanged(func(a, b bool) bool { return a == b }))
	editObs := rx.Map(modelObs, func(m Model) renameTarget {
		return renameTarget{
			epoch: m.Rename.Epoch,
			seed:  strings.TrimSuffix(m.Rename.Target, filepath.Ext(m.Rename.Target)),
		}
	}).Pipe(rx.DistinctUntilChanged(func(a, b renameTarget) bool { return a == b }))

	// The field is uncontrolled, so nameCell mirrors its text; reseeding it on each
	// open makes an untouched field submit the unchanged name. Each epoch's field
	// has a new focus tag, which fieldTagCell carries into the dialog's Tab cycle.
	var nameCell, fieldTagCell atomic.Value
	nameCell.Store("")

	fieldObs := rx.SwitchMap(editObs, func(e renameTarget) rx.Observable[layout.Widget] {
		nameCell.Store(e.seed)
		// No editor Submit: the dialog is a decision and claims Return for its default
		// action before the field is laid out, so an editor submit binding here could
		// never fire.
		return input.TextField(th, input.TextFieldProps{
			Placeholder: "Chat name",
			Description: "chat name",
			Seed:        e.seed,
			FocusTag:    func(tag event.Tag) { fieldTagCell.Store(tag) },
			OnChange:    func(_ layout.Context, text string) { nameCell.Store(text) },
		})
	})

	// Each answer is wired to both a footer button and one half of
	// dialog.Decision, so the keyboard and the footer answer identically.
	var cancelClick, submitClick widget.Clickable
	cancel := func(gtx layout.Context) {
		mvu.MessageOp{Message: CloseRename{}}.Add(gtx.Ops)
	}
	rename := func(gtx layout.Context) {
		if name, ok := nameCell.Load().(string); ok {
			mvu.MessageOp{Message: RenameChat{To: name}}.Add(gtx.Ops)
		}
	}
	// The window's own plane is the zero value of the button's Surface, so neither
	// action is told a surface. Cancel is Tonal because the save panel's own
	// Cancel is drawn in the push button's fill under controlText; the default
	// answer beside it is Filled.
	cancelObs := button.Button(th, button.Props{
		Title:     "Cancel",
		Emphasis:  button.Tonal,
		Clickable: &cancelClick,
		OnClick:   cancel,
	})
	submitObs := button.Button(th, button.Props{
		Title:     "Rename",
		Clickable: &submitClick,
		OnClick:   rename,
	})

	// The dialog body and actions are static slots, so the live field and button
	// streams reach them through cells.
	var fieldCell, cancelCell, submitCell atomic.Value
	slot := func(cell *atomic.Value) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if w, ok := cell.Load().(layout.Widget); ok && w != nil {
				return w(gtx)
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(RenameFieldHeight)))
		slot(&fieldCell)(cg)
		return layout.Dimensions{Size: cg.Constraints.Max}
	}
	// The footer states no size of its own: the dialog's footer owns the measured
	// push button width, and the button's height is the density's control height.
	action := slot

	dialogObs := dialog.Dialog(th, dialog.Props{
		Open:    openObs,
		Title:   "Rename chat",
		Body:    body,
		Arbiter: dialogArb,
		Actions: []layout.Widget{action(&cancelCell), action(&submitCell)},
		// The tag is dynamic: each open rebuilds the field with a new editor and a new
		// tag.
		DynamicFocusTags: func() []event.Tag {
			if tag, ok := fieldTagCell.Load().(event.Tag); ok && tag != nil {
				return []event.Tag{tag}
			}
			return nil
		},
		ActionFocusTags: []event.Tag{&cancelClick, &submitClick},
		// Rename is not Destructive: it moves a history file to a new name, keeps its
		// contents, and is undone by renaming back.
		Decision: &dialog.Decision{Confirm: rename, Cancel: cancel},
	})

	// The live field and button streams fold onto the dialog stream so their
	// emissions repaint it.
	return rx.Map(rx.CombineLatest4(dialogObs, fieldObs, cancelObs, submitObs),
		func(next rx.Tuple4[layout.Widget, layout.Widget, layout.Widget, layout.Widget]) layout.Widget {
			fieldCell.Store(next.Second)
			cancelCell.Store(next.Third)
			submitCell.Store(next.Fourth)
			return next.First
		})
}

// The transcript's fill is painted across the whole slot, the strip beyond
// ChatPaneWidth included: the fill is the space around the turns as much as the
// turns themselves.
func ChatPane(t themed, chat []msgRow, hist *list.State, prompt layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		FillRect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0, t.palette.Transcript)
		gtx = typeset.WithFill(gtx, t.palette.Transcript)
		avail := gtx.Constraints.Max
		gtx.Constraints = ClampWidth(gtx, 0, ChatPaneWidth)
		size := gtx.Constraints.Max
		if slack := avail.X - size.X; slack > 0 {
			defer op.Offset(image.Pt(slack/2, 0)).Push(gtx.Ops).Pop()
		}

		layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceBetween, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return list.LayoutScrollbar(gtx, hist, t.bar, list.AnchorFor(t.bar), chat,
					func(gtx layout.Context, row msgRow) layout.Dimensions {
						return MessageRow(gtx, t, row)
					})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				seam := gtx.Dp(1)
				FillRect(gtx, image.Rectangle{
					Min: image.Pt(gtx.Dp(12), 0),
					Max: image.Pt(gtx.Constraints.Max.X-gtx.Dp(12), seam),
				}, 0, t.palette.Separator)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, seam)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(PaneMargin).Layout(gtx, prompt)
			}),
		)

		return layout.Dimensions{Size: size}
	}
}

// Every row paints the transcript's fill across its full width, so a fenced
// block inside an answer has a stated surface wherever the row is composed.
func MessageRow(gtx layout.Context, t themed, row msgRow) layout.Dimensions {
	msg := row.Msg
	gtx = typeset.WithFill(gtx, t.palette.Transcript)

	m := op.Record(gtx.Ops)
	var dims layout.Dimensions
	switch {
	case msg.Role == RoleUser && msg.Kind == KindTurn:
		dims = userTurn(gtx, t, msg)
	case msg.Kind == KindFailed:
		dims = failedTurn(gtx, t, msg)
	case msg.Kind == KindNote:
		dims = systemNote(gtx, t, msg)
	default:
		dims = assistantTurn(gtx, t, row)
	}
	foreground := m.Stop()

	FillRect(gtx, image.Rectangle{Max: dims.Size}, 0, t.palette.Transcript)
	foreground.Add(gtx.Ops)
	return dims
}

// Both turns share the band, so however wide the window is dragged the
// conversation stays one column with one trailing edge.
type turnColumn struct {
	lead  int // the band's leading edge, in the row's own coordinates
	width int // the band's width, the gutter included
	top   int // the air above the content
}

func columnOf(gtx layout.Context) turnColumn {
	inset := gtx.Dp(TurnInset)
	avail := max(gtx.Constraints.Max.X-2*inset, 0)
	width := min(avail, gtx.Dp(AvatarGutter)+gtx.Dp(TurnMeasure))
	return turnColumn{lead: inset + (avail-width)/2, width: width, top: inset}
}

func (c turnColumn) body(gtx layout.Context, indented bool) (image.Point, int) {
	if !indented {
		return image.Pt(c.lead, c.top), c.width
	}
	gutter := min(gtx.Dp(AvatarGutter), c.width)
	return image.Pt(c.lead+gutter, c.top), c.width - gutter
}

func rowHeight(gtx layout.Context, contentY int) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, contentY+2*gtx.Dp(TurnInset))}
}

// It ends with the ellipsis character U+2026, never with three full stops.
const arrivingText = "Thinking…"

func assistantTurn(gtx layout.Context, t themed, row msgRow) layout.Dimensions {
	col := columnOf(gtx)
	at, width := col.body(gtx, true)
	body := gtx
	body.Constraints.Max.X = width
	body.Constraints.Min = image.Point{}

	stack := op.Offset(at).Push(gtx.Ops)
	var dims layout.Dimensions
	if row.Doc != nil {
		md := t.md
		md.Text.Color = t.palette.TurnText
		dims = row.Doc.LayoutColumn(body, t.shaper, md)
	} else {
		dims = progress.Row(body, progress.Props{
			Platform: t.col, Fill: t.palette.Transcript,
			Text: arrivingText, Shaper: t.shaper, Typography: t.typ,
		})
	}
	stack.Pop()

	// Taller than the line of prose beside it, the mark reads as centred on that
	// line rather than as hanging above it.
	iconSize := gtx.Dp(AvatarSize)
	avatar := gtx
	avatar.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
	mark := op.Offset(image.Pt(col.lead, 0)).Push(gtx.Ops)
	t.avatar(avatar)
	mark.Pop()

	return rowHeight(gtx, max(dims.Size.Y, iconSize-2*gtx.Dp(TurnInset)))
}

func userTurn(gtx layout.Context, t themed, msg Message) layout.Dimensions {
	col := columnOf(gtx)
	at, width := col.body(gtx, false)
	pad := gtx.Dp(unit.Dp(t.sp.S4))
	words := func(gtx layout.Context) layout.Dimensions {
		return typeset.Text(gtx, t.shaper, msg.Content, t.typ.Body, t.palette.TurnText, 0)
	}

	// Measured first, so the card can be handed the exact box its words
	// need: a card fills the constraints it is given.
	measure := gtx
	measure.Constraints.Max.X = max(min(width, gtx.Dp(UserCardMeasure))-2*pad, 0)
	measure.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	inner := words(measure)
	m.Stop()

	card := gtx
	card.Constraints = layout.Exact(image.Pt(inner.Size.X+2*pad, inner.Size.Y+2*pad))
	stack := op.Offset(image.Pt(at.X+width-card.Constraints.Max.X, at.Y)).Push(gtx.Ops)
	cardpattern.Render(cardpattern.Props{Body: words}, t.col, t.sp, t.rad)(card)
	stack.Pop()

	return rowHeight(gtx, card.Constraints.Max.Y)
}

// The alert carries a status icon of its own, so the assistant's mark is not
// drawn beside it: one line of the conversation has one leading sign.
func failedTurn(gtx layout.Context, t themed, msg Message) layout.Dimensions {
	col := columnOf(gtx)
	at, width := col.body(gtx, true)
	banner := gtx
	banner.Constraints.Max.X = width
	banner.Constraints.Min = image.Point{}
	stack := op.Offset(at).Push(gtx.Ops)
	dims := alert.Render(t.shaper, alert.Props{
		Status: alert.Error,
		Body: func(gtx layout.Context) layout.Dimensions {
			return typeset.Text(gtx, t.shaper, msg.Content, t.typ.Body, t.col.Text, 0)
		},
		Shaper: t.shaper,
	}, t.col, t.sp, t.rad, t.typ.Headline)(banner)
	stack.Pop()

	return rowHeight(gtx, dims.Size.Y)
}

// Centred across the column of text rather than across the band: the band
// carries the mark's gutter on its leading side, so a line centred in it lands
// a half-gutter left of everything above it.
func systemNote(gtx layout.Context, t themed, msg Message) layout.Dimensions {
	col := columnOf(gtx)
	at, width := col.body(gtx, true)
	st := t.typ.SystemFont

	body := gtx
	body.Constraints.Max.X = width
	body.Constraints.Min.X = width
	stack := op.Offset(at).Push(gtx.Ops)
	dims := typeset.TextAligned(body, t.shaper, msg.Content, st, t.palette.Note, 1, font.Normal, text.Middle)
	stack.Pop()

	return rowHeight(gtx, dims.Size.Y)
}

// A row's target is a gesture.Click and not a widget.Clickable because a
// Clickable registers a focus filter of its own: with a filter per row Tab walks
// the rows one by one and the arrows go dead, where the platform's sidebar takes
// the keys once. The row's own two marks are gestures because a Clickable would
// register a focus filter of its own.
//
// The cursor is held by the conversation's name rather than by a position, so
// deleting or renaming one never leaves the keys on a row the reader did not
// walk to.
type railState struct {
	list   *list.State
	cursor string
	rows   map[string]*gesture.Click
	rename map[string]*gesture.Click
	remove map[string]*gesture.Click
}

func newRailState() *railState {
	return &railState{
		list:   list.NewState(),
		rows:   map[string]*gesture.Click{},
		rename: map[string]*gesture.Click{},
		remove: map[string]*gesture.Click{},
	}
}

// Kept by name across frames so adding or deleting a conversation never
// re-binds a target to the wrong row.
func clickFor(m map[string]*gesture.Click, name string) *gesture.Click {
	c, ok := m[name]
	if !ok {
		c = &gesture.Click{}
		m[name] = c
	}
	return c
}

// A reader who puts the keys on the rail without having walked them starts from
// the conversation in front of them.
func (s *railState) settle(chats ChatList, current string) {
	at := chatIndex(chats, s.cursor)
	if at < 0 {
		at = chatIndex(chats, current)
		s.cursor = ""
		if at >= 0 {
			s.cursor = chats[at]
		}
	}
	s.list.Select(at)
}

// By name: the list moves an index, and the index is only meaningful against
// the list it moved in.
func (s *railState) record(chats ChatList) {
	if at := s.list.Selected(); at >= 0 && at < len(chats) {
		s.cursor = chats[at]
	}
}

// -1 means the rail no longer carries the conversation.
func chatIndex(chats ChatList, name string) int {
	if name == "" {
		return -1
	}
	for i, c := range chats {
		if c == name {
			return i
		}
	}
	return -1
}

// The list consumes the arrows and Home/End; opening a conversation is this
// window's semantics and not the list's, so Return is filtered on the list's
// own tag and answered here.
func (s *railState) keys(gtx layout.Context, chats ChatList) (string, bool) {
	opened, activated := "", false
	for _, name := range []key.Name{key.NameReturn, key.NameEnter} {
		for {
			e, ok := gtx.Event(key.Filter{Focus: s.list.Focus(), Name: name})
			if !ok {
				break
			}
			ke, isKey := e.(key.Event)
			if !isKey || ke.State != key.Press {
				continue
			}
			if at := s.list.Selected(); at >= 0 && at < len(chats) {
				opened, activated = chats[at], true
			}
		}
	}
	return opened, activated
}

// post is where an answer goes: the live rail's is the message op, and a test's
// is a recorder.
func (s *railState) layout(
	gtx layout.Context,
	t themed,
	chats ChatList,
	current string,
	streaming map[string]bool,
	post func(gtx layout.Context, msg mvu.Message),
) layout.Dimensions {
	s.settle(chats, current)
	if name, ok := s.keys(gtx, chats); ok {
		post(gtx, SelectChat{Name: name})
	}
	// The rail is one focus target, so its own tag says which pill a row has.
	holds := gtx.Focused(s.list.Focus())
	dims := list.LayoutSelectableScrollbar(gtx, s.list, t.bar, list.AnchorFor(t.bar), chats,
		func(gtx layout.Context, name string, selected bool) layout.Dimensions {
			onCursor := holds && selected
			at := chatIndex(chats, name)
			open := func(gtx layout.Context) {
				s.list.Select(at)
				s.cursor = name
				// A row's target is a pointer gesture and takes no keyboard of its own, so the
				// click asks for the rail's.
				gtx.Execute(key.FocusCmd{Tag: s.list.Focus()})
				post(gtx, SelectChat{Name: name})
			}
			return ChatRow(gtx, t, name, name == current || onCursor, !onCursor, streaming[name],
				clickFor(s.rows, name), clickFor(s.rename, name), clickFor(s.remove, name), open, post)
		})
	s.record(chats)
	return dims
}

func postMessage(gtx layout.Context, msg mvu.Message) {
	mvu.MessageOp{Message: msg}.Add(gtx.Ops)
}

func SidebarPane(t themed, chats ChatList, current string, streaming map[string]bool, rail *railState, newChat *widget.Clickable, post func(layout.Context, mvu.Message)) shell.PaneColumn {
	return shell.PaneColumn{
		Marks: []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return paneNewChat(gtx, t, newChat, post)
			},
		},
		Rows: func(gtx layout.Context) layout.Dimensions {
			return rail.layout(gtx, t, chats, current, streaming, post)
		},
	}
}

// The edge is read from the buttons themselves: their size and spacing are the
// platform's, and a number written down here would drift with the next release
// of it. A render with no window behind it is told zero. It is a variable so
// that a test can state a measurement it has no window to take.
var windowButtonsEnd = desktop.LeadingInset

func IconButton(gtx layout.Context, click *widget.Clickable, size unit.Dp, draw func(gtx layout.Context, sizePx int)) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(sz, sz))
		draw(gtx, sz)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

func UndoBar(t themed, pending PendingDelete, undo *widget.Clickable) layout.Widget {
	if pending.Name == "" {
		return func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
	}
	p := t.palette
	display := strings.TrimSuffix(pending.Name, filepath.Ext(pending.Name))
	if len(display) > 0 {
		display = strings.ToUpper(display[:1]) + display[1:]
	}
	msg := "Deleted “" + display + "”"
	hint := "(Ctrl+Z)"
	if runtime.GOOS == "darwin" {
		hint = "(⌘Z)"
	}

	return func(gtx layout.Context) layout.Dimensions {
		for undo.Clicked(gtx) {
			mvu.MessageOp{Message: UndoDelete{}}.Add(gtx.Ops)
		}
		max := gtx.Constraints.Max

		inner := gtx
		inner.Constraints = layout.Constraints{Max: max}
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(12).Layout(inner, func(gtx layout.Context) layout.Dimensions {
			body, action, caption := t.typ.SmallSystemFont, t.typ.SmallSystemFont, t.typ.Caption1
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return typeset.Text(gtx, t.shaper, msg, body, vgcolor.Flatten(t.col.Label, p.Toast), 1)
				}),
				layout.Rigid(layout.Spacer{Width: 16}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return undo.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return typeset.Text(gtx, t.shaper, "Undo", action, p.Accent, 1)
					})
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return typeset.Text(gtx, t.shaper, hint, caption, vgcolor.Flatten(t.col.SecondaryLabel, p.Toast), 1)
				}),
			)
		})
		content := m.Stop()

		pos := image.Pt((max.X-dims.Size.X)/2, max.Y-dims.Size.Y-gtx.Dp(UndoBarMargin))
		defer op.Offset(pos).Push(gtx.Ops).Pop()
		bounds := image.Rectangle{Max: dims.Size}
		radius := gtx.Dp(UndoBarRadius)
		depth.Shadow(gtx, bounds, radius, t.col.FloatingShadow)
		FillRect(gtx, bounds, radius, p.Toast)
		content.Add(gtx.Ops)
		return layout.Dimensions{}
	}
}

// open is what a click on the row does; post is where the two marks' answers
// go. On the grey pill the row's marks keep the chrome's ordinary label: the
// grey stands a few of 255 off the rail, so what reads on the rail reads on
// the pill.
func ChatRow(gtx layout.Context, t themed, name string, selected, unemphasized, streaming bool, row, ren, del *gesture.Click, open func(gtx layout.Context), post func(gtx layout.Context, msg mvu.Message)) layout.Dimensions {
	p := t.palette

	// The row's marks sit over the row's own target, so both take the same press;
	// a mark's click suppresses the row's, which keeps deleting a conversation from
	// also opening it.
	iconClicked := false
	for {
		e, ok := del.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind != gesture.KindClick {
			continue
		}
		iconClicked = true
		post(gtx, DeleteChat{Name: name})
	}
	for {
		e, ok := ren.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind != gesture.KindClick {
			continue
		}
		iconClicked = true
		post(gtx, OpenRename{Name: name})
	}
	for {
		e, ok := row.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind != gesture.KindClick {
			continue
		}
		if !iconClicked && open != nil {
			open(gtx)
		}
	}

	displayName := strings.TrimSuffix(name, filepath.Ext(name))
	if len(displayName) > 0 {
		displayName = strings.ToUpper(displayName[:1]) + displayName[1:]
	}

	// The icons' input areas occlude the row's, so hovering an icon must still
	// count as hovering the row (else the icons would flicker away).
	hovered := row.Hovered() || del.Hovered() || ren.Hovered()
	textColor := p.Row
	if selected {
		textColor = p.RowActive
		if unemphasized {
			textColor = p.RowActiveUnfocused
		}
	}

	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(sidebar.RowHeight)))
	surface := p.Sidebar
	if selected {
		surface = p.RowSelected
		if unemphasized {
			surface = p.RowSelectedUnfocused
		}
	}
	gtx = typeset.WithFill(gtx, surface)
	{
		m := op.Record(gtx.Ops)
		symbolColor := p.RowSymbol
		if selected {
			symbolColor = textColor
		}
		symbol := op.Record(gtx.Ops)
		drawChatSymbol(gtx, t, symbolColor)
		symbolCall := symbol.Stop()
		dims := layout.Inset{Left: unit.Dp(sidebar.TitleInset), Right: unit.Dp(12)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						dims := typeset.Text(gtx, t.shaper, displayName, t.typ.SystemFont, textColor, 1)
						// Claim the full flex share so the icon sits at
						// the row's right edge, not after the text.
						dims.Size.X = gtx.Constraints.Max.X
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !streaming {
							return layout.Dimensions{}
						}
						dims := progress.Indicator(gtx, progress.Props{Platform: t.col, Fill: surface})
						dims.Size.X += gtx.Dp(6)
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						// The slots are always reserved so revealing the icons never shifts the
						// layout.
						iconSize := gtx.Dp(DeleteIconSize)
						gap := gtx.Dp(6)
						size := image.Pt(2*iconSize+gap, iconSize)
						gtx.Constraints = layout.Exact(size)
						if selected || hovered {
							editMark, removeMark := t.edit, t.remove
							if selected && !unemphasized {
								editMark, removeMark = t.editOn, t.removeOn
							}
							icon := gtx
							icon.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
							rowMark(icon, ren, editMark)
							defer op.Offset(image.Pt(iconSize+gap, 0)).Push(gtx.Ops).Pop()
							rowMark(icon, del, removeMark)
						}
						return layout.Dimensions{Size: size}
					}),
				)
			},
		)
		foreground := m.Stop()

		// patterns/sidebar draws the open conversation's pill, so this window paints
		// no selection of its own.
		if selected {
			sidebar.PaintSelection(gtx, dims.Size, t.col, unemphasized)
		}
		symbolCall.Add(gtx.Ops)
		foreground.Add(gtx.Ops)
		sidebar.RowTarget(gtx, row, dims.Size, name)
		return dims
	}
}

// The target is a gesture and not a clickable: the rail is one focus target,
// and a clickable here would put a Tab stop inside it.
func rowMark(gtx layout.Context, click *gesture.Click, draw layout.Widget) layout.Dimensions {
	dims := draw(gtx)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	semantic.EnabledOp(true).Add(gtx.Ops)
	click.Add(gtx.Ops)
	area.Pop()
	return dims
}

// The document mark: a conversation is one piece of content, the way a note
// is.
func drawChatSymbol(gtx layout.Context, t themed, fg color.NRGBA) {
	mark := vgicons.Mark(vgicons.Document)
	if mark == nil {
		return
	}
	// The mark fills the square the row keeps for it, which is what brings it
	// out at the platform's own weight beside the name.
	box := gtx.Dp(sidebar.SymbolBox)
	h := gtx.Dp(sidebar.RowHeight)
	defer op.Offset(image.Pt(gtx.Dp(sidebar.SymbolInset), (h-box)/2)).Push(gtx.Ops).Pop()
	mark(gtx, box, fg)
}

func avatarMark(p Palette) (layout.Widget, error) {
	return raster.Widget(ChatGPT, AvatarSize, AvatarSize, raster.WithColors(p.TurnText))
}

var ChatGPT = func() []byte {
	enc := &encode.Encoder{}
	dlog := enc
	gen := &generate.Generator{Destination: dlog}
	// The CReg array references this palette; an externally set palette overrides
	// its colours.
	pal := ivg.DefaultPalette
	pal[0] = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	pal[1] = color.RGBA{A: 0xff}
	gen.Reset(ivg.ViewBox{MinX: 0, MinY: 0, MaxX: 2406, MaxY: 2406}, pal)
	gen.SetCReg(0, true, ivg.PaletteIndexColor(0)) // CReg[0] => palette[0] (white) selected via adj 2
	gen.SetCReg(0, true, ivg.PaletteIndexColor(1)) // CReg[1] => palette[1] (black) selected via adj 1
	// CSel will now be set to 2
	adj := byte(2)
	gen.SetPathData("M1107.3 299.1c-198 0-373.9 127.3-435.2 315.3C544.8 640.6 434.9 720.2 370.5 833c-99.3 171.4-76.6 386.9 56.4 533.8-41.1 123.1-27 257.7 38.6 369.2 98.7 172 297.3 260.2 491.6 219.2 86.1 97 209.8 152.3 339.6 151.8 198 0 373.9-127.3 435.3-315.3 127.5-26.3 237.2-105.9 301-218.5 99.9-171.4 77.2-386.9-55.8-533.9v-.6c41.1-123.1 27-257.8-38.6-369.8-98.7-171.4-297.3-259.6-491-218.6-86.6-96.8-210.5-151.8-340.3-151.2zm0 117.5-.6.6c79.7 0 156.3 27.5 217.6 78.4-2.5 1.2-7.4 4.3-11 6.1L952.8 709.3c-18.4 10.4-29.4 30-29.4 51.4V1248l-155.1-89.4V755.8c-.1-187.1 151.6-338.9 339-339.2zm434.2 141.9c121.6-.2 234 64.5 294.7 169.8 39.2 68.6 53.9 148.8 40.4 226.5-2.5-1.8-7.3-4.3-10.4-6.1l-360.4-208.2c-18.4-10.4-41-10.4-59.4 0L1024 984.2V805.4L1372.7 604c51.3-29.7 109.5-45.4 168.8-45.5zM650 743.5v427.9c0 21.4 11 40.4 29.4 51.4l421.7 243-155.7 90L597.2 1355c-162-93.8-217.4-300.9-123.8-462.8C513.1 823.6 575.5 771 650 743.5zm807.9 106 348.8 200.8c162.5 93.7 217.6 300.6 123.8 462.8l.6.6c-39.8 68.6-102.4 121.2-176.5 148.2v-428c0-21.4-11-41-29.4-51.4l-422.3-243.7 155-89.3zM1201.7 997l177.8 102.8v205.1l-177.8 102.8-177.8-102.8v-205.1L1201.7 997zm279.5 161.6 155.1 89.4v402.2c0 187.3-152 339.2-339 339.2v-.6c-79.1 0-156.3-27.6-217-78.4 2.5-1.2 8-4.3 11-6.1l360.4-207.5c18.4-10.4 30-30 29.4-51.4l.1-486.8zM1380 1421.9v178.8l-348.8 200.8c-162.5 93.1-369.6 38-463.4-123.7h.6c-39.8-68-54-148.8-40.5-226.5 2.5 1.8 7.4 4.3 10.4 6.1l360.4 208.2c18.4 10.4 41 10.4 59.4 0l421.9-243.7z", adj)
	icon, err := enc.Bytes()
	if err != nil {
		panic(err)
	}
	return icon
}()

// A min above the max is pulled down to it, and the current width is pulled
// into the resulting range.
func ClampWidth(gtx layout.Context, low, high unit.Dp) layout.Constraints {
	if gtx.Constraints.Min.X < gtx.Dp(low) {
		gtx.Constraints.Min.X = gtx.Dp(low)
	}
	if gtx.Constraints.Max.X > gtx.Dp(high) {
		gtx.Constraints.Max.X = gtx.Dp(high)
	}
	if gtx.Constraints.Min.X > gtx.Constraints.Max.X {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	return gtx.Constraints
}

func FillRect(gtx layout.Context, r image.Rectangle, radius int, c color.NRGBA) {
	if radius == 0 {
		paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
	} else {
		paint.FillShape(gtx.Ops, c, clip.UniformRRect(r, radius).Op(gtx.Ops))
	}
}

func Material(ops *op.Ops, c color.NRGBA) op.CallOp {
	m := op.Record(ops)
	paint.ColorOp{Color: c}.Add(ops)
	return m.Stop()
}
