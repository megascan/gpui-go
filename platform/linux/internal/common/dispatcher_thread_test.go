//go:build linux

package common

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/scheduler"
)

func TestLinuxDispatcher_IsMainThreadNestedOffThreadAndRealtime(t *testing.T) {
	tx, _ := gpui.NewPriorityQueueReceiver[gpui.RunnableVariant]()
	eventLoop, err := NewEventLoop()
	if err != nil {
		t.Fatalf("NewEventLoop: %v", err)
	}
	defer eventLoop.Close()
	ping, source, err := MakePing()
	if err != nil {
		t.Fatalf("MakePing: %v", err)
	}
	defer source.Close()
	sender := &PriorityQueueCalloopSender[gpui.RunnableVariant]{
		sender: tx,
		ping:   ping,
	}
	d := NewLinuxDispatcher(sender)
	defer d.Close()

	if !d.IsMainThread() {
		t.Fatal("creating goroutine must report IsMainThread() == true")
	}

	var outerMain, middleMain, innerMain bool
	scheduler.BlockOn(scheduler.Async(func(s1 *scheduler.Scope) struct{} {
		outerMain = d.IsMainThread()
		scheduler.Await(s1, scheduler.Async(func(s2 *scheduler.Scope) struct{} {
			middleMain = d.IsMainThread()
			scheduler.Await(s2, scheduler.Async(func(s3 *scheduler.Scope) struct{} {
				innerMain = d.IsMainThread()
				return struct{}{}
			}))
			return struct{}{}
		}))
		return struct{}{}
	}))
	if !outerMain || !middleMain || !innerMain {
		t.Fatalf("nested main-thread coroutines: outer=%v middle=%v inner=%v, want all true",
			outerMain, middleMain, innerMain)
	}

	var offPlain, offCoro, offNested atomic.Bool
	var wg sync.WaitGroup
	wg.Go(func() {
		offPlain.Store(d.IsMainThread())
		scheduler.BlockOn(scheduler.Async(func(s1 *scheduler.Scope) struct{} {
			offCoro.Store(d.IsMainThread())
			scheduler.Await(s1, scheduler.Async(func(s2 *scheduler.Scope) struct{} {
				offNested.Store(d.IsMainThread())
				return struct{}{}
			}))
			return struct{}{}
		}))
	})
	wg.Wait()
	if offPlain.Load() || offCoro.Load() || offNested.Load() {
		t.Fatalf("off-thread checks must be false: plain=%v coro=%v nested=%v",
			offPlain.Load(), offCoro.Load(), offNested.Load())
	}

	rtDone := make(chan struct{})
	var rtPlain, rtCoro atomic.Bool
	d.SpawnRealtime(func() {
		defer close(rtDone)
		rtPlain.Store(d.IsMainThread())
		scheduler.BlockOn(scheduler.Async(func(s *scheduler.Scope) struct{} {
			rtCoro.Store(d.IsMainThread())
			return struct{}{}
		}))
	})
	<-rtDone
	if rtPlain.Load() || rtCoro.Load() {
		t.Fatalf("SpawnRealtime checks must be false: plain=%v coro=%v", rtPlain.Load(), rtCoro.Load())
	}
}
