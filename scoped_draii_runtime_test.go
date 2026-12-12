package gpui

import (
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/megascan/gpui-go/scheduler"
)

type draiiTestView struct{}

func (*draiiTestView) Render(*Window, *Context[draiiTestView]) IntoElement {
	return NewDiv()
}

type draiiTestEntity struct {
	value int
}

func waitForCondition(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		runtime.GC()
		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}
	if !cond() {
		t.Fatal("condition was not met before timeout")
	}
}

func takeAppStrictLeakReports(cx *TestAppContext) []string {
	lock := cx.app.BorrowMut()
	defer lock.Release()
	return lock.entities.takeStrictLeakReports()
}

func TestNativeView_AbandonedCleanupClosesAttachmentAndReportsStrictLeak(t *testing.T) {
	dispatcher := NewTestDispatcher(1)
	cx := TestAppContextBuild(dispatcher.Clone(), Some(t.Name()))
	defer func() {
		cx.Update(func(cx *App) { cx.Quit() })
		cx.RunUntilParked()
		cx.release()
		dispatcher.DrainTasks()
		dispatcher.Scheduler().EndTest()
	}()

	view, wcx := cx.AddWindowView(func(*Window, *Context[draiiTestView]) *draiiTestView {
		return &draiiTestView{}
	})
	defer view.Release()

	var tw *TestWindow
	func() {
		wcx.Update(func(window *Window, cx *App) {
			var ok bool
			tw, ok = window.platformWindow.(*TestWindow)
			if !ok {
				t.Fatalf("expected *TestWindow, got %T", window.platformWindow)
			}

			nv, err := NewNativeView(0x1234, window, cx)
			if err != nil {
				t.Fatalf("NewNativeView: %v", err)
			}
			clone := nv.Clone()
			if got := tw.AttachedNativeViewCount(); got != 1 {
				t.Fatalf("attached native views = %d, want 1", got)
			}
			nv.Release()
			if got := tw.AttachedNativeViewCount(); got != 1 {
				t.Fatalf("attached native views after releasing first handle = %d, want 1", got)
			}
			_ = clone
		})
	}()

	waitForCondition(t, 2*time.Second, func() bool {
		return tw.AttachedNativeViewCount() == 0
	})
	runPendingCleanups()

	reports := takeAppStrictLeakReports(cx)
	found := false
	for _, r := range reports {
		if strings.Contains(r, "NativeView") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected strict leak report for abandoned NativeView, got %v", reports)
	}
}

