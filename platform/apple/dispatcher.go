//go:build darwin

package apple

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/apple/cf"
	"github.com/megascan/gpui-go/internal/apple/gcd"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/scheduler"
)

// AppleDispatcher is the PlatformDispatcher: background runnables run on Go worker goroutines,
// main-thread runnables run on GCD's main queue and timers on time.AfterFunc. Upstream uses GCD's
// global queues; Go callbacks from GCD threads are locked to foreign OS threads, and an iter.Pull
// coroutine resumed on another GCD thread is a fatal error.
// For the same reason coroutine main-thread runnables run only from a main-queue callback
// entered directly by the run loop; one that arrives inside a nested event-tracking loop (live
// resize, menus, modal sessions) is parked and flushed by a CFRunLoopObserver when the run loop
// returns to kCFRunLoopDefaultMode. Non-coroutine callback runnables run immediately during
// nested loops when the App is not borrowed.
type AppleDispatcher struct {
	gpui.PlatformDispatcherDefaults
	backgroundSender   *gpui.PriorityQueueSender[gpui.RunnableVariant]
	mainSender         *gpui.PriorityQueueSender[gpui.RunnableVariant]
	mainReceiver       *gpui.PriorityQueueReceiver[gpui.RunnableVariant]
	wakePosted         atomic.Bool
	closed             atomic.Bool
	handle             uintptr
	deferredMu         sync.Mutex
	deferredMain       []gpui.RunnableVariant
	deferredPending    atomic.Bool
	observerMu         sync.Mutex
	observerRegistered atomic.Bool
	observer           *cf.Owned[cf.RunLoopObserver]
}

// NewAppleDispatcher returns a dispatcher with a worker pool and GCD's main queue.
func NewAppleDispatcher() *AppleDispatcher {
	backgroundSender, backgroundReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	mainSender, mainReceiver := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	for range max(runtime.NumCPU(), minWorkerThreads) {
		receiver := backgroundReceiver.Clone()
		go func() {
			for runnable := range receiver.Iter() {
				executeRunnable(runnable)
			}
		}()
	}
	backgroundReceiver.Close()

	d := &AppleDispatcher{
		backgroundSender: backgroundSender,
		mainSender:       mainSender,
		mainReceiver:     mainReceiver,
	}
	d.handle = dispatchers.Insert(d)
	gpui.BindPlatformDispatcherDefaults(&d.PlatformDispatcherDefaults, d)
	return d
}

// Close drops the dispatcher's senders, removes its run-loop observer, releases queued runnables,
// and terminates worker goroutines. It is idempotent.
func (d *AppleDispatcher) Close() {
	if d.closed.Swap(true) {
		return
	}
	dispatchers.Take(d.handle)

	d.observerMu.Lock()
	obs := d.observer
	d.observer = nil
	d.observerRegistered.Store(false)
	d.observerMu.Unlock()
	if obs != nil {
		removeRunLoopObserver(obs)
	}

	d.backgroundSender.Close()
	d.mainSender.Close()

	for {
		runnable, ok, err := d.mainReceiver.TryPop()
		if err != nil || !ok {
			break
		}
		runnable.Close()
	}
	d.mainReceiver.Close()

	d.deferredMu.Lock()
	deferred := d.deferredMain
	d.deferredMain = nil
	d.deferredMu.Unlock()
	d.deferredPending.Store(false)
	for _, runnable := range deferred {
		runnable.Close()
	}
}

// IsMainThread reports whether the caller runs on the main thread.
func (d *AppleDispatcher) IsMainThread() bool {
	return objc.IsMainThread()
}

// Dispatch runs runnable on a worker goroutine in priority order.
func (d *AppleDispatcher) Dispatch(runnable gpui.RunnableVariant, priority gpui.Priority) {
	if priority == scheduler.PriorityRealtimeAudio {
		panic("RealtimeAudio priority should use spawn_realtime, not dispatch")
	}
	if err := d.backgroundSender.Send(priority, runnable); err != nil && !d.closed.Load() {
		gpuiutil.LogErr(err)
	}
}

// PumpMainThread runs one ready main-thread runnable when called on the main thread while no App
// is borrowed, deferring coroutines when nested inside a modal loop.
func (d *AppleDispatcher) PumpMainThread() bool {
	if d.closed.Load() || !d.IsMainThread() || gpui.AppBorrowed() {
		return false
	}
	allowCoroutines := callbackDepth() == foregroundCallbackDepth
	if runnable, ok := d.popDeferredMain(allowCoroutines); ok {
		executeRunnable(runnable)
		return true
	}
	for {
		runnable, ok, err := d.mainReceiver.TryPop()
		if err != nil || !ok {
			return false
		}
		if !allowCoroutines && runnable.UsesCoroutine() {
			d.deferMainRunnable(runnable)
			continue
		}
		executeRunnable(runnable)
		return true
	}
}

