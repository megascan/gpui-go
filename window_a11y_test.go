package gpui

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

func a11yTestNode() a11y.Node {
	return a11y.NewNode(a11y.RoleGenericContainer)
}

func a11yTestNewBuilder() *a11yNodeBuilder {
	builder := newA11yNodeBuilder()
	builder.beginFrame(nil)
	return &builder
}

func a11yTestNewA11y() *windowA11y {
	flag := new(atomic.Bool)
	flag.Store(true)
	a := newWindowA11y(flag, false, None[SharedString]())
	a.beginFrame()
	return &a
}

func a11yTestShouldPanicInDebug(t *testing.T, expected string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if !gpuiutil.DebugAssertions {
			if r != nil {
				t.Fatalf("unexpected panic: %v", r)
			}
			return
		}
		if r == nil {
			t.Fatalf("expected a panic containing %q", expected)
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, expected) {
			t.Fatalf("panic %v does not contain %q", r, expected)
		}
	}()
	f()
}

func a11yTestAssert(t *testing.T, cond bool) {
	t.Helper()
	if !cond {
		t.Fatal("assertion failed")
	}
}

func TestA11y_AccessibilityEnabledIsIndependentOfActivation(t *testing.T) {
	for _, forceDisabled := range []bool{false, true} {
		for _, active := range []bool{false, true} {
			flag := new(atomic.Bool)
			flag.Store(active)
			a := newWindowA11y(flag, forceDisabled, None[SharedString]())
			a.syncActiveFlag()
			if a.isEnabled() != !forceDisabled {
				t.Fatalf("isEnabled = %v", a.isEnabled())
			}
			if a.isActive() != (!forceDisabled && active) {
				t.Fatalf("isActive = %v", a.isActive())
			}
		}
	}
}

