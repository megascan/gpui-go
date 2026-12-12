//go:build darwin

package apple

import (
	"slices"
	"testing"
	"time"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/apple/cf"
	"github.com/megascan/gpui-go/internal/apple/gcd"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/scheduler"
)

func spawnProbe(t *testing.T, ran chan<- bool) *scheduler.Runnable {
	t.Helper()
	future := scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
		ran <- gcd.IsMainThread()
		return struct{}{}, true
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(*scheduler.Runnable) {})
	task.Detach()
	return runnable
}

func waitRan(t *testing.T, ran <-chan bool) bool {
	t.Helper()
	select {
	case onMain := <-ran:
		return onMain
	case <-time.After(10 * time.Second):
		t.Fatal("runnable did not run")
		return false
	}
}

func TestDispatcher_DispatchRunsOnWorkers(t *testing.T) {
	d := NewAppleDispatcher()
	var _ gpui.PlatformDispatcher = d
	for _, p := range []gpui.Priority{scheduler.PriorityHigh, scheduler.PriorityMedium, scheduler.PriorityLow} {
		ran := make(chan bool, 1)
		d.Dispatch(spawnProbe(t, ran), p)
		if waitRan(t, ran) {
			t.Errorf("priority %v ran on the main thread", p)
		}
	}
}

func TestDispatcher_DispatchAfter(t *testing.T) {
	d := NewAppleDispatcher()
	ran := make(chan bool, 1)
	start := time.Now()
	d.DispatchAfter(30*time.Millisecond, spawnProbe(t, ran))
	waitRan(t, ran)
	if time.Since(start) < 20*time.Millisecond {
		t.Fatal("DispatchAfter ran early")
	}
}

func TestDispatcher_RealtimeAudioPanics(t *testing.T) {
	d := NewAppleDispatcher()
	ran := make(chan bool, 1)
	r := spawnProbe(t, ran)
	defer r.Close()
	defer func() {
		if got := recover(); got != "RealtimeAudio priority should use spawn_realtime, not dispatch" {
			t.Fatalf("recover() = %v", got)
		}
	}()
	d.Dispatch(r, scheduler.PriorityRealtimeAudio)
}

func TestDispatcher_SpawnRealtime(t *testing.T) {
	d := NewAppleDispatcher()
	done := make(chan bool, 1)
	d.SpawnRealtime(func() { done <- gcd.IsMainThread() })
	select {
	case onMain := <-done:
		if onMain {
			t.Fatal("realtime thread is the main thread")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("realtime function did not run")
	}
}

func TestDispatcher_PreventAppNap(t *testing.T) {
	d := NewAppleDispatcher()
	guard := d.PreventAppNap("gpui dispatcher test")
	guard.Release()
	guard.Release()
}

func TestDispatcher_AppleActivityEndsOnce(t *testing.T) {
	reason := objc.NSStringFromGo("gpui activity test")
	defer objc.Release(reason)
	token := objc.Send[objc.ID](processInfo(), objc.Sel("beginActivityWithOptions:reason:"), uint64(objc.NSActivityUserInitiatedAllowingIdleSystemSleep), reason)
	if token == objc.Nil {
		t.Fatal("beginActivityWithOptions:reason: returned nil")
	}
	activity := &AppleActivity{activity: objc.RetainObject(token)}
	activity.End()
	activity.End()
	if !activity.ended.Load() {
		t.Fatal("End did not mark the activity ended")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("activity token used after End did not panic")
		}
	}()
	_ = activity.activity.ID()
}

