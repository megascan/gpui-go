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
