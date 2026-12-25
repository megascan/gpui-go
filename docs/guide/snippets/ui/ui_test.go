package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/ui"
)

func simulateKeyPress(vcx *gpui.VisualTestContext, key string) {
	ks := gpui.Keystroke{Key: key}
	vcx.SimulateEvent(gpui.KeyDownEvent{Keystroke: ks})
	vcx.SimulateEvent(gpui.KeyUpEvent{Keystroke: ks})
	vcx.RunUntilParked()
}

func TestPanel_ControlsAndVirtualGrid(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Panel]) *Panel {
			return NewPanel(100)
		})
		defer view.Release()
		vcx.RunUntilParked()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			p := view.Read(cx)
			if len(p.rendered) == 0 || len(p.rendered) >= 100 {
				t.Fatalf("rendered %d items, want a virtualized subset of 100", len(p.rendered))
			}
			window.ActivateWindow()
			window.FocusNext(cx)
		})
		vcx.RunUntilParked()
		simulateKeyPress(vcx, "enter")

		vcx.Update(func(window *gpui.Window, cx *gpui.App) { window.FocusNext(cx) })
		vcx.RunUntilParked()
		simulateKeyPress(vcx, "space")

		vcx.Update(func(window *gpui.Window, cx *gpui.App) { window.FocusNext(cx) })
		vcx.RunUntilParked()
		simulateKeyPress(vcx, "space")

		vcx.Update(func(_ *gpui.Window, cx *gpui.App) {
			p := view.Read(cx)
			if p.saves != 1 {
				t.Fatalf("saves = %d, want 1", p.saves)
			}
			if p.autoSave != ui.Checked {
				t.Fatalf("autoSave = %v, want Checked", p.autoSave)
			}
			if !p.reduceMotion || !cx.ReduceMotion() {
				t.Fatalf("reduceMotion = %v (app %v), want true", p.reduceMotion, cx.ReduceMotion())
			}
		})
	})
}
