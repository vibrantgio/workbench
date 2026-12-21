package main

import (
	"image"
	"strings"
	"sync/atomic"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/backdrop"
	"github.com/vibrantgio/components/alert"
	"github.com/vibrantgio/components/attachment"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/composite"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/components/input"
	"github.com/vibrantgio/components/pointershape"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/components/toast"
	"github.com/vibrantgio/components/tooltip"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/dialog"
	"github.com/vibrantgio/patterns/group"
	"github.com/vibrantgio/patterns/notifications"
	"github.com/vibrantgio/patterns/popover"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/table"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

// The app builds no shaper of its own, so the typeface comes from the
// theme's cached Typography shaper.
type themeTokens struct {
	col    tokens.PlatformColors
	typ    tokens.Typography
	den    tokens.Density
	shaper *text.Shaper
}

// A control takes this sink as a parameter, so that a test can drive the very
// control the window lays out and read back what it posted.
func postMessage(gtx layout.Context, msg mvu.Message) {
	mvu.MessageOp{Message: msg}.Add(gtx.Ops)
}

// Closures that run outside any rx scope read the tokens through this loader:
// static component slots, table cell closures and toolbar titles.
func mirrorTokens(th rx.Observable[theme.Theme]) func() themeTokens {
	var cell atomic.Value
	cell.Store(themeTokens{
		col:    tokens.PlatformLight,
		typ:    tokens.DefaultTypography,
		den:    tokens.Comfortable,
		shaper: tokens.DefaultTypography.Shaper(),
	})
	colorObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] { return t.Platform })
	typObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Typography] { return t.Typography })
	denObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Density] { return t.Density })
	_ = rx.CombineLatest3(colorObs, typObs, denObs).Subscribe(rx.GoroutineContext(), func(t rx.Tuple3[tokens.PlatformColors, tokens.Typography, tokens.Density], _ error, done bool) {
		if !done {
			typ := t.Second
			cell.Store(themeTokens{col: t.First, typ: typ, den: t.Third, shaper: typ.Shaper()})
		}
	})
	return func() themeTokens { return cell.Load().(themeTokens) }
}

// A nil widths opens the window on the defaults and sends no arrangement,
// which a still render needs.
func buildLayers(modelObs rx.Observable[Model], widths *shell.ArrangementMemory, bars desktop.ScrollBarSetting) func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
	return func(th rx.Observable[theme.Theme]) []rx.Observable[layout.Widget] {
		return []rx.Observable[layout.Widget]{
			backdropLayer(th),
			feedsShellLayer(th, modelObs, widths, bars),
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

// The fill goes through the shared `backdrop.Widget` rather than a hand-rolled
// paint.FillShape, so the name is read in one place.
func backdropLayer(th rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
	return rx.Map(
		rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
			return t.Platform
		}),
		func(c tokens.PlatformColors) layout.Widget {
			return backdrop.Widget(c.WindowBackground)
		},
	)
}