// DispatchOnMainThread queues runnable in priority order and coalesces main-queue wake-ups.
func (d *AppleDispatcher) DispatchOnMainThread(runnable gpui.RunnableVariant, priority gpui.Priority) {
	if d.closed.Load() {
		runnable.Close()
		return
	}
	if err := d.mainSender.Send(priority, runnable); err != nil {
		return
	}
	d.NotifyMainThreadWakers()
	d.postMainWake()
}

// DispatchAfter runs runnable on a timer goroutine after duration.
func (d *AppleDispatcher) DispatchAfter(duration time.Duration, runnable gpui.RunnableVariant) {
	time.AfterFunc(max(duration, 0), func() {
		executeRunnable(runnable)
	})
}

// SpawnRealtime runs f on a new OS thread with audio-thread scheduling.
func (d *AppleDispatcher) SpawnRealtime(f func()) {
	if err := gcd.SpawnThread(func() {
		gpuiutil.Result(struct{}{}, setAudioThreadPriority()).LogErr()
		f()
	}); err != nil {
		panic(fmt.Sprintf("failed to spawn thread: %v", err))
	}
}

// PreventAppNap keeps the app from being napped until the guard is released.
func (d *AppleDispatcher) PreventAppNap(reason string) *gpui.ActivityGuard {
	return AppleActivityBegin(reason, objc.NSActivityUserInitiatedAllowingIdleSystemSleep)
}

// AppleActivity is an NSProcessInfo activity; End is its drop.
type AppleActivity struct {
	activity *objc.Retained
	ended    atomic.Bool
}

// AppleActivityBegin begins an activity with options and reason, ending it when the guard is released.
func AppleActivityBegin(reason string, options objc.NSActivityOptions) *gpui.ActivityGuard {
	r := objc.NSStringFromGo(reason)
	defer objc.Release(r)
	token := objc.Send[objc.ID](processInfo(), objc.Sel("beginActivityWithOptions:reason:"), uint64(options), r)
	activity := &AppleActivity{activity: objc.RetainObject(token)}
	return gpui.NewActivityGuard(activity.End)
}

// End ends the activity; it runs at most once.
func (a *AppleActivity) End() {
	if a.ended.Swap(true) {
		return
	}
	objc.SendVoid(processInfo(), objc.Sel("endActivity:"), a.activity.ID())
	a.activity.Release()
}

func processInfo() objc.ID {
	return objc.SendClass[objc.ID](objc.GetClass("NSProcessInfo"), objc.Sel("processInfo"))
}

const (
	kernSuccess                     = 0
	threadExtendedPolicy            = 1
	threadTimeConstraintPolicy      = 2
	threadPrecedencePolicy          = 3
	threadExtendedPolicyCount       = 1
	threadTimeConstraintPolicyCount = 4
	threadPrecedencePolicyCount     = 1
)

type threadExtendedPolicyData struct {
	timeshare int32
}

type threadPrecedencePolicyData struct {
	importance int32
}

type threadTimeConstraintPolicyData struct {
	period      uint32
	computation uint32
	constraint  uint32
	preemptible int32
}

type machTimebaseInfoData struct {
	numer uint32
	denom uint32
}

var (
	machOnce           sync.Once
	machErr            error
	thread_policy_set  func(thread uint32, flavor uint32, policy unsafe.Pointer, count uint32) int32
	mach_timebase_info func(info *machTimebaseInfoData) int32
)

func loadMach() error {
	machOnce.Do(func() {
		lib := gcd.LibSystem()
		for _, b := range []struct {
			fptr any
			name string
		}{
			{&thread_policy_set, "thread_policy_set"},
			{&mach_timebase_info, "mach_timebase_info"},
		} {
			addr, err := purego.Dlsym(lib, b.name)
			if err != nil {
				machErr = fmt.Errorf("apple: %w", err)
				return
			}
			purego.RegisterFunc(b.fptr, addr)
		}
	})
	return machErr
}

