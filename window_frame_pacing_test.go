package gpui

import "testing"

type framePacingTestView struct {
	renders int
}

func (v *framePacingTestView) Render(window *Window, _ *Context[framePacingTestView]) IntoElement {
	v.renders++
	window.RequestAnimationFrame()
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
