package slider

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestSettings_RenderAndKeyStep(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Settings]) *Settings {
			return NewSettings()
		})
		defer view.Release()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			view.Read(cx).speed.Focus(0, window, cx)
		})
		vcx.SimulateKeystrokes("right")
		vcx.RunUntilParked()

		lo := view.ReadWith(vcx, func(s *Settings, _ *gpui.App) float64 { return s.lo })
		if lo != 6 {
			t.Fatalf("lo = %v, want 6", lo)
		}
	})
}

func TestNestedModel(t *testing.T) {
	m := nestedModel()
	res := m.Move([]float64{5, 10, 20, 25}, 1, 2)
	if !res.Rejected || res.Values[1] != 5 {
		t.Fatalf("Move = %+v, want stopped at 5 with rejection", res)
	}
}
