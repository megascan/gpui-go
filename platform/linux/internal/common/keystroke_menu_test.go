//go:build linux

package common

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/linux/xkb"
)

func TestKeystroke_MenuKeyMatchesWindowsName(t *testing.T) {
	if err := xkb.Load(); err != nil {
		t.Skipf("libxkbcommon unavailable: %v", err)
	}
	ctx := xkb.NewContext(xkb.ContextNoEnvironmentNames)
	if ctx.GetRawPtr() == 0 {
		t.Fatal("libxkbcommon failed to create an XKB context")
	}
	defer ctx.Close()
	keymap := xkb.NewKeymapFromNames(ctx, "evdev", "pc105", "us", "", nil, xkb.KeymapCompileNoFlags)
	if keymap == nil {
		t.Skip("xkeyboard-config data unavailable")
	}
	defer keymap.Close()
	state := xkb.NewState(keymap)
	defer state.Close()

	cases := []struct {
		name string
		key  string
	}{
		{"COMP", "menu"},
		{"FK10", "f10"},
	}
	for _, tc := range cases {
		code, ok := keymap.KeyByName(tc.name)
		if !ok {
			t.Fatalf("%s missing", tc.name)
		}
		got := KeystrokeFromXkb(state, gpui.Modifiers{}, code)
		if got.Key != tc.key {
			t.Fatalf("%s: key = %q, want %q", tc.name, got.Key, tc.key)
		}
	}
	shifted := KeystrokeFromXkb(state, gpui.Modifiers{Shift: true}, func() xkb.Keycode {
		code, _ := keymap.KeyByName("FK10")
		return code
	}())
	if shifted.Key != "f10" || !shifted.Modifiers.Shift {
		t.Fatalf("shift-f10 = %+v", shifted)
	}
}
