package ios

import (
	"math"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
)

type recordingActionHandler struct {
	requests []a11y.ActionRequest
}

func (h *recordingActionHandler) DoAction(request a11y.ActionRequest) {
	h.requests = append(h.requests, request)
}

func buildTestTree(root a11y.Node, focus a11y.NodeID, extra ...a11y.NodeEntry) *consumer.Tree {
	nodes := make([]a11y.NodeEntry, 0, len(extra)+1)
	nodes = append(nodes, a11y.NodeEntry{ID: 0, Node: root})
	nodes = append(nodes, extra...)
	update := a11y.TreeUpdate{
		Nodes:  nodes,
		Tree:   gpuiutil.Some(a11y.NewTree(0)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  focus,
	}
	return consumer.NewTree(update, true)
}

func mustNodeByLocalID(t *testing.T, state *consumer.State, localID a11y.NodeID) consumer.Node {
	t.Helper()
	var found consumer.Node
	var ok bool
	var walk func(n consumer.Node)
	walk = func(n consumer.Node) {
		if ok {
			return
		}
		lid, _ := n.Locate()
		if lid == localID {
			found = n
			ok = true
			return
		}
		for child := range n.Children().All() {
			walk(child)
		}
	}
	walk(state.Root())
	if !ok {
		t.Fatalf("node %v not found in tree", localID)
	}
	return found
}

func TestTraitsForNode_RoleAndStateMapping(t *testing.T) {
	cases := []struct {
		name      string
		build     func() a11y.Node
		wantTrait Trait
	}{
		{
			name: "button",
			build: func() a11y.Node {
				n := a11y.NewNode(a11y.RoleButton)
				n.SetLabel("Save")
				return n
			},
			wantTrait: TraitButton,
		},
		{
			name: "disabled_switch",
			build: func() a11y.Node {
				n := a11y.NewNode(a11y.RoleSwitch)
				n.SetDisabled()
				return n
			},
			wantTrait: TraitButton | TraitNotEnabled,
		},
		{
			name: "selected_tab",
			build: func() a11y.Node {
				n := a11y.NewNode(a11y.RoleTab)
				n.SetSelected(true)
				return n
			},
			wantTrait: TraitButton | TraitSelected,
		},
		{
			name: "link",
			build: func() a11y.Node {
				return a11y.NewNode(a11y.RoleLink)
			},
			wantTrait: TraitLink,
		},
		{
			name: "image",
			build: func() a11y.Node {
				return a11y.NewNode(a11y.RoleImage)
			},
			wantTrait: TraitImage,
		},
		{
			name: "heading",
			build: func() a11y.Node {
				return a11y.NewNode(a11y.RoleHeading)
			},
			wantTrait: TraitHeader,
		},
		{
			name: "label",
			build: func() a11y.Node {
				return a11y.NewNode(a11y.RoleLabel)
			},
			wantTrait: TraitStaticText,
		},
		{
			name: "search_input",
			build: func() a11y.Node {
				return a11y.NewNode(a11y.RoleSearchInput)
			},
			wantTrait: TraitSearchField,
		},
		{
			name: "slider",
			build: func() a11y.Node {
				n := a11y.NewNode(a11y.RoleSlider)
				n.AddAction(a11y.ActionIncrement)
				n.AddAction(a11y.ActionDecrement)
				return n
			},
			wantTrait: TraitAdjustable,
		},
		{
			name: "live_status",
			build: func() a11y.Node {
				n := a11y.NewNode(a11y.RoleStatus)
				n.SetLive(a11y.LivePolite)
				return n
			},
			wantTrait: TraitStaticText | TraitUpdatesFrequently,
		},
		{
			name: "tab_list",
			build: func() a11y.Node {
				return a11y.NewNode(a11y.RoleTabList)
			},
			wantTrait: TraitTabBar,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := a11y.NewNode(a11y.RoleWindow)
			root.SetChildren([]a11y.NodeID{1})
			tree := buildTestTree(root, 0, a11y.NodeEntry{ID: 1, Node: tc.build()})
			node := mustNodeByLocalID(t, tree.State(), 1)
			got := TraitsForNode(&node)
			if got != tc.wantTrait {
				t.Fatalf("TraitsForNode(%s) = %#x, want %#x", tc.name, got, tc.wantTrait)
			}
		})
	}
}

