package gpui

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"weak"

	"github.com/megascan/gpui-go/scheduler"
)

func TestExecutor_SendForegroundExecutorSubmitsFromWorker(t *testing.T) {
	dispatcher := NewTestDispatcher(0)
	foregroundExecutor := NewForegroundExecutor(dispatcher.Clone())
	sendExecutor := foregroundExecutor.ToSend()
	submitted := make(chan *Task[int])
	go func() {
		submitted <- sendExecutor.Spawn(func(*scheduler.Scope) (int, error) {
			if !dispatcher.IsMainThread() {
				t.Error("foreground task must run on the main thread")
			}
			return 42, nil
		})
	}()
	task := <-submitted

	dispatcher.RunUntilParked()
	if !task.IsReady() {
		t.Fatal("task did not complete")
	}
	r := scheduler.BlockOn[scheduler.Result[int]](task)
	if r.Err != nil || r.Value != 42 {
		t.Fatalf("got %d, %v, want 42", r.Value, r.Err)
	}
}

func createExecutorTestApp() (*TestDispatcher, BackgroundExecutor, *AppCell) {
	dispatcher := NewTestDispatcher(0)
	arcDispatcher := dispatcher.Clone()
	backgroundExecutor := NewBackgroundExecutor(arcDispatcher)
	foregroundExecutor := NewForegroundExecutor(arcDispatcher)

	platform := NewTestPlatform(backgroundExecutor, foregroundExecutor)
	httpClient := fakeHTTPClientWith404Response()

	app := newApp(platform, NoAssets{}, httpClient)
	return dispatcher, backgroundExecutor, app
}

func TestExecutor_SanityTestTasksRun(t *testing.T) {
	dispatcher, _, app := createExecutorTestApp()
	borrow := app.Borrow()
	foregroundExecutor := borrow.Get().foregroundExecutor
	borrow.Release()

	taskRan := false

	foregroundExecutor.Spawn(func(*scheduler.Scope) (struct{}, error) {
		taskRan = true
		return struct{}{}, nil
	}).Detach()

	dispatcher.RunUntilParked()

	if !taskRan {
		t.Fatal("Task should run normally when app is alive")
	}
}

func TestExecutor_ScopedWaitsForEveryFuture(t *testing.T) {
	dispatcher := NewTestDispatcher(0)
	background := NewBackgroundExecutor(dispatcher)
	foreground := NewForegroundExecutor(dispatcher)
	var results [4]int
	task := foreground.Spawn(func(s *scheduler.Scope) (struct{}, error) {
		background.Scoped(s, func(scope *Scope) {
			for i := range results {
				scope.Spawn(func(*scheduler.Scope) {
					results[i] = i + 1
				})
			}
		})
		return struct{}{}, nil
	})
	dispatcher.RunUntilParked()
	if !task.IsReady() {
		t.Fatal("scoped task did not complete")
	}
	task.Detach()
	if results != [4]int{1, 2, 3, 4} {
		t.Fatalf("results %v", results)
	}
}

func TestExecutor_ScopedCancelClosesUnstartedFutures(t *testing.T) {
	dispatcher := NewTestDispatcher(0)
	background := NewBackgroundExecutor(dispatcher)
	foreground := NewForegroundExecutor(dispatcher)
	ran := 0
	task := foreground.Spawn(func(s *scheduler.Scope) (struct{}, error) {
		background.Scoped(s, func(scope *Scope) {
			for range 3 {
				scope.Spawn(func(*scheduler.Scope) { ran++ })
			}
		})
		return struct{}{}, nil
	})
	dispatcher.Tick(false)
	task.Cancel()
	dispatcher.RunUntilParked()
	if ran > 3 {
		t.Fatalf("ran %d", ran)
	}
}

func TestExecutor_TimerZeroIsReady(t *testing.T) {
	background := NewBackgroundExecutor(NewTestDispatcher(0))
	if !background.Timer(0).IsReady() {
		t.Fatal("zero timer must be ready")
	}
}

func TestForegroundExecutor_DispatchCallback(t *testing.T) {
	dispatcher := NewTestDispatcher(0)
	foreground := NewForegroundExecutor(dispatcher.Clone())
	send := foreground.ToSend()

	var ran [2]bool
	var onMain [2]bool
	foreground.DispatchCallback(func() {
		ran[0] = true
		onMain[0] = dispatcher.IsMainThread()
	})

	done := make(chan struct{})
	go func() {
		send.DispatchCallback(func() {
			ran[1] = true
			onMain[1] = dispatcher.IsMainThread()
		})
		close(done)
	}()
	<-done

	dispatcher.RunUntilParked()
	if !ran[0] || !ran[1] {
		t.Fatalf("ran = %v, want [true true]", ran)
	}
	if !onMain[0] || !onMain[1] {
		t.Fatalf("onMain = %v, want [true true]", onMain)
	}
}