func TestDispatcher_MachBindings(t *testing.T) {
	if err := loadMach(); err != nil {
		t.Fatal(err)
	}
	sizes := []struct {
		name  string
		size  uintptr
		count uintptr
	}{
		{"thread_extended_policy_data_t", unsafe.Sizeof(threadExtendedPolicyData{}), threadExtendedPolicyCount},
		{"thread_precedence_policy_data_t", unsafe.Sizeof(threadPrecedencePolicyData{}), threadPrecedencePolicyCount},
		{"thread_time_constraint_policy_data_t", unsafe.Sizeof(threadTimeConstraintPolicyData{}), threadTimeConstraintPolicyCount},
	}
	for _, s := range sizes {
		if s.size != s.count*4 {
			t.Errorf("sizeof(%s) = %d, want %d", s.name, s.size, s.count*4)
		}
	}
	if s := unsafe.Sizeof(machTimebaseInfoData{}); s != 8 {
		t.Errorf("sizeof(mach_timebase_info_data_t) = %d, want 8", s)
	}
	done := make(chan error, 1)
	if err := gcd.SpawnThread(func() { done <- setAudioThreadPriority() }); err != nil {
		t.Fatal(err)
	}
	t.Logf("setAudioThreadPriority on a fresh thread: %v", <-done)
}

func TestDispatcher_CoroutineResumesAcrossWorkers(t *testing.T) {
	d := NewAppleDispatcher()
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

func TestDispatcher_DispatchAfterCoroutine(t *testing.T) {
	d := NewAppleDispatcher()
	done := make(chan struct{})
	future := scheduler.Async(func(s *scheduler.Scope) struct{} {
		yielded := false
		scheduler.Await(s, scheduler.PollFn(func(cx *scheduler.Context) (struct{}, bool) {
			if yielded {
				return struct{}{}, true
			}
			yielded = true
			cx.Waker().WakeByRef()
			return struct{}{}, false
		}))
		close(done)
		return struct{}{}
	})
	runnable, task := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), future, func(r *scheduler.Runnable) {
		d.DispatchAfter(time.Millisecond, r)
	})
	task.Detach()
	d.DispatchAfter(time.Millisecond, runnable)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("coroutine did not finish")
	}
}

func TestDispatcher_NestedLoopRunsCallbackAndDefersCoroutine(t *testing.T) {
	prevDepth := callbackDepth
	prevEnqueue := enqueueMainWake
	prevInstall := installRunLoopObserver
	t.Cleanup(func() {
		callbackDepth = prevDepth
		enqueueMainWake = prevEnqueue
		installRunLoopObserver = prevInstall
	})

	d := NewAppleDispatcher()
	defer d.Close()

	depth := 2
	observerInstalls := 0
	wakes := 0
	callbackDepth = func() int { return depth }
	enqueueMainWake = func(uintptr) { wakes++ }
	installRunLoopObserver = func(uintptr) *cf.Owned[cf.RunLoopObserver] {
		observerInstalls++
		return nil
	}

	coroRan := false
	coroFuture := scheduler.Async(func(*scheduler.Scope) struct{} {
		coroRan = true
		return struct{}{}
	})
	coroRunnable, coroTask := scheduler.SpawnAsyncTask(scheduler.NewRunnableMetaWithCallersLocation(), coroFuture, func(*scheduler.Runnable) {})
	coroTask.Detach()

	d.DispatchOnMainThread(coroRunnable, scheduler.PriorityMedium)
	if wakes != 1 {
		t.Fatalf("wakes = %d, want 1", wakes)
	}
	trampoline(d.handle)
	if coroRan {
		t.Fatal("coroutine runnable executed inside nested callback depth")
	}
	if !d.hasDeferredMain() {
		t.Fatal("coroutine runnable was not deferred")
	}
	if observerInstalls != 1 {
		t.Fatalf("observerInstalls = %d, want 1", observerInstalls)
	}

	cbRan := false
	cbRunnable := scheduler.NewCallbackRunnable(func() {
		cbRan = true
	})
	d.DispatchOnMainThread(cbRunnable, scheduler.PriorityMedium)
	trampoline(d.handle)
	if !cbRan {
		t.Fatal("non-coroutine callback did not execute immediately inside nested callback depth")
	}
	if coroRan {
		t.Fatal("coroutine runnable executed while running non-coroutine callback at nested depth")
	}
	if !d.hasDeferredMain() {
		t.Fatal("deferred coroutine unexpectedly dropped")
	}

	d.flushDeferredFromObserver()
	if coroRan {
		t.Fatal("flushDeferredFromObserver executed coroutine at nested depth")
	}
	if observerInstalls != 1 {
		t.Fatalf("observerInstalls = %d, want 1", observerInstalls)
	}

	depth = foregroundCallbackDepth
	d.flushDeferredFromObserver()
	if !coroRan {
		t.Fatal("deferred coroutine did not run once depth returned to top level")
	}
	if d.hasDeferredMain() {
		t.Fatal("deferredMain not empty after top-level flush")
	}
}