func TestLabelValueHintMapping(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2, 3, 4, 5})

	btn := a11y.NewNode(a11y.RoleButton)
	btn.SetChildren([]a11y.NodeID{10})
	btn.SetDescription("Saves current document")

	btnLabel := a11y.NewNode(a11y.RoleLabel)
	btnLabel.SetValue("Save")

	sw := a11y.NewNode(a11y.RoleSwitch)
	sw.SetLabel("Wi-Fi")
	sw.SetToggled(a11y.ToggledTrue)

	slider := a11y.NewNode(a11y.RoleSlider)
	slider.SetLabel("Volume")
	slider.SetMinNumericValue(0)
	slider.SetMaxNumericValue(200)
	slider.SetNumericValue(100)

	input := a11y.NewNode(a11y.RoleTextInput)
	input.SetLabel("Email")
	input.SetPlaceholder("you@example.com")

	disclosure := a11y.NewNode(a11y.RoleDisclosureTriangle)
	disclosure.SetLabel("Details")
	disclosure.SetExpanded(false)
	disclosure.SetRoleDescription("section toggle")

	tree := buildTestTree(
		root,
		0,
		a11y.NodeEntry{ID: 1, Node: btn},
		a11y.NodeEntry{ID: 10, Node: btnLabel},
		a11y.NodeEntry{ID: 2, Node: sw},
		a11y.NodeEntry{ID: 3, Node: slider},
		a11y.NodeEntry{ID: 4, Node: input},
		a11y.NodeEntry{ID: 5, Node: disclosure},
	)

	btnNode := mustNodeByLocalID(t, tree.State(), 1)
	if got := LabelForNode(&btnNode); got != "Save" {
		t.Fatalf("button label = %q, want %q", got, "Save")
	}
	if got := HintForNode(&btnNode); got != "Saves current document" {
		t.Fatalf("button hint = %q, want %q", got, "Saves current document")
	}

	swNode := mustNodeByLocalID(t, tree.State(), 2)
	if got := ValueForNode(&swNode); got != "on" {
		t.Fatalf("switch value = %q, want %q", got, "on")
	}

	sliderNode := mustNodeByLocalID(t, tree.State(), 3)
	if got := ValueForNode(&sliderNode); got != "50%" {
		t.Fatalf("slider value = %q, want %q", got, "50%")
	}

	inputNode := mustNodeByLocalID(t, tree.State(), 4)
	if got := LabelForNode(&inputNode); got != "Email" {
		t.Fatalf("input label = %q, want %q", got, "Email")
	}
	if got := ValueForNode(&inputNode); got != "you@example.com" {
		t.Fatalf("input placeholder value = %q, want %q", got, "you@example.com")
	}

	discNode := mustNodeByLocalID(t, tree.State(), 5)
	if got := ValueForNode(&discNode); got != "collapsed" {
		t.Fatalf("disclosure value = %q, want %q", got, "collapsed")
	}
	if got := HintForNode(&discNode); got != "section toggle" {
		t.Fatalf("disclosure hint = %q, want %q", got, "section toggle")
	}
}

func TestCoordinateTransforms(t *testing.T) {
	if got := EffectiveScaleFactor(0); got != 1.0 {
		t.Fatalf("EffectiveScaleFactor(0) = %v, want 1.0", got)
	}
	if got := EffectiveScaleFactor(math.NaN()); got != 1.0 {
		t.Fatalf("EffectiveScaleFactor(NaN) = %v, want 1.0", got)
	}

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1})

	container := a11y.NewNode(a11y.RoleGenericContainer)
	container.SetTransform(a11y.AffineTranslate(a11y.NewVec2(30, 60)))
	container.SetChildren([]a11y.NodeID{2})

	button := a11y.NewNode(a11y.RoleButton)
	button.SetBounds(a11y.Rect{X0: 60, Y0: 90, X1: 360, Y1: 210})

	tree := buildTestTree(
		root,
		0,
		a11y.NodeEntry{ID: 1, Node: container},
		a11y.NodeEntry{ID: 2, Node: button},
	)

	btnNode := mustNodeByLocalID(t, tree.State(), 2)
	rect, ok := NodeFrameInContainerSpace(&btnNode, 3.0)
	if !ok {
		t.Fatal("expected bounds for button")
	}
	want := Rect{X: 30, Y: 50, Width: 100, Height: 40}
	if rect != want {
		t.Fatalf("NodeFrameInContainerSpace = %+v, want %+v", rect, want)
	}

	localPoint := PointFromContainerSpace(Point{X: 35, Y: 55}, btnNode, 3.0)
	if math.Abs(localPoint.X-75) > 1e-6 || math.Abs(localPoint.Y-105) > 1e-6 {
		t.Fatalf("PointFromContainerSpace = %+v, want {75, 105}", localPoint)
	}
}

