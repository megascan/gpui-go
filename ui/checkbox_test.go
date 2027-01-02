package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func TestCheckState_NextAndToggled(t *testing.T) {
	if Unchecked.Next() != Checked {
		t.Fatalf("Unchecked.Next() = %v, want Checked", Unchecked.Next())
	}
	if Checked.Next() != Unchecked {
		t.Fatalf("Checked.Next() = %v, want Unchecked", Checked.Next())
	}
	if Indeterminate.Next() != Checked {
		t.Fatalf("Indeterminate.Next() = %v, want Checked", Indeterminate.Next())
	}
	if Unchecked.Toggled() != a11y.ToggledFalse || Checked.Toggled() != a11y.ToggledTrue || Indeterminate.Toggled() != a11y.ToggledMixed {
		t.Fatalf("unexpected Toggled mappings: %v %v %v", Unchecked.Toggled(), Checked.Toggled(), Indeterminate.Toggled())
	}
	if Unchecked.String() != "Unchecked" || Checked.String() != "Checked" || Indeterminate.String() != "Indeterminate" {
		t.Fatalf("unexpected String values: %q %q %q", Unchecked.String(), Checked.String(), Indeterminate.String())
	}
}

type checkboxHost struct {
	focus        gpui.FocusHandle
	state        CheckState
	disabled     bool
	changes      int
	parentSpaces int
	parentEnters int
	lastState    CheckboxState
}

func (h *checkboxHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *checkboxHost) Render(window *gpui.Window, cx *gpui.Context[checkboxHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	cb := Checkbox(CheckboxOptions{
		ID:          gpui.ElementIDName("cb"),
		State:       h.state,
		Label:       "Accept terms",
		FocusHandle: &h.focus,
		Disabled:    h.disabled,
		OnChange: func(next CheckState, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *checkboxHost, cx *gpui.Context[checkboxHost]) {
				h.state = next
				h.changes++
				cx.Notify()
			})
		},
		Style: CheckboxStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st CheckboxState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el.W(gpui.Px(160)).H(gpui.Px(28))
			},
		},
	}, window, cx.App)

	return gpui.NewDiv().
		SizeFull().
		OnKeyDown(func(ev *gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *checkboxHost, _ *gpui.Context[checkboxHost]) {
				switch ev.Keystroke.Key {
				case "space":
					h.parentSpaces++
				case "enter":
					h.parentEnters++
				}
			})
		}).
		Child(cb)
}

func TestCheckbox_MouseSpaceA11yAndNotEnter(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[checkboxHost]) *checkboxHost {
			return &checkboxHost{focus: cx.FocusHandle(), state: Indeterminate}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *checkboxHost {
			var h *checkboxHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		cbID, cbNode, ok := findA11yNodeByLabel(update, "Accept terms")
		if !ok {
			t.Fatal("checkbox missing from a11y tree")
		}
		if cbNode.Role() != a11y.RoleCheckBox {
			t.Fatalf("role = %v, want CheckBox", cbNode.Role())
		}
		if tog, ok := cbNode.Toggled(); !ok || tog != a11y.ToggledMixed {
			t.Fatalf("initial toggled = %v (%v), want ToggledMixed", tog, ok)
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(16), gpui.Px(14)), gpui.Modifiers{})
		if read().state != Checked || read().changes != 1 {
			t.Fatalf("after click: state=%v changes=%d, want Checked/1", read().state, read().changes)
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).focus, app)
		})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("enter")
		if read().state != Checked || read().changes != 1 {
			t.Fatalf("Enter must not toggle checkbox: state=%v changes=%d", read().state, read().changes)
		}
		if read().parentEnters != 1 {
			t.Fatalf("Enter should propagate to parent: parentEnters=%d, want 1", read().parentEnters)
		}

		cx.SimulateKeystrokes("space")
		if read().state != Unchecked || read().changes != 2 {
			t.Fatalf("Space should toggle Checked->Unchecked: state=%v changes=%d", read().state, read().changes)
		}
		if read().parentSpaces != 0 {
			t.Fatalf("Space should stop propagation: parentSpaces=%d, want 0", read().parentSpaces)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: cbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().state != Checked || read().changes != 3 {
			t.Fatalf("ActionClick should toggle Unchecked->Checked: state=%v changes=%d", read().state, read().changes)
		}

		update, _ = cx.LastA11yTreeUpdate()
		_, cbNode, ok = findA11yNodeByLabel(update, "Accept terms")
		if !ok {
			t.Fatal("checkbox missing after toggle")
		}
		if tog, ok := cbNode.Toggled(); !ok || tog != a11y.ToggledTrue {
			t.Fatalf("toggled after ActionClick = %v (%v), want ToggledTrue", tog, ok)
		}
	})
}

