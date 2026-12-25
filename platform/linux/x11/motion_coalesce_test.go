//go:build linux

package x11

import (
	"testing"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/platform/linux/x11/internal/xext"
)

func TestPressedButtonsFromMask(t *testing.T) {
	// LMB (bit 1 = 2) + RMB (bit 3 = 8)
	mask := uint32((1 << 1) | (1 << 3))
	got := pressedButtonsFromMask(mask)
	if !got.ContainsAll(gpui.MouseButtonsLeft | gpui.MouseButtonsRight) {
		t.Fatalf("pressedButtonsFromMask(%#x) = %08b, want Left|Right", mask, got)
	}
	if got.Contains(gpui.MouseButtonMiddle) {
		t.Fatalf("unexpected Middle bit in %08b", got)
	}

	// All 5 GPUI buttons (1, 2, 3, 8, 9)
	allMask := uint32((1 << 1) | (1 << 2) | (1 << 3) | (1 << 8) | (1 << 9))
	all := pressedButtonsFromMask(allMask)
	wantAll := gpui.MouseButtonsLeft | gpui.MouseButtonsMiddle | gpui.MouseButtonsRight |
		gpui.MouseButtonsNavigateBack | gpui.MouseButtonsNavigateForward
	if all != wantAll {
		t.Fatalf("pressedButtonsFromMask(%#x) = %08b, want %08b", allMask, all, wantAll)
	}
}

func TestX11MotionEventCoalescing(t *testing.T) {
	motion := func(win xproto.Window, x, y int32, buttons uint32, mods uint32, valuatorMask []uint32) xext.XinputMotionEvent {
		return xext.XinputMotionEvent{
			Event:        win,
			Sourceid:     2,
			EventX:       xext.XinputFp1616(x << 16),
			EventY:       xext.XinputFp1616(y << 16),
			ButtonMask:   []uint32{buttons},
			Mods:         xext.XinputModifierInfo{Effective: mods},
			ValuatorMask: valuatorMask,
		}
	}

	var events []xgb.Event
	// 3 consecutive pure-XY motions on same window/buttons/mods -> coalesced into 1 (latest position).
	events = appendCoalescedX11Event(events, motion(1, 10, 10, 2, 0, []uint32{3}))
	events = appendCoalescedX11Event(events, motion(1, 20, 20, 2, 0, []uint32{3}))
	events = appendCoalescedX11Event(events, motion(1, 30, 30, 2, 0, []uint32{3}))
	if len(events) != 1 {
		t.Fatalf("expected 1 coalesced motion event, got %d", len(events))
	}
	if got := events[0].(xext.XinputMotionEvent).EventX >> 16; got != 30 {
		t.Fatalf("coalesced EventX = %d, want 30", got)
	}

	// Button transition (add RMB) must NOT coalesce into previous motion.
	events = appendCoalescedX11Event(events, motion(1, 40, 40, 2|8, 0, []uint32{3}))
	// Modifier transition (Ctrl) must NOT coalesce.
	events = appendCoalescedX11Event(events, motion(1, 50, 50, 2|8, uint32(xproto.ModMaskControl), []uint32{3}))
	// Smooth-scroll valuator bit (bit 2 = 4) must NOT coalesce.
	events = appendCoalescedX11Event(events, motion(1, 60, 60, 2|8, uint32(xproto.ModMaskControl), []uint32{3 | 4}))
	events = appendCoalescedX11Event(events, motion(1, 70, 70, 2|8, uint32(xproto.ModMaskControl), []uint32{3}))
	if len(events) != 5 {
		t.Fatalf("expected 5 preserved events across transitions, got %d", len(events))
	}
}
