//go:build windows

package windows

import (
	"slices"
	"sync"
	"testing"
	"time"
	"unsafe"
	"weak"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/win/com"
)

type recordingHandler struct {
	requests []a11y.ActionRequest
}

func (h *recordingHandler) DoAction(request a11y.ActionRequest) {
	h.requests = append(h.requests, request)
}

func testUpdate() a11y.TreeUpdate {
	window := a11y.NewNode(a11y.RoleWindow)
	window.SetLabel("Window")
	window.SetChildren([]a11y.NodeID{1, 2})
	button := a11y.NewNode(a11y.RoleButton)
	button.SetLabel("OK")
	button.SetBounds(a11y.Rect{X0: 10, Y0: 20, X1: 110, Y1: 50})
	button.AddAction(a11y.ActionClick)
	check := a11y.NewNode(a11y.RoleCheckBox)
	check.SetLabel("Check")
	check.SetToggled(a11y.ToggledTrue)
	check.AddAction(a11y.ActionClick)
	tree := a11y.NewTree(0)
	tree.ToolkitName = gpuiutil.Some("gpui")
	return a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: button},
			{ID: 2, Node: check},
		},
		Tree:   gpuiutil.Some(tree),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}
}

func testContext(handler *recordingHandler) *Context {
	return newContext(WindowHandle{}, consumer.NewTree(testUpdate(), true), handler, false)
}

func nodeByLocalID(t *testing.T, context *Context, local a11y.NodeID) consumer.Node {
	t.Helper()
	tree, unlock := context.readTree()
	defer unlock()
	n, ok := tree.State().NodeByTreeLocalID(local, a11y.TreeIDRoot())
	if !ok {
		t.Fatalf("node %d missing", local)
	}
	return n
}

func TestNode_PlatformNodeVtablesBuild(t *testing.T) {
	vtables := platformNodeVtables()
	if len(vtables) != platformNodeWindow+1 {
		t.Fatalf("got %d vtables", len(vtables))
	}
}

func TestNode_ControlTypeCoversEveryRole(t *testing.T) {
	for role := a11y.Role(0); role <= a11y.RoleTerminal; role++ {
		n := a11y.NewNode(role)
		tree := consumer.NewTree(a11y.TreeUpdate{
			Nodes:  []a11y.NodeEntry{{ID: 0, Node: n}},
			Tree:   gpuiutil.Some(a11y.NewTree(0)),
			TreeID: a11y.TreeIDRoot(),
			Focus:  0,
		}, false)
		root := tree.State().Root()
		w := nodeWrapper{node: &root}
		got := w.controlType()
		if role == a11y.RoleButton && got != i32Value(uiaButtonControlTypeID) {
			t.Fatalf("Button mapped to %d", got)
		}
	}
}

func TestNode_PropertiesAndPatterns(t *testing.T) {
	handler := &recordingHandler{}
	context := testContext(handler)
	defer context.Release()
	button := nodeByLocalID(t, context, 1)
	var buf []uint16
	w := nodeWrapper{node: &button, stringBuffer: &buf}
	if got := w.name(); got != (optString{value: "OK", ok: true}) {
		t.Fatalf("name %+v", got)
	}
	if got := w.ariaRole(); got != (optString{value: "button", ok: true}) {
		t.Fatalf("aria role %+v", got)
	}
	if !w.isInvokePatternSupported() {
		t.Fatal("button should support Invoke")
	}
	check := nodeByLocalID(t, context, 2)
	cw := nodeWrapper{node: &check, stringBuffer: &buf}
	if !cw.isTogglePatternSupported() || cw.toggleState() != toggleStateOn {
		t.Fatal("checkbox toggle state")
	}
}

func TestNode_InvokeSendsClick(t *testing.T) {
	handler := &recordingHandler{}
	context := testContext(handler)
	defer context.Release()
	id := nodeByLocalID(t, context, 1).ID()
	object := context.getOrCreatePlatformNode(id)
	defer object.Release()
	p := platformNodeOf(object.Interface(platformNodeSimple))
	if p == nil {
		t.Fatal("no platform node behind the interface")
	}
	if err := p.invoke(); err != nil {
		t.Fatal(err)
	}
	if len(handler.requests) != 1 || handler.requests[0].Action != a11y.ActionClick || handler.requests[0].TargetNode != 1 {
		t.Fatalf("requests %+v", handler.requests)
	}
	context.isPlaceholder.Store(true)
	if err := p.invoke(); err != elementNotEnabled() {
		t.Fatalf("placeholder invoke returned %v", err)
	}
}

