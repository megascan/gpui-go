package accessibilityguide

import (
	"slices"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func findNodeByRole(update a11y.TreeUpdate, role a11y.Role) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.Node.Role() == role {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func findNodeByID(update a11y.TreeUpdate, id a11y.NodeID) (a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.ID == id {
			return entry.Node, true
		}
	}
	return a11y.Node{}, false
}

func TestElementIDsAndTextMacro(t *testing.T) {
	divWithID := gpui.NewDiv().ID("my-id").Child(gpui.TextMacro("hello"))
	divWithoutID := gpui.NewDiv().Child(gpui.TextMacro("hello"))
	if !divWithID.Interactivity().ElementID.IsSome() {
		t.Fatal("divWithID missing element ID")
	}
	if _, ok := divWithoutID.ElementID(); ok {
		t.Fatal("divWithoutID unexpectedly has an element ID")
	}

	inner := gpui.NewDiv().ID("inner-id")
	middle := gpui.NewDiv().Child(inner)
	outer := gpui.NewDiv().ID("outer-id").Child(middle)
	if !outer.Interactivity().ElementID.IsSome() {
		t.Fatal("outer missing element ID")
	}

	frame1 := gpui.NewDiv().
		ID("parent").
		Role(a11y.RoleButton).
		Child(
			gpui.NewDiv().
				ID("id-1").
				Role(a11y.RoleLabel).
				Child(gpui.TextMacro("hello")),
		)
	frame2 := gpui.NewDiv().
		ID("parent").
		Role(a11y.RoleButton).
		Child(
			gpui.NewDiv().
				ID("id-2").
				Role(a11y.RoleLabel).
				Child(gpui.TextMacro("hello")),
		)
	_ = frame1
	_ = frame2

	a := gpui.TextMacro("a")
	b := gpui.TextMacro("b")
	idA, okA := a.ElementID()
	idB, okB := b.ElementID()
	if !okA || !okB || idA == idB {
		t.Fatalf("distinct TextMacro call sites should have distinct IDs: %v (%v), %v (%v)", idA, okA, idB, okB)
	}

	makeText := func(s gpui.SharedString) gpui.Text { return gpui.TextMacro(s) }
	a = makeText("a")
	b = makeText("b")
	idA, _ = a.ElementID()
	idB, _ = b.ElementID()
	if idA != idB {
		t.Fatalf("same TextMacro call site should have equal IDs: %v != %v", idA, idB)
	}

	todos := []gpui.SharedString{"eat lunch", "drink water", "go to gym"}
	todoWithIDs := make([]gpui.IntoElement, 0, len(todos))
	for index, todo := range todos {
		todoWithIDs = append(todoWithIDs, gpui.TextMacro(todo).WithID(gpui.NewElementID(index)))
	}
	_ = gpui.NewDiv().ID("todo-list").Role(a11y.RoleDocument).Children(todoWithIDs...)

	todoWrapped := make([]gpui.IntoElement, 0, len(todos))
	for index, todo := range todos {
		todoWrapped = append(todoWrapped, gpui.NewDiv().ID(index).Child(gpui.TextMacro(todo)))
	}
	_ = gpui.NewDiv().ID("todo-list-wrapped").Role(a11y.RoleDocument).Children(todoWrapped...)

	inaccessible := gpui.NewTextInaccessible("Click me")
	if _, ok := inaccessible.ElementID(); ok {
		t.Fatal("NewTextInaccessible should not have an element ID")
	}
}

func TestSlider_OnA11yAction(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		slider, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Slider]) *Slider {
			return &Slider{}
		})
		defer slider.Release()

		vcx.ActivateA11y()
		update, ok := vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing accessibility tree update")
		}

		sliderID, node, ok := findNodeByRole(update, a11y.RoleSlider)
		if !ok {
			t.Fatal("slider node missing from accessibility tree")
		}
		if !node.SupportsAction(a11y.ActionIncrement) {
			t.Fatal("slider node does not advertise ActionIncrement")
		}

		vcx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionIncrement,
			TargetNode: sliderID,
			TargetTree: a11y.TreeIDRoot(),
		})

		got := slider.ReadWith(vcx, func(s *Slider, _ *gpui.App) int { return s.position })
		if got != 1 {
			t.Fatalf("position = %d, want 1", got)
		}

		update, ok = vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing accessibility tree update after action")
		}
		_, updatedNode, ok := findNodeByRole(update, a11y.RoleSlider)
		if !ok {
			t.Fatal("slider node missing after action")
		}
		if val, ok := updatedNode.NumericValue(); !ok || val != 1 {
			t.Fatalf("numeric value = %v (%v), want 1", val, ok)
		}
	})
}

