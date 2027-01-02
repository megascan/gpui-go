//go:build windows

package windows

import (
	"sync/atomic"
	"testing"
	"time"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/com"
	"github.com/megascan/gpui-go/internal/win/win32"
	"github.com/megascan/gpui-go/scheduler"
	xwin "golang.org/x/sys/windows"
)

func onDialogThread(t *testing.T, f func()) {
	t.Helper()
	finished, err := xwin.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatalf("creating dialog thread event: %v", err)
	}
	defer xwin.CloseHandle(finished)
	done := make(chan any, 1)
	err = spawnDialogThread(func() {
		defer xwin.SetEvent(finished)
		defer func() { done <- recover() }()
		f()
	})
	if err != nil {
		t.Fatalf("spawning dialog thread: %v", err)
	}
	if _, err := xwin.WaitForSingleObject(finished, xwin.INFINITE); err != nil {
		t.Fatalf("waiting for dialog thread: %v", err)
	}
	if p := <-done; p != nil {
		panic(p)
	}
}

func nowOrNever[T any](f scheduler.Future[T]) bool {
	_, ok := f.Poll(scheduler.NewContext(scheduler.WakerFn(func() {})))
	return ok
}

func TestDialog_TaskDialogCancellationRequiresCancelButtonOrInternalRequest(t *testing.T) {
	var failures []string
	onDialogThread(t, func() {
		c := newCancellation(nil)
		setThreadCancellation(c)
		defer takeThreadCancellation()
		for _, internallyCancelled := range []bool{false, true} {
			c.requested.Store(internallyCancelled)
			for _, hasCancelButton := range []bool{false, true} {
				for _, button := range []int32{win32.IDCANCEL, win32.IDOK, -1} {
					hasCancel := 0
					if hasCancelButton {
						hasCancel = 1
					}
					result := taskDialogCallback(0, win32.TDN_BUTTON_CLICKED, win32.WPARAM(uintptr(int(button))), 0, hasCancel)
					shouldVeto := button == win32.IDCANCEL && !hasCancelButton && !internallyCancelled
					want := com.S_OK
					if shouldVeto {
						want = com.S_FALSE
					}
					if result != want {
						failures = append(failures, "unexpected result")
					}
				}
			}
		}
	})
	if len(failures) != 0 {
		t.Fatalf("%d task dialog callback results were wrong", len(failures))
	}
}

func TestDialog_ClosingOwnerCancelsEveryOutstandingDialog(t *testing.T) {
	owner := NewDialogOwner(0)
	first := newCancellation(owner)
	second := newCancellation(owner)
	if first.isRequested() || second.isRequested() {
		t.Fatal("cancellation requested before the owner closed")
	}

	owner.close()
	owner.close()

	if !first.isRequested() || !second.isRequested() {
		t.Fatal("closing the owner did not cancel its dialogs")
	}
	if !newCancellation(owner).isRequested() {
		t.Fatal("a new request on a closed owner is not cancelled")
	}
}

func TestDialog_ClosedOwnerWaitsForActiveDialogButQueuedRequestsStayCancelled(t *testing.T) {
	owner := NewDialogOwner(0)
	active, ok := owner.serialization.tryLock()
	if !ok {
		t.Fatal("first dialog")
	}
	queued := newCancellation(owner)

	owner.close()
	if nowOrNever(owner.whenIdle()) {
		t.Fatal("owner idle while a dialog is active")
	}
	active.Close()
	if !nowOrNever(owner.whenIdle()) {
		t.Fatal("owner not idle after the active dialog ended")
	}

	guard, ok := owner.serialization.tryLock()
	if !ok {
		t.Fatal("queued request")
	}
	defer guard.Close()
	if !queued.isRequested() {
		t.Fatal("queued request is not cancelled")
	}
}

func TestDialog_CancellingOneRequestDoesNotCancelItsOwnerOrOtherRequests(t *testing.T) {
	owner := NewDialogOwner(0)
	first := newCancellation(owner)
	second := newCancellation(owner)
	first.requested.Store(true)
	if !first.isRequested() {
		t.Fatal("first request not cancelled")
	}
	if second.isRequested() {
		t.Fatal("second request cancelled")
	}
	if owner.closed.Load() {
		t.Fatal("owner closed")
	}
}

