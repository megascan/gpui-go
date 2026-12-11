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

type standaloneSwitchHost struct {
	trackHeight gpui.Pixels
}

func (h *standaloneSwitchHost) Render(window *gpui.Window, cx *gpui.Context[standaloneSwitchHost]) gpui.IntoElement {
	sw := Switch(SwitchOptions{
		ID:        gpui.ElementIDName("standalone-sw"),
		Checked:   true,
		AriaLabel: "Standalone switch",
		Style: SwitchStyle{
			TrackHeight: h.trackHeight,
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().Flex().FlexRow().ItemsStart().Child(sw)
}

func TestSwitch_DefaultTargetSizeAndContrast(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[standaloneSwitchHost]) *standaloneSwitchHost {
			return &standaloneSwitchHost{}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, swNode, ok := findA11yNodeByLabel(update, "Standalone switch")
		if !ok {
			t.Fatal("standalone switch missing from a11y tree")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		bounds, ok := swNode.Bounds()
		if !ok {
			t.Fatal("standalone switch missing a11y bounds")
		}
		w := (bounds.X1 - bounds.X0) / float64(scale)
		h := (bounds.Y1 - bounds.Y0) / float64(scale)
		if w < 44 || h < 24 {
			t.Fatalf("default standalone switch a11y bounds = %.1fx%.1f logical px, want >= 44x24", w, h)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *standaloneSwitchHost, cx *gpui.Context[standaloneSwitchHost]) {
				h.trackHeight = gpui.Px(16)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		_, swNode, ok = findA11yNodeByLabel(update, "Standalone switch")
		if !ok {
			t.Fatal("custom switch missing from a11y tree")
		}
		bounds, ok = swNode.Bounds()
		if !ok {
			t.Fatal("custom switch missing a11y bounds")
		}
		if (bounds.Y1-bounds.Y0)/float64(scale) < 24 {
			t.Fatalf("custom short switch root height = %.1f logical px, want >= 24", (bounds.Y1-bounds.Y0)/float64(scale))
		}
	})

	trackBg := divSolidBg(t, defaultSwitchTrack(SwitchState{Checked: true}, defaultSwitchTrackHeight))
	thumbBg := divSolidBg(t, defaultSwitchThumb(SwitchState{Checked: true}, gpui.Px(20)))
	ratio := wcagContrast(thumbBg, trackBg)
	if ratio < 3.0 {
		t.Fatalf("defaultSwitchTrack checked vs defaultSwitchThumb contrast = %.2f:1, want >= 3.0:1", ratio)
	}
}
