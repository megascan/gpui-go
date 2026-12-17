//go:build darwin && !ios

package macos

import (
	"runtime"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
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
	if v := (nodeWrapper{&button}).value(); v.kind != valueBool || !v.bool {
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
	if _, ok := liveRegionAnnouncement(&emptyNode); ok {
		t.Fatal("liveRegionAnnouncement should return false for empty node")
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
