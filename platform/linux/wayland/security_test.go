//go:build linux

package wayland

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	godbus "github.com/godbus/dbus/v5"
	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/linux/wlproto"
	"github.com/megascan/gpui-go/platform/linux/internal/common"
)

type sec030Receiver struct{}

func (sec030Receiver) Receive(string, int) {}

func TestSecurity_SEC030_data_offer_mime_append_linear(t *testing.T) {
	allocs := testing.AllocsPerRun(5, func() {
		offer := NewDataOffer(sec030Receiver{})
		for range 20000 {
			offer.AddMimeType("text/plain")
		}
	})
	if allocs > 200 {
		t.Fatalf("20000 MIME appends made %.0f allocations, want amortized growth", allocs)
	}
}

func TestSecurity_FV3_nil_keymap_input_ignored(t *testing.T) {
	state := &WaylandClientState{}
	state.keyboardFocusedWindow = gpui.Some(WaylandWindowStatePtr{})
	p := WaylandClientStatePtr{cell: &clientCell{state: state}}
	listener := p.keyboardListener()
	listener.Modifiers(1, 1, 0, 0, 1)
	listener.Key(2, 0, 30, wlproto.WlKeyboardKeyStateReleased)
	if state.keymapState != nil || state.Modifiers != (gpui.Modifiers{}) {
		t.Fatalf("input before any keymap changed state: modifiers %+v", state.Modifiers)
	}
}

func TestOpenURI_ForwardsAllowedCustomSchemesImmediateAndActivationToken(t *testing.T) {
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

	state := &WaylandClientState{Common: c, globals: &Globals{}}
	conn := &WaylandConnection{cell: &clientCell{state: state}}

	conn.OpenURI("other://blocked-immediate")
	conn.OpenURI("zed://file/tmp/immediate")

	ptr := conn.ptr()
	ptr.activationTokenListener(nil, PendingActivationURI{URI: "other://blocked-token"}).Done("tok-1")
	ptr.activationTokenListener(nil, PendingActivationURI{URI: "zed://file/tmp/token"}).Done("tok-2")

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
		slices.Sort(out)
		return out
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(readCalls()) < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	got := readCalls()
	want := []string{"zed://file/tmp/immediate", "zed://file/tmp/token"}
	if !slices.Equal(got, want) {
		t.Fatalf("launches = %q, want %q", got, want)
	}
}
