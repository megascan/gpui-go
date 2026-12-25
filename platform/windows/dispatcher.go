//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	xwin "golang.org/x/sys/windows"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/win/win32"
	"github.com/megascan/gpui-go/scheduler"
)

// WindowsDispatcher is the PlatformDispatcher: background runnables run on Go worker goroutines,
// main-thread runnables wake the main thread with a message to the platform's message window.
// Upstream uses the Windows thread pool; Go callbacks from pool threads are internally locked to
// foreign OS threads, and an iter.Pull coroutine resumed on another pool thread is a fatal error.
// For the same reason coroutine main-thread runnables run only from a window procedure entered
// directly by the top-level message loop; a coroutine runnable dequeued inside a nested modal
// loop is parked and ForegroundDeferred is set so the top-level loop posts a wake-up once the
// modal loop returns. Non-coroutine callback runnables run immediately when the App is not
// borrowed.
type WindowsDispatcher struct {
	gpui.PlatformDispatcherDefaults
	WakePosted           atomic.Bool
	ForegroundDeferred   atomic.Bool
	mainSender           *gpui.PriorityQueueSender[gpui.RunnableVariant]
	mainReceiver         *gpui.PriorityQueueReceiver[gpui.RunnableVariant]
	backgroundSender     *gpui.PriorityQueueSender[gpui.RunnableVariant]
	closed               atomic.Bool
	mainThreadID         uint32
	PlatformWindowHandle SafeHwnd
	validationNumber     uintptr
	deferredMu           sync.Mutex
	deferredForeground   []gpui.RunnableVariant
	workersWg            sync.WaitGroup
	activeWorkers        atomic.Int32
}

var _ gpui.PlatformDispatcher = (*WindowsDispatcher)(nil)

// NewWindowsDispatcher creates the dispatcher on the calling (main) thread.
func NewWindowsDispatcher(mainSender *gpui.PriorityQueueSender[gpui.RunnableVariant], platformWindowHandle HWND, validationNumber uintptr) *WindowsDispatcher {
	mainThreadID := xwin.GetCurrentThreadId()
	mainOSThreadID.Store(mainThreadID)

	backgroundSender, backgroundReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	d := &WindowsDispatcher{
		mainSender:           mainSender,
		backgroundSender:     backgroundSender,
		mainThreadID:         mainThreadID,
		PlatformWindowHandle: SafeHwndFrom(platformWindowHandle),
		validationNumber:     validationNumber,
	}
	gpui.BindPlatformDispatcherDefaults(&d.PlatformDispatcherDefaults, d)

	for range max(runtime.NumCPU(), minWorkerThreads) {
		receiver := backgroundReceiver.Clone()
		d.workersWg.Add(1)
		d.activeWorkers.Add(1)
		go func() {
			defer func() {
				d.activeWorkers.Add(-1)
				d.workersWg.Done()
			}()
			for runnable := range receiver.Iter() {
				WindowsDispatcherExecuteRunnable(runnable)
			}
		}()
	}
	backgroundReceiver.Close()
	return d
}

// WindowsDispatcherExecuteRunnable runs a runnable with the profiler hooks.
func WindowsDispatcherExecuteRunnable(runnable gpui.RunnableVariant) {
	thread := currentProfilerThread()
	location := runnable.Metadata().Location
	spawned := runnable.Metadata().Spawned
	gpui.UpdateRunningTask(thread, spawned, location)
	runnable.Run()
	gpui.SaveTaskTiming(thread)
}

// IsMainThread reports whether the caller runs on the thread that created the dispatcher.
func (d *WindowsDispatcher) IsMainThread() bool {
	return xwin.GetCurrentThreadId() == d.mainThreadID
}

// Dispatch runs runnable on a worker goroutine in priority order.
func (d *WindowsDispatcher) Dispatch(runnable gpui.RunnableVariant, priority gpui.Priority) {
	if priority == scheduler.PriorityRealtimeAudio {
		panic("RealtimeAudio priority should use spawn_realtime, not dispatch")
	}
	if err := d.backgroundSender.Send(priority, runnable); err != nil && !d.closed.Load() {
		gpuiutil.LogErr(err)
	}
}

var postMainThreadWake = func(hwnd HWND, validationNumber uintptr) error {
	return win32.PostMessageW(
		hwnd,
		WM_GPUI_TASK_DISPATCHED_ON_MAIN_THREAD,
		win32.WPARAM(validationNumber),
		win32.LPARAM(0),
	)
}

func (d *WindowsDispatcher) setMainReceiver(receiver *gpui.PriorityQueueReceiver[gpui.RunnableVariant]) {
	d.mainReceiver = receiver
}

// PumpMainThread runs one ready main-thread runnable when called on the main thread while no App
// is borrowed, deferring coroutines when nested inside a modal loop.
func (d *WindowsDispatcher) PumpMainThread() bool {
	if !d.IsMainThread() || gpui.AppBorrowed() {
		return false
	}
	allowCoroutines := scheduler.CallbackDepth() == foregroundCallbackDepth
	if runnable, ok := d.popDeferredForeground(allowCoroutines); ok {
		WindowsDispatcherExecuteRunnable(runnable)
		return true
	}
	if d.mainReceiver == nil {
		return false
	}
	for {
		runnable, ok, err := d.mainReceiver.TryPop()
		if err != nil || !ok {
			return false
		}
		if !allowCoroutines && runnable.UsesCoroutine() {
			d.deferForegroundTask(runnable)
			continue
		}
		WindowsDispatcherExecuteRunnable(runnable)
		return true
	}
}