func TestA11y_ActiveDescendantHonoredWhenContainerFocused(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.setActiveDescendant(item)
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != item {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantHonoredForDeepDescendant(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, group, item := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, builder.push(group, a11yTestNode()))
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.setActiveDescendant(item)
	builder.pop()
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != item {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantIgnoredWhenFocusInOtherSubtree(t *testing.T) {
	builder := a11yTestNewBuilder()
	focusedContainer, focusedLeaf := a11y.NodeID(1), a11y.NodeID(2)
	otherContainer, otherItem := a11y.NodeID(3), a11y.NodeID(4)
	a11yTestAssert(t, builder.push(focusedContainer, a11yTestNode()))
	a11yTestAssert(t, builder.push(focusedLeaf, a11yTestNode()))
	builder.setFocus(focusedLeaf)
	builder.pop()
	builder.pop()
	a11yTestAssert(t, builder.push(otherContainer, a11yTestNode()))
	a11yTestAssert(t, builder.push(otherItem, a11yTestNode()))
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != focusedLeaf {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantIgnoredWhenNothingFocused(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != rootNodeID {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_RegularFocusUsedWhenNoActiveDescendant(t *testing.T) {
	builder := a11yTestNewBuilder()
	focused := a11y.NodeID(1)
	a11yTestAssert(t, builder.push(focused, a11yTestNode()))
	builder.setFocus(focused)
	builder.pop()
	update := builder.finalize()
	if update.Focus != focused {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_FocusIsAncestorExcludesSelfAndNonAncestors(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
}

func TestA11y_MultipleActiveDescendantClaimsPanicInDebug(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "active descendant claimed by multiple nodes", func() {
		builder := a11yTestNewBuilder()
		builder.setActiveDescendant(1)
		builder.setActiveDescendant(2)
	})
}

func TestA11y_SettingFocusTwicePanicsInDebug(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "set_focus called more than once", func() {
		builder := a11yTestNewBuilder()
		builder.setFocus(1)
		builder.setFocus(2)
	})
}

func TestA11y_SetFocusWithoutSetFocusable(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "was not registered with set_focusable", func() {
		a := a11yTestNewA11y()
		node := a11y.NodeID(1)
		a11yTestAssert(t, a.nodes.push(node, a11yTestNode()))
		a.setFocus(node)
	})
}

func TestA11y_SetActiveDescendantOnFocusedNode(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "on the focused node", func() {
		a := a11yTestNewA11y()
		node := a11y.NodeID(1)
		a11yTestAssert(t, a.nodes.push(node, a11yTestNode()))
		a.setFocusable(node, FocusID(0))
		a.setFocus(node)
		a.setActiveDescendant(node)
	})
}

func TestA11y_TwoSiblingsClaimingActiveDescendant(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "active descendant claimed by multiple nodes", func() {
		a := a11yTestNewA11y()
		container, first, second := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
		a11yTestAssert(t, a.nodes.push(container, a11yTestNode()))
		a.setFocusable(container, FocusID(0))
		a.setFocus(container)
		a11yTestAssert(t, a.nodes.push(first, a11yTestNode()))
		a.setActiveDescendant(first)
		a.nodes.pop()
		a11yTestAssert(t, a.nodes.push(second, a11yTestNode()))
		a.setActiveDescendant(second)
		a.nodes.pop()
		a.nodes.pop()
	})
}

func TestA11y_ActiveDescendantInUnfocusedSubtreeKeepsRealFocus(t *testing.T) {
	a := a11yTestNewA11y()
	na, nb, nc := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
	a11yTestAssert(t, a.nodes.push(na, a11yTestNode()))
	a.setFocusable(na, FocusID(0))
	a.setFocus(na)
	a.nodes.pop()
	a11yTestAssert(t, a.nodes.push(nb, a11yTestNode()))
	a11yTestAssert(t, a.nodes.push(nc, a11yTestNode()))
	a.setActiveDescendant(nc)
	a.nodes.pop()
	a.nodes.pop()
	update := a.endFrame(frameDebugInfo{})
	if update.Focus != na {
		t.Fatalf("focus = %v", update.Focus)
	}
	if _, ok := a.debugTreeJSON(); !ok {
		t.Fatal("no debug tree captured")
	}
}

type a11yDropOrderWindow struct {
	*TestWindow
	onClose func()
}

func (w *a11yDropOrderWindow) Close() {
	if w.onClose != nil {
		w.onClose()
	}
}

type a11yCaptureLogHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *a11yCaptureLogHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return true
}

func (h *a11yCaptureLogHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	h.records = append(h.records, r.Clone())
	h.mu.Unlock()
	return nil
}

func (h *a11yCaptureLogHandler) WithAttrs(_ []slog.Attr) slog.Handler {
	return h
}

func (h *a11yCaptureLogHandler) WithGroup(_ string) slog.Handler {
	return h
}

func (h *a11yCaptureLogHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.records)
}

func TestA11y_DropClosesPlatformWindowBeforeA11yChannels(t *testing.T) {
	var order []string
	pw := &a11yDropOrderWindow{
		TestWindow: newTestWindowFromState(&testWindowState{}),
		onClose: func() {
			order = append(order, "platformWindow.Close")
		},
	}

	w := &Window{
		platformWindow: pw,
		renderedFrame:  newFrame(&dispatchTree{}),
		nextFrame:      newFrame(&dispatchTree{}),
		closeA11yChannels: func() {
			order = append(order, "closeA11yChannels")
		},
	}
	w.drop()

	expected := []string{"platformWindow.Close", "closeA11yChannels"}
	if !slices.Equal(order, expected) {
		t.Fatalf("drop order = %v, want %v", order, expected)
	}
	if w.closeA11yChannels != nil {
		t.Fatal("closeA11yChannels should be cleared after drop")
	}
}

func TestA11y_LateCallbacksAfterWindowDropAreNoOps(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		handle := windowTestAddEmpty(cx)
		var testWin *TestWindow
		var activeFlag *atomic.Bool
		windowTestMust(handle.Update(cx, func(_ *windowTestEmptyView, window *Window, _ *Context[windowTestEmptyView]) {
			testWin = window.platformWindow.AsTest()
			activeFlag = window.a11y.activeFlag
			window.RemoveWindow()
		}))
		cx.RunUntilParked()

		if activeFlag.Load() {
			t.Fatal("a11yActiveFlag should be false before late callbacks")
		}

		capture := &a11yCaptureLogHandler{}
		prevLogger := slog.Default()
		slog.SetDefault(slog.New(capture))
		defer slog.SetDefault(prevLogger)

		update, ok := testWin.ActivateA11y()
		if ok {
			t.Fatal("ActivateA11y should return ok == false after window drop")
		}
		if len(update.Nodes) != 0 || update.Tree.IsSome() {
			t.Fatalf("ActivateA11y returned non-empty update: %#v", update)
		}
		if activeFlag.Load() {
			t.Fatal("a11yActiveFlag should remain false after late ActivateA11y")
		}

		testWin.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: rootNodeID,
		})
		testWin.DeactivateA11y()

		if activeFlag.Load() {
			t.Fatal("a11yActiveFlag should remain false after late DeactivateA11y")
		}
		if n := capture.count(); n != 0 {
			t.Fatalf("expected zero log records for late callbacks, got %d", n)
		}
	})
}