func TestCheckbox_DisabledBlocksAllInput(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[checkboxHost]) *checkboxHost {
			return &checkboxHost{focus: cx.FocusHandle(), state: Unchecked, disabled: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *checkboxHost {
			var h *checkboxHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(16), gpui.Px(14)), gpui.Modifiers{})
		cx.SimulateKeystrokes("tab space")
		if read().state != Unchecked || read().changes != 0 {
			t.Fatalf("disabled checkbox toggled: state=%v changes=%d", read().state, read().changes)
		}

		cx.ActivateA11y()
		update, _ := cx.LastA11yTreeUpdate()
		cbID, cbNode, ok := findA11yNodeByLabel(update, "Accept terms")
		if !ok {
			t.Fatal("disabled checkbox missing from a11y tree")
		}
		if !cbNode.IsDisabled() {
			t.Fatal("disabled checkbox missing IsDisabled")
		}
		if cbNode.SupportsAction(a11y.ActionClick) {
			t.Fatal("disabled checkbox should not advertise ActionClick")
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: cbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().changes != 0 {
			t.Fatalf("disabled checkbox fired on ActionClick: %d", read().changes)
		}
	})
}

func TestCheckbox_A11yFocusAndClickPreservesModalityWithoutDoubleFire(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[checkboxHost]) *checkboxHost {
			return &checkboxHost{focus: cx.FocusHandle(), state: Unchecked}
		})
		defer view.Release()
		cx.Update(func(w *gpui.Window, _ *gpui.App) { w.ActivateWindow() })
		cx.RunUntilParked()

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(5), gpui.Px(5)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		cbID, _, ok := findA11yNodeByLabel(update, "Accept terms")
		if !ok {
			t.Fatal("checkbox missing from a11y tree")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionFocus,
			TargetNode: cbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			if !w.LastInputWasKeyboard() {
				t.Fatal("expected LastInputWasKeyboard true after ActionFocus")
			}
			if !h.lastState.Focused || !h.lastState.FocusVisible {
				t.Fatalf("CheckboxState = %+v, want Focused=true FocusVisible=true", h.lastState)
			}
		})

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: cbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			if h.state != Checked || h.changes != 1 {
				t.Fatalf("after ActionClick: state=%v changes=%d, want Checked/1", h.state, h.changes)
			}
			if !w.LastInputWasKeyboard() || !h.lastState.FocusVisible {
				t.Fatalf("expected keyboard modality and FocusVisible preserved, state=%+v", h.lastState)
			}
		})
	})
}

type checkboxFocusRingHost struct {
	disabled      bool
	customRing    bool
	disabledFocus gpui.FocusHandle
	hasHandle     bool
}

func (h *checkboxFocusRingHost) Drop(_ *gpui.App) {
	if h.hasHandle {
		h.disabledFocus.Release()
	}
}

