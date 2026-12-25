package textinput

import (
	"runtime"
	"testing"

	"github.com/megascan/gpui-go"
)

func TestForm_TypeAndSubmit(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(NewForm)
		defer view.Release()
		cx.SimulateInput("Night mode")
		wordDelete := "ctrl-backspace"
		if runtime.GOOS == "darwin" {
			wordDelete = "alt-backspace"
		}
		cx.SimulateKeystrokes(wordDelete + " enter")
		cx.SimulateKeystrokes("down")
		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f := view.Read(cx)
			if f.saved != "Night " || !f.jumped {
				t.Fatalf("saved = %q, jumped = %v", f.saved, f.jumped)
			}
		})
	})
}
