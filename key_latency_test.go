package gpui

import (
	"slices"
	"testing"
	"time"
)

type keyLatencyCachedChild struct {
	renders int
}

func (c *keyLatencyCachedChild) Render(_ *Window, _ *Context[keyLatencyCachedChild]) IntoElement {
	c.renders++
	return NewDiv().SizeFull().Bg(Rgb(0x224466))
}

type keyLatencyRootView struct {
	renders       int
	primaryFocus  FocusHandle
	secondFocus   FocusHandle
	child         Entity[keyLatencyCachedChild]
	primaryKeys   []string
	secondaryKeys []string
	notifyOnKey   bool
	showTooltip   bool
}

func (v *keyLatencyRootView) Drop(*App) {
	v.primaryFocus.Release()
	v.secondFocus.Release()
	v.child.Release()
}

func (v *keyLatencyRootView) Render(_ *Window, cx *Context[keyLatencyRootView]) IntoElement {
	v.renders++
	var childStyle StyleRefinement
	divTestStyled(&childStyle).Size(Px(80.))

	primary := NewDiv().
		ID("primary").
		TrackFocus(v.primaryFocus).
		W(Px(80.)).
		H(Px(40.)).
		OnKeyDown(cx.Listener(func(this *keyLatencyRootView, event *KeyDownEvent, _ *Window, cx *Context[keyLatencyRootView]) {
			this.primaryKeys = append(this.primaryKeys, event.Keystroke.Key)
			if this.notifyOnKey {
				cx.Notify()
			}
		}))
	if v.showTooltip {
		primary = primary.Tooltip(func(_ *Window, cx *App) AnyView {
			return AnyViewFromEntity(cx.New(func(*Context[testTooltipView]) *testTooltipView { return &testTooltipView{} }))
		}).TooltipOptions(TooltipOptions{})
	}

	secondary := NewDiv().
		ID("secondary").
		TrackFocus(v.secondFocus).
		W(Px(80.)).
		H(Px(40.)).
		OnKeyDown(cx.Listener(func(this *keyLatencyRootView, event *KeyDownEvent, _ *Window, cx *Context[keyLatencyRootView]) {
			this.secondaryKeys = append(this.secondaryKeys, event.Keystroke.Key)
			if this.notifyOnKey {
				cx.Notify()
			}
		}))

	return NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Child(primary).
		Child(secondary).
		Child(v.child.Clone().Cached(childStyle))
}

func openKeyLatencyWindow(t *testing.T, cx *TestAppContext, notifyOnKey, showTooltip bool) (WindowHandle[keyLatencyRootView], Entity[keyLatencyCachedChild], *TestWindow) {
	t.Helper()
	child := cx.New(func(*Context[keyLatencyCachedChild]) *keyLatencyCachedChild { return &keyLatencyCachedChild{} })
	var window WindowHandle[keyLatencyRootView]
	cx.Update(func(cx *App) {
		cx.mode = gpuiModeProduction
		handle, err := cx.OpenWindow(DefaultWindowOptions(), func(w *Window, cx *App) Entity[keyLatencyRootView] {
			return cx.New(func(cx *Context[keyLatencyRootView]) *keyLatencyRootView {
				primary := cx.FocusHandle()
				w.Focus(primary, cx.App)
				return &keyLatencyRootView{
					primaryFocus: primary,
					secondFocus:  cx.FocusHandle(),
					child:        child.Clone(),
					notifyOnKey:  notifyOnKey,
					showTooltip:  showTooltip,
				}
			})
		})
		if err != nil {
			t.Fatalf("open window: %v", err)
		}
		window = handle
	})
	platformWindow := cx.testWindow(window.AnyWindowHandle)
	platformWindow.SimulateFrameRequest(RequestFrameOptions{})
	cx.RunUntilParked()
	return window, child, platformWindow
}

func TestKeyDownAfterMouseMoveDoesNotBustCachedViewsOrSyncDraw(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window, child, platformWindow := openKeyLatencyWindow(t, cx, false, false)
		defer child.Release()

		rootRenders := func() int {
			var n int
			windowTestMust(window.Update(cx, func(v *keyLatencyRootView, _ *Window, _ *Context[keyLatencyRootView]) { n = v.renders }))
			return n
		}
		childRenders := func() int {
			return cx.ReadR(func(cx *App) int { return child.Read(cx).renders })
		}

		initialRoot := rootRenders()
		initialChild := childRenders()
		if initialRoot == 0 || initialChild == 0 {
			t.Fatalf("initial renders = (%d, %d), want non-zero", initialRoot, initialChild)
		}

		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
			w.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(20.), Px(20.))}.ToPlatformInput(), cx)
		}))
		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
			w.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "z"}}.ToPlatformInput(), cx)
			if w.refreshing {
				t.Fatal("modality flip set window.refreshing = true")
			}
			if w.invalidator.isDirty() {
				t.Fatal("modality flip without visible tooltip marked window dirty")
			}
		}))

		if got := rootRenders(); got != initialRoot {
			t.Fatalf("root renders after MouseMove->KeyDown = %d, want %d (sync draw ran)", got, initialRoot)
		}
		if got := childRenders(); got != initialChild {
			t.Fatalf("cached child renders after MouseMove->KeyDown = %d, want %d", got, initialChild)
		}

		windowTestMust(window.Update(cx, func(v *keyLatencyRootView, _ *Window, cx *Context[keyLatencyRootView]) {
			if !slices.Equal(v.primaryKeys, []string{"z"}) {
				t.Fatalf("primaryKeys = %v, want [z]", v.primaryKeys)
			}
			cx.Notify()
		}))
		platformWindow.SimulateFrameRequest(RequestFrameOptions{})

		if got := rootRenders(); got != initialRoot+1 {
			t.Fatalf("root renders after vsync draw = %d, want %d", got, initialRoot+1)
		}
		if got := childRenders(); got != initialChild {
			t.Fatalf("cached child busted on subsequent draw: renders = %d, want %d", got, initialChild)
		}
	})
}

