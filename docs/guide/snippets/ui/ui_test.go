package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestPanel_Render(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Panel]) *Panel {
			return NewPanel([]string{"Alpha", "Beta", "Gamma", "Delta"})
		})
		defer view.Release()

		vcx.RunUntilParked()

		cols := view.ReadWith(vcx, func(p *Panel, _ *gpui.App) int { return p.grid.Columns() })
		if cols < 1 {
			t.Fatalf("grid columns = %d, want >= 1", cols)
		}
	})
}