func setAudioThreadPriority() error {
	if err := loadMach(); err != nil {
		return err
	}

	threadID := gcd.CurrentMachThread()

	policy := threadExtendedPolicyData{timeshare: 0}

	result := thread_policy_set(threadID, threadExtendedPolicy, unsafe.Pointer(&policy), threadExtendedPolicyCount)

	if result != kernSuccess {
		return errors.New("failed to set thread extended policy")
	}

	precedence := threadPrecedencePolicyData{importance: 63}

	result = thread_policy_set(threadID, threadPrecedencePolicy, unsafe.Pointer(&precedence), threadPrecedencePolicyCount)

	if result != kernSuccess {
		return errors.New("failed to set thread precedence policy")
	}

	const guaranteedAudioDutyCycle float32 = 0.75
	const maxAudioDutyCycle float32 = 0.85

	const timeQuantum float32 = 2.9

	const audioTimeNeeded float32 = guaranteedAudioDutyCycle * timeQuantum
	const maxTimeAllowed float32 = maxAudioDutyCycle * timeQuantum

	timebaseInfo := machTimebaseInfoData{numer: 0, denom: 0}
	mach_timebase_info(&timebaseInfo)

	msToAbsTime := (float32(timebaseInfo.denom) / float32(timebaseInfo.numer)) * 1000000

	timeConstraints := threadTimeConstraintPolicyData{
		period:      uint32(timeQuantum * msToAbsTime),
		computation: uint32(audioTimeNeeded * msToAbsTime),
		constraint:  uint32(maxTimeAllowed * msToAbsTime),
		preemptible: 0,
	}

	result = thread_policy_set(threadID, threadTimeConstraintPolicy, unsafe.Pointer(&timeConstraints), threadTimeConstraintPolicyCount)

	if result != kernSuccess {
		return errors.New("failed to set thread time constraint policy")
	}

	return nil
}

const minWorkerThreads = 2

var (
	dispatchers            gcd.Handles[*AppleDispatcher]
	trampolineOnce         sync.Once
	trampolineFn           gcd.Function
	observerCallbackOnce   sync.Once
	observerCallbackFn     cf.RunLoopObserverCallBack
	profilerThreads        sync.Map
	enqueueMainWake        func(handle uintptr)
	installRunLoopObserver func(handle uintptr) *cf.Owned[cf.RunLoopObserver]
	removeRunLoopObserver  = func(obs *cf.Owned[cf.RunLoopObserver]) {
		ref := obs.Ref()
		cf.RunLoopGetMain().RemoveObserver(ref, cf.RunLoopDefaultMode())
		ref.Invalidate()
		obs.Release()
	}
)

func trampolineFunction() gcd.Function {
	trampolineOnce.Do(func() {
		trampolineFn = gcd.NewFunction(trampoline)
	})
	return trampolineFn
}

func runLoopObserverCallback() cf.RunLoopObserverCallBack {
	observerCallbackOnce.Do(func() {
		observerCallbackFn = cf.NewRunLoopObserverCallBack(runLoopObserverTrampoline)
	})
	return observerCallbackFn
}

func currentProfilerThread() gpui.ThreadID {
	osThread := gcd.CurrentThreadID()
	if id, ok := profilerThreads.Load(osThread); ok {
		return id.(gpui.ThreadID)
	}
	name := gpui.None[string]()
	if gcd.IsMainThread() {
		name = gpui.Some("main")
	}
	id, _ := profilerThreads.LoadOrStore(osThread, gpui.NewThreadID(name))
	return id.(gpui.ThreadID)
}

func trampoline(context uintptr) {
	d, ok := dispatchers.Get(context)
	if !ok {
		return
	}
	d.drainMainQueue()
}

func runLoopObserverTrampoline(_ cf.RunLoopObserver, _ cf.RunLoopActivity, info uintptr) {
	d, ok := dispatchers.Get(info)
	if !ok {
		return
	}
	d.flushDeferredFromObserver()
}

const foregroundCallbackDepth = 1

var callbackDepth = scheduler.CallbackDepth

func (d *AppleDispatcher) postMainWake() {
	if d.closed.Load() {
		return
	}
	if !d.wakePosted.Swap(true) {
		if enqueueMainWake != nil {
			enqueueMainWake(d.handle)
			return
		}
		gcd.MainQueue().ExecAsyncF(d.handle, trampolineFunction())
	}
}

func (d *AppleDispatcher) ensureRunLoopObserver() {
	if d.closed.Load() || d.observerRegistered.Load() {
		return
	}
	d.observerMu.Lock()
	defer d.observerMu.Unlock()
	if d.closed.Load() || d.observerRegistered.Load() {
		return
	}
	if installRunLoopObserver != nil {
		d.observer = installRunLoopObserver(d.handle)
	} else {
		obs := cf.RunLoopObserverCreate(
			cf.RunLoopBeforeWaiting|cf.RunLoopBeforeSources,
			true,
			0,
			runLoopObserverCallback(),
			d.handle,
		)
		if obs != nil {
			cf.RunLoopGetMain().AddObserver(obs.Ref(), cf.RunLoopDefaultMode())
		}
		d.observer = obs
	}
	d.observerRegistered.Store(true)
}

