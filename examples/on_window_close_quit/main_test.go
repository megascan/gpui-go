package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestOnWindowCloseQuit_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		tc.Cx().Update(func(cx *gpui.App) {
			cx.BindKeys([]gpui.KeyBinding{
				gpui.NewKeyBinding("cmd-w", CloseWindow{}, gpui.None[string]()),
			})
		})

		view, cx := tc.Cx().AddWindowView(func(window *gpui.Window, cx *gpui.Context[ExampleWindow]) *ExampleWindow {
			focusHandle := cx.FocusHandle()
			focusHandle.Focus(window, cx.App)
			return &ExampleWindow{focusHandle: focusHandle}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.SimulateResize(gpui.NewSize(gpui.Px(500.0), gpui.Px(500.0)))
		cx.RunUntilParked()

		cx.DispatchAction(CloseWindow{})
		cx.RunUntilParked()

		if count := tc.Cx().UpdateR(func(cx *gpui.App) int { return len(cx.Windows()) }); count != 0 {
			t.Fatalf("open windows = %d, want 0", count)
		}
	})
}
