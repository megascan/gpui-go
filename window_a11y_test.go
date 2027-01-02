package gpui

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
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

type a11yHiddenDivView struct {
	hiddenMode      string
	parentFocus     FocusHandle
	childFocus      FocusHandle
	syntheticCalled int
	siblingBounds   Bounds[Pixels]
}

func (v *a11yHiddenDivView) Drop(*App) {
	v.parentFocus.Release()
	v.childFocus.Release()
}

func (v *a11yHiddenDivView) Render(_ *Window, _ *Context[a11yHiddenDivView]) IntoElement {
	hiddenDiv := NewDiv().
		ID("hidden-parent").
		H(Px(50)).
		Role(a11y.RoleGroup).
		AriaLabel("hidden-parent").
		TrackFocus(v.parentFocus).
		OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, _ *App) {}).
		A11ySyntheticChildren(func(builder *A11ySubtreeBuilder) {
			v.syntheticCalled++
			node := a11y.NewNode(a11y.RoleLabel)
			node.SetLabel("synthetic-hidden")
			builder.PushChild(builder.SyntheticNodeID("syn"), node)
		}).
		Child(
			NewDiv().
				ID("hidden-child").
				H(Px(20)).
				Role(a11y.RoleButton).
				AriaLabel("hidden-child").
				TrackFocus(v.childFocus).
				OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, _ *Window, _ *App) {}),
		).
		Child(
			NewDeferred(
				NewDiv().
					ID("hidden-deferred").
					H(Px(20)).
					Role(a11y.RoleButton).
					AriaLabel("hidden-deferred"),
			),
		).
		ChildText("hidden-text")

	switch v.hiddenMode {
	case "display_none":
		hiddenDiv = hiddenDiv.Hidden()
	case "visibility_hidden":
		hiddenDiv = hiddenDiv.Invisible()
	}

	sibling := NewDiv().
		ID("visible-sibling").
		H(Px(20)).
		Role(a11y.RoleButton).
		AriaLabel("visible-sibling").
		OnBoundsChanged(func(bounds Bounds[Pixels], _ *Window, _ *App) {
			v.siblingBounds = bounds
		})

	return NewDiv().Flex().FlexCol().SizeFull().Child(hiddenDiv).Child(sibling)
}

func TestA11y_HiddenAndInvisibleDivsExcludedFromTreeAndFocus(t *testing.T) {
	for _, mode := range []string{"display_none", "visibility_hidden"} {
		t.Run(mode, func(t *testing.T) {
			cx := TestAppContextSingle()
			defer cx.Close()

			var view *a11yHiddenDivView
			winHandle := cx.AddWindow(func(_ *Window, cx *Context[a11yHiddenDivView]) *a11yHiddenDivView {
				view = &a11yHiddenDivView{
					hiddenMode:  mode,
					parentFocus: cx.FocusHandle().WithTabStop(true),
					childFocus:  cx.FocusHandle().WithTabStop(true),
				}
				return view
			})
			win := winHandle.AnyWindowHandle

			var tw *TestWindow
			divTestUpdateWindow(cx, win, func(window *Window, cx *App) {
				tw = window.platformWindow.(*TestWindow)
				tw.ActivateA11y()
				window.Focus(view.parentFocus, cx)
			})
			divTestDraw(cx, win)

			update, ok := tw.LastA11yTreeUpdate()
			if !ok {
				t.Fatal("expected a11y tree update")
			}

			var labels []string
			for _, entry := range update.Nodes {
				if entry.ID == rootNodeID {
					continue
				}
				if label, ok := entry.Node.Label(); ok {
					labels = append(labels, label)
				} else {
					labels = append(labels, entry.Node.Role().String())
				}
			}
			if len(labels) != 1 || labels[0] != "visible-sibling" {
				t.Fatalf("mode=%s: a11y nodes = %v, want only [visible-sibling]", mode, labels)
			}
			if view.syntheticCalled != 0 {
				t.Fatalf("mode=%s: synthetic children called %d times for hidden div, want 0", mode, view.syntheticCalled)
			}

			divTestUpdateWindow(cx, win, func(window *Window, _ *App) {
				if len(window.a11y.focusIDs) != 0 {
					t.Fatalf("mode=%s: focusIDs = %v, want empty", mode, window.a11y.focusIDs)
				}
				if len(window.a11y.actionListeners) != 0 {
					t.Fatalf("mode=%s: actionListeners = %v, want empty", mode, window.a11y.actionListeners)
				}
			})

			if mode == "visibility_hidden" && view.siblingBounds.Origin.Y < Px(50) {
				t.Fatalf("visibility_hidden did not preserve layout space: sibling Y = %v, want >= 50", view.siblingBounds.Origin.Y)
			}
			if mode == "display_none" && view.siblingBounds.Origin.Y != Px(0) {
				t.Fatalf("display_none occupied layout space: sibling Y = %v, want 0", view.siblingBounds.Origin.Y)
			}
		})
	}
}

