package ui

import (
	"math"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func approxPx(a, b gpui.Pixels) bool {
	return math.Abs(float64(a-b)) < 0.05
}

func TestScrollbarMetrics_AndOffsetRoundTrip(t *testing.T) {
	if _, _, vis := ScrollbarMetrics(gpui.Px(200), gpui.Px(0), gpui.Px(0), gpui.Px(200), gpui.Px(24)); vis {
		t.Fatal("expected invisible when maxOffset == 0")
	}
	if _, _, vis := ScrollbarMetrics(gpui.Px(0), gpui.Px(100), gpui.Px(0), gpui.Px(200), gpui.Px(24)); vis {
		t.Fatal("expected invisible when viewport == 0")
	}
	if _, _, vis := ScrollbarMetrics(gpui.Px(100), gpui.Px(100), gpui.Px(0), gpui.Px(0), gpui.Px(24)); vis {
		t.Fatal("expected invisible when trackLen == 0")
	}

	start, length, vis := ScrollbarMetrics(gpui.Px(200), gpui.Px(600), gpui.Px(-300), gpui.Px(200), gpui.Px(24))
	if !vis {
		t.Fatal("expected visible")
	}
	if !approxPx(length, gpui.Px(50)) {
		t.Fatalf("thumbLen = %v, want 50", length)
	}
	if !approxPx(start, gpui.Px(75)) {
		t.Fatalf("thumbStart = %v, want 75", start)
	}
	roundTrip := ScrollbarOffsetForThumb(start, gpui.Px(200), length, gpui.Px(600))
	if !approxPx(roundTrip, gpui.Px(-300)) {
		t.Fatalf("roundTrip = %v, want -300", roundTrip)
	}

	_, clampedLen, vis := ScrollbarMetrics(gpui.Px(10), gpui.Px(10000), gpui.Px(0), gpui.Px(200), gpui.Px(24))
	if !vis || !approxPx(clampedLen, gpui.Px(24)) {
		t.Fatalf("minThumb clamp failed: vis=%v len=%v", vis, clampedLen)
	}

	atZero := ScrollbarOffsetForThumb(gpui.Px(-10), gpui.Px(200), gpui.Px(50), gpui.Px(600))
	if atZero != 0 || math.Signbit(float64(atZero)) {
		t.Fatalf("atZero = %v (signbit=%v), want +0", atZero, math.Signbit(float64(atZero)))
	}
	atEnd := ScrollbarOffsetForThumb(gpui.Px(999), gpui.Px(200), gpui.Px(50), gpui.Px(600))
	if !approxPx(atEnd, gpui.Px(-600)) {
		t.Fatalf("atEnd = %v, want -600", atEnd)
	}
}

type scrollDivHost struct {
	scroll      gpui.ScrollHandle
	bar         ScrollbarHandle
	axis        gpui.Axis
	contentSize gpui.Pixels
	autoHide    gpui.Option[bool]
	lastState   ScrollbarState
	trackCalls  int
}

func (h *scrollDivHost) Render(window *gpui.Window, cx *gpui.Context[scrollDivHost]) gpui.IntoElement {
	bar := Scrollbar(h.bar, ScrollbarOptions{
		ID:        gpui.ElementIDName("sb"),
		Axis:      h.axis,
		Target:    ScrollableHandle(h.scroll),
		AutoHide:  h.autoHide,
		AriaLabel: "Content scrollbar",
		Style: ScrollbarStyle{
			Thickness: gpui.Px(12),
			Track: func(st ScrollbarState) gpui.IntoElement {
				h.trackCalls++
				return gpui.NewDiv().SizeFull()
			},
			Container: func(el *gpui.Stateful[*gpui.Div], st ScrollbarState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el
			},
		},
	}, window, cx.App)

	if h.axis == gpui.AxisHorizontal {
		scroller := gpui.NewDiv().
			ID("scroller").
			W(gpui.Px(200)).
			H(gpui.Px(100)).
			OverflowXScroll().
			TrackScroll(h.scroll).
			Child(gpui.NewDiv().W(h.contentSize).H(gpui.Px(100)).FlexNone())
		return gpui.NewDiv().
			W(gpui.Px(200)).
			H(gpui.Px(112)).
			Flex().
			FlexCol().
			Child(scroller).
			Child(bar)
	}

	scroller := gpui.NewDiv().
		ID("scroller").
		W(gpui.Px(200)).
		H(gpui.Px(200)).
		OverflowYScroll().
		TrackScroll(h.scroll).
		Child(gpui.NewDiv().W(gpui.Px(200)).H(h.contentSize).FlexNone())
	return gpui.NewDiv().
		W(gpui.Px(212)).
		H(gpui.Px(200)).
		Flex().
		FlexRow().
		Child(scroller).
		Child(bar)
}

func TestScrollbar_VerticalDragTrackClickAndA11y(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollDivHost]) *scrollDivHost {
			return &scrollDivHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				axis:        gpui.AxisVertical,
				contentSize: gpui.Px(800),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollDivHost {
			var h *scrollDivHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		if !read().lastState.Visible {
			t.Fatal("expected vertical scrollbar visible")
		}

		cx.SimulateMouseDown(gpui.NewPoint(gpui.Px(206), gpui.Px(10)), gpui.MouseButtonLeft, gpui.Modifiers{})
		if !read().bar.Dragging() {
			t.Fatal("expected dragging after thumb mousedown")
		}
		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(50), gpui.Px(85)), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		cx.RunUntilParked()
		offY := read().scroll.Offset().Y
		if offY >= gpui.Px(-200) || offY <= gpui.Px(-400) {
			t.Fatalf("offset.Y after mid-track drag = %v, expected around -300", offY)
		}
		cx.SimulateMouseUp(gpui.NewPoint(gpui.Px(50), gpui.Px(85)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected drag to end on mouseup outside track")
		}

		cx.SimulateMouseDown(gpui.NewPoint(gpui.Px(206), gpui.Px(190)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.SimulateMouseUp(gpui.NewPoint(gpui.Px(206), gpui.Px(190)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-600)) {
			t.Fatalf("track click near bottom: offset.Y = %v, want -600", read().scroll.Offset().Y)
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, sbNode, ok := findA11yNodeByRole(update, a11y.RoleScrollBar)
		if !ok {
			t.Fatal("scrollbar missing from a11y tree")
		}
		if orient, ok := sbNode.Orientation(); !ok || orient != a11y.OrientationVertical {
			t.Fatalf("orientation = %v (%v), want Vertical", orient, ok)
		}
		if val, ok := sbNode.NumericValue(); !ok || val < 99 {
			t.Fatalf("numericValue = %v (%v), want ~100", val, ok)
		}
	})
}

func TestScrollbar_HorizontalDrag(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollDivHost]) *scrollDivHost {
			return &scrollDivHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				axis:        gpui.AxisHorizontal,
				contentSize: gpui.Px(800),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollDivHost {
			var h *scrollDivHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		if !read().lastState.Visible {
			t.Fatal("expected horizontal scrollbar visible")
		}
		cx.SimulateMouseDown(gpui.NewPoint(gpui.Px(10), gpui.Px(106)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(160), gpui.Px(106)), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		cx.SimulateMouseUp(gpui.NewPoint(gpui.Px(160), gpui.Px(106)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(-600)) {
			t.Fatalf("horizontal drag offset.X = %v, want -600", read().scroll.Offset().X)
		}

		cx.ActivateA11y()
		update, _ := cx.LastA11yTreeUpdate()
		_, sbNode, ok := findA11yNodeByRole(update, a11y.RoleScrollBar)
		if !ok {
			t.Fatal("horizontal scrollbar missing from a11y tree")
		}
		if orient, ok := sbNode.Orientation(); !ok || orient != a11y.OrientationHorizontal {
			t.Fatalf("orientation = %v (%v), want Horizontal", orient, ok)
		}
	})
}

func TestScrollbar_AutoHideWhenContentFits(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollDivHost]) *scrollDivHost {
			return &scrollDivHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				axis:        gpui.AxisVertical,
				contentSize: gpui.Px(120),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollDivHost {
			var h *scrollDivHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}
		if read().lastState.Visible {
			t.Fatal("expected scrollbar hidden when content fits")
		}
		if read().trackCalls != 0 {
			t.Fatalf("track hook called %d times with default AutoHide, want 0", read().trackCalls)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *scrollDivHost, cx *gpui.Context[scrollDivHost]) {
				h.autoHide = gpui.Some(false)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if read().trackCalls == 0 {
			t.Fatal("expected track hook called when AutoHide is false")
		}
	})
}