// The arrangement takes its slots as static layout.Widget values, so each live
// stream is folded onto the rail-driving observable and read from an atomic
// cell at frame time. State held outside the layer chain would leave a click
// unpainted until the next unrelated input event.
func feedsShellLayer(
	th rx.Observable[theme.Theme],
	modelObs rx.Observable[Model],
	widths *shell.ArrangementMemory,
	bars desktop.ScrollBarSetting,
) rx.Observable[layout.Widget] {
	// The arbiters have no synchronisation, so they are safe only at the scope
	// they are created at: theme/window calls the build function once per window,
	// and this layer is composed exactly once inside it. A second arbitrable layer would have
	// to take them as parameters, because it would be composed beside this one.
	popArb := popover.NewArbiter()
	tipArb := tooltip.NewArbiter()
	dialogArb := dialog.NewArbiter()

	// The derivations are cold: every subscription reads the model in force the
	// moment it attaches.
	openSectionsObs := rx.Map(modelObs, func(m Model) map[int]bool { return m.openSections })
	feedsObs := rx.Map(modelObs, func(m Model) []feedGroup { return m.feeds })
	selectedFeedObs := rx.Map(modelObs, func(m Model) FeedID { return m.selectedFeed })
	currentPageObs := rx.Map(modelObs, func(m Model) int { return m.currentPage })
	sortObs := rx.Map(modelObs, func(m Model) table.Sort { return m.sort })
	selectedArticleObs := rx.Map(modelObs, func(m Model) ArticleID { return m.selectedArticle })
	selectedTabObs := rx.Map(modelObs, func(m Model) int { return m.selectedTab })
	shareOpenObs := rx.Map(modelObs, func(m Model) bool { return m.shareOpen })
	confirmDeleteObs := rx.Map(modelObs, func(m Model) FeedID { return m.confirmDelete })
	addFeedOpenObs := rx.Map(modelObs, func(m Model) bool { return m.addFeedOpen })
	addFeedErrorObs := rx.Map(modelObs, func(m Model) bool { return m.addFeedError })
	prefsOpenObs := rx.Map(modelObs, func(m Model) bool { return m.prefsOpen })
	rowsPerPageObs := rx.Map(modelObs, func(m Model) int { return m.rowsPerPage })
	unreadOnlyObs := rx.Map(modelObs, func(m Model) bool { return m.unreadOnly })
	notesObs := rx.Map(modelObs, func(m Model) []notifications.Notification { return m.notes.Items() })
	queryObs := rx.Map(modelObs, func(m Model) string { return m.query })

	articlesObs := articlesMain(th, selectedFeedObs, selectedArticleObs, currentPageObs, sortObs, rowsPerPageObs, unreadOnlyObs, queryObs, tipArb, bars)
	searchFieldObs := articlesSearch(th, postMessage)
	detailObs := detailPane(th, selectedArticleObs, selectedTabObs, bars)
	shareObs := sharePopover(th, shareOpenObs, popArb, postMessage)
	dialogObs := addFeedDialog(th, addFeedOpenObs, addFeedErrorObs, dialogArb)
	prefsObs := preferencesPane(th, prefsOpenObs, rowsPerPageObs, unreadOnlyObs, dialogArb)
	notesColumnObs := notifications.Column(th, notifications.Props{Position: notifications.TopRight, Notifications: notesObs})

	// Where the menu bar carries the same chord, the bar answers it first and
	// these key areas never fire. Away from macOS the bar is inert and these key
	// areas are the only route.
	chords := ChordAreas(postMessage)

	frame := newWindowFrame(widths)

	loadFrameTok := mirrorTokens(th)

	sidebarObs := feedsSidebar(th, openSectionsObs, feedsObs, selectedFeedObs, confirmDeleteObs, popArb, postMessage, bars)

	// The slots are folded onto one stream so a model change re-emits the whole
	// composition, which is the same-frame repaint.
	slotsObs := rx.Map(
		rx.CombineLatest5(sidebarObs, articlesObs, detailObs, searchFieldObs, shareObs),
		func(n rx.Tuple5[layout.Widget, articleSlots, layout.Widget, layout.Widget, layout.Widget]) frameSlots {
			return frameSlots{
				Rail:   n.First,
				Rows:   n.Second.Rows,
				Pager:  n.Second.Pager,
				Main:   n.Third,
				Search: n.Fourth,
				Share:  n.Fifth,
			}
		},
	)

	shellObs := rx.Map(
		rx.CombineLatest2(slotsObs, modelObs),
		func(n rx.Tuple2[frameSlots, Model]) layout.Widget {
			slots, model := n.First, n.Second
			return func(gtx layout.Context) layout.Dimensions {
				return frame.layout(gtx, model, loadFrameTok(), slots)
			}
		},
	)

	// The dialogs and the toast stack are folded onto the shell stream rather than
	// becoming a third buildLayers layer. Every model change still re-emits this
	// stream, which drives the same-frame repaint.
	//
	// The accelerators' key areas go first, at the bottom of the hit stack: a key
	// area occludes pointer events, so it must never sit over the content, and an
	// open dialog's scrim should shadow it the way it shadows the rest of the app.
	return rx.Map(
		rx.CombineLatest4(shellObs, dialogObs, prefsObs, notesColumnObs),
		func(n rx.Tuple4[layout.Widget, layout.Widget, layout.Widget, layout.Widget]) layout.Widget {
			shellW, dialogW, prefsW, toastW := n.First, n.Second, n.Third, n.Fourth
			return func(gtx layout.Context) layout.Dimensions {
				// Each layer between here and a tooltip moves the available room by the
				// offset it places its child at.
				gtx = shell.WithAvailableRoom(gtx, image.Rectangle{Max: gtx.Constraints.Max})
				// Declared before anything is offset, so a dialog's scrim
				// composites over the frame beneath it rather than
				// blending with it.
				gtx = composite.WithFrame(gtx)
				for _, area := range chords {
					area(gtx)
				}
				// The pane's strip and the toolbar's two shares claim the window's drag over
				// every run of themselves that holds no control. A toolbar under the
				// full-size-content treatment has to do that once the native title bar is gone.
				dims := shellW(gtx)
				if dialogW != nil {
					dialogW(gtx)
				}
				if prefsW != nil {
					prefsW(gtx)
				}
				if toastW != nil {
					toastW(gtx)
				}
				return dims
			}
		},
	)
}