type a11yBoundsTestView struct{}

func (v *a11yBoundsTestView) Render(*Window, *Context[a11yBoundsTestView]) IntoElement {
	return NewDiv()
}

func TestA11y_WindowLifecycleUpdatesBounds(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		view, visualCx := cx.AddWindowView(func(*Window, *Context[a11yBoundsTestView]) *a11yBoundsTestView {
			return &a11yBoundsTestView{}
		})
		defer view.Release()
		var testWin *TestWindow
		visualCx.Update(func(w *Window, _ *App) {
			testWin = w.platformWindow.AsTest()
		})
		if testWin == nil {
			t.Fatal("expected TestWindow")
		}

		s := testWin.lock()
		events := append([]string(nil), s.a11yEvents...)
		count := s.a11yBoundsUpdateCount
		testWin.unlock()
		if len(events) < 2 || !slices.Equal(events[:2], []string{"init", "bounds"}) {
			t.Fatalf("initial a11y events = %v, want prefix [init bounds]", events)
		}
		if count < 1 {
			t.Fatalf("initial a11yBoundsUpdateCount = %d, want >= 1", count)
		}

		testWin.SimulateResize(NewSize(Px(640), Px(480)))
		visualCx.RunUntilParked()
		s = testWin.lock()
		afterResize := s.a11yBoundsUpdateCount
		testWin.unlock()
		if afterResize <= count {
			t.Fatalf("count after resize = %d, want > %d", afterResize, count)
		}

		testWin.SimulateScaleFactorChange(2.0)
		visualCx.RunUntilParked()
		s = testWin.lock()
		afterScale := s.a11yBoundsUpdateCount
		testWin.unlock()
		if afterScale <= afterResize {
			t.Fatalf("count after scale change = %d, want > %d", afterScale, afterResize)
		}

		visualCx.Update(func(w *Window, app *App) {
			w.BoundsChanged(app)
		})
		s = testWin.lock()
		afterBoundsChanged := s.a11yBoundsUpdateCount
		testWin.unlock()
		if afterBoundsChanged <= afterScale {
			t.Fatalf("count after BoundsChanged = %d, want > %d", afterBoundsChanged, afterScale)
		}

		testWin.SimulateInsetsChange(WindowInsets{SafeArea: Edges[Pixels]{Top: Px(12), Bottom: Px(12)}})
		visualCx.RunUntilParked()
		s = testWin.lock()
		afterInsets := s.a11yBoundsUpdateCount
		testWin.unlock()
		if afterInsets <= afterBoundsChanged {
			t.Fatalf("count after insets change = %d, want > %d", afterInsets, afterBoundsChanged)
		}
	})
}

func populateWindowA11yFrame(a *windowA11y, nodeCount int) {
	a.beginFrame()
	childCount := max(nodeCount-1, 0)
	for i := range childCount {
		id := a11y.NodeID(i + 1)
		n := a11y.NewNode(a11y.RoleButton)
		n.SetLabel("item")
		a.nodes.pushLeaf(id, n)
		if gpuiutil.DebugAssertions {
			a.nodes.recordNodeInfo(id, nodeDebugInfo{
				view:      Some("BenchView"),
				elementID: Some("item"),
			})
		}
	}
	if childCount > 0 {
		a.setFocusable(a11y.NodeID(1), FocusID(1))
		a.setFocus(a11y.NodeID(1))
	}
}

var benchWindowA11ySink a11y.TreeUpdate

