package gpui

import (
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

const dragThreshold float64 = 2.

const defaultTooltipShowDelay = 500 * time.Millisecond

const hoverableTooltipHideDelay = 500 * time.Millisecond

// GroupStyle is the styling information for a given group.
type GroupStyle struct {
	// Group is the identifier for this group.
	Group SharedString
	// Style is the style refinement this group applies to its children.
	Style *StyleRefinement
}

// DragMoveEvent is an event for when a drag is moving over this element, with the given state type.
type DragMoveEvent[T any] struct {
	// Event is the mouse move event that triggered this drag move event.
	Event MouseMoveEvent
	// Bounds are the bounds of this element.
	Bounds      Bounds[Pixels]
	draggedItem any
}

// Drag returns the drag state for this event.
func (e *DragMoveEvent[T]) Drag(cx *App) T {
	if drag, ok := cx.activeDrag.Get(); ok {
		if value, ok := drag.Value.(T); ok {
			return value
		}
	}
	panic("DragMoveEvent is only valid when the stored active drag is of the same type.")
}

// DraggedItem returns the item that is about to be dropped.
func (e *DragMoveEvent[T]) DraggedItem() any {
	return e.draggedItem
}

// NewInteractivity creates an Interactivity, capturing the caller location.
func NewInteractivity() *Interactivity {
	return &Interactivity{sourceLocation: debugCallerSourceLocation(1)}
}

// SourceLocation returns the source location of construction, or nil.
func (i *Interactivity) SourceLocation() *SourceLocation {
	return i.sourceLocation
}

func (i *Interactivity) ensureExtra() *interactivityExtra {
	if i.extra == nil {
		i.extra = &interactivityExtra{}
	}
	return i.extra
}

func (i *Interactivity) ensureAria() *ariaProperties {
	ex := i.ensureExtra()
	if ex.aria == nil {
		ex.aria = &ariaProperties{}
	}
	return ex.aria
}

// OnMouseDown binds listener to the mouse down event for button, during the bubble phase.
func (i *Interactivity) OnMouseDown(button MouseButton, listener func(event *MouseDownEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseDownListeners = append(ex.mouseDownListeners, func(event *MouseDownEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && event.Button == button && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// CaptureAnyMouseDown binds listener to the mouse down event for any button, during the capture phase.
func (i *Interactivity) CaptureAnyMouseDown(listener func(event *MouseDownEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseDownListeners = append(ex.mouseDownListeners, func(event *MouseDownEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnAnyMouseDown binds listener to the mouse down event for any button, during the bubble phase.
func (i *Interactivity) OnAnyMouseDown(listener func(event *MouseDownEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseDownListeners = append(ex.mouseDownListeners, func(event *MouseDownEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnMousePressure binds listener to the mouse pressure event, during the bubble phase.
func (i *Interactivity) OnMousePressure(listener func(event *MousePressureEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mousePressureListeners = append(ex.mousePressureListeners, func(event *MousePressureEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// CaptureMousePressure binds listener to the mouse pressure event, during the capture phase.
func (i *Interactivity) CaptureMousePressure(listener func(event *MousePressureEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mousePressureListeners = append(ex.mousePressureListeners, func(event *MousePressureEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnMouseUp binds listener to the mouse up event for button, during the bubble phase.
func (i *Interactivity) OnMouseUp(button MouseButton, listener func(event *MouseUpEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseUpListeners = append(ex.mouseUpListeners, func(event *MouseUpEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && event.Button == button && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// CaptureAnyMouseUp binds listener to the mouse up event for any button, during the capture phase.
func (i *Interactivity) CaptureAnyMouseUp(listener func(event *MouseUpEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseUpListeners = append(ex.mouseUpListeners, func(event *MouseUpEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnAnyMouseUp binds listener to the mouse up event for any button, during the bubble phase.
func (i *Interactivity) OnAnyMouseUp(listener func(event *MouseUpEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseUpListeners = append(ex.mouseUpListeners, func(event *MouseUpEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnMouseDownOut binds listener to the mouse down event for any button, during the capture phase,
// when the mouse is outside the bounds of this element.
func (i *Interactivity) OnMouseDownOut(listener func(event *MouseDownEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseDownListeners = append(ex.mouseDownListeners, func(event *MouseDownEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture && !window.HasActivePrompt() && !hitbox.Contains(window.MousePosition()) {
			listener(event, window, cx)
		}
	})
}

// OnMouseUpOut binds listener to the mouse up event for button, during the capture phase, when
// the mouse is outside the bounds of this element.
func (i *Interactivity) OnMouseUpOut(button MouseButton, listener func(event *MouseUpEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseUpListeners = append(ex.mouseUpListeners, func(event *MouseUpEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture && event.Button == button && !hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnMouseMove binds listener to the mouse move event, during the bubble phase.
func (i *Interactivity) OnMouseMove(listener func(event *MouseMoveEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseMoveListeners = append(ex.mouseMoveListeners, func(event *MouseMoveEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnMouseExit binds listener to the mouse exit event, during the bubble phase.
func (i *Interactivity) OnMouseExit(listener func(event *MouseExitEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseExitListeners = append(ex.mouseExitListeners, func(event *MouseExitEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnFileDropExit binds listener to FileDropEventExited when a platform file drag leaves this
// element's window while the element is hovered.
func (i *Interactivity) OnFileDropExit(listener func(event FileDropEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.fileDropExitListeners = append(ex.fileDropExitListeners, func(event FileDropEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if _, exited := event.(FileDropEventExited); phase == DispatchPhaseBubble && exited && hitbox.ID.isHoveredIgnoringLastInput(window) {
			listener(event, window, cx)
		}
	})
}

// OnDragMove binds listener to mouse moves while a drag of type T that started over this element
// is active, inside or outside the element.
func (i *Interactivity) OnDragMove[T any](listener func(event *DragMoveEvent[T], window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.mouseMoveListeners = append(ex.mouseMoveListeners, func(event *MouseMoveEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase != DispatchPhaseCapture {
			return
		}
		drag, ok := cx.activeDrag.Get()
		if !ok || reflect.TypeOf(drag.Value) != reflect.TypeFor[T]() {
			return
		}
		listener(&DragMoveEvent[T]{
			Event:       *event,
			Bounds:      hitbox.Bounds,
			draggedItem: drag.Value,
		}, window, cx)
	})
}

// OnScroll binds listener to scroll events during the bubble phase.
func (i *Interactivity) OnScroll(listener func(event *ScrollEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.scrollListeners = append(ex.scrollListeners, func(event *ScrollEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.ShouldHandleScroll(window) {
			listener(event, window, cx)
		}
	})
}

// OnScrollWheel is the former name of OnScroll.
//
// Deprecated: renamed to OnScroll.
func (i *Interactivity) OnScrollWheel(listener func(event *ScrollEvent, window *Window, cx *App)) {
	i.OnScroll(listener)
}

// OnPinch binds listener to pinch gesture events during the bubble phase.
func (i *Interactivity) OnPinch(listener func(event *PinchEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.pinchListeners = append(ex.pinchListeners, func(event *PinchEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// OnBackGesture binds listener to back-navigation gestures that start over this element.
func (i *Interactivity) OnBackGesture(listener func(event *BackGestureEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.backGestureListeners = append(ex.backGestureListeners, func(event *BackGestureEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
			window.PreventDefault()
			cx.StopPropagation()
		}
	})
}

// CapturePinch binds listener to pinch gesture events during the capture phase.
func (i *Interactivity) CapturePinch(listener func(event *PinchEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.pinchListeners = append(ex.pinchListeners, func(event *PinchEvent, phase DispatchPhase, _ *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture {
			listener(event, window, cx)
		} else {
			cx.Propagate()
		}
	})
}

// OnRotate binds listener to rotation gesture events during the bubble phase.
func (i *Interactivity) OnRotate(listener func(event *RotateEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.rotateListeners = append(ex.rotateListeners, func(event *RotateEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseBubble && hitbox.IsHovered(window) {
			listener(event, window, cx)
		}
	})
}

// CaptureRotate binds listener to rotation gesture events during the capture phase.
func (i *Interactivity) CaptureRotate(listener func(event *RotateEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.rotateListeners = append(ex.rotateListeners, func(event *RotateEvent, phase DispatchPhase, _ *Hitbox, window *Window, cx *App) {
		if phase == DispatchPhaseCapture {
			listener(event, window, cx)
		} else {
			cx.Propagate()
		}
	})
}

// CaptureAction binds listener to dispatches of action type A during the capture phase.
func (i *Interactivity) CaptureAction[A Action](listener func(action A, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.actionListeners = append(ex.actionListeners, actionListenerEntry{
		actionType: reflect.TypeFor[A](),
		listener: func(action any, phase DispatchPhase, window *Window, cx *App) {
			a := action.(A)
			if phase == DispatchPhaseCapture {
				listener(a, window, cx)
			} else {
				cx.Propagate()
			}
		},
	})
}

// OnAction binds listener to dispatches of action type A during the bubble phase.
func (i *Interactivity) OnAction[A Action](listener func(action A, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.actionListeners = append(ex.actionListeners, actionListenerEntry{
		actionType: reflect.TypeFor[A](),
		listener: func(action any, phase DispatchPhase, window *Window, cx *App) {
			a := action.(A)
			if phase == DispatchPhaseBubble {
				listener(a, window, cx)
			}
		},
	})
}

// OnBoxedAction binds listener to dispatches of action's type during the bubble phase; the
// listener receives a clone of action.
func (i *Interactivity) OnBoxedAction(action Action, listener func(action Action, window *Window, cx *App)) {
	action = action.BoxedClone()
	ex := i.ensureExtra()
	ex.actionListeners = append(ex.actionListeners, actionListenerEntry{
		actionType: reflect.TypeOf(action),
		listener: func(_ any, phase DispatchPhase, window *Window, cx *App) {
			if phase == DispatchPhaseBubble {
				listener(action, window, cx)
			}
		},
	})
}

// OnKeyDown binds listener to the key down event during the bubble phase.
func (i *Interactivity) OnKeyDown(listener func(event *KeyDownEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.keyDownListeners = append(ex.keyDownListeners, func(event *KeyDownEvent, phase DispatchPhase, window *Window, cx *App) {
		if phase == DispatchPhaseBubble {
			listener(event, window, cx)
		}
	})
}

// CaptureKeyDown binds listener to the key down event during the capture phase.
func (i *Interactivity) CaptureKeyDown(listener func(event *KeyDownEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.keyDownListeners = append(ex.keyDownListeners, func(event *KeyDownEvent, phase DispatchPhase, window *Window, cx *App) {
		if phase == DispatchPhaseCapture {
			listener(event, window, cx)
		}
	})
}

// OnKeyUp binds listener to the key up event during the bubble phase.
func (i *Interactivity) OnKeyUp(listener func(event *KeyUpEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.keyUpListeners = append(ex.keyUpListeners, func(event *KeyUpEvent, phase DispatchPhase, window *Window, cx *App) {
		if phase == DispatchPhaseBubble {
			listener(event, window, cx)
		}
	})
}

// CaptureKeyUp binds listener to the key up event during the capture phase.
func (i *Interactivity) CaptureKeyUp(listener func(event *KeyUpEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.keyUpListeners = append(ex.keyUpListeners, func(event *KeyUpEvent, phase DispatchPhase, window *Window, cx *App) {
		if phase == DispatchPhaseCapture {
			listener(event, window, cx)
		}
	})
}

// OnModifiersChanged binds listener to modifier changes.
func (i *Interactivity) OnModifiersChanged(listener func(event *ModifiersChangedEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.modifiersChangedListeners = append(ex.modifiersChangedListeners, listener)
}

// OnDrop binds listener to drops of a dragged value of type T on this element.
func (i *Interactivity) OnDrop[T any](listener func(value T, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.dropListeners = append(ex.dropListeners, dropListenerEntry{
		valueType: reflect.TypeFor[T](),
		listener: func(draggedValue any, window *Window, cx *App) {
			listener(draggedValue.(T), window, cx)
		},
	})
}

// CanDrop sets a predicate deciding whether a dragged value can be dropped on this element.
func (i *Interactivity) CanDrop(predicate func(value any, window *Window, cx *App) bool) {
	i.ensureExtra().canDropPredicate = predicate
}

// OnClick binds listener to the click event.
func (i *Interactivity) OnClick(listener func(event *ClickEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.clickListeners = append(ex.clickListeners, listener)
}

// OnAuxClick binds listener to the auxiliary (middle) click event.
func (i *Interactivity) OnAuxClick(listener func(event *ClickEvent, window *Window, cx *App)) {
	ex := i.ensureExtra()
	ex.auxClickListeners = append(ex.auxClickListeners, listener)
}

// OnDrag starts a drag of value when this element is dragged, rendering the view constructor builds.
func (i *Interactivity) OnDrag[T, W any](value T, constructor func(value T, offset Point[Pixels], window *Window, cx *App) Entity[W]) {
	ex := i.ensureExtra()
	if gpuiutil.DebugAssertions && ex.dragListener != nil {
		panic("calling on_drag more than once on the same element is not supported")
	}
	ex.dragListener = &dragListener{
		value: value,
		render: func(value any, offset Point[Pixels], window *Window, cx *App) AnyView {
			return AnyViewFromEntity(constructor(value.(T), offset, window, cx))
		},
	}
}

// DragThreshold sets how far the pointer must move from the press before OnDrag starts a
// drag; zero or less keeps the default of 2 px. A press released within it still clicks.
func (i *Interactivity) DragThreshold(threshold Pixels) {
	if threshold == 0 && i.extra == nil {
		return
	}
	i.ensureExtra().dragThreshold = threshold
}

// ExternalDragPayload sets how the drag started by OnDrag resolves the payload handed to the
// platform when it leaves the window; T must be OnDrag's value type.
func (i *Interactivity) ExternalDragPayload[T any](resolver func(value T, window *Window, cx *App) (ExternalDragPayload, bool)) {
	var listener *dragListener
	if i.extra != nil {
		listener = i.extra.dragListener
	}
	if listener == nil {
		if gpuiutil.DebugAssertions {
			panic("external_drag_payload must be called after on_drag")
		}
		return
	}
	if gpuiutil.DebugAssertions && reflect.TypeOf(listener.value) != reflect.TypeFor[T]() {
		panic("external_drag_payload must use the same dragged value type as on_drag")
	}
	if gpuiutil.DebugAssertions && listener.externalPayload != nil {
		panic("calling external_drag_payload more than once on the same element is not supported")
	}
	listener.externalPayload = func(value any, window *Window, cx *App) (ExternalDragPayload, bool) {
		v, ok := value.(T)
		if !ok {
			return nil, false
		}
		return resolver(v, window, cx)
	}
}

// OnHover binds listener to hover changes of this element.
func (i *Interactivity) OnHover(listener func(hovered bool, window *Window, cx *App)) {
	ex := i.ensureExtra()
	if gpuiutil.DebugAssertions && ex.hoverListener != nil {
		panic("calling on_hover more than once on the same element is not supported")
	}
	ex.hoverListener = listener
}

// OnBoundsChanged registers a listener invoked during prepaint on first layout and whenever the
// element's bounds change.
func (i *Interactivity) OnBoundsChanged(f func(bounds Bounds[Pixels], window *Window, cx *App)) {
	i.ensureExtra().boundsChangedListener = f
}

// OnSizeChanged registers a listener invoked during prepaint on first layout and whenever the
// element's size changes, ignoring origin shifts.
func (i *Interactivity) OnSizeChanged(f func(size Size[Pixels], window *Window, cx *App)) {
	i.ensureExtra().sizeChangedListener = f
}

// HoverListenerMode sets how the hover listener decides whether the element is hovered.
func (i *Interactivity) HoverListenerMode(mode HoverListenerMode) {
	if mode == HoverListenerModeInputModalityAware && i.extra == nil {
		return
	}
	i.ensureExtra().hoverListenerMode = mode
}

// Tooltip sets the tooltip shown while this element is hovered.
func (i *Interactivity) Tooltip(buildTooltip func(window *Window, cx *App) AnyView) {
	ex := i.ensureExtra()
	if gpuiutil.DebugAssertions && ex.tooltipBuilder != nil {
		panic("calling tooltip more than once on the same element is not supported")
	}
	ex.tooltipBuilder = &tooltipBuilder{build: buildTooltip, hoverable: false}
}

// HoverableTooltip sets a tooltip that stays visible while the mouse is over it.
func (i *Interactivity) HoverableTooltip(buildTooltip func(window *Window, cx *App) AnyView) {
	ex := i.ensureExtra()
	if gpuiutil.DebugAssertions && ex.tooltipBuilder != nil {
		panic("calling tooltip more than once on the same element is not supported")
	}
	ex.tooltipBuilder = &tooltipBuilder{build: buildTooltip, hoverable: true}
}

// TooltipShowDelay sets the delay before the tooltip is shown.
func (i *Interactivity) TooltipShowDelay(delay time.Duration) {
	i.ensureExtra().tooltipShowDelay = Some(delay)
}

// FocusTrapOptions configures a stateful focus trap's activation, initial focus and restoration.
type FocusTrapOptions struct {
	// Active reports whether the focus trap is enabled.
	Active bool
	// AutoFocus moves focus into the trap when it activates if focus is not already inside it.
	AutoFocus bool
	// RestoreFocus saves the focused handle on activation and restores it on deactivation or unmount.
	RestoreFocus bool
	// InitialFocus overrides the handle AutoFocus focuses instead of the trap's first tab stop.
	InitialFocus Option[FocusHandle]
}

type focusTrapConfig struct {
	active       bool
	autoFocus    bool
	restoreFocus bool
	initialFocus Option[WeakFocusHandle]
}

// FocusTrap restricts Tab and Shift-Tab traversal to this element's subtree while painted.
func (i *Interactivity) FocusTrap() {
	i.ensureExtra().focusTrap = true
}

// FocusTrapWhen conditionally restricts Tab and Shift-Tab traversal to this element's subtree.
func (i *Interactivity) FocusTrapWhen(active bool) {
	if !active && i.extra == nil {
		return
	}
	i.ensureExtra().focusTrap = active
}

// FocusTrapOptions configures focus trapping, automatic focus entry, and focus restoration.
func (i *Interactivity) FocusTrapOptions(options FocusTrapOptions) {
	ex := i.ensureExtra()
	ex.focusTrap = options.Active
	initial := None[WeakFocusHandle]()
	if handle, ok := options.InitialFocus.Get(); ok {
		initial = Some(handle.Downgrade())
	}
	ex.focusTrapOptions = Some(focusTrapConfig{
		active:       options.Active,
		autoFocus:    options.AutoFocus,
		restoreFocus: options.RestoreFocus,
		initialFocus: initial,
	})
}

// AriaModal sets whether the element is a modal container.
func (i *Interactivity) AriaModal(modal bool) {
	i.ensureAria().modal = Some(modal)
}

// OccludeMouse blocks mouse interactions with elements behind this one.
func (i *Interactivity) OccludeMouse() {
	i.ensureExtra().hitboxBehavior = HitboxBehaviorBlockMouse
}

// WindowControlArea marks this element as a platform window control area.
func (i *Interactivity) WindowControlArea(area WindowControlArea) {
	i.ensureExtra().windowControl = Some(area)
}

// BlockMouseExceptScroll blocks mouse interactions except scrolling with elements behind this one.
func (i *Interactivity) BlockMouseExceptScroll() {
	i.ensureExtra().hitboxBehavior = HitboxBehaviorBlockMouseExceptScroll
}

// AriaReadOnly sets the accessible read-only state.
func (i *Interactivity) AriaReadOnly(readOnly bool) {
	i.ensureAria().readOnly = Some(readOnly)
}

// HasAriaDescription reports whether an accessible description has been set.
func (i *Interactivity) HasAriaDescription() bool {
	return i.extra != nil && i.extra.aria != nil && i.extra.aria.description.IsSome()
}

// AriaDescribedBy sets the author accessibility ids of elements that describe this element.
func (i *Interactivity) AriaDescribedBy(ids ...SharedString) {
	i.ensureAria().describedBy = slices.Clone(ids)
}

// AriaLabelledBy sets the author accessibility ids of elements that label this element.
func (i *Interactivity) AriaLabelledBy(ids ...SharedString) {
	i.ensureAria().labelledBy = slices.Clone(ids)
}

// AriaControls sets the author accessibility ids of elements controlled by this element.
func (i *Interactivity) AriaControls(ids ...SharedString) {
	i.ensureAria().controls = slices.Clone(ids)
}

// AriaOwns sets the author accessibility ids of elements owned by this element.
func (i *Interactivity) AriaOwns(ids ...SharedString) {
	i.ensureAria().owns = slices.Clone(ids)
}

// AriaErrorMessage sets the author accessibility id of the element providing an error message for this element.
func (i *Interactivity) AriaErrorMessage(id SharedString) {
	i.ensureAria().errorMessage = Some(id)
}

// HasAriaKeyshortcuts reports whether accessible keyboard shortcuts have been set.
func (i *Interactivity) HasAriaKeyshortcuts() bool {
	return i.extra != nil && i.extra.aria != nil && i.extra.aria.keyshortcuts.IsSome()
}

func (i *Interactivity) hasPinchListeners() bool {
	return i.extra != nil && len(i.extra.pinchListeners) != 0
}

func (i *Interactivity) hasRotateListeners() bool {
	return i.extra != nil && len(i.extra.rotateListeners) != 0
}

// Group sets the group name other elements' group styles refer to.
func (m *Interactive[S]) Group(group SharedString) S {
	m.self.Interactivity().ensureExtra().group = Some(group)
	return m.self
}

// ID assigns the element an id, making it stateful.
func (i *InteractiveID[S]) ID[I ElementIDSource](id I) *Stateful[S] {
	i.self.Interactivity().ElementID = Some(NewElementID(id))
	return newStateful(i.self)
}

func newStateful[E any](element E) *Stateful[E] {
	s := &Stateful[E]{element: element}
	BindStyled(&s.Styled, s)
	BindInteractive(&s.Interactive, s)
	BindStatefulInteractive(&s.StatefulInteractive, s)
	BindParent(&s.Parent, s)
	BindFluent(&s.Fluent, s)
	return s
}

// TrackFocus tracks handle's focus state for the element and makes it focusable.
func (m *Interactive[S]) TrackFocus(handle FocusHandle) S {
	ex := m.self.Interactivity().ensureExtra()
	if prev, ok := ex.trackedFocusHandle.Get(); ok {
		prev.Release()
	}
	cloned := handle.Clone()
	ex.focusable = true
	ex.trackedFocusHandle = Some(cloned)
	ex.trackedFocusDropRegistered = deferCurrentArenaDrop(cloned.Release)
	return m.self
}

// TabStop sets whether the element is a tab stop.
func (m *Interactive[S]) TabStop(tabStop bool) S {
	i := m.self.Interactivity()
	if !tabStop && i.extra == nil {
		return m.self
	}
	i.ensureExtra().tabStop = tabStop
	return m.self
}

// TabIndex sets the element's tab index, making it focusable and a tab stop.
func (m *Interactive[S]) TabIndex(index int) S {
	ex := m.self.Interactivity().ensureExtra()
	ex.focusable = true
	ex.tabIndex = Some(index)
	ex.tabStop = true
	return m.self
}

// ScrollPadding insets the area a scroll container keeps a revealed element inside, as CSS
// scroll-padding does: Window.ScrollIntoView and keyboard focus changes scroll so the focused
// descendant clears these edges (for example a fade over the bottom edge). It has no effect on
// an element that does not scroll (D-FOCUSREVEAL).
func (m *Interactive[S]) ScrollPadding(padding Edges[Pixels]) S {
	m.self.Interactivity().ensureExtra().scrollPadding = padding
	return m.self
}

// TabGroup makes the element a tab group, with tab index 0 unless one is set.
func (m *Interactive[S]) TabGroup() S {
	ex := m.self.Interactivity().ensureExtra()
	ex.tabGroup = true
	if ex.tabIndex.IsNone() {
		ex.tabIndex = Some(0)
	}
	return m.self
}

// FocusTrap restricts Tab and Shift-Tab traversal to this element's subtree while painted.
func (m *Interactive[S]) FocusTrap() S {
	m.self.Interactivity().FocusTrap()
	return m.self
}

// FocusTrapWhen conditionally restricts Tab and Shift-Tab traversal to this element's subtree.
func (m *Interactive[S]) FocusTrapWhen(active bool) S {
	m.self.Interactivity().FocusTrapWhen(active)
	return m.self
}

// KeyContext sets the element's key context; a string is parsed and a parse error is logged.
func (m *Interactive[S]) KeyContext[C ~string | KeyContext](keyContext C) S {
	switch v := any(keyContext).(type) {
	case KeyContext:
		m.self.Interactivity().ensureExtra().keyContext = Some(v)
	default:
		parsed, err := KeyContextParse(reflect.ValueOf(keyContext).String())
		if err != nil {
			gpuiutil.LogErr(err)
		} else {
			m.self.Interactivity().ensureExtra().keyContext = Some(parsed)
		}
	}
	return m.self
}

// Hover sets the style applied while the element is hovered.
func (m *Interactive[S]) Hover(f func(style *StyleRefinement) *StyleRefinement) S {
	ex := m.self.Interactivity().ensureExtra()
	if gpuiutil.DebugAssertions && ex.hoverStyle != nil {
		panic("hover style already set")
	}
	ex.hoverStyle = f(&StyleRefinement{})
	return m.self
}

// GroupHover sets the style applied while the named group is hovered.
func (m *Interactive[S]) GroupHover(groupName SharedString, f func(style *StyleRefinement) *StyleRefinement) S {
	m.self.Interactivity().ensureExtra().groupHoverStyle = &GroupStyle{Group: groupName, Style: f(&StyleRefinement{})}
	return m.self
}

// OnMouseDown binds listener to the mouse down event for button, during the bubble phase.
func (m *Interactive[S]) OnMouseDown(button MouseButton, listener func(event *MouseDownEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMouseDown(button, listener)
	return m.self
}

// DebugSelector sets a selector tests use to find the element; it is ignored without debug assertions.
func (m *Interactive[S]) DebugSelector(f func() string) S {
	if gpuiutil.DebugAssertions {
		m.self.Interactivity().ensureExtra().debugSelector = Some(f())
	}
	return m.self
}

// CaptureAnyMouseDown binds listener to the mouse down event for any button, during the capture phase.
func (m *Interactive[S]) CaptureAnyMouseDown(listener func(event *MouseDownEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureAnyMouseDown(listener)
	return m.self
}

// OnAnyMouseDown binds listener to the mouse down event for any button, during the bubble phase.
func (m *Interactive[S]) OnAnyMouseDown(listener func(event *MouseDownEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnAnyMouseDown(listener)
	return m.self
}

// OnMouseUp binds listener to the mouse up event for button, during the bubble phase.
func (m *Interactive[S]) OnMouseUp(button MouseButton, listener func(event *MouseUpEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMouseUp(button, listener)
	return m.self
}

// CaptureAnyMouseUp binds listener to the mouse up event for any button, during the capture phase.
func (m *Interactive[S]) CaptureAnyMouseUp(listener func(event *MouseUpEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureAnyMouseUp(listener)
	return m.self
}

// OnMousePressure binds listener to the mouse pressure event, during the bubble phase.
func (m *Interactive[S]) OnMousePressure(listener func(event *MousePressureEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMousePressure(listener)
	return m.self
}

// CaptureMousePressure binds listener to the mouse pressure event, during the capture phase.
func (m *Interactive[S]) CaptureMousePressure(listener func(event *MousePressureEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureMousePressure(listener)
	return m.self
}

// OnMouseDownOut binds listener to mouse downs outside the element, during the capture phase.
func (m *Interactive[S]) OnMouseDownOut(listener func(event *MouseDownEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMouseDownOut(listener)
	return m.self
}

// OnMouseUpOut binds listener to mouse ups of button outside the element, during the capture phase.
func (m *Interactive[S]) OnMouseUpOut(button MouseButton, listener func(event *MouseUpEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMouseUpOut(button, listener)
	return m.self
}

// OnMouseMove binds listener to the mouse move event, during the bubble phase.
func (m *Interactive[S]) OnMouseMove(listener func(event *MouseMoveEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMouseMove(listener)
	return m.self
}

// OnMouseExit binds listener to the mouse exit event, during the bubble phase.
func (m *Interactive[S]) OnMouseExit(listener func(event *MouseExitEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnMouseExit(listener)
	return m.self
}

// OnFileDropExit binds listener to FileDropEventExited while the element is hovered.
func (m *Interactive[S]) OnFileDropExit(listener func(event FileDropEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnFileDropExit(listener)
	return m.self
}

// OnDragMove binds listener to mouse moves during a drag of type T.
func (m *Interactive[S]) OnDragMove[T any](listener func(event *DragMoveEvent[T], window *Window, cx *App)) S {
	m.self.Interactivity().OnDragMove(listener)
	return m.self
}

// OnScroll binds listener to scroll events during the bubble phase.
func (m *Interactive[S]) OnScroll(listener func(event *ScrollEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnScroll(listener)
	return m.self
}

// OnScrollWheel is the former name of OnScroll.
//
// Deprecated: renamed to OnScroll.
func (m *Interactive[S]) OnScrollWheel(listener func(event *ScrollEvent, window *Window, cx *App)) S {
	return m.OnScroll(listener)
}

// OnPinch binds listener to pinch gesture events during the bubble phase.
func (m *Interactive[S]) OnPinch(listener func(event *PinchEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnPinch(listener)
	return m.self
}

// OnBackGesture binds listener to back-navigation gestures that start over this element.
func (m *Interactive[S]) OnBackGesture(listener func(event *BackGestureEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnBackGesture(listener)
	return m.self
}

// CapturePinch binds listener to pinch gesture events during the capture phase.
func (m *Interactive[S]) CapturePinch(listener func(event *PinchEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CapturePinch(listener)
	return m.self
}

// OnRotate binds listener to rotation gesture events during the bubble phase.
func (m *Interactive[S]) OnRotate(listener func(event *RotateEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnRotate(listener)
	return m.self
}

// CaptureRotate binds listener to rotation gesture events during the capture phase.
func (m *Interactive[S]) CaptureRotate(listener func(event *RotateEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureRotate(listener)
	return m.self
}

// CaptureAction binds listener to dispatches of action type A during the capture phase.
func (m *Interactive[S]) CaptureAction[A Action](listener func(action A, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureAction(listener)
	return m.self
}

// OnAction binds listener to dispatches of action type A during the bubble phase.
func (m *Interactive[S]) OnAction[A Action](listener func(action A, window *Window, cx *App)) S {
	m.self.Interactivity().OnAction(listener)
	return m.self
}

// OnBoxedAction binds listener to dispatches of action's type during the bubble phase.
func (m *Interactive[S]) OnBoxedAction(action Action, listener func(action Action, window *Window, cx *App)) S {
	m.self.Interactivity().OnBoxedAction(action, listener)
	return m.self
}

// OnKeyDown binds listener to the key down event during the bubble phase.
func (m *Interactive[S]) OnKeyDown(listener func(event *KeyDownEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnKeyDown(listener)
	return m.self
}

// CaptureKeyDown binds listener to the key down event during the capture phase.
func (m *Interactive[S]) CaptureKeyDown(listener func(event *KeyDownEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureKeyDown(listener)
	return m.self
}

// OnKeyUp binds listener to the key up event during the bubble phase.
func (m *Interactive[S]) OnKeyUp(listener func(event *KeyUpEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnKeyUp(listener)
	return m.self
}

// CaptureKeyUp binds listener to the key up event during the capture phase.
func (m *Interactive[S]) CaptureKeyUp(listener func(event *KeyUpEvent, window *Window, cx *App)) S {
	m.self.Interactivity().CaptureKeyUp(listener)
	return m.self
}

// OnModifiersChanged binds listener to modifier changes.
func (m *Interactive[S]) OnModifiersChanged(listener func(event *ModifiersChangedEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnModifiersChanged(listener)
	return m.self
}

// DragOver sets the style applied while a value of type T is dragged over the element.
func (m *Interactive[S]) DragOver[T any](f func(style *StyleRefinement, value T, window *Window, cx *App) *StyleRefinement) S {
	ex := m.self.Interactivity().ensureExtra()
	ex.dragOverStyles = append(ex.dragOverStyles, dragOverStyle{
		valueType: reflect.TypeFor[T](),
		style: func(currentlyDragged any, window *Window, cx *App) *StyleRefinement {
			return f(&StyleRefinement{}, currentlyDragged.(T), window, cx)
		},
	})
	return m.self
}

// GroupDragOver sets the style applied while a value of type T is dragged over the named group.
func (m *Interactive[S]) GroupDragOver[T any](groupName SharedString, f func(style *StyleRefinement) *StyleRefinement) S {
	ex := m.self.Interactivity().ensureExtra()
	ex.groupDragOverStyles = append(ex.groupDragOverStyles, groupDragOverStyle{
		valueType: reflect.TypeFor[T](),
		style:     GroupStyle{Group: groupName, Style: f(&StyleRefinement{})},
	})
	return m.self
}

// OnDrop binds listener to drops of a value of type T on the element.
func (m *Interactive[S]) OnDrop[T any](listener func(value T, window *Window, cx *App)) S {
	m.self.Interactivity().OnDrop(listener)
	return m.self
}

// CanDrop sets a predicate deciding whether a dragged value can be dropped on the element.
func (m *Interactive[S]) CanDrop(predicate func(value any, window *Window, cx *App) bool) S {
	m.self.Interactivity().CanDrop(predicate)
	return m.self
}

// Occlude blocks mouse interactions with elements behind this one.
func (m *Interactive[S]) Occlude() S {
	m.self.Interactivity().OccludeMouse()
	return m.self
}

// WindowControlArea marks the element as a platform window control area.
func (m *Interactive[S]) WindowControlArea(area WindowControlArea) S {
	m.self.Interactivity().WindowControlArea(area)
	return m.self
}

// BlockMouseExceptScroll blocks mouse interactions except scrolling with elements behind this one.
func (m *Interactive[S]) BlockMouseExceptScroll() S {
	m.self.Interactivity().BlockMouseExceptScroll()
	return m.self
}

// Focus sets the style applied while the element is focused.
func (m *Interactive[S]) Focus(f func(style *StyleRefinement) *StyleRefinement) S {
	m.self.Interactivity().ensureExtra().focusStyle = f(&StyleRefinement{})
	return m.self
}

// InFocus sets the style applied while the element or a descendant is focused.
func (m *Interactive[S]) InFocus(f func(style *StyleRefinement) *StyleRefinement) S {
	m.self.Interactivity().ensureExtra().inFocusStyle = f(&StyleRefinement{})
	return m.self
}

// FocusVisible sets the style applied while the element is focused by keyboard.
func (m *Interactive[S]) FocusVisible(f func(style *StyleRefinement) *StyleRefinement) S {
	m.self.Interactivity().ensureExtra().focusVisibleStyle = f(&StyleRefinement{})
	return m.self
}

// Role overrides the element's accessibility role.
func (m *StatefulInteractive[S]) Role(role a11y.Role) S {
	if gpuiutil.DebugAssertions && role == a11y.RoleGenericContainer {
		panic("GenericContainer is filtered out of the a11y tree and has no effect")
	}
	m.self.Interactivity().ensureExtra().overrideRole = Some(role)
	return m.self
}

// AccessibilityID sets the author-supplied accessibility id.
func (m *StatefulInteractive[S]) AccessibilityID(id SharedString) S {
	m.self.Interactivity().ensureAria().authorID = Some(id)
	return m.self
}

// AriaLabel sets the accessible label.
func (m *StatefulInteractive[S]) AriaLabel(label SharedString) S {
	m.self.Interactivity().ensureAria().label = Some(label)
	return m.self
}

// AriaDescription sets the accessible description.
func (m *StatefulInteractive[S]) AriaDescription(description SharedString) S {
	m.self.Interactivity().ensureAria().description = Some(description)
	return m.self
}

// AriaKeyshortcuts sets the accessible keyboard shortcuts.
func (m *StatefulInteractive[S]) AriaKeyshortcuts(keyshortcuts SharedString) S {
	m.self.Interactivity().ensureAria().keyshortcuts = Some(keyshortcuts)
	return m.self
}

// AriaActiveDescendant reports focus of this element as the active descendant.
func (m *StatefulInteractive[S]) AriaActiveDescendant() S {
	m.self.Interactivity().ensureExtra().reportActiveDescendantFocus = true
	return m.self
}

// A11ySyntheticChildren adds synthetic accessibility nodes below the element.
func (m *StatefulInteractive[S]) A11ySyntheticChildren(f func(builder *A11ySubtreeBuilder)) S {
	m.self.Interactivity().ensureExtra().a11ySyntheticChildren = f
	return m.self
}

// AriaSelected sets the accessible selected state.
func (m *StatefulInteractive[S]) AriaSelected(selected bool) S {
	m.self.Interactivity().ensureAria().selected = Some(selected)
	return m.self
}

// AriaExpanded sets the accessible expanded state.
func (m *StatefulInteractive[S]) AriaExpanded(expanded bool) S {
	m.self.Interactivity().ensureAria().expanded = Some(expanded)
	return m.self
}

// AriaDisabled sets the accessible disabled state.
func (m *StatefulInteractive[S]) AriaDisabled(disabled bool) S {
	m.self.Interactivity().ensureAria().disabled = Some(disabled)
	return m.self
}

// AriaReadOnly sets the accessible read-only state.
func (m *StatefulInteractive[S]) AriaReadOnly(readOnly bool) S {
	m.self.Interactivity().AriaReadOnly(readOnly)
	return m.self
}

// AriaModal sets whether the element is a modal container.
func (m *StatefulInteractive[S]) AriaModal(modal bool) S {
	m.self.Interactivity().AriaModal(modal)
	return m.self
}

// FocusTrapOptions configures focus trapping, automatic focus entry, and focus restoration.
func (m *StatefulInteractive[S]) FocusTrapOptions(options FocusTrapOptions) S {
	m.self.Interactivity().FocusTrapOptions(options)
	return m.self
}

// AriaLive sets the live-region politeness announced when the element's content changes.
func (m *StatefulInteractive[S]) AriaLive(live a11y.Live) S {
	m.self.Interactivity().ensureAria().live = Some(live)
	return m.self
}

// AriaHasPopup sets the kind of popup the element opens.
func (m *StatefulInteractive[S]) AriaHasPopup(popup a11y.HasPopup) S {
	m.self.Interactivity().ensureAria().hasPopup = Some(popup)
	return m.self
}

// AriaToggled sets the accessible toggled state.
func (m *StatefulInteractive[S]) AriaToggled(toggled a11y.Toggled) S {
	m.self.Interactivity().ensureAria().toggled = Some(toggled)
	return m.self
}

// AriaNumericValue sets the accessible numeric value.
func (m *StatefulInteractive[S]) AriaNumericValue(value float64) S {
	m.self.Interactivity().ensureAria().numericValue = Some(value)
	return m.self
}

// AriaNumericValueStep sets the accessible numeric value step.
func (m *StatefulInteractive[S]) AriaNumericValueStep(step float64) S {
	m.self.Interactivity().ensureAria().numericValueStep = Some(step)
	return m.self
}

// AriaValue sets the accessible value.
func (m *StatefulInteractive[S]) AriaValue(value SharedString) S {
	m.self.Interactivity().ensureAria().value = Some(value)
	return m.self
}

// AriaPlaceholder sets the accessible placeholder.
func (m *StatefulInteractive[S]) AriaPlaceholder(placeholder SharedString) S {
	m.self.Interactivity().ensureAria().placeholder = Some(placeholder)
	return m.self
}

// AriaMinNumericValue sets the accessible minimum numeric value.
func (m *StatefulInteractive[S]) AriaMinNumericValue(value float64) S {
	m.self.Interactivity().ensureAria().minNumericValue = Some(value)
	return m.self
}

// AriaMaxNumericValue sets the accessible maximum numeric value.
func (m *StatefulInteractive[S]) AriaMaxNumericValue(value float64) S {
	m.self.Interactivity().ensureAria().maxNumericValue = Some(value)
	return m.self
}

// AriaOrientation sets the accessible orientation.
func (m *StatefulInteractive[S]) AriaOrientation(orientation a11y.Orientation) S {
	m.self.Interactivity().ensureAria().orientation = Some(orientation)
	return m.self
}

// AriaLevel sets the accessible hierarchical level.
func (m *StatefulInteractive[S]) AriaLevel(level int) S {
	m.self.Interactivity().ensureAria().level = Some(level)
	return m.self
}

// AriaPositionInSet sets the accessible position in set.
func (m *StatefulInteractive[S]) AriaPositionInSet(position int) S {
	m.self.Interactivity().ensureAria().positionInSet = Some(position)
	return m.self
}

// AriaSizeOfSet sets the accessible size of set.
func (m *StatefulInteractive[S]) AriaSizeOfSet(size int) S {
	m.self.Interactivity().ensureAria().sizeOfSet = Some(size)
	return m.self
}

// AriaRowIndex sets the accessible row index.
func (m *StatefulInteractive[S]) AriaRowIndex(index int) S {
	m.self.Interactivity().ensureAria().rowIndex = Some(index)
	return m.self
}

// AriaColumnIndex sets the accessible column index.
func (m *StatefulInteractive[S]) AriaColumnIndex(index int) S {
	m.self.Interactivity().ensureAria().columnIndex = Some(index)
	return m.self
}

// AriaRowCount sets the accessible row count.
func (m *StatefulInteractive[S]) AriaRowCount(count int) S {
	m.self.Interactivity().ensureAria().rowCount = Some(count)
	return m.self
}

// AriaColumnCount sets the accessible column count.
func (m *StatefulInteractive[S]) AriaColumnCount(count int) S {
	m.self.Interactivity().ensureAria().columnCount = Some(count)
	return m.self
}

// AriaRequired sets whether the element is required.
func (m *StatefulInteractive[S]) AriaRequired(required bool) S {
	m.self.Interactivity().ensureAria().required = Some(required)
	return m.self
}

// AriaInvalid sets the accessible invalid state.
func (m *StatefulInteractive[S]) AriaInvalid(invalid a11y.Invalid) S {
	m.self.Interactivity().ensureAria().invalid = Some(invalid)
	return m.self
}

// AriaCurrent sets the accessible current state.
func (m *StatefulInteractive[S]) AriaCurrent(current a11y.AriaCurrent) S {
	m.self.Interactivity().ensureAria().current = Some(current)
	return m.self
}

// AriaBusy sets whether the element is busy.
func (m *StatefulInteractive[S]) AriaBusy(busy bool) S {
	m.self.Interactivity().ensureAria().busy = Some(busy)
	return m.self
}

// AriaLiveAtomic sets whether live-region updates are announced atomically.
func (m *StatefulInteractive[S]) AriaLiveAtomic(atomic bool) S {
	m.self.Interactivity().ensureAria().liveAtomic = Some(atomic)
	return m.self
}

// AriaSort sets the accessible sort direction.
func (m *StatefulInteractive[S]) AriaSort(sort a11y.SortDirection) S {
	m.self.Interactivity().ensureAria().sortDirection = Some(sort)
	return m.self
}

// AriaDescribedBy sets the author accessibility ids of elements that describe this element.
func (m *StatefulInteractive[S]) AriaDescribedBy(ids ...SharedString) S {
	m.self.Interactivity().AriaDescribedBy(ids...)
	return m.self
}

// AriaLabelledBy sets the author accessibility ids of elements that label this element.
func (m *StatefulInteractive[S]) AriaLabelledBy(ids ...SharedString) S {
	m.self.Interactivity().AriaLabelledBy(ids...)
	return m.self
}

// AriaControls sets the author accessibility ids of elements controlled by this element.
func (m *StatefulInteractive[S]) AriaControls(ids ...SharedString) S {
	m.self.Interactivity().AriaControls(ids...)
	return m.self
}

// AriaOwns sets the author accessibility ids of elements owned by this element.
func (m *StatefulInteractive[S]) AriaOwns(ids ...SharedString) S {
	m.self.Interactivity().AriaOwns(ids...)
	return m.self
}

// AriaErrorMessage sets the author accessibility id of the element providing an error message for this element.
func (m *StatefulInteractive[S]) AriaErrorMessage(id SharedString) S {
	m.self.Interactivity().AriaErrorMessage(id)
	return m.self
}

// OnA11yAction binds listener to an accessibility action on the element; data is nil when the
// action carries none.
func (m *StatefulInteractive[S]) OnA11yAction(action a11y.Action, listener func(data a11y.ActionData, window *Window, cx *App)) S {
	ex := m.self.Interactivity().ensureExtra()
	ex.a11yActionListeners = append(ex.a11yActionListeners, a11yActionEntry{action: action, listener: listener})
	return m.self
}

// Focusable makes the element focusable.
func (m *StatefulInteractive[S]) Focusable() S {
	m.self.Interactivity().ensureExtra().focusable = true
	return m.self
}

// OverflowScroll makes the element scroll on both axes when its content overflows.
func (m *StatefulInteractive[S]) OverflowScroll() S {
	i := m.self.Interactivity()
	i.BaseStyle.Overflow.X = Some(OverflowScroll)
	i.BaseStyle.Overflow.Y = Some(OverflowScroll)
	return m.self
}

// OverflowXScroll makes the element scroll horizontally when its content overflows.
func (m *StatefulInteractive[S]) OverflowXScroll() S {
	m.self.Interactivity().BaseStyle.Overflow.X = Some(OverflowScroll)
	return m.self
}

// OverflowYScroll makes the element scroll vertically when its content overflows.
func (m *StatefulInteractive[S]) OverflowYScroll() S {
	m.self.Interactivity().BaseStyle.Overflow.Y = Some(OverflowScroll)
	return m.self
}

// RestrictScrollToAxis restricts scrolling to the axis of the input gesture.
func (m *StatefulInteractive[S]) RestrictScrollToAxis() S {
	m.self.Interactivity().BaseStyle.RestrictScrollToAxis = Some(true)
	return m.self
}

// TrackScroll tracks the element's scroll state with scrollHandle.
func (m *StatefulInteractive[S]) TrackScroll(scrollHandle ScrollHandle) S {
	m.self.Interactivity().ensureExtra().trackedScrollHandle = Some(scrollHandle)
	return m.self
}

// AnchorScroll sets the scroll anchor the element scrolls to.
func (m *StatefulInteractive[S]) AnchorScroll(scrollAnchor Option[ScrollAnchor]) S {
	i := m.self.Interactivity()
	if scrollAnchor.IsNone() && i.extra == nil {
		return m.self
	}
	i.ensureExtra().scrollAnchor = scrollAnchor
	return m.self
}

// Active sets the style applied while the element is pressed.
func (m *StatefulInteractive[S]) Active(f func(style *StyleRefinement) *StyleRefinement) S {
	m.self.Interactivity().ensureExtra().activeStyle = f(&StyleRefinement{})
	return m.self
}

// GroupActive sets the style applied while the named group is pressed.
func (m *StatefulInteractive[S]) GroupActive(groupName SharedString, f func(style *StyleRefinement) *StyleRefinement) S {
	m.self.Interactivity().ensureExtra().groupActiveStyle = &GroupStyle{Group: groupName, Style: f(&StyleRefinement{})}
	return m.self
}

// OnClick binds listener to the click event.
func (m *StatefulInteractive[S]) OnClick(listener func(event *ClickEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnClick(listener)
	return m.self
}

// OnAuxClick binds listener to the auxiliary (middle) click event.
func (m *StatefulInteractive[S]) OnAuxClick(listener func(event *ClickEvent, window *Window, cx *App)) S {
	m.self.Interactivity().OnAuxClick(listener)
	return m.self
}

// OnDrag starts a drag of value when the element is dragged, rendering the view constructor builds.
func (m *StatefulInteractive[S]) OnDrag[T, W any](value T, constructor func(value T, offset Point[Pixels], window *Window, cx *App) Entity[W]) S {
	m.self.Interactivity().OnDrag(value, constructor)
	return m.self
}

// DragThreshold sets how far the pointer must move before OnDrag starts a drag (default 2 px).
func (m *StatefulInteractive[S]) DragThreshold(threshold Pixels) S {
	m.self.Interactivity().DragThreshold(threshold)
	return m.self
}

// ExternalDragPayload sets how the drag started by OnDrag resolves its platform payload.
func (m *StatefulInteractive[S]) ExternalDragPayload[T any](resolver func(value T, window *Window, cx *App) (ExternalDragPayload, bool)) S {
	m.self.Interactivity().ExternalDragPayload(resolver)
	return m.self
}

// OnHover binds listener to hover changes of the element.
func (m *StatefulInteractive[S]) OnHover(listener func(hovered bool, window *Window, cx *App)) S {
	m.self.Interactivity().OnHover(listener)
	return m.self
}

// OnBoundsChanged registers a listener invoked during prepaint on first layout and whenever the
// element's bounds change.
func (m *StatefulInteractive[S]) OnBoundsChanged(f func(bounds Bounds[Pixels], window *Window, cx *App)) S {
	m.self.Interactivity().OnBoundsChanged(f)
	return m.self
}

// OnSizeChanged registers a listener invoked during prepaint on first layout and whenever the
// element's size changes, ignoring origin shifts.
func (m *StatefulInteractive[S]) OnSizeChanged(f func(size Size[Pixels], window *Window, cx *App)) S {
	m.self.Interactivity().OnSizeChanged(f)
	return m.self
}

// HoverListenerMode sets how the hover listener decides whether the element is hovered.
func (m *StatefulInteractive[S]) HoverListenerMode(mode HoverListenerMode) S {
	m.self.Interactivity().HoverListenerMode(mode)
	return m.self
}

// Tooltip sets the tooltip shown while the element is hovered.
func (m *StatefulInteractive[S]) Tooltip(buildTooltip func(window *Window, cx *App) AnyView) S {
	m.self.Interactivity().Tooltip(buildTooltip)
	return m.self
}

// HoverableTooltip sets a tooltip that stays visible while the mouse is over it.
func (m *StatefulInteractive[S]) HoverableTooltip(buildTooltip func(window *Window, cx *App) AnyView) S {
	m.self.Interactivity().HoverableTooltip(buildTooltip)
	return m.self
}

// TooltipShowDelay sets the delay before the tooltip is shown.
func (m *StatefulInteractive[S]) TooltipShowDelay(delay time.Duration) S {
	m.self.Interactivity().TooltipShowDelay(delay)
	return m.self
}

type mouseDownListener func(event *MouseDownEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type mouseUpListener func(event *MouseUpEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type mousePressureListener func(event *MousePressureEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type mouseMoveListener func(event *MouseMoveEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type mouseExitListener func(event *MouseExitEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type fileDropExitListener func(event FileDropEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type scrollListener func(event *ScrollEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type pinchListener func(event *PinchEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type rotateListener func(event *RotateEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type backGestureListener func(event *BackGestureEvent, phase DispatchPhase, hitbox *Hitbox, window *Window, cx *App)

type clickListener func(event *ClickEvent, window *Window, cx *App)

// HoverListenerMode is how an element's hover listener decides whether it is hovered.
type HoverListenerMode uint8

const (
	// HoverListenerModeInputModalityAware treats the element as unhovered while keyboard input is active.
	HoverListenerModeInputModalityAware HoverListenerMode = iota
	// HoverListenerModeInputModalityIndependent follows the mouse position regardless of input modality.
	HoverListenerModeInputModalityIndependent
)

// String formats the mode like upstream's Debug.
func (m HoverListenerMode) String() string {
	switch m {
	case HoverListenerModeInputModalityAware:
		return "InputModalityAware"
	case HoverListenerModeInputModalityIndependent:
		return "InputModalityIndependent"
	}
	return "HoverListenerMode(" + strconv.Itoa(int(m)) + ")"
}

func (m HoverListenerMode) isHovered(hitbox *Hitbox, window *Window) bool {
	if m == HoverListenerModeInputModalityIndependent {
		return hitbox.ID.isHoveredIgnoringLastInput(window)
	}
	return hitbox.IsHovered(window)
}

type dragListener struct {
	value           any
	render          func(value any, offset Point[Pixels], window *Window, cx *App) AnyView
	externalPayload externalDragPayloadResolver
}

type externalDragPayloadResolver func(value any, window *Window, cx *App) (ExternalDragPayload, bool)

type dropListener func(value any, window *Window, cx *App)

type canDropPredicate func(value any, window *Window, cx *App) bool

type tooltipBuilder struct {
	build     func(window *Window, cx *App) AnyView
	hoverable bool
}

type keyDownListener func(event *KeyDownEvent, phase DispatchPhase, window *Window, cx *App)

type keyUpListener func(event *KeyUpEvent, phase DispatchPhase, window *Window, cx *App)

type actionListener func(action any, phase DispatchPhase, window *Window, cx *App)

type actionListenerEntry struct {
	actionType reflect.Type
	listener   actionListener
}

type dropListenerEntry struct {
	valueType reflect.Type
	listener  dropListener
}

type dragOverStyle struct {
	valueType reflect.Type
	style     func(value any, window *Window, cx *App) *StyleRefinement
}

type groupDragOverStyle struct {
	valueType reflect.Type
	style     GroupStyle
}

// NewDiv constructs a Div, the basic container element.
func NewDiv() *Div {
	d := &Div{}
	d.interactivity.sourceLocation = debugCallerSourceLocation(1)
	BindStyled(&d.Styled, d)
	BindInteractive(&d.Interactive, d)
	BindInteractiveID(&d.InteractiveID, d)
	BindParent(&d.Parent, d)
	BindFluent(&d.Fluent, d)
	return d
}

// Div is the basic container element.
type Div struct {
	Styled[*Div]
	Interactive[*Div]
	InteractiveID[*Div]
	Parent[*Div]
	Fluent[*Div]
	interactivity     Interactivity
	children          []AnyElement
	prepaintListener  func(childBounds []Bounds[Pixels], window *Window, cx *App)
	imageCache        ImageCacheProvider
	prepaintOrderFunc func(window *Window, cx *App) []int
}

// OnChildrenPrepainted sets a listener receiving the bounds of the children after prepaint.
func (d *Div) OnChildrenPrepainted(listener func(childBounds []Bounds[Pixels], window *Window, cx *App)) *Div {
	d.prepaintListener = listener
	return d
}

// ImageCache sets the image cache provider for the div's subtree.
func (d *Div) ImageCache(cache ImageCacheProvider) *Div {
	d.imageCache = cache
	return d
}

// WithDynamicPrepaintOrder sets a function returning the order in which children are prepainted.
func (d *Div) WithDynamicPrepaintOrder(orderFn func(window *Window, cx *App) []int) *Div {
	d.prepaintOrderFunc = orderFn
	return d
}

// DivFrameState is the request-layout state of a Div.
type DivFrameState struct {
	childLayoutIDs []LayoutID
	style          Style
	hasStyle       bool
}

// DivInspectorState is the inspector state of a Div.
type DivInspectorState struct {
	// BaseStyle is the div's base style.
	BaseStyle *StyleRefinement
	// Bounds are the div's bounds.
	Bounds Bounds[Pixels]
	// ContentSize is the size of the div's content.
	ContentSize Size[Pixels]
}

// Style returns the div's base style refinement.
func (d *Div) Style() *StyleRefinement {
	return &d.interactivity.BaseStyle
}

// Interactivity returns the div's interactivity.
func (d *Div) Interactivity() *Interactivity {
	return &d.interactivity
}

// Extend adds child elements.
func (d *Div) Extend(elements []AnyElement) {
	d.children = append(d.children, elements...)
}

func (d *Div) appendChild(element AnyElement) {
	d.children = append(d.children, element)
}

func (d *Div) appendChildren(children []IntoElement) {
	if len(children) == 0 {
		return
	}
	d.children = slices.Grow(d.children, len(children))
	for _, child := range children {
		d.children = append(d.children, child.IntoAnyElement())
	}
}

type ariaProperties struct {
	authorID         Option[SharedString]
	label            Option[SharedString]
	description      Option[SharedString]
	keyshortcuts     Option[SharedString]
	selected         Option[bool]
	expanded         Option[bool]
	disabled         Option[bool]
	readOnly         Option[bool]
	modal            Option[bool]
	live             Option[a11y.Live]
	hasPopup         Option[a11y.HasPopup]
	toggled          Option[a11y.Toggled]
	numericValue     Option[float64]
	minNumericValue  Option[float64]
	maxNumericValue  Option[float64]
	numericValueStep Option[float64]
	value            Option[SharedString]
	placeholder      Option[SharedString]
	orientation      Option[a11y.Orientation]
	level            Option[int]
	positionInSet    Option[int]
	sizeOfSet        Option[int]
	rowIndex         Option[int]
	columnIndex      Option[int]
	rowCount         Option[int]
	columnCount      Option[int]
	required         Option[bool]
	invalid          Option[a11y.Invalid]
	current          Option[a11y.AriaCurrent]
	busy             Option[bool]
	liveAtomic       Option[bool]
	sortDirection    Option[a11y.SortDirection]
	describedBy      []SharedString
	labelledBy       []SharedString
	controls         []SharedString
	owns             []SharedString
	errorMessage     Option[SharedString]
}

func (a *ariaProperties) hasRelations() bool {
	return len(a.describedBy) > 0 ||
		len(a.labelledBy) > 0 ||
		len(a.controls) > 0 ||
		len(a.owns) > 0 ||
		a.errorMessage.IsSome()
}

func (a *ariaProperties) pendingRelations(nodeID a11y.NodeID) a11yPendingRelations {
	return a11yPendingRelations{
		nodeID:       nodeID,
		describedBy:  a.describedBy,
		labelledBy:   a.labelledBy,
		controls:     a.controls,
		owns:         a.owns,
		errorMessage: a.errorMessage,
	}
}

type interactivityExtra struct {
	tooltipID                   Option[TooltipID]
	keyContext                  Option[KeyContext]
	focusable                   bool
	trackedFocusHandle          Option[FocusHandle]
	trackedFocusDropRegistered  bool
	trackedScrollHandle         Option[ScrollHandle]
	scrollAnchor                Option[ScrollAnchor]
	scrollOffset                *Point[Pixels]
	ongoingScroll               *OngoingScroll
	group                       Option[SharedString]
	focusStyle                  *StyleRefinement
	inFocusStyle                *StyleRefinement
	focusVisibleStyle           *StyleRefinement
	hoverStyle                  *StyleRefinement
	groupHoverStyle             *GroupStyle
	activeStyle                 *StyleRefinement
	groupActiveStyle            *GroupStyle
	dragOverStyles              []dragOverStyle
	groupDragOverStyles         []groupDragOverStyle
	mouseDownListeners          []mouseDownListener
	mouseUpListeners            []mouseUpListener
	mousePressureListeners      []mousePressureListener
	mouseMoveListeners          []mouseMoveListener
	mouseExitListeners          []mouseExitListener
	fileDropExitListeners       []fileDropExitListener
	scrollListeners             []scrollListener
	pinchListeners              []pinchListener
	rotateListeners             []rotateListener
	backGestureListeners        []backGestureListener
	keyDownListeners            []keyDownListener
	keyUpListeners              []keyUpListener
	modifiersChangedListeners   []modifiersChangedListener
	actionListeners             []actionListenerEntry
	dropListeners               []dropListenerEntry
	canDropPredicate            canDropPredicate
	clickListeners              []clickListener
	auxClickListeners           []clickListener
	dragListener                *dragListener
	dragThreshold               Pixels
	hoverListener               func(hovered bool, window *Window, cx *App)
	hoverListenerMode           HoverListenerMode
	boundsChangedListener       func(bounds Bounds[Pixels], window *Window, cx *App)
	sizeChangedListener         func(size Size[Pixels], window *Window, cx *App)
	tooltipBuilder              *tooltipBuilder
	tooltipShowDelay            Option[time.Duration]
	tooltipOptions              TooltipOptions
	windowControl               Option[WindowControlArea]
	hitboxBehavior              HitboxBehavior
	tabIndex                    Option[int]
	tabGroup                    bool
	tabStop                     bool
	focusTrap                   bool
	focusTrapOptions            Option[focusTrapConfig]
	scrollPadding               Edges[Pixels]
	a11yActionListeners         []a11yActionEntry
	a11ySyntheticChildren       func(builder *A11ySubtreeBuilder)
	reportActiveDescendantFocus bool
	hidden                      bool
	overrideRole                Option[a11y.Role]
	aria                        *ariaProperties
	debugSelector               Option[string]
}

// Interactivity powers the general-purpose interactivity of the Div element.
type Interactivity struct {
	// ElementID is the element's id, required for the stateful subset of the interactivity.
	ElementID Option[ElementID]
	// Active is whether the element was clicked; present only after layout.
	Active Option[bool]
	// Hovered is whether the element was hovered; present only after paint if a hitbox was created.
	Hovered     Option[bool]
	contentSize Size[Pixels]
	// BaseStyle is the element's style before focus, active and other modifications.
	BaseStyle      StyleRefinement
	sourceLocation *SourceLocation
	extra          *interactivityExtra
}

// InteractiveElement is implemented by elements that embed the Interactive mixin.
type InteractiveElement interface {
	Interactivity() *Interactivity
}

// Interactive is the InteractiveElement mixin; bind it with BindInteractive.
type Interactive[S InteractiveElement] struct {
	self S
}

// BindInteractive binds an Interactive mixin to the element that embeds it.
func BindInteractive[S InteractiveElement](m *Interactive[S], self S) {
	m.self = self
}

// InteractiveID carries InteractiveElement's ID method, which cannot live on Interactive (D-IDMIXIN); bind it with BindInteractiveID.
type InteractiveID[S InteractiveElement] struct {
	self S
}

// BindInteractiveID binds an InteractiveID mixin to the element that embeds it.
func BindInteractiveID[S InteractiveElement](m *InteractiveID[S], self S) {
	m.self = self
}

// StatefulInteractiveElement is implemented by stateful interactive elements.
type StatefulInteractiveElement interface {
	InteractiveElement
}

// StatefulInteractive is the StatefulInteractiveElement mixin; bind it with BindStatefulInteractive.
type StatefulInteractive[S StatefulInteractiveElement] struct {
	self S
}

// BindStatefulInteractive binds a StatefulInteractive mixin to the element that embeds it.
func BindStatefulInteractive[S StatefulInteractiveElement](m *StatefulInteractive[S], self S) {
	m.self = self
}
