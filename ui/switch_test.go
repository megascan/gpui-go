package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

type switchHost struct {
	focus     gpui.FocusHandle
	checked   bool
	disabled  bool
	changes   int
	lastState SwitchState
}

func (h *switchHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *switchHost) Render(window *gpui.Window, cx *gpui.Context[switchHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	sw := Switch(SwitchOptions{
		ID:          gpui.ElementIDName("sw"),
		Checked:     h.checked,
		Label:       "Dark mode",
		FocusHandle: &h.focus,
		Disabled:    h.disabled,
		OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *switchHost, cx *gpui.Context[switchHost]) {
				h.checked = checked
				h.changes++
				cx.Notify()
			})
		},
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st SwitchState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el.W(gpui.Px(160)).H(gpui.Px(28))
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().Child(sw)
}

func TestSwitch_MouseSpaceEnterA11yAndReduceMotion(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchHost]) *switchHost {
			return &switchHost{focus: cx.FocusHandle()}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		read := func() *switchHost {
			var h *switchHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(18), gpui.Px(14)), gpui.Modifiers{})
		if !read().checked || read().changes != 1 {
			t.Fatalf("after click: checked=%v changes=%d", read().checked, read().changes)
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).focus, app)
		})
		cx.RunUntilParked()

		simulateKeyPress(cx, "space")
		if read().checked || read().changes != 2 {
			t.Errorf("after space: checked=%v changes=%d", read().checked, read().changes)
			return
		}

		simulateKeyPress(cx, "enter")
		if !read().checked || read().changes != 3 {
			t.Errorf("after enter: checked=%v changes=%d", read().checked, read().changes)
			return
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		swID, swNode, ok := findA11yNodeByLabel(update, "Dark mode")
		if !ok {
			t.Fatal("switch missing from a11y tree")
		}
		if swNode.Role() != a11y.RoleSwitch {
			t.Fatalf("role = %v, want Switch", swNode.Role())
		}
		if tog, ok := swNode.Toggled(); !ok || tog != a11y.ToggledTrue {
			t.Fatalf("toggled = %v (%v), want ToggledTrue", tog, ok)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: swID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().checked || read().changes != 4 {
			t.Fatalf("after ActionClick: checked=%v changes=%d", read().checked, read().changes)
		}
	})
}

func TestSwitch_DisabledBlocksAllInput(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchHost]) *switchHost {
			return &switchHost{focus: cx.FocusHandle(), disabled: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *switchHost {
			var h *switchHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(18), gpui.Px(14)), gpui.Modifiers{})
		cx.SimulateKeystrokes("tab space enter")
		if read().checked || read().changes != 0 {
			t.Fatalf("disabled switch toggled: checked=%v changes=%d", read().checked, read().changes)
		}

		cx.ActivateA11y()
		update, _ := cx.LastA11yTreeUpdate()
		swID, swNode, ok := findA11yNodeByLabel(update, "Dark mode")
		if !ok {
			t.Fatal("disabled switch missing from a11y tree")
		}
		if !swNode.IsDisabled() || swNode.SupportsAction(a11y.ActionClick) {
			t.Fatal("disabled switch a11y state wrong")
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: swID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().changes != 0 {
			t.Fatalf("disabled switch fired on ActionClick: %d", read().changes)
		}
	})
}

type switchFocusRingHost struct {
	disabled      bool
	customRing    bool
	disabledFocus gpui.FocusHandle
	hasHandle     bool
}

func (h *switchFocusRingHost) Drop(_ *gpui.App) {
	if h.hasHandle {
		h.disabledFocus.Release()
	}
}

func (h *switchFocusRingHost) Render(window *gpui.Window, cx *gpui.Context[switchFocusRingHost]) gpui.IntoElement {
	var handle *gpui.FocusHandle
	if h.hasHandle {
		handle = &h.disabledFocus
	}
	sw := Switch(SwitchOptions{
		ID:          gpui.ElementIDName("sw-ring"),
		Label:       "Notifications",
		FocusHandle: handle,
		Disabled:    h.disabled,
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ SwitchState) *gpui.Stateful[*gpui.Div] {
				el = el.W(gpui.Px(160)).H(gpui.Px(28)).Rounded(gpui.Px(4))
				if h.customRing {
					el = el.FocusVisible(customFocusRing)
				}
				return el
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().P(gpui.Px(16)).Child(sw)
}

func TestSwitch_DefaultFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[switchFocusRingHost]) *switchFocusRingHost {
			return &switchFocusRingHost{}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring before focus, got %d shadows", len(shadows))
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(40), gpui.Px(30)), gpui.Modifiers{})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring after pointer click, got %d shadows", len(shadows))
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		assertDefaultFocusRing(t, renderedShadows(cx))
	})
}

func TestSwitch_DisabledOmitsFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchFocusRingHost]) *switchFocusRingHost {
			return &switchFocusRingHost{
				disabled:      true,
				disabledFocus: cx.FocusHandle(),
				hasHandle:     true,
			}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled switch after tab, got %d shadows", len(shadows))
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).disabledFocus, app)
		})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled switch, got %d shadows", len(shadows))
		}
	})
}

func TestSwitch_CustomFocusVisibleOverridesDefault(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[switchFocusRingHost]) *switchFocusRingHost {
			return &switchFocusRingHost{customRing: true}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		shadows := renderedShadows(cx)
		if len(shadows) != 1 || shadows[0].Color != customFocusRingColor {
			t.Fatalf("expected 1 custom focus shadow (%+v), got %d shadows (%+v)", customFocusRingColor, len(shadows), shadows)
		}
	})
}
