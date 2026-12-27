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

func TestNode_ExtendedStatesAndAttributes(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2})
	item := a11y.NewNode(a11y.RoleTreeItem)
	item.SetExpanded(true)
	item.SetBusy()
	item.SetInvalid(a11y.InvalidSpelling)
	item.SetHasPopup(a11y.HasPopupMenu)
	item.SetAriaCurrent(a11y.AriaCurrentPage)
	item.SetLive(a11y.LivePolite)
	item.SetLiveAtomic()
	item.SetRequired()
	errNode := a11y.NewNode(a11y.RoleAlert)
	errNode.SetLabel("Bad value")
	item.SetErrorMessage(2)

	tree := consumer.NewTree(a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 0, Node: root}, {ID: 1, Node: item}, {ID: 2, Node: errNode}},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  0,
	}, false)
	node, ok := tree.State().NodeByTreeLocalID(1, a11y.TreeIDRoot())
	if !ok {
		t.Fatal("item missing")
	}
	w := nodeWrapper{&node}
	if exp, ok := w.isExpanded(); !ok || !exp {
		t.Fatalf("isExpanded = (%v, %v)", exp, ok)
	}
	if disc, ok := w.isDisclosed(); !ok || !disc {
		t.Fatalf("isDisclosed = (%v, %v)", disc, ok)
	}
	if v, ok := w.invalidAttr(); !ok || v != "spelling" {
		t.Fatalf("invalidAttr = (%q, %v)", v, ok)
	}
	if v, ok := w.hasPopupAttr(); !ok || v != "menu" {
		t.Fatalf("hasPopupAttr = (%q, %v)", v, ok)
	}
	if v, ok := w.ariaCurrentAttr(); !ok || v != "page" {
		t.Fatalf("ariaCurrentAttr = (%q, %v)", v, ok)
	}
	if v, ok := w.ariaLiveAttr(); !ok || v != "polite" {
		t.Fatalf("ariaLiveAttr = (%q, %v)", v, ok)
	}
	if !w.hasCustomAccessibilityAttribute() {
		t.Fatal("expected custom accessibility attribute support")
	}
}

func TestEvent_LiveRegionFallsBackToLabelAndRowExpandNotifications(t *testing.T) {
	makeTree := func(label, value string, live a11y.Live, expanded bool) a11y.TreeUpdate {
		root := a11y.NewNode(a11y.RoleWindow)
		root.SetChildren([]a11y.NodeID{1, 2})
		status := a11y.NewNode(a11y.RoleStatus)
		status.SetLive(live)
		if label != "" {
			status.SetLabel(label)
		}
		if value != "" {
			status.SetValue(value)
		}
		row := a11y.NewNode(a11y.RoleTreeItem)
		row.SetExpanded(expanded)
		return a11y.TreeUpdate{
			Nodes:  []a11y.NodeEntry{{ID: 0, Node: root}, {ID: 1, Node: status}, {ID: 2, Node: row}},
			Tree:   gpuiutil.Some(a11y.NewTree(0)),
			TreeID: a11y.TreeIDRoot(),
			Focus:  0,
		}
	}

	tree := consumer.NewTree(makeTree("", "", a11y.LivePolite, false), false)
	gen := newEventGenerator(nil)
	tree.UpdateAndProcessChanges(makeTree("Saved", "", a11y.LivePolite, true), gen)

	var announced []queuedEventAnnouncement
	var notifications []string
	for _, ev := range gen.events {
		switch e := ev.(type) {
		case queuedEventAnnouncement:
			announced = append(announced, e)
		case queuedEventGeneric:
			notifications = append(notifications, e.notification)
		}
	}
	if len(announced) != 1 || announced[0].text != "Saved" || announced[0].priority != nsAccessibilityPriorityMedium {
		t.Fatalf("announced = %+v", announced)
	}
	foundExpanded := false
	for _, n := range notifications {
		if n == "NSAccessibilityRowExpandedNotification" {
			foundExpanded = true
		}
	}
	if !foundExpanded {
		t.Fatalf("missing row expanded notification in %v", notifications)
	}

	gen = newEventGenerator(nil)
	tree.UpdateAndProcessChanges(makeTree("Ignored", "Alert text", a11y.LiveAssertive, false), gen)
	announced = nil
	foundCollapsed := false
	for _, ev := range gen.events {
		switch e := ev.(type) {
		case queuedEventAnnouncement:
			announced = append(announced, e)
		case queuedEventGeneric:
			if e.notification == "NSAccessibilityRowCollapsedNotification" {
				foundCollapsed = true
			}
		}
	}
	if len(announced) != 1 || announced[0].text != "Alert text" || announced[0].priority != nsAccessibilityPriorityHigh {
		t.Fatalf("value precedence announced = %+v", announced)
	}
	if !foundCollapsed {
		t.Fatal("missing row collapsed notification")
	}
}
