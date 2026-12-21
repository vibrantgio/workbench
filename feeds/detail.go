package main

import (
	"image"
	"image/color"
	"sync/atomic"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/patterns/tabs"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

const (
	tabReader = iota
	tabRaw
	tabComments
)

// The one leading edge for the headline, the byline, the tab strip's first
// title and the prose under it.
const detailPadDp = 16

// tabTitlePadDp equals the padding patterns/tabs lays either side of a tab's
// title, the spacing scale's S3. The strip stands outdented by it so that the
// first title lands on the column's inset.
var (
	tabTitlePadDp     = unit.Dp(tokens.Spacing.S3)
	tabStripOutdentDp = unit.Dp(detailPadDp) - tabTitlePadDp
)

// ok=false draws the column's empty state instead of a document.
type detailArticle struct {
	a  article
	ok bool
}

// bars is the window's Show scroll bars setting, which the column's bar is
// built from.
func detailPane(
	th rx.Observable[theme.Theme],
	selectedArticleObs rx.Observable[ArticleID],
	selectedTabObs rx.Observable[int],
	bars desktop.ScrollBarSetting,
) rx.Observable[layout.Widget] {
	// The static tab Content closures and the header run outside any rx.Defer
	// scope, so they read the tokens through this mirror.
	loadTokens := mirrorTokens(th)

	// patterns/tabs captures each Tab.Content layout.Widget at construction, so
	// the closures read the article from this cell. The cell is stored before the
	// emitted layout.Widget can be laid out, so a frame never renders a stale
	// article.
	var articleCell atomic.Value
	articleCell.Store(detailArticle{})
	loadArticle := func() detailArticle { return articleCell.Load().(detailArticle) }

	tabsObs := tabs.Tabs(th, tabs.Props{
		Tabs: []tabs.Tab{
			{Title: "Reader", Content: readerTab(loadTokens, loadArticle, bars)},
			{Title: "Raw", Content: rawTab(loadTokens, loadArticle, bars)},
			{Title: "Comments", Content: commentsTab(loadTokens, bars)},
		},
		Selected: selectedTabObs,
		OnSelect: func(gtx layout.Context, idx int) {
			mvu.MessageOp{Message: SelectTab{Idx: idx}}.Add(gtx.Ops)
		},
		// The strip has no fill of its own: it stands on the fill this
		// column paints, which drawDetail states below.
		Fill: detailFill,
	})

	return rx.Map(
		rx.CombineLatest2(tabsObs, selectedArticleObs),
		func(t rx.Tuple2[layout.Widget, ArticleID]) layout.Widget {
			a, ok := articleByID(t.Second)
			articleCell.Store(detailArticle{a: a, ok: ok})
			tabsW := t.First
			return func(gtx layout.Context) layout.Dimensions {
				return drawDetail(gtx, loadTokens(), bars, loadArticle(), tabsW)
			}
		},
	)
}

// The strip's box runs to the column's trailing edge, so the region under it
// does too and its bar is at that edge. The column paints its own fill first,
// so the document is legible wherever it is laid out.
func drawDetail(
	gtx layout.Context,
	tok themeTokens,
	bars desktop.ScrollBarSetting,
	sel detailArticle,
	tabsW layout.Widget,
) layout.Dimensions {
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, tok.col.ControlBackground, clip.Rect{Max: size}.Op())
	gtx = typeset.WithFill(gtx, tok.col.ControlBackground)
	if !sel.ok {
		return detailEmptyState(gtx, tok, detailBar(tok, bars), "No Article Selected")
	}
	// The parts are inset one by one, because the tab strip's cell padding stands
	// its first title further in than its box: the strip takes the column's inset
	// less that padding.
	column := layout.Inset{Left: unit.Dp(detailPadDp), Right: unit.Dp(detailPadDp)}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(layout.Spacer{Height: unit.Dp(detailPadDp)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return column.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return typeset.Text(gtx, tok.shaper, sel.a.Title, tok.typ.Title1,
					vgcolor.Flatten(tok.col.Label, tok.col.ControlBackground), 1)
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return column.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				meta := sel.a.Author + " · " + sel.a.Published.Format("Jan 2 2006")
				return typeset.Text(gtx, tok.shaper, meta, tok.typ.Subheadline,
					vgcolor.Flatten(tok.col.SecondaryLabel, tok.col.ControlBackground), 1)
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: tabStripOutdentDp}.Layout(gtx, tabsW)
		}),
	)
	return layout.Dimensions{Size: size}
}

