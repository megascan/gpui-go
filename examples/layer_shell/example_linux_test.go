package main

import (
	"testing"
	"time"

	"github.com/megascan/gpui-go"
)

func TestLayerShell_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[LayerShellExample]) *LayerShellExample {
			return NewLayerShellExample(cx)
		})

		cx.SimulateResize(gpui.NewSize(gpui.Px(500.0), gpui.Px(200.0)))
		cx.RunUntilParked()

		tc.Cx().Executor().AdvanceClock(500 * time.Millisecond)
		cx.RunUntilParked()

		view.Release()
		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		tc.Cx().RunUntilParked()

		tc.Cx().Executor().AdvanceClock(500 * time.Millisecond)
		tc.Cx().RunUntilParked()
	})
}
