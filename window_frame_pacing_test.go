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
