package gpui

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

func a11yTestNode() a11y.Node {
	return a11y.NewNode(a11y.RoleGenericContainer)
}

func a11yTestNewBuilder() *a11yNodeBuilder {
	builder := newA11yNodeBuilder()
	builder.beginFrame(nil)
	return &builder
}

func a11yTestNewA11y() *windowA11y {
	flag := new(atomic.Bool)
	flag.Store(true)
	a := newWindowA11y(flag, false, None[SharedString]())
	a.beginFrame()
	return &a
}

func a11yTestShouldPanicInDebug(t *testing.T, expected string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if !gpuiutil.DebugAssertions {
			if r != nil {
				t.Fatalf("unexpected panic: %v", r)
			}
			return
		}
		if r == nil {
			t.Fatalf("expected a panic containing %q", expected)
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, expected) {
			t.Fatalf("panic %v does not contain %q", r, expected)
		}
	}()
	f()
}

func a11yTestAssert(t *testing.T, cond bool) {
	t.Helper()
	if !cond {
		t.Fatal("assertion failed")
	}
}

func TestA11y_AccessibilityEnabledIsIndependentOfActivation(t *testing.T) {
	for _, forceDisabled := range []bool{false, true} {
		for _, active := range []bool{false, true} {
			flag := new(atomic.Bool)
			flag.Store(active)
			a := newWindowA11y(flag, forceDisabled, None[SharedString]())
			a.syncActiveFlag()
			if a.isEnabled() != !forceDisabled {
				t.Fatalf("isEnabled = %v", a.isEnabled())
			}
			if a.isActive() != (!forceDisabled && active) {
				t.Fatalf("isActive = %v", a.isActive())
			}
		}
	}
}

func TestA11y_ActiveDescendantHonoredWhenContainerFocused(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.setActiveDescendant(item)
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != item {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantHonoredForDeepDescendant(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, group, item := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, builder.push(group, a11yTestNode()))
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.setActiveDescendant(item)
	builder.pop()
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != item {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantIgnoredWhenFocusInOtherSubtree(t *testing.T) {
	builder := a11yTestNewBuilder()
	focusedContainer, focusedLeaf := a11y.NodeID(1), a11y.NodeID(2)
	otherContainer, otherItem := a11y.NodeID(3), a11y.NodeID(4)
	a11yTestAssert(t, builder.push(focusedContainer, a11yTestNode()))
	a11yTestAssert(t, builder.push(focusedLeaf, a11yTestNode()))
	builder.setFocus(focusedLeaf)
	builder.pop()
	builder.pop()
	a11yTestAssert(t, builder.push(otherContainer, a11yTestNode()))
	a11yTestAssert(t, builder.push(otherItem, a11yTestNode()))
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != focusedLeaf {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantIgnoredWhenNothingFocused(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != rootNodeID {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_RegularFocusUsedWhenNoActiveDescendant(t *testing.T) {
	builder := a11yTestNewBuilder()
	focused := a11y.NodeID(1)
	a11yTestAssert(t, builder.push(focused, a11yTestNode()))
	builder.setFocus(focused)
	builder.pop()
	update := builder.finalize()
	if update.Focus != focused {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_FocusIsAncestorExcludesSelfAndNonAncestors(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
}

func TestA11y_MultipleActiveDescendantClaimsPanicInDebug(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "active descendant claimed by multiple nodes", func() {
		builder := a11yTestNewBuilder()
		builder.setActiveDescendant(1)
		builder.setActiveDescendant(2)
	})
}

func TestA11y_SettingFocusTwicePanicsInDebug(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "set_focus called more than once", func() {
		builder := a11yTestNewBuilder()
		builder.setFocus(1)
		builder.setFocus(2)
	})
}

func TestA11y_SetFocusWithoutSetFocusable(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "was not registered with set_focusable", func() {
		a := a11yTestNewA11y()
		node := a11y.NodeID(1)
		a11yTestAssert(t, a.nodes.push(node, a11yTestNode()))
		a.setFocus(node)
	})
}

func TestA11y_SetActiveDescendantOnFocusedNode(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "on the focused node", func() {
		a := a11yTestNewA11y()
		node := a11y.NodeID(1)
		a11yTestAssert(t, a.nodes.push(node, a11yTestNode()))
		a.setFocusable(node, FocusID(0))
		a.setFocus(node)
		a.setActiveDescendant(node)
	})
}

func TestA11y_TwoSiblingsClaimingActiveDescendant(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "active descendant claimed by multiple nodes", func() {
		a := a11yTestNewA11y()
		container, first, second := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
		a11yTestAssert(t, a.nodes.push(container, a11yTestNode()))
		a.setFocusable(container, FocusID(0))
		a.setFocus(container)
		a11yTestAssert(t, a.nodes.push(first, a11yTestNode()))
		a.setActiveDescendant(first)
		a.nodes.pop()
		a11yTestAssert(t, a.nodes.push(second, a11yTestNode()))
		a.setActiveDescendant(second)
		a.nodes.pop()
		a.nodes.pop()
	})
}

func TestA11y_ActiveDescendantInUnfocusedSubtreeKeepsRealFocus(t *testing.T) {
	a := a11yTestNewA11y()
	na, nb, nc := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
	a11yTestAssert(t, a.nodes.push(na, a11yTestNode()))
	a.setFocusable(na, FocusID(0))
	a.setFocus(na)
	a.nodes.pop()
	a11yTestAssert(t, a.nodes.push(nb, a11yTestNode()))
	a11yTestAssert(t, a.nodes.push(nc, a11yTestNode()))
	a.setActiveDescendant(nc)
	a.nodes.pop()
	a.nodes.pop()
	update := a.endFrame(frameDebugInfo{})
	if update.Focus != na {
		t.Fatalf("focus = %v", update.Focus)
	}
	if _, ok := a.debugTreeJSON(); !ok {
		t.Fatal("no debug tree captured")
	}
}

type a11yHiddenDivView struct {
	hiddenMode      string
	parentFocus     FocusHandle
	childFocus      FocusHandle
	syntheticCalled int
	siblingBounds   Bounds[Pixels]
}

func (v *a11yHiddenDivView) Drop(*App) {
	v.parentFocus.Release()
	v.childFocus.Release()
}

func (v *a11yHiddenDivView) Render(_ *Window, _ *Context[a11yHiddenDivView]) IntoElement {
	hiddenDiv := NewDiv().
		ID("hidden-parent").
		H(Px(50)).
		Role(a11y.RoleGroup).
		AriaLabel("hidden-parent").
		TrackFocus(v.parentFocus).
		OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, _ *App) {}).
		A11ySyntheticChildren(func(builder *A11ySubtreeBuilder) {
			v.syntheticCalled++
			node := a11y.NewNode(a11y.RoleLabel)
			node.SetLabel("synthetic-hidden")
			builder.PushChild(builder.SyntheticNodeID("syn"), node)
		}).
		Child(
			NewDiv().
				ID("hidden-child").
				H(Px(20)).
				Role(a11y.RoleButton).
				AriaLabel("hidden-child").
				TrackFocus(v.childFocus).
				OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, _ *App) {}),
		).
		Child(
			NewDeferred(
				NewDiv().
					ID("hidden-deferred").
					H(Px(20)).
					Role(a11y.RoleButton).
					AriaLabel("hidden-deferred"),
			),
		).
		ChildText("hidden-text")

	switch v.hiddenMode {
	case "display_none":
		hiddenDiv = hiddenDiv.Hidden()
	case "visibility_hidden":
		hiddenDiv = hiddenDiv.Invisible()
	}

	sibling := NewDiv().
		ID("visible-sibling").
		H(Px(20)).
		Role(a11y.RoleButton).
		AriaLabel("visible-sibling").
		OnBoundsChanged(func(bounds Bounds[Pixels], _ *Window, _ *App) {
			v.siblingBounds = bounds
		})

	return NewDiv().Flex().FlexCol().SizeFull().Child(hiddenDiv).Child(sibling)
}