func TestNode_ReleasedContextIsNotAvailable(t *testing.T) {
	context := testContext(&recordingHandler{})
	id := nodeByLocalID(t, context, 1).ID()
	object := context.getOrCreatePlatformNode(id)
	defer object.Release()
	p := platformNodeOf(object.Interface(platformNodeSimple))
	context.Release()
	if err := p.invoke(); err != elementNotAvailable() {
		t.Fatalf("got %v", err)
	}
}

func TestNode_RuntimeIDFromNodeID(t *testing.T) {
	context := testContext(&recordingHandler{})
	defer context.Release()
	id := nodeByLocalID(t, context, 1).ID()
	hi, lo := id.ToU128()
	got := runtimeIDFromNodeID(id)
	want := [runtimeIDSize]int32{uiaAppendRuntimeID, int32(uint32(hi >> 32)), int32(uint32(hi)), int32(uint32(lo >> 32)), int32(uint32(lo))}
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNode_PlatformNodeReferenceCounting(t *testing.T) {
	update := testUpdate()
	update.Nodes[1].Node.SetControls([]a11y.NodeID{2})
	context := newContext(WindowHandle{}, consumer.NewTree(update, true), &recordingHandler{}, false)
	defer context.Release()
	buttonID := nodeByLocalID(t, context, 1).ID()
	checkID := nodeByLocalID(t, context, 2).ID()

	a := context.getOrCreatePlatformNode(buttonID)
	b := context.getOrCreatePlatformNode(buttonID)
	if a != b || a.RefCount() != 3 {
		t.Fatalf("refcount %d after two lookups", a.RefCount())
	}
	a.Release()
	b.Release()
	if a.RefCount() != 1 {
		t.Fatalf("refcount %d held by the map", a.RefCount())
	}

	var queue []queuedEvent
	enqueuePropertyChange(&queue, a.Interface(platformNodeSimple), uiaNamePropertyID, variantEmpty(), variantFromI32(1))
	if a.RefCount() != 2 {
		t.Fatalf("refcount %d with a queued event", a.RefCount())
	}
	for _, e := range queue {
		e.release()
	}
	if a.RefCount() != 1 {
		t.Fatalf("refcount %d after the event is released", a.RefCount())
	}

	p := platformNodeOf(a.Interface(platformNodeSimple))
	v, err := p.getPropertyValue(uiaControllerForPropertyID)
	if err != nil {
		t.Fatal(err)
	}
	check := context.getOrCreatePlatformNode(checkID)
	if check.RefCount() != 3 {
		t.Fatalf("controlled refcount %d while the VARIANT holds it", check.RefCount())
	}
	com.VariantClear(&v)
	check.Release()
	if check.RefCount() != 1 {
		t.Fatalf("controlled refcount %d after VariantClear", check.RefCount())
	}

	iface := a.Interface(platformNodeSimple)
	context.removePlatformNode(buttonID)
	if com.ObjectOf(iface) != nil {
		t.Fatal("removed platform node is still alive")
	}
	context.Release()
	if com.ObjectOf(check.Interface(platformNodeSimple)) != nil {
		t.Fatal("Release left a platform node alive")
	}
}

func controlsTestUpdate(controls []a11y.NodeID) a11y.TreeUpdate {
	window := a11y.NewNode(a11y.RoleWindow)
	window.SetLabel("Window")
	window.SetChildren([]a11y.NodeID{1, 2, 3, 4, 5, 6})

	controller := a11y.NewNode(a11y.RoleButton)
	controller.SetLabel("Controller")
	if len(controls) > 0 {
		controller.SetControls(controls)
	}

	target2 := a11y.NewNode(a11y.RoleCheckBox)
	target2.SetLabel("Target 2")

	target3 := a11y.NewNode(a11y.RoleCheckBox)
	target3.SetLabel("Target 3")

	target4 := a11y.NewNode(a11y.RoleCheckBox)
	target4.SetLabel("Target 4")

	hiddenTarget := a11y.NewNode(a11y.RoleCheckBox)
	hiddenTarget.SetLabel("Hidden Target")
	hiddenTarget.SetHidden()

	genericTarget := a11y.NewNode(a11y.RoleGenericContainer)

	tree := a11y.NewTree(0)
	tree.ToolkitName = gpuiutil.Some("gpui")
	return a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: controller},
			{ID: 2, Node: target2},
			{ID: 3, Node: target3},
			{ID: 4, Node: target4},
			{ID: 5, Node: hiddenTarget},
			{ID: 6, Node: genericTarget},
		},
		Tree:   gpuiutil.Some(tree),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}
}

