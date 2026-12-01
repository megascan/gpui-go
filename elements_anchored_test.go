package gpui

import "testing"

type anchoredTestView struct {
	position Point[Pixels]
}

func (v *anchoredTestView) Render(_ *Window, _ *Context[anchoredTestView]) IntoElement {
	return NewDiv().SizeFull().Child(
		NewDiv().
			ID("scroll-container").
			OverflowYScroll().
			SizeFull().
			Child(NewDiv().H(Px(2000.)).WFull()).
			Child(
				NewDeferred(
					NewAnchored().
						SnapToWindow().
						Position(v.position).
						Child(
							NewDiv().
								ID("menu").
								DebugSelector(func() string { return "MENU" }).
								W(Px(200.)).
								H(Px(300.)),
						),
				).WithPriority(1),
			),
	)
}

func anchoredTestMenuBounds[V any](t *testing.T, cx *TestAppContext, window WindowHandle[V]) Bounds[Pixels] {
	t.Helper()
	var bounds Bounds[Pixels]
	var found bool
	windowTestMust(window.Update(cx, func(_ *V, window *Window, _ *Context[V]) {
		bounds, found = window.renderedFrame.debugBounds["MENU"]
	}))
	if !found {
		t.Fatal("MENU debug bounds not found")
	}
	return bounds
}

func TestAnchored_AnchoredPositionWithoutScroll(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.OpenWindow(NewSize(Px(800.), Px(600.)), func(*Window, *Context[anchoredTestView]) *anchoredTestView {
			return &anchoredTestView{position: NewPoint(Px(100.), Px(100.))}
		})

		cx.RunUntilParked()

		menuBounds := anchoredTestMenuBounds(t, cx, window)
		if menuBounds.Origin != NewPoint(Px(100.), Px(100.)) {
			t.Fatalf("origin = %v", menuBounds.Origin)
		}
		if menuBounds.Size != NewSize(Px(200.), Px(300.)) {
			t.Fatalf("size = %v", menuBounds.Size)
		}
	})
}

func TestAnchored_AnchoredPositionWhenScrolled(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.OpenWindow(NewSize(Px(800.), Px(600.)), func(*Window, *Context[anchoredTestView]) *anchoredTestView {
			return &anchoredTestView{position: NewPoint(Px(100.), Px(100.))}
		})

		cx.RunUntilParked()

		windowTestMust(window.Update(cx, func(_ *anchoredTestView, window *Window, cx *Context[anchoredTestView]) {
			event := ScrollEvent{
				Position: NewPoint(Px(400.), Px(300.)),
				Delta:    ScrollDeltaPixels(NewPoint(Px(0.), Px(-1000.))),
			}
			window.DispatchEvent(event, cx.App)
		}))

		cx.RunUntilParked()

		menuBounds := anchoredTestMenuBounds(t, cx, window)
		if menuBounds.Origin != NewPoint(Px(100.), Px(100.)) {
			t.Fatalf("origin = %v", menuBounds.Origin)
		}
		if menuBounds.Size != NewSize(Px(200.), Px(300.)) {
			t.Fatalf("size = %v", menuBounds.Size)
		}
	})
}

func TestAnchored_AnchoredSnapsToWindow(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.OpenWindow(NewSize(Px(800.), Px(600.)), func(*Window, *Context[anchoredTestView]) *anchoredTestView {
			return &anchoredTestView{position: NewPoint(Px(100.), Px(500.))}
		})

		cx.RunUntilParked()

		menuBounds := anchoredTestMenuBounds(t, cx, window)
		if menuBounds.Origin != NewPoint(Px(100.), Px(300.)) {
			t.Fatalf("origin = %v", menuBounds.Origin)
		}
		if menuBounds.Size != NewSize(Px(200.), Px(300.)) {
			t.Fatalf("size = %v", menuBounds.Size)
		}
	})
}

type anchoredTestAttachedView struct {
	target Bounds[Pixels]
	corner Anchor
	anchor Anchor
}