type scrollListHost struct {
	list      gpui.ListState
	bar       ScrollbarHandle
	lastState ScrollbarState
}

func (h *scrollListHost) Drop(_ *gpui.App) {
	h.list.Release()
}

func (h *scrollListHost) Render(window *gpui.Window, cx *gpui.Context[scrollListHost]) gpui.IntoElement {
	listEl := gpui.NewList(h.list, func(_ int, _ *gpui.Window, _ *gpui.App) gpui.AnyElement {
		return gpui.NewDiv().WFull().H(gpui.Px(40)).IntoAnyElement()
	}).W(gpui.Px(200)).H(gpui.Px(200))
	bar := Scrollbar(h.bar, ScrollbarOptions{
		ID:     gpui.ElementIDName("list-sb"),
		Axis:   gpui.AxisVertical,
		Target: ScrollableList(h.list),
		Style: ScrollbarStyle{
			Thickness: gpui.Px(12),
			Container: func(el *gpui.Stateful[*gpui.Div], st ScrollbarState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().W(gpui.Px(212)).H(gpui.Px(200)).Flex().FlexRow().Child(listEl).Child(bar)
}

func TestScrollbar_ListStateDragHooksAndOffset(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollListHost]) *scrollListHost {
			ls := gpui.NewListState(50, gpui.ListAlignmentTop, gpui.Px(40)).
				WithEstimatedHeight(func(int) gpui.Pixels { return gpui.Px(40) })
			return &scrollListHost{list: ls, bar: NewScrollbarHandle()}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollListHost {
			var h *scrollListHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateMouseDown(gpui.NewPoint(gpui.Px(206), gpui.Px(10)), gpui.MouseButtonLeft, gpui.Modifiers{})
		if !read().list.IsScrollbarDragging() {
			t.Fatal("ListState.IsScrollbarDragging() should be true during drag")
		}
		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(206), gpui.Px(110)), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		cx.RunUntilParked()
		if read().list.ScrollPxOffsetForScrollbar().Y >= gpui.Px(-100) {
			t.Fatalf("expected list offset to scroll down, got %v", read().list.ScrollPxOffsetForScrollbar().Y)
		}
		cx.SimulateMouseUp(gpui.NewPoint(gpui.Px(206), gpui.Px(110)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.RunUntilParked()
		if read().list.IsScrollbarDragging() {
			t.Fatal("ListState.IsScrollbarDragging() should be false after drag end")
		}
	})
}

type scrollUniformHost struct {
	handle gpui.UniformListScrollHandle
	bar    ScrollbarHandle
}

func (h *scrollUniformHost) Render(window *gpui.Window, cx *gpui.Context[scrollUniformHost]) gpui.IntoElement {
	ul := gpui.NewUniformList("ul", 50, func(r gpui.Range, _ *gpui.Window, _ *gpui.App) []*gpui.Div {
		out := make([]*gpui.Div, 0, r.End-r.Start)
		for i := r.Start; i < r.End; i++ {
			out = append(out, gpui.NewDiv().WFull().H(gpui.Px(40)))
		}
		return out
	}).TrackUniformListScroll(h.handle).W(gpui.Px(200)).H(gpui.Px(200))
	bar := Scrollbar(h.bar, ScrollbarOptions{
		ID:     gpui.ElementIDName("ul-sb"),
		Axis:   gpui.AxisVertical,
		Target: ScrollableUniformList(h.handle),
		Style:  ScrollbarStyle{Thickness: gpui.Px(12)},
	}, window, cx.App)
	return gpui.NewDiv().W(gpui.Px(212)).H(gpui.Px(200)).Flex().FlexRow().Child(ul).Child(bar)
}

func TestScrollbar_UniformListAdapter(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollUniformHost]) *scrollUniformHost {
			return &scrollUniformHost{
				handle: gpui.NewUniformListScrollHandle(),
				bar:    NewScrollbarHandle(),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollUniformHost {
			var h *scrollUniformHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateMouseDown(gpui.NewPoint(gpui.Px(206), gpui.Px(100)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.SimulateMouseUp(gpui.NewPoint(gpui.Px(206), gpui.Px(100)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.RunUntilParked()
		if read().handle.State.BaseHandle.Offset().Y >= gpui.Px(-100) {
			t.Fatalf("uniform list did not scroll via adapter: offset=%v", read().handle.State.BaseHandle.Offset())
		}
	})
}

func TestScrollbar_MinHitTargetAndContrast(t *testing.T) {
	for _, tcAxis := range []struct {
		name string
		axis gpui.Axis
	}{
		{name: "vertical", axis: gpui.AxisVertical},
		{name: "horizontal", axis: gpui.AxisHorizontal},
	} {
		t.Run(tcAxis.name, func(t *testing.T) {
			gpui.RunTest(t, func(tc *gpui.TestRun) {
				view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollDivHost]) *scrollDivHost {
					return &scrollDivHost{
						scroll:      gpui.NewScrollHandle(),
						bar:         NewScrollbarHandle(),
						axis:        tcAxis.axis,
						contentSize: gpui.Px(800),
					}
				})
				defer view.Release()
				cx.RunUntilParked()

				cx.ActivateA11y()
				update, ok := cx.LastA11yTreeUpdate()
				if !ok {
					t.Fatal("missing a11y update")
				}
				_, sbNode, ok := findA11yNodeByRole(update, a11y.RoleScrollBar)
				if !ok {
					t.Fatal("scrollbar missing from a11y tree")
				}
				var scale float32
				cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
				bounds, ok := sbNode.Bounds()
				if !ok {
					t.Fatal("scrollbar missing a11y bounds")
				}
				x0, y0 := bounds.X0/float64(scale), bounds.Y0/float64(scale)
				x1, y1 := bounds.X1/float64(scale), bounds.Y1/float64(scale)
				w := x1 - x0
				h := y1 - y0
				if w < 24 || h < 24 {
					t.Fatalf("%s scrollbar a11y bounds = %.1fx%.1f logical px, want >= 24x24", tcAxis.name, w, h)
				}

				var clickPt gpui.Point[gpui.Pixels]
				if tcAxis.axis == gpui.AxisVertical {
					clickPt = gpui.NewPoint(gpui.Px(float32(x0+1)), gpui.Px(float32(y1-10)))
				} else {
					clickPt = gpui.NewPoint(gpui.Px(float32(x1-10)), gpui.Px(float32(y0+1)))
				}
				cx.SimulateMouseDown(clickPt, gpui.MouseButtonLeft, gpui.Modifiers{})
				cx.SimulateMouseUp(clickPt, gpui.MouseButtonLeft, gpui.Modifiers{})
				cx.RunUntilParked()

				var off gpui.Point[gpui.Pixels]
				cx.Update(func(_ *gpui.Window, app *gpui.App) {
					off = view.Read(app).scroll.Offset()
				})
				if tcAxis.axis == gpui.AxisVertical && off.Y >= 0 {
					t.Fatalf("vertical scrollbar outer-edge click did not scroll: offset.Y = %v", off.Y)
				}
				if tcAxis.axis == gpui.AxisHorizontal && off.X >= 0 {
					t.Fatalf("horizontal scrollbar outer-edge click did not scroll: offset.X = %v", off.X)
				}
			})
		})
	}

	darkBg := gpui.Rgb(0x1b1e24)
	lightBg := gpui.Rgb(0xffffff)
	for _, st := range []ScrollbarState{{Dragging: false}, {Dragging: true}} {
		thumbBg := divSolidBg(t, defaultScrollbarThumb(st, defaultScrollbarThickness))
		if r := wcagContrast(thumbBg, darkBg); r < 3.0 {
			t.Fatalf("defaultScrollbarThumb(dragging=%v) on #1b1e24 contrast = %.2f:1, want >= 3.0:1", st.Dragging, r)
		}
		if r := wcagContrast(thumbBg, lightBg); r < 3.0 {
			t.Fatalf("defaultScrollbarThumb(dragging=%v) on #ffffff contrast = %.2f:1, want >= 3.0:1", st.Dragging, r)
		}
	}
}

func TestScrollbar_FastReleaseBeforeRepaint(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollDivHost]) *scrollDivHost {
			return &scrollDivHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				axis:        gpui.AxisVertical,
				contentSize: gpui.Px(800),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollDivHost {
			var h *scrollDivHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			pos := gpui.NewPoint(gpui.Px(206), gpui.Px(10))
			window.DispatchEvent(gpui.MouseDownEvent{
				Position:   pos,
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
			window.DispatchEvent(gpui.MouseUpEvent{
				Position:   pos,
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
		})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected bar.Dragging() to be false after fast thumb click")
		}
		if read().lastState.Dragging {
			t.Fatal("expected ScrollbarState.Dragging to be false after fast thumb click")
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			pos := gpui.NewPoint(gpui.Px(206), gpui.Px(190))
			window.DispatchEvent(gpui.MouseDownEvent{
				Position:   pos,
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
			window.DispatchEvent(gpui.MouseUpEvent{
				Position:   pos,
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
		})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected bar.Dragging() to be false after fast track click")
		}
		if read().lastState.Dragging {
			t.Fatal("expected ScrollbarState.Dragging to be false after fast track click")
		}
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-600)) {
			t.Fatalf("fast track click offset.Y = %v, want -600", read().scroll.Offset().Y)
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.DispatchEvent(gpui.MouseDownEvent{
				Position:   gpui.NewPoint(gpui.Px(206), gpui.Px(190)),
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
			window.DispatchEvent(gpui.MouseMoveEvent{
				Position:      gpui.NewPoint(gpui.Px(50), gpui.Px(85)),
				PressedButton: gpui.None[gpui.MouseButton](),
			}, app)
		})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected bar.Dragging() to be false after same-frame mouse move without left button")
		}
		if read().lastState.Dragging {
			t.Fatal("expected ScrollbarState.Dragging to be false after same-frame mouse move without left button")
		}
	})
}

func TestScrollbar_ListStateFastReleaseBeforeRepaint(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollListHost]) *scrollListHost {
			ls := gpui.NewListState(50, gpui.ListAlignmentTop, gpui.Px(40)).
				WithEstimatedHeight(func(int) gpui.Pixels { return gpui.Px(40) })
			return &scrollListHost{list: ls, bar: NewScrollbarHandle()}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollListHost {
			var h *scrollListHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			pos := gpui.NewPoint(gpui.Px(206), gpui.Px(10))
			window.DispatchEvent(gpui.MouseDownEvent{
				Position:   pos,
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
			window.DispatchEvent(gpui.MouseUpEvent{
				Position:   pos,
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
		})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected bar.Dragging() to be false after fast list click")
		}
		if read().lastState.Dragging {
			t.Fatal("expected ScrollbarState.Dragging to be false after fast list click")
		}
		if read().list.IsScrollbarDragging() {
			t.Fatal("expected ListState.IsScrollbarDragging() to be false after fast list click")
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.DispatchEvent(gpui.MouseDownEvent{
				Position:   gpui.NewPoint(gpui.Px(206), gpui.Px(10)),
				Button:     gpui.MouseButtonLeft,
				ClickCount: 1,
			}, app)
			window.DispatchEvent(gpui.MouseMoveEvent{
				Position:      gpui.NewPoint(gpui.Px(50), gpui.Px(100)),
				PressedButton: gpui.None[gpui.MouseButton](),
			}, app)
		})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected bar.Dragging() to be false after same-frame list move without left button")
		}
		if read().lastState.Dragging {
			t.Fatal("expected ScrollbarState.Dragging to be false after same-frame list move without left button")
		}
		if read().list.IsScrollbarDragging() {
			t.Fatal("expected ListState.IsScrollbarDragging() to be false after same-frame list move without left button")
		}
	})
}

