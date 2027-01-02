//go:build linux

package x11

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	godbus "github.com/godbus/dbus/v5"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/platform/linux/internal/common"
)

func TestSecurity_SEC029_incr_start_hint_capped(t *testing.T) {
	hint := make([]byte, 4)
	binary.LittleEndian.PutUint32(hint, 1<<30)
	if got := incrPreallocLen(32, hint); got != maxIncrPrealloc {
		t.Fatalf("INCR size hint of 1 GiB preallocates %d bytes, want %d", got, maxIncrPrealloc)
	}
	binary.LittleEndian.PutUint32(hint, 16)
	if got := incrPreallocLen(32, hint); got != 16 {
		t.Fatalf("small INCR hint = %d, want 16", got)
	}
	if got := incrPreallocLen(8, hint); got != 0 {
		t.Fatalf("non-32-bit INCR hint = %d, want 0", got)
	}
	if got := incrPreallocLen(32, hint[:2]); got != 0 {
		t.Fatalf("short INCR hint = %d, want 0", got)
	}
}

func TestOpenURI_ForwardsAllowedCustomSchemes(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	calls := filepath.Join(root, "calls")
	for _, dir := range []string{bin, calls} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := fmt.Sprintf("#!/bin/sh\nf=$(mktemp %q/call.XXXXXXXX)\nprintf '%%s\\n' \"$@\" >\"$f\"\nmv \"$f\" \"$f.done\"\n", calls)
	for _, name := range []string{"xdg-open", "gio", "gnome-open", "kde-open", "kde-open5", "kde-open6", "dbus-launch"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	eventLoop, err := common.NewEventLoop()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eventLoop.Close)
	c, mainReceiver, powerReceiver := common.NewLinuxCommon(eventLoop.GetSignal())
	c.ConnectSessionBus = func() (*godbus.Conn, error) {
		return nil, errors.New("no session bus in tests")
	}
	t.Cleanup(func() {
		c.Close()
		mainReceiver.Close()
		powerReceiver.Close()
	})
	c.SetAllowedURLSchemes([]string{"zed"})

	client := X11Client{s: &X11ClientState{common: c}}
	client.OpenURI("other://blocked")
	client.OpenURI("zed://file/tmp/x11")

	readCalls := func() []string {
		matches, err := filepath.Glob(filepath.Join(calls, "call.*.done"))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range matches {
			data, err := os.ReadFile(m)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, strings.TrimSpace(string(data)))
		}
		return out
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(readCalls()) < 1 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	got := readCalls()
	if len(got) != 1 || got[0] != "zed://file/tmp/x11" {
		t.Fatalf("launches = %q, want [zed://file/tmp/x11]", got)
	}
}

func TestSecurity_IncrTransferSharesImmutableBytes(t *testing.T) {
	now := time.Unix(1000, 0)
	in := &clipboardInner{
		maxPropertyBytes: 256 * 1024,
		incrTransfers:    map[incrKey]*incrTransfer{},
		now:              func() time.Time { return now },
	}
	payload := bytes.Repeat([]byte("a"), 512*1024)
	for i := range maxIncrTransfersPerRequestor {
		prop := xproto.Atom(100 + i)
		if !in.sendSelectionData(1, prop, 42, payload) {
			t.Fatalf("request %d unexpectedly rejected", i)
		}
		tr := in.incrTransfers[incrKey{requestor: 1, property: prop}]
		if tr == nil {
			t.Fatalf("transfer %d missing", i)
		}
		if unsafe.SliceData(tr.data) != unsafe.SliceData(payload) {
			t.Fatalf("transfer %d cloned payload instead of sharing immutable slice", i)
		}
	}
}

func TestSecurity_IncrTransferCapsAndOverwrite(t *testing.T) {
	now := time.Unix(1000, 0)
	in := &clipboardInner{
		maxPropertyBytes: 256 * 1024,
		incrTransfers:    map[incrKey]*incrTransfer{},
		now:              func() time.Time { return now },
	}
	payload := bytes.Repeat([]byte("b"), 512*1024)

	for i := range maxIncrTransfersPerRequestor {
		if !in.sendSelectionData(1, xproto.Atom(100+i), 42, payload) {
			t.Fatalf("per-requestor request %d unexpectedly rejected", i)
		}
	}
	if in.sendSelectionData(1, xproto.Atom(100+maxIncrTransfersPerRequestor), 42, payload) {
		t.Fatalf("expected request exceeding per-requestor cap (%d) to be rejected", maxIncrTransfersPerRequestor)
	}
	if got := len(in.incrTransfers); got != maxIncrTransfersPerRequestor {
		t.Fatalf("active transfers = %d, want %d", got, maxIncrTransfersPerRequestor)
	}

	if !in.sendSelectionData(1, xproto.Atom(100), 42, payload) {
		t.Fatal("overwriting existing transfer key at per-requestor cap was rejected")
	}
	if got := len(in.incrTransfers); got != maxIncrTransfersPerRequestor {
		t.Fatalf("active transfers after overwrite = %d, want %d", got, maxIncrTransfersPerRequestor)
	}

	req := xproto.Window(2)
	propIdx := 0
	for len(in.incrTransfers) < maxIncrTransfers {
		if !in.sendSelectionData(req, xproto.Atom(200+propIdx), 42, payload) {
			t.Fatalf("request for requestor %d prop %d rejected below global cap (%d)", req, propIdx, len(in.incrTransfers))
		}
		propIdx++
		if propIdx == maxIncrTransfersPerRequestor {
			req++
			propIdx = 0
		}
	}
	if in.sendSelectionData(999, xproto.Atom(999), 42, payload) {
		t.Fatalf("expected request exceeding global cap (%d) to be rejected", maxIncrTransfers)
	}
	if !in.sendSelectionData(1, xproto.Atom(100), 42, payload) {
		t.Fatal("overwriting existing transfer key at global cap was rejected")
	}
	if got := len(in.incrTransfers); got != maxIncrTransfers {
		t.Fatalf("active transfers = %d, want %d", got, maxIncrTransfers)
	}
}

