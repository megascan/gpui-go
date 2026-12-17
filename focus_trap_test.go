package gpui

import (
	"slices"
	"testing"
	"time"

	"github.com/megascan/gpui-go/a11y"
)

func TestTabStop_FocusTrapCyclesWithinTrapAndEntersFromOutside(t *testing.T) {
	var focusMap testFocusHandles
	var tabMap tabStopMap

	outsideA := focusMap.handle(true, 0)
	trapA := focusMap.handle(true, 2)
	trapB := focusMap.handle(true, 0)
	trapNonStop := focusMap.handle(false, 1)
	trapC := focusMap.handle(true, 1)
	outsideB := focusMap.handle(true, 0)

	tabMap.insert(&outsideA)
	tabMap.beginTrap()
	tabMap.insert(&trapA)
	tabMap.insert(&trapB)
	tabMap.insert(&trapNonStop)
	tabMap.insert(&trapC)
	tabMap.endTrap()
	tabMap.insert(&outsideB)

	check := func(label string, got Option[FocusID], want FocusID) {
		t.Helper()
		if got != Some(want) {
			t.Fatalf("%s: got %v, want %v", label, got, want)
		}
	}

	check("next from none", nextID(&tabMap, None[FocusID]()), trapB.id)
	check("prev from none", prevID(&tabMap, None[FocusID]()), trapA.id)
	check("next from outsideA", nextID(&tabMap, Some(outsideA.id)), trapB.id)
	check("prev from outsideA", prevID(&tabMap, Some(outsideA.id)), trapA.id)
	check("next from outsideB", nextID(&tabMap, Some(outsideB.id)), trapB.id)
	check("prev from outsideB", prevID(&tabMap, Some(outsideB.id)), trapA.id)

	check("next trapB->trapC", nextID(&tabMap, Some(trapB.id)), trapC.id)
	check("next trapC->trapA", nextID(&tabMap, Some(trapC.id)), trapA.id)
	check("next wrap trapA->trapB", nextID(&tabMap, Some(trapA.id)), trapB.id)

	check("prev trapA->trapC", prevID(&tabMap, Some(trapA.id)), trapC.id)
	check("prev trapC->trapB", prevID(&tabMap, Some(trapC.id)), trapB.id)
	check("prev wrap trapB->trapA", prevID(&tabMap, Some(trapB.id)), trapA.id)

	check("next from trapNonStop", nextID(&tabMap, Some(trapNonStop.id)), trapC.id)

	var replayed tabStopMap
	replayed.replay(tabMap.insertionHistory)
	check("replayed next from outsideA", nextID(&replayed, Some(outsideA.id)), trapB.id)
	check("replayed wrap trapA->trapB", nextID(&replayed, Some(trapA.id)), trapB.id)
	check("replayed prev wrap trapB->trapA", prevID(&replayed, Some(trapB.id)), trapA.id)
}

func TestTabStop_NestedAndEmptyTraps(t *testing.T) {
	var focusMap testFocusHandles
	var tabMap tabStopMap

	outer1 := focusMap.handle(true, 0)
	inner1 := focusMap.handle(true, 0)
	inner2 := focusMap.handle(true, 0)
	outer2 := focusMap.handle(true, 0)
	nonStopInEmpty := focusMap.handle(false, 0)

	tabMap.beginTrap()
	tabMap.insert(&outer1)
	tabMap.beginTrap()
	tabMap.insert(&inner1)
	tabMap.insert(&inner2)
	tabMap.endTrap()
	tabMap.beginTrap()
	tabMap.insert(&nonStopInEmpty)
	tabMap.endTrap()
	tabMap.insert(&outer2)
	tabMap.endTrap()

	if got := nextID(&tabMap, None[FocusID]()); got != Some(inner1.id) {
		t.Fatalf("nested active trap next(none) = %v, want inner1 %v", got, inner1.id)
	}
	if got := nextID(&tabMap, Some(inner1.id)); got != Some(inner2.id) {
		t.Fatalf("nested active trap next(inner1) = %v, want inner2 %v", got, inner2.id)
	}
	if got := nextID(&tabMap, Some(inner2.id)); got != Some(inner1.id) {
		t.Fatalf("nested active trap wrap = %v, want inner1 %v", got, inner1.id)
	}
	if got := nextID(&tabMap, Some(outer1.id)); got != Some(inner1.id) {
		t.Fatalf("nested active trap from outer = %v, want inner1 %v", got, inner1.id)
	}
}

type focusTrapDivView struct {
	outside1 FocusHandle
	outside2 FocusHandle
	inside1  FocusHandle
	inside2  FocusHandle
	trapped  bool
}

func (v *focusTrapDivView) Drop(*App) {
	v.outside1.Release()
	v.outside2.Release()
	v.inside1.Release()
	v.inside2.Release()
}

func (v *focusTrapDivView) Render(*Window, *Context[focusTrapDivView]) IntoElement {
	return NewDiv().SizeFull().
		Child(NewDiv().H(Px(20)).TrackFocus(v.outside1)).
		Child(NewDiv().FocusTrapWhen(v.trapped).
			Child(NewDiv().H(Px(20)).TrackFocus(v.inside1)).
			Child(NewDiv().H(Px(20)).TrackFocus(v.inside2))).
		Child(NewDiv().H(Px(20)).TrackFocus(v.outside2))
}