func variantControlledNodeIDs(t *testing.T, v *com.VARIANT) []consumer.NodeID {
	t.Helper()
	if v.VT == com.VT_EMPTY {
		return nil
	}
	if v.VT != com.VT_ARRAY|com.VT_UNKNOWN {
		t.Fatalf("unexpected VARIANT type %#x, want VT_ARRAY|VT_UNKNOWN", v.VT)
	}
	sa := v.Array()
	if sa == nil {
		t.Fatal("nil SAFEARRAY in VT_ARRAY|VT_UNKNOWN VARIANT")
	}
	lower, err := com.SafeArrayGetLBound(sa, 1)
	if err != nil {
		t.Fatalf("SafeArrayGetLBound: %v", err)
	}
	upper, err := com.SafeArrayGetUBound(sa, 1)
	if err != nil {
		t.Fatalf("SafeArrayGetUBound: %v", err)
	}
	ids := make([]consumer.NodeID, 0, upper-lower+1)
	for i := lower; i <= upper; i++ {
		var unk *com.IUnknown
		if err := com.SafeArrayGetElement(sa, i, unsafe.Pointer(&unk)); err != nil {
			t.Fatalf("SafeArrayGetElement(%d): %v", i, err)
		}
		if unk == nil {
			t.Fatalf("nil element at index %d", i)
		}
		p := platformNodeOf(unk)
		if p == nil {
			unk.Release()
			t.Fatalf("element %d is not a platformNode", i)
		}
		ids = append(ids, p.nodeID)
		unk.Release()
	}
	return ids
}

