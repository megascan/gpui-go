package actions

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestModalDialog_FocusTrapOptionsAutoFocusAndRestore(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		dialog, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[ModalDialog]) *ModalDialog {
			return NewModalDialog(cx)
		})
		defer dialog.Release()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Focus(dialog.Read(cx).trigger, cx)
		})
		vcx.RunUntilParked()

		dialog.Update(vcx, func(d *ModalDialog, cx *gpui.Context[ModalDialog]) {
			d.open = true
			cx.Notify()
		})
		vcx.RunUntilParked()

		isFocused := func(handle func(*ModalDialog) gpui.FocusHandle) bool {
			return vcx.UpdateR(func(window *gpui.Window, cx *gpui.App) bool {
				return handle(dialog.Read(cx)).IsFocused(window)
			})
		}

		if !isFocused(func(d *ModalDialog) gpui.FocusHandle { return d.confirm }) {
			t.Fatal("confirm button was not auto-focused on dialog open")
		}

		vcx.SimulateKeystrokes("tab")
		if !isFocused(func(d *ModalDialog) gpui.FocusHandle { return d.cancel }) {
			t.Fatal("tab did not wrap inside focus trap to cancel")
		}

		vcx.SimulateKeystrokes("tab")
		if !isFocused(func(d *ModalDialog) gpui.FocusHandle { return d.confirm }) {
			t.Fatal("tab did not cycle back to confirm")
		}

		dialog.Update(vcx, func(d *ModalDialog, cx *gpui.Context[ModalDialog]) {
			d.open = false
			cx.Notify()
		})
		vcx.RunUntilParked()

		if !isFocused(func(d *ModalDialog) gpui.FocusHandle { return d.trigger }) {
			t.Fatal("focus was not restored to trigger after closing dialog")
		}
	})
}

func TestModalDialog_FocusTrapHelpersAndWindowWithFocusTrap(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		_ = simpleFocusTrap(true, gpui.NewDiv().ChildText("trapped"))
		_ = alwaysFocusTrap(gpui.NewDiv().ChildText("trapped"))

		dialog, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[ModalDialog]) *ModalDialog {
			d := NewModalDialog(cx)
			d.open = true
			d.useRaw = true
			return d
		})
		defer dialog.Release()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Focus(dialog.Read(cx).trigger, cx)
		})
		vcx.RunUntilParked()

		vcx.SimulateKeystrokes("tab")
		focused := vcx.UpdateR(func(window *gpui.Window, cx *gpui.App) bool {
			return dialog.Read(cx).rawFocus.IsFocused(window)
		})
		if !focused {
			t.Fatal("WithFocusTrap did not trap Tab onto rawFocus")
		}
	})
}