func TestFocusTrap_DivTabAndShiftTabCycleStrictlyInside(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapDivView]) *focusTrapDivView {
			return &focusTrapDivView{
				outside1: cx.FocusHandle().WithTabStop(true),
				outside2: cx.FocusHandle().WithTabStop(true),
				inside1:  cx.FocusHandle().WithTabStop(true),
				inside2:  cx.FocusHandle().WithTabStop(true),
				trapped:  true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		v := cx.UpdateR(func(_ *Window, cx *App) struct{ o1, o2, i1, i2 FocusID } {
			r := view.Read(cx)
			return struct{ o1, o2, i1, i2 FocusID }{r.outside1.id, r.outside2.id, r.inside1.id, r.inside2.id}
		})

		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).outside1, cx) })
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != v.i1 {
			t.Fatalf("tab from outside = %v, want inside1 %v", got, v.i1)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != v.i2 {
			t.Fatalf("tab inside1->inside2 = %v, want %v", got, v.i2)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != v.i1 {
			t.Fatalf("tab wrap inside2->inside1 = %v, want %v", got, v.i1)
		}
		cx.SimulateKeystrokes("shift-tab")
		if got := focused(); got != v.i2 {
			t.Fatalf("shift-tab wrap inside1->inside2 = %v, want %v", got, v.i2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapDivView, cx *Context[focusTrapDivView]) {
				v.trapped = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != v.o2 {
			t.Fatalf("tab after FocusTrapWhen(false) = %v, want outside2 %v", got, v.o2)
		}
	})
}

type focusTrapDeferredView struct {
	base    FocusHandle
	outer1  FocusHandle
	outer2  FocusHandle
	top1    FocusHandle
	top2    FocusHandle
	showTop bool
}

func (v *focusTrapDeferredView) Drop(*App) {
	v.base.Release()
	v.outer1.Release()
	v.outer2.Release()
	v.top1.Release()
	v.top2.Release()
}

func (v *focusTrapDeferredView) Render(*Window, *Context[focusTrapDeferredView]) IntoElement {
	root := NewDiv().SizeFull().
		Child(NewDiv().H(Px(20)).TrackFocus(v.base)).
		Child(NewDiv().FocusTrap().
			Child(NewDiv().H(Px(20)).TrackFocus(v.outer1)).
			Child(NewDiv().H(Px(20)).TrackFocus(v.outer2)))
	if v.showTop {
		root = root.Child(NewDeferred(NewDiv().FocusTrap().
			Child(NewDiv().H(Px(20)).TrackFocus(v.top1)).
			Child(NewDiv().H(Px(20)).TrackFocus(v.top2))))
	}
	return root
}

func TestFocusTrap_NestedAndDeferredTopmostWins(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapDeferredView]) *focusTrapDeferredView {
			return &focusTrapDeferredView{
				base:    cx.FocusHandle().WithTabStop(true),
				outer1:  cx.FocusHandle().WithTabStop(true),
				outer2:  cx.FocusHandle().WithTabStop(true),
				top1:    cx.FocusHandle().WithTabStop(true),
				top2:    cx.FocusHandle().WithTabStop(true),
				showTop: true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		ids := cx.UpdateR(func(_ *Window, cx *App) struct{ outer1, outer2, top1, top2 FocusID } {
			r := view.Read(cx)
			return struct{ outer1, outer2, top1, top2 FocusID }{r.outer1.id, r.outer2.id, r.top1.id, r.top2.id}
		})

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.top1 {
			t.Fatalf("first tab with deferred modal = %v, want top1 %v", got, ids.top1)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.top2 {
			t.Fatalf("second tab = %v, want top2 %v", got, ids.top2)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.top1 {
			t.Fatalf("wrap in deferred modal = %v, want top1 %v", got, ids.top1)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapDeferredView, cx *Context[focusTrapDeferredView]) {
				v.showTop = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.outer1 {
			t.Fatalf("tab after deferred modal closed = %v, want outer1 %v", got, ids.outer1)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.outer2 {
			t.Fatalf("second tab in outer trap = %v, want outer2 %v", got, ids.outer2)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.outer1 {
			t.Fatalf("wrap in outer trap = %v, want outer1 %v", got, ids.outer1)
		}
	})
}

type focusTrapOptionsView struct {
	trigger      FocusHandle
	outsideOther FocusHandle
	modal1       FocusHandle
	modal2       FocusHandle
	mounted      bool
	active       bool
	autoFocus    bool
	restoreFocus bool
	useInitial   bool
}

func (v *focusTrapOptionsView) Drop(*App) {
	v.trigger.Release()
	v.outsideOther.Release()
	v.modal1.Release()
	v.modal2.Release()
}

func (v *focusTrapOptionsView) Render(*Window, *Context[focusTrapOptionsView]) IntoElement {
	root := NewDiv().SizeFull().
		Child(NewDiv().ID("trigger").H(Px(20)).TrackFocus(v.trigger)).
		Child(NewDiv().ID("other").H(Px(20)).TrackFocus(v.outsideOther))
	if v.mounted {
		opts := FocusTrapOptions{
			Active:       v.active,
			AutoFocus:    v.autoFocus,
			RestoreFocus: v.restoreFocus,
		}
		if v.useInitial {
			opts.InitialFocus = Some(v.modal2)
		}
		root = root.Child(NewDeferred(
			NewDiv().
				ID("modal").
				AriaModal(true).
				FocusTrapOptions(opts).
				Child(NewDiv().ID("m1").H(Px(20)).TrackFocus(v.modal1)).
				Child(NewDiv().ID("m2").H(Px(20)).TrackFocus(v.modal2)),
		))
	}
	return root
}

func TestFocusTrap_OptionsAutoFocusInitialAndRestore(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapOptionsView]) *focusTrapOptionsView {
			return &focusTrapOptionsView{
				trigger:      cx.FocusHandle().WithTabStop(true),
				outsideOther: cx.FocusHandle().WithTabStop(true),
				modal1:       cx.FocusHandle().WithTabStop(true),
				modal2:       cx.FocusHandle().WithTabStop(true),
				autoFocus:    true,
				restoreFocus: true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		ids := cx.UpdateR(func(_ *Window, cx *App) struct{ trigger, other, m1, m2 FocusID } {
			r := view.Read(cx)
			return struct{ trigger, other, m1, m2 FocusID }{r.trigger.id, r.outsideOther.id, r.modal1.id, r.modal2.id}
		})

		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).trigger, cx) })
		cx.RunUntilParked()
		if got := focused(); got != ids.trigger {
			t.Fatalf("initial focus = %v, want trigger %v", got, ids.trigger)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.mounted = true
				v.active = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.m1 {
			t.Fatalf("auto-focus = %v, want modal1 %v", got, ids.m1)
		}

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.m2 {
			t.Fatalf("tab inside modal = %v, want modal2 %v", got, ids.m2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.active = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.trigger {
			t.Fatalf("after Active=false focus = %v, want restored trigger %v", got, ids.trigger)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.active = true
				v.useInitial = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.m2 {
			t.Fatalf("auto-focus with InitialFocus = %v, want modal2 %v", got, ids.m2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.mounted = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.trigger {
			t.Fatalf("after unmount focus = %v, want restored trigger %v", got, ids.trigger)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.mounted = true
				v.active = true
				v.useInitial = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.m1 {
			t.Fatalf("re-mounted auto-focus = %v, want modal1 %v", got, ids.m1)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.active = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		cx.Update(func(window *Window, cx *App) {
			window.Focus(view.Read(cx).modal2, cx)
			view.Update(cx, func(v *focusTrapOptionsView, cx *Context[focusTrapOptionsView]) {
				v.active = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.m2 {
			t.Fatalf("auto-focus overrode focus already inside trap: got %v, want modal2 %v", got, ids.m2)
		}
	})
}

type focusTrapPresenceView struct {
	outside1 FocusHandle
	outside2 FocusHandle
	modal1   FocusHandle
	modal2   FocusHandle
	open     bool
}

func (v *focusTrapPresenceView) Drop(*App) {
	v.outside1.Release()
	v.outside2.Release()
	v.modal1.Release()
	v.modal2.Release()
}

func (v *focusTrapPresenceView) Render(*Window, *Context[focusTrapPresenceView]) IntoElement {
	return NewDiv().SizeFull().
		Child(NewDiv().ID("o1").H(Px(20)).TrackFocus(v.outside1)).
		Child(NewDiv().ID("o2").H(Px(20)).TrackFocus(v.outside2)).
		Child(NewPresence("modal-presence", v.open, func(state PresenceState) IntoElement {
			return NewDeferred(
				NewDiv().
					ID("modal").
					Opacity(state.Visibility).
					FocusTrapOptions(FocusTrapOptions{
						Active:       true,
						AutoFocus:    true,
						RestoreFocus: true,
					}).
					Child(NewDiv().ID("m1").H(Px(20)).TrackFocus(v.modal1)).
					Child(NewDiv().ID("m2").H(Px(20)).TrackFocus(v.modal2)),
			)
		}).Enter(NewAnimation(100 * time.Millisecond)).Exit(NewAnimation(100 * time.Millisecond)))
}

func TestFocusTrap_PresenceExitReleasesTrapImmediately(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	var view *focusTrapPresenceView
	window := cx.AddWindow(func(_ *Window, cx *Context[focusTrapPresenceView]) *focusTrapPresenceView {
		view = &focusTrapPresenceView{
			outside1: cx.FocusHandle().WithTabStop(true),
			outside2: cx.FocusHandle().WithTabStop(true),
			modal1:   cx.FocusHandle().WithTabStop(true),
			modal2:   cx.FocusHandle().WithTabStop(true),
			open:     false,
		}
		return view
	})
	win := window.AnyWindowHandle
	divTestDraw(cx, win)

	focused := func() FocusID {
		var id FocusID
		divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
			if h, ok := window.Focused(cx); ok {
				id = h.id
				h.Release()
			}
		})
		return id
	}

	divTestUpdateWindow(cx, win, func(window *Window, cx *App) { window.Focus(view.outside1, cx) })
	divTestDraw(cx, win)

	view.open = true
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) { window.Refresh() })
	divTestDraw(cx, win)
	divTestDraw(cx, win)
	if got := focused(); got != view.modal1.id {
		t.Fatalf("while present focus = %v, want modal1 %v", got, view.modal1.id)
	}

	view.open = false
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) { window.Refresh() })
	divTestDraw(cx, win)
	cx.dispatcher.AdvanceClock(40 * time.Millisecond)
	divTestUpdateWindow(cx, win, func(window *Window, _ *App) { window.Refresh() })
	divTestDraw(cx, win)

	if got := focused(); got != view.outside1.id {
		t.Fatalf("during exit focus = %v, want restored outside1 %v", got, view.outside1.id)
	}
	divTestKeyDown(cx, win, "tab")
	divTestDraw(cx, win)
	if got := focused(); got != view.outside2.id {
		t.Fatalf("tab during exit = %v, want outside2 %v", got, view.outside2.id)
	}
}

func TestFocusTrap_AriaModalFlag(t *testing.T) {
	on := a11y.NewNode(a11y.RoleDialog)
	NewDiv().ID("dialog-on").AriaModal(true).Interactivity().writeA11yInfo(&on)
	if !on.IsModal() {
		t.Fatal("AriaModal(true) did not set modal flag")
	}

	off := a11y.NewNode(a11y.RoleDialog)
	NewDiv().ID("dialog-off").AriaModal(false).Interactivity().writeA11yInfo(&off)
	if off.IsModal() {
		t.Fatal("AriaModal(false) set modal flag")
	}
}

type focusTrapCachedModal struct {
	a, b    FocusHandle
	renders int
}

func (v *focusTrapCachedModal) Drop(*App) {
	v.a.Release()
	v.b.Release()
}

func (v *focusTrapCachedModal) Render(*Window, *Context[focusTrapCachedModal]) IntoElement {
	v.renders++
	return NewDiv().SizeFull().FocusTrap().
		Child(NewDiv().H(Px(20)).TrackFocus(v.a)).
		Child(NewDiv().H(Px(20)).TrackFocus(v.b))
}

type focusTrapCachedRoot struct {
	outside FocusHandle
	modal   Entity[focusTrapCachedModal]
	counter Entity[revealCounter]
}

func (r *focusTrapCachedRoot) Drop(*App) {
	r.outside.Release()
	r.modal.Release()
	r.counter.Release()
}

func (r *focusTrapCachedRoot) Render(*Window, *Context[focusTrapCachedRoot]) IntoElement {
	var modalStyle, counterStyle StyleRefinement
	divTestStyled(&modalStyle).W(Px(200))
	divTestStyled(&modalStyle).H(Px(100))
	divTestStyled(&counterStyle).H(Px(10))
	return NewDiv().Size(Px(300)).Flex().FlexCol().
		Child(NewDiv().H(Px(20)).TrackFocus(r.outside)).
		Child(r.counter.Clone().Cached(counterStyle)).
		Child(r.modal.Clone().Cached(modalStyle))
}

func TestFocusTrap_SurvivesCachedViewReplay(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		root, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapCachedRoot]) *focusTrapCachedRoot {
			return &focusTrapCachedRoot{
				outside: cx.FocusHandle().WithTabStop(true),
				modal: cx.New(func(cx *Context[focusTrapCachedModal]) *focusTrapCachedModal {
					return &focusTrapCachedModal{
						a: cx.FocusHandle().WithTabStop(true),
						b: cx.FocusHandle().WithTabStop(true),
					}
				}),
				counter: cx.New(func(*Context[revealCounter]) *revealCounter { return &revealCounter{} }),
			}
		})
		defer root.Release()
		cx.RunUntilParked()

		var modal Entity[focusTrapCachedModal]
		rendersBefore := 0
		var idA, idB FocusID
		cx.Update(func(_ *Window, cx *App) {
			modal = root.Read(cx).modal.Clone()
			rendersBefore = modal.Read(cx).renders
			idA, idB = modal.Read(cx).a.id, modal.Read(cx).b.id
			root.Read(cx).counter.Update(cx, func(c *revealCounter, cx *Context[revealCounter]) {
				c.n++
				cx.Notify()
			})
		})
		defer modal.Release()
		cx.RunUntilParked()

		if got := cx.UpdateR(func(_ *Window, cx *App) int { return modal.Read(cx).renders }); got != rendersBefore {
			t.Fatalf("modal re-rendered (%d -> %d) instead of reusing cached paint", rendersBefore, got)
		}

		var got []FocusID
		for range 3 {
			cx.SimulateKeystrokes("tab")
			got = append(got, cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			}))
		}
		want := []FocusID{idA, idB, idA}
		if !slices.Equal(got, want) {
			t.Fatalf("tab sequence after cached replay = %v, want %v", got, want)
		}
	})
}

