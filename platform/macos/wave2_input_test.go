//go:build darwin && !ios

package macos

import (
	"testing"

	gpui "github.com/megascan/gpui-go"
)

func TestMacPressedButtonsFromMask(t *testing.T) {
	mask := uint((1 << 0) | (1 << 1))
	got := pressedButtonsFromMask(mask)
	if !got.ContainsAll(gpui.MouseButtonsLeft | gpui.MouseButtonsRight) {
		t.Fatalf("pressedButtonsFromMask(%#x) = %08b, want Left|Right", mask, got)
	}
	if got.Contains(gpui.MouseButtonMiddle) {
		t.Fatalf("unexpected Middle bit in %08b", got)
	}
}

func TestMacMediaKeyFromSystemDefined(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{nxKeyTypePlay, "media_play_pause"},
		{nxKeyTypeNext, "media_next"},
		{nxKeyTypeFast, "media_next"},
		{nxKeyTypePrevious, "media_prev"},
		{nxKeyTypeRewind, "media_prev"},
	}
	for _, tc := range cases {
		got, ok := mediaKeyFromSystemDefined(tc.code)
		if !ok || got != tc.want {
			t.Fatalf("mediaKeyFromSystemDefined(%d) = (%q, %v), want (%q, true)", tc.code, got, ok, tc.want)
		}
	}
}
