package gpui

import "testing"

type teardownTestChild struct {
	focus FocusHandle
}

func (c *teardownTestChild) Drop(_ *App) {
	c.focus.Release()
}

type teardownTestHost struct {
	child Entity[teardownTestChild]
	sub   Subscription
}

func (h *teardownTestHost) Drop(_ *App) {
	h.sub.Unsubscribe()
	h.child.Release()
}

func (h *teardownTestHost) Render(_ *Window, _ *Context[teardownTestHost]) IntoElement {
	return NewDiv()
}

func runFatalTestRun(t *testing.T, onFailure func()) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[teardownTestHost]) *teardownTestHost {
			child := cx.New(func(cx *Context[teardownTestChild]) *teardownTestChild {
				return &teardownTestChild{focus: cx.FocusHandle()}
			})
			sub := cx.Observe(child, func(*teardownTestHost, Entity[teardownTestChild], *Context[teardownTestHost]) {})
			return &teardownTestHost{child: child, sub: sub}
		})
		defer view.Release()
		cx.RunUntilParked()
		t.Fatalf("simulated early failure")
	}, OnFailure(onFailure))
}

func TestRunTest_DeferredTeardownOnFatal(t *testing.T) {
	innerT := &testing.T{}
	onFailureCalled := false
	done := make(chan struct{})
	go func() {
		defer close(done)
		runFatalTestRun(innerT, func() {
			onFailureCalled = true
		})
	}()
	<-done

	if !innerT.Failed() {
		t.Fatal("expected inner RunTest to fail")
	}
	if !onFailureCalled {
		t.Fatal("expected OnFailure hook to run after Fatalf")
	}

	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[teardownTestHost]) *teardownTestHost {
			child := cx.New(func(cx *Context[teardownTestChild]) *teardownTestChild {
				return &teardownTestChild{focus: cx.FocusHandle()}
			})
			sub := cx.Observe(child, func(*teardownTestHost, Entity[teardownTestChild], *Context[teardownTestHost]) {})
			return &teardownTestHost{child: child, sub: sub}
		})
		defer view.Release()
		cx.RunUntilParked()
	})
}