func TestTabStop_ResumeAndPauseMultiRangeTrap(t *testing.T) {
	var focusMap testFocusHandles
	var tabMap tabStopMap

	outside := focusMap.handle(true, 0)
	dialog1 := focusMap.handle(true, 0)
	dialog2 := focusMap.handle(true, 0)
	between := focusMap.handle(true, 0)
	popover1 := focusMap.handle(true, 0)
	popover2 := focusMap.handle(true, 0)

	tabMap.insert(&outside)
	trapID := tabMap.beginTrap()
	tabMap.insert(&dialog1)
	tabMap.insert(&dialog2)
	tabMap.endTrap()
	tabMap.insert(&between)

	tabMap.resumeTrap(trapID)
	tabMap.insert(&popover1)
	tabMap.insert(&popover2)
	tabMap.pauseTrap()

	check := func(label string, got Option[FocusID], want FocusID) {
		t.Helper()
		if got != Some(want) {
			t.Fatalf("%s: got %v, want %v", label, got, want)
		}
	}

	check("next from outside", nextID(&tabMap, Some(outside.id)), dialog1.id)
	check("next dialog1->dialog2", nextID(&tabMap, Some(dialog1.id)), dialog2.id)
	check("next dialog2->popover1", nextID(&tabMap, Some(dialog2.id)), popover1.id)
	check("next popover1->popover2", nextID(&tabMap, Some(popover1.id)), popover2.id)
	check("next wrap popover2->dialog1", nextID(&tabMap, Some(popover2.id)), dialog1.id)

	check("prev wrap dialog1->popover2", prevID(&tabMap, Some(dialog1.id)), popover2.id)
	check("prev popover2->popover1", prevID(&tabMap, Some(popover2.id)), popover1.id)
	check("prev popover1->dialog2", prevID(&tabMap, Some(popover1.id)), dialog2.id)
	check("prev dialog2->dialog1", prevID(&tabMap, Some(dialog2.id)), dialog1.id)

	if !tabMap.containsInTrap(popover1.id, trapID) {
		t.Fatal("containsInTrap(popover1) = false, want true")
	}
	if tabMap.containsInTrap(between.id, trapID) {
		t.Fatal("containsInTrap(between) = true, want false")
	}
}