func TestA11y_HiddenAndInvisibleDivsExcludedFromTreeAndFocus(t *testing.T) {
	for _, mode := range []string{"display_none", "visibility_hidden"} {
		t.Run(mode, func(t *testing.T) {
			cx := TestAppContextSingle()
			defer cx.Close()

			var view *a11yHiddenDivView
			winHandle := cx.AddWindow(func(_ *Window, cx *Context[a11yHiddenDivView]) *a11yHiddenDivView {
				view = &a11yHiddenDivView{
					hiddenMode:  mode,
					parentFocus: cx.FocusHandle().WithTabStop(true),
					childFocus:  cx.FocusHandle().WithTabStop(true),
				}
				return view
			})
			win := winHandle.AnyWindowHandle

			var tw *TestWindow
			divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
				tw = window.platformWindow.(*TestWindow)
				tw.ActivateA11y()
				window.Focus(view.parentFocus, cx)
			})
			divTestDraw(cx, win)

			update, ok := tw.LastA11yTreeUpdate()
			if !ok {
				t.Fatal("expected a11y tree update")
			}

			var labels []string
			for _, entry := range update.Nodes {
				if entry.ID == rootNodeID {
					continue
				}
				if label, ok := entry.Node.Label(); ok {
					labels = append(labels, label)
				} else {
					labels = append(labels, entry.Node.Role().String())
				}
			}
			if len(labels) != 1 || labels[0] != "visible-sibling" {
				t.Fatalf("mode=%s: a11y nodes = %v, want only [visible-sibling]", mode, labels)
			}
			if view.syntheticCalled != 0 {
				t.Fatalf("mode=%s: synthetic children called %d times for hidden div, want 0", mode, view.syntheticCalled)
			}

			divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
				if len(window.a11y.focusIDs) != 0 {
					t.Fatalf("mode=%s: focusIDs = %v, want empty", mode, window.a11y.focusIDs)
				}
				if len(window.a11y.actionListeners) != 0 {
					t.Fatalf("mode=%s: actionListeners = %v, want empty", mode, window.a11y.actionListeners)
				}
			})

			if mode == "visibility_hidden" && view.siblingBounds.Origin.Y < Px(50) {
				t.Fatalf("visibility_hidden did not preserve layout space: sibling Y = %v, want >= 50", view.siblingBounds.Origin.Y)
			}
			if mode == "display_none" && view.siblingBounds.Origin.Y != Px(0) {
				t.Fatalf("display_none occupied layout space: sibling Y = %v, want 0", view.siblingBounds.Origin.Y)
			}
		})
	}
}
