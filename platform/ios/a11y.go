//go:build ios

package ios

import (
	"weak"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	a11yios "github.com/megascan/gpui-go/a11y/ios"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/apple/uikit"
)

type iosActivationHandler struct {
	callback func() (a11y.TreeUpdate, bool)
}

func (h iosActivationHandler) RequestInitialTree() (a11y.TreeUpdate, bool) {
	if h.callback == nil {
		return a11y.TreeUpdate{}, false
	}
	return h.callback()
}

type iosActionHandler struct {
	callback func(request a11y.ActionRequest)
}

func (h iosActionHandler) DoAction(request a11y.ActionRequest) {
	if h.callback != nil {
		h.callback(request)
	}
}

type iosDeactivationHandler struct {
	callback func()
}

func (h iosDeactivationHandler) DeactivateAccessibility() {
	if h.callback != nil {
		h.callback()
	}
}

type iosA11yAdapter struct {
	inner     *a11yios.Adapter
	observers []*objc.Retained
	closed    bool
}

func isAssistiveTechnologyRunning() bool {
	return uikit.UIAccessibilityIsVoiceOverRunning() || uikit.UIAccessibilityIsSwitchControlRunning()
}

func newIosA11yAdapter(view objc.ID, scaleFactor float32, isFocused bool, callbacks gpui.A11yCallbacks) *iosA11yAdapter {
	inner := a11yios.NewAdapter(
		view,
		float64(scaleFactor),
		isFocused,
		iosActivationHandler{callback: callbacks.Activation},
		iosActionHandler{callback: callbacks.Action},
		iosDeactivationHandler{callback: callbacks.Deactivation},
	)
	adapter := &iosA11yAdapter{inner: inner}
	adapter.registerStatusObservers()
	if isAssistiveTechnologyRunning() {
		if events, ok := adapter.inner.SyncAssistiveTechnologyStatus(true); ok {
			events.Raise()
		}
	}
	return adapter
}

func (a *iosA11yAdapter) registerStatusObservers() {
	center := objc.SendClass[objc.ID](objc.GetClass("NSNotificationCenter"), objc.Sel("defaultCenter"))
	mainQueue := objc.SendClass[objc.ID](objc.GetClass("NSOperationQueue"), objc.Sel("mainQueue"))
	weakAdapter := weak.Make(a)

	statusBlock := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
		adapter := weakAdapter.Value()
		if adapter == nil || adapter.closed {
			return
		}
		if events, ok := adapter.inner.SyncAssistiveTechnologyStatus(isAssistiveTechnologyRunning()); ok {
			events.Raise()
		}
	})
	defer statusBlock.Release()

	voObserver := objc.Send[objc.ID](
		center,
		objc.Sel("addObserverForName:object:queue:usingBlock:"),
		uikit.UIAccessibilityVoiceOverStatusDidChangeNotification(),
		objc.Nil,
		mainQueue,
		statusBlock,
	)
	scObserver := objc.Send[objc.ID](
		center,
		objc.Sel("addObserverForName:object:queue:usingBlock:"),
		uikit.UIAccessibilitySwitchControlStatusDidChangeNotification(),
		objc.Nil,
		mainQueue,
		statusBlock,
	)
	a.observers = append(a.observers, objc.RetainObject(voObserver), objc.RetainObject(scObserver))
}

func (a *iosA11yAdapter) UpdateIfActive(updateFactory func() a11y.TreeUpdate) {
	if a == nil || a.closed {
		return
	}
	if events, ok := a.inner.UpdateIfActive(updateFactory); ok {
		events.Raise()
	}
}

func (a *iosA11yAdapter) UpdateViewFocusState(isFocused bool) {
	if a == nil || a.closed {
		return
	}
	if events, ok := a.inner.UpdateViewFocusState(isFocused); ok {
		events.Raise()
	}
}

func (a *iosA11yAdapter) UpdateWindowBounds(scaleFactor float32) {
	if a == nil || a.closed {
		return
	}
	if events, ok := a.inner.UpdateWindowBounds(float64(scaleFactor)); ok {
		events.Raise()
	}
}

func (a *iosA11yAdapter) AccessibilityElements() objc.ID {
	if a == nil || a.closed {
		return objc.Nil
	}
	return a.inner.AccessibilityElements()
}

func (a *iosA11yAdapter) AccessibilityElementCount() objc.NSInteger {
	if a == nil || a.closed {
		return 0
	}
	return a.inner.AccessibilityElementCount()
}

func (a *iosA11yAdapter) AccessibilityElementAtIndex(index objc.NSInteger) objc.ID {
	if a == nil || a.closed {
		return objc.Nil
	}
	return a.inner.AccessibilityElementAtIndex(index)
}

func (a *iosA11yAdapter) IndexOfAccessibilityElement(element objc.ID) objc.NSInteger {
	if a == nil || a.closed {
		return objc.NSNotFound
	}
	return a.inner.IndexOfAccessibilityElement(element)
}

func (a *iosA11yAdapter) Close() {
	if a == nil || a.closed {
		return
	}
	a.closed = true
	observers := a.observers
	a.observers = nil
	center := objc.SendClass[objc.ID](objc.GetClass("NSNotificationCenter"), objc.Sel("defaultCenter"))
	for _, observer := range observers {
		objc.SendVoid(center, objc.Sel("removeObserver:"), observer.ID())
		observer.Release()
	}
	a.inner.Release()
}