type focusTrapDeferredOverlayView struct {
	outside1    FocusHandle
	outside2    FocusHandle
	dialog1     FocusHandle
	dialog2     FocusHandle
	popover1    FocusHandle
	popover2    FocusHandle
	submenu1    FocusHandle
	submenu2    FocusHandle
	nestedTrap1 FocusHandle
	nestedTrap2 FocusHandle
	showSubmenu bool
	showNested  bool
}

func (v *focusTrapDeferredOverlayView) Drop(*App) {
	v.outside1.Release()
	v.outside2.Release()
	v.dialog1.Release()
	v.dialog2.Release()
	v.popover1.Release()
	v.popover2.Release()
	v.submenu1.Release()
	v.submenu2.Release()
	v.nestedTrap1.Release()
	v.nestedTrap2.Release()
}

func (v *focusTrapDeferredOverlayView) Render(*Window, *Context[focusTrapDeferredOverlayView]) IntoElement {
	popover := NewDiv().
		Child(NewDiv().H(Px(20)).TrackFocus(v.popover1)).
		Child(NewDiv().H(Px(20)).TrackFocus(v.popover2))
	if v.showSubmenu {
		popover = popover.Child(NewDeferred(
			NewDiv().
				Child(NewDiv().H(Px(20)).TrackFocus(v.submenu1)).
				Child(NewDiv().H(Px(20)).TrackFocus(v.submenu2)),
		))
	}

	dialog := NewDiv().FocusTrap().
		Child(NewDiv().H(Px(20)).TrackFocus(v.dialog1)).
		Child(NewDeferred(popover)).
		Child(NewDiv().H(Px(20)).TrackFocus(v.dialog2))
	if v.showNested {
		dialog = dialog.Child(NewDeferred(
			NewDiv().FocusTrap().
				Child(NewDiv().H(Px(20)).TrackFocus(v.nestedTrap1)).
				Child(NewDiv().H(Px(20)).TrackFocus(v.nestedTrap2)),
		))
	}

	return NewDiv().SizeFull().
		Child(NewDiv().H(Px(20)).TrackFocus(v.outside1)).
		Child(dialog).
		Child(NewDiv().H(Px(20)).TrackFocus(v.outside2))
}