func TestA11y_ConcurrentCallbacksAndTeardown(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		handle := windowTestAddEmpty(cx)
		var testWin *TestWindow
		windowTestMust(handle.Update(cx, func(_ *windowTestEmptyView, window *Window, _ *Context[windowTestEmptyView]) {
			testWin = window.platformWindow.AsTest()
		}))

		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(3)
			go func() {
				defer wg.Done()
				<-start
				for range 200 {
					_, _ = testWin.ActivateA11y()
				}
			}()
			go func() {
				defer wg.Done()
				<-start
				for range 200 {
					testWin.SimulateA11yAction(a11y.ActionRequest{
						Action:     a11y.ActionClick,
						TargetNode: rootNodeID,
					})
				}
			}()
			go func() {
				defer wg.Done()
				<-start
				for range 200 {
					testWin.DeactivateA11y()
				}
			}()
		}

		close(start)
		windowTestMust(handle.Update(cx, func(_ *windowTestEmptyView, window *Window, _ *Context[windowTestEmptyView]) {
			window.RemoveWindow()
		}))
		wg.Wait()
		cx.RunUntilParked()
	})
}

func a11yTestFindNodeByLabel(update a11y.TreeUpdate, label string) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if l, ok := entry.Node.Label(); ok && l == label {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

type a11yScrollFocusView struct {
	scroll      ScrollHandle
	btnFocus    FocusHandle
	focusClicks int
}

func (v *a11yScrollFocusView) Drop(_ *App) {
	v.btnFocus.Release()
}

func (v *a11yScrollFocusView) Render(_ *Window, cx *Context[a11yScrollFocusView]) IntoElement {
	weak := cx.WeakEntity()
	return NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Child(
			NewDiv().
				ID(ElementIDName("outside-label")).
				Role(a11y.RoleLabel).
				AriaLabel("Outside").
				H(Px(20)),
		).
		Child(
			NewDiv().
				ID(ElementIDName("scroller")).
				H(Px(100)).
				W(Px(200)).
				OverflowYScroll().
				TrackScroll(v.scroll).
				Flex().
				FlexCol().
				Child(NewDiv().H(Px(300)).FlexShrink0()).
				Child(
					NewDiv().
						ID(ElementIDName("nonfocusable-heading")).
						Role(a11y.RoleHeading).
						AriaLabel("Heading").
						H(Px(30)).
						FlexShrink0(),
				).
				Child(
					NewDiv().
						ID(ElementIDName("offscreen-btn")).
						Role(a11y.RoleButton).
						AriaLabel("OffscreenBtn").
						TrackFocus(v.btnFocus).
						H(Px(40)).
						FlexShrink0().
						OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
							_ = weak.Update(cx, func(v *a11yScrollFocusView, _ *Context[a11yScrollFocusView]) {
								v.focusClicks++
							})
						}),
				),
		)
}

func TestA11y_ActionFocusSetsKeyboardModalityAndScrollsIntoView(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[a11yScrollFocusView]) *a11yScrollFocusView {
			return &a11yScrollFocusView{
				scroll:   NewScrollHandle(),
				btnFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()
		cx.Update(func(w *Window, _ *App) { w.ActivateWindow() })
		cx.RunUntilParked()

		cx.SimulateMouseMove(NewPoint(Px(10), Px(10)), None[MouseButton](), Modifiers{})
		cx.Update(func(w *Window, _ *App) {
			if w.LastInputWasKeyboard() {
				t.Fatal("expected mouse modality after SimulateMouseMove")
			}
		})

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		btnID, _, ok := a11yTestFindNodeByLabel(update, "OffscreenBtn")
		if !ok {
			t.Fatal("OffscreenBtn missing from a11y tree")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionFocus,
			TargetNode: btnID,
			TargetTree: a11y.TreeIDRoot(),
		})

		cx.Update(func(w *Window, app *App) {
			if !w.LastInputWasKeyboard() {
				t.Fatal("expected LastInputWasKeyboard to be true after ActionFocus")
			}
			v := view.Read(app)
			if !v.btnFocus.IsFocused(w) {
				t.Fatal("expected OffscreenBtn to be focused after ActionFocus")
			}
			if v.scroll.Offset().Y >= 0 {
				t.Fatalf("expected scroll offset Y < 0 after ActionFocus, got %v", v.scroll.Offset().Y)
			}
		})
	})
}

