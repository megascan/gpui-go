package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestWindowMovable_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(window *gpui.Window, cx *gpui.Context[ExampleWindow]) *ExampleWindow {
			focusHandle := cx.FocusHandle()
			focusHandle.Focus(window, cx.App)
			return &ExampleWindow{
				label:       "Native titlebar, movable",
				focusHandle: focusHandle,
			}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.SimulateResize(gpui.NewSize(gpui.Px(420.0), gpui.Px(280.0)))
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