func (h *checkboxFocusRingHost) Render(window *gpui.Window, cx *gpui.Context[checkboxFocusRingHost]) gpui.IntoElement {
	var handle *gpui.FocusHandle
	if h.hasHandle {
		handle = &h.disabledFocus
	}
	cb := Checkbox(CheckboxOptions{
		ID:          gpui.ElementIDName("cb-ring"),
		State:       Unchecked,
		Label:       "Subscribe",
		FocusHandle: handle,
		Disabled:    h.disabled,
		Style: CheckboxStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ CheckboxState) *gpui.Stateful[*gpui.Div] {
				el = el.W(gpui.Px(140)).H(gpui.Px(28)).Rounded(gpui.Px(4))
				if h.customRing {
					el = el.FocusVisible(customFocusRing)
				}
				return el
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().P(gpui.Px(16)).Child(cb)
}

func TestCheckbox_DefaultFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[checkboxFocusRingHost]) *checkboxFocusRingHost {
			return &checkboxFocusRingHost{}
		})
		defer view.Release()
		cx.RunUntilParked()

		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring before focus, got %d shadows", len(shadows))
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(40), gpui.Px(30)), gpui.Modifiers{})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring after pointer click, got %d shadows", len(shadows))
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Blur(app)
		})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		assertDefaultFocusRing(t, renderedShadows(cx))
	})
}

func TestCheckbox_DisabledOmitsFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[checkboxFocusRingHost]) *checkboxFocusRingHost {
			return &checkboxFocusRingHost{
				disabled:      true,
				disabledFocus: cx.FocusHandle(),
				hasHandle:     true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled checkbox after tab, got %d shadows", len(shadows))
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).disabledFocus, app)
		})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled checkbox, got %d shadows", len(shadows))
		}
	})
}

func TestCheckbox_CustomFocusVisibleOverridesDefault(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[checkboxFocusRingHost]) *checkboxFocusRingHost {
			return &checkboxFocusRingHost{customRing: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		shadows := renderedShadows(cx)
		if len(shadows) != 1 || shadows[0].Color != customFocusRingColor {
			t.Fatalf("expected 1 custom focus shadow (%+v), got %d shadows (%+v)", customFocusRingColor, len(shadows), shadows)
		}
	})
}

type standaloneCheckboxHost struct {
	state   CheckState
	changes int
}

func (h *standaloneCheckboxHost) Render(window *gpui.Window, cx *gpui.Context[standaloneCheckboxHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	cb := Checkbox(CheckboxOptions{
		ID:        gpui.ElementIDName("standalone-cb"),
		State:     h.state,
		AriaLabel: "Standalone check",
		OnChange: func(next CheckState, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *standaloneCheckboxHost, cx *gpui.Context[standaloneCheckboxHost]) {
				h.state = next
				h.changes++
				cx.Notify()
			})
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().Flex().FlexRow().ItemsStart().Child(cb)
}

func TestCheckbox_DefaultMinTargetSizeAndHitArea(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[standaloneCheckboxHost]) *standaloneCheckboxHost {
			return &standaloneCheckboxHost{state: Unchecked}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, cbNode, ok := findA11yNodeByLabel(update, "Standalone check")
		if !ok {
			t.Fatal("standalone checkbox missing from a11y tree")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		bounds, ok := cbNode.Bounds()
		if !ok {
			t.Fatal("standalone checkbox missing a11y bounds")
		}
		x0, y0 := bounds.X0/float64(scale), bounds.Y0/float64(scale)
		w := (bounds.X1 - bounds.X0) / float64(scale)
		h := (bounds.Y1 - bounds.Y0) / float64(scale)
		if w < 24 || h < 24 {
			t.Fatalf("standalone checkbox a11y bounds = %.1fx%.1f logical px, want >= 24x24", w, h)
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(float32(x0+1)), gpui.Px(float32(y0+1))), gpui.Modifiers{})
		var state CheckState
		var changes int
		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			host := view.Read(app)
			state, changes = host.state, host.changes
		})
		if state != Checked || changes != 1 {
			t.Fatalf("outer-edge hit target click failed: state=%v changes=%d, want Checked/1", state, changes)
		}
	})
}

type checkboxFocusHost struct {
	focus        gpui.FocusHandle
	disabled     bool
	tabIndex     gpui.Option[int]
	autoMounted  bool
	autoDisabled bool
	autoState    CheckboxState
	autoChecked  CheckState
}

