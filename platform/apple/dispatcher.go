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
// resize, menus, modal sessions) is queued and retried until the nested loop returns.
// Non-coroutine callback runnables run immediately during nested loops when the App is not
// borrowed.
type AppleDispatcher struct {
	gpui.PlatformDispatcherDefaults
	backgroundSender *gpui.PriorityQueueSender[gpui.RunnableVariant]
	mainSender       *gpui.PriorityQueueSender[gpui.RunnableVariant]
	mainReceiver     *gpui.PriorityQueueReceiver[gpui.RunnableVariant]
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
	gpui.BindPlatformDispatcherDefaults(&d.PlatformDispatcherDefaults, d)
	return d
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
	gpuiutil.LogErr(d.backgroundSender.Send(priority, runnable))
}

// PumpMainThread runs one ready main-thread runnable when called on the main thread while no App
// is borrowed, deferring coroutines when nested inside a modal loop.
func (d *AppleDispatcher) PumpMainThread() bool {
	if !d.IsMainThread() || gpui.AppBorrowed() {
		return false
	}
	allowCoroutines := callbackDepth() == foregroundCallbackDepth
	if runnable, ok := popDeferredMain(allowCoroutines); ok {
		executeRunnable(runnable)
		return true
	}
	for {
		runnable, ok, err := d.mainReceiver.TryPop()
		if err != nil || !ok {
			return false
		}
		if !allowCoroutines && runnable.UsesCoroutine() {
			deferredMain = append(deferredMain, runnable)
			scheduleDeferredRetry()
			continue
		}
		executeRunnable(runnable)
		return true
	}
}

// DispatchOnMainThread runs runnable on the main queue.
func (d *AppleDispatcher) DispatchOnMainThread(runnable gpui.RunnableVariant, priority gpui.Priority) {
	if err := d.mainSender.Send(priority, runnable); err != nil {
		return
	}
	d.NotifyMainThreadWakers()
	context := mainWakes.Insert(d)
	gcd.MainQueue().ExecAsyncF(context, trampolineFunction())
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
	mainWakes       gcd.Handles[*AppleDispatcher]
	trampolineOnce  sync.Once
	trampolineFn    gcd.Function
	profilerThreads sync.Map
)

func trampolineFunction() gcd.Function {
	trampolineOnce.Do(func() {
		trampolineFn = gcd.NewFunction(trampoline)
	})
	return trampolineFn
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
	d, ok := mainWakes.Take(context)
	if !ok {
		return
	}
	runnable, ok, err := d.mainReceiver.TryPop()
	if err != nil || !ok {
		return
	}
	handleMainRunnable(runnable)
}

const (
	foregroundCallbackDepth = 1
	deferredRetryInterval   = 8 * time.Millisecond
)

var (
	deferredMain         []gpui.RunnableVariant
	deferredRetryPending bool
	callbackDepth        = scheduler.CallbackDepth
	scheduleRetry        func()
)

func handleMainRunnable(runnable gpui.RunnableVariant) {
	if gpui.AppBorrowed() {
		deferredMain = append(deferredMain, runnable)
		scheduleDeferredRetry()
		return
	}
	allowCoroutines := callbackDepth() == foregroundCallbackDepth
	runDeferredMain(allowCoroutines)
	if gpui.AppBorrowed() || (!allowCoroutines && runnable.UsesCoroutine()) {
		deferredMain = append(deferredMain, runnable)
		scheduleDeferredRetry()
		return
	}
	executeRunnable(runnable)
}

func scheduleDeferredRetry() {
	if deferredRetryPending {
		return
	}
	deferredRetryPending = true
	if scheduleRetry != nil {
		scheduleRetry()
		return
	}
	gcd.MainQueue().AsyncAfter(gcd.After(deferredRetryInterval), retryDeferredMain)
}

func retryDeferredMain() {
	deferredRetryPending = false
	if gpui.AppBorrowed() {
		if len(deferredMain) != 0 {
			scheduleDeferredRetry()
		}
		return
	}
	allowCoroutines := callbackDepth() == foregroundCallbackDepth
	runDeferredMain(allowCoroutines)
	if len(deferredMain) != 0 {
		scheduleDeferredRetry()
	}
}

func popDeferredMain(allowCoroutines bool) (gpui.RunnableVariant, bool) {
	for idx, runnable := range deferredMain {
		if !allowCoroutines && runnable.UsesCoroutine() {
			continue
		}
		copy(deferredMain[idx:], deferredMain[idx+1:])
		last := len(deferredMain) - 1
		deferredMain[last] = nil
		deferredMain = deferredMain[:last]
		return runnable, true
	}
	return nil, false
}

func runDeferredMain(allowCoroutines bool) {
	for !gpui.AppBorrowed() {
		if allowCoroutines && callbackDepth() != foregroundCallbackDepth {
			return
		}
		runnable, ok := popDeferredMain(allowCoroutines)
		if !ok {
			return
		}
		executeRunnable(runnable)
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