func TestCustomTextField_SyntheticChildren(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[CustomTextFieldView]) *CustomTextFieldView {
			return &CustomTextFieldView{text: "hello", cursor: 2}
		})
		defer view.Release()

		vcx.ActivateA11y()
		update, ok := vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing accessibility tree update")
		}

		_, inputNode, ok := findNodeByRole(update, a11y.RoleTextInput)
		if !ok {
			t.Fatal("text input node missing from accessibility tree")
		}
		children := inputNode.Children()
		if len(children) != 1 {
			t.Fatalf("text input children = %d, want 1", len(children))
		}

		runID := children[0]
		runNode, ok := findNodeByID(update, runID)
		if !ok {
			t.Fatal("synthetic RoleTextRun child missing from tree update")
		}
		if runNode.Role() != a11y.RoleTextRun {
			t.Fatalf("child role = %v, want RoleTextRun", runNode.Role())
		}
		if val, ok := runNode.Value(); !ok || val != "hello" {
			t.Fatalf("run value = %q (%v), want %q", val, ok, "hello")
		}
		wantLengths := []uint8{1, 1, 1, 1, 1}
		if !slices.Equal(runNode.CharacterLengths(), wantLengths) {
			t.Fatalf("character lengths = %v, want %v", runNode.CharacterLengths(), wantLengths)
		}

		sel, ok := inputNode.TextSelection()
		if !ok {
			t.Fatal("text selection missing on input node")
		}
		wantPos := a11y.TextPosition{Node: runID, CharacterIndex: 2}
		if sel.Anchor != wantPos || sel.Focus != wantPos {
			t.Fatalf("selection = %+v, want anchor/focus %+v", sel, wantPos)
		}
	})
}

type divSyntheticView struct{}

func (v *divSyntheticView) Render(_ *gpui.Window, _ *gpui.Context[divSyntheticView]) gpui.IntoElement {
	return gpui.NewDiv().
		ID("synthetic-host").
		Role(a11y.RoleGroup).
		A11ySyntheticChildren(func(builder *gpui.A11ySubtreeBuilder) {
			child := a11y.NewNode(a11y.RoleLabel)
			child.SetLabel("Synthetic item")
			builder.PushChild(builder.SyntheticNodeID(0), child)
		})
}

func TestDiv_A11ySyntheticChildren(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[divSyntheticView]) *divSyntheticView {
			return &divSyntheticView{}
		})
		defer view.Release()

		vcx.ActivateA11y()
		update, ok := vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing accessibility tree update")
		}
		_, labelNode, ok := findNodeByRole(update, a11y.RoleLabel)
		if !ok {
			t.Fatal("synthetic RoleLabel child missing from tree update")
		}
		if label, ok := labelNode.Label(); !ok || label != "Synthetic item" {
			t.Fatalf("synthetic label = %q (%v), want %q", label, ok, "Synthetic item")
		}
	})
}

func TestReduceMotion_OverridesAndSystem(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		read := func() (reduce, system bool) {
			cx.Update(func(cx *gpui.App) {
				reduce = cx.ReduceMotion()
				system = cx.SystemReduceMotion()
			})
			return reduce, system
		}

		if reduce, system := read(); reduce || system {
			t.Fatalf("initial = (%v, %v), want (false, false)", reduce, system)
		}

		cx.SimulateSystemReduceMotion(true)
		if reduce, system := read(); !reduce || !system {
			t.Fatalf("after system on = (%v, %v), want (true, true)", reduce, system)
		}

		cx.Update(func(cx *gpui.App) { cx.SetReduceMotion(false) })
		cx.SimulateSystemReduceMotion(true)
		if reduce, system := read(); reduce || !system {
			t.Fatalf("while overridden = (%v, %v), want (false, true)", reduce, system)
		}

		cx.Update(func(cx *gpui.App) { cx.FollowSystemReduceMotion() })
		if reduce, system := read(); !reduce || !system {
			t.Fatalf("after FollowSystemReduceMotion = (%v, %v), want (true, true)", reduce, system)
		}

		view, vcx := cx.AddWindowView(func(_ *gpui.Window, _ *gpui.Context[MotionView]) *MotionView {
			return &MotionView{}
		})
		defer view.Release()

		vcx.ActivateA11y()
		update, ok := vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing accessibility tree update")
		}
		_, labelNode, ok := findNodeByRole(update, a11y.RoleLabel)
		if !ok {
			t.Fatal("motion status label missing from accessibility tree")
		}
		if label, ok := labelNode.Label(); !ok || label != "Reduced motion active" {
			t.Fatalf("motion label = %q (%v), want %q", label, ok, "Reduced motion active")
		}
	})
}