func TestNode_EnqueueSimplePropertyChanges_Controls(t *testing.T) {
	allTargetLocalIDs := []a11y.NodeID{2, 3, 4, 5, 6}

	tests := []struct {
		name        string
		oldControls []a11y.NodeID
		newControls []a11y.NodeID
		wantEvent   bool
		wantTargets []a11y.NodeID
	}{
		{
			name:        "0-to-N growth",
			oldControls: nil,
			newControls: []a11y.NodeID{2, 3},
			wantEvent:   true,
			wantTargets: []a11y.NodeID{2, 3},
		},
		{
			name:        "1-to-N growth",
			oldControls: []a11y.NodeID{2},
			newControls: []a11y.NodeID{2, 3, 4},
			wantEvent:   true,
			wantTargets: []a11y.NodeID{2, 3, 4},
		},
		{
			name:        "shrinking to non-empty",
			oldControls: []a11y.NodeID{2, 3, 4},
			newControls: []a11y.NodeID{2},
			wantEvent:   true,
			wantTargets: []a11y.NodeID{2},
		},
		{
			name:        "shrinking to empty",
			oldControls: []a11y.NodeID{2, 3},
			newControls: nil,
			wantEvent:   true,
			wantTargets: nil,
		},
		{
			name:        "same-length replacement",
			oldControls: []a11y.NodeID{2, 3},
			newControls: []a11y.NodeID{2, 4},
			wantEvent:   true,
			wantTargets: []a11y.NodeID{2, 4},
		},
		{
			name:        "same-length reorder",
			oldControls: []a11y.NodeID{2, 3},
			newControls: []a11y.NodeID{3, 2},
			wantEvent:   true,
			wantTargets: []a11y.NodeID{3, 2},
		},
		{
			name:        "unchanged empty",
			oldControls: nil,
			newControls: nil,
			wantEvent:   false,
		},
		{
			name:        "unchanged non-empty",
			oldControls: []a11y.NodeID{2, 3},
			newControls: []a11y.NodeID{2, 3},
			wantEvent:   false,
		},
		{
			name:        "filtered nodes skipped on growth",
			oldControls: nil,
			newControls: []a11y.NodeID{5, 2, 6, 3},
			wantEvent:   true,
			wantTargets: []a11y.NodeID{2, 3},
		},
		{
			name:        "filtered nodes do not trigger spurious change",
			oldControls: []a11y.NodeID{2},
			newControls: []a11y.NodeID{5, 2, 6},
			wantEvent:   false,
		},
		{
			name:        "shrinking to only filtered nodes emits empty variant",
			oldControls: []a11y.NodeID{2, 5},
			newControls: []a11y.NodeID{6},
			wantEvent:   true,
			wantTargets: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			oldTree := consumer.NewTree(controlsTestUpdate(tc.oldControls), true)
			newTree := consumer.NewTree(controlsTestUpdate(tc.newControls), true)
			context := newContext(WindowHandle{}, newTree, &recordingHandler{}, false)
			defer context.Release()

			oldNode, ok := oldTree.State().NodeByTreeLocalID(1, a11y.TreeIDRoot())
			if !ok {
				t.Fatal("old controller node missing")
			}
			newNode := nodeByLocalID(t, context, 1)

			controllerObj := context.getOrCreatePlatformNode(newNode.ID())
			controllerObj.Release()
			if controllerObj.RefCount() != 1 {
				t.Fatalf("controller refcount %d before enqueue, want 1", controllerObj.RefCount())
			}

			var oldBuf, newBuf []uint16
			oldWrapper := nodeWrapper{node: &oldNode, stringBuffer: &oldBuf}
			newWrapper := nodeWrapper{node: &newNode, stringBuffer: &newBuf}

			var queue []queuedEvent
			newWrapper.enqueueSimplePropertyChanges(&queue, context, controllerObj.Interface(platformNodeSimple), &oldWrapper)

			var controllerEvents []*queuedEventPropertyChanged
			for _, ev := range queue {
				if propEv, ok := ev.(*queuedEventPropertyChanged); ok && propEv.propertyID == uiaControllerForPropertyID {
					controllerEvents = append(controllerEvents, propEv)
				}
			}

			if !tc.wantEvent {
				if len(controllerEvents) != 0 {
					t.Fatalf("got %d uiaControllerForPropertyID events, want 0", len(controllerEvents))
				}
				if controllerObj.RefCount() != 1 {
					t.Fatalf("controller refcount %d, want 1", controllerObj.RefCount())
				}
				for _, localID := range allTargetLocalIDs {
					id := nodeByLocalID(t, context, localID).ID()
					if _, exists := context.platformNodes[id]; exists {
						t.Fatalf("unexpected platform node created for unchanged target %d", localID)
					}
				}
				for _, ev := range queue {
					ev.release()
				}
				return
			}

			if len(controllerEvents) != 1 {
				t.Fatalf("got %d uiaControllerForPropertyID events, want 1", len(controllerEvents))
			}
			ev := controllerEvents[0]
			if ev.oldValue.VT != com.VT_EMPTY {
				t.Fatalf("oldValue.VT = %#x, want VT_EMPTY", ev.oldValue.VT)
			}
			if controllerObj.RefCount() != 2 {
				t.Fatalf("controller refcount %d while queued, want 2", controllerObj.RefCount())
			}

			var wantIDs []consumer.NodeID
			for _, localID := range tc.wantTargets {
				wantIDs = append(wantIDs, nodeByLocalID(t, context, localID).ID())
			}
			gotIDs := variantControlledNodeIDs(t, &ev.newValue)
			if !slices.Equal(gotIDs, wantIDs) {
				t.Fatalf("controlled targets = %v, want %v", gotIDs, wantIDs)
			}

			for _, localID := range allTargetLocalIDs {
				id := nodeByLocalID(t, context, localID).ID()
				obj, exists := context.platformNodes[id]
				if slices.Contains(tc.wantTargets, localID) {
					if !exists {
						t.Fatalf("expected platform node for target %d", localID)
					}
					if obj.RefCount() != 2 {
						t.Fatalf("target %d refcount %d while queued, want 2", localID, obj.RefCount())
					}
				} else if exists {
					t.Fatalf("unexpected platform node created for target %d", localID)
				}
			}

			for _, qev := range queue {
				qev.release()
			}

			if controllerObj.RefCount() != 1 {
				t.Fatalf("controller refcount %d after release, want 1", controllerObj.RefCount())
			}
			for _, localID := range tc.wantTargets {
				id := nodeByLocalID(t, context, localID).ID()
				if got := context.platformNodes[id].RefCount(); got != 1 {
					t.Fatalf("target %d refcount %d after release, want 1", localID, got)
				}
			}
		})
	}
}

