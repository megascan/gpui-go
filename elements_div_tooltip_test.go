package gpui

import (
	"math"
	"testing"
	"time"
)

func TestTooltip_AnchoredBoundsPlaceFlipAndSnap(t *testing.T) {
	viewport := Size[Pixels]{Width: Px(300), Height: Px(200)}
	size := Size[Pixels]{Width: Px(100), Height: Px(40)}
	anchor := func(x, y Pixels, placement TooltipPlacement) TooltipAnchor {
		return TooltipAnchor{
			Bounds:       NewBounds(NewPoint(x, y), Size[Pixels]{Width: Px(20), Height: Px(20)}),
			Placement:    placement,
			Gap:          Px(6),
			WindowMargin: Px(8),
		}
	}
	for _, c := range []struct {
		name   string
		anchor TooltipAnchor
		want   Point[Pixels]
	}{
		{"below centred", anchor(140, 50, TooltipPlacementBelow), NewPoint(Px(100), Px(76))},
		{"flips above at the bottom", anchor(140, 150, TooltipPlacementBelow), NewPoint(Px(100), Px(104))},
		{"above", anchor(140, 100, TooltipPlacementAbove), NewPoint(Px(100), Px(54))},
		{"above flips below at the top", anchor(140, 10, TooltipPlacementAbove), NewPoint(Px(100), Px(36))},
		{"snaps to the left margin", anchor(0, 50, TooltipPlacementBelow), NewPoint(Px(8), Px(76))},
		{"snaps to the right margin when just inside", anchor(250, 50, TooltipPlacementBelow), NewPoint(Px(192), Px(76))},
	} {
		got := anchoredTooltipBounds(c.anchor, size, viewport)
		if got.Origin != c.want || got.Size != size {
			t.Errorf("%s: bounds = %v, want origin %v", c.name, got, c.want)
		}
	}
	tall := Size[Pixels]{Width: Px(400), Height: Px(500)}
	if got := anchoredTooltipBounds(anchor(140, 50, TooltipPlacementBelow), tall, viewport); got.Origin != NewPoint(Px(8), Px(8)) {
		t.Errorf("oversized tooltip origin = %v, want (8, 8)", got.Origin)
	}
}

type tooltipOptionsView struct {
	first, second FocusHandle
	options       TooltipOptions
}

func (v *tooltipOptionsView) Render(_ *Window, _ *Context[tooltipOptionsView]) IntoElement {
	target := func(id string, handle FocusHandle) *Stateful[*Div] {
		return NewDiv().
			ID(id).
			TrackFocus(handle).
			W(Px(40)).
			H(Px(20)).
			Tooltip(func(_ *Window, cx *App) AnyView {
				return AnyViewFromEntity(cx.New(func(*Context[testTooltipView]) *testTooltipView { return &testTooltipView{} }))
			}).
			TooltipOptions(v.options)
	}
	return NewDiv().
		SizeFull().
		Flex().
		FlexRow().
		Pl(Px(100)).
		Pt(Px(100)).
		Gap(Px(20)).
		Child(target("first", v.first)).
		Child(target("second", v.second))
}

func (v *tooltipOptionsView) Drop(*App) {
	v.first.Release()
	v.second.Release()
}

type tooltipOptionsFixture struct {
	cx            *TestAppContext
	window        AnyWindowHandle
	first, second FocusHandle
}

func newTooltipOptionsFixture(options TooltipOptions) *tooltipOptionsFixture {
	cx := TestAppContextSingle()
	f := &tooltipOptionsFixture{cx: cx}
	window := cx.AddWindow(func(_ *Window, cx *Context[tooltipOptionsView]) *tooltipOptionsView {
		view := &tooltipOptionsView{first: cx.FocusHandle(), second: cx.FocusHandle(), options: options}
		f.first, f.second = view.first, view.second
		return view
	})
	f.window = window.AnyWindowHandle
	divTestDraw(cx, f.window)
	return f
}

func (f *tooltipOptionsFixture) moveMouse(x, y Pixels) {
	divTestUpdateWindow(f.cx, f.window, func(window *Window, cx *App) {
		window.DispatchEvent(MouseMoveEvent{Position: NewPoint(x, y)}.ToPlatformInput(), cx)
	})
	f.cx.RunUntilParked()
	divTestDraw(f.cx, f.window)
}

func (f *tooltipOptionsFixture) settle() {
	f.cx.RunUntilParked()
	divTestDraw(f.cx, f.window)
	f.cx.RunUntilParked()
	divTestDraw(f.cx, f.window)
}