func TestDialog_DialogsSerializePerOwner(t *testing.T) {
	owner := NewDialogOwner(0)
	otherOwner := NewDialogOwner(0)
	guard, ok := owner.serialization.tryLock()
	if !ok {
		t.Fatal("first dialog")
	}

	if _, ok := owner.serialization.tryLock(); ok {
		t.Fatal("second dialog of the same owner started")
	}
	other, ok := otherOwner.serialization.tryLock()
	if !ok {
		t.Fatal("other owner's dialog blocked")
	}
	other.Close()
	guard.Close()
	again, ok := owner.serialization.tryLock()
	if !ok {
		t.Fatal("owner still locked after its dialog ended")
	}
	again.Close()
}

func TestDialog_OwnerlessRequestCanBeCancelledWithoutAWindow(t *testing.T) {
	c := newCancellation(nil)
	if c.isRequested() {
		t.Fatal("ownerless request cancelled")
	}
	c.requested.Store(true)
	if !c.isRequested() {
		t.Fatal("ownerless request not cancelled")
	}
}

func TestDialog_DropReceiverBeforeLockExitsWithoutOpeningDialog(t *testing.T) {
	owner := NewDialogOwner(0)
	guard, ok := owner.serialization.tryLock()
	if !ok {
		t.Fatal("failed to acquire initial dialog lock")
	}

	dispatcher := gpui.NewTestDispatcher(0)
	executor := gpui.NewForegroundExecutor(dispatcher)
	var opened atomic.Bool
	rx := showDialog(owner, executor, func(HWND) (int, error) {
		opened.Store(true)
		return 1, nil
	})
	dispatcher.RunUntilParked()

	rx.Close()
	dispatcher.RunUntilParked()
	guard.Close()
	dispatcher.RunUntilParked()

	if opened.Load() {
		t.Fatal("dialog opened after receiver was dropped before acquiring owner lock")
	}
	if !nowOrNever(owner.whenIdle()) {
		t.Fatal("owner not idle after dropped queued dialog")
	}
	if owner.closed.Load() {
		t.Fatal("dropping one queued dialog closed its owner")
	}
}

func waitForOwnerIdle(t *testing.T, dispatcher *gpui.TestDispatcher, owner *DialogOwner, msg string) {
	t.Helper()
	idle := owner.whenIdle()
	deadline := time.Now().Add(5 * time.Second)
	for {
		dispatcher.RunUntilParked()
		if nowOrNever(idle) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDialog_DropReceiverCancelsActiveDialog(t *testing.T) {
	owner := NewDialogOwner(0)
	dispatcher := gpui.NewTestDispatcher(0)
	dispatcher.AllowParking()
	executor := gpui.NewForegroundExecutor(dispatcher)

	entered := make(chan struct{})
	canceled := make(chan struct{})
	exited := make(chan struct{})
	rx := showDialog(owner, executor, func(HWND) (int, error) {
		close(entered)
		defer close(exited)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if cancellationRequested() {
				close(canceled)
				return 0, nil
			}
			time.Sleep(time.Millisecond)
		}
		return 1, nil
	})
	dispatcher.RunUntilParked()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("dialog thread did not start")
	}

	rx.Close()
	dispatcher.RunUntilParked()

	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("dropping showDialog receiver did not trigger cancellationRequested()")
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("dialog thread did not exit after cancellation")
	}
	waitForOwnerIdle(t, dispatcher, owner, "owner not idle after canceled dialog exited")
}

func TestDialog_PromptDropReceiverCancelsDialog(t *testing.T) {
	owner := NewDialogOwner(0)
	dispatcher := gpui.NewTestDispatcher(0)
	dispatcher.AllowParking()
	executor := gpui.NewForegroundExecutor(dispatcher)

	entered := make(chan struct{})
	canceled := make(chan struct{})
	exited := make(chan struct{})
	rx := promptDialog(owner, executor, func(HWND) (gpui.Option[int], error) {
		close(entered)
		defer close(exited)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if cancellationRequested() {
				close(canceled)
				return gpui.None[int](), nil
			}
			time.Sleep(time.Millisecond)
		}
		return gpui.Some(0), nil
	})
	dispatcher.RunUntilParked()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("prompt dialog thread did not start")
	}

	rx.Close()
	dispatcher.RunUntilParked()

	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("dropping prompt receiver did not trigger cancellationRequested()")
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("prompt dialog thread did not exit after cancellation")
	}
	waitForOwnerIdle(t, dispatcher, owner, "owner not idle after canceled prompt exited")
}