var shareDestinations = []string{"Copy link", "Email", "Mastodon"}

const (
	shareRowHDp  = 28
	shareListWDp = 120
)

// post is a parameter so a test can drive the very button the window lays out
// and read back what it posted.
func sharePopover(
	th rx.Observable[theme.Theme],
	shareOpenObs rx.Observable[bool],
	popArb *popover.Arbiter,
	post func(gtx layout.Context, msg mvu.Message),
) rx.Observable[layout.Widget] {
	loadTok := mirrorTokens(th)

	var anchorClick widget.Clickable
	anchor := func(gtx layout.Context) layout.Dimensions {
		s := loadTok()
		if anchorClick.Clicked(gtx) {
			post(gtx, ToggleShare{})
		}
		return shell.ToolbarControl(gtx, s.col, tokens.Radius, s.den,
			&anchorClick, icons.Mark(icons.SquareAndArrowUp), "Share", false)
	}

	destClicks := make([]widget.Clickable, len(shareDestinations))
	content := func(gtx layout.Context) layout.Dimensions {
		s := loadTok()
		rowH := gtx.Dp(unit.Dp(shareRowHDp))
		listW := gtx.Dp(unit.Dp(shareListWDp))
		for i, dest := range shareDestinations {
			if destClicks[i].Clicked(gtx) {
				// Sharing is out of scope, so a destination click only dismisses the
				// popover.
				post(gtx, CloseShare{})
			}
			off := op.Offset(image.Pt(0, i*rowH)).Push(gtx.Ops)
			rowGtx := gtx
			rowGtx.Constraints = layout.Exact(image.Pt(listW, rowH))
			dest := dest
			destClicks[i].Layout(rowGtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(dest).Add(gtx.Ops)
				semantic.EnabledOp(true).Add(gtx.Ops)
				pointershape.OverSize(gtx.Ops, image.Pt(listW, rowH), pointer.CursorPointer)
				return typeset.Text(gtx, s.shaper, dest, s.typ.SystemFont,
					vgcolor.Flatten(s.col.Label, s.col.WindowBackground), 1)
			})
			off.Pop()
		}
		return layout.Dimensions{Size: image.Pt(listW, rowH*len(shareDestinations))}
	}

	return popover.Popover(th, popover.Props{
		Open:      shareOpenObs,
		Arbiter:   popArb,
		Anchor:    anchor,
		Content:   content,
		Placement: popover.Bottom,
		// The anchor stands at the trailing end of the room the toolbar
		// leaves it, where the share's own reservation in the toolbar is.
		Align:         popover.AlignTrailing,
		AvailableRoom: attachment.AvailableRoom,
		OnDismiss: func(gtx layout.Context) {
			post(gtx, CloseShare{})
		},
	})
}

// The alert, shown only on an empty submit, gets its own band above the field.
const (
	addFeedFieldHDp = 48
	addFeedBtnHDp   = 48
	addFeedAlertHDp = 56
	addFeedGapDp    = 12
)

