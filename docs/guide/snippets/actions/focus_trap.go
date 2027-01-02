package actions

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// ModalDialog demonstrates FocusTrap, FocusTrapWhen, FocusTrapOptions, AriaModal, and WithFocusTrap.
type ModalDialog struct {
	open     bool
	trigger  gpui.FocusHandle
	cancel   gpui.FocusHandle
	confirm  gpui.FocusHandle
	rawFocus gpui.FocusHandle
	useRaw   bool
}

// NewModalDialog creates a view with an outside trigger and a trapped modal dialog.
func NewModalDialog(cx *gpui.Context[ModalDialog]) *ModalDialog {
	return &ModalDialog{
		trigger:  cx.FocusHandle().WithTabStop(true),
		cancel:   cx.FocusHandle().WithTabStop(true),
		confirm:  cx.FocusHandle().WithTabStop(true),
		rawFocus: cx.FocusHandle().WithTabStop(true),
	}
}

// Drop releases the dialog's focus handles.
func (d *ModalDialog) Drop(_ *gpui.App) {
	d.trigger.Release()
	d.cancel.Release()
	d.confirm.Release()
	d.rawFocus.Release()
}

// Render renders the trigger and, when open, a focus-trapped modal dialog.
func (d *ModalDialog) Render(_ *gpui.Window, _ *gpui.Context[ModalDialog]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Child(
			gpui.NewDiv().
				ID("trigger").
				TrackFocus(d.trigger).
				ChildText("Open dialog"),
		).
		When(d.open && !d.useRaw, func(this *gpui.Div) *gpui.Div {
			return this.Child(
				gpui.NewDiv().
					ID("modal").
					Role(a11y.RoleDialog).
					AriaModal(true).
					FocusTrapOptions(gpui.FocusTrapOptions{
						Active:       true,
						AutoFocus:    true,
						RestoreFocus: true,
						InitialFocus: gpui.Some(d.confirm),
					}).
					Child(gpui.NewDiv().ID("cancel").TrackFocus(d.cancel).ChildText("Cancel")).
					Child(gpui.NewDiv().ID("confirm").TrackFocus(d.confirm).ChildText("Confirm")),
			)
		}).
		When(d.open && d.useRaw, func(this *gpui.Div) *gpui.Div {
			return this.Child(gpui.NewCanvas(
				func(bounds gpui.Bounds[gpui.Pixels], window *gpui.Window, cx *gpui.App) gpui.AnyElement {
					child := gpui.NewDiv().ID("raw-item").TrackFocus(d.rawFocus).ChildText("Trapped").IntoAnyElement()
					child.PrepaintAsRoot(bounds.Origin, gpui.SizeOf[gpui.AvailableSpace]{
						Width:  gpui.AvailableSpaceDefinite(bounds.Size.Width),
						Height: gpui.AvailableSpaceDefinite(bounds.Size.Height),
					}, window, cx)
					return child
				},
				func(_ gpui.Bounds[gpui.Pixels], child gpui.AnyElement, window *gpui.Window, cx *gpui.App) {
					window.WithFocusTrap(true, func(window *gpui.Window) struct{} {
						child.Paint(window, cx)
						return struct{}{}
					})
				},
			).SizeFull())
		})
}

func simpleFocusTrap(active bool, body gpui.IntoElement) *gpui.Div {
	return gpui.NewDiv().
		FocusTrapWhen(active).
		Child(body)
}

func alwaysFocusTrap(body gpui.IntoElement) *gpui.Div {
	return gpui.NewDiv().
		FocusTrap().
		Child(body)
}