func BenchmarkWindowA11yEndFrame(b *testing.B) {
	frameInfo := frameDebugInfo{
		viewportSize: Size[Pixels]{Width: Px(1280), Height: Px(720)},
		scaleFactor:  2.0,
		tabStopCount: 10,
	}
	for _, nodeCount := range []int{100, 1000} {
		b.Run(fmt.Sprintf("nodes=%d", nodeCount), func(b *testing.B) {
			flag := new(atomic.Bool)
			flag.Store(true)
			a := newWindowA11y(flag, false, Some(SharedString("BenchWindow")))
			for range 2 {
				populateWindowA11yFrame(&a, nodeCount)
				benchWindowA11ySink = a.endFrame(frameInfo)
			}

			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				populateWindowA11yFrame(&a, nodeCount)
				b.StartTimer()
				benchWindowA11ySink = a.endFrame(frameInfo)
			}
		})
	}
}

func TestA11y_DebugA11yTreeJSONParityAndMidFrameAvailability(t *testing.T) {
	flag := new(atomic.Bool)
	flag.Store(true)
	a := newWindowA11y(flag, false, Some(SharedString("Test Window")))
	frameInfo := frameDebugInfo{
		viewportSize: Size[Pixels]{Width: Px(800), Height: Px(600)},
		scaleFactor:  2.0,
		tabStopCount: 3,
	}

	a.beginFrame()
	btnID := a11y.NodeID(10)
	btn := a11y.NewNode(a11y.RoleButton)
	btn.SetLabel("Save")
	a11yTestAssert(t, a.nodes.push(btnID, btn))
	if gpuiutil.DebugAssertions {
		a.nodes.recordNodeInfo(btnID, nodeDebugInfo{
			view:      Some("EditorView"),
			elementID: Some("save-btn"),
		})
	}
	a.setFocusable(btnID, FocusID(1))
	a.setFocus(btnID)
	a.nodes.pop()
	a.endFrame(frameInfo)

	frame1JSON, ok := a.debugTreeJSON()
	if !ok {
		t.Fatal("expected debugTreeJSON to return true after endFrame")
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(frame1JSON), &parsed); err != nil {
		t.Fatalf("invalid debug JSON: %v\n%s", err, frame1JSON)
	}
	frameObj, ok := parsed["frame"].(map[string]any)
	if !ok {
		t.Fatalf("missing frame object in JSON: %s", frame1JSON)
	}
	renderedAt, ok := frameObj["rendered_at"].(string)
	if !ok {
		t.Fatalf("missing rendered_at string in frame: %s", frame1JSON)
	}
	if _, err := time.Parse("2006-01-02T15:04:05.000-07:00", renderedAt); err != nil {
		t.Fatalf("rendered_at %q does not match expected format: %v", renderedAt, err)
	}
	if got := frameObj["frame_number"]; got != float64(1) {
		t.Fatalf("frame_number = %v, want 1", got)
	}
	if got := frameObj["window_title"]; got != "Test Window" {
		t.Fatalf("window_title = %v, want Test Window", got)
	}
	if got := frameObj["node_count"]; got != float64(2) {
		t.Fatalf("node_count = %v, want 2", got)
	}
	if got := frameObj["tab_stop_count"]; got != float64(3) {
		t.Fatalf("tab_stop_count = %v, want 3", got)
	}
	if !strings.Contains(frame1JSON, `"label": "Save"`) {
		t.Fatalf("expected button label in JSON:\n%s", frame1JSON)
	}
	if gpuiutil.DebugAssertions {
		if !strings.Contains(frame1JSON, `"element_id": "save-btn"`) || !strings.Contains(frame1JSON, `"view": "EditorView"`) {
			t.Fatalf("expected provenance metadata in debug JSON:\n%s", frame1JSON)
		}
	}

	a.beginFrame()
	otherID := a11y.NodeID(20)
	other := a11y.NewNode(a11y.RoleTextInput)
	other.SetLabel("Search")
	a11yTestAssert(t, a.nodes.push(otherID, other))
	if gpuiutil.DebugAssertions {
		a.nodes.recordNodeInfo(otherID, nodeDebugInfo{
			view:      Some("SearchView"),
			elementID: Some("search-input"),
		})
	}
	a.nodes.pop()

	midFrameJSON, ok := a.debugTreeJSON()
	if !ok {
		t.Fatal("expected mid-frame debugTreeJSON to return true")
	}
	if midFrameJSON != frame1JSON {
		t.Fatalf("mid-frame debugTreeJSON diverged from frame 1:\ngot:\n%s\nwant:\n%s", midFrameJSON, frame1JSON)
	}

	a.endFrame(frameInfo)
	frame2JSON, ok := a.debugTreeJSON()
	if !ok {
		t.Fatal("expected frame 2 debugTreeJSON to return true")
	}
	if !strings.Contains(frame2JSON, `"frame_number": 2`) || !strings.Contains(frame2JSON, `"label": "Search"`) {
		t.Fatalf("expected frame 2 data in JSON:\n%s", frame2JSON)
	}
	if strings.Contains(frame2JSON, `"label": "Save"`) || strings.Contains(frame2JSON, `"save-btn"`) {
		t.Fatalf("frame 2 JSON leaked frame 1 data:\n%s", frame2JSON)
	}
	if gpuiutil.DebugAssertions {
		if !strings.Contains(frame2JSON, `"element_id": "search-input"`) || !strings.Contains(frame2JSON, `"view": "SearchView"`) {
			t.Fatalf("expected frame 2 provenance metadata in JSON:\n%s", frame2JSON)
		}
	}

	a.beginFrame()
	thirdID := a11y.NodeID(30)
	third := a11y.NewNode(a11y.RoleCheckBox)
	third.SetLabel("Agree")
	a11yTestAssert(t, a.nodes.pushLeaf(thirdID, third))
	a.endFrame(frameInfo)
	frame3JSON, ok := a.debugTreeJSON()
	if !ok {
		t.Fatal("expected frame 3 debugTreeJSON to return true")
	}
	if !strings.Contains(frame3JSON, `"frame_number": 3`) || !strings.Contains(frame3JSON, `"label": "Agree"`) {
		t.Fatalf("expected frame 3 data in JSON:\n%s", frame3JSON)
	}
	if strings.Contains(frame3JSON, `"Save"`) || strings.Contains(frame3JSON, `"Search"`) || strings.Contains(frame3JSON, `"save-btn"`) {
		t.Fatalf("frame 3 JSON leaked prior frame data:\n%s", frame3JSON)
	}
}