func (v *anchoredTestAttachedView) Render(_ *Window, _ *Context[anchoredTestAttachedView]) IntoElement {
	return NewDiv().SizeFull().Child(
		NewDeferred(
			NewAnchored().
				Attach(v.target, v.corner).
				Anchor(v.anchor).
				Offset(NewPoint(Px(-2.), Px(4.))).
				SnapToWindowWithMargin(EdgesAll(Px(8.))).
				Child(
					NewDiv().
						DebugSelector(func() string { return "MENU" }).
						W(Px(200.)).
						H(Px(300.)),
				),
		).WithPriority(1),
	)
}

func TestAnchored_AnchoredAttachMovesToTheSideWithRoom(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		trigger := func(x, y float32) Bounds[Pixels] {
			return NewBounds(NewPoint(Px(x), Px(y)), NewSize(Px(100.), Px(20.)))
		}
		type placement struct{ corner, anchor Anchor }
		submenu := placement{AnchorTopRight, AnchorTopLeft}
		dropdown := placement{AnchorBottomLeft, AnchorTopLeft}
		cases := []struct {
			target         Bounds[Pixels]
			placement      placement
			expectedOrigin Point[Pixels]
		}{
			{trigger(100., 100.), submenu, NewPoint(Px(198.), Px(104.))},
			{trigger(550., 100.), submenu, NewPoint(Px(352.), Px(104.))},
			{trigger(100., 400.), dropdown, NewPoint(Px(98.), Px(96.))},
			{trigger(498., 100.), submenu, NewPoint(Px(596.), Px(104.))},
			{NewBounds(NewPoint(Px(180.), Px(100.)), NewSize(Px(500.), Px(20.))), submenu, NewPoint(Px(8.), Px(104.))},
			{NewBounds(NewPoint(Px(50.), Px(100.)), NewSize(Px(650.), Px(20.))), submenu, NewPoint(Px(592.), Px(104.))},
			{trigger(700., 100.), dropdown, NewPoint(Px(592.), Px(124.))},
			{trigger(100., 400.), placement{AnchorBottomCenter, AnchorTopCenter}, NewPoint(Px(48.), Px(96.))},
		}
		for _, c := range cases {
			window := cx.OpenWindow(NewSize(Px(800.), Px(600.)), func(*Window, *Context[anchoredTestAttachedView]) *anchoredTestAttachedView {
				return &anchoredTestAttachedView{target: c.target, corner: c.placement.corner, anchor: c.placement.anchor}
			})

			cx.RunUntilParked()

			menuBounds := anchoredTestMenuBounds(t, cx, window)
			if menuBounds.Origin != c.expectedOrigin {
				t.Fatalf("target: %v, corner: %v, anchor: %v: origin = %v, want %v", c.target, c.placement.corner, c.placement.anchor, menuBounds.Origin, c.expectedOrigin)
			}
		}
	})
}

type anchoredParentView struct {
	build func() IntoElement
}

func (v *anchoredParentView) Render(*Window, *Context[anchoredParentView]) IntoElement {
	return v.build()
}

func anchoredCard(w, h float32) *Div {
	return NewDiv().DebugSelector(func() string { return "MENU" }).W(Px(w)).H(Px(h))
}

func anchoredParentBounds(t *testing.T, build func() IntoElement) Bounds[Pixels] {
	t.Helper()
	var bounds Bounds[Pixels]
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.OpenWindow(NewSize(Px(800.), Px(600.)), func(*Window, *Context[anchoredParentView]) *anchoredParentView {
			return &anchoredParentView{build: build}
		})
		cx.RunUntilParked()
		bounds = anchoredTestMenuBounds(t, cx, window)
	})
	return bounds
}

