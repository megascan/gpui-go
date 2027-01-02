package gpui

import (
	"slices"
	"testing"
)

type testFocusHandles struct {
	next FocusID
}

func (f *testFocusHandles) handle(tabStop bool, tabIndex int) FocusHandle {
	f.next++
	return FocusHandle{id: f.next, TabStop: tabStop, TabIndex: tabIndex}
}

func nextID(m *tabStopMap, focused Option[FocusID]) Option[FocusID] {
	if handle, ok := m.next(focused); ok {
		return Some(handle.id)
	}
	return None[FocusID]()
}

func prevID(m *tabStopMap, focused Option[FocusID]) Option[FocusID] {
	if handle, ok := m.prev(focused); ok {
		return Some(handle.id)
	}
	return None[FocusID]()
}

func TestTabStop_TabHandles(t *testing.T) {
	var focusMap testFocusHandles
	var tabIndexMap tabStopMap

	focusHandles := []FocusHandle{
		focusMap.handle(true, 0),
		focusMap.handle(true, 1),
		focusMap.handle(true, 1),
		focusMap.handle(false, 0),
		focusMap.handle(false, 2),
		focusMap.handle(true, 0),
		focusMap.handle(true, 2),
	}

	for i := range focusHandles {
		tabIndexMap.insert(&focusHandles[i])
	}
	expected := []FocusID{focusHandles[0].id, focusHandles[5].id, focusHandles[1].id, focusHandles[2].id, focusHandles[6].id}

	prev := None[FocusID]()
	var found []FocusID
	for range expected {
		id := nextID(&tabIndexMap, prev).Unwrap()
		prev = Some(id)
		found = append(found, id)
	}
	if !slices.Equal(found, expected) {
		t.Fatalf("found = %v, want %v", found, expected)
	}

	check := func(got Option[FocusID], want FocusID) {
		t.Helper()
		if got != Some(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	check(nextID(&tabIndexMap, None[FocusID]()), expected[0])
	check(prevID(&tabIndexMap, None[FocusID]()), expected[len(expected)-1])

	for i := range expected {
		check(nextID(&tabIndexMap, Some(expected[i])), expected[(i+1)%len(expected)])
	}

	check(prevID(&tabIndexMap, None[FocusID]()), expected[4])
	for i := range expected {
		check(prevID(&tabIndexMap, Some(expected[i])), expected[(i+len(expected)-1)%len(expected)])
	}
}

func TestTabStop_TabNonStopFiltering(t *testing.T) {
	var focusMap testFocusHandles
	var tabIndexMap tabStopMap

	tabNonStop1 := focusMap.handle(false, 1)
	tabStop2 := focusMap.handle(true, 2)
	tabIndexMap.insert(&tabNonStop1)
	tabIndexMap.insert(&tabStop2)
	if got := nextID(&tabIndexMap, Some(tabNonStop1.id)); got != Some(tabStop2.id) {
		t.Fatalf("got %v", got)
	}

	tabStop0 := focusMap.handle(true, 0)
	tabNonStop0 := focusMap.handle(false, 0)
	tabIndexMap.insert(&tabStop0)
	tabIndexMap.insert(&tabNonStop0)
	if got := nextID(&tabIndexMap, Some(tabStop0.id)); got != Some(tabStop2.id) {
		t.Fatalf("got %v", got)
	}
}

type tabStopMapTest struct {
	t        *testing.T
	tabMap   tabStopMap
	focusMap testFocusHandles
	expected []tabStopExpectation
}

type tabStopExpectation struct {
	order int
	id    FocusID
}

func newTabStopMapTest(t *testing.T) *tabStopMapTest {
	return &tabStopMapTest{t: t}
}

func (m *tabStopMapTest) tabNonStop(index int) *tabStopMapTest {
	handle := m.focusMap.handle(false, index)
	m.tabMap.insert(&handle)
	return m
}

func (m *tabStopMapTest) tabStop(index int, expected int) *tabStopMapTest {
	handle := m.focusMap.handle(true, index)
	m.tabMap.insert(&handle)
	m.expected = append(m.expected, tabStopExpectation{order: expected, id: handle.id})
	slices.SortStableFunc(m.expected, func(a, b tabStopExpectation) int { return a.order - b.order })
	return m
}

func (m *tabStopMapTest) tabGroup(tabIndex int, children func(*tabStopMapTest) *tabStopMapTest) *tabStopMapTest {
	m.tabMap.beginGroup(tabIndex)
	m = children(m)
	m.tabMap.endGroup()
	return m
}

func (m *tabStopMapTest) traverseTabMap(traverse func(*tabStopMap, Option[FocusID]) Option[FocusID]) []FocusID {
	lastFocusID := None[FocusID]()
	var found []FocusID
	for range m.expected {
		id := traverse(&m.tabMap, lastFocusID).Unwrap()
		lastFocusID = Some(id)
		found = append(found, id)
	}
	return found
}

func (m *tabStopMapTest) assert() {
	t := m.t
	t.Helper()
	var expected []FocusID
	for _, e := range m.expected {
		expected = append(expected, e.id)
	}

	forwardFound := m.traverseTabMap(nextID)
	if !slices.Equal(forwardFound, expected) {
		t.Fatalf("forward = %v, want %v", forwardFound, expected)
	}

	if got := nextID(&m.tabMap, Some(forwardFound[len(forwardFound)-1])); got != Some(expected[0]) {
		t.Fatalf("overflow next = %v, want %v", got, expected[0])
	}

	reversedFound := m.traverseTabMap(prevID)
	slices.Reverse(expected)
	if !slices.Equal(reversedFound, expected) {
		t.Fatalf("reversed = %v, want %v", reversedFound, expected)
	}

	if got := prevID(&m.tabMap, Some(reversedFound[len(reversedFound)-1])); got != Some(expected[0]) {
		t.Fatalf("overflow prev = %v, want %v", got, expected[0])
	}
}

func TestTabStop_InsertAfterSorting(t *testing.T) {
	var focusMap testFocusHandles
	var tabIndexMap tabStopMap
	second := focusMap.handle(true, 1)
	first := focusMap.handle(true, 0)

	tabIndexMap.insert(&second)
	if got := nextID(&tabIndexMap, None[FocusID]()); got != Some(second.id) {
		t.Fatalf("got %v", got)
	}

	tabIndexMap.insert(&first)
	if got := nextID(&tabIndexMap, None[FocusID]()); got != Some(first.id) {
		t.Fatalf("got %v", got)
	}
	if got := nextID(&tabIndexMap, Some(first.id)); got != Some(second.id) {
		t.Fatalf("got %v", got)
	}
	if got := prevID(&tabIndexMap, Some(first.id)); got != Some(second.id) {
		t.Fatalf("got %v", got)
	}
}

func TestTabStop_WithDisabledTabStop(t *testing.T) {
	newTabStopMapTest(t).
		tabStop(0, 0).
		tabNonStop(1).
		tabStop(2, 1).
		tabStop(3, 2).
		assert()
}

func TestTabStop_WithMultipleDisabledTabStops(t *testing.T) {
	newTabStopMapTest(t).
		tabNonStop(0).
		tabStop(1, 0).
		tabNonStop(3).
		tabStop(3, 1).
		tabNonStop(4).
		assert()
}

func TestTabStop_TabGroupFunctionality(t *testing.T) {
	newTabStopMapTest(t).
		tabStop(0, 0).
		tabStop(0, 1).
		tabGroup(2, func(t *tabStopMapTest) *tabStopMapTest { return t.tabStop(0, 2).tabStop(1, 3) }).
		tabStop(3, 4).
		tabStop(4, 5).
		assert()
}

func TestTabStop_SiblingGroups(t *testing.T) {
	newTabStopMapTest(t).
		tabStop(0, 0).
		tabStop(1, 1).
		tabGroup(2, func(t *tabStopMapTest) *tabStopMapTest { return t.tabStop(0, 2).tabStop(1, 3) }).
		tabStop(3, 4).
		tabStop(4, 5).
		tabGroup(6, func(t *tabStopMapTest) *tabStopMapTest { return t.tabStop(0, 6).tabStop(1, 7) }).
		tabStop(7, 8).
		tabStop(8, 9).
		assert()
}

func TestTabStop_NestedGroup(t *testing.T) {
	newTabStopMapTest(t).
		tabStop(0, 0).
		tabStop(1, 1).
		tabGroup(2, func(t *tabStopMapTest) *tabStopMapTest {
			return t.tabGroup(0, func(t *tabStopMapTest) *tabStopMapTest { return t.tabStop(0, 2).tabStop(1, 3) }).
				tabStop(1, 4)
		}).
		tabStop(3, 5).
		tabStop(4, 6).
		assert()
}

func TestTabStop_SiblingNestedGroups(t *testing.T) {
	newTabStopMapTest(t).
		tabStop(0, 0).
		tabStop(1, 1).
		tabGroup(2, func(b *tabStopMapTest) *tabStopMapTest {
			return b.
				tabStop(0, 2).
				tabStop(2, 5).
				tabGroup(1, func(b *tabStopMapTest) *tabStopMapTest { return b.tabStop(0, 3).tabStop(1, 4) }).
				tabGroup(3, func(b *tabStopMapTest) *tabStopMapTest { return b.tabStop(0, 6).tabStop(1, 7) })
		}).
		tabStop(3, 8).
		tabStop(4, 9).
		assert()
}

func TestTabStop_SiblingNestedGroupsOutOfOrder(t *testing.T) {
	newTabStopMapTest(t).
		tabStop(9, 9).
		tabStop(8, 8).
		tabGroup(7, func(b *tabStopMapTest) *tabStopMapTest {
			return b.
				tabStop(0, 2).
				tabStop(2, 5).
				tabGroup(3, func(b *tabStopMapTest) *tabStopMapTest { return b.tabStop(1, 7).tabStop(0, 6) }).
				tabGroup(1, func(b *tabStopMapTest) *tabStopMapTest { return b.tabStop(0, 3).tabStop(1, 4) })
		}).
		tabStop(3, 0).
		tabStop(4, 1).
		assert()
}

func TestTabStop_BoundedBoundaryExit(t *testing.T) {
	var focusMap testFocusHandles
	var tabMap tabStopMap

	nonStopBefore := focusMap.handle(false, 0)
	first := focusMap.handle(true, 1)
	second := focusMap.handle(true, 2)
	nonStopAfter := focusMap.handle(false, 3)

	tabMap.insert(&nonStopBefore)
	tabMap.insert(&first)
	tabMap.insert(&second)
	tabMap.insert(&nonStopAfter)

	if h, ok, exited := tabMap.nextBounded(None[FocusID]()); !ok || exited || h.id != first.id {
		t.Fatalf("nextBounded(None) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, first.id)
	}
	if h, ok, exited := tabMap.prevBounded(None[FocusID]()); !ok || exited || h.id != second.id {
		t.Fatalf("prevBounded(None) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, second.id)
	}
	if h, ok, exited := tabMap.nextBounded(Some(first.id)); !ok || exited || h.id != second.id {
		t.Fatalf("nextBounded(first) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, second.id)
	}
	if _, ok, exited := tabMap.nextBounded(Some(second.id)); ok || !exited {
		t.Fatalf("nextBounded(second) = (ok=%v, exited=%v), want (false, true)", ok, exited)
	}
	if _, ok, exited := tabMap.nextBounded(Some(nonStopAfter.id)); ok || !exited {
		t.Fatalf("nextBounded(nonStopAfter) = (ok=%v, exited=%v), want (false, true)", ok, exited)
	}
	if h, ok, exited := tabMap.prevBounded(Some(second.id)); !ok || exited || h.id != first.id {
		t.Fatalf("prevBounded(second) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, first.id)
	}
	if _, ok, exited := tabMap.prevBounded(Some(first.id)); ok || !exited {
		t.Fatalf("prevBounded(first) = (ok=%v, exited=%v), want (false, true)", ok, exited)
	}
	if _, ok, exited := tabMap.prevBounded(Some(nonStopBefore.id)); ok || !exited {
		t.Fatalf("prevBounded(nonStopBefore) = (ok=%v, exited=%v), want (false, true)", ok, exited)
	}

	if h, ok := tabMap.next(Some(second.id)); !ok || h.id != first.id {
		t.Fatalf("desktop cyclic next(second) = (%v, %v), want (%v, true)", h.id, ok, first.id)
	}
	if h, ok := tabMap.prev(Some(first.id)); !ok || h.id != second.id {
		t.Fatalf("desktop cyclic prev(first) = (%v, %v), want (%v, true)", h.id, ok, second.id)
	}

	var singleMap tabStopMap
	only := focusMap.handle(true, 0)
	singleMap.insert(&only)
	if _, ok, exited := singleMap.nextBounded(Some(only.id)); ok || !exited {
		t.Fatalf("single nextBounded(only) = (ok=%v, exited=%v), want (false, true)", ok, exited)
	}
	if _, ok, exited := singleMap.prevBounded(Some(only.id)); ok || !exited {
		t.Fatalf("single prevBounded(only) = (ok=%v, exited=%v), want (false, true)", ok, exited)
	}

	var emptyMap tabStopMap
	nonStopOnly := focusMap.handle(false, 0)
	emptyMap.insert(&nonStopOnly)
	if _, ok, exited := emptyMap.nextBounded(Some(nonStopOnly.id)); ok || exited {
		t.Fatalf("non-tab-stop only nextBounded = (ok=%v, exited=%v), want (false, false)", ok, exited)
	}
	if _, ok, exited := emptyMap.prevBounded(Some(nonStopOnly.id)); ok || exited {
		t.Fatalf("non-tab-stop only prevBounded = (ok=%v, exited=%v), want (false, false)", ok, exited)
	}
}

func TestTabStop_BoundedModalTrapWrapsCyclically(t *testing.T) {
	var focusMap testFocusHandles
	var tabMap tabStopMap

	outside := focusMap.handle(true, 0)
	trapFirst := focusMap.handle(true, 0)
	trapLast := focusMap.handle(true, 1)

	tabMap.insert(&outside)
	tabMap.beginTrap()
	tabMap.insert(&trapFirst)
	tabMap.insert(&trapLast)
	tabMap.endTrap()

	if h, ok, exited := tabMap.nextBounded(Some(trapFirst.id)); !ok || exited || h.id != trapLast.id {
		t.Fatalf("trap nextBounded(first) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, trapLast.id)
	}
	if h, ok, exited := tabMap.nextBounded(Some(trapLast.id)); !ok || exited || h.id != trapFirst.id {
		t.Fatalf("trap nextBounded(last) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, trapFirst.id)
	}
	if h, ok, exited := tabMap.prevBounded(Some(trapFirst.id)); !ok || exited || h.id != trapLast.id {
		t.Fatalf("trap prevBounded(first) = (%v, %v, %v), want (%v, true, false)", h.id, ok, exited, trapLast.id)
	}
}

func TestTabStop_WebWindowBoundaryBlursAndPropagates(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tc.Cx().SetPlatformInfo(PlatformInfo{Os: OperatingSystemLinux, Target: PlatformTargetWeb})
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[focusTrapDivView]) *focusTrapDivView {
			return &focusTrapDivView{
				outside1: cx.FocusHandle().WithTabStop(true),
				outside2: cx.FocusHandle().WithTabStop(true),
				inside1:  cx.FocusHandle().WithTabStop(true),
				inside2:  cx.FocusHandle().WithTabStop(true),
				trapped:  false,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		ids := cx.UpdateR(func(_ *Window, cx *App) struct{ o1, i1, i2, o2 FocusID } {
			r := view.Read(cx)
			return struct{ o1, i1, i2, o2 FocusID }{r.outside1.id, r.inside1.id, r.inside2.id, r.outside2.id}
		})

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

		dispatchTab := func(shift bool) DispatchEventResult {
			mods := Modifiers{}
			if shift {
				mods = ModifiersShift()
			}
			return cx.UpdateR(func(window *Window, cx *App) DispatchEventResult {
				return window.DispatchEvent(KeyDownEvent{
					Keystroke: Keystroke{Key: "tab", Modifiers: mods},
				}, cx)
			})
		}

		res := dispatchTab(false)
		if res.Propagate || focused() != ids.o1 {
			t.Fatalf("first tab on web: propagate=%v focused=%v, want false/%v", res.Propagate, focused(), ids.o1)
		}

		res = dispatchTab(true)
		if !res.Propagate || focused() != 0 {
			t.Fatalf("shift-tab before first on web: propagate=%v focused=%v, want true/0", res.Propagate, focused())
		}

		res = dispatchTab(true)
		if res.Propagate || focused() != ids.o2 {
			t.Fatalf("shift-tab re-entry on web: propagate=%v focused=%v, want false/%v", res.Propagate, focused(), ids.o2)
		}

		res = dispatchTab(false)
		if !res.Propagate || focused() != 0 {
			t.Fatalf("tab past last on web: propagate=%v focused=%v, want true/0", res.Propagate, focused())
		}

		cx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *focusTrapDivView, cx *Context[focusTrapDivView]) {
				v.trapped = true
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		if res := dispatchTab(false); res.Propagate || focused() != ids.i1 {
			t.Fatalf("web modal tab 1: propagate=%v focused=%v, want false/%v", res.Propagate, focused(), ids.i1)
		}
		if res := dispatchTab(false); res.Propagate || focused() != ids.i2 {
			t.Fatalf("web modal tab 2: propagate=%v focused=%v, want false/%v", res.Propagate, focused(), ids.i2)
		}
		if res := dispatchTab(false); res.Propagate || focused() != ids.i1 {
			t.Fatalf("web modal tab wrap: propagate=%v focused=%v, want false/%v", res.Propagate, focused(), ids.i1)
		}
		if res := dispatchTab(true); res.Propagate || focused() != ids.i2 {
			t.Fatalf("web modal shift-tab wrap: propagate=%v focused=%v, want false/%v", res.Propagate, focused(), ids.i2)
		}
	})
}