func TestA11y_EndFrameZeroAllocsAfterWarmup(t *testing.T) {
	frameInfo := frameDebugInfo{
		viewportSize: Size[Pixels]{Width: Px(1280), Height: Px(720)},
		scaleFactor:  2.0,
		tabStopCount: 4,
	}

	t.Run("root-only frame zero allocs", func(t *testing.T) {
		flag := new(atomic.Bool)
		flag.Store(true)
		a := newWindowA11y(flag, false, None[SharedString]())
		for range 2 {
			a.beginFrame()
			benchWindowA11ySink = a.endFrame(frameInfo)
		}

		allocs := testing.AllocsPerRun(50, func() {
			a.beginFrame()
			benchWindowA11ySink = a.endFrame(frameInfo)
		})
		if allocs != 0 {
			t.Fatalf("root-only beginFrame+endFrame allocated %.1f times/op after warmup, want 0", allocs)
		}
	})

	t.Run("100-node frame zero map/clone/format allocs", func(t *testing.T) {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
		defer debug.SetGCPercent(debug.SetGCPercent(-1))
		flag := new(atomic.Bool)
		flag.Store(true)
		a := newWindowA11y(flag, false, None[SharedString]())
		for range 2 {
			populateWindowA11yFrame(&a, 100)
			benchWindowA11ySink = a.endFrame(frameInfo)
		}
		runtime.GC()

		var before, after runtime.MemStats
		var totalAllocs uint64
		const runs = 20
		for range runs {
			populateWindowA11yFrame(&a, 100)
			runtime.ReadMemStats(&before)
			benchWindowA11ySink = a.endFrame(frameInfo)
			runtime.ReadMemStats(&after)
			totalAllocs += after.Mallocs - before.Mallocs
		}
		if totalAllocs > 4*runs {
			t.Fatalf("windowA11y.endFrame allocated %d times across %d runs after warmup (%.1f/run), want <= 4/run",
				totalAllocs, runs, float64(totalAllocs)/float64(runs))
		}
	})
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
	genericImg.interactivity.ensureExtra().overrideRole = Some(a11y.RoleGenericContainer)
	if role, ok := genericImg.A11yRole(); ok || role != 0 {
		t.Fatalf("generic-container Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	genericSvg := NewSvg()
	genericSvg.ID("generic").AriaLabel("Ignored")
	genericSvg.interactivity.ensureExtra().overrideRole = Some(a11y.RoleGenericContainer)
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

func a11yTestFindNodeByID(update a11y.TreeUpdate, id a11y.NodeID) (a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.ID == id {
			return entry.Node, true
		}
	}
	return a11y.Node{}, false
}

func TestA11y_ResolveAuthorIDRelationsForwardBackwardMissingAndDuplicate(t *testing.T) {
	builder := a11yTestNewBuilder()

	backID := a11y.NodeID(10)
	backNode := a11y.NewNode(a11y.RoleLabel)
	backNode.SetAuthorID("back-label")
	a11yTestAssert(t, builder.push(backID, backNode))
	builder.pop()

	ctrlID := a11y.NodeID(20)
	ctrlNode := a11y.NewNode(a11y.RoleTextInput)
	a11yTestAssert(t, builder.push(ctrlID, ctrlNode))
	builder.recordPendingRelations(a11yPendingRelations{
		nodeID:       ctrlID,
		labelledBy:   []SharedString{"back-label", "missing-id", "back-label"},
		describedBy:  []SharedString{"fwd-desc", "dup-id"},
		controls:     []SharedString{"fwd-panel"},
		owns:         []SharedString{"fwd-menu"},
		errorMessage: Some(SharedString("fwd-err")),
	})
	builder.pop()

	fwdDescID := a11y.NodeID(30)
	fwdDescNode := a11y.NewNode(a11y.RoleLabel)
	fwdDescNode.SetAuthorID("fwd-desc")
	a11yTestAssert(t, builder.push(fwdDescID, fwdDescNode))
	builder.pop()

	dupFirstID := a11y.NodeID(31)
	dupFirstNode := a11y.NewNode(a11y.RoleLabel)
	dupFirstNode.SetAuthorID("dup-id")
	a11yTestAssert(t, builder.push(dupFirstID, dupFirstNode))
	builder.pop()

	dupSecondID := a11y.NodeID(32)
	dupSecondNode := a11y.NewNode(a11y.RoleLabel)
	dupSecondNode.SetAuthorID("dup-id")
	a11yTestAssert(t, builder.push(dupSecondID, dupSecondNode))
	builder.pop()

	fwdPanelID := a11y.NodeID(40)
	fwdPanelNode := a11y.NewNode(a11y.RoleGroup)
	fwdPanelNode.SetAuthorID("fwd-panel")
	a11yTestAssert(t, builder.push(fwdPanelID, fwdPanelNode))
	builder.pop()

	fwdMenuID := a11y.NodeID(50)
	fwdMenuNode := a11y.NewNode(a11y.RoleMenu)
	fwdMenuNode.SetAuthorID("fwd-menu")
	a11yTestAssert(t, builder.push(fwdMenuID, fwdMenuNode))
	builder.pop()

	fwdErrID := a11y.NodeID(60)
	fwdErrNode := a11y.NewNode(a11y.RoleAlert)
	fwdErrNode.SetAuthorID("fwd-err")
	a11yTestAssert(t, builder.push(fwdErrID, fwdErrNode))
	builder.pop()

	update := builder.finalize()
	got, found := a11yTestFindNodeByID(update, ctrlID)
	if !found {
		t.Fatal("missing control node")
	}
	if !slices.Equal(got.LabelledBy(), []a11y.NodeID{backID}) {
		t.Fatalf("LabelledBy = %v, want [%v]", got.LabelledBy(), backID)
	}
	if !slices.Equal(got.DescribedBy(), []a11y.NodeID{fwdDescID, dupFirstID}) {
		t.Fatalf("DescribedBy = %v, want [%v %v]", got.DescribedBy(), fwdDescID, dupFirstID)
	}
	if !slices.Equal(got.Controls(), []a11y.NodeID{fwdPanelID}) {
		t.Fatalf("Controls = %v, want [%v]", got.Controls(), fwdPanelID)
	}
	if !slices.Equal(got.Owns(), []a11y.NodeID{fwdMenuID}) {
		t.Fatalf("Owns = %v, want [%v]", got.Owns(), fwdMenuID)
	}
	if errID, ok := got.ErrorMessage(); !ok || errID != fwdErrID {
		t.Fatalf("ErrorMessage = (%v, %v), want (%v, true)", errID, ok, fwdErrID)
	}
}

func TestA11y_TooltipLinkAppendsAndDeduplicatesDescribedBy(t *testing.T) {
	builder := a11yTestNewBuilder()

	descID := a11y.NodeID(10)
	descNode := a11y.NewNode(a11y.RoleLabel)
	descNode.SetAuthorID("desc")
	a11yTestAssert(t, builder.push(descID, descNode))
	builder.pop()

	triggerID := a11y.NodeID(20)
	a11yTestAssert(t, builder.push(triggerID, a11y.NewNode(a11y.RoleButton)))
	builder.recordPendingRelations(a11yPendingRelations{
		nodeID:      triggerID,
		describedBy: []SharedString{"desc"},
	})
	builder.pop()

	tipID := a11y.NodeID(30)
	a11yTestAssert(t, builder.push(tipID, a11y.NewNode(a11y.RoleTooltip)))
	builder.pop()

	builder.recordTooltipLink(triggerID, tipID)
	builder.recordTooltipLink(triggerID, tipID)

	update := builder.finalize()
	got, found := a11yTestFindNodeByID(update, triggerID)
	if !found {
		t.Fatal("missing trigger node")
	}
	if !slices.Equal(got.DescribedBy(), []a11y.NodeID{descID, tipID}) {
		t.Fatalf("DescribedBy = %v, want [%v %v]", got.DescribedBy(), descID, tipID)
	}
}

func TestA11y_RepairTreeUpdateStripsDanglingRelationIDs(t *testing.T) {
	validID := a11y.NodeID(2)
	missingID := a11y.NodeID(999)

	src := a11y.NewNode(a11y.RoleButton)
	src.SetDescribedBy([]a11y.NodeID{validID, missingID})
	src.SetLabelledBy([]a11y.NodeID{missingID})
	src.SetControls([]a11y.NodeID{missingID, validID})
	src.SetOwns([]a11y.NodeID{missingID})
	src.SetErrorMessage(missingID)

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, validID})

	repaired := repairTreeUpdate(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: rootNodeID, Node: root},
			{ID: 1, Node: src},
			{ID: validID, Node: a11y.NewNode(a11y.RoleLabel)},
		},
		Tree:   Some(a11y.NewTree(rootNodeID)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}, nil)

	got, found := a11yTestFindNodeByID(repaired, 1)
	if !found {
		t.Fatal("missing source node")
	}
	if !slices.Equal(got.DescribedBy(), []a11y.NodeID{validID}) {
		t.Fatalf("DescribedBy = %v, want [%v]", got.DescribedBy(), validID)
	}
	if len(got.LabelledBy()) != 0 {
		t.Fatalf("LabelledBy = %v, want empty", got.LabelledBy())
	}
	if !slices.Equal(got.Controls(), []a11y.NodeID{validID}) {
		t.Fatalf("Controls = %v, want [%v]", got.Controls(), validID)
	}
	if len(got.Owns()) != 0 {
		t.Fatalf("Owns = %v, want empty", got.Owns())
	}
	if errID, ok := got.ErrorMessage(); ok {
		t.Fatalf("ErrorMessage = (%v, true), want cleared", errID)
	}
}

