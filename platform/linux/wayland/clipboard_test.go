//go:build linux

package wayland

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/platform/linux/internal/common"
)

func newTestClipboard(t *testing.T) (*common.EventLoop, *Clipboard) {
	t.Helper()
	loop, err := common.NewEventLoop()
	if err != nil {
		t.Fatalf("NewEventLoop failed: %v", err)
	}
	t.Cleanup(loop.Close)
	return loop, NewClipboard(nil, loop.Handle())
}

func makePipe(t *testing.T) [2]int {
	t.Helper()
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_CLOEXEC); err != nil {
		t.Fatalf("Pipe2 failed: %v", err)
	}
	return fds
}

func TestClipboardSendBytes_UnreadPipeDoesNotBlockDispatch(t *testing.T) {
	loop, cb := newTestClipboard(t)
	payload := strings.Repeat("A", 128*1024)
	cb.Set(gpui.NewClipboardItemString(payload))

	fds := makePipe(t)
	defer unix.Close(fds[0])

	cb.Send("text/plain;charset=utf-8", fds[1])

	start := time.Now()
	if err := loop.Dispatch(gpui.Some(200 * time.Millisecond)); err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed >= time.Second {
		t.Fatalf("Dispatch blocked for %v on unread pipe, want < 1s", elapsed)
	}
	if cb.activeSends != 1 {
		t.Fatalf("activeSends = %d, want 1", cb.activeSends)
	}
	if cb.inFlightBytes != len(payload) {
		t.Fatalf("inFlightBytes = %d, want %d", cb.inFlightBytes, len(payload))
	}
}

func TestClipboardSendBytes_StalledTransferTimesOutAndClosesFd(t *testing.T) {
	loop, cb := newTestClipboard(t)
	cb.sendTimeout = 50 * time.Millisecond
	payload := strings.Repeat("B", 128*1024)
	cb.Set(gpui.NewClipboardItemString(payload))

	fds := makePipe(t)
	defer unix.Close(fds[0])

	cb.Send("text/plain;charset=utf-8", fds[1])

	deadline := time.Now().Add(time.Second)
	for cb.activeSends > 0 && time.Now().Before(deadline) {
		if err := loop.Dispatch(gpui.Some(100 * time.Millisecond)); err != nil {
			t.Fatalf("Dispatch failed: %v", err)
		}
	}

	if cb.activeSends != 0 {
		t.Fatalf("activeSends = %d after timeout, want 0", cb.activeSends)
	}
	if cb.inFlightBytes != 0 {
		t.Fatalf("inFlightBytes = %d after timeout, want 0", cb.inFlightBytes)
	}

	if err := unix.SetNonblock(fds[0], true); err != nil {
		t.Fatalf("SetNonblock failed: %v", err)
	}
	var buf [8192]byte
	totalRead := 0
	for {
		n, err := unix.Read(fds[0], buf[:])
		if n > 0 {
			totalRead += n
		}
		if err == nil && n == 0 {
			break
		}
		if err != nil {
			t.Fatalf("expected EOF on read end after timeout, got err=%v after %d bytes", err, totalRead)
		}
	}
	if totalRead >= len(payload) {
		t.Fatalf("read %d bytes from stalled pipe, expected partial transfer < %d", totalRead, len(payload))
	}
}

func TestClipboardSendBytes_ConcurrencyCapClosesExcessFds(t *testing.T) {
	loop, cb := newTestClipboard(t)
	cb.maxConcurrentSends = 3
	cb.sendTimeout = 2 * time.Second
	payload := bytes.Repeat([]byte("C"), 128*1024)

	var readFds []int
	defer func() {
		for _, rfd := range readFds {
			unix.Close(rfd)
		}
	}()

	for range 3 {
		fds := makePipe(t)
		readFds = append(readFds, fds[0])
		cb.SendBytes(fds[1], payload)
	}
	if cb.activeSends != 3 {
		t.Fatalf("activeSends = %d, want 3", cb.activeSends)
	}

	excess := makePipe(t)
	defer unix.Close(excess[0])
	cb.SendBytes(excess[1], payload)

	if cb.activeSends != 3 {
		t.Fatalf("activeSends = %d after excess send, want 3", cb.activeSends)
	}
	if err := unix.SetNonblock(excess[0], true); err != nil {
		t.Fatalf("SetNonblock failed: %v", err)
	}
	var buf [16]byte
	n, err := unix.Read(excess[0], buf[:])
	if err != nil || n != 0 {
		t.Fatalf("expected immediate EOF on rejected pipe, got n=%d err=%v", n, err)
	}

	if err := loop.Dispatch(gpui.Some(20 * time.Millisecond)); err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}
}