func TestNode_EnqueueSimplePropertyChanges_ControlsUnchangedPreservesExistingRefCount(t *testing.T) {
	oldTree := consumer.NewTree(controlsTestUpdate([]a11y.NodeID{2, 3}), true)
	newTree := consumer.NewTree(controlsTestUpdate([]a11y.NodeID{2, 3}), true)
	context := newContext(WindowHandle{}, newTree, &recordingHandler{}, false)
	defer context.Release()

	oldNode, ok := oldTree.State().NodeByTreeLocalID(1, a11y.TreeIDRoot())
	if !ok {
		t.Fatal("old controller node missing")
	}
	newNode := nodeByLocalID(t, context, 1)
	target2ID := nodeByLocalID(t, context, 2).ID()

	controllerObj := context.getOrCreatePlatformNode(newNode.ID())
	controllerObj.Release()
	target2Obj := context.getOrCreatePlatformNode(target2ID)
	target2Obj.Release()
	if target2Obj.RefCount() != 1 {
		t.Fatalf("target 2 refcount %d before enqueue, want 1", target2Obj.RefCount())
	}

	var oldBuf, newBuf []uint16
	oldWrapper := nodeWrapper{node: &oldNode, stringBuffer: &oldBuf}
	newWrapper := nodeWrapper{node: &newNode, stringBuffer: &newBuf}

	var queue []queuedEvent
	newWrapper.enqueueSimplePropertyChanges(&queue, context, controllerObj.Interface(platformNodeSimple), &oldWrapper)
	if len(queue) != 0 {
		for _, ev := range queue {
			ev.release()
		}
		t.Fatalf("got %d queued events, want 0", len(queue))
	}
	if target2Obj.RefCount() != 1 {
		t.Fatalf("target 2 refcount %d after unchanged enqueue, want 1", target2Obj.RefCount())
	}
}

func TestNode_HasPopupOnlyExposesInvokeAndAriaProperties(t *testing.T) {
	window := a11y.NewNode(a11y.RoleWindow)
	window.SetLabel("Window")
	window.SetChildren([]a11y.NodeID{1, 2})

	menuBtn := a11y.NewNode(a11y.RoleButton)
	menuBtn.SetLabel("Menu")
	menuBtn.SetHasPopup(a11y.HasPopupMenu)
	menuBtn.AddAction(a11y.ActionClick)

	dialogBtn := a11y.NewNode(a11y.RoleButton)
	dialogBtn.SetLabel("Settings")
	dialogBtn.SetHasPopup(a11y.HasPopupDialog)
	dialogBtn.AddAction(a11y.ActionClick)

	tree := a11y.NewTree(0)
	tree.ToolkitName = gpuiutil.Some("gpui")
	update := a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: menuBtn},
			{ID: 2, Node: dialogBtn},
		},
		Tree:   gpuiutil.Some(tree),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}

	handler := &recordingHandler{}
	context := newContext(WindowHandle{}, consumer.NewTree(update, true), handler, false)
	defer context.Release()

	var buf []uint16
	menuNode := nodeByLocalID(t, context, 1)
	mw := nodeWrapper{node: &menuNode, stringBuffer: &buf}
	if !mw.isInvokePatternSupported() {
		t.Fatal("HasPopupMenu-only button should support Invoke")
	}
	if mw.isExpandCollapsePatternSupported() {
		t.Fatal("HasPopupMenu-only button should not support ExpandCollapse")
	}
	if got := mw.ariaProperties(); got != (optString{value: "haspopup=menu", ok: true}) {
		t.Fatalf("menu ariaProperties = %+v, want haspopup=menu", got)
	}

	dialogNode := nodeByLocalID(t, context, 2)
	dw := nodeWrapper{node: &dialogNode, stringBuffer: &buf}
	if !dw.isInvokePatternSupported() {
		t.Fatal("HasPopupDialog-only button should support Invoke")
	}
	if dw.isExpandCollapsePatternSupported() {
		t.Fatal("HasPopupDialog-only button should not support ExpandCollapse")
	}
	if got := dw.ariaProperties(); got != (optString{value: "haspopup=dialog", ok: true}) {
		t.Fatalf("dialog ariaProperties = %+v, want haspopup=dialog", got)
	}

	obj := context.getOrCreatePlatformNode(menuNode.ID())
	defer obj.Release()
	p := platformNodeOf(obj.Interface(platformNodeSimple))
	if err := p.invoke(); err != nil {
		t.Fatalf("invoke failed: %v", err)
	}
	if len(handler.requests) != 1 || handler.requests[0].Action != a11y.ActionClick || handler.requests[0].TargetNode != 1 {
		t.Fatalf("requests = %+v, want single ActionClick on node 1", handler.requests)
	}
}

