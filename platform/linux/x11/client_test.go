//go:build linux

package x11

import (
	"errors"
	"os"
	"testing"
	"time"

	godbus "github.com/godbus/dbus/v5"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/xproto"
	"golang.org/x/sys/unix"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/linux/xkb"
	"github.com/megascan/gpui-go/platform/linux/internal/common"
	"github.com/megascan/gpui-go/platform/linux/internal/dbus"
	"github.com/megascan/gpui-go/platform/linux/x11/internal/xext"
)

func testKeymap(t *testing.T, layouts string) *xkb.Keymap {
	return testKeymapWithVariant(t, layouts, "")
}

func testKeymapWithVariant(t *testing.T, layouts, variant string) *xkb.Keymap {
	t.Helper()
	ctx := xkb.NewContext(xkb.ContextNoFlags)
	if ctx == nil {
		t.Fatal("context")
	}
	t.Cleanup(ctx.Close)
	keymap := xkb.NewKeymapFromNames(ctx, "", "pc105", layouts, variant, nil, xkb.KeymapCompileNoFlags)
	if keymap == nil {
		t.Fatal("test keymap should compile")
	}
	t.Cleanup(keymap.Close)
	return keymap
}

func newState(t *testing.T, keymap *xkb.Keymap) *xkb.State {
	t.Helper()
	s := xkb.NewState(keymap)
	t.Cleanup(s.Close)
	return s
}

func keyEventState(t *testing.T, s *xkb.State, mask uint16) *xkb.State {
	t.Helper()
	k := xkbStateForKeyEvent(s, mask)
	t.Cleanup(k.Close)
	return k
}

func keyByName(t *testing.T, keymap *xkb.Keymap, name string) xkb.Keycode {
	t.Helper()
	k, ok := keymap.KeyByName(name)
	if !ok {
		t.Fatalf("test key %s should exist in the keymap", name)
	}
	return k
}