func TestA11y_ActionScrollIntoViewRevealsFocusableAndNonFocusableNodes(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[a11yScrollFocusView]) *a11yScrollFocusView {
			return &a11yScrollFocusView{
				scroll:   NewScrollHandle(),
				btnFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}

		_, outsideNode, ok := a11yTestFindNodeByLabel(update, "Outside")
		if !ok {
			t.Fatal("Outside node missing from a11y tree")
		}
		if outsideNode.SupportsAction(a11y.ActionScrollIntoView) {
			t.Fatal("Outside node should not advertise ActionScrollIntoView")
		}

		headingID, headingNode, ok := a11yTestFindNodeByLabel(update, "Heading")
		if !ok {
			t.Fatal("Heading node missing from a11y tree")
		}
		if !headingNode.SupportsAction(a11y.ActionScrollIntoView) {
			t.Fatal("Heading node inside scroll container must advertise ActionScrollIntoView")
		}

		btnID, btnNode, ok := a11yTestFindNodeByLabel(update, "OffscreenBtn")
		if !ok {
			t.Fatal("OffscreenBtn node missing from a11y tree")
		}
		if !btnNode.SupportsAction(a11y.ActionScrollIntoView) {
			t.Fatal("OffscreenBtn node inside scroll container must advertise ActionScrollIntoView")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollIntoView,
			TargetNode: headingID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(w *Window, app *App) {
			offsetY := view.Read(app).scroll.Offset().Y
			if offsetY >= 0 {
				t.Fatalf("expected non-focusable Heading scroll offset Y < 0, got %v", offsetY)
			}
			view.Read(app).scroll.SetOffset(NewPoint(Px(0), Px(0)))
			w.Refresh()
		})
		cx.RunUntilParked()

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionScrollIntoView,
			TargetNode: btnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(_ *Window, app *App) {
			offsetY := view.Read(app).scroll.Offset().Y
			if offsetY >= 0 {
				t.Fatalf("expected focusable OffscreenBtn scroll offset Y < 0, got %v", offsetY)
			}
		})
	})
}

type a11yClickBridgeView struct {
	scroll         ScrollHandle
	clippedClicks  int
	lastEvent      ClickEvent
	occludedClicks int
	explicitOnA11y int
	explicitOnClk  int
}

func (v *a11yClickBridgeView) Render(_ *Window, cx *Context[a11yClickBridgeView]) IntoElement {
	weak := cx.WeakEntity()
	return NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Child(
			NewDiv().
				ID(ElementIDName("clip-scroller")).
				H(Px(80)).
				W(Px(200)).
				OverflowYScroll().
				TrackScroll(v.scroll).
				Flex().
				FlexCol().
				Child(NewDiv().H(Px(250)).FlexShrink0()).
				Child(
					NewDiv().
						ID(ElementIDName("clipped-div")).
						Role(a11y.RoleButton).
						AriaLabel("ClippedDiv").
						H(Px(30)).
						W(Px(100)).
						FlexShrink0().
						OnClick(func(ev *ClickEvent, _ *Window, cx *App) {
							copied := *ev
							_ = weak.Update(cx, func(v *a11yClickBridgeView, _ *Context[a11yClickBridgeView]) {
								v.clippedClicks++
								v.lastEvent = copied
							})
						}),
				),
		).
		Child(
			NewDiv().
				Relative().
				W(Px(120)).
				H(Px(40)).
				Child(
					NewDiv().
						ID(ElementIDName("occluded-div")).
						Role(a11y.RoleButton).
						AriaLabel("OccludedDiv").
						SizeFull().
						OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
							_ = weak.Update(cx, func(v *a11yClickBridgeView, _ *Context[a11yClickBridgeView]) {
								v.occludedClicks++
							})
						}),
				).
				Child(
					NewDiv().
						Absolute().
						Inset0().
						BlockMouseExceptScroll(),
				),
		).
		Child(
			NewDiv().
				ID(ElementIDName("explicit-div")).
				Role(a11y.RoleButton).
				AriaLabel("ExplicitDiv").
				W(Px(100)).
				H(Px(30)).
				OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yClickBridgeView, _ *Context[a11yClickBridgeView]) {
						v.explicitOnClk++
					})
				}).
				OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yClickBridgeView, _ *Context[a11yClickBridgeView]) {
						v.explicitOnA11y++
					})
				}),
		)
}