func TestNode_ExpandCollapseProviderAndActions(t *testing.T) {
	window := a11y.NewNode(a11y.RoleWindow)
	window.SetLabel("Window")
	window.SetChildren([]a11y.NodeID{1, 2})

	collapsed := a11y.NewNode(a11y.RoleButton)
	collapsed.SetLabel("Disclosure")
	collapsed.SetExpanded(false)
	collapsed.AddAction(a11y.ActionClick)
	collapsed.AddAction(a11y.ActionExpand)
	collapsed.AddAction(a11y.ActionCollapse)

	expanded := a11y.NewNode(a11y.RoleButton)
	expanded.SetLabel("Dropdown")
	expanded.SetHasPopup(a11y.HasPopupMenu)
	expanded.SetExpanded(true)
	expanded.AddAction(a11y.ActionClick)
	expanded.AddAction(a11y.ActionExpand)
	expanded.AddAction(a11y.ActionCollapse)

	tree := a11y.NewTree(0)
	tree.ToolkitName = gpuiutil.Some("gpui")
	update := a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: collapsed},
			{ID: 2, Node: expanded},
		},
		Tree:   gpuiutil.Some(tree),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}

	handler := &recordingHandler{}
	context := newContext(WindowHandle{}, consumer.NewTree(update, true), handler, false)
	defer context.Release()

	var buf []uint16
	cNode := nodeByLocalID(t, context, 1)
	cw := nodeWrapper{node: &cNode, stringBuffer: &buf}
	if !cw.isExpandCollapsePatternSupported() {
		t.Fatal("collapsed button should support ExpandCollapse")
	}
	if cw.isInvokePatternSupported() {
		t.Fatal("collapsed button should not support Invoke")
	}
	if got := cw.expandCollapseState(); got != expandCollapseStateCollapsed {
		t.Fatalf("collapsed state = %v, want %v", got, expandCollapseStateCollapsed)
	}

	cObj := context.getOrCreatePlatformNode(cNode.ID())
	defer cObj.Release()
	cp := platformNodeOf(cObj.Interface(platformNodeSimple))
	if err := cp.setExpanded(false); err != invalidOperation() {
		t.Fatalf("collapse on collapsed returned %v, want invalidOperation", err)
	}
	if err := cp.setExpanded(true); err != nil {
		t.Fatalf("expand on collapsed failed: %v", err)
	}

	eNode := nodeByLocalID(t, context, 2)
	ew := nodeWrapper{node: &eNode, stringBuffer: &buf}
	if !ew.isExpandCollapsePatternSupported() {
		t.Fatal("expanded button should support ExpandCollapse")
	}
	if ew.isInvokePatternSupported() {
		t.Fatal("expanded button should not support Invoke")
	}
	if got := ew.expandCollapseState(); got != expandCollapseStateExpanded {
		t.Fatalf("expanded state = %v, want %v", got, expandCollapseStateExpanded)
	}
	if got := ew.ariaProperties(); got != (optString{value: "haspopup=menu", ok: true}) {
		t.Fatalf("expanded popup ariaProperties = %+v, want haspopup=menu", got)
	}

	eObj := context.getOrCreatePlatformNode(eNode.ID())
	defer eObj.Release()
	ep := platformNodeOf(eObj.Interface(platformNodeSimple))
	if err := ep.setExpanded(true); err != invalidOperation() {
		t.Fatalf("expand on expanded returned %v, want invalidOperation", err)
	}
	if err := ep.setExpanded(false); err != nil {
		t.Fatalf("collapse on expanded failed: %v", err)
	}

	if len(handler.requests) != 2 {
		t.Fatalf("requests = %+v, want 2", handler.requests)
	}
	if handler.requests[0].Action != a11y.ActionExpand || handler.requests[0].TargetNode != 1 {
		t.Fatalf("request[0] = %+v, want ActionExpand on 1", handler.requests[0])
	}
	if handler.requests[1].Action != a11y.ActionCollapse || handler.requests[1].TargetNode != 2 {
		t.Fatalf("request[1] = %+v, want ActionCollapse on 2", handler.requests[1])
	}
}

