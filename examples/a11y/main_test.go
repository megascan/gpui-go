package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestA11y_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		tc.Cx().Update(func(cx *gpui.App) {
			cx.BindKeys([]gpui.KeyBinding{
				gpui.NewKeyBinding("tab", Tab{}, gpui.None[string]()),
				gpui.NewKeyBinding("shift-tab", TabPrev{}, gpui.None[string]()),
			})
		})

		view, cx := tc.Cx().AddWindowView(NewA11yDemo)
		defer view.Release()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.SimulateResize(gpui.NewSize(gpui.Px(500.0), gpui.Px(400.0)))
		cx.RunUntilParked()

		cx.DispatchAction(Tab{})
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
