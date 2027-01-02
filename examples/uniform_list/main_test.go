package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestUniformList_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[UniformListExample]) *UniformListExample {
			return &UniformListExample{}
		})
		defer view.Release()

		cx.SimulateResize(gpui.NewSize(gpui.Px(300.0), gpui.Px(300.0)))
		cx.RunUntilParked()
		cx.SimulateClick(gpui.NewPoint(gpui.Px(20.0), gpui.Px(10.0)), gpui.Modifiers{})
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