func TestAdapter_LiveRegionEventsAndNameFallback(t *testing.T) {
	initialWindow := a11y.NewNode(a11y.RoleWindow)
	initialWindow.SetLabel("Window")
	treeSpec := a11y.NewTree(0)
	treeSpec.ToolkitName = gpuiutil.Some("gpui")
	context := newContext(WindowHandle{}, consumer.NewTree(a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 0, Node: initialWindow}},
		Tree:   gpuiutil.Some(treeSpec),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, true), &recordingHandler{}, false)
	defer context.Release()

	collectLiveRegionIDs := func(queue []queuedEvent) []consumer.NodeID {
		var ids []consumer.NodeID
		for _, qev := range queue {
			if simple, ok := qev.(*queuedEventSimple); ok && simple.eventID == uiaLiveRegionChangedEventID {
				p := platformNodeOf(simple.element)
				ids = append(ids, p.nodeID)
			}
			qev.release()
		}
		return ids
	}

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetLabel("Window")
	root.SetChildren([]a11y.NodeID{1, 2, 3, 4, 5, 6})

	status := a11y.NewNode(a11y.RoleStatus)
	status.SetLabel("Saved")

	alert := a11y.NewNode(a11y.RoleAlert)
	alert.SetValue("Disk full")

	logNode := a11y.NewNode(a11y.RoleLog)
	logNode.SetLabel("Step 1")

	emptyStatus := a11y.NewNode(a11y.RoleStatus)

	offStatus := a11y.NewNode(a11y.RoleStatus)
	offStatus.SetLive(a11y.LiveOff)
	offStatus.SetLabel("Muted")

	dedupStatus := a11y.NewNode(a11y.RoleStatus)
	dedupStatus.SetLabel("Synced")
	dedupStatus.SetChildren([]a11y.NodeID{7})
	dedupChild := a11y.NewNode(a11y.RoleLabel)
	dedupChild.SetValue("Synced")

	addHandler := newAdapterChangeHandler(context)
	tree, unlock := context.writeTree()
	tree.UpdateAndProcessChanges(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: status},
			{ID: 2, Node: alert},
			{ID: 3, Node: logNode},
			{ID: 4, Node: emptyStatus},
			{ID: 5, Node: offStatus},
			{ID: 6, Node: dedupStatus},
			{ID: 7, Node: dedupChild},
		},
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, addHandler)
	unlock()

	addedIDs := collectLiveRegionIDs(addHandler.queue)
	if len(addedIDs) != 4 {
		t.Fatalf("added live-region events = %d, want 4", len(addedIDs))
	}
	for _, local := range []a11y.NodeID{1, 2, 3, 6} {
		wantID := nodeByLocalID(t, context, local).ID()
		if !slices.Contains(addedIDs, wantID) {
			t.Fatalf("missing live-region event for node %d", local)
		}
	}

	alertNode := nodeByLocalID(t, context, 2)
	var buf []uint16
	alertWrapper := nodeWrapper{node: &alertNode, stringBuffer: &buf}
	if got := alertWrapper.name(); got != (optString{value: "Disk full", ok: true}) {
		t.Fatalf("alert value-only name = %+v, want Disk full", got)
	}
	if got := alertWrapper.liveSetting(); got != liveSettingAssertive {
		t.Fatalf("alert liveSetting = %v, want assertive", got)
	}

	status.SetLabel("Exported")
	alert.SetValue("Disk recovered")
	dedupStatus.SetLabel("Synced 2")
	dedupChild.SetValue("Synced 2")

	updHandler := newAdapterChangeHandler(context)
	tree, unlock = context.writeTree()
	tree.UpdateAndProcessChanges(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 1, Node: status},
			{ID: 2, Node: alert},
			{ID: 6, Node: dedupStatus},
			{ID: 7, Node: dedupChild},
		},
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, updHandler)
	unlock()

	updatedIDs := collectLiveRegionIDs(updHandler.queue)
	if len(updatedIDs) != 3 {
		t.Fatalf("updated live-region events = %d, want 3", len(updatedIDs))
	}
	for _, local := range []a11y.NodeID{1, 2, 6} {
		wantID := nodeByLocalID(t, context, local).ID()
		if !slices.Contains(updatedIDs, wantID) {
			t.Fatalf("missing updated live-region event for node %d", local)
		}
	}
}

