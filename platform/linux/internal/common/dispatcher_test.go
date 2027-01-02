//go:build linux

package common

import (
	"sync"
	"testing"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/scheduler"
	"golang.org/x/sys/unix"
)

func TestDispatcher_CalloopWorks(t *testing.T) {
	eventLoop, err := NewEventLoop()
	if err != nil {
		t.Fatal(err)
	}
	defer eventLoop.Close()
	handle := eventLoop.Handle()

	tx, rx := NewPriorityQueueCalloopReceiver[struct{}]()

	type data struct {
		gotMsg    bool
		gotClosed bool
	}
	var d data

	if _, err := InsertSource(handle, rx, func(evt ChannelEvent[struct{}]) {
		if evt.Closed {
			d.gotClosed = true
		} else {
			d.gotMsg = true
		}
	}); err != nil {
		t.Fatal(err)
	}

	if err := eventLoop.Dispatch(gpui.Some(time.Duration(0))); err != nil {
		t.Fatal(err)
	}
	if d.gotMsg || d.gotClosed {
		t.Fatalf("got %+v before anything was sent", d)
	}

	if err := tx.Send(scheduler.PriorityMedium, struct{}{}); err != nil {
		t.Fatal(err)
	}
	if err := eventLoop.Dispatch(gpui.Some(time.Duration(0))); err != nil {
		t.Fatal(err)
	}
	if !d.gotMsg || d.gotClosed {
		t.Fatalf("got %+v after a send", d)
	}

	tx.Close()
	if err := eventLoop.Dispatch(gpui.Some(time.Duration(0))); err != nil {
		t.Fatal(err)
	}
	if !d.gotMsg || !d.gotClosed {
		t.Fatalf("got %+v after the sender was dropped", d)
	}
}

func pollReadable(fd int) (bool, error) {
	pollFds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for {
		pollFds[0].Revents = 0
		n, err := unix.Poll(pollFds, 0)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return false, err
		}
		return n > 0 && pollFds[0].Revents&unix.POLLIN != 0, nil
	}
}

func TestDispatcher_CalloopSingleWakeup(t *testing.T) {
	eventLoop, err := NewEventLoop()
	if err != nil {
		t.Fatal(err)
	}
	defer eventLoop.Close()

	tx, rx := NewPriorityQueueCalloopReceiver[int]()
	defer tx.Close()

	var received []int
	var gotClosed bool
	if _, err := InsertSource(eventLoop.Handle(), rx, func(evt ChannelEvent[int]) {
		if evt.Closed {
			gotClosed = true
			return
		}
		received = append(received, evt.Msg)
	}); err != nil {
		t.Fatal(err)
	}

	if err := tx.Send(scheduler.PriorityMedium, 42); err != nil {
		t.Fatal(err)
	}
	if err := eventLoop.Dispatch(gpui.Some(time.Duration(0))); err != nil {
		t.Fatal(err)
	}
	if len(received) != 1 || received[0] != 42 || gotClosed {
		t.Fatalf("received=%v gotClosed=%v, want [42] false", received, gotClosed)
	}

	readable, err := pollReadable(rx.Fd())
	if err != nil {
		t.Fatal(err)
	}
	if readable {
		t.Fatalf("eventfd still readable after single dispatch")
	}

	if err := eventLoop.Dispatch(gpui.Some(time.Duration(0))); err != nil {
		t.Fatal(err)
	}
	if len(received) != 1 || gotClosed {
		t.Fatalf("unexpected delivery on second dispatch: received=%v gotClosed=%v", received, gotClosed)
	}
}

func TestDispatcher_CalloopConcurrentSendAndClose(t *testing.T) {
	const (
		rounds     = 20
		senders    = 4
		perSender  = 200
		totalItems = senders * perSender
	)

	for round := range rounds {
		eventLoop, err := NewEventLoop()
		if err != nil {
			t.Fatal(err)
		}

		tx, rx := NewPriorityQueueCalloopReceiver[int]()

		var received int
		var gotClosed bool
		if _, err := InsertSource(eventLoop.Handle(), rx, func(evt ChannelEvent[int]) {
			if evt.Closed {
				gotClosed = true
				return
			}
			received++
		}); err != nil {
			eventLoop.Close()
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		wg.Add(senders)
		for s := range senders {
			go func(senderID int) {
				defer wg.Done()
				priorities := [3]gpui.Priority{
					scheduler.PriorityHigh,
					scheduler.PriorityMedium,
					scheduler.PriorityLow,
				}
				for i := range perSender {
					if err := tx.Send(priorities[(senderID+i)%len(priorities)], senderID*perSender+i); err != nil {
						t.Errorf("round %d: Send failed: %v", round, err)
						return
					}
				}
			}(s)
		}
		go func() {
			wg.Wait()
			tx.Close()
		}()

		deadline := time.Now().Add(5 * time.Second)
		for !gotClosed {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				eventLoop.Close()
				t.Fatalf("round %d: timed out waiting for close (received=%d/%d)", round, received, totalItems)
			}
			if err := eventLoop.Dispatch(gpui.Some(remaining)); err != nil {
				eventLoop.Close()
				t.Fatalf("round %d: Dispatch failed: %v", round, err)
			}
		}

		eventLoop.Close()
		if received != totalItems {
			t.Fatalf("round %d: received %d items, want %d", round, received, totalItems)
		}
	}
}

func BenchmarkPriorityQueueCalloop_SendAndDispatch(b *testing.B) {
	eventLoop, err := NewEventLoop()
	if err != nil {
		b.Fatal(err)
	}
	defer eventLoop.Close()

	tx, rx := NewPriorityQueueCalloopReceiver[struct{}]()
	defer tx.Close()

	var delivered int
	if _, err := InsertSource(eventLoop.Handle(), rx, func(evt ChannelEvent[struct{}]) {
		if !evt.Closed {
			delivered++
		}
	}); err != nil {
		b.Fatal(err)
	}

	pollFds := []unix.PollFd{{Fd: int32(rx.Fd()), Events: unix.POLLIN}}
	var totalDispatches int

	b.ResetTimer()
	for b.Loop() {
		if err := tx.Send(scheduler.PriorityMedium, struct{}{}); err != nil {
			b.Fatal(err)
		}
		for {
			if err := eventLoop.Dispatch(gpui.Some(time.Duration(0))); err != nil {
				b.Fatal(err)
			}
			totalDispatches++
			var n int
			var err error
			for {
				pollFds[0].Revents = 0
				n, err = unix.Poll(pollFds, 0)
				if err != unix.EINTR {
					break
				}
			}
			if err != nil {
				b.Fatal(err)
			}
			if n == 0 {
				break
			}
		}
	}
	b.StopTimer()

	if delivered != b.N {
		b.Fatalf("delivered %d items, want %d", delivered, b.N)
	}
	b.ReportMetric(float64(totalDispatches)/float64(b.N), "dispatches/op")
}