func (f *tooltipOptionsFixture) tooltip() (Bounds[Pixels], bool) {
	var bounds Bounds[Pixels]
	var ok bool
	divTestUpdateWindow(f.cx, f.window, func(window *Window, _ *App) {
		var b tooltipBounds
		b, ok = window.tooltipBounds.Get()
		bounds = b.bounds
	})
	return bounds, ok
}

func (f *tooltipOptionsFixture) focusByKeyboard(first bool) {
	divTestUpdateWindow(f.cx, f.window, func(window *Window, cx *App) {
		window.lastInputModality = inputModalityKeyboard
		handle := f.second
		if first {
			handle = f.first
		}
		window.Focus(handle, cx)
	})
	f.settle()
}

func TestTooltip_AnchoredHoverPlacesBelowTheElement(t *testing.T) {
	f := newTooltipOptionsFixture(AnchoredTooltipOptions())
	defer f.cx.Close()

	f.moveMouse(Px(110), Px(105))
	if _, ok := f.tooltip(); ok {
		t.Fatal("tooltip shown before the delay")
	}
	f.cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
	f.settle()
	bounds, ok := f.tooltip()
	if !ok {
		t.Fatal("tooltip not shown after the delay")
	}
	if want := NewPoint(Px(110), Px(126)); bounds.Origin != want {
		t.Fatalf("tooltip origin = %v, want %v (centred 6px below the element)", bounds.Origin, want)
	}
}

func TestTooltip_GraceReshowsWithoutDelay(t *testing.T) {
	f := newTooltipOptionsFixture(AnchoredTooltipOptions())
	defer f.cx.Close()

	f.moveMouse(Px(110), Px(105))
	f.cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
	f.settle()
	f.moveMouse(Px(150), Px(105))
	if _, ok := f.tooltip(); ok {
		t.Fatal("tooltip still shown between the elements")
	}
	f.moveMouse(Px(170), Px(105))
	bounds, ok := f.tooltip()
	if !ok {
		t.Fatal("second tooltip not shown at once within the grace period")
	}
	if want := NewPoint(Px(170), Px(126)); bounds.Origin != want {
		t.Fatalf("second tooltip origin = %v, want %v", bounds.Origin, want)
	}

	f.moveMouse(Px(300), Px(300))
	f.cx.dispatcher.AdvanceClock(time.Second)
	f.moveMouse(Px(110), Px(105))
	if _, ok := f.tooltip(); ok {
		t.Fatal("tooltip shown without delay after the grace period")
	}
}

func TestTooltip_ShowsOnKeyboardFocusAndEscapeDismisses(t *testing.T) {
	f := newTooltipOptionsFixture(AnchoredTooltipOptions())
	defer f.cx.Close()

	f.focusByKeyboard(true)
	bounds, ok := f.tooltip()
	if !ok {
		t.Fatal("tooltip not shown on keyboard focus")
	}
	if want := NewPoint(Px(110), Px(126)); bounds.Origin != want {
		t.Fatalf("focus tooltip origin = %v, want %v", bounds.Origin, want)
	}

	divTestKeyDown(f.cx, f.window, "escape")
	f.settle()
	if _, ok := f.tooltip(); ok {
		t.Fatal("tooltip still shown after escape")
	}

	f.focusByKeyboard(false)
	if _, ok := f.tooltip(); !ok {
		t.Fatal("tooltip not shown when focus moved to the next element")
	}
	f.focusByKeyboard(true)
	if _, ok := f.tooltip(); !ok {
		t.Fatal("dismissal was not reset after the element lost focus")
	}
}

func TestTooltip_EscapeDismissesHoverTooltipUntilMouseLeaves(t *testing.T) {
	f := newTooltipOptionsFixture(AnchoredTooltipOptions())
	defer f.cx.Close()

	f.moveMouse(Px(110), Px(105))
	f.cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
	f.settle()
	if _, ok := f.tooltip(); !ok {
		t.Fatal("tooltip not shown")
	}
	divTestKeyDown(f.cx, f.window, "escape")
	f.settle()
	f.moveMouse(Px(112), Px(106))
	f.cx.dispatcher.AdvanceClock(time.Second)
	f.settle()
	if _, ok := f.tooltip(); ok {
		t.Fatal("dismissed tooltip re-shown while still hovered")
	}
	f.moveMouse(Px(300), Px(300))
	f.moveMouse(Px(110), Px(105))
	f.cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
	f.settle()
	if _, ok := f.tooltip(); !ok {
		t.Fatal("tooltip not shown after the mouse left and came back")
	}
}

