//go:build darwin && !ios

package macos

import (
	"runtime"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/apple/objc"
)

func labelledTree(label string, toggled bool) a11y.TreeUpdate {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1})
	button := a11y.NewNode(a11y.RoleButton)
	button.SetLabel(label)
	if toggled {
		button.SetToggled(a11y.ToggledTrue)
	} else {
		button.SetToggled(a11y.ToggledFalse)
	}
	return a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 0, Node: root}, {ID: 1, Node: button}},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}
}

func TestNode_TextAlignmentValues(t *testing.T) {
	center, right := nsTextAlignment(a11y.TextAlignCenter), nsTextAlignment(a11y.TextAlignRight)
	if runtime.GOARCH == "amd64" {
		if center != 2 || right != 1 {
			t.Fatalf("amd64 center/right = %d/%d", center, right)
		}
	} else if center != 1 || right != 2 {
		t.Fatalf("arm64 center/right = %d/%d", center, right)
	}
	if nsTextAlignment(a11y.TextAlignLeft) != 0 || nsTextAlignment(a11y.TextAlignJustify) != 3 {
		t.Fatal("left/justify")
	}
}

func TestNode_WrapperValueAndTitle(t *testing.T) {
	tree := consumer.NewTree(labelledTree("OK", true), false)
	root := tree.State().Root()
	if _, ok := (nodeWrapper{&root}).title(); ok {
		t.Fatal("root window must not expose a title")
	}
	button, ok := tree.State().NodeByTreeLocalID(1, a11y.TreeIDRoot())
	if !ok {
		t.Fatal("button missing")
	}
	if title, ok := (nodeWrapper{&button}).title(); !ok || title != "OK" {
		t.Fatalf("title = %q, %v", title, ok)
	}
	if v := (nodeWrapper{&button}).value(); v.kind != valueInteger || v.integer != 1 {
		t.Fatalf("value = %+v", v)
	}
}

func TestEvent_UpdateQueuesTitleAndValueChanges(t *testing.T) {
	tree := consumer.NewTree(labelledTree("OK", false), false)
	generator := newEventGenerator(nil)
	tree.UpdateAndProcessChanges(labelledTree("Cancel", true), generator)
	var notifications []string
	for _, event := range generator.events {
		if generic, ok := event.(queuedEventGeneric); ok {
			notifications = append(notifications, generic.notification)
		}
	}
	want := []string{"NSAccessibilityValueChangedNotification", "NSAccessibilityTitleChangedNotification"}
	if len(notifications) != len(want) {
		t.Fatalf("notifications = %v", notifications)
	}
	for i := range want {
		if notifications[i] != want[i] {
			t.Fatalf("notifications = %v", notifications)
		}
	}
}

func TestPatch_MethodTypeEncoding(t *testing.T) {
	if got := methodTypeEncoding("@", nil); got != "@@:" {
		t.Fatalf("encoding = %q", got)
	}
	if countArgs("accessibilityHitTest:") != 1 || countArgs("accessibilityFocusedUIElement") != 0 {
		t.Fatal("countArgs")
	}
}

func collectAnnouncements(events []queuedEvent) []queuedEventAnnouncement {
	var out []queuedEventAnnouncement
	for _, ev := range events {
		if a, ok := ev.(queuedEventAnnouncement); ok {
			out = append(out, a)
		}
	}
	return out
}