type a11yTestRenderView struct {
	render func(window *Window, cx *Context[a11yTestRenderView]) IntoElement
}

func (v *a11yTestRenderView) Render(window *Window, cx *Context[a11yTestRenderView]) IntoElement {
	return v.render(window, cx)
}

func a11yTestFindByAuthorID(t *testing.T, update a11y.TreeUpdate, authorID string) (a11y.NodeID, a11y.Node) {
	t.Helper()
	for _, entry := range update.Nodes {
		if id, ok := entry.Node.AuthorID(); ok && id == authorID {
			return entry.ID, entry.Node
		}
	}
	t.Fatalf("a11y node with author id %q not found in tree update", authorID)
	return 0, a11y.Node{}
}

func TestA11y_DivAriaStatesAndEnums(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("all-on").
								Role(a11y.RoleTextInput).
								AccessibilityID("all-on").
								AriaRequired(true).
								AriaInvalid(a11y.InvalidTrue).
								AriaCurrent(a11y.AriaCurrentPage).
								AriaBusy(true).
								AriaLiveAtomic(true).
								AriaSort(a11y.SortDirectionAscending),
						).
						Child(
							NewDiv().
								ID("all-off").
								Role(a11y.RoleTextInput).
								AccessibilityID("all-off").
								AriaRequired(false).
								AriaBusy(false).
								AriaLiveAtomic(false),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		_, onNode := a11yTestFindByAuthorID(t, update, "all-on")
		if !onNode.IsRequired() {
			t.Fatal("expected IsRequired() == true")
		}
		if invalid, ok := onNode.Invalid(); !ok || invalid != a11y.InvalidTrue {
			t.Fatalf("Invalid() = %v (%v), want InvalidTrue", invalid, ok)
		}
		if current, ok := onNode.AriaCurrent(); !ok || current != a11y.AriaCurrentPage {
			t.Fatalf("AriaCurrent() = %v (%v), want AriaCurrentPage", current, ok)
		}
		if !onNode.IsBusy() {
			t.Fatal("expected IsBusy() == true")
		}
		if !onNode.IsLiveAtomic() {
			t.Fatal("expected IsLiveAtomic() == true")
		}
		if sort, ok := onNode.SortDirection(); !ok || sort != a11y.SortDirectionAscending {
			t.Fatalf("SortDirection() = %v (%v), want SortDirectionAscending", sort, ok)
		}

		_, offNode := a11yTestFindByAuthorID(t, update, "all-off")
		if offNode.IsRequired() {
			t.Fatal("AriaRequired(false) should not set Required flag")
		}
		if offNode.IsBusy() {
			t.Fatal("AriaBusy(false) should not set Busy flag")
		}
		if offNode.IsLiveAtomic() {
			t.Fatal("AriaLiveAtomic(false) should not set LiveAtomic flag")
		}
	})
}