func TestTooltip_ZeroOptionsKeepCursorPlacementAndIgnoreFocus(t *testing.T) {
	f := newTooltipOptionsFixture(TooltipOptions{})
	defer f.cx.Close()

	f.focusByKeyboard(true)
	if _, ok := f.tooltip(); ok {
		t.Fatal("tooltip shown on focus without ShowOnFocus")
	}
	f.moveMouse(Px(110), Px(105))
	f.cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
	f.settle()
	bounds, ok := f.tooltip()
	if !ok {
		t.Fatal("tooltip not shown")
	}
	if want := NewPoint(Px(111), Px(106)); bounds.Origin != want {
		t.Fatalf("tooltip origin = %v, want %v (1px from the cursor)", bounds.Origin, want)
	}
}

type manyTooltipsView struct {
	handles     []FocusHandle
	parentEsc   int
	parentFocus FocusHandle
}

func (v *manyTooltipsView) Drop(*App) {
	v.parentFocus.Release()
	for _, h := range v.handles {
		h.Release()
	}
}

func (v *manyTooltipsView) Render(_ *Window, _ *Context[manyTooltipsView]) IntoElement {
	root := NewDiv().
		SizeFull().
		Pl(Px(40)).
		Pt(Px(40)).
		Flex().
		FlexWrap().
		TrackFocus(v.parentFocus).
		OnKeyDown(func(event *KeyDownEvent, _ *Window, _ *App) {
			if event.Keystroke.Key == "escape" {
				v.parentEsc++
			}
		})
	for i, h := range v.handles {
		root = root.Child(
			NewDiv().
				ID(ElementIDNamedInteger("tip", uint64(i))).
				TrackFocus(h).
				W(Px(20)).
				H(Px(20)).
				Tooltip(func(_ *Window, cx *App) AnyView {
					return AnyViewFromEntity(cx.New(func(*Context[testTooltipView]) *testTooltipView { return &testTooltipView{} }))
				}).
				TooltipOptions(AnchoredTooltipOptions()),
		)
	}
	return root
}

func TestTooltip_EscapeDismissalIsO1AcrossManyElements(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	var view *manyTooltipsView
	window := cx.AddWindow(func(_ *Window, cx *Context[manyTooltipsView]) *manyTooltipsView {
		handles := make([]FocusHandle, 200)
		for i := range handles {
			handles[i] = cx.FocusHandle()
		}
		view = &manyTooltipsView{
			handles:     handles,
			parentFocus: cx.FocusHandle(),
		}
		return view
	})
	win := window.AnyWindowHandle
	divTestDraw(cx, win)

	var interceptors int
	var tracked int
	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		interceptors = len(cx.keystrokeInterceptors.state.subscribers.entries)
		tracked = len(window.dismissibleTooltips)
	})
	if interceptors != 0 {
		t.Fatalf("registered %d keystroke interceptors for 200 tooltips, want 0", interceptors)
	}
	if tracked != 0 {
		t.Fatalf("tracked %d dismissible tooltips while idle, want 0", tracked)
	}

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		window.lastInputModality = inputModalityKeyboard
		window.Focus(view.handles[150], cx)
	})
	cx.RunUntilParked()
	divTestDraw(cx, win)
	cx.RunUntilParked()
	divTestDraw(cx, win)

	var hasTooltip bool
	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		hasTooltip = window.tooltipBounds.IsSome()
		interceptors = len(cx.keystrokeInterceptors.state.subscribers.entries)
		tracked = len(window.dismissibleTooltips)
	})
	if !hasTooltip {
		t.Fatal("focused tooltip #150 did not show")
	}
	if interceptors != 0 {
		t.Fatalf("registered %d keystroke interceptors after showing tooltip, want 0", interceptors)
	}
	if tracked != 1 {
		t.Fatalf("tracked %d dismissible tooltips with one active, want 1", tracked)
	}

	var result DispatchEventResult
	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		result = window.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "escape"}}.ToPlatformInput(), cx)
	})
	cx.RunUntilParked()
	divTestDraw(cx, win)
	if result.Propagate {
		t.Fatal("escape did not consume key when visible tooltip was dismissed")
	}
	if view.parentEsc != 0 {
		t.Fatalf("parent OnKeyDown saw %d escapes while visible tooltip consumed escape", view.parentEsc)
	}
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
		hasTooltip = window.tooltipBounds.IsSome()
	})
	if hasTooltip {
		t.Fatal("tooltip #150 still visible after escape")
	}

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		result = window.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "escape"}}.ToPlatformInput(), cx)
	})
	if view.parentEsc != 1 {
		t.Fatalf("second escape with no visible tooltip: parentEsc = %d, want 1", view.parentEsc)
	}

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		window.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(50), Px(50))}.ToPlatformInput(), cx)
	})
	cx.RunUntilParked()
	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		result = window.DispatchEvent(KeyDownEvent{Keystroke: Keystroke{Key: "escape"}}.ToPlatformInput(), cx)
	})
	if !result.Propagate {
		t.Fatal("escape while tooltip is only waiting to show should still propagate")
	}
	cx.dispatcher.AdvanceClock(time.Second)
	cx.RunUntilParked()
	divTestDraw(cx, win)
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
		hasTooltip = window.tooltipBounds.IsSome()
	})
	if hasTooltip {
		t.Fatal("pending hover tooltip appeared after escape canceled it")
	}
}

