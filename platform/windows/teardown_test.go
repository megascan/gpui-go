//go:build windows

package windows

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/d3d"
	"github.com/megascan/gpui-go/internal/win/win32"
	"github.com/megascan/gpui-go/scheduler"
)

type stubTextSystem struct {
	gpui.PlatformTextSystem
	onClose func()
}

func (s *stubTextSystem) Close() {
	if s.onClose != nil {
		s.onClose()
	}
}

func waitWorkersExit(t *testing.T, d *WindowsDispatcher) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		d.workersWg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("dispatcher workers did not exit; active=%d", d.activeWorkers.Load())
	}
	if got := d.activeWorkers.Load(); got != 0 {
		t.Fatalf("activeWorkers = %d, want 0", got)
	}
}

func stubPlatformHooks(t *testing.T) {
	t.Helper()
	prevOle := oleUninitializeFn
	prevUnhook := unhookWinEventFn
	prevSuspend := unregisterSuspendResumeNotifyFn
	prevPower := unregisterPowerSettingNotifyFn
	prevDestroy := destroyWindowFn
	prevRevoke := revokeDragDropFn
	prevShow := showWindowAsyncFn
	prevNewDX := newDirectXDevicesFn
	prevCloneDX := cloneDirectXDevicesFn
	prevReleaseDX := releaseDirectXDevicesFn
	prevCheckLost := checkDeviceLostFn
	prevNewVsync := newVSyncProviderFn
	prevInitDelay := gpuDeviceLostInitialDelay
	prevRedrawDelay := gpuDeviceLostRedrawDelay
	prevWinLost := windowHandleDeviceLostFn
	prevWinRedraw := windowForceRedrawFn

	t.Cleanup(func() {
		oleUninitializeFn = prevOle
		unhookWinEventFn = prevUnhook
		unregisterSuspendResumeNotifyFn = prevSuspend
		unregisterPowerSettingNotifyFn = prevPower
		destroyWindowFn = prevDestroy
		revokeDragDropFn = prevRevoke
		showWindowAsyncFn = prevShow
		newDirectXDevicesFn = prevNewDX
		cloneDirectXDevicesFn = prevCloneDX
		releaseDirectXDevicesFn = prevReleaseDX
		checkDeviceLostFn = prevCheckLost
		newVSyncProviderFn = prevNewVsync
		gpuDeviceLostInitialDelay = prevInitDelay
		gpuDeviceLostRedrawDelay = prevRedrawDelay
		windowHandleDeviceLostFn = prevWinLost
		windowForceRedrawFn = prevWinRedraw
	})
}