func stateWithNonLockedLayout(t *testing.T, keymap *xkb.Keymap) *xkb.State {
	depressed := newState(t, keymap)
	depressed.UpdateMask(0, 0, 0, 1, 0, 0)
	if depressed.SerializeLayout(xkb.StateLayoutEffective) == 1 {
		return depressed
	}
	latched := newState(t, keymap)
	latched.UpdateMask(0, 0, 0, 0, 1, 0)
	if latched.SerializeLayout(xkb.StateLayoutEffective) == 1 {
		return latched
	}
	panic("test keymap should support a non-locked secondary layout")
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClient_KeyEventStateUsesEventModifiersWithoutMutatingServerState(t *testing.T) {
	keymap := testKeymap(t, "us")
	server := newState(t, keymap)
	keycode := keyByName(t, keymap, "AE09")
	k := keyEventState(t, server, xproto.KeyButMaskShift)
	keystroke := common.KeystrokeFromXkb(k, modifiersFromState(xproto.KeyButMaskShift), keycode)
	eq(t, keystroke.Key, "(")
	eq(t, keystroke.KeyChar, gpui.Some("("))
	eq(t, server.KeyGetUtf8(keycode), "9")
}

func TestClient_KeyEventStateIgnoresPointerButtonBits(t *testing.T) {
	keymap := testKeymap(t, "us")
	server := newState(t, keymap)
	keycode := keyByName(t, keymap, "AE09")
	shifted := keyEventState(t, server, xproto.KeyButMaskShift)
	withButton := keyEventState(t, server, xproto.KeyButMaskShift|xproto.KeyButMaskButton1)
	eq(t, withButton.SerializeMods(xkb.StateModsEffective), shifted.SerializeMods(xkb.StateModsEffective))
	eq(t, withButton.KeyGetUtf8(keycode), shifted.KeyGetUtf8(keycode))
}

func TestClient_KeyEventStatePreservesNonLockedLayoutComponents(t *testing.T) {
	keymap := testKeymap(t, "us,ru")
	server := stateWithNonLockedLayout(t, keymap)
	keycode := keyByName(t, keymap, "AD01")
	expected := server.KeyGetUtf8(keycode)
	k := keyEventState(t, server, 0)
	eq(t, k.SerializeLayout(xkb.StateLayoutEffective), server.SerializeLayout(xkb.StateLayoutEffective))
	eq(t, k.KeyGetUtf8(keycode), expected)
}

func TestClient_CapslockToggleProducesUppercase(t *testing.T) {
	keymap := testKeymap(t, "us")
	server := newState(t, keymap)
	keycode := keyByName(t, keymap, "AC01")
	lockMod := xkb.ModMask(xproto.KeyButMaskLock)
	server.UpdateMask(0, 0, lockMod, 0, 0, 0)
	k := keyEventState(t, server, xproto.KeyButMaskLock)
	eq(t, k.SerializeMods(xkb.StateModsLocked)&lockMod, lockMod)
	eq(t, k.KeyGetUtf8(keycode), "A")
}

func TestClient_Neo2Level3ViaCapslockProducesEllipsis(t *testing.T) {
	keymap := testKeymapWithVariant(t, "de", "neo")
	server := newState(t, keymap)
	keycode := keyByName(t, keymap, "AD01")
	k := keyEventState(t, server, xproto.KeyButMaskMod5)
	eq(t, k.KeyGetUtf8(keycode), "…")
}

func TestClient_Neo2LatchedMod5Preserved(t *testing.T) {
	keymap := testKeymapWithVariant(t, "de", "neo")
	server := newState(t, keymap)
	keycode := keyByName(t, keymap, "AD01")
	mod5 := xkb.ModMask(xproto.KeyButMaskMod5)
	server.UpdateMask(0, mod5, 0, 0, 0, 0)
	k := keyEventState(t, server, xproto.KeyButMaskMod5)
	eq(t, k.SerializeMods(xkb.StateModsLatched)&mod5, mod5)
	eq(t, k.KeyGetUtf8(keycode), "…")
}

func TestClient_GermanLayoutCorrectKeyResolution(t *testing.T) {
	keymap := testKeymap(t, "de")
	server := newState(t, keymap)
	keycode := keyByName(t, keymap, "AE07")
	k := keyEventState(t, server, 0)
	eq(t, k.KeyGetUtf8(keycode), "7")
}

func TestClient_SpaceWorksWithCyrillicLayoutActive(t *testing.T) {
	keymap := testKeymap(t, "us,ru")
	server := newState(t, keymap)
	space := keyByName(t, keymap, "SPCE")
	server.UpdateMask(0, 0, 0, 0, 0, 1)
	k := keyEventState(t, server, 0)
	eq(t, k.SerializeLayout(xkb.StateLayoutEffective), 1)
	eq(t, k.KeyGetUtf8(space), " ")
}

func TestClient_MacroShiftBracketProducesBrace(t *testing.T) {
	keymap := testKeymap(t, "us")
	server := newState(t, keymap)
	bracket := keyByName(t, keymap, "AD12")
	eq(t, server.SerializeMods(xkb.StateModsEffective), 0)
	k := keyEventState(t, server, xproto.KeyButMaskShift)
	eq(t, k.KeyGetUtf8(bracket), "}")
}

func TestClient_SequentialKeyEventsDoNotCorruptState(t *testing.T) {
	keymap := testKeymap(t, "us")
	server := newState(t, keymap)
	keys := [][2]string{{"AC01", "a"}, {"SPCE", " "}, {"AC02", "s"}, {"SPCE", " "}, {"AC03", "d"}}
	for _, kv := range keys {
		keycode := keyByName(t, keymap, kv[0])
		k := keyEventState(t, server, 0)
		if got := k.KeyGetUtf8(keycode); got != kv[1] {
			t.Fatalf("key %s should produce %q, got %q", kv[0], kv[1], got)
		}
	}
	eq(t, server.SerializeMods(xkb.StateModsEffective), 0)
	eq(t, server.SerializeLayout(xkb.StateLayoutEffective), 0)
}

func TestClient_SpaceWorksWithCzechLayoutActive(t *testing.T) {
	keymap := testKeymap(t, "us,cz")
	server := newState(t, keymap)
	space := keyByName(t, keymap, "SPCE")
	server.UpdateMask(0, 0, 0, 0, 0, 1)
	k := keyEventState(t, server, 0)
	eq(t, k.KeyGetUtf8(space), " ")
}

func TestClient_ModeRefreshRate(t *testing.T) {
	eq(t, ModeRefreshRate(&randr.ModeInfo{}), 16*time.Millisecond)
	eq(t, ModeRefreshRate(&randr.ModeInfo{DotClock: 148_500_000, Htotal: 2200, Vtotal: 1125}), 16_666*time.Microsecond)
}

func TestClient_AttachDisplay(t *testing.T) {
	if os.Getenv("GPUI_TEST_DISPLAY") != "1" {
		t.Skip("set GPUI_TEST_DISPLAY=1 to run against a live X server")
	}
	conn, err := xext.Dial(os.Getenv("DISPLAY"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.X.Close()
	if _, err := NewXcbAtoms(conn.X); err != nil {
		t.Fatal(err)
	}
}

func TestClient_RefreshRateFollowsTheWindowsCrtc(t *testing.T) {
	rect := func(x, y, w, h int32) gpui.Bounds[int32] {
		return gpui.Bounds[int32]{Origin: gpui.Point[int32]{X: x, Y: y}, Size: gpui.Size[int32]{Width: w, Height: h}}
	}
	rates := []crtcRefreshRate{
		{bounds: rect(0, 0, 2560, 1440), refreshRate: 4 * time.Millisecond},
		{bounds: rect(2560, 0, 1920, 1080), refreshRate: 5 * time.Millisecond},
	}
	eq(t, refreshRateForBounds(rates, rect(100, 100, 500, 500)), 4*time.Millisecond)
	eq(t, refreshRateForBounds(rates, rect(2700, 100, 500, 500)), 5*time.Millisecond)
	eq(t, refreshRateForBounds(rates, rect(2400, 100, 500, 500)), 5*time.Millisecond)
	eq(t, refreshRateForBounds(rates, rect(9000, 9000, 500, 500)), 4*time.Millisecond)
}

func TestClient_ParkedRefreshLoopResumesOnItsCadence(t *testing.T) {
	rate := 10 * time.Millisecond
	base := time.Unix(100, 0)
	for _, c := range []struct {
		name string
		next time.Time
		now  time.Time
		want time.Time
	}{
		{"never ticked", time.Time{}, base, base},
		{"next tick ahead", base.Add(4 * time.Millisecond), base, base.Add(4 * time.Millisecond)},
		{"exactly due", base, base, base},
		{"parked for a while", base, base.Add(35 * time.Millisecond), base.Add(40 * time.Millisecond)},
		{"stale far ahead", base.Add(time.Second), base, base},
	} {
		if got := nextRefreshInstant(c.next, rate, c.now); !got.Equal(c.want) {
			t.Fatalf("%s: %v, want %v", c.name, got.Sub(base), c.want.Sub(base))
		}
	}
}

func TestClient_HiddenWmStateHidesTheWindow(t *testing.T) {
	ref := &windowRef{window: X11WindowStatePtr{state: &X11WindowState{}}, isMapped: true, lastVisibility: xproto.VisibilityUnobscured}
	if ref.visibility() != gpui.WindowVisibilityVisible {
		t.Fatal("mapped unobscured window hidden")
	}
	ref.window.state.hidden = true
	if ref.visibility() != gpui.WindowVisibilityHidden {
		t.Fatal("_NET_WM_STATE_HIDDEN window visible")
	}
	ref.window.state.hidden = false
	ref.lastVisibility = xproto.VisibilityFullyObscured
	if ref.visibility() != gpui.WindowVisibilityHidden {
		t.Fatal("fully obscured window visible")
	}
}

func TestClient_CloseClosesXDPSenderAndIsIdempotent(t *testing.T) {
	sender, channel, err := common.NewChannel[dbus.Event]()
	if err != nil {
		t.Fatal(err)
	}
	defer channel.Close()

	cell := &clientCell{}
	state := &X11ClientState{
		this:      X11ClientStatePtr{cell: cell},
		xdpSender: sender,
	}
	cell.state = state
	conn := &X11Connection{X11Client: X11Client{s: state}}

	if err := sender.Send(dbus.EventCursorSize{Size: 24}); err != nil {
		t.Fatalf("Send before Close failed: %v", err)
	}
	conn.Close()
	if state.xdpSender != nil {
		t.Fatal("xdpSender not cleared after Close")
	}
	if err := sender.Send(dbus.EventCursorSize{Size: 24}); !errors.Is(err, common.ErrChannelClosed) {
		t.Fatalf("Send after Close = %v, want ErrChannelClosed", err)
	}
	conn.Close()
}

func TestClient_RegisterSourcesClosesPingSourceOnInsertError(t *testing.T) {
	loop, err := common.NewEventLoop()
	if err != nil {
		t.Fatal(err)
	}
	loop.Close()

	_, pingSource, err := common.MakePing()
	if err != nil {
		t.Fatal(err)
	}
	fd := pingSource.Fd()

	cell := &clientCell{}
	state := &X11ClientState{this: X11ClientStatePtr{cell: cell}}
	cell.state = state
	client := X11Client{s: state}

	if err := client.registerSources(loop.Handle(), pingSource); err == nil {
		t.Fatal("expected registerSources to fail on closed loop")
	}
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); !errors.Is(err, unix.EBADF) {
		t.Fatalf("pingSource fd %d still open after failed InsertSource: %v", fd, err)
	}
}

func TestClient_RegisterSourcesClosesXDPChannelOnInsertError(t *testing.T) {
	loop, err := common.NewEventLoop()
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Close()

	linuxCommon, _, _ := common.NewLinuxCommon(loop.GetSignal())
	defer linuxCommon.Close()
	linuxCommon.ConnectSessionBus = func() (*godbus.Conn, error) {
		loop.Close()
		return nil, nil
	}

	_, pingSource, err := common.MakePing()
	if err != nil {
		t.Fatal(err)
	}

	beforeFDs := openFDCount(t)

	cell := &clientCell{}
	state := &X11ClientState{
		this:       X11ClientStatePtr{cell: cell},
		loopHandle: loop.Handle(),
		common:     linuxCommon,
	}
	cell.state = state
	conn := &X11Connection{X11Client: X11Client{s: state}}

	if err := conn.registerSources(loop.Handle(), pingSource); err == nil {
		t.Fatal("expected registerSources to fail when XDP InsertSource fails")
	}
	conn.Close()

	afterFDs := openFDCount(t)
	if afterFDs > beforeFDs {
		t.Fatalf("leaked fds on XDP InsertSource failure: before=%d after=%d", beforeFDs, afterFDs)
	}
}

func TestClient_AttachFailureReleasesResources(t *testing.T) {
	if os.Getenv("GPUI_TEST_DISPLAY") != "1" {
		t.Skip("set GPUI_TEST_DISPLAY=1 to run against a live X server")
	}
	loop, err := common.NewEventLoop()
	if err != nil {
		t.Fatal(err)
	}
	linuxCommon, _, _ := common.NewLinuxCommon(loop.GetSignal())
	defer linuxCommon.Close()
	loop.Close()

	env := gpui.GraphicalEnvironment{X11Display: gpui.Some(os.Getenv("DISPLAY"))}
	if _, err := X11ConnectionAttach(loop.Handle(), linuxCommon, env); err == nil {
		t.Fatal("expected X11ConnectionAttach to fail on closed loop")
	}
	WaitForClipboardHandovers()

	beforeFDs := openFDCount(t)
	if _, err := X11ConnectionAttach(loop.Handle(), linuxCommon, env); err == nil {
		t.Fatal("expected X11ConnectionAttach to fail on closed loop")
	}
	WaitForClipboardHandovers()
	afterFDs := openFDCount(t)
	if afterFDs > beforeFDs {
		t.Fatalf("leaked fds on X11ConnectionAttach failure: before=%d after=%d", beforeFDs, afterFDs)
	}
}

func openFDCount(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}