func TestA11y_ActionClickBridgesOnClickForClippedAndOccludedDivs(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yClickBridgeView]) *a11yClickBridgeView {
			return &a11yClickBridgeView{scroll: NewScrollHandle()}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.SimulateEvent(KeyDownEvent{Keystroke: Keystroke{Key: "tab"}})
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}

		clippedID, _, ok := a11yTestFindNodeByLabel(update, "ClippedDiv")
		if !ok {
			t.Fatal("ClippedDiv missing from a11y tree")
		}
		occludedID, _, ok := a11yTestFindNodeByLabel(update, "OccludedDiv")
		if !ok {
			t.Fatal("OccludedDiv missing from a11y tree")
		}
		explicitID, _, ok := a11yTestFindNodeByLabel(update, "ExplicitDiv")
		if !ok {
			t.Fatal("ExplicitDiv missing from a11y tree")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: clippedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: occludedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: explicitID,
			TargetTree: a11y.TreeIDRoot(),
		})

		cx.Update(func(w *Window, app *App) {
			if !w.LastInputWasKeyboard() {
				t.Fatal("expected LastInputWasKeyboard to remain true after ActionClick")
			}
			v := view.Read(app)
			if v.clippedClicks != 1 {
				t.Fatalf("clippedClicks = %d, want 1", v.clippedClicks)
			}
			if v.lastEvent.Kind != ClickEventKindKeyboard || v.lastEvent.Keyboard.Button != KeyboardButtonEnter {
				t.Fatalf("clipped click event = %+v, want Keyboard/Enter", v.lastEvent)
			}
			if v.occludedClicks != 1 {
				t.Fatalf("occludedClicks = %d, want 1", v.occludedClicks)
			}
			if v.explicitOnA11y != 1 || v.explicitOnClk != 0 {
				t.Fatalf("explicit listeners: onA11y=%d onClick=%d, want 1/0", v.explicitOnA11y, v.explicitOnClk)
			}
		})
	})
}

type a11yCustomClickableEl struct {
	id      ElementID
	label   string
	onClick func()
}

func (e *a11yCustomClickableEl) ElementID() (ElementID, bool) { return e.id, true }

func (e *a11yCustomClickableEl) SourceLocation() *SourceLocation { return nil }

func (e *a11yCustomClickableEl) A11yRole() (a11y.Role, bool) { return a11y.RoleButton, true }

func (e *a11yCustomClickableEl) WriteA11yInfo(node *a11y.Node) {
	node.SetLabel(e.label)
	node.AddAction(a11y.ActionClick)
}

func (e *a11yCustomClickableEl) RequestLayout(
	_ *GlobalElementID,
	_ *InspectorElementID,
	window *Window,
	cx *App,
) (LayoutID, struct{}) {
	style := DefaultStyle()
	style.Size = SizeOf[Length]{
		Width:  LengthDefinite(DefiniteLengthAbsolute(AbsoluteLengthPixels(Px(100)))),
		Height: LengthDefinite(DefiniteLengthAbsolute(AbsoluteLengthPixels(Px(40)))),
	}
	return window.RequestLayout(style, nil, cx), struct{}{}
}

func (e *a11yCustomClickableEl) Prepaint(
	_ *GlobalElementID,
	_ *InspectorElementID,
	bounds Bounds[Pixels],
	_ *struct{},
	window *Window,
	_ *App,
) Hitbox {
	return window.InsertHitbox(bounds, HitboxBehaviorNormal)
}

func (e *a11yCustomClickableEl) Paint(
	_ *GlobalElementID,
	_ *InspectorElementID,
	_ Bounds[Pixels],
	_ *struct{},
	hitbox *Hitbox,
	window *Window,
	_ *App,
) {
	hb := *hitbox
	onClick := e.onClick
	window.OnMouseEvent(func(_ *MouseUpEvent, phase DispatchPhase, window *Window, _ *App) {
		if phase == DispatchPhaseBubble && hb.IsHovered(window) {
			onClick()
		}
	})
}

func (e *a11yCustomClickableEl) IntoAnyElement() AnyElement {
	return NewAnyElement[struct{}, Hitbox](e)
}

type a11yCustomElementView struct {
	clicks int
}

