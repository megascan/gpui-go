//go:build windows

package windows

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	xwin "golang.org/x/sys/windows"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/win32"
	"github.com/megascan/gpui-go/scheduler"
)

func spawnProbe(t *testing.T, ran chan<- uint32) *scheduler.Runnable {
	t.Helper()
	future := scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
		ran <- xwin.GetCurrentThreadId()
		return struct{}{}, true
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(*scheduler.Runnable) {})
	task.Detach()
	return runnable
}

func waitRan(t *testing.T, ran <-chan uint32) uint32 {
	t.Helper()
	select {
	case thread := <-ran:
		return thread
	case <-time.After(10 * time.Second):
		t.Fatal("runnable did not run")
		return 0
	}
}

func newTestDispatcher(t *testing.T) (*WindowsDispatcher, *gpui.PriorityQueueReceiver[gpui.RunnableVariant]) {
	t.Helper()
	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	d := NewWindowsDispatcher(sender, 0, 1)
	t.Cleanup(func() {
		d.Close()
		receiver.Close()
	})
	return d, receiver
}

func TestDispatcher_DispatchRunsOnWorkers(t *testing.T) {
	d, _ := newTestDispatcher(t)
	var _ gpui.PlatformDispatcher = d
	for _, p := range []gpui.Priority{scheduler.PriorityHigh, scheduler.PriorityMedium, scheduler.PriorityLow} {
		ran := make(chan uint32, 1)
		d.Dispatch(spawnProbe(t, ran), p)
		waitRan(t, ran)
	}
}

func TestDispatcher_DispatchAfter(t *testing.T) {
	d, _ := newTestDispatcher(t)
	ran := make(chan uint32, 1)
	start := time.Now()
	d.DispatchAfter(30*time.Millisecond, spawnProbe(t, ran))
	waitRan(t, ran)
	if time.Since(start) < 20*time.Millisecond {
		t.Fatal("DispatchAfter ran early")
	}
}

func TestDispatcher_RealtimeAudioPanics(t *testing.T) {
	d, _ := newTestDispatcher(t)
	ran := make(chan uint32, 1)
	r := spawnProbe(t, ran)
	defer r.Close()
	defer func() {
		if got := recover(); got != "RealtimeAudio priority should use spawn_realtime, not dispatch" {
			t.Fatalf("recover() = %v", got)
		}
	}()
	d.Dispatch(r, scheduler.PriorityRealtimeAudio)
}

func TestDispatcher_DispatchOnMainThreadPostsOneWake(t *testing.T) {
	d, receiver := newTestDispatcher(t)
	first := make(chan uint32, 1)
	second := make(chan uint32, 1)
	d.DispatchOnMainThread(spawnProbe(t, first), scheduler.PriorityMedium)
	if !d.WakePosted.Load() {
		t.Fatal("first main-thread dispatch did not post a wake-up")
	}
	d.DispatchOnMainThread(spawnProbe(t, second), scheduler.PriorityMedium)
	count := 0
	for {
		runnable, ok, err := receiver.TryPop()
		if err != nil || !ok {
			break
		}
		WindowsDispatcherExecuteRunnable(runnable)
		count++
	}
	if count != 2 {
		t.Fatalf("main queue held %d runnables, want 2", count)
	}
	waitRan(t, first)
	waitRan(t, second)
}

func TestDispatcher_DispatchOnMainThreadAfterReceiverClosed(t *testing.T) {
	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	d := NewWindowsDispatcher(sender, 0, 1)
	defer d.Close()
	receiver.Close()
	ran := make(chan uint32, 1)
	d.DispatchOnMainThread(spawnProbe(t, ran), scheduler.PriorityMedium)
	if d.WakePosted.Load() {
		t.Fatal("a failed send posted a wake-up")
	}
}

func TestDispatcher_CloseDisconnectsMainQueue(t *testing.T) {
	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	defer receiver.Close()
	d := NewWindowsDispatcher(sender, 0, 1)
	d.Close()
	d.Close()
	if _, ok, err := receiver.TryPop(); ok || err == nil {
		t.Fatalf("TryPop after Close = %v, %v; want a disconnect", ok, err)
	}
}