func TestSecurity_IncrTransferDistinctRetainedByteBudget(t *testing.T) {
	now := time.Unix(1000, 0)
	in := &clipboardInner{
		maxPropertyBytes:     256 * 1024,
		maxIncrRetainedBytes: 1024 * 1024,
		incrTransfers:        map[incrKey]*incrTransfer{},
		now:                  func() time.Time { return now },
	}
	bufA := bytes.Repeat([]byte("A"), 600*1024)
	bufB := bytes.Repeat([]byte("B"), 600*1024)
	bufC := bytes.Repeat([]byte("C"), 400*1024)

	for i := range 4 {
		if !in.sendSelectionData(1, xproto.Atom(100+i), 42, bufA) {
			t.Fatalf("shared bufA transfer %d unexpectedly rejected", i)
		}
	}
	if in.sendSelectionData(2, xproto.Atom(200), 42, bufB) {
		t.Fatal("expected distinct buffer exceeding retained byte budget to be rejected")
	}
	if !in.sendSelectionData(2, xproto.Atom(201), 42, bufC) {
		t.Fatal("expected distinct buffer within retained byte budget to be accepted")
	}
}

func TestSecurity_IncrTransferIdleExpirationAndMaskCleanup(t *testing.T) {
	now := time.Unix(1000, 0)
	in := &clipboardInner{
		maxPropertyBytes: 256 * 1024,
		incrTransfers:    map[incrKey]*incrTransfer{},
		now:              func() time.Time { return now },
	}
	payload := bytes.Repeat([]byte("x"), 512*1024)

	if !in.sendSelectionData(1, 10, 42, payload) || !in.sendSelectionData(1, 11, 42, payload) {
		t.Fatal("failed to start requestor 1 transfers")
	}
	if !in.sendSelectionData(2, 20, 42, payload) {
		t.Fatal("failed to start requestor 2 transfer")
	}

	now = now.Add(maxIncrTransferIdle / 2)
	in.handleIncrPropertyNotify(xproto.PropertyNotifyEvent{
		Window: 1,
		Atom:   10,
		State:  xproto.PropertyDelete,
	})

	now = now.Add(maxIncrTransferIdle / 2)
	cleared := in.pruneExpiredIncrTransfers(now)
	if !slices.Contains(cleared, xproto.Window(2)) {
		t.Fatalf("expected requestor 2 mask to be cleared, got %v", cleared)
	}
	if slices.Contains(cleared, xproto.Window(1)) {
		t.Fatalf("requestor 1 still has active transfer, mask should not be cleared: %v", cleared)
	}
	if len(in.incrTransfers) != 1 {
		t.Fatalf("active transfers = %d, want 1", len(in.incrTransfers))
	}
	if _, ok := in.incrTransfers[incrKey{requestor: 1, property: 10}]; !ok {
		t.Fatal("refreshed transfer (1, 10) was unexpectedly pruned")
	}

	now = now.Add(maxIncrTransferIdle)
	in.handleIncrPropertyNotify(xproto.PropertyNotifyEvent{
		Window: 1,
		Atom:   10,
		State:  xproto.PropertyDelete,
	})
	if len(in.incrTransfers) != 0 {
		t.Fatalf("expected all expired transfers to be pruned, got %d", len(in.incrTransfers))
	}
}

