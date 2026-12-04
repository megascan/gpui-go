package gpui

import (
	"time"

	"github.com/megascan/gpui-go/scheduler"
)

// PresenceState is what a Presence builder renders: how far the element is between hidden and
// shown, and whether it is leaving.
type PresenceState struct {
	// Visibility is the eased progress from hidden (0) to shown (1); it falls back to 0 while the
	// element exits.
	Visibility float32
	// Exiting reports that present went false and the exit animation is running. The element is
	// painted but takes no input: no hitboxes, mouse or key listeners, tab stops or a11y actions.
	Exiting bool
}

// Presence keeps an element painted after it is removed, so it can animate out, like
// AnimatePresence or CSS exit transitions (D-PRESENCE). Render it every frame with present set to
// whether the element should be shown; the builder runs while the element is shown or exiting,
// and nothing is laid out once the exit finishes.
type Presence struct {
	id      ElementID
	present bool
	initial bool
	enter   Animation
	exit    Animation
	build   func(state PresenceState) AnyElement
}

// NewPresence creates a presence element with a 150ms ease-out enter and a 150ms ease-in exit.
func NewPresence[I ElementIDSource, E IntoElement](id I, present bool, build func(state PresenceState) E) *Presence {
	return &Presence{
		id:      NewElementID(id),
		present: present,
		initial: true,
		enter:   NewAnimation(150 * time.Millisecond).WithEasing(EaseOutQuint()),
		exit:    NewAnimation(150 * time.Millisecond).WithEasing(EaseInQuad),
		build:   func(state PresenceState) AnyElement { return build(state).IntoAnyElement() },
	}
}

// Enter sets the animation run when present becomes true; only its duration and easing are used.
func (p *Presence) Enter(animation Animation) *Presence {
	p.enter = animation
	return p
}

// Exit sets the animation run when present becomes false; only its duration and easing are used.
func (p *Presence) Exit(animation Animation) *Presence {
	p.exit = animation
	return p
}

// Initial sets whether an element present on its first render animates in; the default is true.
func (p *Presence) Initial(animate bool) *Presence {
	p.initial = animate
	return p
}

// EaseInQuad starts slowly and accelerates.
func EaseInQuad(delta float32) float32 {
	return delta * delta
}

type presenceElementState struct {
	target  bool
	start   scheduler.Instant
	from    float32
	visible float32
}

type presenceLayout struct {
	element Option[AnyElement]
	inert   bool
}

// ElementID returns the presence element's id.
func (p *Presence) ElementID() (ElementID, bool) {
	return p.id, true
}

// SourceLocation returns nil.
func (p *Presence) SourceLocation() *SourceLocation {
	return nil
}

// RequestLayout advances the enter or exit animation and lays out the child while it is visible.
func (p *Presence) RequestLayout(globalID *GlobalElementID, _ *InspectorElementID, window *Window, cx *App) (LayoutID, presenceLayout) {
	if globalID == nil {
		panic("called `Option::unwrap()` on a `None` value")
	}
	type result struct {
		layoutID LayoutID
		layout   presenceLayout
	}
	r := window.WithElementState(globalID, func(stateOpt Option[presenceElementState], window *Window) (result, presenceElementState) {
		now := cx.BackgroundExecutor().Now()
		state, ok := stateOpt.Get()
		if !ok {
			state = presenceElementState{target: p.present, start: now, from: 0, visible: 0}
			if p.present && !p.initial {
				state.from, state.visible = 1, 1
			}
		} else if state.target != p.present {
			state = presenceElementState{target: p.present, start: now, from: state.visible, visible: state.visible}
		}

		animation := p.exit
		if state.target {
			animation = p.enter
		}
		progress := float32(1)
		if animation.Duration > 0 && !cx.ReduceMotion() {
			progress = min(durationAsSecsF32(now.SaturatingDurationSince(state.start))/durationAsSecsF32(animation.Duration), 1)
		}
		eased := progress
		if animation.Easing != nil {
			eased = animation.Easing(progress)
		}
		if state.target {
			state.visible = state.from + (1-state.from)*eased
		} else {
			state.visible = state.from * (1 - eased)
		}
		if (state.target && state.from >= 1) || (!state.target && state.from <= 0) {
			progress = 1
		}
		if progress >= 1 {
			if state.target {
				state.visible, state.from = 1, 1
			} else {
				state.visible, state.from = 0, 0
			}
		} else {
			window.RequestAnimationFrame()
		}

		if !state.target && progress >= 1 {
			style := DefaultStyle()
			style.Display = DisplayNone
			return result{layoutID: window.RequestLayout(style, nil, cx), layout: presenceLayout{element: None[AnyElement]()}}, state
		}
		element := p.build(PresenceState{Visibility: state.visible, Exiting: !state.target})
		p.build = nil
		return result{layoutID: element.RequestLayout(window, cx), layout: presenceLayout{element: Some(element), inert: !state.target}}, state
	})
	return r.layoutID, r.layout
}

// Prepaint prepaints the child; an exiting child inserts no hitboxes.
func (p *Presence) Prepaint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], layout *presenceLayout, window *Window, cx *App) struct{} {
	if element := layout.element.AsMut(); element != nil {
		window.withInert(layout.inert, func(window *Window) struct{} {
			element.Prepaint(window, cx)
			return struct{}{}
		})
	}
	return struct{}{}
}

// Paint paints the child; an exiting child registers no listeners.
func (p *Presence) Paint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], layout *presenceLayout, _ *struct{}, window *Window, cx *App) {
	if element := layout.element.AsMut(); element != nil {
		window.withInert(layout.inert, func(window *Window) struct{} {
			element.Paint(window, cx)
			return struct{}{}
		})
	}
}

// IntoAnyElement converts the presence element into an AnyElement.
func (p *Presence) IntoAnyElement() AnyElement {
	return NewAnyElement[presenceLayout, struct{}](p)
}

// IsInert reports whether the element being drawn is inside an exiting Presence, or another
// scope that takes no input; custom elements should then skip hitboxes and listeners.
func (w *Window) IsInert() bool {
	return w.inertDepth > 0
}

func (w *Window) withInert[R any](inert bool, f func(window *Window) R) R {
	if !inert {
		return f(w)
	}
	w.inertDepth++
	defer func() { w.inertDepth-- }()
	return f(w)
}