func (d *AppleDispatcher) deferMainRunnable(runnable gpui.RunnableVariant) {
	d.deferredMu.Lock()
	d.deferredMain = append(d.deferredMain, runnable)
	d.deferredMu.Unlock()
	d.deferredPending.Store(true)
	d.ensureRunLoopObserver()
}

func (d *AppleDispatcher) hasDeferredMain() bool {
	d.deferredMu.Lock()
	n := len(d.deferredMain)
	d.deferredMu.Unlock()
	return n != 0
}

func (d *AppleDispatcher) popDeferredMain(allowCoroutines bool) (gpui.RunnableVariant, bool) {
	d.deferredMu.Lock()
	defer d.deferredMu.Unlock()
	for idx, runnable := range d.deferredMain {
		if !allowCoroutines && runnable.UsesCoroutine() {
			continue
		}
		copy(d.deferredMain[idx:], d.deferredMain[idx+1:])
		last := len(d.deferredMain) - 1
		d.deferredMain[last] = nil
		d.deferredMain = d.deferredMain[:last]
		return runnable, true
	}
	return nil, false
}

func (d *AppleDispatcher) runDeferredMain(allowCoroutines bool) {
	for !d.closed.Load() && !gpui.AppBorrowed() {
		if allowCoroutines && callbackDepth() != foregroundCallbackDepth {
			return
		}
		runnable, ok := d.popDeferredMain(allowCoroutines)
		if !ok {
			return
		}
		executeRunnable(runnable)
	}
}

func (d *AppleDispatcher) drainMainQueue() {
	for {
		if d.closed.Load() {
			d.wakePosted.Store(false)
			return
		}
		if gpui.AppBorrowed() {
			d.wakePosted.Store(false)
			d.deferredPending.Store(true)
			d.ensureRunLoopObserver()
			return
		}
		allowCoroutines := callbackDepth() == foregroundCallbackDepth
		d.runDeferredMain(allowCoroutines)
		for {
			if d.closed.Load() {
				d.wakePosted.Store(false)
				return
			}
			if gpui.AppBorrowed() {
				d.wakePosted.Store(false)
				d.deferredPending.Store(true)
				d.ensureRunLoopObserver()
				return
			}
			runnable, ok, err := d.mainReceiver.TryPop()
			if err != nil || !ok {
				break
			}
			if !allowCoroutines && runnable.UsesCoroutine() {
				d.deferMainRunnable(runnable)
				continue
			}
			executeRunnable(runnable)
		}

		d.wakePosted.Store(false)
		if d.closed.Load() {
			return
		}
		if gpui.AppBorrowed() {
			d.deferredPending.Store(true)
			d.ensureRunLoopObserver()
			return
		}
		if runnable, ok := d.popDeferredMain(allowCoroutines); ok {
			d.wakePosted.Store(true)
			executeRunnable(runnable)
			continue
		}
		runnable, ok, err := d.mainReceiver.TryPop()
		if err != nil || !ok {
			if d.hasDeferredMain() {
				d.deferredPending.Store(true)
				d.ensureRunLoopObserver()
			}
			return
		}
		d.wakePosted.Store(true)
		if !allowCoroutines && runnable.UsesCoroutine() {
			d.deferMainRunnable(runnable)
			continue
		}
		executeRunnable(runnable)
	}
}

func (d *AppleDispatcher) flushDeferredFromObserver() {
	if d.closed.Load() || !d.deferredPending.Load() {
		return
	}
	if !d.deferredPending.Swap(false) {
		return
	}
	if gpui.AppBorrowed() {
		d.deferredPending.Store(true)
		return
	}
	allowCoroutines := callbackDepth() == foregroundCallbackDepth
	d.runDeferredMain(allowCoroutines)
	if !gpui.AppBorrowed() {
		d.drainMainQueue()
	}
	if gpui.AppBorrowed() || d.hasDeferredMain() {
		d.deferredPending.Store(true)
	}
}

func executeRunnable(runnable gpui.RunnableVariant) {
	thread := currentProfilerThread()
	location := runnable.Metadata().Location
	spawned := runnable.Metadata().Spawned
	gpui.UpdateRunningTask(thread, spawned, location)
	runnable.Run()
	gpui.SaveTaskTiming(thread)
}
