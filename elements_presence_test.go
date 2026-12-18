package gpui

import (
	"testing"
	"time"

	"github.com/megascan/gpui-go/a11y"
)

type presenceTestView struct {
	present  bool
	deferred bool
	clicks   int
	states   []PresenceState
}

func (v *presenceTestView) Render(_ *Window, cx *Context[presenceTestView]) IntoElement {
	presence := NewPresence("menu", v.present, func(state PresenceState) IntoElement {
		v.states = append(v.states, state)
		menu := NewDiv().
			ID("menu-card").
			Absolute().
			Left(Px(20)).
			Top(Px(20)).
			W(Px(100)).
			H(Px(60)).
			Bg(Red()).
			Opacity(state.Visibility).
			OnClick(cx.Listener(func(this *presenceTestView, _ *ClickEvent, _ *Window, _ *Context[presenceTestView]) {
				this.clicks++
			}))
		if v.deferred {
			return NewDeferred(menu)
		}
		return menu
	}).Enter(NewAnimation(100 * time.Millisecond)).Exit(NewAnimation(100 * time.Millisecond))
	return NewDiv().SizeFull().Child(presence)
}

type presenceFixture struct {
	cx     *TestAppContext
	window AnyWindowHandle
	view   *presenceTestView
}

func newPresenceFixture(view *presenceTestView) *presenceFixture {
	cx := TestAppContextSingle()
	window := cx.AddWindow(func(_ *Window, _ *Context[presenceTestView]) *presenceTestView { return view })
	f := &presenceFixture{cx: cx, window: window.AnyWindowHandle, view: view}
	divTestDraw(cx, f.window)
	return f
}

func (f *presenceFixture) set(present bool) {
	f.view.present = present
	divTestUpdateWindow(f.cx, f.window, func(window *Window, _ *App) { window.Refresh() })
	divTestDraw(f.cx, f.window)
}

func (f *presenceFixture) advance(d time.Duration) {
	f.cx.dispatcher.AdvanceClock(d)
	divTestUpdateWindow(f.cx, f.window, func(window *Window, _ *App) { window.Refresh() })
	divTestDraw(f.cx, f.window)
}

func (f *presenceFixture) painted() bool {
	painted := false
	divTestUpdateWindow(f.cx, f.window, func(window *Window, _ *App) {
		for _, q := range window.PaintedQuads() {
			if q.Background.solid.H == Red().H && q.Background.solid.S == Red().S {
				painted = true
			}
		}
	})
	return painted
}

func (f *presenceFixture) click() {
	position := NewPoint(Px(50), Px(40))
	divTestUpdateWindow(f.cx, f.window, func(window *Window, cx *App) {
		window.DispatchEvent(MouseMoveEvent{Position: position}.ToPlatformInput(), cx)
		window.DispatchEvent(MouseDownEvent{Button: MouseButtonLeft, Position: position, ClickCount: 1}.ToPlatformInput(), cx)
		window.DispatchEvent(MouseUpEvent{Button: MouseButtonLeft, Position: position, ClickCount: 1}.ToPlatformInput(), cx)
	})
	f.cx.RunUntilParked()
}

func (f *presenceFixture) last() PresenceState {
	return f.view.states[len(f.view.states)-1]
}

func TestPresence_EntersExitsAndDropsTheElement(t *testing.T) {
	for _, deferred := range []bool{false, true} {
		f := newPresenceFixture(&presenceTestView{deferred: deferred})
		if f.painted() || len(f.view.states) != 0 {
			t.Fatalf("deferred=%v: absent element was built or painted", deferred)
		}

		f.set(true)
		if got := f.last(); got.Visibility != 0 || got.Exiting {
			t.Fatalf("deferred=%v: first enter frame = %+v", deferred, got)
		}
		f.advance(50 * time.Millisecond)
		if got := f.last().Visibility; got < 0.49 || got > 0.51 {
			t.Fatalf("deferred=%v: half-way visibility = %v", deferred, got)
		}
		f.advance(60 * time.Millisecond)
		if got := f.last(); got.Visibility != 1 || got.Exiting {
			t.Fatalf("deferred=%v: entered state = %+v", deferred, got)
		}
		f.click()
		if f.view.clicks != 1 {
			t.Fatalf("deferred=%v: present element did not take the click", deferred)
		}

		f.set(false)
		f.advance(40 * time.Millisecond)
		if got := f.last(); !got.Exiting || got.Visibility <= 0 || got.Visibility >= 1 {
			t.Fatalf("deferred=%v: exiting state = %+v", deferred, got)
		}
		if !f.painted() {
			t.Fatalf("deferred=%v: exiting element is not painted", deferred)
		}
		f.click()
		if f.view.clicks != 1 {
			t.Fatalf("deferred=%v: exiting element took a click", deferred)
		}

		built := len(f.view.states)
		f.advance(70 * time.Millisecond)
		f.advance(time.Millisecond)
		if f.painted() {
			t.Fatalf("deferred=%v: element still painted after the exit", deferred)
		}
		if len(f.view.states) > built+1 {
			t.Fatalf("deferred=%v: builder ran %d times after the exit finished", deferred, len(f.view.states)-built)
		}
		f.cx.Close()
	}
}