func TestScopedLeakSink_ParallelAppsHaveZeroCrossTestBleed(t *testing.T) {
	var wg sync.WaitGroup
	var drawMu sync.Mutex
	start := make(chan struct{})

	var leakerReports []string
	var cleanReports []string

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		dispatcher := NewTestDispatcher(11)
		cx := TestAppContextBuild(dispatcher.Clone(), Some(t.Name()+"/leaker"))
		defer func() {
			drawMu.Lock()
			cx.Update(func(cx *App) { cx.Quit() })
			cx.RunUntilParked()
			drawMu.Unlock()
			cx.release()
			dispatcher.DrainTasks()
			dispatcher.Scheduler().EndTest()
		}()

		drawMu.Lock()
		view, wcx := cx.AddWindowView(func(*Window, *Context[draiiTestView]) *draiiTestView {
			return &draiiTestView{}
		})
		drawMu.Unlock()
		defer view.Release()

		func() {
			wcx.Update(func(window *Window, cx *App) {
				_ = cx.New(func(*Context[draiiTestEntity]) *draiiTestEntity { return &draiiTestEntity{value: 1} })
				_ = cx.FocusHandle()
				_ = cx.Spawn(func(*AsyncApp) (struct{}, error) { return struct{}{}, nil })
				nv, err := NewNativeView(0xBEEF, window, cx)
				if err != nil {
					t.Errorf("leaker NewNativeView: %v", err)
				}
				_ = nv
				_ = cx.OnAppQuit(func(*App) scheduler.Future[struct{}] {
					return scheduler.Async(func(*scheduler.Scope) struct{} { return struct{}{} })
				})
			})
		}()

		waitForCondition(t, 2*time.Second, func() bool {
			runPendingCleanups()
			leakerReports = append(leakerReports, takeAppStrictLeakReports(cx)...)
			joined := strings.Join(leakerReports, "\n")
			return strings.Contains(joined, "Entity") &&
				strings.Contains(joined, "Focus handle") &&
				strings.Contains(joined, "Task") &&
				strings.Contains(joined, "NativeView") &&
				strings.Contains(joined, "Subscription")
		})
	}()

	go func() {
		defer wg.Done()
		<-start
		dispatcher := NewTestDispatcher(22)
		cx := TestAppContextBuild(dispatcher.Clone(), Some(t.Name()+"/clean"))
		defer func() {
			drawMu.Lock()
			cx.Update(func(cx *App) { cx.Quit() })
			cx.RunUntilParked()
			drawMu.Unlock()
			cx.release()
			dispatcher.DrainTasks()
			dispatcher.Scheduler().EndTest()
		}()

		drawMu.Lock()
		view, wcx := cx.AddWindowView(func(*Window, *Context[draiiTestView]) *draiiTestView {
			return &draiiTestView{}
		})
		drawMu.Unlock()
		defer view.Release()

		for range 5 {
			wcx.Update(func(window *Window, cx *App) {
				e := cx.New(func(*Context[draiiTestEntity]) *draiiTestEntity { return &draiiTestEntity{value: 2} })
				e.Release()
				f := cx.FocusHandle()
				f.Release()
				task := cx.Spawn(func(*AsyncApp) (struct{}, error) { return struct{}{}, nil })
				task.Cancel()
				nv, err := NewNativeView(0xCAFE, window, cx)
				if err != nil {
					t.Errorf("clean NewNativeView: %v", err)
				}
				nv.Release()
				sub := cx.OnAppQuit(func(*App) scheduler.Future[struct{}] {
					return scheduler.Async(func(*scheduler.Scope) struct{} { return struct{}{} })
				})
				sub.Unsubscribe()
			})
			runtime.GC()
		}
		runPendingCleanups()
		cleanReports = takeAppStrictLeakReports(cx)
	}()

	close(start)
	wg.Wait()

	if len(cleanReports) != 0 {
		t.Fatalf("clean App received cross-test leak reports: %v", cleanReports)
	}
	joined := strings.Join(leakerReports, "\n")
	for _, want := range []string{"Entity", "Focus handle", "Task", "NativeView", "Subscription"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("leaker App missing %q leak report; got:\n%s", want, joined)
		}
	}
}

func TestCleanup_EntityAndFocusOverReleaseAndMissingEntryRecordDiagnosticWithoutPanic(t *testing.T) {
	em := newEntityMap()
	sinkWeak := weak.Make(em.leakSink())
	entityType := reflect.TypeFor[draiiTestEntity]()

	missingID := EntityID(999999)
	collectEntityHandle(entityHandleCleanup{
		entityID:   missingID,
		entityMap:  weak.Make(em.refCounts),
		entityType: entityType,
		leakSink:   sinkWeak,
	})

	slot := em.reserve[draiiTestEntity]()
	e := em.insert(slot, &draiiTestEntity{value: 42})
	id := e.EntityID()
	e.Release()
	collectEntityHandle(entityHandleCleanup{
		entityID:   id,
		entityMap:  weak.Make(em.refCounts),
		entityType: entityType,
		leakSink:   sinkWeak,
	})
	em.takeDropped()

	entityReports := em.takeStrictLeakReports()
	joinedEntity := strings.Join(entityReports, "\n")
	if !strings.Contains(joinedEntity, "missing") {
		t.Fatalf("expected missing-entry diagnostic for entity cleanup, got: %v", entityReports)
	}
	if !strings.Contains(joinedEntity, "over-release") {
		t.Fatalf("expected over-release diagnostic for entity cleanup, got: %v", entityReports)
	}

	focusSink := scheduler.NewLeakSink()
	fm := newFocusMap(focusSink)

	collectFocusHandle(focusHandleCleanup{
		id:       FocusID(888888),
		handles:  weak.Make(fm),
		leakSink: weak.Make(focusSink),
	})

	fid := fm.insert(&focusRef{})
	collectFocusHandle(focusHandleCleanup{
		id:       fid,
		handles:  weak.Make(fm),
		leakSink: weak.Make(focusSink),
	})

	focusReports := focusSink.Take()
	joinedFocus := strings.Join(focusReports, "\n")
	if !strings.Contains(joinedFocus, "missing") {
		t.Fatalf("expected missing-entry diagnostic for focus cleanup, got: %v", focusReports)
	}
	if !strings.Contains(joinedFocus, "over-release") {
		t.Fatalf("expected over-release diagnostic for focus cleanup, got: %v", focusReports)
	}
}

