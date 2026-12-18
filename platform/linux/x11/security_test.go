//go:build linux

package x11

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	godbus "github.com/godbus/dbus/v5"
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