func TestForegroundExecutor_AppBorrowed(t *testing.T) {
	if AppBorrowed() {
		t.Fatal("AppBorrowed() = true before borrow")
	}
	cell := newBareApp()
	shared := cell.Borrow()
	if !AppBorrowed() {
		t.Fatal("AppBorrowed() = false during shared borrow")
	}
	shared.Release()
	shared.Release()
	if AppBorrowed() {
		t.Fatal("AppBorrowed() = true after shared Release")
	}
	mut := cell.BorrowMut()
	if !AppBorrowed() {
		t.Fatal("AppBorrowed() = false during mutable borrow")
	}
	mut.Release()
	mut.Release()
	if AppBorrowed() {
		t.Fatal("AppBorrowed() = true after mutable Release")
	}
}

func TestExecutor_ScopedCancelOnMainThreadAwaitingForegroundWork(t *testing.T) {
	dispatcher := NewThreadedDispatcher()
	background := NewBackgroundExecutor(dispatcher)
	foreground := NewForegroundExecutor(dispatcher)
	sendForeground := foreground.ToSend()
	defer runtime.KeepAlive(background)
	defer runtime.KeepAlive(foreground)

	childStarted := make(chan struct{})
	releaseChild := make(chan struct{})
	var fgRan atomic.Bool
	var childFinished atomic.Bool

	parent := foreground.Spawn(func(s *scheduler.Scope) (struct{}, error) {
		_ = background.Scoped(s, func(scope *Scope) {
			scope.Spawn(func(*scheduler.Scope) {
				close(childStarted)
				<-releaseChild
				fgDone := make(chan struct{})
				sendForeground.Spawn(func(*scheduler.Scope) (struct{}, error) {
					fgRan.Store(true)
					close(fgDone)
					return struct{}{}, nil
				}).Detach()
				<-fgDone
				childFinished.Store(true)
			})
		})
		return struct{}{}, nil
	})

	dispatcher.RunReadyMainTasks()

	select {
	case <-childStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("scoped child did not start")
	}

	go func() {
		time.Sleep(10 * time.Millisecond)
		close(releaseChild)
	}()

	done := make(chan struct{})
	go func() {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			panic("canceling Scoped on main thread deadlocked")
		}
	}()

	parent.Cancel()
	dispatcher.RunReadyMainTasks()
	close(done)

	if !fgRan.Load() {
		t.Fatal("foreground task awaited by started child did not run")
	}
	if !childFinished.Load() {
		t.Fatal("started child did not finish before Scoped unwind completed")
	}
}

func TestExecutor_DrainTasksWithQueuedScopedParentAndStartedChildren(t *testing.T) {
	for seed := uint64(0); seed < 16; seed++ {
		dispatcher := NewTestDispatcher(seed)
		background := NewBackgroundExecutor(dispatcher)
		foreground := NewForegroundExecutor(dispatcher)

		gateTx, gateRx := scheduler.Oneshot[struct{}]()
		var childStarted atomic.Bool
		var childUnwound atomic.Bool

		foreground.Spawn(func(s *scheduler.Scope) (struct{}, error) {
			_ = background.Scoped(s, func(scope *Scope) {
				scope.Spawn(func(cs *scheduler.Scope) {
					childStarted.Store(true)
					defer childUnwound.Store(true)
					_, _ = gateRx.Recv(cs)
				})
				scope.Spawn(func(cs *scheduler.Scope) {
					_, _ = background.Timer(time.Second).Await(cs)
				})
			})
			return struct{}{}, nil
		}).Detach()

		for range 10 {
			if childStarted.Load() {
				break
			}
			dispatcher.Tick(false)
		}
		if !childStarted.Load() {
			t.Fatalf("seed %d: scoped child never started", seed)
		}

		dispatcher.DrainTasks()
		gateTx.Close()
		dispatcher.DrainTasks()

		if !childUnwound.Load() {
			t.Fatalf("seed %d: started child did not unwind during DrainTasks", seed)
		}
	}
}

func TestForegroundExecutor_ExpiredWeakTestSchedulerClosesRunnable(t *testing.T) {
	dispatcher := NewTestDispatcher(0)
	weakScheduler := weak.Make(dispatcher.Scheduler())
	foreground := NewForegroundExecutor(dispatcher)
	sender, receiver := scheduler.Oneshot[struct{}]()

	var unwound atomic.Bool
	foreground.Spawn(func(s *scheduler.Scope) (struct{}, error) {
		defer unwound.Store(true)
		_, _ = receiver.Recv(s)
		return struct{}{}, nil
	}).Detach()

	dispatcher.RunUntilParked()
	if unwound.Load() {
		t.Fatal("coroutine unwound before wake")
	}

	foreground = ForegroundExecutor{}
	dispatcher = nil
	collected := false
	for range 20 {
		runtime.GC()
		if weakScheduler.Value() == nil {
			collected = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !collected {
		t.Fatal("TestScheduler was not garbage collected")
	}

	sender.Close()
	if !unwound.Load() {
		t.Fatal("expired weak TestScheduler dispatch in NewForegroundExecutor must close runnable")
	}
}
