package slider

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/slider"
)

func TestSettings_KeyboardMovesThumb(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[Settings]) *Settings {
			cx.SetReduceMotion(true)
			return NewSettings(5, 20)
		})
		defer view.Release()
		vcx.RunUntilParked()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			view.Read(cx).speed.Focus(0, window, cx)
		})
		vcx.SimulateKeystrokes("right")
		vcx.RunUntilParked()

		vcx.Update(func(_ *gpui.Window, cx *gpui.App) {
			s := view.Read(cx)
			if s.lo != 6 || s.hi != 20 {
				t.Fatalf("values = [%v, %v], want [6, 20]", s.lo, s.hi)
			}
		})
	})
}

func TestSettings_NestedModel(t *testing.T) {
	model := slider.Model{Min: 1, Max: 30, Step: 1, Relation: slider.Nested(4)}
	res := model.Move([]float64{5, 10, 20, 25}, 1, 2)
	if !res.Rejected || res.Values[1] != 5 {
		t.Fatalf("Move = %+v, want thumb 1 stopped at 5 with Rejected=true", res)
	}
}
