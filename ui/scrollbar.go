package ui

import (
	"math"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

const (
	defaultScrollbarMinThumb     = gpui.Pixels(24)
	defaultScrollbarThickness    = gpui.Pixels(10)
	defaultScrollbarMinHitTarget = gpui.Pixels(24)
	defaultScrollbarLineStep     = gpui.Pixels(40)
)

// Scrollable abstracts a scrollable container driven by a Scrollbar.
type Scrollable interface {
	ViewportSize() gpui.Size[gpui.Pixels]
	MaxOffset() gpui.Point[gpui.Pixels]
	Offset() gpui.Point[gpui.Pixels]
	SetOffset(gpui.Point[gpui.Pixels])
}

// ScrollableDragHooks is an optional interface implemented by targets that stabilize
// measured content extent while a scrollbar thumb is dragged (such as gpui.ListState).
type ScrollableDragHooks interface {
	ScrollbarDragStarted()
	ScrollbarDragEnded()
}

type scrollHandleAdapter struct {
	h gpui.ScrollHandle
}

func (a scrollHandleAdapter) ViewportSize() gpui.Size[gpui.Pixels] { return a.h.Bounds().Size }

func (a scrollHandleAdapter) MaxOffset() gpui.Point[gpui.Pixels] { return a.h.MaxOffset() }

func (a scrollHandleAdapter) Offset() gpui.Point[gpui.Pixels] { return a.h.Offset() }

func (a scrollHandleAdapter) SetOffset(p gpui.Point[gpui.Pixels]) { a.h.SetOffset(p) }

// ScrollableHandle adapts a gpui.ScrollHandle to Scrollable.
func ScrollableHandle(h gpui.ScrollHandle) Scrollable {
	return scrollHandleAdapter{h: h}
}

type uniformListScrollAdapter struct {
	h gpui.UniformListScrollHandle
}

func (a uniformListScrollAdapter) ViewportSize() gpui.Size[gpui.Pixels] {
	if a.h.State == nil {
		return gpui.Size[gpui.Pixels]{}
	}
	return a.h.State.BaseHandle.Bounds().Size
}

func (a uniformListScrollAdapter) MaxOffset() gpui.Point[gpui.Pixels] {
	if a.h.State == nil {
		return gpui.Point[gpui.Pixels]{}
	}
	return a.h.State.BaseHandle.MaxOffset()
}

func (a uniformListScrollAdapter) Offset() gpui.Point[gpui.Pixels] {
	if a.h.State == nil {
		return gpui.Point[gpui.Pixels]{}
	}
	return a.h.State.BaseHandle.Offset()
}

func (a uniformListScrollAdapter) SetOffset(p gpui.Point[gpui.Pixels]) {
	if a.h.State == nil {
		return
	}
	a.h.State.BaseHandle.SetOffset(p)
}

// ScrollableUniformList adapts a gpui.UniformListScrollHandle to Scrollable.
func ScrollableUniformList(h gpui.UniformListScrollHandle) Scrollable {
	return uniformListScrollAdapter{h: h}
}

type listScrollAdapter struct {
	s gpui.ListState
}

func (a listScrollAdapter) ViewportSize() gpui.Size[gpui.Pixels] { return a.s.ViewportBounds().Size }

func (a listScrollAdapter) MaxOffset() gpui.Point[gpui.Pixels] { return a.s.MaxOffsetForScrollbar() }

func (a listScrollAdapter) Offset() gpui.Point[gpui.Pixels] { return a.s.ScrollPxOffsetForScrollbar() }

func (a listScrollAdapter) SetOffset(p gpui.Point[gpui.Pixels]) { a.s.SetOffsetFromScrollbar(p) }

func (a listScrollAdapter) ScrollbarDragStarted() { a.s.ScrollbarDragStarted() }

func (a listScrollAdapter) ScrollbarDragEnded() { a.s.ScrollbarDragEnded() }

// ScrollableList adapts a gpui.ListState to Scrollable and ScrollableDragHooks.
func ScrollableList(s gpui.ListState) Scrollable {
	return listScrollAdapter{s: s}
}

// ScrollbarMetrics computes thumb position and length along one axis.
// offset is the GPUI scroll offset along the axis (0 at start, -maxOffset at end).
func ScrollbarMetrics(viewport, maxOffset, offset, trackLen, minThumb gpui.Pixels) (thumbStart, thumbLen gpui.Pixels, visible bool) {
	if viewport <= 0 || maxOffset <= 0 || trackLen <= 0 {
		return 0, 0, false
	}
	contentLen := viewport + maxOffset
	thumbLen = trackLen * (viewport / contentLen)
	if minThumb < 0 {
		minThumb = 0
	}
	if thumbLen < minThumb {
		thumbLen = minThumb
	}
	if thumbLen > trackLen {
		thumbLen = trackLen
	}
	travel := trackLen - thumbLen
	scrollPos := -offset
	if scrollPos < 0 {
		scrollPos = 0
	}
	if scrollPos > maxOffset {
		scrollPos = maxOffset
	}
	ratio := scrollPos / maxOffset
	thumbStart = travel * ratio
	return thumbStart, thumbLen, true
}

// ScrollbarOffsetForThumb maps a thumb start position back to a GPUI scroll offset
// (0 at start, -maxOffset at end).
func ScrollbarOffsetForThumb(thumbStart, trackLen, thumbLen, maxOffset gpui.Pixels) gpui.Pixels {
	if maxOffset <= 0 || trackLen <= thumbLen {
		return 0
	}
	travel := trackLen - thumbLen
	clamped := thumbStart
	if clamped < 0 {
		clamped = 0
	}
	if clamped > travel {
		clamped = travel
	}
	if clamped == 0 {
		return 0
	}
	ratio := clamped / travel
	return -(maxOffset * ratio)
}

type scrollbarSnapshot struct {
	trackLen  gpui.Pixels
	viewport  gpui.Pixels
	maxOffset gpui.Pixels
	offset    gpui.Pixels
}

type scrollbarState struct {
	bounds         gpui.Bounds[gpui.Pixels]
	dragging       bool
	dragGrabOffset gpui.Pixels
	lastRendered   scrollbarSnapshot
}

// ScrollbarHandle holds drag state and measured track bounds for a Scrollbar.
// Store it in the host view and pass it to Scrollbar on every render. Copies share state;
// create one with NewScrollbarHandle.
type ScrollbarHandle struct {
	s *scrollbarState
}

// NewScrollbarHandle creates a new ScrollbarHandle.
func NewScrollbarHandle() ScrollbarHandle {
	return ScrollbarHandle{s: &scrollbarState{}}
}

// Dragging reports whether the scrollbar thumb is currently being dragged.
func (h ScrollbarHandle) Dragging() bool {
	return h.s != nil && h.s.dragging
}

// ScrollbarState is passed to ScrollbarStyle hooks.
type ScrollbarState struct {
	Axis     gpui.Axis
	Dragging bool
	Visible  bool
	Focused  bool
	// FocusVisible is true when Focused follows keyboard input.
	FocusVisible bool
	// Ratio is the normalized scroll progress in [0, 1].
	Ratio float64
}

// ScrollbarStyle configures how Scrollbar draws its container, track, and thumb.
type ScrollbarStyle struct {
	// Thickness is the visual cross-axis size (width for vertical, height for horizontal);
	// defaults to 10px and is centered inside a minimum 24px interactive hit target.
	Thickness gpui.Pixels
	// Container styles the scrollbar root element after its interaction and ARIA setup.
	Container func(*gpui.Stateful[*gpui.Div], ScrollbarState) *gpui.Stateful[*gpui.Div]
	// Track builds the track element; nil draws a minimal subtle track.
	Track func(ScrollbarState) gpui.IntoElement
	// Thumb builds the thumb element; nil draws a minimal rounded pill.
	Thumb func(ScrollbarState) gpui.IntoElement
}

// ScrollbarOptions configure a single Scrollbar render.
type ScrollbarOptions struct {
	ID       gpui.ElementID
	Axis     gpui.Axis
	Target   Scrollable
	MinThumb gpui.Pixels
	// AutoHide hides the scrollbar visuals when content fits; defaults to true when None.
	AutoHide     gpui.Option[bool]
	AriaLabel    string
	AriaControls string
	FocusHandle  *gpui.FocusHandle
	TabIndex     gpui.Option[int]
	Style        ScrollbarStyle
}

// Scrollbar builds an accessible, draggable scrollbar bound to opts.Target.
func Scrollbar(h ScrollbarHandle, opts ScrollbarOptions, window *gpui.Window, cx *gpui.App) *gpui.Stateful[*gpui.Div] {
	if h.s == nil {
		panic("ui: zero ScrollbarHandle, create one with NewScrollbarHandle")
	}
	s := h.s
	minThumb := opts.MinThumb
	if minThumb <= 0 {
		minThumb = defaultScrollbarMinThumb
	}
	thickness := opts.Style.Thickness
	if thickness <= 0 {
		thickness = defaultScrollbarThickness
	}
	hitThickness := max(thickness, defaultScrollbarMinHitTarget)
	crossInset := (hitThickness - thickness) / 2
	autoHide := opts.AutoHide.UnwrapOr(true)
	axis := opts.Axis

	vp, maxOff, off := readScrollAxis(opts.Target, axis)
	trackLen := axisSize(s.bounds.Size, axis)
	thumbStart, thumbLen, visible := ScrollbarMetrics(vp, maxOff, off, trackLen, minThumb)
	ratio := scrollRatio(maxOff, off)

	s.lastRendered = scrollbarSnapshot{
		trackLen:  trackLen,
		viewport:  vp,
		maxOffset: maxOff,
		offset:    off,
	}

	orientation := a11y.OrientationVertical
	if axis == gpui.AxisHorizontal {
		orientation = a11y.OrientationHorizontal
	}

	root := gpui.NewDiv().
		ID(opts.ID).
		Role(a11y.RoleScrollBar).
		AriaOrientation(orientation).
		AriaMinNumericValue(0).
		AriaMaxNumericValue(100).
		AriaNumericValue(ratio * 100).
		Relative().
		FlexNone()
	if axis == gpui.AxisVertical {
		root = root.W(hitThickness).HFull()
	} else {
		root = root.H(hitThickness).WFull()
	}
	if opts.AriaLabel != "" {
		root = root.AriaLabel(gpui.SharedString(opts.AriaLabel))
	}
	if opts.AriaControls != "" {
		root = root.AriaControls(gpui.SharedString(opts.AriaControls))
	}

	target := opts.Target
	var focused, focusVisible bool
	root, focused, focusVisible = applyFocus(root, opts.ID, opts.FocusHandle, opts.TabIndex, !visible || target == nil, window, cx)

	state := ScrollbarState{
		Axis:         axis,
		Dragging:     s.dragging,
		Visible:      visible,
		Focused:      focused,
		FocusVisible: focusVisible,
		Ratio:        ratio,
	}

	endDrag := func(window *gpui.Window) {
		if !s.dragging {
			return
		}
		s.dragging = false
		if hooks, ok := target.(ScrollableDragHooks); ok {
			hooks.ScrollbarDragEnded()
		}
		window.Refresh()
	}
	setAxisOffset := func(axisOffset gpui.Pixels, window *gpui.Window) {
		if target == nil {
			return
		}
		_, curMax, _ := readScrollAxis(target, axis)
		if curMax <= 0 {
			return
		}
		if axisOffset >= 0 {
			axisOffset = 0
		} else if axisOffset < -curMax {
			axisOffset = -curMax
		}
		cur := target.Offset()
		if axis == gpui.AxisVertical {
			cur.Y = axisOffset
		} else {
			cur.X = axisOffset
		}
		target.SetOffset(cur)
		window.Refresh()
	}
	scrollBy := func(delta gpui.Pixels, window *gpui.Window) {
		if target == nil {
			return
		}
		_, curMax, curOff := readScrollAxis(target, axis)
		if curMax <= 0 {
			return
		}
		setAxisOffset(curOff-delta, window)
	}
	scrollToRatio := func(r float64, window *gpui.Window) {
		if target == nil {
			return
		}
		_, curMax, _ := readScrollAxis(target, axis)
		if curMax <= 0 {
			return
		}
		if r <= 0 {
			setAxisOffset(0, window)
			return
		}
		if r >= 1 {
			setAxisOffset(-curMax, window)
			return
		}
		setAxisOffset(-(curMax * gpui.Pixels(r)), window)
	}
	applyThumbStart := func(newThumbStart, curTrackLen, curThumbLen, curMaxOff gpui.Pixels, window *gpui.Window) {
		if target == nil {
			return
		}
		axisOffset := ScrollbarOffsetForThumb(newThumbStart, curTrackLen, curThumbLen, curMaxOff)
		cur := target.Offset()
		if axis == gpui.AxisVertical {
			cur.Y = axisOffset
		} else {
			cur.X = axisOffset
		}
		target.SetOffset(cur)
		window.Refresh()
	}

	if visible && target != nil {
		root = root.CursorPointer().
			OnMouseDown(gpui.MouseButtonLeft, func(ev *gpui.MouseDownEvent, window *gpui.Window, cx *gpui.App) {
				curVP, curMax, curOff := readScrollAxis(target, axis)
				curTrack := axisSize(s.bounds.Size, axis)
				tStart, tLen, ok := ScrollbarMetrics(curVP, curMax, curOff, curTrack, minThumb)
				if !ok {
					return
				}
				localPos := axisPoint(ev.Position, axis) - axisOrigin(s.bounds, axis)
				s.dragging = true
				if hooks, ok := target.(ScrollableDragHooks); ok {
					hooks.ScrollbarDragStarted()
				}
				if localPos >= tStart && localPos <= tStart+tLen {
					s.dragGrabOffset = localPos - tStart
					window.Refresh()
				} else {
					s.dragGrabOffset = tLen / 2
					applyThumbStart(localPos-tLen/2, curTrack, tLen, curMax, window)
				}
				cx.StopPropagation()
			}).
			OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
				if ev.Keystroke.Modifiers.Modified() {
					return
				}
				curVP, curMax, _ := readScrollAxis(target, axis)
				if curMax <= 0 {
					return
				}
				pageStep := curVP
				if pageStep <= 0 {
					pageStep = defaultScrollbarLineStep
				}
				handled := true
				switch ev.Keystroke.Key {
				case "up":
					if axis == gpui.AxisVertical {
						scrollBy(-defaultScrollbarLineStep, window)
					} else {
						handled = false
					}
				case "down":
					if axis == gpui.AxisVertical {
						scrollBy(defaultScrollbarLineStep, window)
					} else {
						handled = false
					}
				case "left":
					if axis == gpui.AxisHorizontal {
						scrollBy(-defaultScrollbarLineStep, window)
					} else {
						handled = false
					}
				case "right":
					if axis == gpui.AxisHorizontal {
						scrollBy(defaultScrollbarLineStep, window)
					} else {
						handled = false
					}
				case "pageup":
					scrollBy(-pageStep, window)
				case "pagedown":
					scrollBy(pageStep, window)
				case "home":
					setAxisOffset(0, window)
				case "end":
					setAxisOffset(-curMax, window)
				default:
					handled = false
				}
				if handled {
					cx.StopPropagation()
				}
			}).
			OnA11yAction(a11y.ActionIncrement, func(_ a11y.ActionData, window *gpui.Window, _ *gpui.App) {
				scrollBy(defaultScrollbarLineStep, window)
			}).
			OnA11yAction(a11y.ActionDecrement, func(_ a11y.ActionData, window *gpui.Window, _ *gpui.App) {
				scrollBy(-defaultScrollbarLineStep, window)
			}).
			OnA11yAction(a11y.ActionSetValue, func(data a11y.ActionData, window *gpui.Window, _ *gpui.App) {
				val, ok := data.(a11y.ActionDataNumericValue)
				if !ok {
					return
				}
				v := float64(val)
				if math.IsNaN(v) {
					return
				}
				if v < 0 {
					v = 0
				} else if v > 100 {
					v = 100
				}
				scrollToRatio(v/100, window)
			})
		if axis == gpui.AxisVertical {
			root = root.
				OnA11yAction(a11y.ActionScrollUp, func(data a11y.ActionData, window *gpui.Window, _ *gpui.App) {
					curVP, _, _ := readScrollAxis(target, axis)
					scrollBy(-scrollbarActionStep(data, curVP), window)
				}).
				OnA11yAction(a11y.ActionScrollDown, func(data a11y.ActionData, window *gpui.Window, _ *gpui.App) {
					curVP, _, _ := readScrollAxis(target, axis)
					scrollBy(scrollbarActionStep(data, curVP), window)
				})
		} else {
			root = root.
				OnA11yAction(a11y.ActionScrollLeft, func(data a11y.ActionData, window *gpui.Window, _ *gpui.App) {
					curVP, _, _ := readScrollAxis(target, axis)
					scrollBy(-scrollbarActionStep(data, curVP), window)
				}).
				OnA11yAction(a11y.ActionScrollRight, func(data a11y.ActionData, window *gpui.Window, _ *gpui.App) {
					curVP, _, _ := readScrollAxis(target, axis)
					scrollBy(scrollbarActionStep(data, curVP), window)
				})
		}
	}

	root = root.Child(gpui.NewCanvas(
		func(bounds gpui.Bounds[gpui.Pixels], window *gpui.Window, cx *gpui.App) struct{} {
			s.bounds = bounds
			curVP, curMax, curOff := readScrollAxis(target, axis)
			snap := scrollbarSnapshot{
				trackLen:  axisSize(bounds.Size, axis),
				viewport:  curVP,
				maxOffset: curMax,
				offset:    curOff,
			}
			if snap != s.lastRendered {
				window.Defer(cx, func(window *gpui.Window, _ *gpui.App) {
					window.Refresh()
				})
			}
			return struct{}{}
		},
		func(_ gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, _ *gpui.App) {
			if !s.dragging && (!visible || target == nil) {
				return
			}
			window.OnMouseEvent(func(ev *gpui.MouseMoveEvent, phase gpui.DispatchPhase, window *gpui.Window, _ *gpui.App) {
				if phase != gpui.DispatchPhaseCapture || !s.dragging {
					return
				}
				if !ev.Dragging() {
					endDrag(window)
					return
				}
				curVP, curMax, curOff := readScrollAxis(target, axis)
				curTrack := axisSize(s.bounds.Size, axis)
				_, tLen, ok := ScrollbarMetrics(curVP, curMax, curOff, curTrack, minThumb)
				if !ok {
					return
				}
				localPos := axisPoint(ev.Position, axis) - axisOrigin(s.bounds, axis)
				applyThumbStart(localPos-s.dragGrabOffset, curTrack, tLen, curMax, window)
			})
			window.OnMouseEvent(func(ev *gpui.MouseUpEvent, phase gpui.DispatchPhase, window *gpui.Window, _ *gpui.App) {
				if phase == gpui.DispatchPhaseCapture && ev.Button == gpui.MouseButtonLeft && s.dragging {
					endDrag(window)
				}
			})
		},
	).Absolute().Inset0())

	if visible || !autoHide {
		var trackEl gpui.IntoElement
		if opts.Style.Track != nil {
			trackEl = opts.Style.Track(state)
		} else {
			trackEl = defaultScrollbarTrack(thickness)
		}
		if trackEl != nil {
			var trackBox *gpui.Div
			if axis == gpui.AxisVertical {
				trackBox = gpui.NewDiv().Absolute().Top(gpui.Px(0)).Bottom(gpui.Px(0)).Left(crossInset).W(thickness)
			} else {
				trackBox = gpui.NewDiv().Absolute().Left(gpui.Px(0)).Right(gpui.Px(0)).Top(crossInset).H(thickness)
			}
			root = root.Child(trackBox.Child(trackEl))
		}
	}

	if visible {
		var thumbEl gpui.IntoElement
		if opts.Style.Thumb != nil {
			thumbEl = opts.Style.Thumb(state)
		} else {
			thumbEl = defaultScrollbarThumb(state, thickness)
		}
		if thumbEl != nil {
			var box *gpui.Div
			if axis == gpui.AxisVertical {
				box = gpui.NewDiv().Absolute().Left(crossInset).W(thickness).Top(thumbStart).H(thumbLen)
			} else {
				box = gpui.NewDiv().Absolute().Top(crossInset).H(thickness).Left(thumbStart).W(thumbLen)
			}
			root = root.Child(box.Child(thumbEl))
		}
	}

	if opts.Style.Container != nil {
		root = opts.Style.Container(root, state)
	}
	return root
}

