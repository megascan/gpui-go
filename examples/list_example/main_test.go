package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestListExample_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[BottomListDemo]) *BottomListDemo {
			return NewBottomListDemo()
		})
		defer view.Release()

		cx.SimulateResize(gpui.NewSize(gpui.Px(400.0), gpui.Px(500.0)))
		cx.RunUntilParked()

		view.Update(cx, func(d *BottomListDemo, cx *gpui.Context[BottomListDemo]) {
			d.listState.ScrollTo(gpui.ListOffset{ItemIx: 10})
			cx.Notify()
		})
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