func TestEvent_LiveRegionAnnouncements(t *testing.T) {
	initialRoot := a11y.NewNode(a11y.RoleWindow)
	tree := consumer.NewTree(a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 0, Node: initialRoot}},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, false)

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2, 3, 4, 5, 6})

	status := a11y.NewNode(a11y.RoleStatus)
	status.SetLabel("Saved")

	alert := a11y.NewNode(a11y.RoleAlert)
	alert.SetValue("Invalid email")

	logNode := a11y.NewNode(a11y.RoleLog)
	logNode.SetLabel("Step 1")

	emptyStatus := a11y.NewNode(a11y.RoleStatus)

	offStatus := a11y.NewNode(a11y.RoleStatus)
	offStatus.SetLive(a11y.LiveOff)
	offStatus.SetLabel("Silent")

	dedupStatus := a11y.NewNode(a11y.RoleStatus)
	dedupStatus.SetLabel("Synced")
	dedupStatus.SetChildren([]a11y.NodeID{7})
	dedupChild := a11y.NewNode(a11y.RoleLabel)
	dedupChild.SetValue("Synced")

	addGen := newEventGenerator(nil)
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
	}, addGen)

	added := collectAnnouncements(addGen.events)
	wantAdded := map[queuedEventAnnouncement]int{
		{text: "Saved", priority: nsAccessibilityPriorityMedium}:       1,
		{text: "Invalid email", priority: nsAccessibilityPriorityHigh}: 1,
		{text: "Step 1", priority: nsAccessibilityPriorityMedium}:      1,
		{text: "Synced", priority: nsAccessibilityPriorityMedium}:      1,
	}
	if len(added) != 4 {
		t.Fatalf("added announcements = %+v, want 4", added)
	}
	gotAdded := map[queuedEventAnnouncement]int{}
	for _, a := range added {
		gotAdded[a]++
	}
	for k, v := range wantAdded {
		if gotAdded[k] != v {
			t.Fatalf("added announcement %+v count = %d, want %d (all: %+v)", k, gotAdded[k], v, added)
		}
	}

	emptyNode, ok := tree.State().NodeByTreeLocalID(4, a11y.TreeIDRoot())
	if !ok {
		t.Fatal("empty status node missing")
	}
	if _, ok := liveRegionAnnouncementDiff(&emptyNode); ok {
		t.Fatal("liveRegionAnnouncementDiff should return false for empty node")
	}

	status.SetLabel("Exported")
	alert.SetValue("Connection lost")
	dedupStatus.SetLabel("Synced 2")
	dedupChild.SetValue("Synced 2")

	updGen := newEventGenerator(nil)
	tree.UpdateAndProcessChanges(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: 1, Node: status},
			{ID: 2, Node: alert},
			{ID: 6, Node: dedupStatus},
			{ID: 7, Node: dedupChild},
		},
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, updGen)

	updated := collectAnnouncements(updGen.events)
	if len(updated) != 3 {
		t.Fatalf("updated announcements = %+v, want 3", updated)
	}
	gotUpdated := map[queuedEventAnnouncement]int{}
	for _, a := range updated {
		gotUpdated[a]++
	}
	for _, want := range []queuedEventAnnouncement{
		{text: "Exported", priority: nsAccessibilityPriorityMedium},
		{text: "Connection lost", priority: nsAccessibilityPriorityHigh},
		{text: "Synced 2", priority: nsAccessibilityPriorityMedium},
	} {
		if gotUpdated[want] != 1 {
			t.Fatalf("updated announcement %+v count = %d, want 1 (all: %+v)", want, gotUpdated[want], updated)
		}
	}
}

type recordingActionHandler struct {
	requests []a11y.ActionRequest
}

func (h *recordingActionHandler) DoAction(request a11y.ActionRequest) {
	h.requests = append(h.requests, request)
}

func actionNamesOf(node objc.ID) []string {
	arr := objc.Send[objc.ID](node, objc.Sel("accessibilityActionNames"))
	ids := objc.NSArrayToIDs(arr)
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, objc.GoString(id))
	}
	return names
}

func countString(items []string, target string) int {
	n := 0
	for _, item := range items {
		if item == target {
			n++
		}
	}
	return n
}

