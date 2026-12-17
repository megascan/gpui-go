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

func TestDiv_AriaExpandedAdvertisesExpandCollapseActions(t *testing.T) {
	clickableExpanded := NewDiv().ID("exp-click").AriaExpanded(false).OnClick(func(*ClickEvent, *Window, *App) {})
	node := a11y.NewNode(a11y.RoleButton)
	clickableExpanded.Interactivity().writeA11yInfo(&node)
	if !node.SupportsAction(a11y.ActionClick) || !node.SupportsAction(a11y.ActionExpand) || !node.SupportsAction(a11y.ActionCollapse) {
		t.Fatal("clickable expanded node missing ActionClick, ActionExpand, or ActionCollapse")
	}

	nonClickableExpanded := NewDiv().ID("exp-noclick").AriaExpanded(false)
	noClickNode := a11y.NewNode(a11y.RoleButton)
	nonClickableExpanded.Interactivity().writeA11yInfo(&noClickNode)
	if noClickNode.SupportsAction(a11y.ActionClick) || noClickNode.SupportsAction(a11y.ActionExpand) || noClickNode.SupportsAction(a11y.ActionCollapse) {
		t.Fatal("non-clickable expanded node should not advertise click, expand, or collapse actions")
	}

	popupOnly := NewDiv().ID("popup-only").AriaHasPopup(a11y.HasPopupMenu).OnClick(func(*ClickEvent, *Window, *App) {})
	popupNode := a11y.NewNode(a11y.RoleButton)
	popupOnly.Interactivity().writeA11yInfo(&popupNode)
	if !popupNode.SupportsAction(a11y.ActionClick) {
		t.Fatal("popup-only clickable node missing ActionClick")
	}
	if popupNode.SupportsAction(a11y.ActionExpand) || popupNode.SupportsAction(a11y.ActionCollapse) {
		t.Fatal("popup-only node without AriaExpanded should not advertise ActionExpand or ActionCollapse")
	}
}

type a11yExpandCollapseTestView struct {
	expanded         bool
	disclosureClicks int
	popupClicks      int
	customClicks     int
	customExpands    int
	customCollapses  int
}

func (v *a11yExpandCollapseTestView) Render(_ *Window, cx *Context[a11yExpandCollapseTestView]) IntoElement {
	weak := cx.WeakEntity()
	return NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(Px(8)).
		Child(
			NewDiv().
				ID("disclosure").
				Role(a11y.RoleButton).
				AriaLabel("Disclosure").
				AriaExpanded(v.expanded).
				W(Px(100)).
				H(Px(32)).
				OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yExpandCollapseTestView, cx *Context[a11yExpandCollapseTestView]) {
						v.disclosureClicks++
						v.expanded = !v.expanded
						cx.Notify()
					})
				}),
		).
		Child(
			NewDiv().
				ID("popup").
				Role(a11y.RoleButton).
				AriaLabel("Popup").
				AriaHasPopup(a11y.HasPopupDialog).
				W(Px(100)).
				H(Px(32)).
				OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yExpandCollapseTestView, cx *Context[a11yExpandCollapseTestView]) {
						v.popupClicks++
						cx.Notify()
					})
				}),
		).
		Child(
			NewDiv().
				ID("custom-tree-item").
				Role(a11y.RoleTreeItem).
				AriaLabel("CustomTreeItem").
				AriaExpanded(v.expanded).
				W(Px(100)).
				H(Px(32)).
				OnClick(func(_ *ClickEvent, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yExpandCollapseTestView, cx *Context[a11yExpandCollapseTestView]) {
						v.customClicks++
						cx.Notify()
					})
				}).
				OnA11yAction(a11y.ActionExpand, func(_ a11y.ActionData, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yExpandCollapseTestView, cx *Context[a11yExpandCollapseTestView]) {
						v.customExpands++
						cx.Notify()
					})
				}).
				OnA11yAction(a11y.ActionCollapse, func(_ a11y.ActionData, _ *Window, cx *App) {
					_ = weak.Update(cx, func(v *a11yExpandCollapseTestView, cx *Context[a11yExpandCollapseTestView]) {
						v.customCollapses++
						cx.Notify()
					})
				}),
		)
}

func findNodeByLabelForTest(update a11y.TreeUpdate, label string) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if l, ok := entry.Node.Label(); ok && l == label {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func TestA11yExpandCollapseDefaultDispatchAndOverrides(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yExpandCollapseTestView]) *a11yExpandCollapseTestView {
			return &a11yExpandCollapseTestView{}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *a11yExpandCollapseTestView {
			var v *a11yExpandCollapseTestView
			cx.Update(func(_ *Window, app *App) { v = view.Read(app) })
			return v
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		disclosureID, disclosureNode, ok := findNodeByLabelForTest(update, "Disclosure")
		if !ok {
			t.Fatal("Disclosure node missing")
		}
		if !disclosureNode.SupportsAction(a11y.ActionExpand) || !disclosureNode.SupportsAction(a11y.ActionCollapse) {
			t.Fatal("Disclosure node missing ActionExpand or ActionCollapse")
		}
		popupID, popupNode, ok := findNodeByLabelForTest(update, "Popup")
		if !ok {
			t.Fatal("Popup node missing")
		}
		if popupNode.SupportsAction(a11y.ActionExpand) || popupNode.SupportsAction(a11y.ActionCollapse) {
			t.Fatal("Popup-only node should not advertise ActionExpand or ActionCollapse")
		}
		customID, _, ok := findNodeByLabelForTest(update, "CustomTreeItem")
		if !ok {
			t.Fatal("CustomTreeItem node missing")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionCollapse,
			TargetNode: disclosureID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().disclosureClicks != 0 || read().expanded {
			t.Fatalf("collapse on collapsed triggered click: clicks=%d expanded=%v", read().disclosureClicks, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionExpand,
			TargetNode: disclosureID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().disclosureClicks != 1 || !read().expanded {
			t.Fatalf("expand on collapsed failed: clicks=%d expanded=%v", read().disclosureClicks, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionExpand,
			TargetNode: disclosureID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().disclosureClicks != 1 || !read().expanded {
			t.Fatalf("duplicate expand triggered click: clicks=%d expanded=%v", read().disclosureClicks, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionCollapse,
			TargetNode: disclosureID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().disclosureClicks != 2 || read().expanded {
			t.Fatalf("collapse on expanded failed: clicks=%d expanded=%v", read().disclosureClicks, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionExpand,
			TargetNode: popupID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionCollapse,
			TargetNode: popupID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().popupClicks != 0 {
			t.Fatalf("popup-only node clicked on expand/collapse: %d", read().popupClicks)
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: popupID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().popupClicks != 1 {
			t.Fatalf("popup-only node clicks after ActionClick = %d, want 1", read().popupClicks)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionExpand,
			TargetNode: customID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionCollapse,
			TargetNode: customID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().customExpands != 1 || read().customCollapses != 1 || read().customClicks != 0 {
			t.Fatalf("custom override failed: expands=%d collapses=%d clicks=%d", read().customExpands, read().customCollapses, read().customClicks)
		}
	})
}