func TestPlatformRange_CompareConcurrentNoDeadlock(t *testing.T) {
	window := a11y.NewNode(a11y.RoleWindow)
	window.SetLabel("Window")
	window.SetChildren([]a11y.NodeID{1})

	input := a11y.NewNode(a11y.RoleTextInput)
	input.SetChildren([]a11y.NodeID{2})

	run := a11y.NewNode(a11y.RoleTextRun)
	run.SetValue("hello world")
	run.SetCharacterLengths([]uint8{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1})
	run.SetWordStarts([]uint8{0, 6})

	tree := a11y.NewTree(0)
	update := a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: input},
			{ID: 2, Node: run},
		},
		Tree:   gpuiutil.Some(tree),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}

	context := newContext(WindowHandle{}, consumer.NewTree(update, true), &recordingHandler{}, false)
	defer context.Release()

	inputNode := nodeByLocalID(t, context, 1)
	docRange := inputNode.DocumentRange()

	rangeAObj := newPlatformRange(weak.Make(context), docRange)
	defer rangeAObj.Release()
	rangeBObj := newPlatformRange(weak.Make(context), docRange)
	defer rangeBObj.Release()

	ifaceA := rangeAObj.Interface(0)
	ifaceB := rangeBObj.Interface(0)
	rangeA, err := platformRangeOf(ifaceA)
	if err != nil {
		t.Fatalf("platformRangeOf(A): %v", err)
	}
	rangeB, err := platformRangeOf(ifaceB)
	if err != nil {
		t.Fatalf("platformRangeOf(B): %v", err)
	}

	same, err := rangeA.compare(ifaceA)
	if err != nil || !same {
		t.Fatalf("rangeA.compare(rangeA) = (%v, %v), want (true, nil)", same, err)
	}

	const iterations = 500
	start := make(chan struct{})
	errCh := make(chan error, 4)
	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		<-start
		for range iterations {
			if _, err := rangeA.compare(ifaceB); err != nil {
				errCh <- err
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for range iterations {
			if _, err := rangeB.compare(ifaceA); err != nil {
				errCh <- err
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for range iterations {
			if _, err := rangeA.move(textUnitCharacter, 1); err != nil {
				errCh <- err
				return
			}
			if err := rangeA.expandToEnclosingUnit(textUnitWord); err != nil {
				errCh <- err
				return
			}
			if err := rangeA.expandToEnclosingUnit(textUnitDocument); err != nil {
				errCh <- err
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for range iterations {
			if _, err := rangeB.move(textUnitCharacter, 1); err != nil {
				errCh <- err
				return
			}
			if err := rangeB.expandToEnclosingUnit(textUnitWord); err != nil {
				errCh <- err
				return
			}
			if err := rangeB.expandToEnclosingUnit(textUnitDocument); err != nil {
				errCh <- err
				return
			}
		}
	}()

	close(start)
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent platformRange.compare and range mutations deadlocked")
	}

	close(errCh)
	for err := range errCh {
		t.Fatalf("unexpected error during concurrent range operations: %v", err)
	}
}

func TestContext_GetOrCreatePlatformNodeAfterAndConcurrentRelease(t *testing.T) {
	t.Run("after_release", func(t *testing.T) {
		context := testContext(&recordingHandler{})
		id := nodeByLocalID(t, context, 1).ID()

		cached := context.getOrCreatePlatformNode(id)
		cachedIface := cached.Interface(platformNodeSimple)
		cached.Release()
		if cached.RefCount() != 1 {
			t.Fatalf("cached refcount = %d, want 1", cached.RefCount())
		}

		context.Release()
		if com.ObjectOf(cachedIface) != nil {
			t.Fatal("Release left cached platform node alive")
		}

		context.platformNodesLock.Lock()
		nodesNil := context.platformNodes == nil
		context.platformNodesLock.Unlock()
		if !nodesNil {
			t.Fatal("Release did not set platformNodes to nil")
		}

		uncached := context.getOrCreatePlatformNode(id)
		if uncached.RefCount() != 1 {
			t.Fatalf("uncached refcount after Release = %d, want 1", uncached.RefCount())
		}
		context.platformNodesLock.Lock()
		nodesNil = context.platformNodes == nil
		context.platformNodesLock.Unlock()
		if !nodesNil {
			t.Fatal("getOrCreatePlatformNode inserted into released context")
		}

		uncachedIface := uncached.Interface(platformNodeSimple)
		uncached.Release()
		if com.ObjectOf(uncachedIface) != nil {
			t.Fatal("releasing uncached platform node did not remove it from com.objects")
		}
	})

	t.Run("concurrent_release", func(t *testing.T) {
		const rounds = 64
		const workers = 8
		for round := range rounds {
			context := testContext(&recordingHandler{})
			ids := []consumer.NodeID{
				nodeByLocalID(t, context, 0).ID(),
				nodeByLocalID(t, context, 1).ID(),
				nodeByLocalID(t, context, 2).ID(),
			}

			type result struct {
				obj   *com.Object
				iface *com.IUnknown
			}
			results := make([]result, workers)
			start := make(chan struct{})
			var wg sync.WaitGroup
			wg.Add(workers + 1)

			for i := range workers {
				go func(idx int) {
					defer wg.Done()
					<-start
					obj := context.getOrCreatePlatformNode(ids[idx%len(ids)])
					results[idx] = result{obj: obj, iface: obj.Interface(platformNodeSimple)}
				}(i)
			}
			go func() {
				defer wg.Done()
				<-start
				context.Release()
			}()

			close(start)
			wg.Wait()

			context.platformNodesLock.Lock()
			nodesNil := context.platformNodes == nil
			context.platformNodesLock.Unlock()
			if !nodesNil {
				t.Fatalf("round %d: platformNodes is non-nil after Release", round)
			}

			for _, r := range results {
				r.obj.Release()
			}
			for i, r := range results {
				if com.ObjectOf(r.iface) != nil {
					t.Fatalf("round %d worker %d: COM object leaked in com.objects after Release", round, i)
				}
			}
		}
	})
}