func TestScrollbar_ContentShrinksDuringDragStillEndsDrag(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[scrollDivHost]) *scrollDivHost {
			return &scrollDivHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				axis:        gpui.AxisVertical,
				contentSize: gpui.Px(800),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *scrollDivHost {
			var h *scrollDivHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateMouseDown(gpui.NewPoint(gpui.Px(206), gpui.Px(10)), gpui.MouseButtonLeft, gpui.Modifiers{})
		if !read().bar.Dragging() {
			t.Fatal("expected dragging after mousedown")
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *scrollDivHost, cx *gpui.Context[scrollDivHost]) {
				h.contentSize = gpui.Px(120)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if read().lastState.Visible {
			t.Fatal("expected scrollbar to become hidden after content shrank")
		}

		cx.SimulateMouseUp(gpui.NewPoint(gpui.Px(206), gpui.Px(10)), gpui.MouseButtonLeft, gpui.Modifiers{})
		cx.RunUntilParked()
		if read().bar.Dragging() {
			t.Fatal("expected bar.Dragging() to be false after mouseup when content shrank mid-drag")
		}
		if read().lastState.Dragging {
			t.Fatal("expected ScrollbarState.Dragging to be false after mouseup when content shrank mid-drag")
		}
	})
}

type scrollA11yHost struct {
	scroll      gpui.ScrollHandle
	bar         ScrollbarHandle
	focus       gpui.FocusHandle
	axis        gpui.Axis
	contentSize gpui.Pixels
	controls    string
	nilTarget   bool
	lastState   ScrollbarState
	parentKeys  []string
}