// The textfield is uncontrolled and the submit is a button, not Enter, so the
// button has no handle to clear the editor. The latest text is mirrored into
// urlCell via OnChange, and the reducer cannot clear the visible field.
func addFeedDialog(
	th rx.Observable[theme.Theme],
	addFeedOpenObs rx.Observable[bool],
	addFeedErrorObs rx.Observable[bool],
	dialogArb *dialog.Arbiter,
) rx.Observable[layout.Widget] {
	var urlCell atomic.Value
	urlCell.Store("")

	// The field is the body's first focusable, so the dialog opens with the
	// keyboard on it.
	var fieldTag atomic.Value

	field := input.TextField(th, input.TextFieldProps{
		Placeholder: "https://example.com/feed.xml",
		Description: "Feed URL",
		// Surface is left unsaid: a dialog's plane is WindowBackground, which is what
		// the field falls back to.
		FocusTag: func(tag event.Tag) { fieldTag.Store(tag) },
		OnChange: func(_ layout.Context, txt string) {
			urlCell.Store(txt)
		},
	})

	var submitClick widget.Clickable
	submit := button.Button(th, button.Props{
		Title:     "Add",
		Clickable: &submitClick,
		OnClick: func(gtx layout.Context) {
			url, _ := urlCell.Load().(string)
			if strings.TrimSpace(url) != "" {
				// The toast is a second message off the same click, which the reducer queues.
				// Empty submit raises no toast: the reducer raises the dialog alert instead.
				notifications.Notify(gtx, toast.Success, "Feed added")
			}
			mvu.MessageOp{Message: SubmitFeed{URL: url}}.Add(gtx.Ops)
		},
	})

	alertObs := alert.Alert(th, alert.Props{
		Status: alert.Error,
		Title:  "Feed URL required",
	})

	var fieldCell, submitCell, alertCell atomic.Value
	cellSlot := func(c *atomic.Value) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if w, ok := c.Load().(layout.Widget); ok && w != nil {
				return w(gtx)
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}

	var errorCell atomic.Bool
	_ = addFeedErrorObs.Subscribe(rx.GoroutineContext(), func(v bool, _ error, done bool) {
		if !done {
			errorCell.Store(v)
		}
	})

	groupBody := func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		gap := gtx.Dp(unit.Dp(addFeedGapDp))
		fieldH := gtx.Dp(unit.Dp(addFeedFieldHDp))
		btnH := gtx.Dp(unit.Dp(addFeedBtnHDp))
		alertH := gtx.Dp(unit.Dp(addFeedAlertHDp))
		y := 0
		if errorCell.Load() {
			stk := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			ag := gtx
			ag.Constraints = layout.Exact(image.Pt(w, alertH))
			cellSlot(&alertCell)(ag)
			stk.Pop()
			y += alertH + gap
		}
		fStk := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		fg := gtx
		fg.Constraints = layout.Exact(image.Pt(w, fieldH))
		cellSlot(&fieldCell)(fg)
		fStk.Pop()
		y += fieldH + gap

		bStk := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		bg := gtx
		bg.Constraints = layout.Exact(image.Pt(w, btnH))
		cellSlot(&submitCell)(bg)
		bStk.Pop()
		y += btnH
		return layout.Dimensions{Size: image.Pt(w, y)}
	}

	groupObs := group.Group(th, group.Props{
		Content: []layout.Widget{groupBody},
	})
	var groupCell atomic.Value
	dialogBody := func(gtx layout.Context) layout.Dimensions {
		if w, ok := groupCell.Load().(layout.Widget); ok && w != nil {
			return w(gtx)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	dialogObs := dialog.Dialog(th, dialog.Props{
		Open:    addFeedOpenObs,
		Title:   "Add feed",
		Body:    dialogBody,
		Arbiter: dialogArb,
		OnClose: func(gtx layout.Context) {
			mvu.MessageOp{Message: CloseAddFeed{}}.Add(gtx.Ops)
		},
		// The field is first so that a reader can type a feed's address the moment
		// the dialog is up.
		DynamicFocusTags: func() []event.Tag {
			var tags []event.Tag
			if tag, ok := fieldTag.Load().(event.Tag); ok && tag != nil {
				tags = append(tags, tag)
			}
			return append(tags, &submitClick)
		},
	})

	// Every live component stream is folded into the dialog stream so the dialog
	// re-emits when any of them re-emits.
	return rx.Map(
		rx.CombineLatest5(dialogObs, groupObs, field, submit, alertObs),
		func(n rx.Tuple5[layout.Widget, layout.Widget, layout.Widget, layout.Widget, layout.Widget]) layout.Widget {
			groupCell.Store(n.Second)
			fieldCell.Store(n.Third)
			submitCell.Store(n.Fourth)
			alertCell.Store(n.Fifth)
			return n.First
		},
	)
}
