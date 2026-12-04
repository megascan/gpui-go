package gpui

import (
	"testing"
	"time"
)

type framePacingTestView struct {
	renders int
}

func (v *framePacingTestView) Render(window *Window, _ *Context[framePacingTestView]) IntoElement {
	v.renders++
	window.RequestAnimationFrame()
	return NewDiv().SizeFull()
}

type framePacingManualView struct {
	renders int
}

func (v *framePacingManualView) Render(_ *Window, _ *Context[framePacingManualView]) IntoElement {
	v.renders++
	return NewDiv().SizeFull()
}

func TestWindow_AnimationFramesArePacedByFrameRequests(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		var window WindowHandle[framePacingTestView]
		cx.Update(func(cx *App) {
			handle, err := cx.OpenWindow(DefaultWindowOptions(), func(_ *Window, cx *App) Entity[framePacingTestView] {
				return cx.New(func(*Context[framePacingTestView]) *framePacingTestView { return &framePacingTestView{} })
			})
			if err != nil {
				t.Fatalf("open window: %v", err)
			}
			window = handle
		})
		platformWindow := cx.testWindow(window.AnyWindowHandle)
		platformWindow.simulateActiveStatusChange(false)
		renders := func() int {
			var n int
			windowTestMust(window.Update(cx, func(v *framePacingTestView, _ *Window, _ *Context[framePacingTestView]) { n = v.renders }))
			return n
		}
		cx.RunUntilParked()
		platformWindow.SimulateScheduledFrame()
		cx.RunUntilParked()
		start := renders()
		if start == 0 {
			t.Fatal("window never rendered")
		}
		const vblanks = 20
		for i := range vblanks {
			for range 5 {
				platformWindow.ScheduleFrame()
				cx.RunUntilParked()
			}
			if got := renders(); got != start+i {
				t.Fatalf("vblank %d: %d renders before the frame callback, want %d", i, got, start+i)
			}
			if !platformWindow.SimulateScheduledFrame() {
				t.Fatalf("vblank %d: animation frame not scheduled", i)
			}
			cx.RunUntilParked()
			if got := renders(); got != start+i+1 {
				t.Fatalf("vblank %d: %d renders after the frame callback, want %d", i, got, start+i+1)
			}
		}
	})
}

func TestWindow_HiddenWindowsPauseAnimationFrames(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		var window WindowHandle[framePacingTestView]
		cx.Update(func(cx *App) {
			handle, err := cx.OpenWindow(DefaultWindowOptions(), func(_ *Window, cx *App) Entity[framePacingTestView] {
				return cx.New(func(*Context[framePacingTestView]) *framePacingTestView { return &framePacingTestView{} })
			})
			if err != nil {
				t.Fatalf("open window: %v", err)
			}
			window = handle
		})
		platformWindow := cx.testWindow(window.AnyWindowHandle)
		renders := func() int {
			var n int
			windowTestMust(window.Update(cx, func(v *framePacingTestView, _ *Window, _ *Context[framePacingTestView]) { n = v.renders }))
			return n
		}
		cx.RunUntilParked()
		platformWindow.SimulateScheduledFrame()
		cx.RunUntilParked()
		start := renders()
		if start == 0 {
			t.Fatal("window never rendered")
		}

		platformWindow.SimulateVisibilityChange(WindowVisibilityHidden)
		cx.RunUntilParked()
		for i := range 10 {
			platformWindow.ScheduleFrame()
			platformWindow.SimulateScheduledFrame()
			cx.RunUntilParked()
			if got := renders(); got != start {
				t.Fatalf("hidden frame %d rendered: %d renders, want %d", i, got, start)
			}
			if platformWindow.FrameScheduled() {
				t.Fatalf("hidden frame %d asked for another frame", i)
			}
		}

		platformWindow.SimulateVisibilityChange(WindowVisibilityVisible)
		cx.RunUntilParked()
		if !platformWindow.SimulateScheduledFrame() {
			t.Fatal("no frame scheduled when the window became visible")
		}
		cx.RunUntilParked()
		if got := renders(); got != start+1 {
			t.Fatalf("%d renders after becoming visible, want %d", got, start+1)
		}
		if !platformWindow.FrameScheduled() {
			t.Fatal("animation did not continue after becoming visible")
		}
	})
}

func TestWindow_DefaultOptionsDoNotCapFrameRate(t *testing.T) {
	options := DefaultWindowOptions()
	for _, thermal := range []ThermalState{ThermalStateNominal, ThermalStateFair, ThermalStateSerious, ThermalStateCritical} {
		for _, power := range []PowerMode{PowerModeUnknown, PowerModeLowPower, PowerModeBalanced, PowerModeHighPower} {
			for _, inactive := range []bool{false, true} {
				if got := minimumFrameInterval(true, inactive, options.InactiveFrameInterval, options.LowPowerFrameInterval, options.ThermalFrameInterval, thermal, power); got.IsSome() {
					t.Fatalf("thermal %v, power %v, inactive %v: frame interval %v", thermal, power, inactive, got)
				}
			}
		}
	}
}