func TestDispatcher_SpawnRealtime(t *testing.T) {
	d, _ := newTestDispatcher(t)
	done := make(chan uint32, 1)
	caller := xwin.GetCurrentThreadId()
	d.SpawnRealtime(func() { done <- xwin.GetCurrentThreadId() })
	select {
	case thread := <-done:
		if thread == caller {
			t.Fatal("realtime function ran on the calling thread")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("realtime function did not run")
	}
}

func TestDispatcher_IncreaseTimerResolution(t *testing.T) {
	d, _ := newTestDispatcher(t)
	guard := d.IncreaseTimerResolution()
	guard.Run()
}

func TestDispatcher_CallbackEnvironmentLayout(t *testing.T) {
	var environ win32.TP_CALLBACK_ENVIRON_V3
	if unsafe.Sizeof(environ) != 72 || unsafe.Offsetof(environ.CallbackPriority) != 60 {
		t.Fatalf("TP_CALLBACK_ENVIRON_V3 size %d, CallbackPriority at %d", unsafe.Sizeof(environ), unsafe.Offsetof(environ.CallbackPriority))
	}
}

func TestDispatcher_CoroutineResumesAcrossWorkers(t *testing.T) {
	d, _ := newTestDispatcher(t)
	const hops = 64
	done := make(chan int, 1)
	future := scheduler.Async(func(s *scheduler.Scope) int {
		n := 0
		for range hops {
			yielded := false
			scheduler.Await(s, scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
				if yielded {
					return struct{}{}, true
				}
				yielded = true
				cx.Waker().WakeByRef()
				return struct{}{}, false
			}))
			n++
		}
		done <- n
		return n
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(r *scheduler.Runnable) {
		d.Dispatch(r, scheduler.PriorityMedium)
	})
	task.Detach()
	d.Dispatch(runnable, scheduler.PriorityMedium)
	select {
	case n := <-done:
		if n != hops {
			t.Fatalf("body ran %d hops, want %d", n, hops)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("coroutine did not finish")
	}
}

func TestDispatcher_ForegroundDeferredInNestedModalLoop(t *testing.T) {
	failure := make(chan string, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		failure <- nestedModalLoopRoundTrip()
	}()
	select {
	case message := <-failure:
		if message != "" {
			t.Fatal(message)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("nested modal loop round trip timed out")
	}
}

const testModalLoopMsg = win32.WM_USER + 0x200

func nestedModalLoopRoundTrip() string {
	var inner *windowsPlatformInner
	var resumeWaker scheduler.Waker
	released := false
	finished := false
	modalFailure := ""

	nestedModalLoop := func() {
		released = true
		resumeWaker.Wake()
		deadline := time.Now().Add(300 * time.Millisecond)
		var msg win32.MSG
		for time.Now().Before(deadline) {
			for win32.PeekMessageW(&msg, 0, 0, 0, win32.PM_REMOVE) {
				win32.TranslateMessage(&msg)
				win32.DispatchMessageW(&msg)
			}
			time.Sleep(time.Millisecond)
		}
		if finished {
			modalFailure = "foreground task resumed inside the nested modal loop"
		}
		if !inner.dispatcher.ForegroundDeferred.Load() {
			modalFailure = "wake-up inside the nested modal loop was not deferred"
		}
	}

	wndProc := xwin.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		if inner == nil {
			return uintptr(win32.DefWindowProcW(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
		}
		if uint32(msg) == testModalLoopMsg {
			nestedModalLoop()
			return 0
		}
		return uintptr(inner.handleMsg(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
	})

	className := win32.UTF16PtrFromString("GpuiNestedModalLoopTestClass")
	instance, err := win32.GetModuleHandleW(nil)
	if err != nil {
		return err.Error()
	}
	if _, err := win32.RegisterClassW(&win32.WNDCLASSW{LpfnWndProc: wndProc, HInstance: instance, LpszClassName: className}); err != nil {
		return err.Error()
	}
	defer win32.UnregisterClassW(className, instance)
	hwnd, err := win32.CreateWindowExW(0, className, nil, 0, 0, 0, 0, 0, HWND(win32.HWND_MESSAGE), 0, instance, 0)
	if err != nil {
		return err.Error()
	}
	defer win32.DestroyWindow(hwnd)

	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	dispatcher := NewWindowsDispatcher(sender, hwnd, 1)
	defer func() {
		dispatcher.Close()
		receiver.Close()
	}()
	inner = &windowsPlatformInner{validationNumber: 1, mainReceiver: receiver, dispatcher: dispatcher}

	future := scheduler.Async(func(s *scheduler.Scope) int {
		scheduler.Await(s, scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
			if released {
				return struct{}{}, true
			}
			resumeWaker = cx.Waker().Clone()
			return struct{}{}, false
		}))
		finished = true
		return 0
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(r *scheduler.Runnable) {
		dispatcher.DispatchOnMainThread(r, scheduler.PriorityMedium)
	})
	task.Detach()
	dispatcher.DispatchOnMainThread(runnable, scheduler.PriorityMedium)
	if err := win32.PostMessageW(hwnd, testModalLoopMsg, 0, 0); err != nil {
		return err.Error()
	}

	deadline := time.Now().Add(20 * time.Second)
	var msg win32.MSG
	for !finished && time.Now().Before(deadline) {
		if win32.GetMessageW(&msg, 0, 0, 0) <= 0 {
			return "message loop ended early"
		}
		win32.TranslateMessage(&msg)
		win32.DispatchMessageW(&msg)
		dispatcher.RepostDeferredWake()
	}
	if modalFailure != "" {
		return modalFailure
	}
	if !finished {
		return "foreground task did not finish after the nested modal loop returned"
	}
	if dispatcher.ForegroundDeferred.Load() {
		return "deferred wake-up was not reposted"
	}
	return ""
}

func TestModal_NonCoroutineRunsWhileCoroutineDeferred(t *testing.T) {
	failure := make(chan string, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		failure <- modalLoopCallbackRoundTrip()
	}()
	select {
	case message := <-failure:
		if message != "" {
			t.Fatal(message)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("modal loop callback round trip timed out")
	}
}

func modalLoopCallbackRoundTrip() string {
	var inner *windowsPlatformInner
	var resumeWaker scheduler.Waker
	released := false
	coroFinished := false
	cb1Ran := false
	cb2Ran := false
	cb3Ran := false
	cb4Ran := false
	cb1Depth := 0
	modalFailure := ""

	pumpNested := func(duration time.Duration) {
		deadline := time.Now().Add(duration)
		var msg win32.MSG
		for time.Now().Before(deadline) {
			for win32.PeekMessageW(&msg, 0, 0, 0, win32.PM_REMOVE) {
				win32.TranslateMessage(&msg)
				win32.DispatchMessageW(&msg)
			}
			time.Sleep(time.Millisecond)
		}
	}

	nestedModalLoop := func() {
		released = true
		resumeWaker.Wake()
		inner.dispatcher.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
			cb1Ran = true
			cb1Depth = scheduler.CallbackDepth()
		}), scheduler.PriorityMedium)

		pumpNested(150 * time.Millisecond)

		if coroFinished {
			modalFailure = "coroutine resumed inside the nested modal loop"
			return
		}
		if !cb1Ran {
			modalFailure = "first non-coroutine callback did not run inside the nested modal loop"
			return
		}
		if cb1Depth < 2 {
			modalFailure = "callback did not run at nested callback depth >= 2"
			return
		}
		if !inner.dispatcher.ForegroundDeferred.Load() {
			modalFailure = "coroutine runnable inside nested modal loop did not set ForegroundDeferred"
			return
		}

		inner.dispatcher.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
			cb2Ran = true
		}), scheduler.PriorityMedium)

		pumpNested(150 * time.Millisecond)

		if !cb2Ran {
			modalFailure = "second non-coroutine callback did not wake and run inside the nested modal loop"
			return
		}
		if coroFinished {
			modalFailure = "coroutine resumed during second callback wake inside nested modal loop"
			return
		}

		var cell gpui.AppCell
		borrow := cell.BorrowMut()
		inner.dispatcher.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
			cb3Ran = true
		}), scheduler.PriorityMedium)

		pumpNested(100 * time.Millisecond)

		if cb3Ran {
			borrow.Release()
			modalFailure = "non-coroutine callback ran while App was borrowed"
			return
		}
		borrow.Release()
		inner.dispatcher.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
			cb4Ran = true
		}), scheduler.PriorityMedium)

		pumpNested(150 * time.Millisecond)

		if !cb3Ran || !cb4Ran {
			modalFailure = "deferred non-coroutine callbacks did not run after App borrow ended"
			return
		}
		if coroFinished {
			modalFailure = "coroutine resumed after App borrow ended while still inside nested modal loop"
		}
	}

	wndProc := xwin.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		if inner == nil {
			return uintptr(win32.DefWindowProcW(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
		}
		if uint32(msg) == testModalLoopMsg {
			nestedModalLoop()
			return 0
		}
		return uintptr(inner.handleMsg(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
	})

	className := win32.UTF16PtrFromString("GpuiModalCallbackTestClass")
	instance, err := win32.GetModuleHandleW(nil)
	if err != nil {
		return err.Error()
	}
	if _, err := win32.RegisterClassW(&win32.WNDCLASSW{LpfnWndProc: wndProc, HInstance: instance, LpszClassName: className}); err != nil {
		return err.Error()
	}
	defer win32.UnregisterClassW(className, instance)
	hwnd, err := win32.CreateWindowExW(0, className, nil, 0, 0, 0, 0, 0, HWND(win32.HWND_MESSAGE), 0, instance, 0)
	if err != nil {
		return err.Error()
	}
	defer win32.DestroyWindow(hwnd)

	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	dispatcher := NewWindowsDispatcher(sender, hwnd, 1)
	defer func() {
		dispatcher.Close()
		receiver.Close()
	}()
	inner = &windowsPlatformInner{validationNumber: 1, mainReceiver: receiver, dispatcher: dispatcher}

	future := scheduler.Async(func(s *scheduler.Scope) int {
		scheduler.Await(s, scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
			if released {
				return struct{}{}, true
			}
			resumeWaker = cx.Waker().Clone()
			return struct{}{}, false
		}))
		coroFinished = true
		return 0
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(r *scheduler.Runnable) {
		dispatcher.DispatchOnMainThread(r, scheduler.PriorityMedium)
	})
	task.Detach()
	dispatcher.DispatchOnMainThread(runnable, scheduler.PriorityMedium)
	if err := win32.PostMessageW(hwnd, testModalLoopMsg, 0, 0); err != nil {
		return err.Error()
	}

	deadline := time.Now().Add(20 * time.Second)
	var msg win32.MSG
	for !coroFinished && time.Now().Before(deadline) {
		if win32.GetMessageW(&msg, 0, 0, 0) <= 0 {
			return "message loop ended early"
		}
		win32.TranslateMessage(&msg)
		win32.DispatchMessageW(&msg)
		dispatcher.RepostDeferredWake()
	}
	if modalFailure != "" {
		return modalFailure
	}
	if !coroFinished {
		return "deferred coroutine did not resume after nested modal loop returned"
	}
	if dispatcher.ForegroundDeferred.Load() {
		return "deferred wake-up was not cleared"
	}
	return ""
}

