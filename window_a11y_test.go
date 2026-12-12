package gpui

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
			// Warmup two frames so double-buffered slices and maps are allocated.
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

	// Frame 1: push a button with provenance metadata and focus it.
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

	// Validate top-level field order and rendered_at timestamp format.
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

	// Start Frame 2 and push different nodes, but do NOT call endFrame yet.
	// DebugA11yTreeJSON called mid-frame must still return Frame 1 intact.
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

	// Finish Frame 2 and verify JSON now reflects Frame 2 without Frame 1's stale data.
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

	// Frame 3 reuses Frame 1's double-buffered slice and nodeInfo map; verify no stale data leaks.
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
		flag := new(atomic.Bool)
		flag.Store(true)
		a := newWindowA11y(flag, false, None[SharedString]())
		for range 2 {
			populateWindowA11yFrame(&a, 100)
			benchWindowA11ySink = a.endFrame(frameInfo)
		}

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
		// Only 1 alloc/run is expected: root.Children()'s defensive slice copy in repairTreeUpdate.
		// All TreeUpdate.Clone, time.Time.Format, lastNodeInfo map, and repairTreeUpdate map allocs are eliminated.
		if totalAllocs > runs {
			t.Fatalf("windowA11y.endFrame allocated %d times across %d runs after warmup (%.1f/run), want <= 1/run",
				totalAllocs, runs, float64(totalAllocs)/float64(runs))
		}
	})
}