func TestPlatform_CloseTeardownOrderAndIdempotency(t *testing.T) {
	stubPlatformHooks(t)

	var mu sync.Mutex
	var events []string
	record := func(name string) {
		mu.Lock()
		events = append(events, name)
		mu.Unlock()
	}

	const platformHwnd HWND = 0x1001
	const childHwnd HWND = 0x2002

	unhookWinEventFn = func(win32.HWINEVENTHOOK) error {
		record("unhook-cloak")
		return nil
	}
	unregisterSuspendResumeNotifyFn = func(win32.HPOWERNOTIFY) error {
		record("unregister-suspend")
		return nil
	}
	unregisterPowerSettingNotifyFn = func(win32.HPOWERNOTIFY) error {
		record("unregister-power")
		return nil
	}
	destroyWindowFn = func(h HWND) error {
		if h == platformHwnd {
			record("destroy-platform-hwnd")
		} else if h == childHwnd {
			record("destroy-child-hwnd")
		}
		return nil
	}
	revokeDragDropFn = func(h HWND) error {
		if h == childHwnd {
			record("revoke-child-dragdrop")
		}
		return nil
	}
	checkDeviceLostFn = func(*d3d.ID3D11Device) bool { return false }
	newVSyncProviderFn = func() *VSyncProvider {
		return &VSyncProvider{interval: time.Millisecond, f: func() bool { return true }}
	}

	platformDevices := &DirectXDevices{}
	var vsyncDevices *DirectXDevices
	cloneDirectXDevicesFn = func(d *DirectXDevices) *DirectXDevices {
		cloned := &DirectXDevices{}
		if d == platformDevices && vsyncDevices == nil {
			vsyncDevices = cloned
		}
		return cloned
	}
	releaseDirectXDevicesFn = func(d *DirectXDevices) {
		if d == vsyncDevices {
			record("release-vsync-devices")
		} else if d == platformDevices {
			record("release-platform-devices")
		}
	}
	oleUninitializeFn = func() {
		record("ole-uninitialize")
	}

	mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	dispatcher := NewWindowsDispatcher(mainSender, 0, 1)
	dispatcher.deferForegroundTask(scheduler.NewCallbackRunnable(func() {}))

	winReceiver := mainReceiver.Clone()
	childInner := &WindowsWindowInner{
		hwnd:         childHwnd,
		dialogOwner:  NewDialogOwner(childHwnd),
		mainReceiver: winReceiver,
	}
	rawHandles := &trackedWindows{
		wake: make(chan struct{}, 1),
		windows: []trackedWindow{{
			handle:         SafeHwndFrom(childHwnd),
			frameSignal:    gpui.NewPlatformFrameSignal(),
			frameRequested: new(atomic.Bool),
			inner:          childInner,
		}},
	}
	inner := &windowsPlatformInner{
		state: WindowsPlatformState{
			directxDevices: platformDevices,
		},
		rawWindowHandles: rawHandles,
		mainReceiver:     mainReceiver,
		dispatcher:       dispatcher,
	}
	p := &WindowsPlatform{
		inner:                     inner,
		rawWindowHandles:          rawHandles,
		cloakHook:                 1,
		handle:                    platformHwnd,
		foregroundExecutor:        gpui.NewForegroundExecutor(dispatcher),
		invalidateDevices:         new(atomic.Bool),
		suspendResumeNotification: gpui.Some(win32.HPOWERNOTIFY(2)),
		powerSavingNotification:   gpui.Some(win32.HPOWERNOTIFY(3)),
		textSystem: &stubTextSystem{
			PlatformTextSystem: gpui.NewNoopTextSystem(),
			onClose:            func() { record("close-text-system") },
		},
	}

	p.beginVsyncThread()
	p.Close()
	waitWorkersExit(t, dispatcher)

	if !rawHandles.dropped.Load() {
		t.Fatal("rawWindowHandles.dropped not set")
	}
	if !dispatcher.closed.Load() {
		t.Fatal("dispatcher not closed")
	}
	if dispatcher.hasDeferredForeground() {
		t.Fatal("deferred foreground tasks not cleared")
	}
	if !childInner.state.rendererDestroyed {
		t.Fatal("remaining tracked window was not finalized")
	}

	wantOrder := []string{
		"release-vsync-devices",
		"unhook-cloak",
		"unregister-suspend",
		"unregister-power",
		"destroy-platform-hwnd",
		"revoke-child-dragdrop",
		"destroy-child-hwnd",
		"release-platform-devices",
		"close-text-system",
		"ole-uninitialize",
	}
	mu.Lock()
	got := slices.Clone(events)
	mu.Unlock()
	if !slices.Equal(got, wantOrder) {
		t.Fatalf("teardown order = %v, want %v", got, wantOrder)
	}

	p.Close()
	mu.Lock()
	afterSecondClose := len(events)
	mu.Unlock()
	if afterSecondClose != len(wantOrder) {
		t.Fatalf("second Close recorded extra events: %v", events)
	}
}

func TestDispatcher_CloseTerminatesAllWorkersAndDropsDeferred(t *testing.T) {
	sender, receiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	defer receiver.Close()
	d := NewWindowsDispatcher(sender, 0, 1)

	if got := d.activeWorkers.Load(); got < minWorkerThreads {
		t.Fatalf("activeWorkers = %d, want >= %d", got, minWorkerThreads)
	}

	d.deferForegroundTask(scheduler.NewCallbackRunnable(func() {}))
	if !d.ForegroundDeferred.Load() || !d.hasDeferredForeground() {
		t.Fatal("deferred foreground task not parked")
	}

	d.Close()
	waitWorkersExit(t, d)

	if d.ForegroundDeferred.Load() || d.hasDeferredForeground() {
		t.Fatal("deferred foreground state not cleared on Close")
	}

	d.deferForegroundTask(scheduler.NewCallbackRunnable(func() {}))
	if d.hasDeferredForeground() {
		t.Fatal("deferForegroundTask parked runnable after Close")
	}
}