func makeTestContext(t *testing.T, nodes []a11y.NodeEntry) (*Context, *recordingActionHandler) {
	t.Helper()
	tree := consumer.NewTree(a11y.TreeUpdate{
		Nodes:  nodes,
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, true)
	handler := &recordingActionHandler{}
	return newContext(nil, tree, newActionHandlerWrapper(handler)), handler
}

func platformNodeFor(t *testing.T, context *Context, localID a11y.NodeID) objc.ID {
	t.Helper()
	tree, unlock := context.readTree()
	node, ok := tree.State().NodeByTreeLocalID(localID, a11y.TreeIDRoot())
	unlock()
	if !ok {
		t.Fatalf("node %d missing", localID)
	}
	return context.getOrCreatePlatformNode(node.ID())
}

func TestNode_ActionNamesAndPerform(t *testing.T) {
	objc.AutoreleasePool(func() {
		root := a11y.NewNode(a11y.RoleWindow)
		root.SetChildren([]a11y.NodeID{1, 2, 3, 4})

		button := a11y.NewNode(a11y.RoleButton)
		button.SetLabel("Click me")
		button.AddAction(a11y.ActionClick)

		slider := a11y.NewNode(a11y.RoleSlider)
		slider.AddAction(a11y.ActionIncrement)
		slider.AddAction(a11y.ActionDecrement)

		item := a11y.NewNode(a11y.RoleListBoxOption)
		item.SetSelected(false)
		item.AddAction(a11y.ActionClick)

		scrollable := a11y.NewNode(a11y.RoleButton)
		scrollable.SetLabel("Scrollable")
		scrollable.AddAction(a11y.ActionClick)
		scrollable.AddAction(a11y.ActionScrollIntoView)

		context, handler := makeTestContext(t, []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: button},
			{ID: 2, Node: slider},
			{ID: 3, Node: item},
			{ID: 4, Node: scrollable},
		})
		defer context.Release()

		buttonNode := platformNodeFor(t, context, 1)
		buttonActions := actionNamesOf(buttonNode)
		if countString(buttonActions, "AXPress") != 1 {
			t.Fatalf("button actions = %v, want AXPress", buttonActions)
		}
		if countString(buttonActions, scrollToVisibleAction) != 0 {
			t.Fatalf("button actions = %v, unexpected %s", buttonActions, scrollToVisibleAction)
		}
		objc.SendVoid(buttonNode, objc.Sel("accessibilityPerformAction:"), nsString("AXPress"))

		sliderNode := platformNodeFor(t, context, 2)
		sliderActions := actionNamesOf(sliderNode)
		if countString(sliderActions, "AXIncrement") != 1 || countString(sliderActions, "AXDecrement") != 1 {
			t.Fatalf("slider actions = %v, want AXIncrement and AXDecrement", sliderActions)
		}
		objc.SendVoid(sliderNode, objc.Sel("accessibilityPerformAction:"), nsString("AXIncrement"))
		objc.SendVoid(sliderNode, objc.Sel("accessibilityPerformAction:"), nsString("AXDecrement"))

		itemNode := platformNodeFor(t, context, 3)
		itemActions := actionNamesOf(itemNode)
		if countString(itemActions, "AXPick") != 1 {
			t.Fatalf("item actions = %v, want AXPick", itemActions)
		}
		objc.SendVoid(itemNode, objc.Sel("accessibilityPerformAction:"), nsString("AXPick"))

		scrollableNode := platformNodeFor(t, context, 4)
		scrollableActions := actionNamesOf(scrollableNode)
		if countString(scrollableActions, "AXPress") != 1 || countString(scrollableActions, scrollToVisibleAction) != 1 {
			t.Fatalf("scrollable actions = %v, want AXPress and single %s", scrollableActions, scrollToVisibleAction)
		}
		objc.SendVoid(scrollableNode, objc.Sel("accessibilityPerformAction:"), nsString(scrollToVisibleAction))

		want := []struct {
			node   a11y.NodeID
			action a11y.Action
		}{
			{1, a11y.ActionClick},
			{2, a11y.ActionIncrement},
			{2, a11y.ActionDecrement},
			{3, a11y.ActionClick},
			{4, a11y.ActionScrollIntoView},
		}
		if len(handler.requests) != len(want) {
			t.Fatalf("requests = %+v, want %d", handler.requests, len(want))
		}
		for i, w := range want {
			got := handler.requests[i]
			if got.TargetNode != w.node || got.Action != w.action {
				t.Fatalf("request[%d] = {node:%d action:%v}, want {node:%d action:%v}", i, got.TargetNode, got.Action, w.node, w.action)
			}
		}
	})
}

