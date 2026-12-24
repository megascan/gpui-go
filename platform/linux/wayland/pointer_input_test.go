//go:build linux

package wayland

import (
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/linux/wlproto"
)

func TestWaylandMultiButtonReleasePreservesOtherButtons(t *testing.T) {
	var mask gpui.MouseButtons
	var primary gpui.Option[gpui.MouseButton]

	// Press LMB
	mask, primary = updateWaylandPressedButtons(mask, gpui.MouseButtonLeft, wlproto.WlPointerButtonStatePressed)
	if mask != gpui.MouseButtonsLeft || primary != gpui.Some(gpui.MouseButtonLeft) {
		t.Fatalf("after LMB press: mask=%08b primary=%v", mask, primary)
	}

	// Add RMB while LMB is held (LMB+RMB chord)
	mask, primary = updateWaylandPressedButtons(mask, gpui.MouseButtonRight, wlproto.WlPointerButtonStatePressed)
	if mask != (gpui.MouseButtonsLeft|gpui.MouseButtonsRight) || primary != gpui.Some(gpui.MouseButtonLeft) {
		t.Fatalf("after RMB press: mask=%08b primary=%v", mask, primary)
	}

	// Release RMB: LMB must stay pressed!
	mask, primary = updateWaylandPressedButtons(mask, gpui.MouseButtonRight, wlproto.WlPointerButtonStateReleased)
	if mask != gpui.MouseButtonsLeft || primary != gpui.Some(gpui.MouseButtonLeft) {
		t.Fatalf("after RMB release: mask=%08b primary=%v, want Left preserved", mask, primary)
	}

	// Re-press RMB, then release LMB first: RMB must stay pressed!
	mask, _ = updateWaylandPressedButtons(mask, gpui.MouseButtonRight, wlproto.WlPointerButtonStatePressed)
	mask, primary = updateWaylandPressedButtons(mask, gpui.MouseButtonLeft, wlproto.WlPointerButtonStateReleased)
	if mask != gpui.MouseButtonsRight || primary != gpui.Some(gpui.MouseButtonRight) {
		t.Fatalf("after LMB release: mask=%08b primary=%v, want Right preserved", mask, primary)
	}

	// Release RMB: now empty.
	mask, primary = updateWaylandPressedButtons(mask, gpui.MouseButtonRight, wlproto.WlPointerButtonStateReleased)
	if mask != gpui.MouseButtonsNone || primary.IsSome() {
		t.Fatalf("after RMB release: mask=%08b primary=%v, want empty", mask, primary)
	}
}

func TestWaylandPendingPointerMotionCoalescing(t *testing.T) {
	win1 := WaylandWindowStatePtr{state: &WaylandWindowState{}}
	win2 := WaylandWindowStatePtr{state: &WaylandWindowState{}}

	var pending pendingPointerMotion
	if _, flushed := pending.push(pendingPointerMotion{
		window:         win1,
		position:       gpui.NewPoint(gpui.Px(10), gpui.Px(10)),
		pressedButton:  gpui.Some(gpui.MouseButtonLeft),
		pressedButtons: gpui.MouseButtonsLeft,
	}); flushed {
		t.Fatal("first push should not flush")
	}

	// Same window, buttons, modifiers -> coalesces without flushing.
	if _, flushed := pending.push(pendingPointerMotion{
		window:         win1,
		position:       gpui.NewPoint(gpui.Px(42), gpui.Px(50)),
		pressedButton:  gpui.Some(gpui.MouseButtonLeft),
		pressedButtons: gpui.MouseButtonsLeft,
	}); flushed {
		t.Fatal("identical state motion should coalesce")
	}

	// Button chord change -> flushes coalesced (42, 50) before buffering new state.
	gotFlushed, flushed := pending.push(pendingPointerMotion{
		window:         win1,
		position:       gpui.NewPoint(gpui.Px(60), gpui.Px(60)),
		pressedButton:  gpui.Some(gpui.MouseButtonLeft),
		pressedButtons: gpui.MouseButtonsLeft | gpui.MouseButtonsRight,
	})
	if !flushed || gotFlushed.position != gpui.NewPoint(gpui.Px(42), gpui.Px(50)) {
		t.Fatalf("expected flush at (42, 50), got flushed=%v pos=%v", flushed, gotFlushed.position)
	}

	// Window switch -> flushes (60, 60) before buffering win2.
	gotFlushed, flushed = pending.push(pendingPointerMotion{
		window:         win2,
		position:       gpui.NewPoint(gpui.Px(5), gpui.Px(5)),
		pressedButton:  gpui.Some(gpui.MouseButtonLeft),
		pressedButtons: gpui.MouseButtonsLeft | gpui.MouseButtonsRight,
	})
	if !flushed || !gotFlushed.window.PtrEq(win1) || gotFlushed.position != gpui.NewPoint(gpui.Px(60), gpui.Px(60)) {
		t.Fatalf("expected flush of win1 at (60, 60), got flushed=%v pos=%v", flushed, gotFlushed.position)
	}

	last, ok := pending.take()
	if !ok || !last.window.PtrEq(win2) || last.position != gpui.NewPoint(gpui.Px(5), gpui.Px(5)) {
		t.Fatalf("take() = (%+v, %v), want win2 (5, 5)", last, ok)
	}
	if _, ok := pending.take(); ok {
		t.Fatal("second take() should be empty")
	}
}