func (v *a11yCustomElementView) Render(_ *Window, cx *Context[a11yCustomElementView]) IntoElement {
	weak := cx.WeakEntity()
	return &a11yCustomClickableEl{
		id:    ElementIDName("custom-clickable"),
		label: "CustomEl",
		onClick: func() {
			_ = weak.Update(cx.App, func(v *a11yCustomElementView, _ *Context[a11yCustomElementView]) {
				v.clicks++
			})
		},
	}
}

func TestA11y_ActionClickSyntheticFallbackRestoresModality(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yCustomElementView]) *a11yCustomElementView {
			return &a11yCustomElementView{}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.SimulateEvent(KeyDownEvent{Keystroke: Keystroke{Key: "tab"}})
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		customID, _, ok := a11yTestFindNodeByLabel(update, "CustomEl")
		if !ok {
			t.Fatal("CustomEl missing from a11y tree")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: customID,
			TargetTree: a11y.TreeIDRoot(),
		})

		cx.Update(func(w *Window, app *App) {
			if view.Read(app).clicks != 1 {
				t.Fatalf("custom element clicks = %d, want 1", view.Read(app).clicks)
			}
			if !w.LastInputWasKeyboard() {
				t.Fatal("expected LastInputWasKeyboard to be restored after synthetic fallback")
			}
		})
	})
}