func TestAnchored_AttachToParentInCentringParent(t *testing.T) {
	bounds := anchoredParentBounds(t, func() IntoElement {
		return NewDiv().Size(Px(216.)).Flex().ItemsCenter().JustifyCenter().Child(
			NewDiv().Size(Px(16.)).Flex().ItemsCenter().JustifyCenter().Child(
				NewDeferred(NewAnchored().AttachToParent(AnchorBottomCenter).Anchor(AnchorTopCenter).Child(anchoredCard(120, 40))),
			),
		)
	})
	if want := NewBounds(NewPoint(Px(48.), Px(116.)), NewSize(Px(120.), Px(40.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_AttachToParentRightAligned(t *testing.T) {
	bounds := anchoredParentBounds(t, func() IntoElement {
		return NewDiv().Size(Px(800.)).Child(
			NewDiv().Absolute().Left(Px(300.)).Top(Px(50.)).W(Px(80.)).H(Px(24.)).Child(
				NewDeferred(NewAnchored().AttachToParent(AnchorBottomRight).Anchor(AnchorTopRight).Offset(NewPoint(Px(0.), Px(4.))).Child(anchoredCard(200, 100))),
			),
		)
	})
	if want := NewBounds(NewPoint(Px(180.), Px(78.)), NewSize(Px(200.), Px(100.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_AttachToParentFlipsAboveNearTheBottom(t *testing.T) {
	bounds := anchoredParentBounds(t, func() IntoElement {
		return NewDiv().Size(Px(800.)).Child(
			NewDiv().Absolute().Left(Px(10.)).Top(Px(560.)).W(Px(80.)).H(Px(24.)).Child(
				NewDeferred(NewAnchored().AttachToParent(AnchorBottomLeft).Child(anchoredCard(100, 100))),
			),
		)
	})
	if want := NewBounds(NewPoint(Px(10.), Px(460.)), NewSize(Px(100.), Px(100.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_ClampToWindowWithMarginAppliesWithoutOverflow(t *testing.T) {
	margin := Edges[Pixels]{Top: Px(8.), Right: Px(8.), Bottom: Px(8.), Left: Px(8.)}
	snap := anchoredParentBounds(t, func() IntoElement {
		return NewDeferred(NewAnchored().Position(NewPoint(Px(597.), Px(3.))).SnapToWindowWithMargin(margin).Child(anchoredCard(200, 100)))
	})
	if snap.Origin != NewPoint(Px(597.), Px(3.)) {
		t.Fatalf("snap origin = %v, want unchanged (597, 3)", snap.Origin)
	}
	clamped := anchoredParentBounds(t, func() IntoElement {
		return NewDeferred(NewAnchored().Position(NewPoint(Px(597.), Px(3.))).ClampToWindowWithMargin(margin).Child(anchoredCard(200, 100)))
	})
	if clamped.Origin != NewPoint(Px(592.), Px(8.)) {
		t.Fatalf("clamp origin = %v, want (592, 8)", clamped.Origin)
	}
}

func TestAnchored_AttachToParentDoesNotWrapToANarrowParent(t *testing.T) {
	text := func() *Div {
		return NewDiv().DebugSelector(func() string { return "MENU" }).Child(SharedString("Some longer menu item"))
	}
	free := anchoredParentBounds(t, func() IntoElement {
		return NewDiv().Size(Px(800.)).Child(NewDeferred(NewAnchored().Child(text())))
	})
	narrow := anchoredParentBounds(t, func() IntoElement {
		return NewDiv().Size(Px(16.)).Child(NewDeferred(NewAnchored().AttachToParent(AnchorBottomLeft).Child(text())))
	})
	if narrow.Size != free.Size {
		t.Fatalf("size in a 16px parent = %v, want the unconstrained %v", narrow.Size, free.Size)
	}
}

func TestAnchored_ClampMarginCountsWhenChoosingTheSide(t *testing.T) {
	margin := Edges[Pixels]{Top: Px(8.), Right: Px(8.), Bottom: Px(8.), Left: Px(8.)}
	bounds := anchoredParentBounds(t, func() IntoElement {
		return NewDiv().Size(Px(800.)).Child(
			NewDiv().Absolute().Left(Px(10.)).Top(Px(476.)).W(Px(80.)).H(Px(20.)).Child(
				NewDeferred(NewAnchored().AttachToParent(AnchorBottomLeft).ClampToWindowWithMargin(margin).Child(anchoredCard(100, 100))),
			),
		)
	})
	if want := NewBounds(NewPoint(Px(10.), Px(376.)), NewSize(Px(100.), Px(100.))); bounds != want {
		t.Fatalf("bounds = %v, want %v (flipped above instead of clamped over the trigger)", bounds, want)
	}
}

func anchoredFitTrigger(left, top, width float32, popover *Anchored) func() IntoElement {
	return func() IntoElement {
		return NewDiv().Size(Px(800.)).Child(
			NewDiv().Absolute().Left(Px(left)).Top(Px(top)).W(Px(width)).H(Px(24.)).Child(NewDeferred(popover)),
		)
	}
}

func anchoredFitPopover(corner, anchor Anchor) *Anchored {
	margin := Edges[Pixels]{Top: Px(8.), Right: Px(8.), Bottom: Px(8.), Left: Px(8.)}
	return NewAnchored().AttachToParent(corner).Anchor(anchor).Offset(NewPoint(Px(0.), Px(6.))).ClampToWindowWithMargin(margin)
}

func anchoredScrollingCard(w, h float32) *Stateful[*Div] {
	return NewDiv().ID("menu-scroll").DebugSelector(func() string { return "MENU" }).OverflowYScroll().Child(NewDiv().W(Px(w)).H(Px(h)))
}

func TestAnchored_MatchTargetWidthStretchesANarrowChild(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(100, 50, 240, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).MatchTargetWidth().Child(anchoredCard(0, 40).WAuto())))
	if want := NewBounds(NewPoint(Px(100.), Px(80.)), NewSize(Px(240.), Px(40.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_MatchTargetWidthKeepsAWiderChild(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(100, 50, 120, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).MatchTargetWidth().Child(anchoredCard(300, 40))))
	if want := NewBounds(NewPoint(Px(100.), Px(80.)), NewSize(Px(300.), Px(40.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_MatchTargetWidthStaysInsideTheMargin(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(0, 50, 800, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).MatchTargetWidth().Child(anchoredCard(0, 40).WAuto())))
	if want := NewBounds(NewPoint(Px(8.), Px(80.)), NewSize(Px(784.), Px(40.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_FitHeightShiftsInsideTheMargin(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(700, 50, 80, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).MatchTargetWidth().FitHeight().Child(anchoredCard(200, 40))))
	if want := NewBounds(NewPoint(Px(592.), Px(80.)), NewSize(Px(200.), Px(40.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_FitHeightEndAligned(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(300, 50, 80, anchoredFitPopover(AnchorBottomRight, AnchorTopRight).MatchTargetWidth().FitHeight().Child(anchoredCard(200, 40))))
	if want := NewBounds(NewPoint(Px(180.), Px(80.)), NewSize(Px(200.), Px(40.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_FitHeightStaysBelowWhenItFits(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(100, 50, 200, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).FitHeight().Child(anchoredScrollingCard(200, 300))))
	if want := NewBounds(NewPoint(Px(100.), Px(80.)), NewSize(Px(200.), Px(300.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_FitHeightGoesAboveWhenOnlyAboveFits(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(100, 500, 200, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).FitHeight().Child(anchoredScrollingCard(200, 300))))
	if want := NewBounds(NewPoint(Px(100.), Px(194.)), NewSize(Px(200.), Px(300.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_FitHeightCapsBelowWhenBelowIsLarger(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(100, 200, 200, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).FitHeight().Child(anchoredScrollingCard(200, 500))))
	if want := NewBounds(NewPoint(Px(100.), Px(230.)), NewSize(Px(200.), Px(362.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}

func TestAnchored_FitHeightCapsAboveWhenAboveIsLarger(t *testing.T) {
	bounds := anchoredParentBounds(t, anchoredFitTrigger(100, 380, 200, anchoredFitPopover(AnchorBottomLeft, AnchorTopLeft).FitHeight().Child(anchoredScrollingCard(200, 500))))
	if want := NewBounds(NewPoint(Px(100.), Px(8.)), NewSize(Px(200.), Px(366.))); bounds != want {
		t.Fatalf("bounds = %v, want %v", bounds, want)
	}
}