func (h *scrollA11yHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *scrollA11yHost) Render(window *gpui.Window, cx *gpui.Context[scrollA11yHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	var target Scrollable
	if !h.nilTarget {
		target = ScrollableHandle(h.scroll)
	}
	bar := Scrollbar(h.bar, ScrollbarOptions{
		ID:           gpui.ElementIDName("sb"),
		Axis:         h.axis,
		Target:       target,
		AriaLabel:    "Content scrollbar",
		AriaControls: h.controls,
		FocusHandle:  &h.focus,
		Style: ScrollbarStyle{
			Thickness: gpui.Px(12),
			Container: func(el *gpui.Stateful[*gpui.Div], st ScrollbarState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el
			},
		},
	}, window, cx.App)

	recordParentKey := func(ev *gpui.KeyDownEvent, _ *gpui.Window, app *gpui.App) {
		_ = weak.Update(app, func(h *scrollA11yHost, _ *gpui.Context[scrollA11yHost]) {
			h.parentKeys = append(h.parentKeys, ev.Keystroke.Key)
		})
	}

	if h.axis == gpui.AxisHorizontal {
		scroller := gpui.NewDiv().
			ID("scroller").
			Role(a11y.RoleScrollView).
			AccessibilityID("scroll-container").
			AriaLabel("Scroll container").
			W(gpui.Px(200)).
			H(gpui.Px(100)).
			OverflowXScroll().
			TrackScroll(h.scroll).
			Child(gpui.NewDiv().W(h.contentSize).H(gpui.Px(100)).FlexNone())
		return gpui.NewDiv().
			W(gpui.Px(200)).
			H(gpui.Px(112)).
			Flex().
			FlexCol().
			OnKeyDown(recordParentKey).
			Child(scroller).
			Child(bar)
	}

	scroller := gpui.NewDiv().
		ID("scroller").
		Role(a11y.RoleScrollView).
		AccessibilityID("scroll-container").
		AriaLabel("Scroll container").
		W(gpui.Px(200)).
		H(gpui.Px(200)).
		OverflowYScroll().
		TrackScroll(h.scroll).
		Child(gpui.NewDiv().W(gpui.Px(200)).H(h.contentSize).FlexNone())
	return gpui.NewDiv().
		W(gpui.Px(212)).
		H(gpui.Px(200)).
		Flex().
		FlexRow().
		OnKeyDown(recordParentKey).
		Child(scroller).
		Child(bar)
}

func TestScrollbar_VerticalKeyboardA11yActionsAndControls(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[scrollA11yHost]) *scrollA11yHost {
			return &scrollA11yHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				focus:       cx.FocusHandle(),
				axis:        gpui.AxisVertical,
				contentSize: gpui.Px(800),
				controls:    "scroll-container",
			}
		})
		defer view.Release()
		cx.Update(func(w *gpui.Window, _ *gpui.App) { w.ActivateWindow() })
		cx.RunUntilParked()

		read := func() *scrollA11yHost {
			var h *scrollA11yHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !read().lastState.Focused || !read().lastState.FocusVisible {
			t.Fatalf("expected Focused && FocusVisible after tab, got %+v", read().lastState)
		}

		cx.SimulateKeystrokes("down")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-40)) {
			t.Fatalf("after down: offset.Y = %v, want -40", read().scroll.Offset().Y)
		}
		cx.SimulateKeystrokes("up")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(0)) {
			t.Fatalf("after up: offset.Y = %v, want 0", read().scroll.Offset().Y)
		}

		cx.SimulateKeystrokes("pagedown")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-200)) {
			t.Fatalf("after pagedown: offset.Y = %v, want -200", read().scroll.Offset().Y)
		}
		cx.SimulateKeystrokes("pageup")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(0)) {
			t.Fatalf("after pageup: offset.Y = %v, want 0", read().scroll.Offset().Y)
		}

		cx.SimulateKeystrokes("end")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-600)) {
			t.Fatalf("after end: offset.Y = %v, want -600", read().scroll.Offset().Y)
		}
		cx.SimulateKeystrokes("home")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(0)) {
			t.Fatalf("after home: offset.Y = %v, want 0", read().scroll.Offset().Y)
		}

		if len(read().parentKeys) != 0 {
			t.Fatalf("handled keys propagated to parent: %v", read().parentKeys)
		}

		cx.SimulateKeystrokes("ctrl-down")
		cx.SimulateKeystrokes("right")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(0)) {
			t.Fatalf("modified/cross-axis keys scrolled vertical scrollbar: %v", read().scroll.Offset().Y)
		}
		if len(read().parentKeys) != 2 || read().parentKeys[0] != "down" || read().parentKeys[1] != "right" {
			t.Fatalf("parentKeys = %v, want [down right]", read().parentKeys)
		}

		cx.ActivateA11y()
		cx.RunUntilParked()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		sbID, sbNode, ok := findA11yNodeByRole(update, a11y.RoleScrollBar)
		if !ok {
			t.Fatal("scrollbar missing from a11y tree")
		}
		containerID, _, ok := findA11yNodeByLabel(update, "Scroll container")
		if !ok {
			t.Fatal("scroll container missing from a11y tree")
		}
		if controls := sbNode.Controls(); len(controls) != 1 || controls[0] != containerID {
			t.Fatalf("scrollbar Controls = %v, want [%v]", controls, containerID)
		}
		for _, act := range []a11y.Action{
			a11y.ActionFocus,
			a11y.ActionScrollUp,
			a11y.ActionScrollDown,
			a11y.ActionIncrement,
			a11y.ActionDecrement,
			a11y.ActionSetValue,
		} {
			if !sbNode.SupportsAction(act) {
				t.Fatalf("vertical scrollbar missing action %v", act)
			}
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollDown,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-40)) {
			t.Fatalf("after ActionScrollDown: offset.Y = %v, want -40", read().scroll.Offset().Y)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollDown,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataScrollUnit(a11y.ScrollUnitPage),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-240)) {
			t.Fatalf("after ActionScrollDown(Page): offset.Y = %v, want -240", read().scroll.Offset().Y)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollUp,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataScrollUnit(a11y.ScrollUnitPage),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-40)) {
			t.Fatalf("after ActionScrollUp(Page): offset.Y = %v, want -40", read().scroll.Offset().Y)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionIncrement,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-80)) {
			t.Fatalf("after ActionIncrement: offset.Y = %v, want -80", read().scroll.Offset().Y)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionDecrement,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-40)) {
			t.Fatalf("after ActionDecrement: offset.Y = %v, want -40", read().scroll.Offset().Y)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetValue,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataNumericValue(50),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-300)) {
			t.Fatalf("after ActionSetValue(50): offset.Y = %v, want -300", read().scroll.Offset().Y)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetValue,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataValue("75"),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-300)) {
			t.Fatalf("non-numeric ActionSetValue should be ignored: offset.Y = %v, want -300", read().scroll.Offset().Y)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetValue,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataNumericValue(150),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(-600)) {
			t.Fatalf("after ActionSetValue(150): offset.Y = %v, want -600", read().scroll.Offset().Y)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetValue,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataNumericValue(-25),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().Y, gpui.Px(0)) {
			t.Fatalf("after ActionSetValue(-25): offset.Y = %v, want 0", read().scroll.Offset().Y)
		}
	})
}