func TestA11y_DivAriaRelationshipsForwardAndBackward(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("label-before").
								Role(a11y.RoleLabel).
								AccessibilityID("email-label").
								AriaValue("Email address"),
						).
						Child(
							NewDiv().
								ID("hint-before").
								Role(a11y.RoleLabel).
								AccessibilityID("email-hint").
								AriaValue("Use your work email"),
						).
						Child(
							NewDiv().
								ID("email-input").
								Role(a11y.RoleTextInput).
								AccessibilityID("email-input").
								AriaRequired(true).
								AriaInvalid(a11y.InvalidTrue).
								AriaLabelledBy("email-label", "email-suffix").
								AriaDescribedBy("email-hint", "email-more-hint").
								AriaControls("email-suggestions", "email-preview").
								AriaErrorMessage("email-error"),
						).
						Child(
							NewDiv().
								ID("label-after").
								Role(a11y.RoleLabel).
								AccessibilityID("email-suffix").
								AriaValue("(required)"),
						).
						Child(
							NewDiv().
								ID("hint-after").
								Role(a11y.RoleLabel).
								AccessibilityID("email-more-hint").
								AriaValue("Example: ada@example.com"),
						).
						Child(
							NewDiv().
								ID("panel-after-1").
								Role(a11y.RoleListBox).
								AccessibilityID("email-suggestions"),
						).
						Child(
							NewDiv().
								ID("panel-after-2").
								Role(a11y.RoleGroup).
								AccessibilityID("email-preview"),
						).
						Child(
							NewDiv().
								ID("error-after").
								Role(a11y.RoleAlert).
								AccessibilityID("email-error").
								AriaLabel("Enter a valid email address"),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		labelBeforeID, _ := a11yTestFindByAuthorID(t, update, "email-label")
		labelAfterID, _ := a11yTestFindByAuthorID(t, update, "email-suffix")
		hintBeforeID, _ := a11yTestFindByAuthorID(t, update, "email-hint")
		hintAfterID, _ := a11yTestFindByAuthorID(t, update, "email-more-hint")
		panel1ID, _ := a11yTestFindByAuthorID(t, update, "email-suggestions")
		panel2ID, _ := a11yTestFindByAuthorID(t, update, "email-preview")
		errorID, _ := a11yTestFindByAuthorID(t, update, "email-error")
		inputID, inputNode := a11yTestFindByAuthorID(t, update, "email-input")

		wantLabelledBy := []a11y.NodeID{labelBeforeID, labelAfterID}
		if got := inputNode.LabelledBy(); !slices.Equal(got, wantLabelledBy) {
			t.Fatalf("LabelledBy() = %v, want %v", got, wantLabelledBy)
		}
		wantDescribedBy := []a11y.NodeID{hintBeforeID, hintAfterID}
		if got := inputNode.DescribedBy(); !slices.Equal(got, wantDescribedBy) {
			t.Fatalf("DescribedBy() = %v, want %v", got, wantDescribedBy)
		}
		wantControls := []a11y.NodeID{panel1ID, panel2ID}
		if got := inputNode.Controls(); !slices.Equal(got, wantControls) {
			t.Fatalf("Controls() = %v, want %v", got, wantControls)
		}
		if got, ok := inputNode.ErrorMessage(); !ok || got != errorID {
			t.Fatalf("ErrorMessage() = %v (%v), want %v", got, ok, errorID)
		}

		tree := consumer.NewTree(update, true)
		consumerNode, ok := tree.State().NodeByTreeLocalID(inputID, a11y.TreeIDRoot())
		if !ok {
			t.Fatal("input node missing from consumer tree")
		}
		if label, ok := consumerNode.Label(); !ok || label != "Email address (required)" {
			t.Fatalf("consumer Label() = %q (%v), want %q", label, ok, "Email address (required)")
		}
	})
}

