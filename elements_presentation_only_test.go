package gpui

import (
	"testing"

	"github.com/megascan/gpui-go/a11y"
)

type presentationOnlyEmptyView struct{}

func (*presentationOnlyEmptyView) Render(_ *Window, _ *Context[presentationOnlyEmptyView]) IntoElement {
	return NewDiv()
}

func TestPresentationOnly_NestedScope(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[presentationOnlyEmptyView]) *presentationOnlyEmptyView {
			return &presentationOnlyEmptyView{}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.Update(func(window *Window, _ *App) {
			if window.IsPresentationOnly() {
				t.Fatal("expected IsPresentationOnly false initially")
			}
			window.WithPresentationOnly(func(window *Window) struct{} {
				if !window.IsPresentationOnly() {
					t.Fatal("expected IsPresentationOnly true inside outer scope")
				}
				window.WithPresentationOnly(func(window *Window) struct{} {
					if !window.IsPresentationOnly() {
						t.Fatal("expected IsPresentationOnly true inside nested scope")
					}
					return struct{}{}
				})
				if !window.IsPresentationOnly() {
					t.Fatal("expected IsPresentationOnly still true after nested scope exits")
				}
				return struct{}{}
			})
			if window.IsPresentationOnly() {
				t.Fatal("expected IsPresentationOnly false after outer scope exits")
			}
		})
	})
}

type presentationOnlyOverlayView struct {
	focus         FocusHandle
	deferOverlay  bool
	clicks        []string
	keyPresses    int
	a11yClicks    int
	overlayActive bool
}

func (v *presentationOnlyOverlayView) Render(_ *Window, cx *Context[presentationOnlyOverlayView]) IntoElement {
	weak := cx.WeakEntity()
	canonical := NewDiv().
		ID("canonical").
		W(Px(100)).
		H(Px(40)).
		Role(a11y.RoleButton).
		AriaLabel("Shared Control").
		TrackFocus(v.focus).
		OnKeyDown(func(_ *KeyDownEvent, _ *Window, cx *App) {
			_ = weak.Update(cx, func(v *presentationOnlyOverlayView, _ *Context[presentationOnlyOverlayView]) {
				v.keyPresses++
			})
		}).
		OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, cx *App) {
			_ = weak.Update(cx, func(v *presentationOnlyOverlayView, _ *Context[presentationOnlyOverlayView]) {
				v.a11yClicks++
			})
		}).
		OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
			_ = weak.Update(cx, func(v *presentationOnlyOverlayView, _ *Context[presentationOnlyOverlayView]) {
				v.clicks = append(v.clicks, "canonical")
			})
		})

	root := NewDiv().SizeFull().Relative().Child(canonical)
	if !v.overlayActive {
		return root
	}

	makeOverlay := func() IntoElement {
		btn := NewDiv().
			ID("overlay-copy").
			W(Px(100)).
			H(Px(40)).
			Role(a11y.RoleButton).
			AriaLabel("Shared Control").
			TrackFocus(v.focus).
			OnKeyDown(func(_ *KeyDownEvent, _ *Window, cx *App) {
				_ = weak.Update(cx, func(v *presentationOnlyOverlayView, _ *Context[presentationOnlyOverlayView]) {
					v.keyPresses++
				})
			}).
			OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, cx *App) {
				_ = weak.Update(cx, func(v *presentationOnlyOverlayView, _ *Context[presentationOnlyOverlayView]) {
					v.a11yClicks++
				})
			}).
			OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
				_ = weak.Update(cx, func(v *presentationOnlyOverlayView, _ *Context[presentationOnlyOverlayView]) {
					v.clicks = append(v.clicks, "overlay")
				})
			})
		if v.deferOverlay {
			return NewDeferred(btn)
		}
		return btn
	}

	overlayCanvas := NewCanvas(
		func(bounds Bounds[Pixels], window *Window, cx *App) AnyElement {
			el := makeOverlay().IntoAnyElement()
			window.WithPresentationOnly(func(window *Window) struct{} {
				space := SizeOf[AvailableSpace]{
					Width:  AvailableSpaceDefinite(bounds.Size.Width),
					Height: AvailableSpaceDefinite(bounds.Size.Height),
				}
				el.PrepaintAsRoot(bounds.Origin, space, window, cx)
				return struct{}{}
			})
			return el
		},
		func(_ Bounds[Pixels], el AnyElement, window *Window, cx *App) {
			window.WithPresentationOnly(func(window *Window) struct{} {
				el.Paint(window, cx)
				return struct{}{}
			})
		},
	).Absolute().Top(Px(60)).Left(Px(0)).W(Px(100)).H(Px(40))

	return root.Child(overlayCanvas)
}

func TestPresentationOnly_SkipsA11yFocusTabStopsAndKeyboardKeepsPointer(t *testing.T) {
	for _, tc := range []struct {
		name         string
		deferOverlay bool
	}{
		{name: "direct", deferOverlay: false},
		{name: "deferred", deferOverlay: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			RunTest(t, func(tr *TestRun) {
				view, cx := tr.Cx().AddWindowView(func(_ *Window, cx *Context[presentationOnlyOverlayView]) *presentationOnlyOverlayView {
					return &presentationOnlyOverlayView{
						focus:         cx.FocusHandle().WithTabStop(true),
						deferOverlay:  tc.deferOverlay,
						overlayActive: true,
					}
				})
				cx.RunUntilParked()
				var focus FocusHandle
				cx.Update(func(_ *Window, cx *App) {
					focus = view.Read(cx).focus
				})
				defer func() {
					focus.Release()
					view.Release()
				}()

				cx.ActivateA11y()
				cx.Update(func(window *Window, cx *App) {
					window.ActivateWindow()
					focus.Focus(window, cx)
					window.Refresh()
				})
				cx.RunUntilParked()

				update, ok := cx.LastA11yTreeUpdate()
				if !ok {
					t.Fatal("missing a11y tree update")
				}
				buttonCount := 0
				for _, entry := range update.Nodes {
					if entry.Node.Role() == a11y.RoleButton {
						if label, ok := entry.Node.Label(); ok && label == "Shared Control" {
							buttonCount++
						}
					}
				}
				if buttonCount != 1 {
					t.Fatalf("a11y button count = %d, want 1", buttonCount)
				}

				cx.Update(func(window *Window, _ *App) {
					if got := len(window.renderedFrame.tabStops.insertionHistory); got != 1 {
						t.Fatalf("tabStops count = %d, want 1", got)
					}
				})

				cx.SimulateKeystrokes("a")
				cx.Update(func(_ *Window, cx *App) {
					if got := view.Read(cx).keyPresses; got != 1 {
						t.Fatalf("keyPresses = %d, want 1", got)
					}
				})

				cx.SimulateClick(NewPoint(Px(20), Px(70)), Modifiers{})
				cx.Update(func(_ *Window, cx *App) {
					got := view.Read(cx).clicks
					if len(got) != 1 || got[0] != "overlay" {
						t.Fatalf("clicks = %v, want [overlay]", got)
					}
				})
			})
		})
	}
}
