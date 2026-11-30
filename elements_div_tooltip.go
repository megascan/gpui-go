package gpui

import (
	"time"
	"weak"

	"github.com/megascan/gpui-go/scheduler"
)

// TooltipPlacement is where a tooltip is placed relative to its element (D-TOOLTIPOPTS).
type TooltipPlacement uint8

const (
	// TooltipPlacementCursor places the tooltip just below and right of the mouse, as upstream.
	TooltipPlacementCursor TooltipPlacement = iota
	// TooltipPlacementBelow centres the tooltip below the element, flipped above when it does not
	// fit, and keeps it inside the window inset by the margin.
	TooltipPlacementBelow
	// TooltipPlacementAbove centres the tooltip above the element, flipped below when it does not
	// fit, and keeps it inside the window inset by the margin.
	TooltipPlacementAbove
)

// TooltipOptions extends Tooltip and HoverableTooltip beyond upstream's hover-only tooltip at the
// cursor (D-TOOLTIPOPTS). The zero value is upstream's behaviour.
type TooltipOptions struct {
	// ShowDelay is the hover delay before the tooltip shows; None keeps the element's
	// TooltipShowDelay, or 500ms.
	ShowDelay Option[time.Duration]
	// ShowOnFocus shows the tooltip at once while the element's tracked focus handle is focused by
	// the keyboard (focus-visible). It needs TrackFocus or Focusable on the element.
	ShowOnFocus bool
	// DismissOnEscape hides a visible tooltip on Escape and consumes the key. A dismissed tooltip
	// stays hidden until the element is neither hovered nor focused.
	DismissOnEscape bool
	// Placement places the tooltip; a tooltip opened by focus with TooltipPlacementCursor is
	// placed below the element.
	Placement TooltipPlacement
	// Gap is the space between the element and an anchored tooltip.
	Gap Pixels
	// WindowMargin is the minimum distance between an anchored tooltip and the window edges.
	WindowMargin Pixels
	// Grace shows a hovered tooltip without delay when another tooltip of the window was visible
	// within this duration, so moving along a toolbar re-shows at once.
	Grace time.Duration
}

// AnchoredTooltipOptions returns options for an accessible tooltip: shown on hover after the
// default delay and at once on keyboard focus, dismissed with Escape, centred below the element
// with a 6px gap, kept 8px inside the window, and re-shown at once within 300ms of another one.
func AnchoredTooltipOptions() TooltipOptions {
	return TooltipOptions{
		ShowDelay:       None[time.Duration](),
		ShowOnFocus:     true,
		DismissOnEscape: true,
		Placement:       TooltipPlacementBelow,
		Gap:             Px(6),
		WindowMargin:    Px(8),
		Grace:           300 * time.Millisecond,
	}
}

// TooltipAnchor places a tooltip against window-relative bounds instead of the mouse position.
type TooltipAnchor struct {
	// Bounds are the element's bounds in window coordinates.
	Bounds Bounds[Pixels]
	// Placement is TooltipPlacementBelow or TooltipPlacementAbove.
	Placement TooltipPlacement
	// Gap is the space between Bounds and the tooltip.
	Gap Pixels
	// WindowMargin is the minimum distance between the tooltip and the window edges.
	WindowMargin Pixels
}

// TooltipOptions sets how the element's tooltip opens, closes and is placed (D-TOOLTIPOPTS).
func (i *Interactivity) TooltipOptions(options TooltipOptions) {
	i.tooltipOptions = options
	if delay, ok := options.ShowDelay.Get(); ok {
		i.tooltipShowDelay = Some(delay)
	}
}

// TooltipOptions sets how the element's tooltip opens, closes and is placed (D-TOOLTIPOPTS).
func (m *StatefulInteractive[S]) TooltipOptions(options TooltipOptions) S {
	m.self.Interactivity().TooltipOptions(options)
	return m.self
}

func (o *TooltipOptions) anchorFor(bounds Bounds[Pixels], byFocus bool) Option[TooltipAnchor] {
	placement := o.Placement
	if placement == TooltipPlacementCursor {
		if !byFocus {
			return None[TooltipAnchor]()
		}
		placement = TooltipPlacementBelow
	}
	return Some(TooltipAnchor{Bounds: bounds, Placement: placement, Gap: o.Gap, WindowMargin: o.WindowMargin})
}

func anchoredTooltipBounds(anchor TooltipAnchor, size Size[Pixels], viewport Size[Pixels]) Bounds[Pixels] {
	margin := anchor.WindowMargin
	target := anchor.Bounds
	below := target.Bottom() + anchor.Gap
	above := target.Top() - anchor.Gap - size.Height
	fitsBelow := below+size.Height <= viewport.Height-margin
	fitsAbove := above >= margin
	y := below
	if anchor.Placement == TooltipPlacementAbove {
		y = above
		if !fitsAbove && fitsBelow {
			y = below
		}
	} else if !fitsBelow && fitsAbove {
		y = above
	}
	y = clampTooltipAxis(y, size.Height, viewport.Height, margin)
	x := target.Left() + (target.Size.Width-size.Width)/2
	x = clampTooltipAxis(x, size.Width, viewport.Width, margin)
	return NewBounds(NewPoint(x, y), size)
}

func clampTooltipAxis(start, length, extent, margin Pixels) Pixels {
	if length > extent-2*margin {
		return max(margin, 0)
	}
	return min(max(start, margin), extent-margin-length)
}

func (w *Window) tooltipWithinGrace(grace time.Duration, cx *App) bool {
	shownAt, ok := w.lastTooltipShownAt.Get()
	if grace <= 0 || !ok {
		return false
	}
	return cx.BackgroundExecutor().Now().SaturatingDurationSince(shownAt) <= grace
}

func (w *Window) noteTooltipShown(cx *App) {
	w.lastTooltipShownAt = Some[scheduler.Instant](cx.BackgroundExecutor().Now())
}

type tooltipBehavior struct {
	showDelay time.Duration
	grace     time.Duration
	dismissed *bool
}

func (s *InteractiveElementState) ensureTooltipEscape(activeTooltip *activeTooltipCell, window *Window, cx *App) {
	if s.tooltipEscape.IsSome() {
		return
	}
	weakTooltip := weak.Make(activeTooltip)
	dismissed := s.tooltipDismissed
	hot := s.tooltipHot
	windowHandle := window.handle
	s.tooltipEscape = Some(cx.InterceptKeystrokes(func(event *KeystrokeEvent, window *Window, cx *App) {
		if window.handle != windowHandle || event.Keystroke.Key != "escape" || event.Keystroke.Modifiers.Modified() {
			return
		}
		activeTooltip := weakTooltip.Value()
		if activeTooltip == nil {
			return
		}
		current, ok := activeTooltip.value.Get()
		visible := ok && current.kind != activeTooltipWaitingForShow
		if !visible && !*hot {
			return
		}
		*dismissed = true
		clearActiveTooltip(activeTooltip, window)
		if visible {
			cx.StopPropagation()
		}
	}))
}
