//go:build linux

package common

import (
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/linux/xkb"
)

func TestMediaKeyNameFromXkbKeysym(t *testing.T) {
	cases := []struct {
		sym  xkb.Keysym
		want string
	}{
		{xkb.KEY_XF86AudioPlay, "media_play"},
		{xkb.KEY_XF86AudioPause, "media_pause"},
		{xkb.KEY_XF86AudioStop, "media_stop"},
		{xkb.KEY_XF86AudioNext, "media_next"},
		{xkb.KEY_XF86AudioPrev, "media_prev"},
	}
	for _, tc := range cases {
		got, ok := MediaKeyNameFromXkbKeysym(tc.sym)
		if !ok || got != tc.want {
			t.Fatalf("MediaKeyNameFromXkbKeysym(%#x) = (%q, %v), want (%q, true)", tc.sym, got, ok, tc.want)
		}
	}
	if got, ok := MediaKeyNameFromXkbKeysym(xkb.KEY_Return); ok || got != "" {
		t.Fatalf("MediaKeyNameFromXkbKeysym(KEY_Return) = (%q, %v), want (\"\", false)", got, ok)
	}
}

func TestHeadlessWindowSetWindowBoundsAndMoveWindow(t *testing.T) {
	lease := &windowLease{}
	w := newHeadlessWindow(gpui.WindowParams{
		Bounds: gpui.NewBounds(gpui.NewPoint(gpui.Px(0), gpui.Px(0)), gpui.NewSize(gpui.Px(800), gpui.Px(600))),
	}, lease)
	defer w.Close()

	target := gpui.NewBounds(gpui.NewPoint(gpui.Px(50), gpui.Px(75)), gpui.NewSize(gpui.Px(1024), gpui.Px(768)))
	w.SetWindowBounds(target)
	if got := w.Bounds(); got != target {
		t.Fatalf("SetWindowBounds: got %v, want %v", got, target)
	}

	moved := gpui.NewPoint(gpui.Px(200), gpui.Px(100))
	w.MoveWindow(moved)
	want := gpui.NewBounds(moved, target.Size)
	if got := w.Bounds(); got != want {
		t.Fatalf("MoveWindow: got %v, want %v", got, want)
	}
}
