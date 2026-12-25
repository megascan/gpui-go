package main

import (
	"testing"
	"time"

	"github.com/megascan/gpui-go"
)

func TestMoveEntityBetweenWindows_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(NewHelloWorld)
		defer view.Release()

		cx.SimulateResize(gpui.NewSize(gpui.Px(500.0), gpui.Px(500.0)))
		cx.RunUntilParked()

		tc.Cx().Executor().AdvanceClock(time.Second)
		cx.RunUntilParked()

		if ticks := view.ReadWith(tc.Cx(), func(h *HelloWorld, _ *gpui.App) uint32 { return h.tickCount }); ticks < 1 {
			t.Fatalf("tickCount = %d, want >= 1", ticks)
		}

		view.Update(tc.Cx(), func(_ *HelloWorld, cx *gpui.Context[HelloWorld]) {
			cx.Emit(MoveToNewWindow{})
		})
		tc.Cx().RunUntilParked()

		if moves := view.ReadWith(tc.Cx(), func(h *HelloWorld, _ *gpui.App) uint32 { return h.moveCount }); moves != 1 {
			t.Fatalf("moveCount = %d, want 1", moves)
		}

		tc.Cx().Update(func(cx *gpui.App) {
			for _, handle := range cx.Windows() {
				_ = handle.Update(cx, func(_ gpui.AnyView, window *gpui.Window, _ *gpui.App) {
					window.RemoveWindow()
				})
			}
		})
		tc.Cx().RunUntilParked()
	})
}
