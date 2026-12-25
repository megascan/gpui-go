package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestDataTable_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[DataTable]) *DataTable {
			table := NewDataTable()
			table.generate()
			return table
		})
		defer view.Release()

		cx.SimulateResize(gpui.NewSize(gpui.Px(800.0), gpui.Px(600.0)))
		cx.RunUntilParked()

		visible := view.ReadWith(cx, func(table *DataTable, _ *gpui.App) gpui.Range {
			return table.visibleRange
		})
		if visible.End <= visible.Start {
			t.Fatalf("visibleRange = %v, want non-empty range", visible)
		}

		view.Update(cx, func(table *DataTable, cx *gpui.Context[DataTable]) {
			table.scrollHandle.ScrollToItem(50, gpui.ScrollStrategyTop)
			cx.Notify()
		})
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
