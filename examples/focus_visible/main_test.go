package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestFocusVisible_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		tc.Cx().Update(func(cx *gpui.App) {
			cx.BindKeys([]gpui.KeyBinding{
				gpui.NewKeyBinding("tab", Tab{}, gpui.None[string]()),
				gpui.NewKeyBinding("shift-tab", TabPrev{}, gpui.None[string]()),
			})
		})

		view, cx := tc.Cx().AddWindowView(NewExample)
		defer view.Release()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.SimulateResize(gpui.NewSize(gpui.Px(800.0), gpui.Px(600.0)))
		cx.RunUntilParked()

		cx.DispatchAction(Tab{})
		cx.RunUntilParked()

		if got := view.ReadWith(cx, func(e *Example, _ *gpui.App) gpui.SharedString { return e.message }); got != "Pressed Tab - focus-visible border should appear!" {
			t.Fatalf("message = %q, want Tab message", got)
		}

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