func TestPresence_ReversalContinuesFromCurrentVisibility(t *testing.T) {
	f := newPresenceFixture(&presenceTestView{present: true})
	defer f.cx.Close()
	f.advance(200 * time.Millisecond)

	f.set(false)
	f.advance(25 * time.Millisecond)
	mid := f.last().Visibility
	f.set(true)
	if got := f.last(); got.Exiting || got.Visibility != mid {
		t.Fatalf("re-entered state = %+v, want visibility %v", got, mid)
	}
	f.advance(200 * time.Millisecond)
	if got := f.last().Visibility; got != 1 {
		t.Fatalf("visibility after re-entering = %v", got)
	}
}

func TestPresence_ReduceMotionSkipsAnimations(t *testing.T) {
	f := newPresenceFixture(&presenceTestView{})
	defer f.cx.Close()
	f.cx.Update(func(cx *App) { cx.SetReduceMotion(true) })

	f.set(true)
	if got := f.last().Visibility; got != 1 {
		t.Fatalf("enter visibility with reduced motion = %v, want 1", got)
	}
	f.set(false)
	if f.painted() {
		t.Fatal("element painted after removal with reduced motion")
	}
}

type presenceA11yReplacementView struct {
	present          bool
	showReplacement  bool
	deferred         bool
	exitingSynthetic int
	exitingFocus     FocusHandle
	replacementFocus FocusHandle
}

func (v *presenceA11yReplacementView) Drop(*App) {
	v.exitingFocus.Release()
	v.replacementFocus.Release()
}

func (v *presenceA11yReplacementView) Render(_ *Window, _ *Context[presenceA11yReplacementView]) IntoElement {
	presence := NewPresence("slot", v.present, func(state PresenceState) IntoElement {
		panel := NewDiv().
			ID("panel").
			W(Px(100)).
			H(Px(40)).
			Opacity(state.Visibility).
			Role(a11y.RoleButton).
			AriaLabel("exiting-panel").
			TrackFocus(v.exitingFocus).
			OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, _ *App) {}).
			A11ySyntheticChildren(func(builder *A11ySubtreeBuilder) {
				v.exitingSynthetic++
				node := a11y.NewNode(a11y.RoleLabel)
				node.SetLabel("exiting-synthetic")
				builder.PushChild(builder.SyntheticNodeID("syn"), node)
			})
		if v.deferred {
			return NewDeferred(panel)
		}
		return panel
	}).Enter(NewAnimation(100 * time.Millisecond)).Exit(NewAnimation(100 * time.Millisecond))

	root := NewDiv().SizeFull().Child(presence)
	if v.showReplacement {
		replacement := NewDiv().
			ID("slot").
			Child(
				NewDiv().
					ID("panel").
					W(Px(100)).
					H(Px(40)).
					Role(a11y.RoleButton).
					AriaLabel("active-panel").
					TrackFocus(v.replacementFocus),
			)
		root = root.Child(replacement)
	}
	return root
}

func TestPresence_ExitingWithSameElementIDReplacementSkipsA11y(t *testing.T) {
	for _, deferred := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "deferred"}[deferred], func(t *testing.T) {
			cx := TestAppContextSingle()
			defer cx.Close()

			var view *presenceA11yReplacementView
			winHandle := cx.AddWindow(func(_ *Window, cx *Context[presenceA11yReplacementView]) *presenceA11yReplacementView {
				view = &presenceA11yReplacementView{
					present:          true,
					deferred:         deferred,
					exitingFocus:     cx.FocusHandle().WithTabStop(true),
					replacementFocus: cx.FocusHandle().WithTabStop(true),
				}
				return view
			})
			win := winHandle.AnyWindowHandle

			var tw *TestWindow
			divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
				tw = window.platformWindow.(*TestWindow)
				tw.ActivateA11y()
			})
			divTestDraw(cx, win)
			cx.dispatcher.AdvanceClock(150 * time.Millisecond)
			divTestUpdateWindow(cx, win, func(window *Window, _ *App) { window.Refresh() })
			divTestDraw(cx, win)

			if view.exitingSynthetic == 0 {
				t.Fatalf("deferred=%v: expected synthetic children while present", deferred)
			}

			syntheticBeforeExit := view.exitingSynthetic
			view.present = false
			view.showReplacement = true
			divTestUpdateWindow(cx, win, func(window *Window, _ *App) { window.Refresh() })
			divTestDraw(cx, win)
			cx.dispatcher.AdvanceClock(40 * time.Millisecond)
			divTestUpdateWindow(cx, win, func(window *Window, _ *App) { window.Refresh() })
			divTestDraw(cx, win)

			if view.exitingSynthetic != syntheticBeforeExit {
				t.Fatalf("deferred=%v: exiting synthetic children ran during exit (%d -> %d)", deferred, syntheticBeforeExit, view.exitingSynthetic)
			}

			update, ok := tw.LastA11yTreeUpdate()
			if !ok {
				t.Fatalf("deferred=%v: expected a11y tree update", deferred)
			}
			var labels []string
			for _, entry := range update.Nodes {
				if entry.ID == rootNodeID {
					continue
				}
				if label, ok := entry.Node.Label(); ok {
					labels = append(labels, label)
				}
			}
			if len(labels) != 1 || labels[0] != "active-panel" {
				t.Fatalf("deferred=%v: a11y nodes = %v, want only [active-panel]", deferred, labels)
			}

			divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
				if len(window.a11y.actionListeners) != 0 {
					t.Fatalf("deferred=%v: exiting element registered a11y actionListeners: %v", deferred, window.a11y.actionListeners)
				}
			})
		})
	}
}