func openFramePacingManualWindow(t *testing.T, cx *TestAppContext, options WindowOptions) (WindowHandle[framePacingManualView], *TestWindow, func() int) {
	t.Helper()
	var window WindowHandle[framePacingManualView]
	cx.Update(func(cx *App) {
		cx.mode = gpuiModeProduction
		handle, err := cx.OpenWindow(options, func(_ *Window, cx *App) Entity[framePacingManualView] {
			return cx.New(func(*Context[framePacingManualView]) *framePacingManualView { return &framePacingManualView{} })
		})
		if err != nil {
			t.Fatalf("open window: %v", err)
		}
		window = handle
	})
	platformWindow := cx.testWindow(window.AnyWindowHandle)
	renders := func() int {
		var n int
		windowTestMust(window.Update(cx, func(v *framePacingManualView, _ *Window, _ *Context[framePacingManualView]) { n = v.renders }))
		return n
	}
	return window, platformWindow, renders
}

func settleInactiveFramePacingWindow(cx *TestAppContext, platformWindow *TestWindow) {
	platformWindow.simulateActiveStatusChange(false)
	cx.RunUntilParked()
	for platformWindow.SimulateScheduledFrame() {
		cx.RunUntilParked()
	}
}

func TestWindow_SetInactiveFrameIntervalEnablesThrottlingAtRuntime(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window, platformWindow, renders := openFramePacingManualWindow(t, cx, DefaultWindowOptions())
		settleInactiveFramePacingWindow(cx, platformWindow)
		start := renders()
		if start == 0 {
			t.Fatal("window never rendered")
		}

		windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
			if got := w.InactiveFrameInterval(); got.IsSome() {
				t.Fatalf("initial interval = %v, want None", got)
			}
			w.Refresh()
		}))
		platformWindow.SimulateFrameRequest(RequestFrameOptions{})
		if got := renders(); got != start+1 {
			t.Fatalf("unthrottled renders = %d, want %d", got, start+1)
		}

		windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
			w.SetInactiveFrameInterval(Some(time.Hour))
			if got := w.InactiveFrameInterval(); got != Some(time.Hour) {
				t.Fatalf("updated interval = %v, want 1h", got)
			}
			w.Refresh()
		}))
		platformWindow.SimulateFrameRequest(RequestFrameOptions{})
		if got := renders(); got != start+1 {
			t.Fatalf("throttled frame rendered: renders = %d, want %d", got, start+1)
		}
		if !platformWindow.FrameScheduled() {
			t.Fatal("throttled frame was not rescheduled")
		}
	})
}

func TestWindow_SetInactiveFrameIntervalDisablingAndShorteningWakesAndRenders(t *testing.T) {
	for _, tcCase := range []struct {
		name   string
		target Option[time.Duration]
	}{
		{name: "disable", target: None[time.Duration]()},
		{name: "shorten", target: Some(time.Nanosecond)},
	} {
		t.Run(tcCase.name, func(t *testing.T) {
			RunTest(t, func(tc *TestRun) {
				cx := tc.Cx()
				options := DefaultWindowOptions()
				options.InactiveFrameInterval = Some(time.Hour)
				window, platformWindow, renders := openFramePacingManualWindow(t, cx, options)
				settleInactiveFramePacingWindow(cx, platformWindow)
				start := renders()
				if start == 0 {
					t.Fatal("window never rendered")
				}

				if platformWindow.FrameScheduled() {
					t.Fatal("unexpected frame scheduled while idle")
				}
				wakesIdle := platformWindow.FrameWakeCount()
				windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
					w.SetInactiveFrameInterval(Some(2 * time.Hour))
				}))
				if platformWindow.FrameScheduled() || platformWindow.FrameWakeCount() != wakesIdle {
					t.Fatal("idle interval change should not schedule or wake")
				}

				windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
					w.SetInactiveFrameInterval(Some(time.Hour))
					w.Refresh()
					if platformWindow.FrameScheduled() {
						t.Fatal("refresh alone should not mark FrameScheduled before flush")
					}
					wakesNoop := platformWindow.FrameWakeCount()
					w.SetInactiveFrameInterval(Some(time.Hour))
					if platformWindow.FrameScheduled() || platformWindow.FrameWakeCount() != wakesNoop {
						t.Fatal("unchanged interval should not schedule or wake")
					}
				}))

				platformWindow.SimulateFrameRequest(RequestFrameOptions{})
				if got := renders(); got != start {
					t.Fatalf("deferred frame rendered: renders = %d, want %d", got, start)
				}

				window2, platformWindow2, renders2 := openFramePacingManualWindow(t, cx, options)
				settleInactiveFramePacingWindow(cx, platformWindow2)
				start2 := renders2()
				if start2 == 0 {
					t.Fatal("window2 never rendered")
				}
				windowTestMust(window2.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
					w.Refresh()
					if platformWindow2.FrameScheduled() {
						t.Fatal("window2 should not be scheduled before interval update")
					}
					wakesBefore := platformWindow2.FrameWakeCount()
					w.SetInactiveFrameInterval(tcCase.target)
					if !platformWindow2.FrameScheduled() {
						t.Fatal("SetInactiveFrameInterval with pending demand did not schedule frame")
					}
					if platformWindow2.FrameWakeCount() <= wakesBefore {
						t.Fatalf("FrameWakeCount = %d, want > %d", platformWindow2.FrameWakeCount(), wakesBefore)
					}
				}))
				platformWindow2.SimulateFrameRequest(RequestFrameOptions{})
				if got := renders2(); got != start2+1 {
					t.Fatalf("renders after interval update = %d, want %d", got, start2+1)
				}

				wakesBeforeDeferred := platformWindow.FrameWakeCount()
				windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
					w.SetInactiveFrameInterval(tcCase.target)
				}))
				if !platformWindow.FrameScheduled() {
					t.Fatal("SetInactiveFrameInterval after deferred frame did not keep frame scheduled")
				}
				if platformWindow.FrameWakeCount() <= wakesBeforeDeferred {
					t.Fatalf("FrameWakeCount after deferred frame = %d, want > %d", platformWindow.FrameWakeCount(), wakesBeforeDeferred)
				}
				platformWindow.SimulateFrameRequest(RequestFrameOptions{})
				if got := renders(); got != start+1 {
					t.Fatalf("deferred window renders after interval update = %d, want %d", got, start+1)
				}
			})
		})
	}
}

