package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestCounter_RendersInitialCount(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		counter, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Counter]) *Counter {
			return &Counter{}
		})
		defer counter.Release()
		vcx.RunUntilParked()

		got := counter.ReadWith(vcx, func(c *Counter, _ *gpui.App) int { return c.count })
		if got != 0 {
			t.Fatalf("count = %d, want 0", got)
		}
	})
}
