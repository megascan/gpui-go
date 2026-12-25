package ui

import "github.com/megascan/gpui-go"

var (
	defaultFocusRingOuter = gpui.Rgb(0x0f3d8c).ToHsla()
	defaultFocusRingInner = gpui.White()
)

// DefaultFocusRing applies the default high-contrast two-color keyboard focus
// ring (WCAG G195 / C40 / C45: 2px outer deep blue #0f3d8c and 2px inner white
// halo) to style using outside-clipped box shadows that do not shift layout.
// Custom focusable elements can pass DefaultFocusRing to FocusVisible to match
// the built-in ui primitives.
func DefaultFocusRing(style *gpui.StyleRefinement) *gpui.StyleRefinement {
	var s gpui.Styled[*gpui.StyleRefinement]
	gpui.BindStyled(&s, style)
	return s.Shadow([]gpui.BoxShadow{
		gpui.NewBoxShadow(gpui.Px(0), gpui.Px(0), defaultFocusRingOuter).
			SpreadRadius(gpui.Px(4)).
			ClipOutside(),
		gpui.NewBoxShadow(gpui.Px(0), gpui.Px(0), defaultFocusRingInner).
			SpreadRadius(gpui.Px(2)).
			ClipOutside(),
	})
}

func applyDefaultFocusRing(el *gpui.Stateful[*gpui.Div]) *gpui.Stateful[*gpui.Div] {
	return el.FocusVisible(DefaultFocusRing)
}
