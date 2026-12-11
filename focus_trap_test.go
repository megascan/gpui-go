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