func TestNode_AccessibilityAttributeValueFallback(t *testing.T) {
	objc.AutoreleasePool(func() {
		root := a11y.NewNode(a11y.RoleWindow)
		root.SetChildren([]a11y.NodeID{1, 2})

		brailleButton := a11y.NewNode(a11y.RoleButton)
		brailleButton.SetLabel("Submit")
		brailleButton.SetBrailleLabel("sub")
		brailleButton.SetBrailleRoleDescription("btn")

		plainButton := a11y.NewNode(a11y.RoleButton)
		plainButton.SetLabel("Plain")

		context, _ := makeTestContext(t, []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: brailleButton},
			{ID: 2, Node: plainButton},
		})
		defer context.Release()

		brailleNode := platformNodeFor(t, context, 1)
		if got := objc.GoString(objc.Send[objc.ID](brailleNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXBrailleLabel"))); got != "sub" {
			t.Fatalf("AXBrailleLabel = %q, want %q", got, "sub")
		}
		if got := objc.GoString(objc.Send[objc.ID](brailleNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXBrailleRoleDescription"))); got != "btn" {
			t.Fatalf("AXBrailleRoleDescription = %q, want %q", got, "btn")
		}
		if got := objc.GoString(objc.Send[objc.ID](brailleNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXRole"))); got != "AXButton" {
			t.Fatalf("AXRole = %q, want %q", got, "AXButton")
		}
		if got := objc.GoString(objc.Send[objc.ID](brailleNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXTitle"))); got != "Submit" {
			t.Fatalf("AXTitle = %q, want %q", got, "Submit")
		}

		plainNode := platformNodeFor(t, context, 2)
		if got := objc.Send[objc.ID](plainNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXBrailleLabel")); got != objc.Nil {
			t.Fatalf("plain AXBrailleLabel = %v, want nil", got)
		}
		if got := objc.GoString(objc.Send[objc.ID](plainNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXRole"))); got != "AXButton" {
			t.Fatalf("plain AXRole = %q, want %q", got, "AXButton")
		}
		if got := objc.GoString(objc.Send[objc.ID](plainNode, objc.Sel("accessibilityAttributeValue:"), nsString("AXTitle"))); got != "Plain" {
			t.Fatalf("plain AXTitle = %q, want %q", got, "Plain")
		}
	})
}

func TestNode_DetachedSuperForwarding(t *testing.T) {
	objc.AutoreleasePool(func() {
		root := a11y.NewNode(a11y.RoleWindow)
		root.SetChildren([]a11y.NodeID{1})

		button := a11y.NewNode(a11y.RoleButton)
		button.SetLabel("Detached")
		button.SetBrailleLabel("det")
		button.AddAction(a11y.ActionClick)
		button.AddAction(a11y.ActionScrollIntoView)

		context, handler := makeTestContext(t, []a11y.NodeEntry{
			{ID: 0, Node: root},
			{ID: 1, Node: button},
		})
		node := objc.Retain(platformNodeFor(t, context, 1))
		defer objc.Release(node)

		context.Release()

		_ = actionNamesOf(node)
		objc.SendVoid(node, objc.Sel("accessibilityPerformAction:"), nsString("AXPress"))
		objc.SendVoid(node, objc.Sel("accessibilityPerformAction:"), nsString(scrollToVisibleAction))
		if len(handler.requests) != 0 {
			t.Fatalf("detached node dispatched actions: %+v", handler.requests)
		}
		if got := objc.Send[objc.ID](node, objc.Sel("accessibilityAttributeValue:"), nsString("AXBrailleLabel")); got != objc.Nil {
			t.Fatalf("detached AXBrailleLabel = %v, want nil", got)
		}
		_ = objc.Send[objc.ID](node, objc.Sel("accessibilityAttributeValue:"), nsString("AXRole"))
	})
}
