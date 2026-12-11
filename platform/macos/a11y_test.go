//go:build darwin && !ios

package macos

import (
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/internal/apple/objc"
)

type fakeA11yAdapter struct {
	childrenResult objc.ID
	focusResult    objc.ID
	hitTestResult  objc.ID
	lastHitPoint   objc.CGPoint
	childrenCalls  int
	focusCalls     int
	hitTestCalls   int
	closeCalls     int
}

func (f *fakeA11yAdapter) UpdateIfActive(func() a11y.TreeUpdate) (a11yQueuedEvents, bool) {
	return nil, false
}

func (f *fakeA11yAdapter) UpdateViewFocusState(bool) (a11yQueuedEvents, bool) {
	return nil, false
}

func (f *fakeA11yAdapter) ViewChildren() objc.ID {
	f.childrenCalls++
	return f.childrenResult
}

func (f *fakeA11yAdapter) Focus() objc.ID {
	f.focusCalls++
	return f.focusResult
}

func (f *fakeA11yAdapter) HitTest(point objc.CGPoint) objc.ID {
	f.hitTestCalls++
	f.lastHitPoint = point
	return f.hitTestResult
}

func (f *fakeA11yAdapter) Close() {
	f.closeCalls++
}

func TestA11y_ShouldForwardWindowFocus(t *testing.T) {
	window := objc.ID(0x100)
	gpuiView := objc.ID(0x200)
	nativeView := objc.ID(0x300)

	if !shouldForwardWindowFocus(window, objc.Nil) {
		t.Fatal("expected nil firstResponder to forward to GPUIView")
	}
	if !shouldForwardWindowFocus(window, window) {
		t.Fatal("expected window firstResponder to forward to GPUIView")
	}
	if shouldForwardWindowFocus(window, gpuiView) {
		t.Fatal("expected GPUIView firstResponder to delegate to super")
	}
	if shouldForwardWindowFocus(window, nativeView) {
		t.Fatal("expected embedded native view firstResponder to delegate to super")
	}
}

func TestA11y_ViewAdapterBorrowGuardPanicsOnReentry(t *testing.T) {
	adapter := &viewA11yAdapter{}
	release := adapter.borrowMut()
	defer release()

	panicked := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				panicked = true
			}
		}()
		adapter.borrowMut()
	}()
	if !panicked {
		t.Fatal("expected re-entrant borrowMut to panic")
	}
}

func TestA11y_ViewAdapterCloseIsIdempotentAndSafeAfterClose(t *testing.T) {
	adapter := &viewA11yAdapter{}
	adapter.Close()
	adapter.Close()

	if got := adapter.ViewChildren(); got != objc.Nil {
		t.Fatalf("ViewChildren after Close = %v, want Nil", got)
	}
	if got := adapter.Focus(); got != objc.Nil {
		t.Fatalf("Focus after Close = %v, want Nil", got)
	}
	if got := adapter.HitTest(objc.MakeCGPoint(10, 20)); got != objc.Nil {
		t.Fatalf("HitTest after Close = %v, want Nil", got)
	}
	if _, ok := adapter.UpdateIfActive(func() a11y.TreeUpdate { return a11y.TreeUpdate{} }); ok {
		t.Fatal("UpdateIfActive after Close returned ok=true")
	}
	if _, ok := adapter.UpdateViewFocusState(true); ok {
		t.Fatal("UpdateViewFocusState after Close returned ok=true")
	}
}

func TestA11y_ViewAdapterDispatchAndLookup(t *testing.T) {
	view := objc.ID(0x1234)
	if got := viewA11yAdapterOf(view); got != nil {
		t.Fatalf("viewA11yAdapterOf without state = %v, want nil", got)
	}

	fake := &fakeA11yAdapter{
		childrenResult: objc.ID(0x10),
		focusResult:    objc.ID(0x20),
		hitTestResult:  objc.ID(0x30),
	}
	state := &lockedWindowState{macWindowState: macWindowState{a11yAdapter: fake}}
	storeWindowState(view, state)
	defer clearWindowState(view)

	if got := viewAccessibilityChildren(view, objc.Sel("accessibilityChildren")); got != fake.childrenResult || fake.childrenCalls != 1 {
		t.Fatalf("viewAccessibilityChildren = %v (calls=%d), want %v (calls=1)", got, fake.childrenCalls, fake.childrenResult)
	}
	if got := viewAccessibilityFocusedUIElement(view, objc.Sel("accessibilityFocusedUIElement")); got != fake.focusResult || fake.focusCalls != 1 {
		t.Fatalf("viewAccessibilityFocusedUIElement = %v (calls=%d), want %v (calls=1)", got, fake.focusCalls, fake.focusResult)
	}
	point := objc.MakeCGPoint(42, 84)
	if got := viewAccessibilityHitTest(view, objc.Sel("accessibilityHitTest:"), point); got != fake.hitTestResult || fake.hitTestCalls != 1 || fake.lastHitPoint != point {
		t.Fatalf("viewAccessibilityHitTest = %v (calls=%d, point=%+v), want %v (calls=1, point=%+v)", got, fake.hitTestCalls, fake.lastHitPoint, fake.hitTestResult, point)
	}

	state.Lock()
	if got := viewA11yAdapterOf(view); got != nil {
		state.Unlock()
		t.Fatalf("viewA11yAdapterOf while state locked = %v, want nil", got)
	}
	state.a11yAdapter = nil
	state.Unlock()

	if got := viewA11yAdapterOf(view); got != nil {
		t.Fatalf("viewA11yAdapterOf after clear = %v, want nil", got)
	}
}