func TestKeyDownAfterHoverTooltipHidesTooltipWithoutBustingCachedViews(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window, child, platformWindow := openKeyLatencyWindow(t, cx, false, true)
		defer child.Release()

		childRenders := func() int {
			return cx.ReadR(func(cx *App) int { return child.Read(cx).renders })
		}
		rootRenders := func() int {
			var n int
			windowTestMust(window.Update(cx, func(v *keyLatencyRootView, _ *Window, _ *Context[keyLatencyRootView]) { n = v.renders }))
			return n
		}

		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
			w.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(20.), Px(20.))}.ToPlatformInput(), cx)
		}))
		cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
		cx.RunUntilParked()
		platformWindow.SimulateFrameRequest(RequestFrameOptions{})

		var tooltipVisible bool
		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, _ *App) {
			tooltipVisible = w.tooltipBounds.IsSome()
		}))
		if !tooltipVisible {
			t.Fatal("hover tooltip did not appear before key down")
		}

		beforeRoot := rootRenders()
		beforeChild := childRenders()

		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
			w.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "a"}}.ToPlatformInput(), cx)
			if w.refreshing {
				t.Fatal("modality flip with tooltip set window.refreshing = true")
			}
			if !w.invalidator.isDirty() {
				t.Fatal("modality flip with visible tooltip did not schedule repaint")
			}
		}))

		if got := rootRenders(); got != beforeRoot {
			t.Fatalf("key down with visible tooltip triggered synchronous draw: %d != %d", got, beforeRoot)
		}

		platformWindow.SimulateFrameRequest(RequestFrameOptions{})
		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, _ *App) {
			tooltipVisible = w.tooltipBounds.IsSome()
		}))
		if tooltipVisible {
			t.Fatal("hover tooltip stayed visible after keyboard modality flip")
		}
		if got := childRenders(); got != beforeChild {
			t.Fatalf("cached child busted while hiding hover tooltip: renders = %d, want %d", got, beforeChild)
		}
	})
}

func TestRapidKeyDownDuringDirtyFrameNoSyncDraw(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window, child, platformWindow := openKeyLatencyWindow(t, cx, true, false)
		defer child.Release()

		rootRenders := func() int {
			var n int
			windowTestMust(window.Update(cx, func(v *keyLatencyRootView, _ *Window, _ *Context[keyLatencyRootView]) { n = v.renders }))
			return n
		}
		childRenders := func() int {
			return cx.ReadR(func(cx *App) int { return child.Read(cx).renders })
		}

		beforeRoot := rootRenders()
		beforeChild := childRenders()

		windowTestMust(window.Update(cx, func(_ *keyLatencyRootView, _ *Window, cx *Context[keyLatencyRootView]) {
			cx.Notify()
		}))

		keys := []string{"a", "s", "d", "f", "g"}
		for _, key := range keys {
			windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
				if !w.invalidator.isDirty() {
					t.Fatalf("window expected dirty before key %q", key)
				}
				w.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: key}}.ToPlatformInput(), cx)
			}))
		}

		if got := rootRenders(); got != beforeRoot {
			t.Fatalf("rapid keys during dirty frame triggered synchronous draw: %d != %d", got, beforeRoot)
		}
		if got := childRenders(); got != beforeChild {
			t.Fatalf("rapid keys during dirty frame busted cached child: %d != %d", got, beforeChild)
		}
		windowTestMust(window.Update(cx, func(v *keyLatencyRootView, w *Window, _ *Context[keyLatencyRootView]) {
			if !slices.Equal(v.primaryKeys, keys) {
				t.Fatalf("primaryKeys = %v, want %v", v.primaryKeys, keys)
			}
			if !w.invalidator.isDirty() {
				t.Fatal("window lost dirty flag before vsync")
			}
		}))

		platformWindow.SimulateFrameRequest(RequestFrameOptions{})
		if got := rootRenders(); got != beforeRoot+1 {
			t.Fatalf("root renders after single vsync = %d, want %d", got, beforeRoot+1)
		}
		if got := childRenders(); got != beforeChild {
			t.Fatalf("cached child renders after vsync = %d, want %d", got, beforeChild)
		}

		afterVsyncRoot := rootRenders()
		var secondFocus FocusHandle
		windowTestMust(window.Update(cx, func(v *keyLatencyRootView, _ *Window, _ *Context[keyLatencyRootView]) {
			secondFocus = v.secondFocus
		}))
		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
			w.Focus(secondFocus, cx)
			w.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "x"}}.ToPlatformInput(), cx)
		}))
		if got := rootRenders(); got != afterVsyncRoot+1 {
			t.Fatalf("focus change before key did not rebuild dispatch tree: %d != %d", got, afterVsyncRoot+1)
		}

		afterFocusRoot := rootRenders()
		windowTestMust(window.AnyWindowHandle.Update(cx, func(_ AnyView, w *Window, cx *App) {
			w.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "y"}}.ToPlatformInput(), cx)
		}))
		if got := rootRenders(); got != afterFocusRoot {
			t.Fatalf("subsequent key after focus settled triggered sync draw: %d != %d", got, afterFocusRoot)
		}
		windowTestMust(window.Update(cx, func(v *keyLatencyRootView, _ *Window, _ *Context[keyLatencyRootView]) {
			if !slices.Equal(v.secondaryKeys, []string{"x", "y"}) {
				t.Fatalf("secondaryKeys = %v, want [x y]", v.secondaryKeys)
			}
		}))

		cx.dispatcher.AdvanceClock(time.Millisecond)
	})
}