func TestSecurity_IncrTransferBoundedUnderXvfb(t *testing.T) {
	if os.Getenv("GPUI_TEST_DISPLAY") != "1" {
		t.Skip("set GPUI_TEST_DISPLAY=1 to run against a live X server")
	}
	display := os.Getenv("DISPLAY")
	cb, err := NewClipboard(display)
	if err != nil {
		t.Fatalf("NewClipboard: %v", err)
	}
	defer func() {
		cb.Close()
		WaitForClipboardHandovers()
	}()

	imgBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	origCopy := slices.Clone(imgBytes)
	if err := cb.SetImage(gpui.ImageFromBytes(gpui.ImageFormatPng, imgBytes), ClipboardKindPrimary, WaitConfigNone); err != nil {
		t.Fatalf("SetImage: %v", err)
	}
	imgBytes[0] = 0x00
	gotItem, err := cb.GetAny(ClipboardKindPrimary)
	if err != nil {
		t.Fatalf("GetAny primary: %v", err)
	}
	if len(gotItem.Entries) != 1 {
		t.Fatalf("GetAny primary entries = %d, want 1", len(gotItem.Entries))
	}
	gotImg, ok := gotItem.Entries[0].(gpui.ClipboardEntryImage)
	if !ok || !bytes.Equal(gotImg.Bytes, origCopy) {
		t.Fatalf("SetImage did not isolate clipboard bytes from caller mutation")
	}

	payload := strings.Repeat("A", 512*1024)
	if err := cb.SetText(payload, ClipboardKindClipboard, WaitConfigNone); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	if _, err := xproto.GetInputFocus(cb.inner.server.conn).Reply(); err != nil {
		t.Fatalf("sync clipboard conn: %v", err)
	}

	peerConn, err := xgb.NewConnDisplay(display)
	if err != nil {
		t.Fatalf("peer xgb.NewConnDisplay: %v", err)
	}
	defer peerConn.Close()

	setup := xproto.Setup(peerConn)
	root := setup.Roots[peerConn.DefaultScreen].Root
	peerWin, err := xproto.NewWindowId(peerConn)
	if err != nil {
		t.Fatalf("NewWindowId: %v", err)
	}
	xproto.CreateWindow(peerConn, 0, peerWin, root, 0, 0, 1, 1, 0, xproto.WindowClassCopyFromParent, 0,
		xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})

	intern := func(name string) xproto.Atom {
		t.Helper()
		reply, err := xproto.InternAtom(peerConn, false, uint16(len(name)), name).Reply()
		if err != nil {
			t.Fatalf("InternAtom(%q): %v", name, err)
		}
		return reply.Atom
	}
	clipboardAtom := intern("CLIPBOARD")
	utf8Atom := intern("UTF8_STRING")
	const numRequests = 80
	props := make([]xproto.Atom, numRequests)
	for i := range numRequests {
		props[i] = intern(fmt.Sprintf("GPUI_SEC_INCR_PROP_%d", i))
	}

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	for _, prop := range props {
		xproto.ConvertSelection(peerConn, peerWin, clipboardAtom, utf8Atom, prop, xproto.TimeCurrentTime)
	}
	if _, err := xproto.GetInputFocus(peerConn).Reply(); err != nil {
		t.Fatalf("sync peer conn: %v", err)
	}

	peerDone := make(chan struct{})
	defer close(peerDone)
	peerEvents := pumpEvents(peerConn, peerDone)

	accepted := 0
	rejected := 0
	deadline := time.After(5 * time.Second)
	for accepted+rejected < numRequests {
		select {
		case ev, ok := <-peerEvents:
			if !ok {
				t.Fatalf("peer event stream closed after %d/%d replies", accepted+rejected, numRequests)
			}
			sn, ok := ev.(xproto.SelectionNotifyEvent)
			if !ok {
				continue
			}
			if sn.Property == xproto.AtomNone {
				rejected++
			} else {
				accepted++
			}
		case <-deadline:
			t.Fatalf("timed out waiting for SelectionNotify replies: accepted=%d rejected=%d", accepted, rejected)
		}
	}

	if accepted != maxIncrTransfersPerRequestor {
		t.Fatalf("accepted INCR transfers = %d, want %d", accepted, maxIncrTransfersPerRequestor)
	}
	if rejected != numRequests-maxIncrTransfersPerRequestor {
		t.Fatalf("rejected INCR transfers = %d, want %d", rejected, numRequests-maxIncrTransfersPerRequestor)
	}

	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	var delta int64
	if after.HeapAlloc > before.HeapAlloc {
		delta = int64(after.HeapAlloc - before.HeapAlloc)
	}
	if delta > 8<<20 {
		t.Fatalf("HeapAlloc grew by %d bytes after %d stalled INCR requests, want <= %d", delta, numRequests, 8<<20)
	}

	got, err := readSelectionAsPeer(display, clipboardAtom, utf8Atom)
	if err != nil {
		t.Fatalf("legitimate INCR paste failed: %v", err)
	}
	if string(got) != payload {
		t.Fatalf("legitimate INCR paste len = %d, want %d", len(got), len(payload))
	}
}

func readSelectionAsPeer(display string, selection, target xproto.Atom) ([]byte, error) {
	reader, err := newXContext(display)
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	defer func() {
		close(done)
		reader.conn.Close()
	}()
	atoms, err := newClipboardAtoms(reader.conn)
	if err != nil {
		return nil, err
	}
	in := &clipboardInner{display: display, server: reader, atoms: atoms}
	events := pumpEvents(reader.conn, done)
	data, err := in.readSingle(reader, events, ClipboardKindClipboard, target)
	if err != nil {
		return nil, err
	}
	return data.bytes, nil
}