func TestFocusTrap_DeferredPopoverAndCascadingSubmenu(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapDeferredOverlayView]) *focusTrapDeferredOverlayView {
			return &focusTrapDeferredOverlayView{
				outside1:    cx.FocusHandle().WithTabStop(true),
				outside2:    cx.FocusHandle().WithTabStop(true),
				dialog1:     cx.FocusHandle().WithTabStop(true),
				dialog2:     cx.FocusHandle().WithTabStop(true),
				popover1:    cx.FocusHandle().WithTabStop(true),
				popover2:    cx.FocusHandle().WithTabStop(true),
				submenu1:    cx.FocusHandle().WithTabStop(true),
				submenu2:    cx.FocusHandle().WithTabStop(true),
				nestedTrap1: cx.FocusHandle().WithTabStop(true),
				nestedTrap2: cx.FocusHandle().WithTabStop(true),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		ids := cx.UpdateR(func(_ *Window, cx *App) struct {
			d1, d2, p1, p2, s1, s2, n1, n2 FocusID
		} {
			r := view.Read(cx)
			return struct{ d1, d2, p1, p2, s1, s2, n1, n2 FocusID }{
				r.dialog1.id, r.dialog2.id,
				r.popover1.id, r.popover2.id,
				r.submenu1.id, r.submenu2.id,
				r.nestedTrap1.id, r.nestedTrap2.id,
			}
		})

		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).outside1, cx) })
		cx.RunUntilParked()

		var forward []FocusID
		for range 5 {
			cx.SimulateKeystrokes("tab")
			forward = append(forward, focused())
		}
		wantForward := []FocusID{ids.d1, ids.d2, ids.p1, ids.p2, ids.d1}
		if !slices.Equal(forward, wantForward) {
			t.Fatalf("forward tab across dialog + deferred popover = %v, want %v", forward, wantForward)
		}

		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).popover1, cx) })
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.p2 {
			t.Fatalf("tab from popover1 = %v, want popover2 %v", got, ids.p2)
		}
		cx.SimulateKeystrokes("shift-tab")
		if got := focused(); got != ids.p1 {
			t.Fatalf("shift-tab from popover2 = %v, want popover1 %v", got, ids.p1)
		}
		cx.SimulateKeystrokes("shift-tab")
		if got := focused(); got != ids.d2 {
			t.Fatalf("shift-tab from popover1 = %v, want dialog2 %v", got, ids.d2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapDeferredOverlayView, cx *Context[focusTrapDeferredOverlayView]) {
				v.showSubmenu = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).popover2, cx) })
		cx.RunUntilParked()

		var cascade []FocusID
		for range 3 {
			cx.SimulateKeystrokes("tab")
			cascade = append(cascade, focused())
		}
		wantCascade := []FocusID{ids.s1, ids.s2, ids.d1}
		if !slices.Equal(cascade, wantCascade) {
			t.Fatalf("tab across cascading deferred submenu = %v, want %v", cascade, wantCascade)
		}

		cx.SimulateKeystrokes("shift-tab")
		if got := focused(); got != ids.s2 {
			t.Fatalf("shift-tab wrap into cascading submenu = %v, want submenu2 %v", got, ids.s2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapDeferredOverlayView, cx *Context[focusTrapDeferredOverlayView]) {
				v.showNested = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		var nested []FocusID
		for range 3 {
			cx.SimulateKeystrokes("tab")
			nested = append(nested, focused())
		}
		wantNested := []FocusID{ids.n1, ids.n2, ids.n1}
		if !slices.Equal(nested, wantNested) {
			t.Fatalf("tab with nested deferred modal trap = %v, want %v", nested, wantNested)
		}
	})
}

