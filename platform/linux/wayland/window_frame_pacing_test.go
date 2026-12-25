//go:build linux

package wayland

import (
	"testing"
	"time"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/linux/wl"
	"github.com/megascan/gpui-go/platform/linux/internal/common"
	"github.com/megascan/gpui-go/scheduler"
)

func TestWindow_AnimationFramesWaitForFrameCallbacks(t *testing.T) {
	loop := frameLoopAwaitingCallback
	scheduledAt := gpui.None[scheduler.Instant]()
	draws := 0
	var p WaylandWindowStatePtr
	p = WaylandWindowStatePtr{
		state:     &WaylandWindowState{},
		frameLoop: &loop,
		callbacks: &Callbacks{requestFrame: func(gpui.RequestFrameOptions) {
			draws++
			*p.frameLoop = frameLoopAwaitingCallback
			p.ScheduleFrame()
		}},
		scheduledFrameAt: &scheduledAt,
	}
	for vblank := range 20 {
		for range 5 {
			p.ScheduleFrame()
			p.ScheduledFrameFired()
			p.RetryTimerFired(time.Now())
		}
		if draws != vblank {
			t.Fatalf("vblank %d: %d draws before the frame callback", vblank, draws)
		}
		p.FrameCallbackFired(gpui.None[scheduler.Instant]())
		if draws != vblank+1 {
			t.Fatalf("vblank %d: %d draws after the frame callback", vblank, draws)
		}
	}
	loop = frameLoopRetryScheduled
	p.FrameCallbackFired(gpui.None[scheduler.Instant]())
	if draws != 20 {
		t.Fatalf("a frame callback outside the awaiting state drew: %d", draws)
	}
}

func TestWindow_FrameRetryFollowsTheFastestEnteredOutput(t *testing.T) {
	if got := outputsFrameRetryInterval(nil); got != frameRetryInterval {
		t.Fatalf("no outputs: %v", got)
	}
	outputs := map[ObjectID]Output{
		new(wl.Proxy): {RefreshInterval: refreshIntervalFromMillihertz(60_000)},
		new(wl.Proxy): {RefreshInterval: refreshIntervalFromMillihertz(144_000)},
		new(wl.Proxy): {},
	}
	want, _ := gpui.RefreshIntervalFromHz(144)
	if got := outputsFrameRetryInterval(outputs); got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestWindow_SuspendedWindowParksInsteadOfRetrying(t *testing.T) {
	loop := frameLoopParked
	scheduledAt := gpui.None[scheduler.Instant]()
	draws := 0
	var p WaylandWindowStatePtr
	p = WaylandWindowStatePtr{
		state:     &WaylandWindowState{visibility: gpui.WindowVisibilityHidden},
		frameLoop: &loop,
		callbacks: &Callbacks{requestFrame: func(gpui.RequestFrameOptions) {
			draws++
			p.ScheduleFrame()
		}},
		scheduledFrameAt: &scheduledAt,
	}
	p.state.redrawRequested = true
	p.Frame(gpui.None[scheduler.Instant](), gpui.FrameRequestSourceLocalSchedule)
	if loop != frameLoopParked {
		t.Fatalf("suspended window left the loop in state %v", loop)
	}
	p.RetryTimerFired(time.Now())
	if draws != 1 {
		t.Fatalf("%d frames while suspended, want 1", draws)
	}
}

func TestWindow_RescheduleRequestedAfterPresentReArmsFrameCallback(t *testing.T) {
	loop := frameLoopParked
	scheduledAt := gpui.None[scheduler.Instant]()
	draws := 0
	armedCallbacks := 0
	var p WaylandWindowStatePtr
	p = WaylandWindowStatePtr{
		state: &WaylandWindowState{
			visibility:           gpui.WindowVisibilityVisible,
			presentation:         presentationStatePresented,
			armFrameCallbackHook: func() { armedCallbacks++ },
		},
		frameLoop: &loop,
		callbacks: &Callbacks{requestFrame: func(gpui.RequestFrameOptions) {
			draws++
			if draws == 1 {
				p.ScheduleFrame()
			}
		}},
		scheduledFrameAt: &scheduledAt,
	}

	p.Frame(gpui.None[scheduler.Instant](), gpui.FrameRequestSourceLocalSchedule)
	if loop != frameLoopAwaitingCallback {
		t.Fatalf("frameLoop = %v, want frameLoopAwaitingCallback", loop)
	}
	if armedCallbacks != 1 {
		t.Fatalf("armedCallbacks = %d, want 1", armedCallbacks)
	}
	p.FrameCallbackFired(gpui.None[scheduler.Instant]())
	if draws != 2 {
		t.Fatalf("draws after frame callback = %d, want 2", draws)
	}
	if loop != frameLoopParked {
		t.Fatalf("frameLoop after idle callback = %v, want frameLoopParked", loop)
	}
}

func TestWindow_RescheduleRequestedBeforePresentUsesFramePing(t *testing.T) {
	ping, source, err := common.MakePing()
	if err != nil {
		t.Fatalf("MakePing: %v", err)
	}
	defer source.Close()

	loop := frameLoopParked
	scheduledAt := gpui.None[scheduler.Instant]()
	draws := 0
	var p WaylandWindowStatePtr
	p = WaylandWindowStatePtr{
		state: &WaylandWindowState{
			visibility:   gpui.WindowVisibilityVisible,
			presentation: presentationStateUnpresented,
		},
		frameLoop: &loop,
		framePing: ping,
		callbacks: &Callbacks{requestFrame: func(gpui.RequestFrameOptions) {
			draws++
			if draws == 1 {
				p.ScheduleFrame()
			}
		}},
		scheduledFrameAt: &scheduledAt,
	}

	p.Frame(gpui.None[scheduler.Instant](), gpui.FrameRequestSourceLocalSchedule)
	if loop != frameLoopScheduled {
		t.Fatalf("frameLoop = %v, want frameLoopScheduled", loop)
	}
	p.ScheduledFrameFired()
	if draws != 2 {
		t.Fatalf("draws after ScheduledFrameFired = %d, want 2", draws)
	}
	if loop != frameLoopParked {
		t.Fatalf("frameLoop after second frame = %v, want frameLoopParked", loop)
	}
}