// DispatchOnMainThread queues runnable for the main thread and posts one wake-up message until
// the main thread drains the queue.
func (d *WindowsDispatcher) DispatchOnMainThread(runnable gpui.RunnableVariant, priority gpui.Priority) {
	if err := d.mainSender.Send(priority, runnable); err != nil {
		return
	}
	d.NotifyMainThreadWakers()
	if !d.WakePosted.Swap(true) {
		if err := postMainThreadWake(d.PlatformWindowHandle.AsRaw(), d.validationNumber); err != nil {
			d.WakePosted.Store(false)
			gpuiutil.LogErr(err)
		}
	}
}

// DispatchAfter runs runnable on a timer goroutine after duration.
func (d *WindowsDispatcher) DispatchAfter(duration time.Duration, runnable gpui.RunnableVariant) {
	time.AfterFunc(max(duration, 0), func() {
		WindowsDispatcherExecuteRunnable(runnable)
	})
}

// SpawnRealtime runs f on a new native thread at THREAD_PRIORITY_TIME_CRITICAL.
func (d *WindowsDispatcher) SpawnRealtime(f func()) {
	key := realtimeFuncs.Insert(f)
	handle, _, err := win32.CreateThread(0, realtimeThreadStartPtr(), key, 0)
	if err != nil {
		realtimeFuncs.Take(key)
		panic(fmt.Sprintf("failed to spawn thread: %v", err))
	}
	xwin.CloseHandle(handle)
}

// Close drops the dispatcher's senders, which ends the worker goroutines.
func (d *WindowsDispatcher) Close() {
	if d.closed.Swap(true) {
		return
	}
	d.ForegroundDeferred.Store(false)
	d.backgroundSender.Close()
	d.mainSender.Close()
	if d.mainReceiver != nil {
		d.mainReceiver.Close()
	}
	d.deferredMu.Lock()
	deferred := d.deferredForeground
	d.deferredForeground = nil
	d.deferredMu.Unlock()
	for _, runnable := range deferred {
		runnable.Close()
	}
}

// IncreaseTimerResolution raises the system timer resolution to 1ms until the guard runs.
func (d *WindowsDispatcher) IncreaseTimerResolution() gpui.TimerResolutionGuard {
	xwin.TimeBeginPeriod(1)
	return gpuiutil.Defer(func() {
		xwin.TimeEndPeriod(1)
	})
}

const minWorkerThreads = 2

const foregroundCallbackDepth = 1

func (d *WindowsDispatcher) deferForegroundTask(runnable gpui.RunnableVariant) {
	d.deferredMu.Lock()
	if d.closed.Load() {
		d.deferredMu.Unlock()
		runnable.Close()
		return
	}
	d.deferredForeground = append(d.deferredForeground, runnable)
	d.deferredMu.Unlock()
	d.ForegroundDeferred.Store(true)
}

func (d *WindowsDispatcher) popDeferredForeground(allowCoroutines bool) (gpui.RunnableVariant, bool) {
	d.deferredMu.Lock()
	defer d.deferredMu.Unlock()
	for idx, runnable := range d.deferredForeground {
		if !allowCoroutines && runnable.UsesCoroutine() {
			continue
		}
		copy(d.deferredForeground[idx:], d.deferredForeground[idx+1:])
		last := len(d.deferredForeground) - 1
		d.deferredForeground[last] = nil
		d.deferredForeground = d.deferredForeground[:last]
		return runnable, true
	}
	return nil, false
}

func (d *WindowsDispatcher) hasDeferredForeground() bool {
	d.deferredMu.Lock()
	n := len(d.deferredForeground)
	d.deferredMu.Unlock()
	return n != 0
}

// RepostDeferredWake posts the main-thread wake-up a nested modal loop deferred. The top-level
// message loop calls it after each dispatched message.
func (d *WindowsDispatcher) RepostDeferredWake() {
	if !d.ForegroundDeferred.Swap(false) {
		return
	}
	if !d.WakePosted.Swap(true) {
		if err := postMainThreadWake(d.PlatformWindowHandle.AsRaw(), d.validationNumber); err != nil {
			d.WakePosted.Store(false)
			gpuiutil.LogErr(err)
		}
	}
}

var (
	realtimeFuncs     win32.Handles[func()]
	callbacksOnce     sync.Once
	realtimeStartAddr uintptr
	mainOSThreadID    atomic.Uint32
	profilerThreads   sync.Map
)

func initCallbacks() {
	callbacksOnce.Do(func() {
		realtimeStartAddr = xwin.NewCallback(realtimeThreadStartFn)
	})
}

func realtimeThreadStartPtr() uintptr {
	initCallbacks()
	return realtimeStartAddr
}

func currentProfilerThread() gpui.ThreadID {
	osThread := xwin.GetCurrentThreadId()
	if id, ok := profilerThreads.Load(osThread); ok {
		return id.(gpui.ThreadID)
	}
	name := gpui.None[string]()
	if osThread == mainOSThreadID.Load() {
		name = gpui.Some("main")
	}
	id, _ := profilerThreads.LoadOrStore(osThread, gpui.NewThreadID(name))
	return id.(gpui.ThreadID)
}

func realtimeThreadStartFn(parameter uintptr) uintptr {
	f, ok := realtimeFuncs.Take(parameter)
	if !ok {
		return 0
	}
	threadHandle := win32.GetCurrentThread()

	if err := win32.SetThreadPriority(threadHandle, win32.THREAD_PRIORITY_TIME_CRITICAL); err != nil {
		gpuiutil.LogErr(fmt.Errorf("thread priority: %w", err))
	}

	f()
	return 0
}