type focusTrapAutoFocusDeferredView struct {
	outside   FocusHandle
	inline1   FocusHandle
	deferred1 FocusHandle
	deferred2 FocusHandle
	hasInline bool
	active    bool
}

func (v *focusTrapAutoFocusDeferredView) Drop(*App) {
	v.outside.Release()
	v.inline1.Release()
	v.deferred1.Release()
	v.deferred2.Release()
}

func (v *focusTrapAutoFocusDeferredView) Render(*Window, *Context[focusTrapAutoFocusDeferredView]) IntoElement {
	dialog := NewDiv().
		ID("dialog").
		FocusTrapOptions(FocusTrapOptions{
			Active:    v.active,
			AutoFocus: true,
		})
	if v.hasInline {
		dialog = dialog.Child(NewDiv().ID("inline1").H(Px(20)).TrackFocus(v.inline1))
	}
	dialog = dialog.Child(NewDeferred(
		NewDiv().
			Child(NewDiv().ID("def1").H(Px(20)).TrackFocus(v.deferred1)).
			Child(NewDiv().ID("def2").H(Px(20)).TrackFocus(v.deferred2)),
	))
	return NewDiv().SizeFull().
		Child(NewDiv().ID("outside").H(Px(20)).TrackFocus(v.outside)).
		Child(dialog)
}

