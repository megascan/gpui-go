package macos

import (
	"slices"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
)

func singleChildTree(child a11y.Node, focus a11y.NodeID) a11y.TreeUpdate {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1})
	return a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 0, Node: root}, {ID: 1, Node: child}},
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  focus,
	}
}

func childNode(t *testing.T, child a11y.Node) (*consumer.Tree, consumer.Node) {
	t.Helper()
	tree := consumer.NewTree(singleChildTree(child, 0), false)
	node, ok := tree.State().NodeByTreeLocalID(1, a11y.TreeIDRoot())
	if !ok {
		t.Fatal("child node missing")
	}
	return tree, node
}

func diffNotifications(events []diffEvent) []string {
	var out []string
	for _, ev := range events {
		if ev.kind == diffEventGeneric {
			out = append(out, ev.notification)
		}
	}
	return out
}

func TestMapping_RoleHeadingsAndControls(t *testing.T) {
	cases := []struct {
		name string
		node func() a11y.Node
		want roleSpec
	}{
		{
			name: "heading",
			node: func() a11y.Node { return a11y.NewNode(a11y.RoleHeading) },
			want: roleSpec{kind: roleLiteral, name: "AXHeading"},
		},
		{
			name: "doc_subtitle",
			node: func() a11y.Node { return a11y.NewNode(a11y.RoleDocSubtitle) },
			want: roleSpec{kind: roleLiteral, name: "AXHeading"},
		},
		{
			name: "checkbox",
			node: func() a11y.Node { return a11y.NewNode(a11y.RoleCheckBox) },
			want: roleSpec{kind: roleConst, name: "NSAccessibilityCheckBoxRole"},
		},
		{
			name: "button",
			node: func() a11y.Node { return a11y.NewNode(a11y.RoleButton) },
			want: roleSpec{kind: roleConst, name: "NSAccessibilityButtonRole"},
		},
		{
			name: "toggle_button",
			node: func() a11y.Node {
				n := a11y.NewNode(a11y.RoleButton)
				n.SetToggled(a11y.ToggledMixed)
				return n
			},
			want: roleSpec{kind: roleConst, name: "NSAccessibilityCheckBoxRole"},
		},
		{
			name: "tree_item",
			node: func() a11y.Node { return a11y.NewNode(a11y.RoleTreeItem) },
			want: roleSpec{kind: roleConst, name: "NSAccessibilityRowRole"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, node := childNode(t, tc.node())
			if got := roleForNode(node); got != tc.want {
				t.Fatalf("roleForNode = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestMapping_ValueToggledStates(t *testing.T) {
	cases := []struct {
		name    string
		toggled a11y.Toggled
		want    int
	}{
		{name: "false", toggled: a11y.ToggledFalse, want: 0},
		{name: "true", toggled: a11y.ToggledTrue, want: 1},
		{name: "mixed", toggled: a11y.ToggledMixed, want: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cb := a11y.NewNode(a11y.RoleCheckBox)
			cb.SetToggled(tc.toggled)
			_, node := childNode(t, cb)
			got := (nodeWrapper{&node}).value()
			want := Value{kind: valueInteger, integer: tc.want}
			if got != want {
				t.Fatalf("value = %+v, want %+v", got, want)
			}
		})
	}
}

func TestMapping_ValueHeadingLevels(t *testing.T) {
	for _, role := range []a11y.Role{a11y.RoleHeading, a11y.RoleDocSubtitle} {
		h := a11y.NewNode(role)
		h.SetLabel("Section")
		h.SetLevel(3)
		_, node := childNode(t, h)
		got := (nodeWrapper{&node}).value()
		want := Value{kind: valueInteger, integer: 3}
		if got != want {
			t.Fatalf("role %v: value = %+v, want %+v", role, got, want)
		}
	}

	hZero := a11y.NewNode(a11y.RoleHeading)
	hZero.SetLevel(0)
	_, nodeZero := childNode(t, hZero)
	if got := (nodeWrapper{&nodeZero}).value(); got.isSome() {
		t.Fatalf("zero level heading value = %+v, want none", got)
	}

	hNone := a11y.NewNode(a11y.RoleHeading)
	_, nodeNone := childNode(t, hNone)
	if got := (nodeWrapper{&nodeNone}).value(); got.isSome() {
		t.Fatalf("unleveled heading value = %+v, want none", got)
	}

	tab := a11y.NewNode(a11y.RoleTab)
	tab.SetSelected(true)
	_, tabNode := childNode(t, tab)
	if got := (nodeWrapper{&tabNode}).value(); got != (Value{kind: valueBool, bool: true}) {
		t.Fatalf("tab value = %+v, want bool true", got)
	}
}

func TestMapping_ExpandedAndDisclosureSelectors(t *testing.T) {
	plain := a11y.NewNode(a11y.RoleButton)
	_, plainNode := childNode(t, plain)
	if isSelectorAllowed(&plainNode, "isAccessibilityExpanded") {
		t.Fatal("button without expanded must not allow isAccessibilityExpanded")
	}
	if isSelectorAllowed(&plainNode, "isAccessibilityDisclosed") {
		t.Fatal("button must not allow isAccessibilityDisclosed")
	}
	if isSelectorAllowed(&plainNode, "accessibilityDisclosureLevel") {
		t.Fatal("button must not allow accessibilityDisclosureLevel")
	}

	trigger := a11y.NewNode(a11y.RoleButton)
	trigger.SetExpanded(true)
	trigger.SetLevel(2)
	_, triggerNode := childNode(t, trigger)
	if !isSelectorAllowed(&triggerNode, "isAccessibilityExpanded") {
		t.Fatal("expandable button must allow isAccessibilityExpanded")
	}
	if expanded, ok := (nodeWrapper{&triggerNode}).isExpanded(); !ok || !expanded {
		t.Fatalf("isExpanded = (%v, %v), want (true, true)", expanded, ok)
	}
	if isSelectorAllowed(&triggerNode, "isAccessibilityDisclosed") {
		t.Fatal("non-tree-item must not allow isAccessibilityDisclosed")
	}
	if isSelectorAllowed(&triggerNode, "accessibilityDisclosureLevel") {
		t.Fatal("non-tree-item must not allow accessibilityDisclosureLevel")
	}

	row := a11y.NewNode(a11y.RoleTreeItem)
	row.SetExpanded(false)
	row.SetLevel(3)
	_, rowNode := childNode(t, row)
	if !isSelectorAllowed(&rowNode, "isAccessibilityExpanded") {
		t.Fatal("tree item with expanded must allow isAccessibilityExpanded")
	}
	if !isSelectorAllowed(&rowNode, "isAccessibilityDisclosed") {
		t.Fatal("tree item with expanded must allow isAccessibilityDisclosed")
	}
	if !isSelectorAllowed(&rowNode, "accessibilityDisclosureLevel") {
		t.Fatal("tree item with level must allow accessibilityDisclosureLevel")
	}
	if disclosed, ok := (nodeWrapper{&rowNode}).isDisclosed(); !ok || disclosed {
		t.Fatalf("isDisclosed = (%v, %v), want (false, true)", disclosed, ok)
	}
	if depth, ok := (nodeWrapper{&rowNode}).disclosureLevel(); !ok || depth != 2 {
		t.Fatalf("disclosureLevel = (%d, %v), want (2, true)", depth, ok)
	}

	rootRow := a11y.NewNode(a11y.RoleTreeItem)
	rootRow.SetLevel(1)
	_, rootRowNode := childNode(t, rootRow)
	if depth, ok := (nodeWrapper{&rootRowNode}).disclosureLevel(); !ok || depth != 0 {
		t.Fatalf("level 1 disclosureLevel = (%d, %v), want (0, true)", depth, ok)
	}
	if isSelectorAllowed(&rootRowNode, "isAccessibilityDisclosed") {
		t.Fatal("tree item without expanded must not allow isAccessibilityDisclosed")
	}

	zeroRow := a11y.NewNode(a11y.RoleTreeItem)
	zeroRow.SetLevel(0)
	_, zeroRowNode := childNode(t, zeroRow)
	if depth, ok := (nodeWrapper{&zeroRowNode}).disclosureLevel(); !ok || depth != 0 {
		t.Fatalf("level 0 disclosureLevel = (%d, %v), want (0, true)", depth, ok)
	}

	unleveledRow := a11y.NewNode(a11y.RoleTreeItem)
	_, unleveledRowNode := childNode(t, unleveledRow)
	if isSelectorAllowed(&unleveledRowNode, "accessibilityDisclosureLevel") {
		t.Fatal("tree item without level must not allow accessibilityDisclosureLevel")
	}
}

func TestEventDiff_UnfocusedTogglePrepended(t *testing.T) {
	initial := a11y.NewNode(a11y.RoleCheckBox)
	initial.SetLabel("Select all")
	initial.SetToggled(a11y.ToggledFalse)
	tree := consumer.NewTree(singleChildTree(initial, 0), false)

	updated := a11y.NewNode(a11y.RoleCheckBox)
	updated.SetLabel("Partially selected")
	updated.SetToggled(a11y.ToggledMixed)
	gen := newEventDiffGenerator()
	tree.UpdateAndProcessChanges(singleChildTree(updated, 0), gen)

	got := diffNotifications(gen.events)
	want := []string{"NSAccessibilityValueChangedNotification", "NSAccessibilityTitleChangedNotification"}
	if !slices.Equal(got, want) {
		t.Fatalf("unfocused toggle notifications = %v, want %v", got, want)
	}
}

func TestEventDiff_TreeItemExpandedAndCollapsed(t *testing.T) {
	row := a11y.NewNode(a11y.RoleTreeItem)
	row.SetLabel("Folder")
	row.SetExpanded(false)
	tree := consumer.NewTree(singleChildTree(row, 0), false)

	expanded := a11y.NewNode(a11y.RoleTreeItem)
	expanded.SetLabel("Folder")
	expanded.SetExpanded(true)
	genExpand := newEventDiffGenerator()
	tree.UpdateAndProcessChanges(singleChildTree(expanded, 0), genExpand)
	if got := diffNotifications(genExpand.events); !slices.Equal(got, []string{"NSAccessibilityRowExpandedNotification"}) {
		t.Fatalf("expand notifications = %v", got)
	}

	unchanged := a11y.NewNode(a11y.RoleTreeItem)
	unchanged.SetLabel("Folder renamed")
	unchanged.SetExpanded(true)
	genUnchanged := newEventDiffGenerator()
	tree.UpdateAndProcessChanges(singleChildTree(unchanged, 0), genUnchanged)
	if got := diffNotifications(genUnchanged.events); !slices.Equal(got, []string{"NSAccessibilityTitleChangedNotification"}) {
		t.Fatalf("unchanged expanded notifications = %v", got)
	}

	collapsed := a11y.NewNode(a11y.RoleTreeItem)
	collapsed.SetLabel("Folder renamed")
	collapsed.SetExpanded(false)
	genCollapse := newEventDiffGenerator()
	tree.UpdateAndProcessChanges(singleChildTree(collapsed, 0), genCollapse)
	if got := diffNotifications(genCollapse.events); !slices.Equal(got, []string{"NSAccessibilityRowCollapsedNotification"}) {
		t.Fatalf("collapse notifications = %v", got)
	}
}

func TestEventDiff_NonRowExpandableValueChanged(t *testing.T) {
	btn := a11y.NewNode(a11y.RoleButton)
	btn.SetLabel("Options")
	btn.SetExpanded(false)
	tree := consumer.NewTree(singleChildTree(btn, 0), false)

	expanded := a11y.NewNode(a11y.RoleButton)
	expanded.SetLabel("Options")
	expanded.SetExpanded(true)
	genExpand := newEventDiffGenerator()
	tree.UpdateAndProcessChanges(singleChildTree(expanded, 0), genExpand)
	if got := diffNotifications(genExpand.events); !slices.Equal(got, []string{"NSAccessibilityValueChangedNotification"}) {
		t.Fatalf("expandable button notifications = %v", got)
	}

	unchanged := a11y.NewNode(a11y.RoleButton)
	unchanged.SetLabel("Options")
	unchanged.SetExpanded(true)
	genUnchanged := newEventDiffGenerator()
	tree.UpdateAndProcessChanges(singleChildTree(unchanged, 0), genUnchanged)
	if got := diffNotifications(genUnchanged.events); len(got) != 0 {
		t.Fatalf("unchanged expandable button notifications = %v, want empty", got)
	}

	combo := a11y.NewNode(a11y.RoleComboBox)
	combo.SetValue("One")
	combo.SetExpanded(false)
	comboTree := consumer.NewTree(singleChildTree(combo, 0), false)

	comboBoth := a11y.NewNode(a11y.RoleComboBox)
	comboBoth.SetValue("Two")
	comboBoth.SetExpanded(true)
	genBoth := newEventDiffGenerator()
	comboTree.UpdateAndProcessChanges(singleChildTree(comboBoth, 0), genBoth)
	if got := diffNotifications(genBoth.events); !slices.Equal(got, []string{"NSAccessibilityValueChangedNotification"}) {
		t.Fatalf("simultaneous value and expanded change notifications = %v, want single value changed", got)
	}
}

func TestEventDiff_LiveRegionAnnouncements(t *testing.T) {
	type announcement struct {
		text     string
		priority int
	}
	collect := func(events []diffEvent) map[announcement]int {
		out := map[announcement]int{}
		for _, ev := range events {
			if ev.kind == diffEventAnnouncement {
				out[announcement{text: ev.text, priority: ev.priority}]++
			}
		}
		return out
	}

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

	addGen := newEventDiffGenerator()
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

	added := collect(addGen.events)
	wantAdded := map[announcement]int{
		{text: "Saved", priority: announcementPriorityMedium}:       1,
		{text: "Invalid email", priority: announcementPriorityHigh}: 1,
		{text: "Step 1", priority: announcementPriorityMedium}:      1,
		{text: "Synced", priority: announcementPriorityMedium}:      1,
	}
	if len(added) != len(wantAdded) {
		t.Fatalf("added announcements = %+v, want %+v", added, wantAdded)
	}
	for k, v := range wantAdded {
		if added[k] != v {
			t.Fatalf("added announcement %+v count = %d, want %d (all: %+v)", k, added[k], v, added)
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

	updGen := newEventDiffGenerator()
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

	updated := collect(updGen.events)
	wantUpdated := map[announcement]int{
		{text: "Exported", priority: announcementPriorityMedium}:      1,
		{text: "Connection lost", priority: announcementPriorityHigh}: 1,
		{text: "Synced 2", priority: announcementPriorityMedium}:      1,
	}
	if len(updated) != len(wantUpdated) {
		t.Fatalf("updated announcements = %+v, want %+v", updated, wantUpdated)
	}
	for k, v := range wantUpdated {
		if updated[k] != v {
			t.Fatalf("updated announcement %+v count = %d, want %d (all: %+v)", k, updated[k], v, updated)
		}
	}
}