func TestVsync_DetachGPUAndCloseJoinDuringDeviceLostWithoutDeadlock(t *testing.T) {
	for _, tc := range []struct {
		name   string
		finish func(*WindowsPlatform)
	}{
		{name: "detachGPU", finish: func(p *WindowsPlatform) { p.detachGPU() }},
		{name: "close", finish: func(p *WindowsPlatform) { p.Close() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubPlatformHooks(t)

			gpuDeviceLostInitialDelay = 5 * time.Second
			gpuDeviceLostRedrawDelay = 5 * time.Second
			oleUninitializeFn = func() {}
			destroyWindowFn = func(HWND) error { return nil }
			checkDeviceLostFn = func(*d3d.ID3D11Device) bool { return false }
			cloneDirectXDevicesFn = func(*DirectXDevices) *DirectXDevices { return &DirectXDevices{} }
			releaseDirectXDevicesFn = func(*DirectXDevices) {}

			enteredVsync := make(chan struct{}, 1)
			newVSyncProviderFn = func() *VSyncProvider {
				return &VSyncProvider{
					interval: time.Millisecond,
					f: func() bool {
						select {
						case enteredVsync <- struct{}{}:
						default:
						}
						return true
					},
				}
			}
			newDirectXDevicesFn = func() (*DirectXDevices, error) {
				return nil, errors.New("simulated device loss")
			}

			mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
			dispatcher := NewWindowsDispatcher(mainSender, 0, 1)
			t.Cleanup(func() {
				dispatcher.Close()
				mainReceiver.Close()
				waitWorkersExit(t, dispatcher)
			})

			rawHandles := &trackedWindows{wake: make(chan struct{}, 1)}
			inner := &windowsPlatformInner{
				state:            WindowsPlatformState{directxDevices: &DirectXDevices{}},
				rawWindowHandles: rawHandles,
				mainReceiver:     mainReceiver,
				dispatcher:       dispatcher,
			}
			invalidate := new(atomic.Bool)
			invalidate.Store(true)
			p := &WindowsPlatform{
				inner:              inner,
				rawWindowHandles:   rawHandles,
				foregroundExecutor: gpui.NewForegroundExecutor(dispatcher),
				invalidateDevices:  invalidate,
				textSystem:         gpui.NewNoopTextSystem(),
			}

			p.beginVsyncThread()
			select {
			case <-enteredVsync:
			case <-time.After(5 * time.Second):
				t.Fatal("vsync goroutine did not start")
			}

			start := time.Now()
			tc.finish(p)
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Fatalf("%s took %v, expected prompt cancellation", tc.name, elapsed)
			}
			if p.vsyncDone != nil || p.vsyncStop != nil {
				t.Fatalf("vsync channels not cleared after %s", tc.name)
			}
		})
	}
}