const testModalTimerMsg = win32.WM_USER + 0x201

func TestModal_SizeMoveTimerDrainsNonCoroutineAndDefersCoroutine(t *testing.T) {
	failure := make(chan string, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		failure <- sizeMoveTimerModalRoundTrip()
	}()
	select {
	case message := <-failure:
		if message != "" {
			t.Fatal(message)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("size-move timer modal round trip timed out")
	}
}

func sizeMoveTimerModalRoundTrip() string {
	var platformInner *windowsPlatformInner
	var windowInner *WindowsWindowInner
	var resumeWaker scheduler.Waker
	released := false
	coroFinished := false
	timerCallbackRan := false
	timerCallbackDepth := 0
	modalFailure := ""

	var windowHwnd HWND
	nestedModalLoop := func() {
		released = true
		resumeWaker.Wake()
		_ = platformInner.dispatcher.mainSender.Send(scheduler.PriorityMedium, scheduler.NewCallbackRunnable(func() {
			timerCallbackRan = true
			timerCallbackDepth = scheduler.CallbackDepth()
		}))
		win32.SendMessageW(windowHwnd, win32.WM_TIMER, win32.WPARAM(sizeMoveLoopTimerID), 0)
		if coroFinished {
			modalFailure = "size-move timer resumed coroutine inside nested modal loop"
			return
		}
		if !timerCallbackRan {
			modalFailure = "size-move timer did not run non-coroutine callback at nested depth"
			return
		}
		if timerCallbackDepth < 2 {
			modalFailure = "size-move timer callback did not run at nested callback depth >= 2"
			return
		}
		if !platformInner.dispatcher.ForegroundDeferred.Load() {
			modalFailure = "size-move timer did not mark coroutine runnable as ForegroundDeferred"
		}
	}

	platformWndProc := xwin.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		if platformInner == nil {
			return uintptr(win32.DefWindowProcW(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
		}
		if uint32(msg) == testModalTimerMsg {
			nestedModalLoop()
			return 0
		}
		return uintptr(platformInner.handleMsg(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
	})

	windowWndProc := xwin.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		if windowInner == nil {
			return uintptr(win32.DefWindowProcW(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
		}
		if uint32(msg) == win32.WM_TIMER {
			result := windowInner.handleTimerMsg(HWND(hwnd), win32.WPARAM(wparam))
			if result.ok {
				return result.value
			}
		}
		return uintptr(win32.DefWindowProcW(HWND(hwnd), uint32(msg), win32.WPARAM(wparam), win32.LPARAM(lparam)))
	})

	instance, err := win32.GetModuleHandleW(nil)
	if err != nil {
		return err.Error()
	}
	platformClass := win32.UTF16PtrFromString("GpuiModalTimerPlatformTestClass")
	if _, err := win32.RegisterClassW(&win32.WNDCLASSW{LpfnWndProc: platformWndProc, HInstance: instance, LpszClassName: platformClass}); err != nil {
		return err.Error()
	}
	defer win32.UnregisterClassW(platformClass, instance)
	platformHwnd, err := win32.CreateWindowExW(0, platformClass, nil, 0, 0, 0, 0, 0, HWND(win32.HWND_MESSAGE), 0, instance, 0)
	if err != nil {
		return err.Error()
	}
	defer win32.DestroyWindow(platformHwnd)

	windowClass := win32.UTF16PtrFromString("GpuiModalTimerWindowTestClass")
	if _, err := win32.RegisterClassW(&win32.WNDCLASSW{LpfnWndProc: windowWndProc, HInstance: instance, LpszClassName: windowClass}); err != nil {
		return err.Error()
	}
	defer win32.UnregisterClassW(windowClass, instance)
	windowHwnd, err = win32.CreateWindowExW(0, windowClass, nil, 0, 0, 0, 0, 0, HWND(win32.HWND_MESSAGE), 0, instance, 0)
	if err != nil {
		return err.Error()
	}
	defer win32.DestroyWindow(windowHwnd)

	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	dispatcher := NewWindowsDispatcher(sender, platformHwnd, 1)
	defer func() {
		dispatcher.Close()
		receiver.Close()
	}()
	platformInner = &windowsPlatformInner{validationNumber: 1, mainReceiver: receiver, dispatcher: dispatcher}
	windowInner = &WindowsWindowInner{
		hwnd:         windowHwnd,
		mainReceiver: receiver.Clone(),
		dispatcher:   dispatcher,
		state: WindowsWindowState{
			drawCoordinator: NewDrawCoordinator(),
		},
	}
	defer windowInner.mainReceiver.Close()

	future := scheduler.Async(func(s *scheduler.Scope) int {
		scheduler.Await(s, scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
			if released {
				return struct{}{}, true
			}
			resumeWaker = cx.Waker().Clone()
			return struct{}{}, false
		}))
		coroFinished = true
		return 0
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(r *scheduler.Runnable) {
		dispatcher.DispatchOnMainThread(r, scheduler.PriorityMedium)
	})
	task.Detach()
	dispatcher.DispatchOnMainThread(runnable, scheduler.PriorityMedium)
	if err := win32.PostMessageW(platformHwnd, testModalTimerMsg, 0, 0); err != nil {
		return err.Error()
	}

	deadline := time.Now().Add(20 * time.Second)
	var msg win32.MSG
	for !coroFinished && time.Now().Before(deadline) {
		if win32.GetMessageW(&msg, 0, 0, 0) <= 0 {
			return "message loop ended early"
		}
		win32.TranslateMessage(&msg)
		win32.DispatchMessageW(&msg)
		dispatcher.RepostDeferredWake()
	}
	if modalFailure != "" {
		return modalFailure
	}
	if !coroFinished {
		return "deferred coroutine did not resume after size-move timer modal loop returned"
	}
	if dispatcher.ForegroundDeferred.Load() {
		return "deferred wake-up was not cleared"
	}
	return ""
}

func TestModal_NestedSizeMoveAndMenuLoopsPreserveTimer(t *testing.T) {
	prevSet := setModalLoopTimer
	prevKill := killModalLoopTimer
	t.Cleanup(func() {
		setModalLoopTimer = prevSet
		killModalLoopTimer = prevKill
	})

	sets := 0
	kills := 0
	setModalLoopTimer = func(HWND) bool {
		sets++
		return true
	}
	killModalLoopTimer = func(HWND) {
		kills++
	}

	w := &WindowsWindowInner{}
	const dummyHwnd HWND = 1

	w.handleSizeMoveLoop(dummyHwnd)
	if sets != 1 || kills != 0 || w.state.modalLoopDepth != 1 {
		t.Fatalf("after outer enter: sets=%d kills=%d depth=%d", sets, kills, w.state.modalLoopDepth)
	}

	w.handleSizeMoveLoop(dummyHwnd)
	if sets != 1 || kills != 0 || w.state.modalLoopDepth != 2 {
		t.Fatalf("after nested enter: sets=%d kills=%d depth=%d", sets, kills, w.state.modalLoopDepth)
	}

	w.handleSizeMoveLoopExit(dummyHwnd)
	if sets != 1 || kills != 0 || w.state.modalLoopDepth != 1 {
		t.Fatalf("after inner exit: sets=%d kills=%d depth=%d", sets, kills, w.state.modalLoopDepth)
	}

	w.handleSizeMoveLoopExit(dummyHwnd)
	if sets != 1 || kills != 1 || w.state.modalLoopDepth != 0 {
		t.Fatalf("after outer exit: sets=%d kills=%d depth=%d", sets, kills, w.state.modalLoopDepth)
	}

	w.handleSizeMoveLoopExit(dummyHwnd)
	if sets != 1 || kills != 1 || w.state.modalLoopDepth != 0 {
		t.Fatalf("after unbalanced exit: sets=%d kills=%d depth=%d", sets, kills, w.state.modalLoopDepth)
	}
}

func TestDispatcher_RepostDeferredWakeCoalescesWhenWakePosted(t *testing.T) {
	prevPost := postMainThreadWake
	t.Cleanup(func() {
		postMainThreadWake = prevPost
	})

	posts := 0
	postMainThreadWake = func(HWND, uintptr) error {
		posts++
		return nil
	}

	d, _ := newTestDispatcher(t)
	d.WakePosted.Store(true)
	d.ForegroundDeferred.Store(true)

	d.RepostDeferredWake()
	if posts != 0 {
		t.Fatalf("RepostDeferredWake posted %d wakes while WakePosted was true, want 0", posts)
	}
	if d.ForegroundDeferred.Load() {
		t.Fatal("ForegroundDeferred was not cleared")
	}
	if !d.WakePosted.Load() {
		t.Fatal("WakePosted was unexpectedly cleared")
	}

	d.WakePosted.Store(false)
	d.ForegroundDeferred.Store(true)
	d.RepostDeferredWake()
	if posts != 1 {
		t.Fatalf("RepostDeferredWake posted %d wakes while WakePosted was false, want 1", posts)
	}
	if !d.WakePosted.Load() {
		t.Fatal("WakePosted was not set after posting")
	}
}

func TestRunForegroundTask_TimeoutCoalescesWakePost(t *testing.T) {
	prevPost := postMainThreadWake
	t.Cleanup(func() {
		postMainThreadWake = prevPost
	})

	posts := 0
	postMainThreadWake = func(HWND, uintptr) error {
		posts++
		return nil
	}

	d, receiver := newTestDispatcher(t)
	inner := &windowsPlatformInner{
		validationNumber: 1,
		mainReceiver:     receiver,
		dispatcher:       d,
	}

	secondRan := false
	d.WakePosted.Store(true)
	if err := d.mainSender.Send(scheduler.PriorityMedium, scheduler.NewCallbackRunnable(func() {
		time.Sleep(mainTaskTimeout + 5*time.Millisecond)
	})); err != nil {
		t.Fatal(err)
	}
	if err := d.mainSender.Send(scheduler.PriorityMedium, scheduler.NewCallbackRunnable(func() {
		secondRan = true
	})); err != nil {
		t.Fatal(err)
	}

	inner.runForegroundTask()
	if secondRan {
		t.Fatal("second runnable ran after foreground task timeout")
	}
	if posts != 1 {
		t.Fatalf("timeout posted %d wakes, want 1", posts)
	}
	if !d.WakePosted.Load() {
		t.Fatal("WakePosted was false after timeout repost")
	}

	if runnable, ok, err := receiver.TryPop(); err != nil || !ok {
		t.Fatalf("remaining runnable missing: ok=%v err=%v", ok, err)
	} else {
		runnable.Close()
	}
}