type transformedTooltipView struct {
	focus   FocusHandle
	outer   func(*Div) *Div
	inner   func(*Stateful[*Div]) *Stateful[*Div]
	options TooltipOptions
}

func (v *transformedTooltipView) Render(_ *Window, _ *Context[transformedTooltipView]) IntoElement {
	target := NewDiv().
		ID("transformed-tooltip-target").
		TrackFocus(v.focus).
		W(Px(40)).
		H(Px(20)).
		Tooltip(func(_ *Window, cx *App) AnyView {
			return AnyViewFromEntity(cx.New(func(*Context[testTooltipView]) *testTooltipView { return &testTooltipView{} }))
		}).
		TooltipOptions(v.options)
	if v.inner != nil {
		target = v.inner(target)
	}
	outer := NewDiv().Absolute().Left(Px(100)).Top(Px(100)).W(Px(40)).H(Px(20))
	if v.outer != nil {
		outer = v.outer(outer)
	}
	return NewDiv().SizeFull().Child(outer.Child(target))
}

func (v *transformedTooltipView) Drop(*App) {
	v.focus.Release()
}

func TestTooltip_AnchoredFollowsOwnTransformOnHoverAndFocus(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	var focus FocusHandle
	window := cx.OpenWindow(NewSize(Px(400), Px(300)), func(_ *Window, cx *Context[transformedTooltipView]) *transformedTooltipView {
		focus = cx.FocusHandle()
		return &transformedTooltipView{
			focus:   focus,
			options: AnchoredTooltipOptions(),
			inner: func(d *Stateful[*Div]) *Stateful[*Div] {
				return d.TransformOrigin(0, 0).Scale(2).Translate(Px(30), Px(20))
			},
		}
	})
	win := window.AnyWindowHandle
	divTestDraw(cx, win)

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		window.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(150), Px(130))}.ToPlatformInput(), cx)
	})
	cx.RunUntilParked()
	divTestDraw(cx, win)
	cx.dispatcher.AdvanceClock(defaultTooltipShowDelay)
	cx.RunUntilParked()
	divTestDraw(cx, win)
	cx.RunUntilParked()
	divTestDraw(cx, win)

	var bounds Bounds[Pixels]
	var ok bool
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
		var b tooltipBounds
		b, ok = window.tooltipBounds.Get()
		bounds = b.bounds
	})
	if !ok {
		t.Fatal("hover tooltip not shown on transformed element")
	}
	if want := NewPoint(Px(160), Px(166)); bounds.Origin != want {
		t.Fatalf("hover tooltip origin = %v, want %v", bounds.Origin, want)
	}
	if want := NewSize(Px(20), Px(20)); bounds.Size != want {
		t.Fatalf("hover tooltip size = %v, want %v", bounds.Size, want)
	}

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		window.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(10), Px(10))}.ToPlatformInput(), cx)
	})
	cx.RunUntilParked()
	divTestDraw(cx, win)

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		window.lastInputModality = inputModalityKeyboard
		window.Focus(focus, cx)
	})
	cx.RunUntilParked()
	divTestDraw(cx, win)
	cx.RunUntilParked()
	divTestDraw(cx, win)

	divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
		var b tooltipBounds
		b, ok = window.tooltipBounds.Get()
		bounds = b.bounds
	})
	if !ok {
		t.Fatal("focus tooltip not shown on transformed element")
	}
	if want := NewPoint(Px(160), Px(166)); bounds.Origin != want {
		t.Fatalf("focus tooltip origin = %v, want %v", bounds.Origin, want)
	}
}