func TestGpuDeviceLost_AsyncDispatchSkipsClosedWindowsAndReleasesHandoff(t *testing.T) {
	t.Run("live-and-closed-windows", func(t *testing.T) {
		stubPlatformHooks(t)

		gpuDeviceLostInitialDelay = time.Millisecond
		gpuDeviceLostRedrawDelay = time.Millisecond
		recovered := &DirectXDevices{}
		newDirectXDevicesFn = func() (*DirectXDevices, error) { return recovered, nil }

		var releasedCount atomic.Int32
		cloneDirectXDevicesFn = func(*DirectXDevices) *DirectXDevices { return &DirectXDevices{} }
		releaseDirectXDevicesFn = func(*DirectXDevices) { releasedCount.Add(1) }

		var deviceLostHwnds []HWND
		var redrawHwnds []HWND
		windowHandleDeviceLostFn = func(w *WindowsWindowInner, _ *DirectXDevices) {
			deviceLostHwnds = append(deviceLostHwnds, w.hwnd)
		}
		windowForceRedrawFn = func(w *WindowsWindowInner, hwnd HWND) {
			redrawHwnds = append(redrawHwnds, hwnd)
		}

		mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
		dispatcher := NewWindowsDispatcher(mainSender, 0, 1)
		t.Cleanup(func() {
			dispatcher.Close()
			mainReceiver.Close()
			waitWorkersExit(t, dispatcher)
		})

		liveWin := &WindowsWindowInner{hwnd: 0x11}
		closedWin := &WindowsWindowInner{hwnd: 0x22, state: WindowsWindowState{released: true}}
		rawHandles := &trackedWindows{
			wake: make(chan struct{}, 1),
			windows: []trackedWindow{
				{handle: SafeHwndFrom(liveWin.hwnd), inner: liveWin},
				{handle: SafeHwndFrom(closedWin.hwnd), inner: closedWin},
			},
		}

		vsyncDevices := &DirectXDevices{}
		initialPlatformDevices := &DirectXDevices{}
		inner := &windowsPlatformInner{
			state: WindowsPlatformState{
				directxDevices: initialPlatformDevices,
				vsyncDevices:   vsyncDevices,
			},
			rawWindowHandles: rawHandles,
			mainReceiver:     mainReceiver,
			dispatcher:       dispatcher,
		}
		stop := make(chan struct{})
		if err := handleGpuDeviceLost(vsyncDevices, inner, gpui.NewForegroundExecutor(dispatcher), rawHandles, stop); err != nil {
			t.Fatalf("handleGpuDeviceLost failed: %v", err)
		}

		var runnables []gpui.RunnableVariant
		for {
			r, ok, err := mainReceiver.TryPop()
			if err != nil || !ok {
				break
			}
			if r.UsesCoroutine() {
				t.Fatal("device-lost main-thread callback unexpectedly uses a coroutine")
			}
			runnables = append(runnables, r)
		}
		if len(runnables) != 2 {
			t.Fatalf("got %d dispatched callbacks, want 2", len(runnables))
		}
		for _, r := range runnables {
			r.Run()
		}

		if !slices.Equal(deviceLostHwnds, []HWND{liveWin.hwnd}) {
			t.Fatalf("deviceLostHwnds = %v, want [%v]", deviceLostHwnds, liveWin.hwnd)
		}
		if !slices.Equal(redrawHwnds, []HWND{liveWin.hwnd}) {
			t.Fatalf("redrawHwnds = %v, want [%v]", redrawHwnds, liveWin.hwnd)
		}
		if inner.state.directxDevices == initialPlatformDevices {
			t.Fatal("platform directxDevices was not updated")
		}
		if len(inner.pendingDevices) != 0 {
			t.Fatalf("pendingDevices not drained: %d", len(inner.pendingDevices))
		}
		if releasedCount.Load() < 3 {
			t.Fatalf("releasedCount = %d, want >= 3", releasedCount.Load())
		}
	})

	t.Run("platform-closed-before-callback-runs", func(t *testing.T) {
		stubPlatformHooks(t)

		gpuDeviceLostInitialDelay = time.Millisecond
		gpuDeviceLostRedrawDelay = time.Millisecond
		oleUninitializeFn = func() {}
		destroyWindowFn = func(HWND) error { return nil }
		newDirectXDevicesFn = func() (*DirectXDevices, error) { return &DirectXDevices{}, nil }

		var handoffReleased atomic.Int32
		var handoffPtr *DirectXDevices
		cloneDirectXDevicesFn = func(*DirectXDevices) *DirectXDevices {
			d := &DirectXDevices{}
			handoffPtr = d
			return d
		}
		releaseDirectXDevicesFn = func(d *DirectXDevices) {
			if d == handoffPtr {
				handoffReleased.Add(1)
			}
		}

		windowCalled := false
		windowHandleDeviceLostFn = func(*WindowsWindowInner, *DirectXDevices) { windowCalled = true }
		windowForceRedrawFn = func(*WindowsWindowInner, HWND) { windowCalled = true }

		mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
		dispatcher := NewWindowsDispatcher(mainSender, 0, 1)
		t.Cleanup(func() {
			dispatcher.Close()
			mainReceiver.Close()
			waitWorkersExit(t, dispatcher)
		})

		rawHandles := &trackedWindows{wake: make(chan struct{}, 1)}
		vsyncDevices := &DirectXDevices{}
		inner := &windowsPlatformInner{
			state: WindowsPlatformState{
				directxDevices: &DirectXDevices{},
				vsyncDevices:   vsyncDevices,
			},
			rawWindowHandles: rawHandles,
			mainReceiver:     mainReceiver,
			dispatcher:       dispatcher,
		}
		p := &WindowsPlatform{
			inner:              inner,
			rawWindowHandles:   rawHandles,
			foregroundExecutor: gpui.NewForegroundExecutor(dispatcher),
			textSystem:         gpui.NewNoopTextSystem(),
		}

		stop := make(chan struct{})
		if err := handleGpuDeviceLost(vsyncDevices, inner, p.foregroundExecutor, rawHandles, stop); err != nil {
			t.Fatalf("handleGpuDeviceLost failed: %v", err)
		}
		cb, ok, err := mainReceiver.TryPop()
		if err != nil || !ok {
			t.Fatalf("expected queued device-lost callback, got ok=%v err=%v", ok, err)
		}

		p.Close()
		if got := handoffReleased.Load(); got != 1 {
			t.Fatalf("handoffReleased after Close = %d, want 1", got)
		}

		cb.Run()
		if got := handoffReleased.Load(); got != 1 {
			t.Fatalf("handoffReleased after stale callback = %d, want 1", got)
		}
		if windowCalled {
			t.Fatal("stale callback ran window recovery after platform Close")
		}
	})
}