func TestFocusTrap_AutoFocusPreservesAndFallsBackToDeferred(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapAutoFocusDeferredView]) *focusTrapAutoFocusDeferredView {
			return &focusTrapAutoFocusDeferredView{
				outside:   cx.FocusHandle().WithTabStop(true),
				inline1:   cx.FocusHandle().WithTabStop(true),
				deferred1: cx.FocusHandle().WithTabStop(true),
				deferred2: cx.FocusHandle().WithTabStop(true),
				hasInline: false,
				active:    false,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		ids := cx.UpdateR(func(_ *Window, cx *App) struct{ outside, inline1, def1, def2 FocusID } {
			r := view.Read(cx)
			return struct{ outside, inline1, def1, def2 FocusID }{r.outside.id, r.inline1.id, r.deferred1.id, r.deferred2.id}
		})

		cx.Update(func(window *Window, cx *App) { window.Focus(view.Read(cx).outside, cx) })
		cx.RunUntilParked()

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapAutoFocusDeferredView, cx *Context[focusTrapAutoFocusDeferredView]) {
				v.active = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		if got := focused(); got != ids.def1 {
			t.Fatalf("auto-focus with only deferred tab stops = %v, want deferred1 %v", got, ids.def1)
		}

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.def2 {
			t.Fatalf("tab between deferred tab stops = %v, want deferred2 %v", got, ids.def2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapAutoFocusDeferredView, cx *Context[focusTrapAutoFocusDeferredView]) {
				v.active = false
				v.hasInline = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		cx.Update(func(window *Window, cx *App) {
			window.Focus(view.Read(cx).deferred2, cx)
			view.Update(cx, func(v *focusTrapAutoFocusDeferredView, cx *Context[focusTrapAutoFocusDeferredView]) {
				v.active = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		if got := focused(); got != ids.def2 {
			t.Fatalf("auto-focus overrode focus already in deferred overlay: got %v, want deferred2 %v", got, ids.def2)
		}
	})
}

type focusTrapCachedDeferredModal struct {
	a, b, pop1, pop2 FocusHandle
	renders          int
}

func (v *focusTrapCachedDeferredModal) Drop(*App) {
	v.a.Release()
	v.b.Release()
	v.pop1.Release()
	v.pop2.Release()
}

func (v *focusTrapCachedDeferredModal) Render(*Window, *Context[focusTrapCachedDeferredModal]) IntoElement {
	v.renders++
	return NewDiv().SizeFull().FocusTrap().
		Child(NewDiv().H(Px(20)).TrackFocus(v.a)).
		Child(NewDeferred(
			NewDiv().
				Child(NewDiv().H(Px(20)).TrackFocus(v.pop1)).
				Child(NewDiv().H(Px(20)).TrackFocus(v.pop2)),
		)).
		Child(NewDiv().H(Px(20)).TrackFocus(v.b))
}

type focusTrapCachedDeferredRoot struct {
	outside FocusHandle
	modal   Entity[focusTrapCachedDeferredModal]
	counter Entity[revealCounter]
}

func (r *focusTrapCachedDeferredRoot) Drop(*App) {
	r.outside.Release()
	r.modal.Release()
	r.counter.Release()
}

func (r *focusTrapCachedDeferredRoot) Render(*Window, *Context[focusTrapCachedDeferredRoot]) IntoElement {
	var modalStyle, counterStyle StyleRefinement
	divTestStyled(&modalStyle).W(Px(200))
	divTestStyled(&modalStyle).H(Px(100))
	divTestStyled(&counterStyle).H(Px(10))
	return NewDiv().Size(Px(300)).Flex().FlexCol().
		Child(NewDiv().H(Px(20)).TrackFocus(r.outside)).
		Child(r.counter.Clone().Cached(counterStyle)).
		Child(r.modal.Clone().Cached(modalStyle))
}

func TestFocusTrap_DeferredOverlaySurvivesCachedViewReplay(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		root, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapCachedDeferredRoot]) *focusTrapCachedDeferredRoot {
			return &focusTrapCachedDeferredRoot{
				outside: cx.FocusHandle().WithTabStop(true),
				modal: cx.New(func(cx *Context[focusTrapCachedDeferredModal]) *focusTrapCachedDeferredModal {
					return &focusTrapCachedDeferredModal{
						a:    cx.FocusHandle().WithTabStop(true),
						b:    cx.FocusHandle().WithTabStop(true),
						pop1: cx.FocusHandle().WithTabStop(true),
						pop2: cx.FocusHandle().WithTabStop(true),
					}
				}),
				counter: cx.New(func(*Context[revealCounter]) *revealCounter { return &revealCounter{} }),
			}
		})
		defer root.Release()
		cx.RunUntilParked()

		var modal Entity[focusTrapCachedDeferredModal]
		var idA, idB, idPop1, idPop2 FocusID
		rendersBefore := 0
		cx.Update(func(_ *Window, cx *App) {
			modal = root.Read(cx).modal.Clone()
			rendersBefore = modal.Read(cx).renders
			m := modal.Read(cx)
			idA, idB, idPop1, idPop2 = m.a.id, m.b.id, m.pop1.id, m.pop2.id
		})
		defer modal.Release()

		for pass := range 2 {
			cx.Update(func(_ *Window, cx *App) {
				root.Read(cx).counter.Update(cx, func(c *revealCounter, cx *Context[revealCounter]) {
					c.n++
					cx.Notify()
				})
			})
			cx.RunUntilParked()

			if got := cx.UpdateR(func(_ *Window, cx *App) int { return modal.Read(cx).renders }); got != rendersBefore {
				t.Fatalf("pass %d: modal re-rendered (%d -> %d) instead of reusing cached paint", pass, rendersBefore, got)
			}
		}

		var got []FocusID
		for range 5 {
			cx.SimulateKeystrokes("tab")
			got = append(got, cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			}))
		}
		want := []FocusID{idA, idB, idPop1, idPop2, idA}
		if !slices.Equal(got, want) {
			t.Fatalf("tab sequence after cached replay = %v, want %v", got, want)
		}

		cx.SimulateKeystrokes("shift-tab")
		if gotPrev := cx.UpdateR(func(window *Window, cx *App) FocusID {
			h, ok := window.Focused(cx)
			if !ok {
				return 0
			}
			defer h.Release()
			return h.id
		}); gotPrev != idPop2 {
			t.Fatalf("shift-tab wrap after cached replay = %v, want pop2 %v", gotPrev, idPop2)
		}
	})
}

type focusTrapInertDeferredView struct {
	outside  FocusHandle
	dialog1  FocusHandle
	inertDef FocusHandle
}

func (v *focusTrapInertDeferredView) Drop(*App) {
	v.outside.Release()
	v.dialog1.Release()
	v.inertDef.Release()
}

type inertTestWrapper struct {
	child AnyElement
}

func (e *inertTestWrapper) ElementID() (ElementID, bool)    { return ElementID{}, false }
func (e *inertTestWrapper) SourceLocation() *SourceLocation { return nil }
func (e *inertTestWrapper) RequestLayout(_ *GlobalElementID, _ *InspectorElementID, window *Window, cx *App) (LayoutID, struct{}) {
	return e.child.RequestLayout(window, cx), struct{}{}
}
func (e *inertTestWrapper) Prepaint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *struct{}, window *Window, cx *App) struct{} {
	return window.withInert(true, func(window *Window) struct{} {
		e.child.Prepaint(window, cx)
		return struct{}{}
	})
}
func (e *inertTestWrapper) Paint(_ *GlobalElementID, _ *InspectorElementID, _ Bounds[Pixels], _ *struct{}, _ *struct{}, window *Window, cx *App) {
	window.withInert(true, func(window *Window) struct{} {
		e.child.Paint(window, cx)
		return struct{}{}
	})
}
func (e *inertTestWrapper) IntoAnyElement() AnyElement {
	return NewAnyElement[struct{}, struct{}](e)
}

func (v *focusTrapInertDeferredView) Render(*Window, *Context[focusTrapInertDeferredView]) IntoElement {
	return NewDiv().SizeFull().
		Child(NewDiv().H(Px(20)).TrackFocus(v.outside)).
		Child(NewDiv().FocusTrap().
			Child(NewDiv().H(Px(20)).TrackFocus(v.dialog1)).
			Child(&inertTestWrapper{
				child: NewDeferred(
					NewDiv().FocusTrap().
						Child(NewDiv().H(Px(20)).TrackFocus(v.inertDef)),
				).IntoAnyElement(),
			}))
}