func TestThreadedDispatcher_IsMainThreadNestedOffThreadAndRealtime(t *testing.T) {
	before := scheduler.TrackedCoroutineCount()
	dispatcher := NewThreadedDispatcher()
	fg := NewForegroundExecutor(dispatcher)
	bg := NewBackgroundExecutor(dispatcher)
	defer runtime.KeepAlive(fg)
	defer runtime.KeepAlive(bg)

	if !dispatcher.IsMainThread() {
		t.Fatal("IsMainThread must be true on dispatcher owner goroutine")
	}

	var fgLevel1, fgLevel2, fgLevel3 bool
	fgTask := fg.Spawn(func(s1 *scheduler.Scope) (struct{}, error) {
		fgLevel1 = dispatcher.IsMainThread()
		inner := scheduler.Async(func(s2 *scheduler.Scope) struct{} {
			fgLevel2 = dispatcher.IsMainThread()
			deepest := scheduler.Async(func(s3 *scheduler.Scope) struct{} {
				fgLevel3 = dispatcher.IsMainThread()
				return struct{}{}
			})
			scheduler.Await(s2, deepest)
			return struct{}{}
		})
		scheduler.Await(s1, inner)
		return struct{}{}, nil
	})
	defer fgTask.Cancel()
	dispatcher.RunUntilIdle()
	if !fgLevel1 || !fgLevel2 || !fgLevel3 {
		t.Fatalf("expected IsMainThread=true at all nested foreground levels, got (%v, %v, %v)", fgLevel1, fgLevel2, fgLevel3)
	}

	bgDone := make(chan [2]bool, 1)
	bgTask := bg.Spawn(func(s1 *scheduler.Scope) (struct{}, error) {
		outer := dispatcher.IsMainThread()
		var inner bool
		nested := scheduler.Async(func(s2 *scheduler.Scope) struct{} {
			inner = dispatcher.IsMainThread()
			return struct{}{}
		})
		scheduler.Await(s1, nested)
		bgDone <- [2]bool{outer, inner}
		return struct{}{}, nil
	})
	defer bgTask.Cancel()
	select {
	case res := <-bgDone:
		if res[0] || res[1] {
			t.Fatalf("expected IsMainThread=false on background coroutines, got %v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background coroutine")
	}

	rtDone := make(chan bool, 1)
	dispatcher.SpawnRealtime(func() {
		rtDone <- dispatcher.IsMainThread()
	})
	select {
	case isMain := <-rtDone:
		if isMain {
			t.Fatal("expected IsMainThread=false inside SpawnRealtime")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SpawnRealtime")
	}

	fgTask.Cancel()
	bgTask.Cancel()
	waitForCondition(t, 2*time.Second, func() bool {
		return scheduler.TrackedCoroutineCount() <= before
	})
}

func TestDispatchCallback_AppAndAsyncAppRunOnMainThreadAndSafeAfterQuit(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		var appRanOnMain, asyncRanOnMain, fgRanOnMain bool
		var counter int

		cx.Update(func(cx *App) {
			cx.ForegroundExecutor().DispatchCallback(func() {
				fgRanOnMain = tc.Dispatcher().IsMainThread()
				counter++
			})
			cx.DispatchCallback(func(cx *App) {
				appRanOnMain = tc.Dispatcher().IsMainThread()
				counter += 10
			})
			acx := cx.ToAsync()
			acx.DispatchCallback(func(cx *App) {
				asyncRanOnMain = tc.Dispatcher().IsMainThread()
				counter += 100
			})
		})

		cx.RunUntilParked()
		if !fgRanOnMain || !appRanOnMain || !asyncRanOnMain {
			t.Fatalf("expected callbacks on main thread, got fg=%v app=%v async=%v", fgRanOnMain, appRanOnMain, asyncRanOnMain)
		}
		if counter != 111 {
			t.Fatalf("counter = %d, want 111", counter)
		}

		var acx *AsyncApp
		cx.Update(func(cx *App) {
			acx = cx.ToAsync()
		})
		cx.Update(func(cx *App) {
			cx.Quit()
		})
		cx.RunUntilParked()
		acx.DispatchCallback(func(cx *App) {
		})
		cx.RunUntilParked()
	})
}