func TestA11y_ImgAndSvgRoleAndInfo(t *testing.T) {
	imgSource := ImageSourceRender{Image: imgTestImage(1)}

	if role, ok := NewImg(imgSource).A11yRole(); ok || role != 0 {
		t.Fatalf("decorative Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	if role, ok := NewSvg().A11yRole(); ok || role != 0 {
		t.Fatalf("decorative Svg A11yRole = (%v, %v), want (0, false)", role, ok)
	}

	if role, ok := NewImg(imgSource).AriaLabel("").A11yRole(); ok || role != 0 {
		t.Fatalf("empty-label Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	emptySvg := NewSvg()
	emptySvg.ID("empty").AriaLabel("")
	if role, ok := emptySvg.A11yRole(); ok || role != 0 {
		t.Fatalf("empty-label Svg A11yRole = (%v, %v), want (0, false)", role, ok)
	}

	genericImg := NewImg(imgSource).AriaLabel("Ignored")
	genericImg.interactivity.overrideRole = Some(a11y.RoleGenericContainer)
	if role, ok := genericImg.A11yRole(); ok || role != 0 {
		t.Fatalf("generic-container Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	genericSvg := NewSvg()
	genericSvg.ID("generic").AriaLabel("Ignored")
	genericSvg.interactivity.overrideRole = Some(a11y.RoleGenericContainer)
	if role, ok := genericSvg.A11yRole(); ok || role != 0 {
		t.Fatalf("generic-container Svg A11yRole = (%v, %v), want (0, false)", role, ok)
	}

	if role, ok := NewImg(imgSource).AriaLabel("Status").A11yRole(); !ok || role != a11y.RoleImage {
		t.Fatalf("labeled Img A11yRole = (%v, %v), want (RoleImage, true)", role, ok)
	}
	labeledSvg := NewSvg()
	labeledSvg.ID("labeled").AriaLabel("Status")
	if role, ok := labeledSvg.A11yRole(); !ok || role != a11y.RoleImage {
		t.Fatalf("labeled Svg A11yRole = (%v, %v), want (RoleImage, true)", role, ok)
	}

	if role, ok := NewImg(imgSource).Role(a11y.RoleButton).AriaLabel("Close").A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("button Img A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}
	buttonSvg := NewSvg()
	buttonSvg.ID("btn").Role(a11y.RoleButton).AriaLabel("Close")
	if role, ok := buttonSvg.A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("button Svg A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}
	if role, ok := NewImg(imgSource).Role(a11y.RoleButton).A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("unlabeled button Img A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}
	unlabeledBtnSvg := NewSvg()
	unlabeledBtnSvg.ID("unlabeled-btn").Role(a11y.RoleButton)
	if role, ok := unlabeledBtnSvg.A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("unlabeled button Svg A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}

	img := NewImg(imgSource).AriaLabel("Photo").AriaDescription("Profile picture").AriaDisabled(true)
	imgNode := a11y.NewNode(a11y.RoleImage)
	img.WriteA11yInfo(&imgNode)
	if label, ok := imgNode.Label(); !ok || label != "Photo" {
		t.Fatalf("img label = %q (%v)", label, ok)
	}
	if desc, ok := imgNode.Description(); !ok || desc != "Profile picture" {
		t.Fatalf("img description = %q (%v)", desc, ok)
	}
	if !imgNode.IsDisabled() {
		t.Fatal("img disabled not written")
	}

	svg := NewSvg()
	svg.ID("info").AriaLabel("Icon").AriaDescription("Warning icon").AriaDisabled(true)
	svgNode := a11y.NewNode(a11y.RoleImage)
	svg.WriteA11yInfo(&svgNode)
	if label, ok := svgNode.Label(); !ok || label != "Icon" {
		t.Fatalf("svg label = %q (%v)", label, ok)
	}
	if desc, ok := svgNode.Description(); !ok || desc != "Warning icon" {
		t.Fatalf("svg description = %q (%v)", desc, ok)
	}
	if !svgNode.IsDisabled() {
		t.Fatal("svg disabled not written")
	}
}

type a11yGraphicsTestView struct {
	img             *RenderImage
	imgFocus        FocusHandle
	svgFocus        FocusHandle
	labeledSvgFocus FocusHandle
	imgClicks       int
	svgClicks       int
}

func (v *a11yGraphicsTestView) Drop(_ *App) {
	v.imgFocus.Release()
	v.svgFocus.Release()
	v.labeledSvgFocus.Release()
}

func (v *a11yGraphicsTestView) Render(_ *Window, cx *Context[a11yGraphicsTestView]) IntoElement {
	imgSrc := ImageSourceRender{Image: v.img}
	return NewDiv().
		Child(NewImg(imgSrc).ID("labeled-img").AriaLabel("Status")).
		Child(NewSvg().Data(svgTestSquareSvg).Size(Px(16)).TextColor(Red()).ID("labeled-svg").AriaLabel("Status Icon").TrackFocus(v.labeledSvgFocus)).
		Child(
			NewImg(imgSrc).
				ID("btn-img").
				Role(a11y.RoleButton).
				AriaLabel("Close Image").
				TrackFocus(v.imgFocus).
				OnClick(cx.Listener(func(this *a11yGraphicsTestView, _ *ClickEvent, _ *Window, _ *Context[a11yGraphicsTestView]) {
					this.imgClicks++
				})),
		).
		Child(
			NewSvg().
				Data(svgTestSquareSvg).
				Size(Px(16)).
				TextColor(Red()).
				ID("btn-svg").
				Role(a11y.RoleButton).
				AriaLabel("Close SVG").
				TrackFocus(v.svgFocus).
				OnClick(cx.Listener(func(this *a11yGraphicsTestView, _ *ClickEvent, _ *Window, _ *Context[a11yGraphicsTestView]) {
					this.svgClicks++
				})),
		).
		Child(NewImg(imgSrc).ID("decorative-img")).
		Child(NewImg(imgSrc).ID("empty-label-img").AriaLabel("")).
		Child(NewSvg().Data(svgTestSquareSvg).Size(Px(16)).TextColor(Red()).ID("decorative-svg")).
		Child(NewSvg().Data(svgTestSquareSvg).Size(Px(16)).TextColor(Red()).ID("empty-label-svg").AriaLabel("")).
		Child(NewImg(imgSrc).AriaLabel("NoID Img"))
}

func TestA11y_ImgAndSvgTreeNodes(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, cx *Context[a11yGraphicsTestView]) *a11yGraphicsTestView {
			return &a11yGraphicsTestView{
				img:             imgTestImage(1),
				imgFocus:        cx.FocusHandle(),
				svgFocus:        cx.FocusHandle(),
				labeledSvgFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		if len(update.Nodes) != 5 {
			t.Fatalf("node count = %d, want 5", len(update.Nodes))
		}

		for _, tc := range []struct {
			label string
			role  a11y.Role
		}{
			{"Status", a11y.RoleImage},
			{"Status Icon", a11y.RoleImage},
			{"Close Image", a11y.RoleButton},
			{"Close SVG", a11y.RoleButton},
		} {
			_, node, found := a11yTestFindNodeByLabel(update, tc.label)
			if !found {
				t.Fatalf("missing node %q", tc.label)
			}
			if node.Role() != tc.role {
				t.Fatalf("%q role = %v, want %v", tc.label, node.Role(), tc.role)
			}
		}

		if _, _, found := a11yTestFindNodeByLabel(update, "NoID Img"); found {
			t.Fatal("unexpected node NoID Img in a11y tree")
		}

		imgBtnID, imgBtn, _ := a11yTestFindNodeByLabel(update, "Close Image")
		if !imgBtn.SupportsAction(a11y.ActionClick) || !imgBtn.SupportsAction(a11y.ActionFocus) {
			t.Fatal("interactive Img missing ActionClick or ActionFocus")
		}
		svgBtnID, svgBtn, _ := a11yTestFindNodeByLabel(update, "Close SVG")
		if !svgBtn.SupportsAction(a11y.ActionClick) || !svgBtn.SupportsAction(a11y.ActionFocus) {
			t.Fatal("interactive Svg missing ActionClick or ActionFocus")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: imgBtnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: svgBtnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()

		clicks := view.ReadWith(tcx, func(v *a11yGraphicsTestView, _ *App) [2]int {
			return [2]int{v.imgClicks, v.svgClicks}
		})
		if clicks != [2]int{1, 1} {
			t.Fatalf("clicks = %v, want [1 1]", clicks)
		}
	})
}

func TestA11y_FocusedImgAndSvg(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, cx *Context[a11yGraphicsTestView]) *a11yGraphicsTestView {
			return &a11yGraphicsTestView{
				img:             imgTestImage(1),
				imgFocus:        cx.FocusHandle(),
				svgFocus:        cx.FocusHandle(),
				labeledSvgFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()

		cx.Update(func(window *Window, cx *App) {
			window.ActivateWindow()
			imgFocus := view.Read(cx).imgFocus
			window.Focus(imgFocus, cx)
		})
		cx.ActivateA11y()

		checkFocused := func(label string) {
			t.Helper()
			update, ok := cx.LastA11yTreeUpdate()
			if !ok {
				t.Fatalf("missing a11y tree update for %q", label)
			}
			nodeID, _, found := a11yTestFindNodeByLabel(update, label)
			if !found {
				t.Fatalf("missing %q node", label)
			}
			if update.Focus != nodeID {
				t.Fatalf("update.Focus for %q = %v, want %v", label, update.Focus, nodeID)
			}
			cx.Update(func(window *Window, _ *App) {
				if window.a11y.lastFocusWithoutNode.IsSome() {
					t.Fatalf("unexpected noteFocusWithoutNode for focused %q: %v", label, window.a11y.lastFocusWithoutNode)
				}
			})
		}

		checkFocused("Close Image")

		cx.Update(func(window *Window, cx *App) {
			svgFocus := view.Read(cx).svgFocus
			window.Focus(svgFocus, cx)
		})
		cx.Refresh()
		checkFocused("Close SVG")

		cx.Update(func(window *Window, cx *App) {
			labeledSvgFocus := view.Read(cx).labeledSvgFocus
			window.Focus(labeledSvgFocus, cx)
		})
		cx.Refresh()
		checkFocused("Status Icon")
	})
}

type a11yImgFallbackView struct{}

func (v *a11yImgFallbackView) Render(_ *Window, _ *Context[a11yImgFallbackView]) IntoElement {
	failingSource := ImageSourceCustom{
		Load: func(_ *Window, _ *App) (*RenderImage, bool, error) {
			return nil, true, &ImageCacheError{Kind: ImageCacheErrorKindOther}
		},
	}
	return NewDiv().Child(
		NewImg(failingSource).
			WithFallback(func() AnyElement {
				return NewDiv().ID("fallback").Role(a11y.RoleLabel).AriaLabel("Fallback Text").IntoAnyElement()
			}).
			ID("failing-img").
			AriaLabel("Avatar"),
	)
}

func TestA11y_ImgReplacementNestsUnderImgNode(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, _ *Context[a11yImgFallbackView]) *a11yImgFallbackView {
			return &a11yImgFallbackView{}
		})
		defer view.Release()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		_, imgNode, found := a11yTestFindNodeByLabel(update, "Avatar")
		if !found {
			t.Fatal("missing Avatar node")
		}
		if imgNode.Role() != a11y.RoleImage {
			t.Fatalf("Avatar role = %v, want RoleImage", imgNode.Role())
		}
		fallbackID, _, found := a11yTestFindNodeByLabel(update, "Fallback Text")
		if !found {
			t.Fatal("missing Fallback Text node")
		}
		children := imgNode.Children()
		if len(children) != 1 || children[0] != fallbackID {
			t.Fatalf("Avatar children = %v, want [%v]", children, fallbackID)
		}
	})
}
