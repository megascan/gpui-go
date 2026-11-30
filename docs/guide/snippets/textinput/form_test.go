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
		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			if got := view.Read(cx).saved; got != "Night " {
				t.Fatalf("saved = %q, want %q", got, "Night ")
			}
		})
	})
}
