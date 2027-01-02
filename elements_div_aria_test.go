package gpui

import (
	"slices"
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
		_, ctrlNode, ok := a11yTestFindNodeByLabel(update, "Controller")
		if !ok {
			t.Fatal("controller node missing")
		}
		panelAID, _, ok := a11yTestFindNodeByLabel(update, "Panel A")
		if !ok {
			t.Fatal("panel-a node missing")
		}
		panelBID, _, ok := a11yTestFindNodeByLabel(update, "Panel B")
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
		_, ctrlNode, ok = a11yTestFindNodeByLabel(update, "Controller")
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
	}, nil)

	if got := update.Nodes[1].Node.Controls(); len(got) != 1 || got[0] != 2 {
		t.Fatalf("repaired controls = %v, want [2]", got)
	}
	if got := update.Nodes[3].Node.Controls(); len(got) != 0 {
		t.Fatalf("repaired all-invalid controls = %v, want empty", got)
	}
}

type ariaRelationsTestView struct {
	showError bool
}

func (v *ariaRelationsTestView) Render(_ *Window, _ *Context[ariaRelationsTestView]) IntoElement {
	root := NewDiv().
		Child(
			NewDiv().
				ID("earlier-label").
				Role(a11y.RoleLabel).
				AccessibilityID("field-label").
				AriaLabel("Email"),
		).
		Child(
			NewDiv().
				ID("email-input").
				Role(a11y.RoleTextInput).
				AriaLabel("Email Input").
				AriaLabelledBy("field-label", "missing-label").
				AriaDescribedBy("field-help", "deferred-help", "missing-desc").
				AriaControls("details-panel").
				AriaOwns("owned-popup", "missing-owned").
				AriaErrorMessage("field-error"),
		).
		Child(
			NewDiv().
				ID("later-help").
				Role(a11y.RoleLabel).
				AccessibilityID("field-help").
				AriaLabel("Help text"),
		).
		Child(
			NewDiv().
				ID("later-panel").
				Role(a11y.RoleGroup).
				AccessibilityID("details-panel").
				AriaLabel("Details panel"),
		).
		Child(
			NewDiv().
				ID("later-popup").
				Role(a11y.RoleMenu).
				AccessibilityID("owned-popup").
				AriaLabel("Owned popup"),
		).
		Child(
			NewDeferred(
				NewDiv().
					ID("deferred-help-div").
					Role(a11y.RoleLabel).
					AccessibilityID("deferred-help").
					AriaLabel("Deferred help"),
			),
		)

	if v.showError {
		root = root.Child(
			NewDiv().
				ID("error-banner").
				Role(a11y.RoleAlert).
				AccessibilityID("field-error").
				AriaLabel("Invalid email"),
		)
	}
	return root
}

func TestDiv_AriaRelationsResolveForwardBackwardAndDeferred(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[ariaRelationsTestView]) *ariaRelationsTestView {
			return &ariaRelationsTestView{showError: true}
		})
		defer view.Release()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		labelID, _, found := a11yTestFindNodeByLabel(update, "Email")
		if !found {
			t.Fatal("missing Email label node")
		}
		helpID, _, found := a11yTestFindNodeByLabel(update, "Help text")
		if !found {
			t.Fatal("missing Help text node")
		}
		deferredHelpID, _, found := a11yTestFindNodeByLabel(update, "Deferred help")
		if !found {
			t.Fatal("missing Deferred help node")
		}
		panelID, _, found := a11yTestFindNodeByLabel(update, "Details panel")
		if !found {
			t.Fatal("missing Details panel node")
		}
		popupID, _, found := a11yTestFindNodeByLabel(update, "Owned popup")
		if !found {
			t.Fatal("missing Owned popup node")
		}
		errorID, _, found := a11yTestFindNodeByLabel(update, "Invalid email")
		if !found {
			t.Fatal("missing Invalid email node")
		}
		_, inputNode, found := a11yTestFindNodeByLabel(update, "Email Input")
		if !found {
			t.Fatal("missing Email Input node")
		}

		if !slices.Equal(inputNode.LabelledBy(), []a11y.NodeID{labelID}) {
			t.Fatalf("LabelledBy = %v, want [%v]", inputNode.LabelledBy(), labelID)
		}
		if !slices.Equal(inputNode.DescribedBy(), []a11y.NodeID{helpID, deferredHelpID}) {
			t.Fatalf("DescribedBy = %v, want [%v %v]", inputNode.DescribedBy(), helpID, deferredHelpID)
		}
		if !slices.Equal(inputNode.Controls(), []a11y.NodeID{panelID}) {
			t.Fatalf("Controls = %v, want [%v]", inputNode.Controls(), panelID)
		}
		if !slices.Equal(inputNode.Owns(), []a11y.NodeID{popupID}) {
			t.Fatalf("Owns = %v, want [%v]", inputNode.Owns(), popupID)
		}
		if gotErr, ok := inputNode.ErrorMessage(); !ok || gotErr != errorID {
			t.Fatalf("ErrorMessage = (%v, %v), want (%v, true)", gotErr, ok, errorID)
		}

		cx.Update(func(_ *Window, app *App) {
			view.Update(app, func(v *ariaRelationsTestView, cx *Context[ariaRelationsTestView]) {
				v.showError = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		_, inputNode, found = a11yTestFindNodeByLabel(update, "Email Input")
		if !found {
			t.Fatal("missing Email Input node after hiding error")
		}
		if gotErr, ok := inputNode.ErrorMessage(); ok {
			t.Fatalf("ErrorMessage = (%v, true), want unset when error element is not rendered", gotErr)
		}
	})
}

func TestInteractivity_AriaRelationSettersAndHasKeyshortcuts(t *testing.T) {
	inter := NewInteractivity()
	if inter.HasAriaKeyshortcuts() {
		t.Fatal("HasAriaKeyshortcuts should be false initially")
	}
	inter.AriaDescribedBy("d1", "d2")
	inter.AriaLabelledBy("l1")
	inter.AriaControls("c1")
	inter.AriaOwns("o1")
	inter.AriaErrorMessage("e1")
	if inter.extra == nil || inter.extra.aria == nil || !inter.extra.aria.hasRelations() {
		t.Fatal("expected hasRelations to be true")
	}
	if !slices.Equal(inter.extra.aria.describedBy, []SharedString{"d1", "d2"}) {
		t.Fatalf("describedBy = %v", inter.extra.aria.describedBy)
	}
	if !slices.Equal(inter.extra.aria.labelledBy, []SharedString{"l1"}) {
		t.Fatalf("labelledBy = %v", inter.extra.aria.labelledBy)
	}
	if !slices.Equal(inter.extra.aria.controls, []SharedString{"c1"}) {
		t.Fatalf("controls = %v", inter.extra.aria.controls)
	}
	if !slices.Equal(inter.extra.aria.owns, []SharedString{"o1"}) {
		t.Fatalf("owns = %v", inter.extra.aria.owns)
	}
	if errID, ok := inter.extra.aria.errorMessage.Get(); !ok || errID != "e1" {
		t.Fatalf("errorMessage = (%q, %v)", errID, ok)
	}

	d := NewDiv().ID("k").AriaKeyshortcuts("Ctrl+K")
	if !d.Interactivity().HasAriaKeyshortcuts() {
		t.Fatal("HasAriaKeyshortcuts should be true after AriaKeyshortcuts")
	}
}