func TestTooltip_AnchoredFollowsAncestorTransformAndViewportFlip(t *testing.T) {
	t.Run("AncestorAndOwnTransform", func(t *testing.T) {
		cx := TestAppContextSingle()
		defer cx.Close()

		var focus FocusHandle
		window := cx.OpenWindow(NewSize(Px(400), Px(300)), func(_ *Window, cx *Context[transformedTooltipView]) *transformedTooltipView {
			focus = cx.FocusHandle()
			return &transformedTooltipView{
				focus:   focus,
				options: AnchoredTooltipOptions(),
				outer: func(d *Div) *Div {
					return d.Left(Px(50)).Top(Px(50)).W(Px(100)).H(Px(100)).TransformOrigin(0, 0).Scale(2).Translate(Px(10), Px(10))
				},
				inner: func(d *Stateful[*Div]) *Stateful[*Div] {
					return d.TransformOrigin(0, 0).Translate(Px(5), Px(10))
				},
			}
		})
		win := window.AnyWindowHandle
		divTestDraw(cx, win)

		divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
			window.lastInputModality = inputModalityKeyboard
			window.Focus(focus, cx)
		})
		cx.RunUntilParked()
		divTestDraw(cx, win)
		cx.RunUntilParked()
		divTestDraw(cx, win)

		var bounds Bounds[Pixels]
		var ok bool
		divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
			var b tooltipBounds
			b, ok = window.tooltipBounds.Get()
			bounds = b.bounds
		})
		if !ok {
			t.Fatal("tooltip not shown for element with transformed ancestor")
		}
		if want := NewPoint(Px(100), Px(126)); bounds.Origin != want {
			t.Fatalf("tooltip origin = %v, want %v", bounds.Origin, want)
		}
	})

	t.Run("ViewportFlipAfterTranslate", func(t *testing.T) {
		cx := TestAppContextSingle()
		defer cx.Close()

		var focus FocusHandle
		window := cx.OpenWindow(NewSize(Px(300), Px(200)), func(_ *Window, cx *Context[transformedTooltipView]) *transformedTooltipView {
			focus = cx.FocusHandle()
			return &transformedTooltipView{
				focus:   focus,
				options: AnchoredTooltipOptions(),
				outer: func(d *Div) *Div {
					return d.Left(Px(100)).Top(Px(50)).W(Px(40)).H(Px(20))
				},
				inner: func(d *Stateful[*Div]) *Stateful[*Div] {
					return d.Translate(Px(0), Px(120))
				},
			}
		})
		win := window.AnyWindowHandle
		divTestDraw(cx, win)

		divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
			window.lastInputModality = inputModalityKeyboard
			window.Focus(focus, cx)
		})
		cx.RunUntilParked()
		divTestDraw(cx, win)
		cx.RunUntilParked()
		divTestDraw(cx, win)

		var bounds Bounds[Pixels]
		var ok bool
		divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
			var b tooltipBounds
			b, ok = window.tooltipBounds.Get()
			bounds = b.bounds
		})
		if !ok {
			t.Fatal("tooltip not shown for translated element near bottom edge")
		}
		if want := NewPoint(Px(110), Px(144)); bounds.Origin != want {
			t.Fatalf("flipped tooltip origin = %v, want %v", bounds.Origin, want)
		}
	})
}

func TestTooltip_AnchoredZeroScaleProducesFiniteBounds(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	var focus FocusHandle
	window := cx.OpenWindow(NewSize(Px(400), Px(300)), func(_ *Window, cx *Context[transformedTooltipView]) *transformedTooltipView {
		focus = cx.FocusHandle()
		return &transformedTooltipView{
			focus:   focus,
			options: AnchoredTooltipOptions(),
			inner: func(d *Stateful[*Div]) *Stateful[*Div] {
				return d.Scale(0)
			},
		}
	})
	win := window.AnyWindowHandle
	divTestDraw(cx, win)

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
		window.lastInputModality = inputModalityKeyboard
		window.Focus(focus, cx)
	})
	cx.RunUntilParked()
	divTestDraw(cx, win)
	cx.RunUntilParked()
	divTestDraw(cx, win)

	var bounds Bounds[Pixels]
	var ok bool
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
		var b tooltipBounds
		b, ok = window.tooltipBounds.Get()
		bounds = b.bounds
	})
	if !ok {
		t.Fatal("tooltip not shown on zero-scale element")
	}
	for _, v := range []float64{
		float64(bounds.Origin.X),
		float64(bounds.Origin.Y),
		float64(bounds.Size.Width),
		float64(bounds.Size.Height),
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("zero-scale tooltip bounds contain non-finite value: %+v", bounds)
		}
	}
	if want := NewPoint(Px(110), Px(116)); bounds.Origin != want {
		t.Fatalf("zero-scale tooltip origin = %v, want %v", bounds.Origin, want)
	}
}
