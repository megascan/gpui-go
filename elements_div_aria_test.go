package gpui

import (
	"slices"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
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

func TestDiv_LiveRegionChildTextFallback(t *testing.T) {
	for _, role := range []a11y.Role{a11y.RoleStatus, a11y.RoleAlert, a11y.RoleLog} {
		d := NewDiv().ID("live").Role(role).ChildText("Saved changes").element
		node := a11y.NewNode(role)
		d.WriteA11yInfo(&node)
		if label, ok := node.Label(); !ok || label != "Saved changes" {
			t.Fatalf("role %v label = %q, %v", role, label, ok)
		}
	}

	explicitLive := NewDiv().ID("group-live").Role(a11y.RoleGroup).AriaLive(a11y.LivePolite).
		Child(NewDiv().ChildText("Building")).ChildText("50%").element
	groupNode := a11y.NewNode(a11y.RoleGroup)
	explicitLive.WriteA11yInfo(&groupNode)
	if label, ok := groupNode.Label(); !ok || label != "Building 50%" {
		t.Fatalf("explicit live label = %q, %v", label, ok)
	}

	explicitLabel := NewDiv().ID("explicit-label").Role(a11y.RoleStatus).
		AriaLabel("Explicit").ChildText("Ignored").element
	labelNode := a11y.NewNode(a11y.RoleStatus)
	explicitLabel.WriteA11yInfo(&labelNode)
	if label, ok := labelNode.Label(); !ok || label != "Explicit" {
		t.Fatalf("explicit label = %q, %v", label, ok)
	}

	explicitValue := NewDiv().ID("explicit-value").Role(a11y.RoleStatus).
		AriaValue("Value text").ChildText("Ignored").element
	valueNode := a11y.NewNode(a11y.RoleStatus)
	explicitValue.WriteA11yInfo(&valueNode)
	if _, ok := valueNode.Label(); ok {
		t.Fatal("explicit AriaValue should prevent ChildText fallback label")
	}
	if val, ok := valueNode.Value(); !ok || val != "Value text" {
		t.Fatalf("explicit value = %q, %v", val, ok)
	}

	liveOff := NewDiv().ID("live-off").Role(a11y.RoleStatus).
		AriaLive(a11y.LiveOff).ChildText("Silent").element
	offNode := a11y.NewNode(a11y.RoleStatus)
	liveOff.WriteA11yInfo(&offNode)
	if _, ok := offNode.Label(); ok {
		t.Fatal("explicit AriaLive(LiveOff) should not collect ChildText fallback")
	}

	nonLive := NewDiv().ID("btn").Role(a11y.RoleButton).ChildText("Click").element
	btnNode := a11y.NewNode(a11y.RoleButton)
	nonLive.WriteA11yInfo(&btnNode)
	if _, ok := btnNode.Label(); ok {
		t.Fatal("non-live Div should not collect ChildText fallback")
	}
}

type liveStatusTestView struct {
	focus  FocusHandle
	status string
}

func (v *liveStatusTestView) Drop(_ *App) {
	v.focus.Release()
}

func (v *liveStatusTestView) Render(_ *Window, _ *Context[liveStatusTestView]) IntoElement {
	return NewDiv().
		Child(NewDiv().ChildText("Plain non-live text")).
		Child(NewDiv().ID("action-btn").Role(a11y.RoleButton).AriaLabel("Save").TrackFocus(v.focus)).
		Child(NewDiv().ID("status-bar").Role(a11y.RoleStatus).ChildText(v.status))
}

type recordingLiveChangeHandler struct {
	updates []struct {
		text string
		live a11y.Live
	}
}

func (h *recordingLiveChangeHandler) NodeAdded(*consumer.Node)                  {}
func (h *recordingLiveChangeHandler) NodeRemoved(*consumer.Node)                {}
func (h *recordingLiveChangeHandler) FocusMoved(*consumer.Node, *consumer.Node) {}
func (h *recordingLiveChangeHandler) NodeUpdated(oldNode, newNode *consumer.Node) {
	newText, newOK := newNode.LiveRegionText()
	oldText, oldOK := oldNode.LiveRegionText()
	if newOK && newNode.Live() != a11y.LiveOff && (newText != oldText || newOK != oldOK || newNode.Live() != oldNode.Live()) {
		h.updates = append(h.updates, struct {
			text string
			live a11y.Live
		}{text: newText, live: newNode.Live()})
	}
}

func TestDiv_LiveRegionStatusEndToEnd(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		view, vcx := cx.AddWindowView(func(window *Window, cx *Context[liveStatusTestView]) *liveStatusTestView {
			focus := cx.FocusHandle()
			window.ActivateWindow()
			focus.Focus(window, cx.App)
			return &liveStatusTestView{focus: focus, status: "Ready"}
		})
		defer view.Release()

		testWin := vcx.testWindow(vcx.window)
		initial, ok := testWin.ActivateA11y()
		if !ok {
			t.Fatal("ActivateA11y returned false")
		}
		vcx.RunUntilParked()
		frame1, ok := testWin.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("expected initial a11y tree update")
		}
		if len(frame1.Nodes) != 3 {
			t.Fatalf("expected 3 a11y nodes (root, button, status), got %d (non-live ChildText should not add nodes)", len(frame1.Nodes))
		}

		tree := consumer.NewTree(initial, true)
		tree.UpdateAndProcessChanges(frame1, &recordingLiveChangeHandler{})

		var statusID a11y.NodeID
		var buttonID a11y.NodeID
		for _, entry := range frame1.Nodes {
			switch entry.Node.Role() {
			case a11y.RoleStatus:
				statusID = entry.ID
				if label, hasLabel := entry.Node.Label(); !hasLabel || label != "Ready" {
					t.Fatalf("initial status label = %q, %v", label, hasLabel)
				}
			case a11y.RoleButton:
				buttonID = entry.ID
			}
		}
		if statusID == 0 || buttonID == 0 {
			t.Fatalf("missing expected nodes: status=%d button=%d", statusID, buttonID)
		}
		if frame1.Focus != buttonID {
			t.Fatalf("initial focus = %d, want button %d", frame1.Focus, buttonID)
		}

		vcx.Update(func(_ *Window, cx *App) {
			view.Update(cx, func(v *liveStatusTestView, cx *Context[liveStatusTestView]) {
				v.status = "Saved document"
				cx.Notify()
			})
		})
		vcx.RunUntilParked()
		frame2, ok := testWin.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("expected second a11y tree update")
		}
		if frame2.Focus != buttonID {
			t.Fatalf("focus moved on status update: got %d, want button %d", frame2.Focus, buttonID)
		}

		handler := &recordingLiveChangeHandler{}
		tree.UpdateAndProcessChanges(frame2, handler)
		if len(handler.updates) != 1 || handler.updates[0].text != "Saved document" || handler.updates[0].live != a11y.LivePolite {
			t.Fatalf("live updates = %+v, want one polite 'Saved document' update", handler.updates)
		}
	})
}