func TestScrollbar_HorizontalKeyboardAndA11yActions(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[scrollA11yHost]) *scrollA11yHost {
			return &scrollA11yHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				focus:       cx.FocusHandle(),
				axis:        gpui.AxisHorizontal,
				contentSize: gpui.Px(800),
				controls:    "scroll-container",
			}
		})
		defer view.Release()
		cx.Update(func(w *gpui.Window, _ *gpui.App) { w.ActivateWindow() })
		cx.RunUntilParked()

		read := func() *scrollA11yHost {
			var h *scrollA11yHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !read().lastState.Focused {
			t.Fatal("expected horizontal scrollbar focused after tab")
		}

		cx.SimulateKeystrokes("right")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(-40)) {
			t.Fatalf("after right: offset.X = %v, want -40", read().scroll.Offset().X)
		}
		cx.SimulateKeystrokes("left")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(0)) {
			t.Fatalf("after left: offset.X = %v, want 0", read().scroll.Offset().X)
		}
		cx.SimulateKeystrokes("pagedown")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(-200)) {
			t.Fatalf("after pagedown: offset.X = %v, want -200", read().scroll.Offset().X)
		}
		cx.SimulateKeystrokes("end")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(-600)) {
			t.Fatalf("after end: offset.X = %v, want -600", read().scroll.Offset().X)
		}
		cx.SimulateKeystrokes("home")
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(0)) {
			t.Fatalf("after home: offset.X = %v, want 0", read().scroll.Offset().X)
		}

		cx.SimulateKeystrokes("down")
		cx.RunUntilParked()
		if len(read().parentKeys) != 1 || read().parentKeys[0] != "down" {
			t.Fatalf("parentKeys = %v, want [down]", read().parentKeys)
		}

		cx.ActivateA11y()
		cx.RunUntilParked()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		sbID, sbNode, ok := findA11yNodeByRole(update, a11y.RoleScrollBar)
		if !ok {
			t.Fatal("horizontal scrollbar missing from a11y tree")
		}
		if !sbNode.SupportsAction(a11y.ActionScrollLeft) || !sbNode.SupportsAction(a11y.ActionScrollRight) {
			t.Fatal("horizontal scrollbar missing ScrollLeft/ScrollRight actions")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollRight,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataScrollUnit(a11y.ScrollUnitPage),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(-200)) {
			t.Fatalf("after ActionScrollRight(Page): offset.X = %v, want -200", read().scroll.Offset().X)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollLeft,
			TargetNode: sbID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()
		if !approxPx(read().scroll.Offset().X, gpui.Px(-160)) {
			t.Fatalf("after ActionScrollLeft: offset.X = %v, want -160", read().scroll.Offset().X)
		}
	})
}

func TestScrollbar_HiddenRemovedFromTabOrder(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[scrollA11yHost]) *scrollA11yHost {
			return &scrollA11yHost{
				scroll:      gpui.NewScrollHandle(),
				bar:         NewScrollbarHandle(),
				focus:       cx.FocusHandle(),
				axis:        gpui.AxisVertical,
				contentSize: gpui.Px(120),
			}
		})
		defer view.Release()
		cx.Update(func(w *gpui.Window, _ *gpui.App) { w.ActivateWindow() })
		cx.RunUntilParked()

		read := func() *scrollA11yHost {
			var h *scrollA11yHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if read().lastState.Focused {
			t.Fatal("hidden scrollbar should not receive tab focus")
		}

		cx.ActivateA11y()
		cx.RunUntilParked()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, sbNode, ok := findA11yNodeByRole(update, a11y.RoleScrollBar)
		if !ok {
			t.Fatal("scrollbar node missing")
		}
		if sbNode.SupportsAction(a11y.ActionFocus) || sbNode.SupportsAction(a11y.ActionScrollDown) {
			t.Fatal("hidden scrollbar should not advertise focus or scroll actions")
		}
	})
}
