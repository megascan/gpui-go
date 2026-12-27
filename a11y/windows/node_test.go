//go:build windows

package windows

import (
	"slices"
	"testing"
	"unsafe"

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

func TestNode_AriaPropertiesAndInvalid(t *testing.T) {
	window := a11y.NewNode(a11y.RoleWindow)
	window.SetChildren([]a11y.NodeID{1, 2})
	invalidInput := a11y.NewNode(a11y.RoleTextInput)
	invalidInput.SetBusy()
	invalidInput.SetLiveAtomic()
	invalidInput.SetRequired()
	invalidInput.SetAriaCurrent(a11y.AriaCurrentPage)
	invalidInput.SetHasPopup(a11y.HasPopupMenu)
	invalidInput.SetInvalid(a11y.InvalidGrammar)
	invalidInput.SetExpanded(true)

	validInput := a11y.NewNode(a11y.RoleTextInput)

	tree := consumer.NewTree(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 0, Node: window},
			{ID: 1, Node: invalidInput},
			{ID: 2, Node: validInput},
		},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, true)
	context := newContext(WindowHandle{}, tree, &recordingHandler{}, false)
	defer context.Release()

	n1 := nodeByLocalID(t, context, 1)
	var buf []uint16
	w1 := nodeWrapper{node: &n1, stringBuffer: &buf}
	wantProps := "atomic=true;busy=true;current=page;haspopup=menu;invalid=grammar"
	if got := w1.ariaProperties(); !got.ok || got.value != wantProps {
		t.Fatalf("ariaProperties = %+v, want %q", got, wantProps)
	}
	if w1.isDataValidForForm() != false {
		t.Fatal("invalid input reported IsDataValidForForm=true")
	}
	if w1.isRequired() != true {
		t.Fatal("required input reported IsRequired=false")
	}
	if w1.expandCollapseState() != expandCollapseStateExpanded {
		t.Fatalf("expandCollapseState = %v", w1.expandCollapseState())
	}

	n2 := nodeByLocalID(t, context, 2)
	w2 := nodeWrapper{node: &n2, stringBuffer: &buf}
	if w2.isDataValidForForm() != true {
		t.Fatal("valid input reported IsDataValidForForm=false")
	}
}