func (h *checkboxFocusHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *checkboxFocusHost) Render(window *gpui.Window, cx *gpui.Context[checkboxFocusHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	explicit := Checkbox(CheckboxOptions{
		ID:          gpui.ElementIDName("cb-explicit"),
		State:       Unchecked,
		Label:       "Explicit",
		FocusHandle: &h.focus,
		TabIndex:    h.tabIndex,
		Disabled:    h.disabled,
		Style: CheckboxStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ CheckboxState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(160)).H(gpui.Px(28))
			},
		},
	}, window, cx.App)

	root := gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(gpui.Px(8)).
		Child(explicit)

	if h.autoMounted {
		auto := Checkbox(CheckboxOptions{
			ID:       gpui.ElementIDName("cb-auto"),
			State:    h.autoChecked,
			Label:    "Auto",
			Disabled: h.autoDisabled,
			OnChange: func(next CheckState, _ *gpui.Window, cx *gpui.App) {
				_ = weak.Update(cx, func(h *checkboxFocusHost, cx *gpui.Context[checkboxFocusHost]) {
					h.autoChecked = next
					cx.Notify()
				})
			},
			Style: CheckboxStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], st CheckboxState) *gpui.Stateful[*gpui.Div] {
					h.autoState = st
					return el.W(gpui.Px(160)).H(gpui.Px(28))
				},
			},
		}, window, cx.App)
		root = root.Child(auto)
	}
	return root
}

func TestCheckbox_FocusHandleWritebackAndAutoFocusLifecycle(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[checkboxFocusHost]) *checkboxFocusHost {
			return &checkboxFocusHost{
				focus:       cx.FocusHandle(),
				tabIndex:    gpui.Some(2),
				autoMounted: true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *checkboxFocusHost {
			var h *checkboxFocusHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}
		update := func(fn func(*checkboxFocusHost)) {
			cx.Update(func(_ *gpui.Window, app *gpui.App) {
				view.Update(app, func(h *checkboxFocusHost, cx *gpui.Context[checkboxFocusHost]) {
					fn(h)
					cx.Notify()
				})
			})
			cx.RunUntilParked()
		}

		if !read().focus.TabStop || read().focus.TabIndex != 2 {
			t.Errorf("initial handle = (TabStop=%v, TabIndex=%d), want (true, 2)", read().focus.TabStop, read().focus.TabIndex)
			return
		}
		update(func(h *checkboxFocusHost) { h.disabled = true })
		if read().focus.TabStop {
			t.Errorf("disabled handle TabStop = true, want false")
			return
		}
		update(func(h *checkboxFocusHost) {
			h.disabled = false
			h.tabIndex = gpui.Some(4)
		})
		if !read().focus.TabStop || read().focus.TabIndex != 4 {
			t.Errorf("re-enabled handle = (TabStop=%v, TabIndex=%d), want (true, 4)", read().focus.TabStop, read().focus.TabIndex)
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(16), gpui.Px(48)), gpui.Modifiers{})
		cx.RunUntilParked()
		if !read().autoState.Focused || read().autoState.FocusVisible {
			t.Errorf("auto checkbox after click = %+v, want Focused=true FocusVisible=false", read().autoState)
			return
		}
		if read().autoChecked != Checked {
			t.Errorf("autoChecked after click = %v, want Checked", read().autoChecked)
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(16), gpui.Px(14)), gpui.Modifiers{})
		cx.RunUntilParked()
		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !read().autoState.Focused || !read().autoState.FocusVisible {
			t.Errorf("auto checkbox after Tab = %+v, want Focused=true FocusVisible=true", read().autoState)
			return
		}

		update(func(h *checkboxFocusHost) { h.autoDisabled = true })
		if read().autoState.Focused || read().autoState.FocusVisible {
			t.Errorf("disabled auto checkbox = %+v, want Focused=false FocusVisible=false", read().autoState)
			return
		}
		update(func(h *checkboxFocusHost) { h.autoDisabled = false })
		update(func(h *checkboxFocusHost) { h.autoMounted = false })
	})
}