func TestDispatcher_NestedLoopDefersCallbackWhileAppBorrowed(t *testing.T) {
	prevDepth := callbackDepth
	prevEnqueue := enqueueMainWake
	prevInstall := installRunLoopObserver
	t.Cleanup(func() {
		callbackDepth = prevDepth
		enqueueMainWake = prevEnqueue
		installRunLoopObserver = prevInstall
	})

	d := NewAppleDispatcher()
	defer d.Close()

	callbackDepth = func() int { return 2 }
	observerInstalls := 0
	enqueueMainWake = func(uintptr) {}
	installRunLoopObserver = func(uintptr) *cf.Owned[cf.RunLoopObserver] {
		observerInstalls++
		return nil
	}

	var cell gpui.AppCell
	borrow := cell.BorrowMut()

	cbRan := false
	d.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
		cbRan = true
	}), scheduler.PriorityMedium)
	trampoline(d.handle)
	if cbRan {
		borrow.Release()
		t.Fatal("callback ran while App was borrowed")
	}
	if observerInstalls != 1 {
		borrow.Release()
		t.Fatalf("observerInstalls = %d, want 1", observerInstalls)
	}

	borrow.Release()
	d.flushDeferredFromObserver()
	if !cbRan {
		t.Fatal("callback did not run once App borrow ended at nested depth")
	}
	if d.hasDeferredMain() {
		t.Fatal("deferredMain not empty after App borrow ended")
	}
}

func TestDispatcher_MainQueueCoalescesWakesAndRespectsPriority(t *testing.T) {
	prevDepth := callbackDepth
	prevEnqueue := enqueueMainWake
	t.Cleanup(func() {
		callbackDepth = prevDepth
		enqueueMainWake = prevEnqueue
	})

	d := NewAppleDispatcher()
	defer d.Close()

	callbackDepth = func() int { return foregroundCallbackDepth }
	wakes := 0
	enqueueMainWake = func(uintptr) { wakes++ }

	var order []string
	d.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
		order = append(order, "low")
	}), scheduler.PriorityLow)
	d.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
		order = append(order, "high")
	}), scheduler.PriorityHigh)
	d.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {
		order = append(order, "medium")
	}), scheduler.PriorityMedium)

	if wakes != 1 {
		t.Fatalf("three main-thread dispatches produced %d wakes, want 1", wakes)
	}

	trampoline(d.handle)
	want := []string{"high", "medium", "low"}
	if !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	if d.wakePosted.Load() {
		t.Fatal("wakePosted remained true after draining main queue")
	}
}

func TestDispatcher_CloseShutsDownQueuesAndDeferredRunnables(t *testing.T) {
	prevEnqueue := enqueueMainWake
	prevInstall := installRunLoopObserver
	t.Cleanup(func() {
		enqueueMainWake = prevEnqueue
		installRunLoopObserver = prevInstall
	})
	enqueueMainWake = func(uintptr) {}
	installRunLoopObserver = func(uintptr) *cf.Owned[cf.RunLoopObserver] { return nil }

	d := NewAppleDispatcher()
	d.deferMainRunnable(scheduler.NewCallbackRunnable(func() {}))
	d.DispatchOnMainThread(scheduler.NewCallbackRunnable(func() {}), scheduler.PriorityMedium)

	d.Close()
	d.Close()

	if !d.closed.Load() {
		t.Fatal("Close did not mark dispatcher closed")
	}
	if d.hasDeferredMain() {
		t.Fatal("Close did not clear deferred runnables")
	}
	if _, ok := dispatchers.Get(d.handle); ok {
		t.Fatal("Close did not unregister dispatcher handle")
	}
	if _, ok, err := d.mainReceiver.TryPop(); ok || err == nil {
		t.Fatalf("TryPop after Close = (%v, %v), want disconnect", ok, err)
	}
}