func TestWindow_CloseSynchronousWhenIdleAndNonCoroutineWhenDialogActive(t *testing.T) {
	t.Run("idle-window-runs-synchronously", func(t *testing.T) {
		stubPlatformHooks(t)

		var revoked, destroyed, hidden int
		showWindowAsyncFn = func(HWND, int32) error { hidden++; return nil }
		revokeDragDropFn = func(HWND) error { revoked++; return nil }
		destroyWindowFn = func(HWND) error { destroyed++; return nil }

		mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
		dispatcher := NewWindowsDispatcher(mainSender, 0, 1)
		t.Cleanup(func() {
			dispatcher.Close()
			mainReceiver.Close()
			waitWorkersExit(t, dispatcher)
		})

		winReceiver := mainReceiver.Clone()
		w := &WindowsWindow{
			inner: &WindowsWindowInner{
				hwnd:         0x3003,
				dialogOwner:  NewDialogOwner(0x3003),
				executor:     gpui.NewForegroundExecutor(dispatcher),
				mainReceiver: winReceiver,
				dispatcher:   dispatcher,
			},
		}

		w.Close()
		if hidden != 1 || revoked != 1 || destroyed != 1 {
			t.Fatalf("synchronous teardown counts: hidden=%d revoked=%d destroyed=%d, want all 1", hidden, revoked, destroyed)
		}
		if !w.inner.state.rendererDestroyed {
			t.Fatal("rendererDestroyed not set synchronously")
		}
		if _, ok, _ := mainReceiver.TryPop(); ok {
			t.Fatal("idle Close unexpectedly enqueued a deferred task")
		}

		w.Close()
		w.inner.finalizeNativeTeardown()
		if revoked != 1 || destroyed != 1 {
			t.Fatalf("teardown not idempotent: revoked=%d destroyed=%d", revoked, destroyed)
		}
	})

	t.Run("active-dialog-uses-non-coroutine-callback", func(t *testing.T) {
		stubPlatformHooks(t)

		var revoked, destroyed int
		showWindowAsyncFn = func(HWND, int32) error { return nil }
		revokeDragDropFn = func(HWND) error { revoked++; return nil }
		destroyWindowFn = func(HWND) error { destroyed++; return nil }

		mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
		dispatcher := NewWindowsDispatcher(mainSender, 0, 1)
		t.Cleanup(func() {
			dispatcher.Close()
			mainReceiver.Close()
			waitWorkersExit(t, dispatcher)
		})

		owner := NewDialogOwner(0x4004)
		guard, ok := owner.serialization.tryLock()
		if !ok {
			t.Fatal("failed to acquire dialog serialization lock")
		}

		winReceiver := mainReceiver.Clone()
		w := &WindowsWindow{
			inner: &WindowsWindowInner{
				hwnd:         0x4004,
				dialogOwner:  owner,
				executor:     gpui.NewForegroundExecutor(dispatcher),
				mainReceiver: winReceiver,
				dispatcher:   dispatcher,
			},
		}

		w.Close()
		if !owner.closed.Load() {
			t.Fatal("dialogOwner not marked closed")
		}
		if revoked != 0 || destroyed != 0 {
			t.Fatalf("teardown ran while dialog held lock: revoked=%d destroyed=%d", revoked, destroyed)
		}
		if _, queued, _ := mainReceiver.TryPop(); queued {
			t.Fatal("callback queued before dialog released lock")
		}

		guard.Close()

		runnable, queued, err := mainReceiver.TryPop()
		if err != nil || !queued {
			t.Fatalf("expected non-coroutine teardown callback after dialog close, queued=%v err=%v", queued, err)
		}
		if runnable.UsesCoroutine() {
			t.Fatal("dialog completion teardown runnable uses a coroutine and would be deferred in modal loops")
		}

		runnable.Run()
		if revoked != 1 || destroyed != 1 || !w.inner.state.rendererDestroyed {
			t.Fatalf("teardown did not run on callback: revoked=%d destroyed=%d rendererDestroyed=%v", revoked, destroyed, w.inner.state.rendererDestroyed)
		}

		w.inner.finalizeNativeTeardown()
		if revoked != 1 || destroyed != 1 {
			t.Fatalf("teardown not idempotent after callback: revoked=%d destroyed=%d", revoked, destroyed)
		}
	})
}
