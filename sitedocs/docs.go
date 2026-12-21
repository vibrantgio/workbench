package main

import (
	"image/color"
	"os/exec"
	"runtime"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	complayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

const (
	// The blank the document keeps above its first block and below its last,
	// the padding on both sides of its text, and the blank the empty state keeps
	// from the pane edges (S6 = 24 dp).
	docsOuterInsetDp = 24
	// The window is wider than a comfortable measure, so the guide's line
	// length is capped; the capped blocks are centred in the column.
	docsMeasureDp = 720
)

// FromTokens leaves Highlight nil, so assigning these is the app's opt-in to
// syntax highlighting.
var (
	docsHighlightLight = highlight.New("github")
	docsHighlightDark  = highlight.New("github-dark")
)

// Every coverage the style carries is composited onto the content plane,
// the page's fill, which is what this column stands on.
//
// Mono and CodeSize are re-resolved from the theme's Code role: FromTokens
// defaults them from the Typography it is handed, and setting them here keeps
// that explicit at the call site.
func docsMarkdownStyle(p tokens.PlatformColors, typ tokens.Typography) markdown.Style {
	st := markdown.FromTokens(p, typ, p.ControlBackground)
	st.Mono = font.Typeface(typ.Code.Typeface)
	st.CodeSize = unit.Sp(typ.Code.Size)
	if isDarkColor(p.ControlBackground) {
		st.Highlight = docsHighlightDark
	} else {
		st.Highlight = docsHighlightLight
	}
	st.Text.OnLinkClick = func(_ layout.Context, url string) { openURL(url) }
	return st
}

func isDarkColor(c color.NRGBA) bool {
	luma := 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
	return luma < 128
}

// Non-http(s) destinations are ignored: the guide only carries web links.
func openURL(url string) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// The document is long-lived: scroll position and interaction state belong
// to it, so ScrollToBlock from an outline row moves the same reader rather
// than rebuilding the page.
//
// The blank above the first block and below the last is the document's own
// StartSpace and EndSpace, so it scrolls with the content instead of cutting
// a still strip out of the viewport.
//
// The bar is passed in rather than built here because it is the window's
// bar, which follows the setting read once where the window was composed.
// The document's own scrollbar entry point draws it, because the viewport
// being scrolled is the document's own list.
func drawGuideDoc(
	gtx layout.Context,
	doc *markdown.Document,
	shaper *text.Shaper,
	style markdown.Style,
	bar scrollbar.Style,
) layout.Dimensions {
	style.Measure = docsMeasureDp
	style.Gutter = docsOuterInsetDp
	style.StartSpace = docsOuterInsetDp
	style.EndSpace = docsOuterInsetDp
	return doc.LayoutScrollbar(gtx, shaper, style, bar, list.AnchorFor(bar))
}

// The system's own text is not here: it went to the log where the read
// failed.
//
// The group is held off the pane's edges by docsOuterInsetDp so a long
// location does not run into them; that inset is even on every side, so the
// centre it centres on is the column's own. The document's reading measure
// is not applied: an empty state is not content and stands on no measure.
func drawGuideUnavailable(
	gtx layout.Context,
	shaper *text.Shaper,
	c tokens.PlatformColors,
	typ tokens.Typography,
	bar scrollbar.Style,
	fail *guideFailure,
) layout.Dimensions {
	frame := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(shell.EmptyStateFrame(gtx, frame, bar))
	complayout.Inset(docsOuterInsetDp).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return shell.EmptyState(gtx, shaper, c, typ, pageFill(c), shell.EmptyStateProps{
			Line:        guideUnavailableLine,
			Description: guideUnavailableDescription(fail.Path),
		})
	})
	return layout.Dimensions{Size: frame}
}

func drawDocsUnavailable(gtx layout.Context, tok themeTokens, bar scrollbar.Style, fail *guideFailure) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return drawOutlineUnavailable(gtx, tok)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return drawGuideUnavailable(gtx, tok.shaper, tok.col, tok.typ, bar, fail)
		}),
	)
}

// The failure is read once at startup and does not change while the window
// is open, so nothing but the theme drives this stream.
func guideUnavailableObservable(th rx.Observable[theme.Theme], fail *guideFailure, bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	colObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] { return t.Platform })
	typObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Typography] { return t.Typography })
	return rx.Map(rx.CombineLatest2(colObs, typObs), func(t rx.Tuple2[tokens.PlatformColors, tokens.Typography]) layout.Widget {
		c, typ := t.First, t.Second
		tok := themeTokens{col: c, typ: typ, shaper: typ.Shaper()}
		bar := columnBar(c, bars)
		return func(gtx layout.Context) layout.Dimensions {
			return drawDocsUnavailable(gtx, tok, bar, fail)
		}
	})
}

// current is asked on each frame which match is current, for the scroll
// bar's track.
func guideDocObservable(
	th rx.Observable[theme.Theme],
	doc *markdown.Document,
	bars desktop.ScrollBarSetting,
	current func() int,
) rx.Observable[layout.Widget] {
	colObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] { return t.Platform })
	typObs := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.Typography] { return t.Typography })
	tokensObs := rx.CombineLatest2(colObs, typObs)
	return rx.Map(tokensObs, func(t rx.Tuple2[tokens.PlatformColors, tokens.Typography]) layout.Widget {
		typ := t.Second
		style := docsMarkdownStyle(t.First, typ)
		style.CodeScrollbar = scrollBarStyle(style.CodeScrollbar, bars)
		style.TableScrollbar = scrollBarStyle(style.TableScrollbar, bars)
		bar := columnBar(t.First, bars)
		shaper := typ.Shaper()
		return func(gtx layout.Context) layout.Dimensions {
			return drawGuideDoc(gtx, doc, shaper, style, track(bar, doc, current()))
		}
	})
}