func TestFocusTrap_InertDeferredOverlayIgnored(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapInertDeferredView]) *focusTrapInertDeferredView {
			return &focusTrapInertDeferredView{
				outside:  cx.FocusHandle().WithTabStop(true),
				dialog1:  cx.FocusHandle().WithTabStop(true),
				inertDef: cx.FocusHandle().WithTabStop(true),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		dialog1ID := cx.UpdateR(func(_ *Window, cx *App) FocusID { return view.Read(cx).dialog1.id })

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != dialog1ID {
			t.Fatalf("first tab = %v, want dialog1 %v", got, dialog1ID)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != dialog1ID {
			t.Fatalf("second tab reached inert deferred overlay: got %v, want dialog1 %v", got, dialog1ID)
		}
	})
}

type hiddenFocusAndTrapView struct {
	outside1    FocusHandle
	hiddenStop  FocusHandle
	invisStop   FocusHandle
	outside2    FocusHandle
	modal1      FocusHandle
	modal2      FocusHandle
	trapHidden  bool
	trapMounted bool
}

func (v *hiddenFocusAndTrapView) Drop(*App) {
	v.outside1.Release()
	v.hiddenStop.Release()
	v.invisStop.Release()
	v.outside2.Release()
	v.modal1.Release()
	v.modal2.Release()
}

func (v *hiddenFocusAndTrapView) Render(*Window, *Context[hiddenFocusAndTrapView]) IntoElement {
	root := NewDiv().SizeFull().
		Child(NewDiv().ID("outside1").H(Px(20)).TrackFocus(v.outside1)).
		Child(NewDiv().ID("hidden-stop").H(Px(20)).Hidden().TrackFocus(v.hiddenStop)).
		Child(NewDiv().ID("invis-stop").H(Px(20)).Invisible().TrackFocus(v.invisStop)).
		Child(NewDiv().ID("outside2").H(Px(20)).TrackFocus(v.outside2))

	if v.trapMounted {
		trap := NewDiv().
			ID("display-none-trap").
			FocusTrapOptions(FocusTrapOptions{
				Active:       true,
				AutoFocus:    true,
				RestoreFocus: true,
			}).
			Child(NewDiv().ID("modal1").H(Px(20)).TrackFocus(v.modal1)).
			Child(NewDiv().ID("modal2").H(Px(20)).TrackFocus(v.modal2))
		if v.trapHidden {
			trap = trap.Hidden()
		}
		root = root.Child(trap)
	}
	return root
}

func TestFocusTrap_DisplayNoneSkipsTabStopsAutoFocusAndRestoresFocus(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[hiddenFocusAndTrapView]) *hiddenFocusAndTrapView {
			return &hiddenFocusAndTrapView{
				outside1:    cx.FocusHandle().WithTabStop(true),
				hiddenStop:  cx.FocusHandle().WithTabStop(true),
				invisStop:   cx.FocusHandle().WithTabStop(true),
				outside2:    cx.FocusHandle().WithTabStop(true),
				modal1:      cx.FocusHandle().WithTabStop(true),
				modal2:      cx.FocusHandle().WithTabStop(true),
				trapMounted: true,
				trapHidden:  true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		focused := func() FocusID {
			return cx.UpdateR(func(window *Window, cx *App) FocusID {
				h, ok := window.Focused(cx)
				if !ok {
					return 0
				}
				defer h.Release()
				return h.id
			})
		}

		ids := cx.UpdateR(func(_ *Window, cx *App) struct{ o1, hidden, invis, o2, m1, m2 FocusID } {
			r := view.Read(cx)
			return struct{ o1, hidden, invis, o2, m1, m2 FocusID }{
				r.outside1.id, r.hiddenStop.id, r.invisStop.id, r.outside2.id, r.modal1.id, r.modal2.id,
			}
		})

		if got := focused(); got == ids.m1 || got == ids.m2 {
			t.Fatalf("DisplayNone focus trap triggered auto-focus: focused = %v", got)
		}

		cx.Update(func(window *Window, cx *App) {
			if _, ok := window.renderedFrame.tabStops.byID[ids.hidden]; ok {
				t.Fatalf("DisplayNone div present in tabStops")
			}
			if _, ok := window.renderedFrame.tabStops.byID[ids.invis]; ok {
				t.Fatalf("VisibilityHidden div present in tabStops")
			}
			window.Focus(view.Read(cx).outside1, cx)
		})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.o2 {
			t.Fatalf("tab from outside1 = %v, want outside2 %v", got, ids.o2)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *hiddenFocusAndTrapView, cx *Context[hiddenFocusAndTrapView]) {
				v.trapHidden = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.m1 {
			t.Fatalf("after showing trap focus = %v, want modal1 %v", got, ids.m1)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.m2 {
			t.Fatalf("tab inside visible trap = %v, want modal2 %v", got, ids.m2)
		}
		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.m1 {
			t.Fatalf("tab wrap inside visible trap = %v, want modal1 %v", got, ids.m1)
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *hiddenFocusAndTrapView, cx *Context[hiddenFocusAndTrapView]) {
				v.trapHidden = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := focused(); got != ids.o2 {
			t.Fatalf("after hiding trap with DisplayNone focus = %v, want restored outside2 %v", got, ids.o2)
		}

		cx.SimulateKeystrokes("tab")
		if got := focused(); got != ids.o1 {
			t.Fatalf("tab after hiding trap = %v, want outside1 %v", got, ids.o1)
		}
	})
}
