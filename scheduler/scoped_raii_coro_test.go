package scheduler

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"weak"
)

func waitForCleanup(cond func() bool) bool {
	for range 40 {
		runtime.GC()
		runtime.Gosched()
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cond()
}

func abandonSpawnedTask(ex LocalExecutor, canceled *atomic.Bool, rx *OneshotReceiver[struct{}]) {
	_ = ex.Spawn(func(s *Scope) (int, error) {
		defer canceled.Store(true)
		_, _ = rx.Recv(s)
		return 1, nil
	})
}

func abandonFallibleTask(ex LocalExecutor, canceled *atomic.Bool, rx *OneshotReceiver[struct{}]) {
	t := ex.Spawn(func(s *Scope) (int, error) {
		defer canceled.Store(true)
		_, _ = rx.Recv(s)
		return 1, nil
	})
	_ = t.Fallible()
}

func abandonDowncastTask(bg BackgroundExecutor, canceled *atomic.Bool, rx *OneshotReceiver[struct{}]) {
	inner := bg.Spawn(func(s *Scope) (any, error) {
		defer canceled.Store(true)
		_, _ = rx.Recv(s)
		return 42, nil
	})
	_ = TaskAnyDowncast[int](inner)
}

func TestTask_AbandonedTriggersCleanupAndReportsStrictLeak(t *testing.T) {
	ts := NewTestScheduler(TestSchedulerConfig{Seed: 1, RandomizeOrder: false})
	sink := NewLeakSink()
	sessionID := ts.AllocateSessionID()
	ex := NewLocalExecutor(sessionID, ts, func(r *Runnable) {
		ts.ScheduleLocal(sessionID, r)
	}).WithLeakSink(weak.Make(sink))

	tx, rx := Oneshot[struct{}]()
	defer tx.Close()
	var canceled atomic.Bool
	abandonSpawnedTask(ex, &canceled, rx)

	ts.Tick()

	var reports []string
	if !waitForCleanup(func() bool {
		ts.Run()
		reports = append(reports, sink.Take()...)
		return canceled.Load() && (!StrictLeakDetection() || len(reports) > 0)
	}) {
		t.Fatalf("abandoned task cleanup did not cancel (%v) or report strict leak (%q)", canceled.Load(), reports)
	}
	if StrictLeakDetection() {
		if len(reports) != 1 || !strings.Contains(reports[0], "Task was collected without Await, Detach, or Cancel") {
			t.Fatalf("unexpected strict leak reports: %q", reports)
		}
	}
	ts.EndTest()
}

func TestTask_FallibleTransfersCleanupOwnership(t *testing.T) {
	ts := NewTestScheduler(TestSchedulerConfig{Seed: 2, RandomizeOrder: false})
	sink := NewLeakSink()
	sessionID := ts.AllocateSessionID()
	ex := NewLocalExecutor(sessionID, ts, func(r *Runnable) {
		ts.ScheduleLocal(sessionID, r)
	}).WithLeakSink(weak.Make(sink))

	tx1, rx1 := Oneshot[struct{}]()
	var canceled1 atomic.Bool
	ft := func() *FallibleTask[int] {
		orig := ex.Spawn(func(s *Scope) (int, error) {
			defer canceled1.Store(true)
			_, _ = rx1.Recv(s)
			return 7, nil
		})
		return orig.Fallible()
	}()
	ts.Tick()
	for range 5 {
		runtime.GC()
		runtime.Gosched()
	}
	ts.Run()
	if canceled1.Load() {
		t.Fatal("original Task GC canceled a live FallibleTask")
	}
	if reports := sink.Take(); len(reports) != 0 {
		t.Fatalf("unexpected leak reports while FallibleTask is live: %q", reports)
	}
	_ = tx1.Send(struct{}{})
	ts.Run()
	v, ok := ft.Poll(NewContext(noopWaker{}))
	if !ok || v.Err != nil || v.Value != 7 {
		t.Fatalf("FallibleTask poll = (%+v, %v), want (7, nil, true)", v, ok)
	}

	tx2, rx2 := Oneshot[struct{}]()
	defer tx2.Close()
	var canceled2 atomic.Bool
	abandonFallibleTask(ex, &canceled2, rx2)
	ts.Tick()

	var reports []string
	if !waitForCleanup(func() bool {
		ts.Run()
		reports = append(reports, sink.Take()...)
		return canceled2.Load() && (!StrictLeakDetection() || len(reports) > 0)
	}) {
		t.Fatalf("abandoned FallibleTask cleanup did not cancel (%v) or report (%q)", canceled2.Load(), reports)
	}
	if StrictLeakDetection() && len(reports) != 1 {
		t.Fatalf("expected exactly 1 leak report for abandoned FallibleTask, got %q", reports)
	}
	ts.EndTest()
}

func TestTask_DowncastAbandonedReportsOnce(t *testing.T) {
	ts := NewTestScheduler(TestSchedulerConfig{Seed: 3, RandomizeOrder: false})
	bg := NewBackgroundExecutor(ts)
	tx, rx := Oneshot[struct{}]()
	defer tx.Close()
	var canceled atomic.Bool

	abandonDowncastTask(bg, &canceled, rx)
	ts.Tick()

	var reports []string
	if !waitForCleanup(func() bool {
		ts.Run()
		reports = append(reports, ts.LeakSink().Take()...)
		return canceled.Load() && (!StrictLeakDetection() || len(reports) > 0)
	}) {
		t.Fatalf("abandoned downcast task cleanup did not fire: canceled=%v reports=%q", canceled.Load(), reports)
	}
	if StrictLeakDetection() && len(reports) != 1 {
		t.Fatalf("expected exactly 1 leak report for downcast task, got %q", reports)
	}
	ts.EndTest()
}

func TestLeakSink_BoundedFallbackCapacity(t *testing.T) {
	sink := NewBoundedLeakSink(4)
	for i := range 10 {
		sink.Record(fmt.Sprintf("leak-%d", i))
	}
	got := sink.Take()
	if len(got) != 4 {
		t.Fatalf("len(got) = %d, want 4", len(got))
	}
	if got[0] != "leak-6" || got[3] != "leak-9" {
		t.Fatalf("got = %v, want [leak-6 .. leak-9]", got)
	}
}

func TestTestScheduler_ParallelScopedLeakIsolation(t *testing.T) {
	for i := range 4 {
		i := i
		t.Run(fmt.Sprintf("worker_%d", i), func(t *testing.T) {
			t.Parallel()
			ts := NewTestScheduler(TestSchedulerConfig{Seed: uint64(i + 10), RandomizeOrder: false})
			bg := NewBackgroundExecutor(ts)

			if i%2 == 0 {
				tx, rx := Oneshot[struct{}]()
				defer tx.Close()
				task := bg.Spawn(func(s *Scope) (int, error) {
					_, _ = rx.Recv(s)
					return 1, nil
				})
				ts.Tick()
				task.Cancel()
				ts.Run()
				for range 5 {
					runtime.GC()
					runtime.Gosched()
				}
				if reports := ts.LeakSink().Take(); len(reports) != 0 {
					t.Fatalf("clean worker %d saw cross-test leaks: %q", i, reports)
				}
			} else {
				tx, rx := Oneshot[struct{}]()
				defer tx.Close()
				var canceled atomic.Bool
				func() {
					_ = bg.Spawn(func(s *Scope) (int, error) {
						defer canceled.Store(true)
						_, _ = rx.Recv(s)
						return 1, nil
					})
				}()
				ts.Tick()
				var reports []string
				if !waitForCleanup(func() bool {
					ts.Run()
					reports = append(reports, ts.LeakSink().Take()...)
					return canceled.Load() && (!StrictLeakDetection() || len(reports) > 0)
				}) {
					t.Fatalf("leaking worker %d did not observe its own leak", i)
				}
				if StrictLeakDetection() && len(reports) != 1 {
					t.Fatalf("leaking worker %d saw %d reports (expected 1): %q", i, len(reports), reports)
				}
			}
			ts.EndTest()
		})
	}
}

func TestCoroutineOwnerTracking_NestedOffThreadAndRealtime(t *testing.T) {
	ts := NewTestScheduler(TestSchedulerConfig{Seed: 0, RandomizeOrder: false})
	sh := ts.state

	if !sh.onOwnerThread() {
		t.Fatal("owner goroutine must report onOwnerThread() == true")
	}

	var level1, level2, level3 bool
	f := Async(func(s1 *Scope) struct{} {
		level1 = sh.onOwnerThread()
		inner1 := Async(func(s2 *Scope) struct{} {
			level2 = sh.onOwnerThread()
			inner2 := Async(func(s3 *Scope) struct{} {
				level3 = sh.onOwnerThread()
				return struct{}{}
			})
			Await(s2, inner2)
			return struct{}{}
		})
		Await(s1, inner1)
		return struct{}{}
	})
	ts.Block(nil, f, nil)
	if !level1 || !level2 || !level3 {
		t.Fatalf("nested coroutines on owner thread: level1=%v level2=%v level3=%v, want all true", level1, level2, level3)
	}

	var offThreadPlain, offThreadCoro, offThreadNestedCoro atomic.Bool
	var wg sync.WaitGroup
	wg.Go(func() {
		offThreadPlain.Store(sh.onOwnerThread())
		outer := Async(func(s1 *Scope) struct{} {
			offThreadCoro.Store(sh.onOwnerThread())
			inner := Async(func(s2 *Scope) struct{} {
				offThreadNestedCoro.Store(sh.onOwnerThread())
				return struct{}{}
			})
			Await(s1, inner)
			return struct{}{}
		})
		BlockOn(outer)
	})
	wg.Wait()
	if offThreadPlain.Load() || offThreadCoro.Load() || offThreadNestedCoro.Load() {
		t.Fatalf("off-thread checks must be false: plain=%v coro=%v nested=%v",
			offThreadPlain.Load(), offThreadCoro.Load(), offThreadNestedCoro.Load())
	}

	rtDone := make(chan struct{})
	var rtPlain, rtCoro atomic.Bool
	ts.SpawnRealtime(func() {
		defer close(rtDone)
		rtPlain.Store(sh.onOwnerThread())
		BlockOn(Async(func(s *Scope) struct{} {
			rtCoro.Store(sh.onOwnerThread())
			return struct{}{}
		}))
	})
	<-rtDone
	if rtPlain.Load() || rtCoro.Load() {
		t.Fatalf("SpawnRealtime checks must be false: plain=%v coro=%v", rtPlain.Load(), rtCoro.Load())
	}

	ts.EndTest()
}

func TestCoroutineOwnerTracking_NoMonotonicGrowth(t *testing.T) {
	before := TrackedCoroutineCount()

	const total = 2000
	for i := range total {
		if i%2 == 0 {
			f := Async(func(s *Scope) int {
				y := Yield(1)
				Await[struct{}](s, &y)
				return i
			})
			if got := BlockOn(f); got != i {
				t.Fatalf("got %d, want %d", got, i)
			}
		} else {
			tx, rx := Oneshot[int]()
			f := Async(func(s *Scope) int {
				v, _ := rx.Recv(s)
				return v
			})
			if _, ok := f.Poll(NewContext(noopWaker{})); ok {
				t.Fatal("expected coroutine to park")
			}
			cancelFuture(f)
			tx.Close()
		}
	}

	after := TrackedCoroutineCount()
	if after > before {
		t.Fatalf("coroutine tracking map grew: before=%d after=%d", before, after)
	}
}
