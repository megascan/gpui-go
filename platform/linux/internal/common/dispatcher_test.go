//go:build linux

package common

import (
	"slices"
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

func TestDispatcher_ProcessEventsDoesNotRepingDrainedQueue(t *testing.T) {
	tx, rx := NewPriorityQueueCalloopReceiver[int]()
	defer tx.Close()
	defer rx.Close()

	if err := tx.Send(scheduler.PriorityMedium, 1); err != nil {
		t.Fatal(err)
	}
	if err := tx.Send(scheduler.PriorityHigh, 2); err != nil {
		t.Fatal(err)
	}

	var got []int
	action, err := rx.ProcessEvents(Readiness{Readable: true}, func(evt ChannelEvent[int]) {
		if evt.Closed {
			t.Fatal("unexpected Closed event")
		}
		got = append(got, evt.Msg)
	})
	if err != nil {
		t.Fatal(err)
	}
	if action != PostActionContinue {
		t.Fatalf("action = %v, want PostActionContinue", action)
	}
	if !slices.Equal(got, []int{2, 1}) {
		t.Fatalf("got = %v, want [2 1]", got)
	}

	fds := []unix.PollFd{{Fd: int32(rx.Fd()), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 || fds[0].Revents != 0 {
		t.Fatalf("eventfd remained readable after draining batch: n=%d revents=%#x", n, fds[0].Revents)
	}
}