func TestCollectAccessibilityElements_OrderAndCompositeDeduplication(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2, 3})

	group := a11y.NewNode(a11y.RoleGroup)
	group.SetChildren([]a11y.NodeID{10, 11})

	btn := a11y.NewNode(a11y.RoleButton)
	btn.SetChildren([]a11y.NodeID{100})
	innerLabel := a11y.NewNode(a11y.RoleLabel)
	innerLabel.SetValue("Tap me")

	hidden := a11y.NewNode(a11y.RoleButton)
	hidden.SetLabel("Hidden")
	hidden.SetHidden()

	heading := a11y.NewNode(a11y.RoleHeading)
	heading.SetLabel("Title")

	textField := a11y.NewNode(a11y.RoleTextInput)
	textField.SetLabel("Username")

	tree := buildTestTree(
		root,
		0,
		a11y.NodeEntry{ID: 1, Node: group},
		a11y.NodeEntry{ID: 10, Node: btn},
		a11y.NodeEntry{ID: 100, Node: innerLabel},
		a11y.NodeEntry{ID: 11, Node: hidden},
		a11y.NodeEntry{ID: 2, Node: heading},
		a11y.NodeEntry{ID: 3, Node: textField},
	)

	ids := CollectAccessibilityElements(tree.State())
	if len(ids) != 3 {
		t.Fatalf("len(CollectAccessibilityElements) = %d, want 3", len(ids))
	}
	wantLocalIDs := []a11y.NodeID{10, 2, 3}
	for i, id := range ids {
		localID, _, ok := tree.State().LocateNode(id)
		if !ok || localID != wantLocalIDs[i] {
			t.Fatalf("element[%d] localID = %v (ok=%v), want %v", i, localID, ok, wantLocalIDs[i])
		}
	}
}

func TestEventCollector_TreeDiffNotifications(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2})

	btn := a11y.NewNode(a11y.RoleButton)
	btn.SetLabel("Submit")
	btn.AddAction(a11y.ActionFocus)

	status := a11y.NewNode(a11y.RoleStatus)
	status.SetLive(a11y.LiveAssertive)
	status.SetValue("Ready")

	tree := buildTestTree(
		root,
		0,
		a11y.NodeEntry{ID: 1, Node: btn},
		a11y.NodeEntry{ID: 2, Node: status},
	)

	t.Run("focus_move_and_live_announcement", func(t *testing.T) {
		updatedStatus := a11y.NewNode(a11y.RoleStatus)
		updatedStatus.SetLive(a11y.LiveAssertive)
		updatedStatus.SetValue("Saved successfully")

		collector := NewEventCollector()
		tree.UpdateAndProcessChanges(a11y.TreeUpdate{
			Nodes:  []a11y.NodeEntry{{ID: 2, Node: updatedStatus}},
			TreeID: a11y.TreeIDRoot(),
			Focus:  1,
		}, collector)

		events := collector.IntoEvents()
		var gotLayout, gotAnnouncement bool
		for _, ev := range events {
			switch ev.Kind {
			case EventLayoutChanged:
				gotLayout = true
				if !ev.HasNodeID {
					t.Fatalf("expected layout event to carry focus target")
				}
				localID, _, ok := tree.State().LocateNode(ev.NodeID)
				if !ok || localID != 1 {
					t.Fatalf("layout target localID = %v, want 1", localID)
				}
			case EventAnnouncement:
				gotAnnouncement = true
				if ev.Text != "Saved successfully" || !ev.Assertive {
					t.Fatalf("announcement = %+v, want text=%q assertive=true", ev, "Saved successfully")
				}
			}
		}
		if !gotLayout || !gotAnnouncement {
			t.Fatalf("events = %+v; want both layout and announcement", events)
		}
	})

	t.Run("dialog_added_posts_screen_changed", func(t *testing.T) {
		updatedRoot := a11y.NewNode(a11y.RoleWindow)
		updatedRoot.SetChildren([]a11y.NodeID{1, 2, 3})

		dialog := a11y.NewNode(a11y.RoleDialog)
		dialog.SetLabel("Confirm")
		dialog.SetModal()

		collector := NewEventCollector()
		tree.UpdateAndProcessChanges(a11y.TreeUpdate{
			Nodes: []a11y.NodeEntry{
				{ID: 0, Node: updatedRoot},
				{ID: 3, Node: dialog},
			},
			TreeID: a11y.TreeIDRoot(),
			Focus:  3,
		}, collector)

		events := collector.IntoEvents()
		foundScreen := false
		for _, ev := range events {
			if ev.Kind == EventScreenChanged {
				foundScreen = true
			}
		}
		if !foundScreen {
			t.Fatalf("events = %+v; want EventScreenChanged", events)
		}
	})

	t.Run("node_removed_emits_removal_and_layout", func(t *testing.T) {
		updatedRoot := a11y.NewNode(a11y.RoleWindow)
		updatedRoot.SetChildren([]a11y.NodeID{1})

		collector := NewEventCollector()
		tree.UpdateAndProcessChanges(a11y.TreeUpdate{
			Nodes:  []a11y.NodeEntry{{ID: 0, Node: updatedRoot}},
			TreeID: a11y.TreeIDRoot(),
			Focus:  1,
		}, collector)

		events := collector.IntoEvents()
		removedCount := 0
		gotLayout := false
		for _, ev := range events {
			if ev.Kind == EventNodeRemoved {
				removedCount++
			}
			if ev.Kind == EventLayoutChanged {
				gotLayout = true
			}
		}
		if removedCount != 2 || !gotLayout {
			t.Fatalf("events = %+v; want 2 EventNodeRemoved and EventLayoutChanged", events)
		}
	})
}

