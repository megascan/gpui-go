package gpui

import (
	"slices"
	"testing"
)

type focusNavView struct {
	handles map[string]FocusHandle
	order   []string
	onKey   func(event *KeyDownEvent, window *Window, cx *App)
}

func newFocusNavView(cx *Context[focusNavView], createOrder []string, paintOrder []string) *focusNavView {
	v := &focusNavView{handles: map[string]FocusHandle{}, order: paintOrder}
	for _, key := range createOrder {
		v.handles[key] = cx.FocusHandle().WithTabStop(true)
	}
	return v
}

func (v *focusNavView) Drop(*App) {
	for _, h := range v.handles {
		h.Release()
	}
}

func (v *focusNavView) Render(*Window, *Context[focusNavView]) IntoElement {
	root := NewDiv().Size(Px(400)).Flex().FlexCol()
	if v.onKey != nil {
		root = root.OnKeyDown(v.onKey)
	}
	for _, key := range v.order {
		root = root.Child(NewDiv().H(Px(20)).TrackFocus(v.handles[key]))
	}
	return root
}

func focusNavFocusedKey(v *focusNavView, window *Window) string {
	for key, h := range v.handles {
		if h.IsFocused(window) {
			return key
		}
	}
	return ""
}

func TestFocusNavigation_EqualTabIndicesFollowPaintOrder(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusNavView]) *focusNavView {
			return newFocusNavView(cx, []string{"body1", "body2", "header"}, []string{"header", "body1", "body2"})
		})
		defer view.Release()
		cx.RunUntilParked()

		var got []string
		for range 4 {
			cx.Update(func(window *Window, cx *App) { window.FocusNext(cx) })
			cx.RunUntilParked()
			cx.Update(func(window *Window, cx *App) { got = append(got, focusNavFocusedKey(view.Read(cx), window)) })
		}
		want := []string{"header", "body1", "body2", "header"}
		if !slices.Equal(got, want) {
			t.Fatalf("FocusNext order = %v, want %v", got, want)
		}
	})
}

func focusNavKeys(t *testing.T, cx *VisualTestContext, view Entity[focusNavView], keys ...string) []string {
	t.Helper()
	var got []string
	for _, k := range keys {
		cx.SimulateKeystrokes(k)
		cx.Update(func(window *Window, cx *App) { got = append(got, focusNavFocusedKey(view.Read(cx), window)) })
	}
	return got
}

func TestFocusNavigation_TabMovesFocusByDefault(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusNavView]) *focusNavView {
			return newFocusNavView(cx, []string{"a", "b", "c"}, []string{"a", "b", "c"})
		})
		defer view.Release()
		cx.RunUntilParked()

		got := focusNavKeys(t, cx, view, "tab", "tab", "shift-tab", "shift-tab", "shift-tab")
		want := []string{"a", "b", "a", "c", "b"}
		if !slices.Equal(got, want) {
			t.Fatalf("focus after keys = %v, want %v", got, want)
		}
	})
}

func TestFocusNavigation_TabNavigationCanBeDisabled(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(window *Window, cx *Context[focusNavView]) *focusNavView {
			window.SetTabNavigation(false)
			return newFocusNavView(cx, []string{"a", "b"}, []string{"a", "b"})
		})
		defer view.Release()
		cx.RunUntilParked()

		if got := focusNavKeys(t, cx, view, "tab"); got[0] != "" {
			t.Fatalf("focus = %q with tab navigation off, want none", got[0])
		}
		cx.Update(func(window *Window, _ *App) {
			if window.TabNavigation() {
				t.Fatal("TabNavigation() = true after SetTabNavigation(false)")
			}
		})
	})
}

func TestFocusNavigation_HandledTabDoesNotMoveFocus(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tabs := 0
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusNavView]) *focusNavView {
			v := newFocusNavView(cx, []string{"a", "b"}, []string{"a", "b"})
			v.onKey = func(event *KeyDownEvent, _ *Window, cx *App) {
				if event.Keystroke.Key == "tab" {
					tabs++
					cx.StopPropagation()
				}
			}
			return v
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).handles["a"], cx) })
		cx.RunUntilParked()

		if got := focusNavKeys(t, cx, view, "tab"); got[0] != "a" || tabs != 1 {
			t.Fatalf("focus = %q, listener saw %d tabs; want a, 1", got[0], tabs)
		}
	})
}

func TestFocusNavigation_TabBindingWinsOverDefault(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusNavView]) *focusNavView {
			return newFocusNavView(cx, []string{"a", "b"}, []string{"a", "b"})
		})
		defer view.Release()
		actions := 0
		cx.Update(func(_ *Window, cx *App) {
			cx.BindKeys([]KeyBinding{NewKeyBinding("tab", interactiveTestAction{}, None[string]())})
			cx.OnAction(func(interactiveTestAction, *App) { actions++ })
		})
		cx.RunUntilParked()

		if got := focusNavKeys(t, cx, view, "tab"); got[0] != "" || actions != 1 {
			t.Fatalf("focus = %q, actions = %d; want none, 1", got[0], actions)
		}
	})
}