func detailEmptyState(gtx layout.Context, tok themeTokens, bar scrollbar.Style, msg string) layout.Dimensions {
	row := gtx.Constraints.Max
	toolbar := gtx.Dp(unit.Dp(shell.ToolbarDepth))
	full := gtx
	full.Constraints = layout.Exact(shell.EmptyStateFrame(gtx, image.Pt(row.X, row.Y+toolbar), bar))
	defer op.Offset(image.Pt(0, -toolbar)).Push(gtx.Ops).Pop()
	shell.EmptyState(full, tok.shaper, tok.col, tok.typ, tok.col.ControlBackground,
		shell.EmptyStateProps{Line: msg})
	return layout.Dimensions{Size: row}
}

// Everything laid out in the content column stands on this fill, the tab
// strip included.
func detailFill(c tokens.PlatformColors) color.NRGBA { return c.ControlBackground }

func detailBar(tok themeTokens, bars desktop.ScrollBarSetting) scrollbar.Style {
	return scrollBarStyle(scrollbar.FromTokens(tok.col, tok.col.ControlBackground), bars)
}

// The leading inset is the column's inset less the strip's outdent, so the
// prose lands on the headline's leading edge. The inset is inside the region,
// so it scrolls with the content.
func tabPaneInset() layout.Inset {
	return layout.Inset{
		Top:    unit.Dp(detailPadDp),
		Bottom: unit.Dp(detailPadDp),
		Left:   tabTitlePadDp,
		Right:  unit.Dp(detailPadDp),
	}
}

// content's height is its own, so a tab taller than the region scrolls to its
// last line.
func scrollingTab(gtx layout.Context, bar scrollbar.Style, scroll *list.State, content layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	list.LayoutScrollbar(gtx, scroll, bar, list.AnchorFor(bar), []struct{}{{}},
		func(gtx layout.Context, _ struct{}) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return tabPaneInset().Layout(gtx, content)
		})
	return layout.Dimensions{Size: size}
}

func readerTab(loadTokens func() themeTokens, loadArticle func() detailArticle, bars desktop.ScrollBarSetting) layout.Widget {
	return bodyTab(loadTokens, loadArticle, bars, func(typ tokens.Typography) tokens.TextStyle {
		return typ.Body
	})
}

func rawTab(loadTokens func() themeTokens, loadArticle func() detailArticle, bars desktop.ScrollBarSetting) layout.Widget {
	return bodyTab(loadTokens, loadArticle, bars, func(typ tokens.Typography) tokens.TextStyle {
		return typ.Code
	})
}

// Each tab keeps its own scroll position, and a newly chosen article opens at
// its first line.
func bodyTab(loadTokens func() themeTokens, loadArticle func() detailArticle, bars desktop.ScrollBarSetting, pick func(tokens.Typography) tokens.TextStyle) layout.Widget {
	scroll := list.NewState()
	var shown ArticleID
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		tok := loadTokens()
		sel := loadArticle()
		if !sel.ok {
			return layout.Dimensions{Size: size}
		}
		if sel.a.ID != shown {
			shown = sel.a.ID
			scroll.ScrollToStart()
		}
		return drawBody(gtx, tok, detailBar(tok, bars), scroll, sel.a, pick(tok.typ))
	}
}

func drawBody(gtx layout.Context, tok themeTokens, bar scrollbar.Style, scroll *list.State, a article, style tokens.TextStyle) layout.Dimensions {
	return scrollingTab(gtx, bar, scroll, func(gtx layout.Context) layout.Dimensions {
		return drawWrappedText(gtx, tok.shaper, hardCodedBody(a), style,
			vgcolor.Flatten(tok.col.Label, tok.col.ControlBackground))
	})
}

func commentsTab(loadTokens func() themeTokens, bars desktop.ScrollBarSetting) layout.Widget {
	comments := hardCodedComments()
	scroll := list.NewState()
	return func(gtx layout.Context) layout.Dimensions {
		tok := loadTokens()
		return scrollingTab(gtx, detailBar(tok, bars), scroll, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 2*len(comments))
			for _, c := range comments {
				c := c
				children = append(children,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return typeset.Text(gtx, tok.shaper, c.Author, tok.typ.Headline,
							vgcolor.Flatten(tok.col.Label, tok.col.ControlBackground), 1)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return drawWrappedText(gtx, tok.shaper, c.Text, tok.typ.Callout,
							vgcolor.Flatten(tok.col.SecondaryLabel, tok.col.ControlBackground))
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
}

// The minimum is relaxed first, so the result is the text's own size rather
// than the slot it was offered.
func drawWrappedText(
	gtx layout.Context,
	shaper *text.Shaper,
	msg string,
	style tokens.TextStyle,
	c color.NRGBA,
) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return typeset.Text(gtx, shaper, msg, style, c, 0)
}