func TestActionDispatch(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2, 3, 4, 5})

	btn := a11y.NewNode(a11y.RoleButton)
	btn.AddAction(a11y.ActionClick)
	btn.AddAction(a11y.ActionFocus)

	slider := a11y.NewNode(a11y.RoleSlider)
	slider.AddAction(a11y.ActionIncrement)
	slider.AddAction(a11y.ActionDecrement)

	scrollView := a11y.NewNode(a11y.RoleScrollView)
	scrollView.AddAction(a11y.ActionScrollDown)
	scrollView.AddAction(a11y.ActionScrollUp)
	scrollView.SetChildren([]a11y.NodeID{30})
	item := a11y.NewNode(a11y.RoleListItem)
	item.SetLabel("Row 1")

	textInput := a11y.NewNode(a11y.RoleTextInput)
	textInput.AddAction(a11y.ActionFocus)
	textInput.AddAction(a11y.ActionClick)

	disabledBtn := a11y.NewNode(a11y.RoleButton)
	disabledBtn.AddAction(a11y.ActionClick)
	disabledBtn.SetDisabled()

	tree := buildTestTree(
		root,
		0,
		a11y.NodeEntry{ID: 1, Node: btn},
		a11y.NodeEntry{ID: 2, Node: slider},
		a11y.NodeEntry{ID: 3, Node: scrollView},
		a11y.NodeEntry{ID: 30, Node: item},
		a11y.NodeEntry{ID: 4, Node: textInput},
		a11y.NodeEntry{ID: 5, Node: disabledBtn},
	)

	handler := &recordingActionHandler{}

	btnNode := mustNodeByLocalID(t, tree.State(), 1)
	if !DispatchActivate(&btnNode, handler) {
		t.Fatal("DispatchActivate(button) = false, want true")
	}
	if !DispatchFocus(&btnNode, handler) {
		t.Fatal("DispatchFocus(button) = false, want true")
	}

	sliderNode := mustNodeByLocalID(t, tree.State(), 2)
	if !DispatchIncrement(&sliderNode, handler) {
		t.Fatal("DispatchIncrement(slider) = false, want true")
	}
	if !DispatchDecrement(&sliderNode, handler) {
		t.Fatal("DispatchDecrement(slider) = false, want true")
	}

	itemNode := mustNodeByLocalID(t, tree.State(), 30)
	if !DispatchScroll(&itemNode, ScrollDirectionDown, handler) {
		t.Fatal("DispatchScroll(item, Down) = false, want true")
	}

	inputNode := mustNodeByLocalID(t, tree.State(), 4)
	if !DispatchActivate(&inputNode, handler) {
		t.Fatal("DispatchActivate(textInput) = false, want true")
	}

	disabledNode := mustNodeByLocalID(t, tree.State(), 5)
	if DispatchActivate(&disabledNode, handler) {
		t.Fatal("DispatchActivate(disabled) = true, want false")
	}

	want := []struct {
		node   a11y.NodeID
		action a11y.Action
	}{
		{1, a11y.ActionClick},
		{1, a11y.ActionFocus},
		{2, a11y.ActionIncrement},
		{2, a11y.ActionDecrement},
		{3, a11y.ActionScrollDown},
		{4, a11y.ActionFocus},
		{4, a11y.ActionClick},
	}
	if len(handler.requests) != len(want) {
		t.Fatalf("got %d action requests (%+v), want %d", len(handler.requests), handler.requests, len(want))
	}
	for i, w := range want {
		got := handler.requests[i]
		if got.TargetNode != w.node || got.Action != w.action {
			t.Fatalf("request[%d] = {node:%v action:%v}, want {node:%v action:%v}", i, got.TargetNode, got.Action, w.node, w.action)
		}
	}
}
