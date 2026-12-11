package gpui

import (
	"testing"

	"github.com/megascan/gpui-go/a11y"
)

func TestAriaDisabledLiveHasPopup(t *testing.T) {
	d := NewDiv().ID("x").AriaDisabled(true).AriaLive(a11y.LiveAssertive).AriaHasPopup(a11y.HasPopupDialog)
	node := a11y.NewNode(a11y.RoleButton)
	d.Interactivity().writeA11yInfo(&node)
	if !node.IsDisabled() {
		t.Fatal("disabled not written")
	}
	if live, ok := node.Live(); !ok || live != a11y.LiveAssertive {
		t.Fatalf("live = %v %v", live, ok)
	}
	if popup, ok := node.HasPopup(); !ok || popup != a11y.HasPopupDialog {
		t.Fatalf("popup = %v %v", popup, ok)
	}
	off := a11y.NewNode(a11y.RoleButton)
	NewDiv().ID("y").AriaDisabled(false).Interactivity().writeA11yInfo(&off)
	if off.IsDisabled() {
		t.Fatal("disabled false wrote the flag")
	}
}

func TestDiv_AriaReadOnly(t *testing.T) {
	d := NewDiv().ID("ro").AriaReadOnly(true)
	node := a11y.NewNode(a11y.RoleTextInput)
	d.Interactivity().writeA11yInfo(&node)
	if !node.IsReadOnly() {
		t.Fatal("readOnly not written")
	}
	off := a11y.NewNode(a11y.RoleTextInput)
	NewDiv().ID("rw").AriaReadOnly(false).Interactivity().writeA11yInfo(&off)
	if off.IsReadOnly() {
		t.Fatal("readOnly false wrote the flag")
	}
	direct := a11y.NewNode(a11y.RoleTextInput)
	inter := NewInteractivity()
	inter.AriaReadOnly(true)
	inter.writeA11yInfo(&direct)
	if !direct.IsReadOnly() {
		t.Fatal("Interactivity.AriaReadOnly not written")
	}
}

type ariaControlsTestView struct {
	controls []SharedString
}

func (v *ariaControlsTestView) Render(_ *Window, _ *Context[ariaControlsTestView]) IntoElement {
	return NewDiv().
		SizeFull().
		Child(
			NewDiv().
				ID("controller").
				Role(a11y.RoleScrollBar).
				AriaLabel("Controller").
				AriaControls(v.controls...),
		).
		Child(
			NewDiv().
				ID("target-a").
				Role(a11y.RoleScrollView).
				AccessibilityID("panel-a").
				AriaLabel("Panel A"),
		).
		Child(
			NewDiv().
				ID("target-b").
				Role(a11y.RoleScrollView).
				AccessibilityID("panel-b").
				AriaLabel("Panel B"),
		)
}

func findNodeByLabel(update a11y.TreeUpdate, label string) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if l, ok := entry.Node.Label(); ok && l == label {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func TestDiv_AriaControlsResolvesAuthorIDsAndOmitsMissing(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[ariaControlsTestView]) *ariaControlsTestView {
			return &ariaControlsTestView{
				controls: []SharedString{"panel-b", "missing-id", "panel-a", "panel-b", ""},
			}
		})
		defer view.Release()
		cx.ActivateA11y()
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		_, ctrlNode, ok := findNodeByLabel(update, "Controller")
		if !ok {
			t.Fatal("controller node missing")
		}
		panelAID, _, ok := findNodeByLabel(update, "Panel A")
		if !ok {
			t.Fatal("panel-a node missing")
		}
		panelBID, _, ok := findNodeByLabel(update, "Panel B")
		if !ok {
			t.Fatal("panel-b node missing")
		}
		got := ctrlNode.Controls()
		if len(got) != 2 || got[0] != panelBID || got[1] != panelAID {
			t.Fatalf("controls = %v, want [%v %v]", got, panelBID, panelAID)
		}

		cx.Update(func(_ *Window, app *App) {
			view.Update(app, func(v *ariaControlsTestView, cx *Context[ariaControlsTestView]) {
				v.controls = []SharedString{"does-not-exist", ""}
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		update, ok = cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing second a11y tree update")
		}
		_, ctrlNode, ok = findNodeByLabel(update, "Controller")
		if !ok {
			t.Fatal("controller node missing after update")
		}
		if got := ctrlNode.Controls(); len(got) != 0 {
			t.Fatalf("controls with only missing targets = %v, want empty", got)
		}
	})
}

func TestA11y_RepairTreeUpdateStripsInvalidControls(t *testing.T) {
	ctrl := a11y.NewNode(a11y.RoleScrollBar)
	ctrl.SetControls([]a11y.NodeID{2, 999})
	onlyInvalid := a11y.NewNode(a11y.RoleScrollBar)
	onlyInvalid.SetControls([]a11y.NodeID{888})

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2, 3})

	update := repairTreeUpdate(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: rootNodeID, Node: root},
			{ID: 1, Node: ctrl},
			{ID: 2, Node: a11y.NewNode(a11y.RoleScrollView)},
			{ID: 3, Node: onlyInvalid},
		},
		Tree:   Some(a11y.NewTree(rootNodeID)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  rootNodeID,
	})

	if got := update.Nodes[1].Node.Controls(); len(got) != 1 || got[0] != 2 {
		t.Fatalf("repaired controls = %v, want [2]", got)
	}
	if got := update.Nodes[3].Node.Controls(); len(got) != 0 {
		t.Fatalf("repaired all-invalid controls = %v, want empty", got)
	}
}