func TestA11y_DivAriaUnresolvedRelationshipsAndConsumer(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("known-label").
								Role(a11y.RoleLabel).
								AccessibilityID("known-label").
								AriaValue("Username"),
						).
						Child(
							NewDiv().
								ID("field").
								Role(a11y.RoleTextInput).
								AccessibilityID("field").
								AriaLabelledBy("known-label", "missing-label").
								AriaDescribedBy("missing-desc").
								AriaControls("missing-panel").
								AriaErrorMessage("missing-error"),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		knownLabelID, _ := a11yTestFindByAuthorID(t, update, "known-label")
		fieldID, fieldNode := a11yTestFindByAuthorID(t, update, "field")

		if got := fieldNode.LabelledBy(); !slices.Equal(got, []a11y.NodeID{knownLabelID}) {
			t.Fatalf("LabelledBy() = %v, want [%v]", got, knownLabelID)
		}
		if got := fieldNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("DescribedBy() = %v, want empty", got)
		}
		if got := fieldNode.Controls(); len(got) != 0 {
			t.Fatalf("Controls() = %v, want empty", got)
		}
		if got, ok := fieldNode.ErrorMessage(); ok {
			t.Fatalf("ErrorMessage() = %v, want absent", got)
		}

		tree := consumer.NewTree(update, true)
		consumerNode, ok := tree.State().NodeByTreeLocalID(fieldID, a11y.TreeIDRoot())
		if !ok {
			t.Fatal("field node missing from consumer tree")
		}
		if label, ok := consumerNode.Label(); !ok || label != "Username" {
			t.Fatalf("consumer Label() = %q (%v), want %q", label, ok, "Username")
		}
	})
}

func TestA11y_InactiveSkipsRelationResolution(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("dup-1").
								Role(a11y.RoleLabel).
								AccessibilityID("same-id"),
						).
						Child(
							NewDiv().
								ID("dup-2").
								Role(a11y.RoleLabel).
								AccessibilityID("same-id").
								AriaLabelledBy("same-id"),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		if _, ok := cx.LastA11yTreeUpdate(); ok {
			t.Fatal("expected no a11y tree update while inactive")
		}
	})
}
