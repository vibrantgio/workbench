package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/reactivego/rx"

	complayout "github.com/vibrantgio/components/layout"
	"github.com/vibrantgio/components/list"
	"github.com/vibrantgio/components/scrollbar"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/feature"
	"github.com/vibrantgio/patterns/hero"
	"github.com/vibrantgio/patterns/pricing"
	"github.com/vibrantgio/patterns/testimonial"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// Pricing sits between the feature row and the testimonials, so
// afterFeaturesGapDp and afterPricingGapDp are what separate those two bands.
const (
	sectionGapDp       float32 = 24
	afterFeaturesGapDp float32 = 40
	afterPricingGapDp  float32 = 48
	pageBottomInsetDp  float32 = 24
)

func gapAfter(i int) float32 {
	switch i {
	case 1:
		return afterFeaturesGapDp
	case 2:
		return afterPricingGapDp
	default:
		return sectionGapDp
	}
}

const contentMaxWidthDp = 1100

// The list holds hero, features, pricing, testimonials.
const pricingSection = 2

// The move takes effect on the next layout, and the click's release is the
// last event there is, so without the request for a frame the page would stand
// still until something else caused a frame. A scroll position is not state
// the model holds, so the request is the window's rather than a message.
func scrollToSection(state *list.State, section int) func(layout.Context) {
	return func(gtx layout.Context) {
		state.ScrollTo(section)
		gtx.Execute(op.InvalidateCmd{})
	}
}

// modelObs is combined in so that a field the page later reads arrives
// without rewiring, though today the model has none.
func pageLayer(th rx.Observable[theme.Theme], modelObs rx.Observable[Model], bars desktop.ScrollBarSetting) rx.Observable[layout.Widget] {
	return rx.Defer(func() rx.Observable[layout.Widget] {
		state := list.NewState()
		seePlans := scrollToSection(state, pricingSection)
		sections := rx.Map(
			rx.CombineLatest4(
				hero.Hero(th, heroContent(seePlans)),
				feature.Feature(th, featureContent()),
				pricing.Pricing(th, pricingContent()),
				testimonial.Testimonial(th, testimonialContent()),
			),
			func(n rx.Tuple4[layout.Widget, layout.Widget, layout.Widget, layout.Widget]) []layout.Widget {
				return []layout.Widget{n.First, n.Second, n.Third, n.Fourth}
			},
		)
		colors := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[tokens.PlatformColors] {
			return t.Platform
		})
		return rx.Map(rx.CombineLatest3(sections, modelObs, colors),
			func(next rx.Tuple3[[]layout.Widget, Model, tokens.PlatformColors]) layout.Widget {
				return scrollingPage(next.First, state, next.Third, bars)
			})
	})
}

// The setting is read once where the window is composed, so no frame asks
// the platform and no still render depends on the machine it runs on.
func scrollBarStyle(s scrollbar.Style, bars desktop.ScrollBarSetting) scrollbar.Style {
	if bars == desktop.ScrollBarsAlways {
		return s.Always()
	}
	return s
}

// A fading bar lies over the trailing edge and takes no lane, so the column
// does not move when the bar appears. The window's plane and the wireframe
// field are in layers behind this one, so the page does not paint a fill of
// its own.
func scrollingPage(sections []layout.Widget, state *list.State, colors tokens.PlatformColors, bars desktop.ScrollBarSetting) layout.Widget {
	children := make([]layout.Widget, 0, len(sections)+1)
	for i, s := range sections {
		if i < len(sections)-1 {
			children = append(children, stackSection(s, complayout.VSpacer(gapAfter(i))))
		} else {
			children = append(children, stackSection(s, complayout.VSpacer(pageBottomInsetDp)))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		if len(children) == 0 {
			return layout.Dimensions{Size: size}
		}
		bar := scrollBarStyle(scrollbar.FromTokens(colors, colors.WindowBackground), bars)
		list.LayoutScrollbar(gtx, state, bar, list.AnchorFor(bar), children,
			func(gtx layout.Context, w layout.Widget) layout.Dimensions {
				rowsW := gtx.Constraints.Max.X
				contentW := rowsW
				if px := gtx.Dp(contentMaxWidthDp); px > 0 && px < contentW {
					contentW = px
				}
				margin := (rowsW - contentW) / 2
				if margin == 0 {
					return w(gtx)
				}
				cgtx := gtx
				cgtx.Constraints.Min.X = contentW
				cgtx.Constraints.Max.X = contentW
				off := op.Offset(image.Pt(margin, 0)).Push(gtx.Ops)
				dims := w(cgtx)
				off.Pop()
				return layout.Dimensions{
					Size:     image.Pt(rowsW, dims.Size.Y),
					Baseline: dims.Baseline,
				}
			})
		return layout.Dimensions{Size: size}
	}
}

func stackSection(w, gap layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(w),
			layout.Rigid(gap),
		)
	}
}

// All four sections use several type roles each, so each takes the whole
// Typography rather than a single style. Hero and pricing size controls, so
// they also take the Density.
func renderLanding(
	shaper *text.Shaper,
	hp hero.Props,
	fp feature.Props,
	pp pricing.Props,
	tp testimonial.Props,
	colors tokens.PlatformColors,
	sp tokens.SpacingScale,
	rad tokens.RadiusScale,
	typo tokens.Typography,
	d tokens.Density,
) layout.Widget {
	sections := []layout.Widget{
		hero.Render(shaper, hp, colors, sp, rad, typo, d),
		feature.Render(shaper, fp, colors, sp, typo),
		pricing.Render(shaper, pp, colors, sp, rad, typo, d),
		testimonial.Render(shaper, tp, colors, sp, rad, typo),
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(sections))
		for i, s := range sections {
			if i > 0 {
				children = append(children, layout.Rigid(complayout.VSpacer(gapAfter(i-1))))
			}
			children = append(children, layout.Rigid(s))
		}
		children = append(children, layout.Rigid(complayout.VSpacer(pageBottomInsetDp)))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}
