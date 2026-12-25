//go:build windows

package windows

import (
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/win32"
)

func TestPressedButtonsFromWin32Flags(t *testing.T) {
	flags := uint32(win32.MK_LBUTTON | win32.MK_RBUTTON)
	got := pressedButtonsFromWin32Flags(flags)
	if !got.ContainsAll(gpui.MouseButtonsLeft | gpui.MouseButtonsRight) {
		t.Fatalf("pressedButtonsFromWin32Flags(%#x) = %08b, want Left|Right", flags, got)
	}
	if got.Primary() != gpui.Some(gpui.MouseButtonLeft) {
		t.Fatalf("Primary = %v, want Left", got.Primary())
	}
}

func TestWindowsMediaKeyFromVkey(t *testing.T) {
	cases := []struct {
		vkey VIRTUAL_KEY
		want string
	}{
		{win32.VK_MEDIA_PLAY_PAUSE, "media_play_pause"},
		{win32.VK_MEDIA_STOP, "media_stop"},
		{win32.VK_MEDIA_NEXT_TRACK, "media_next"},
		{win32.VK_MEDIA_PREV_TRACK, "media_prev"},
	}
	for _, tc := range cases {
		got, ok := parseImmutable(tc.vkey)
		if !ok || got != tc.want {
			t.Fatalf("parseImmutable(%d) = (%q, %v), want (%q, true)", tc.vkey, got, ok, tc.want)
		}
	}
}
