package textinput

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestForm_TypeAndSubmit(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(NewForm)
		defer view.Release()
		cx.SimulateInput("Night mode")
		cx.SimulateKeystrokes("ctrl-backspace enter")
		cx.SimulateKeystrokes("down")
		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f := view.Read(cx)
			if f.saved != "Night " || !f.jumped {
				t.Fatalf("saved = %q, jumped = %v", f.saved, f.jumped)
			}
		})
	})
}
