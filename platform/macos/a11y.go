//go:build darwin && !ios

package macos

import (
	"github.com/megascan/gpui-go/a11y"
	a11ymacos "github.com/megascan/gpui-go/a11y/macos"
	"github.com/megascan/gpui-go/internal/apple/objc"
)

type a11yQueuedEvents interface {
	Raise()
}

type a11yAdapter interface {
	UpdateIfActive(updateFactory func() a11y.TreeUpdate) (a11yQueuedEvents, bool)
	UpdateViewFocusState(isFocused bool) (a11yQueuedEvents, bool)
	ViewChildren() objc.ID
	Focus() objc.ID
	HitTest(point objc.CGPoint) objc.ID
	Close()
}

type viewA11yAdapter struct {
	inner             *a11ymacos.Adapter
	activationHandler a11y.ActivationHandler
	borrowed          bool
	closed            bool
}

func newA11yAdapter(view objc.ID, isFocused bool, activationHandler *a11yActivationHandler, actionHandler *a11yActionHandler) a11yAdapter {
	return &viewA11yAdapter{
		inner:             a11ymacos.NewAdapter(view, isFocused, actionHandler),
		activationHandler: activationHandler,
	}
}

func (a *viewA11yAdapter) borrowMut() func() {
	if a.borrowed {
		panic("already borrowed: BorrowMutError")
	}
	a.borrowed = true
	return func() { a.borrowed = false }
}

func (a *viewA11yAdapter) UpdateIfActive(updateFactory func() a11y.TreeUpdate) (a11yQueuedEvents, bool) {
	release := a.borrowMut()
	defer release()
	if a.closed || a.inner == nil {
		return nil, false
	}
	events, ok := a.inner.UpdateIfActive(updateFactory)
	if !ok {
		return nil, false
	}
	return events, true
}

func (a *viewA11yAdapter) UpdateViewFocusState(isFocused bool) (a11yQueuedEvents, bool) {
	release := a.borrowMut()
	defer release()
	if a.closed || a.inner == nil {
		return nil, false
	}
	events, ok := a.inner.UpdateViewFocusState(isFocused)
	if !ok {
		return nil, false
	}
	return events, true
}

func (a *viewA11yAdapter) ViewChildren() objc.ID {
	release := a.borrowMut()
	defer release()
	if a.closed || a.inner == nil {
		return objc.Nil
	}
	return a.inner.ViewChildren(a.activationHandler)
}

func (a *viewA11yAdapter) Focus() objc.ID {
	release := a.borrowMut()
	defer release()
	if a.closed || a.inner == nil {
		return objc.Nil
	}
	return a.inner.Focus(a.activationHandler)
}

func (a *viewA11yAdapter) HitTest(point objc.CGPoint) objc.ID {
	release := a.borrowMut()
	defer release()
	if a.closed || a.inner == nil {
		return objc.Nil
	}
	return a.inner.HitTest(point, a.activationHandler)
}

func (a *viewA11yAdapter) Close() {
	if a.closed {
		return
	}
	release := a.borrowMut()
	a.closed = true
	inner := a.inner
	release()
	if inner != nil {
		inner.Release()
	}
}

func viewA11yAdapterOf(view objc.ID) a11yAdapter {
	windowState, ok := windowStateIfSet(view)
	if !ok || !windowState.TryLock() {
		return nil
	}
	adapter := windowState.a11yAdapter
	windowState.Unlock()
	return adapter
}

func viewAccessibilityChildren(this objc.ID, _ objc.SEL) objc.ID {
	if adapter := viewA11yAdapterOf(this); adapter != nil {
		return adapter.ViewChildren()
	}
	return objc.SendSuper[objc.ID](this, objc.Sel("accessibilityChildren"))
}

func viewAccessibilityFocusedUIElement(this objc.ID, _ objc.SEL) objc.ID {
	if adapter := viewA11yAdapterOf(this); adapter != nil {
		return adapter.Focus()
	}
	return objc.SendSuper[objc.ID](this, objc.Sel("accessibilityFocusedUIElement"))
}

func viewAccessibilityHitTest(this objc.ID, _ objc.SEL, point objc.CGPoint) objc.ID {
	if adapter := viewA11yAdapterOf(this); adapter != nil {
		return adapter.HitTest(point)
	}
	return objc.SendSuper[objc.ID](this, objc.Sel("accessibilityHitTest:"), point)
}

func shouldForwardWindowFocus(window, firstResponder objc.ID) bool {
	return firstResponder == objc.Nil || firstResponder == window
}

func windowAccessibilityFocusedUIElement(this objc.ID, _ objc.SEL) objc.ID {
	firstResponder := objc.Send[objc.ID](this, objc.Sel("firstResponder"))
	if shouldForwardWindowFocus(this, firstResponder) {
		if windowState, ok := windowStateIfSet(this); ok && windowState.TryLock() {
			nativeView := windowState.nativeView
			windowState.Unlock()
			if nativeView != objc.Nil {
				return objc.Send[objc.ID](nativeView, objc.Sel("accessibilityFocusedUIElement"))
			}
		}
	}
	return objc.SendSuper[objc.ID](this, objc.Sel("accessibilityFocusedUIElement"))
}