func TestClipboardSendBytes_InFlightBytesCapClosesExcessFd(t *testing.T) {
	_, cb := newTestClipboard(t)
	cb.maxInFlightBytes = 1024
	cb.sendTimeout = 2 * time.Second

	fds1 := makePipe(t)
	defer unix.Close(fds1[0])
	cb.SendBytes(fds1[1], bytes.Repeat([]byte("D"), 600))
	if cb.activeSends != 1 || cb.inFlightBytes != 600 {
		t.Fatalf("unexpected counters after first send: active=%d bytes=%d", cb.activeSends, cb.inFlightBytes)
	}

	fds2 := makePipe(t)
	defer unix.Close(fds2[0])
	cb.SendBytes(fds2[1], bytes.Repeat([]byte("E"), 600))
	if cb.activeSends != 1 || cb.inFlightBytes != 600 {
		t.Fatalf("unexpected counters after rejected send: active=%d bytes=%d", cb.activeSends, cb.inFlightBytes)
	}
	if err := unix.SetNonblock(fds2[0], true); err != nil {
		t.Fatalf("SetNonblock failed: %v", err)
	}
	var buf [16]byte
	n, err := unix.Read(fds2[0], buf[:])
	if err != nil || n != 0 {
		t.Fatalf("expected immediate EOF on byte-capped pipe, got n=%d err=%v", n, err)
	}
}

func TestClipboardSendBytes_NormalFullDeliveryToDrainingReader(t *testing.T) {
	loop, cb := newTestClipboard(t)
	payload := strings.Repeat("Hello Wayland Clipboard!\n", 10000)
	cb.Set(gpui.NewClipboardItemString(payload))

	fds := makePipe(t)
	readFile := os.NewFile(uintptr(fds[0]), "clipboard-pipe-read")
	defer readFile.Close()

	type readResult struct {
		data []byte
		err  error
	}
	doneCh := make(chan readResult, 1)
	go func() {
		data, err := io.ReadAll(readFile)
		doneCh <- readResult{data: data, err: err}
	}()

	cb.Send("text/plain;charset=utf-8", fds[1])

	deadline := time.Now().Add(2 * time.Second)
	for cb.activeSends > 0 && time.Now().Before(deadline) {
		if err := loop.Dispatch(gpui.Some(50 * time.Millisecond)); err != nil {
			t.Fatalf("Dispatch failed: %v", err)
		}
	}

	if cb.activeSends != 0 {
		t.Fatalf("activeSends = %d after full delivery, want 0", cb.activeSends)
	}
	if cb.inFlightBytes != 0 {
		t.Fatalf("inFlightBytes = %d after full delivery, want 0", cb.inFlightBytes)
	}

	select {
	case res := <-doneCh:
		if res.err != nil {
			t.Fatalf("reader error: %v", res.err)
		}
		if string(res.data) != payload {
			t.Fatalf("received %d bytes, want %d bytes", len(res.data), len(payload))
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for reader goroutine")
	}
}

func TestClipboardSendBytes_ZeroLengthClosesCleanly(t *testing.T) {
	_, cb := newTestClipboard(t)

	for _, data := range [][]byte{nil, {}} {
		fds := makePipe(t)
		cb.SendBytes(fds[1], data)

		if err := unix.SetNonblock(fds[0], true); err != nil {
			unix.Close(fds[0])
			t.Fatalf("SetNonblock failed: %v", err)
		}
		var buf [16]byte
		n, err := unix.Read(fds[0], buf[:])
		unix.Close(fds[0])
		if err != nil || n != 0 {
			t.Fatalf("expected immediate EOF for zero-length payload, got n=%d err=%v", n, err)
		}
		if cb.activeSends != 0 || cb.inFlightBytes != 0 {
			t.Fatalf("counters modified for zero-length payload: active=%d bytes=%d", cb.activeSends, cb.inFlightBytes)
		}
	}
}

func TestClipboardSendBytes_ClosedLoopAndPeerCloseDoNotPanic(t *testing.T) {
	t.Run("closed loop", func(t *testing.T) {
		loop, cb := newTestClipboard(t)
		loop.Close()

		fds := makePipe(t)
		defer unix.Close(fds[0])

		cb.SendBytes(fds[1], []byte("hello"))
		if cb.activeSends != 0 || cb.inFlightBytes != 0 {
			t.Fatalf("counters modified on closed loop: active=%d bytes=%d", cb.activeSends, cb.inFlightBytes)
		}
		if err := unix.SetNonblock(fds[0], true); err != nil {
			t.Fatalf("SetNonblock failed: %v", err)
		}
		var buf [16]byte
		n, err := unix.Read(fds[0], buf[:])
		if err != nil || n != 0 {
			t.Fatalf("expected immediate EOF on closed loop, got n=%d err=%v", n, err)
		}
	})

	t.Run("peer closes read end", func(t *testing.T) {
		loop, cb := newTestClipboard(t)
		fds := makePipe(t)
		unix.Close(fds[0])

		cb.SendBytes(fds[1], bytes.Repeat([]byte("Z"), 128*1024))
		if err := loop.Dispatch(gpui.Some(100 * time.Millisecond)); err != nil {
			t.Fatalf("Dispatch failed: %v", err)
		}
		if cb.activeSends != 0 || cb.inFlightBytes != 0 {
			t.Fatalf("counters not cleaned up after peer close: active=%d bytes=%d", cb.activeSends, cb.inFlightBytes)
		}
	})
}