func TestWindow_SetInactiveFrameIntervalWhileHiddenDoesNotSchedule(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		options := DefaultWindowOptions()
		options.InactiveFrameInterval = Some(time.Hour)
		window, platformWindow, renders := openFramePacingManualWindow(t, cx, options)
		settleInactiveFramePacingWindow(cx, platformWindow)
		start := renders()
		if start == 0 {
			t.Fatal("window never rendered")
		}

		platformWindow.SimulateVisibilityChange(WindowVisibilityHidden)
		windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
			w.Refresh()
		}))
		if platformWindow.FrameScheduled() {
			t.Fatal("hidden window scheduled frame on refresh")
		}
		wakesBefore := platformWindow.FrameWakeCount()
		windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
			w.SetInactiveFrameInterval(None[time.Duration]())
			if got := w.InactiveFrameInterval(); got.IsSome() {
				t.Fatalf("interval = %v, want None", got)
			}
		}))
		if platformWindow.FrameScheduled() {
			t.Fatal("mutating interval while hidden scheduled a frame")
		}
		if platformWindow.FrameWakeCount() != wakesBefore {
			t.Fatalf("mutating interval while hidden woke platform: %d != %d", platformWindow.FrameWakeCount(), wakesBefore)
		}

		platformWindow.SimulateVisibilityChange(WindowVisibilityVisible)
		if !platformWindow.SimulateScheduledFrame() {
			t.Fatal("becoming visible did not schedule pending frame")
		}
		if got := renders(); got != start+1 {
			t.Fatalf("renders after becoming visible = %d, want %d", got, start+1)
		}
	})
}

func TestWindow_SetInactiveFrameIntervalNormalizesNonPositive(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		for _, initial := range []Option[time.Duration]{Some(time.Duration(0)), Some(-time.Second)} {
			options := DefaultWindowOptions()
			options.InactiveFrameInterval = initial
			window, platformWindow, _ := openFramePacingManualWindow(t, cx, options)
			settleInactiveFramePacingWindow(cx, platformWindow)

			windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
				if got := w.InactiveFrameInterval(); got.IsSome() {
					t.Fatalf("initial %v normalized to %v, want None", initial, got)
				}
				w.Refresh()
				if platformWindow.FrameScheduled() {
					t.Fatal("unexpected frame scheduled before non-positive set")
				}
				wakesBefore := platformWindow.FrameWakeCount()
				w.SetInactiveFrameInterval(Some(time.Duration(0)))
				w.SetInactiveFrameInterval(Some(-time.Millisecond))
				if got := w.InactiveFrameInterval(); got.IsSome() {
					t.Fatalf("interval after non-positive set = %v, want None", got)
				}
				if platformWindow.FrameScheduled() || platformWindow.FrameWakeCount() != wakesBefore {
					t.Fatal("non-positive set when already None should be a no-op")
				}
				w.SetInactiveFrameInterval(Some(time.Hour))
			}))

			wakesBeforeReset := platformWindow.FrameWakeCount()
			windowTestMust(window.Update(cx, func(_ *framePacingManualView, w *Window, _ *Context[framePacingManualView]) {
				w.SetInactiveFrameInterval(initial)
				if got := w.InactiveFrameInterval(); got.IsSome() {
					t.Fatalf("interval after reset with %v = %v, want None", initial, got)
				}
			}))
			if !platformWindow.FrameScheduled() || platformWindow.FrameWakeCount() <= wakesBeforeReset {
				t.Fatal("resetting throttle via non-positive duration with pending demand did not schedule/wake")
			}
		}
	})
}