func scrollbarActionStep(data a11y.ActionData, viewport gpui.Pixels) gpui.Pixels {
	if unit, ok := data.(a11y.ActionDataScrollUnit); ok && a11y.ScrollUnit(unit) == a11y.ScrollUnitPage && viewport > 0 {
		return viewport
	}
	return defaultScrollbarLineStep
}

func readScrollAxis(target Scrollable, axis gpui.Axis) (viewport, maxOffset, offset gpui.Pixels) {
	if target == nil {
		return 0, 0, 0
	}
	vp := target.ViewportSize()
	maxOff := target.MaxOffset()
	off := target.Offset()
	if axis == gpui.AxisHorizontal {
		return vp.Width, maxOff.X, off.X
	}
	return vp.Height, maxOff.Y, off.Y
}

func axisSize(size gpui.Size[gpui.Pixels], axis gpui.Axis) gpui.Pixels {
	if axis == gpui.AxisHorizontal {
		return size.Width
	}
	return size.Height
}

func axisPoint(pt gpui.Point[gpui.Pixels], axis gpui.Axis) gpui.Pixels {
	if axis == gpui.AxisHorizontal {
		return pt.X
	}
	return pt.Y
}

func axisOrigin(b gpui.Bounds[gpui.Pixels], axis gpui.Axis) gpui.Pixels {
	if axis == gpui.AxisHorizontal {
		return b.Left()
	}
	return b.Top()
}

func scrollRatio(maxOffset, offset gpui.Pixels) float64 {
	if maxOffset <= 0 {
		return 0
	}
	pos := -offset
	if pos <= 0 {
		return 0
	}
	if pos >= maxOffset {
		return 1
	}
	return float64(pos / maxOffset)
}

func defaultScrollbarTrack(thickness gpui.Pixels) gpui.IntoElement {
	return gpui.NewDiv().SizeFull().Rounded(thickness / 2).Bg(gpui.Rgba{R: 1, G: 1, B: 1, A: 0.06})
}

func defaultScrollbarThumb(state ScrollbarState, thickness gpui.Pixels) gpui.IntoElement {
	bg := gpui.Rgb(0x767e8c)
	if state.Dragging {
		bg = gpui.Rgb(0x8891a0)
	}
	return gpui.NewDiv().SizeFull().Rounded(thickness / 2).Bg(bg)
}
