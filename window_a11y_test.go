package gpui

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

func a11yTestNode() a11y.Node {
	return a11y.NewNode(a11y.RoleGenericContainer)
}

func a11yTestNewBuilder() *a11yNodeBuilder {
	builder := newA11yNodeBuilder()
	builder.beginFrame(nil)
	return &builder
}

func a11yTestNewA11y() *windowA11y {
	flag := new(atomic.Bool)
	flag.Store(true)
	a := newWindowA11y(flag, false, None[SharedString]())
	a.beginFrame()
	return &a
}

func a11yTestShouldPanicInDebug(t *testing.T, expected string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if !gpuiutil.DebugAssertions {
			if r != nil {
				t.Fatalf("unexpected panic: %v", r)
			}
			return
		}
		if r == nil {
			t.Fatalf("expected a panic containing %q", expected)
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, expected) {
			t.Fatalf("panic %v does not contain %q", r, expected)
		}
	}()
	f()
}

func a11yTestAssert(t *testing.T, cond bool) {
	t.Helper()
	if !cond {
		t.Fatal("assertion failed")
	}
}

func TestA11y_AccessibilityEnabledIsIndependentOfActivation(t *testing.T) {
	for _, forceDisabled := range []bool{false, true} {
		for _, active := range []bool{false, true} {
			flag := new(atomic.Bool)
			flag.Store(active)
			a := newWindowA11y(flag, forceDisabled, None[SharedString]())
			a.syncActiveFlag()
			if a.isEnabled() != !forceDisabled {
				t.Fatalf("isEnabled = %v", a.isEnabled())
			}
			if a.isActive() != (!forceDisabled && active) {
				t.Fatalf("isActive = %v", a.isActive())
			}
		}
	}
}

func TestA11y_ActiveDescendantHonoredWhenContainerFocused(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.setActiveDescendant(item)
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != item {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantHonoredForDeepDescendant(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, group, item := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, builder.push(group, a11yTestNode()))
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.setActiveDescendant(item)
	builder.pop()
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != item {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantIgnoredWhenFocusInOtherSubtree(t *testing.T) {
	builder := a11yTestNewBuilder()
	focusedContainer, focusedLeaf := a11y.NodeID(1), a11y.NodeID(2)
	otherContainer, otherItem := a11y.NodeID(3), a11y.NodeID(4)
	a11yTestAssert(t, builder.push(focusedContainer, a11yTestNode()))
	a11yTestAssert(t, builder.push(focusedLeaf, a11yTestNode()))
	builder.setFocus(focusedLeaf)
	builder.pop()
	builder.pop()
	a11yTestAssert(t, builder.push(otherContainer, a11yTestNode()))
	a11yTestAssert(t, builder.push(otherItem, a11yTestNode()))
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != focusedLeaf {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_ActiveDescendantIgnoredWhenNothingFocused(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
	update := builder.finalize()
	if update.Focus != rootNodeID {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_RegularFocusUsedWhenNoActiveDescendant(t *testing.T) {
	builder := a11yTestNewBuilder()
	focused := a11y.NodeID(1)
	a11yTestAssert(t, builder.push(focused, a11yTestNode()))
	builder.setFocus(focused)
	builder.pop()
	update := builder.finalize()
	if update.Focus != focused {
		t.Fatalf("focus = %v", update.Focus)
	}
}

func TestA11y_FocusIsAncestorExcludesSelfAndNonAncestors(t *testing.T) {
	builder := a11yTestNewBuilder()
	container, item := a11y.NodeID(1), a11y.NodeID(2)
	a11yTestAssert(t, builder.push(container, a11yTestNode()))
	builder.setFocus(container)
	a11yTestAssert(t, !builder.focusIsAncestorOfCurrent())
	a11yTestAssert(t, builder.push(item, a11yTestNode()))
	a11yTestAssert(t, builder.focusIsAncestorOfCurrent())
	builder.pop()
	builder.pop()
}

func TestA11y_MultipleActiveDescendantClaimsPanicInDebug(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "active descendant claimed by multiple nodes", func() {
		builder := a11yTestNewBuilder()
		builder.setActiveDescendant(1)
		builder.setActiveDescendant(2)
	})
}

func TestA11y_SettingFocusTwicePanicsInDebug(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "set_focus called more than once", func() {
		builder := a11yTestNewBuilder()
		builder.setFocus(1)
		builder.setFocus(2)
	})
}

func TestA11y_SetFocusWithoutSetFocusable(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "was not registered with set_focusable", func() {
		a := a11yTestNewA11y()
		node := a11y.NodeID(1)
		a11yTestAssert(t, a.nodes.push(node, a11yTestNode()))
		a.setFocus(node)
	})
}

func TestA11y_SetActiveDescendantOnFocusedNode(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "on the focused node", func() {
		a := a11yTestNewA11y()
		node := a11y.NodeID(1)
		a11yTestAssert(t, a.nodes.push(node, a11yTestNode()))
		a.setFocusable(node, FocusID(0))
		a.setFocus(node)
		a.setActiveDescendant(node)
	})
}

func TestA11y_TwoSiblingsClaimingActiveDescendant(t *testing.T) {
	a11yTestShouldPanicInDebug(t, "active descendant claimed by multiple nodes", func() {
		a := a11yTestNewA11y()
		container, first, second := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
		a11yTestAssert(t, a.nodes.push(container, a11yTestNode()))
		a.setFocusable(container, FocusID(0))
		a.setFocus(container)
		a11yTestAssert(t, a.nodes.push(first, a11yTestNode()))
		a.setActiveDescendant(first)
		a.nodes.pop()
		a11yTestAssert(t, a.nodes.push(second, a11yTestNode()))
		a.setActiveDescendant(second)
		a.nodes.pop()
		a.nodes.pop()
	})
}

func TestA11y_ActiveDescendantInUnfocusedSubtreeKeepsRealFocus(t *testing.T) {
	a := a11yTestNewA11y()
	na, nb, nc := a11y.NodeID(1), a11y.NodeID(2), a11y.NodeID(3)
	a11yTestAssert(t, a.nodes.push(na, a11yTestNode()))
	a.setFocusable(na, FocusID(0))
	a.setFocus(na)
	a.nodes.pop()
	a11yTestAssert(t, a.nodes.push(nb, a11yTestNode()))
	a11yTestAssert(t, a.nodes.push(nc, a11yTestNode()))
	a.setActiveDescendant(nc)
	a.nodes.pop()
	a.nodes.pop()
	update := a.endFrame(frameDebugInfo{})
	if update.Focus != na {
		t.Fatalf("focus = %v", update.Focus)
	}
	if _, ok := a.debugTreeJSON(); !ok {
		t.Fatal("no debug tree captured")
	}
}

func a11yTestFindNodeByLabel(update a11y.TreeUpdate, label string) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if got, ok := entry.Node.Label(); ok && got == label {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func TestA11y_ImgAndSvgRoleAndInfo(t *testing.T) {
	imgSource := ImageSourceRender{Image: imgTestImage(1)}

	if role, ok := NewImg(imgSource).A11yRole(); ok || role != 0 {
		t.Fatalf("decorative Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	if role, ok := NewSvg().A11yRole(); ok || role != 0 {
		t.Fatalf("decorative Svg A11yRole = (%v, %v), want (0, false)", role, ok)
	}

	if role, ok := NewImg(imgSource).AriaLabel("").A11yRole(); ok || role != 0 {
		t.Fatalf("empty-label Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	emptySvg := NewSvg()
	emptySvg.ID("empty").AriaLabel("")
	if role, ok := emptySvg.A11yRole(); ok || role != 0 {
		t.Fatalf("empty-label Svg A11yRole = (%v, %v), want (0, false)", role, ok)
	}

	genericImg := NewImg(imgSource).AriaLabel("Ignored")
	genericImg.interactivity.overrideRole = Some(a11y.RoleGenericContainer)
	if role, ok := genericImg.A11yRole(); ok || role != 0 {
		t.Fatalf("generic-container Img A11yRole = (%v, %v), want (0, false)", role, ok)
	}
	genericSvg := NewSvg()
	genericSvg.ID("generic").AriaLabel("Ignored")
	genericSvg.interactivity.overrideRole = Some(a11y.RoleGenericContainer)
	if role, ok := genericSvg.A11yRole(); ok || role != 0 {
		t.Fatalf("generic-container Svg A11yRole = (%v, %v), want (0, false)", role, ok)
	}

	if role, ok := NewImg(imgSource).AriaLabel("Status").A11yRole(); !ok || role != a11y.RoleImage {
		t.Fatalf("labeled Img A11yRole = (%v, %v), want (RoleImage, true)", role, ok)
	}
	labeledSvg := NewSvg()
	labeledSvg.ID("labeled").AriaLabel("Status")
	if role, ok := labeledSvg.A11yRole(); !ok || role != a11y.RoleImage {
		t.Fatalf("labeled Svg A11yRole = (%v, %v), want (RoleImage, true)", role, ok)
	}

	if role, ok := NewImg(imgSource).Role(a11y.RoleButton).AriaLabel("Close").A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("button Img A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}
	buttonSvg := NewSvg()
	buttonSvg.ID("btn").Role(a11y.RoleButton).AriaLabel("Close")
	if role, ok := buttonSvg.A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("button Svg A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}
	if role, ok := NewImg(imgSource).Role(a11y.RoleButton).A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("unlabeled button Img A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}
	unlabeledBtnSvg := NewSvg()
	unlabeledBtnSvg.ID("unlabeled-btn").Role(a11y.RoleButton)
	if role, ok := unlabeledBtnSvg.A11yRole(); !ok || role != a11y.RoleButton {
		t.Fatalf("unlabeled button Svg A11yRole = (%v, %v), want (RoleButton, true)", role, ok)
	}

	img := NewImg(imgSource).AriaLabel("Photo").AriaDescription("Profile picture").AriaDisabled(true)
	imgNode := a11y.NewNode(a11y.RoleImage)
	img.WriteA11yInfo(&imgNode)
	if label, ok := imgNode.Label(); !ok || label != "Photo" {
		t.Fatalf("img label = %q (%v)", label, ok)
	}
	if desc, ok := imgNode.Description(); !ok || desc != "Profile picture" {
		t.Fatalf("img description = %q (%v)", desc, ok)
	}
	if !imgNode.IsDisabled() {
		t.Fatal("img disabled not written")
	}

	svg := NewSvg()
	svg.ID("info").AriaLabel("Icon").AriaDescription("Warning icon").AriaDisabled(true)
	svgNode := a11y.NewNode(a11y.RoleImage)
	svg.WriteA11yInfo(&svgNode)
	if label, ok := svgNode.Label(); !ok || label != "Icon" {
		t.Fatalf("svg label = %q (%v)", label, ok)
	}
	if desc, ok := svgNode.Description(); !ok || desc != "Warning icon" {
		t.Fatalf("svg description = %q (%v)", desc, ok)
	}
	if !svgNode.IsDisabled() {
		t.Fatal("svg disabled not written")
	}
}

type a11yGraphicsTestView struct {
	img             *RenderImage
	imgFocus        FocusHandle
	svgFocus        FocusHandle
	labeledSvgFocus FocusHandle
	imgClicks       int
	svgClicks       int
}

func (v *a11yGraphicsTestView) Drop(_ *App) {
	v.imgFocus.Release()
	v.svgFocus.Release()
	v.labeledSvgFocus.Release()
}

func (v *a11yGraphicsTestView) Render(_ *Window, cx *Context[a11yGraphicsTestView]) IntoElement {
	imgSrc := ImageSourceRender{Image: v.img}
	return NewDiv().
		Child(NewImg(imgSrc).ID("labeled-img").AriaLabel("Status")).
		Child(NewSvg().Data(svgTestSquareSvg).Size(Px(16)).TextColor(Red()).ID("labeled-svg").AriaLabel("Status Icon").TrackFocus(v.labeledSvgFocus)).
		Child(
			NewImg(imgSrc).
				ID("btn-img").
				Role(a11y.RoleButton).
				AriaLabel("Close Image").
				TrackFocus(v.imgFocus).
				OnClick(cx.Listener(func(this *a11yGraphicsTestView, _ *ClickEvent, _ *Window, _ *Context[a11yGraphicsTestView]) {
					this.imgClicks++
				})),
		).
		Child(
			NewSvg().
				Data(svgTestSquareSvg).
				Size(Px(16)).
				TextColor(Red()).
				ID("btn-svg").
				Role(a11y.RoleButton).
				AriaLabel("Close SVG").
				TrackFocus(v.svgFocus).
				OnClick(cx.Listener(func(this *a11yGraphicsTestView, _ *ClickEvent, _ *Window, _ *Context[a11yGraphicsTestView]) {
					this.svgClicks++
				})),
		).
		Child(NewImg(imgSrc).ID("decorative-img")).
		Child(NewImg(imgSrc).ID("empty-label-img").AriaLabel("")).
		Child(NewSvg().Data(svgTestSquareSvg).Size(Px(16)).TextColor(Red()).ID("decorative-svg")).
		Child(NewSvg().Data(svgTestSquareSvg).Size(Px(16)).TextColor(Red()).ID("empty-label-svg").AriaLabel("")).
		Child(NewImg(imgSrc).AriaLabel("NoID Img"))
}

func TestA11y_ImgAndSvgTreeNodes(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, cx *Context[a11yGraphicsTestView]) *a11yGraphicsTestView {
			return &a11yGraphicsTestView{
				img:             imgTestImage(1),
				imgFocus:        cx.FocusHandle(),
				svgFocus:        cx.FocusHandle(),
				labeledSvgFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		if len(update.Nodes) != 5 {
			t.Fatalf("node count = %d, want 5", len(update.Nodes))
		}

		for _, tc := range []struct {
			label string
			role  a11y.Role
		}{
			{"Status", a11y.RoleImage},
			{"Status Icon", a11y.RoleImage},
			{"Close Image", a11y.RoleButton},
			{"Close SVG", a11y.RoleButton},
		} {
			_, node, found := a11yTestFindNodeByLabel(update, tc.label)
			if !found {
				t.Fatalf("missing node %q", tc.label)
			}
			if node.Role() != tc.role {
				t.Fatalf("%q role = %v, want %v", tc.label, node.Role(), tc.role)
			}
		}

		if _, _, found := a11yTestFindNodeByLabel(update, "NoID Img"); found {
			t.Fatal("unexpected node NoID Img in a11y tree")
		}

		imgBtnID, imgBtn, _ := a11yTestFindNodeByLabel(update, "Close Image")
		if !imgBtn.SupportsAction(a11y.ActionClick) || !imgBtn.SupportsAction(a11y.ActionFocus) {
			t.Fatal("interactive Img missing ActionClick or ActionFocus")
		}
		svgBtnID, svgBtn, _ := a11yTestFindNodeByLabel(update, "Close SVG")
		if !svgBtn.SupportsAction(a11y.ActionClick) || !svgBtn.SupportsAction(a11y.ActionFocus) {
			t.Fatal("interactive Svg missing ActionClick or ActionFocus")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: imgBtnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: svgBtnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()

		clicks := view.ReadWith(tcx, func(v *a11yGraphicsTestView, _ *App) [2]int {
			return [2]int{v.imgClicks, v.svgClicks}
		})
		if clicks != [2]int{1, 1} {
			t.Fatalf("clicks = %v, want [1 1]", clicks)
		}
	})
}

func TestA11y_FocusedImgAndSvg(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, cx *Context[a11yGraphicsTestView]) *a11yGraphicsTestView {
			return &a11yGraphicsTestView{
				img:             imgTestImage(1),
				imgFocus:        cx.FocusHandle(),
				svgFocus:        cx.FocusHandle(),
				labeledSvgFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()

		cx.Update(func(window *Window, cx *App) {
			window.ActivateWindow()
			imgFocus := view.Read(cx).imgFocus
			window.Focus(imgFocus, cx)
		})
		cx.ActivateA11y()

		checkFocused := func(label string) {
			t.Helper()
			update, ok := cx.LastA11yTreeUpdate()
			if !ok {
				t.Fatalf("missing a11y tree update for %q", label)
			}
			nodeID, _, found := a11yTestFindNodeByLabel(update, label)
			if !found {
				t.Fatalf("missing %q node", label)
			}
			if update.Focus != nodeID {
				t.Fatalf("update.Focus for %q = %v, want %v", label, update.Focus, nodeID)
			}
			cx.Update(func(window *Window, _ *App) {
				if window.a11y.lastFocusWithoutNode.IsSome() {
					t.Fatalf("unexpected noteFocusWithoutNode for focused %q: %v", label, window.a11y.lastFocusWithoutNode)
				}
			})
		}

		checkFocused("Close Image")

		cx.Update(func(window *Window, cx *App) {
			svgFocus := view.Read(cx).svgFocus
			window.Focus(svgFocus, cx)
		})
		cx.Refresh()
		checkFocused("Close SVG")

		cx.Update(func(window *Window, cx *App) {
			labeledSvgFocus := view.Read(cx).labeledSvgFocus
			window.Focus(labeledSvgFocus, cx)
		})
		cx.Refresh()
		checkFocused("Status Icon")
	})
}

type a11yImgFallbackView struct{}

func (v *a11yImgFallbackView) Render(_ *Window, _ *Context[a11yImgFallbackView]) IntoElement {
	failingSource := ImageSourceCustom{
		Load: func(_ *Window, _ *App) (*RenderImage, bool, error) {
			return nil, true, &ImageCacheError{Kind: ImageCacheErrorKindOther}
		},
	}
	return NewDiv().Child(
		NewImg(failingSource).
			WithFallback(func() AnyElement {
				return NewDiv().ID("fallback").Role(a11y.RoleLabel).AriaLabel("Fallback Text").IntoAnyElement()
			}).
			ID("failing-img").
			AriaLabel("Avatar"),
	)
}

func TestA11y_ImgReplacementNestsUnderImgNode(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, _ *Context[a11yImgFallbackView]) *a11yImgFallbackView {
			return &a11yImgFallbackView{}
		})
		defer view.Release()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		_, imgNode, found := a11yTestFindNodeByLabel(update, "Avatar")
		if !found {
			t.Fatal("missing Avatar node")
		}
		if imgNode.Role() != a11y.RoleImage {
			t.Fatalf("Avatar role = %v, want RoleImage", imgNode.Role())
		}
		fallbackID, _, found := a11yTestFindNodeByLabel(update, "Fallback Text")
		if !found {
			t.Fatal("missing Fallback Text node")
		}
		children := imgNode.Children()
		if len(children) != 1 || children[0] != fallbackID {
			t.Fatalf("Avatar children = %v, want [%v]", children, fallbackID)
		}
	})
}

type a11yExtendedAriaView struct{}

func (v *a11yExtendedAriaView) Render(_ *Window, _ *Context[a11yExtendedAriaView]) IntoElement {
	return NewDiv().
		Child(
			NewDiv().
				ID("email-label").
				AccessibilityID("auth.email-label").
				Role(a11y.RoleLabel).
				AriaLabel("Email"),
		).
		Child(
			NewDiv().
				ID("email-input").
				Role(a11y.RoleTextInput).
				AriaLabel("Email Input").
				AriaBusy(true).
				AriaLive(a11y.LivePolite).
				AriaLiveAtomic(true).
				AriaRequired(true).
				AriaInvalid(true).
				AriaCurrent(a11y.AriaCurrentStep).
				AriaHasPopup(a11y.HasPopupListbox).
				AriaMultiselectable(true).
				AriaRoleDescription("email box").
				AriaTooltip("Enter email").
				AriaDisabled(true).
				AriaReadOnly(true).
				AriaLabelledBy("auth.email-label").
				AriaDescribedBy("email-help").
				AriaControls("email-popup").
				AriaErrorMessage("auth.email-error"),
		).
		Child(
			NewDiv().
				ID("email-help").
				Role(a11y.RoleLabel).
				AriaLabel("Work email"),
		).
		Child(
			NewDiv().
				ID("email-popup").
				Role(a11y.RoleListBox).
				AriaLabel("Suggestions"),
		).
		Child(
			NewDiv().
				ID("email-err").
				AccessibilityID("auth.email-error").
				Role(a11y.RoleAlert).
				AriaLabel("Invalid email"),
		).
		Child(
			NewDiv().
				ID("valid-input").
				Role(a11y.RoleTextInput).
				AriaLabel("Valid Input").
				AriaInvalid(true).
				AriaInvalid(false).
				AriaHidden(true),
		)
}

func TestA11y_StatefulInteractiveExtendedAriaAndDebugJSON(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, _ *Context[a11yExtendedAriaView]) *a11yExtendedAriaView {
			return &a11yExtendedAriaView{}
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
		helpID, _, found := a11yTestFindNodeByLabel(update, "Work email")
		if !found {
			t.Fatal("missing Work email node")
		}
		popupID, _, found := a11yTestFindNodeByLabel(update, "Suggestions")
		if !found {
			t.Fatal("missing Suggestions node")
		}
		errID, _, found := a11yTestFindNodeByLabel(update, "Invalid email")
		if !found {
			t.Fatal("missing Invalid email node")
		}
		_, input, found := a11yTestFindNodeByLabel(update, "Email Input")
		if !found {
			t.Fatal("missing Email Input node")
		}
		if !input.IsBusy() || !input.IsLiveAtomic() || !input.IsRequired() || !input.IsMultiselectable() || !input.IsDisabled() || !input.IsReadOnly() {
			t.Fatalf("missing boolean aria states on input")
		}
		if inv, ok := input.Invalid(); !ok || inv != a11y.InvalidTrue {
			t.Fatalf("invalid = (%v, %v)", inv, ok)
		}
		if cur, ok := input.AriaCurrent(); !ok || cur != a11y.AriaCurrentStep {
			t.Fatalf("current = (%v, %v)", cur, ok)
		}
		if popup, ok := input.HasPopup(); !ok || popup != a11y.HasPopupListbox {
			t.Fatalf("hasPopup = (%v, %v)", popup, ok)
		}
		if desc, ok := input.RoleDescription(); !ok || desc != "email box" {
			t.Fatalf("roleDescription = (%q, %v)", desc, ok)
		}
		if tip, ok := input.Tooltip(); !ok || tip != "Enter email" {
			t.Fatalf("tooltip = (%q, %v)", tip, ok)
		}
		if got := input.LabelledBy(); len(got) != 1 || got[0] != labelID {
			t.Fatalf("labelledBy = %v, want [%v]", got, labelID)
		}
		if got := input.DescribedBy(); len(got) != 1 || got[0] != helpID {
			t.Fatalf("describedBy = %v, want [%v]", got, helpID)
		}
		if got := input.Controls(); len(got) != 1 || got[0] != popupID {
			t.Fatalf("controls = %v, want [%v]", got, popupID)
		}
		if got, ok := input.ErrorMessage(); !ok || got != errID {
			t.Fatalf("errorMessage = (%v, %v), want (%v, true)", got, ok, errID)
		}

		_, validInput, found := a11yTestFindNodeByLabel(update, "Valid Input")
		if !found {
			t.Fatal("missing Valid Input node")
		}
		if _, ok := validInput.Invalid(); ok {
			t.Fatal("AriaInvalid(false) did not clear invalid state")
		}
		if !validInput.IsHidden() {
			t.Fatal("AriaHidden(true) did not set hidden")
		}

		var debugJSON string
		var debugOK bool
		cx.Update(func(window *Window, _ *App) {
			debugJSON, debugOK = window.a11y.debugTreeJSON()
		})
		if !debugOK {
			t.Fatal("missing debug tree JSON")
		}
		for _, want := range []string{
			`"disabled": true`,
			`"read_only": true`,
			`"hidden": true`,
			`"busy": true`,
			`"live": "Polite"`,
			`"live_atomic": true`,
			`"required": true`,
			`"invalid": "True"`,
			`"aria_current": "Step"`,
			`"has_popup": "Listbox"`,
			`"multiselectable": true`,
			`"labelled_by":`,
			`"described_by":`,
			`"controls":`,
			`"error_message":`,
		} {
			if !strings.Contains(debugJSON, want) {
				t.Fatalf("debug JSON missing %s:\n%s", want, debugJSON)
			}
		}
	})
}

type a11yModalTestView struct {
	openModal   bool
	openNested  bool
	hiddenModal bool
	bgFocus     FocusHandle
	modalFocus  FocusHandle
	nestedFocus FocusHandle
}

func (v *a11yModalTestView) Drop(_ *App) {
	v.bgFocus.Release()
	v.modalFocus.Release()
	v.nestedFocus.Release()
}

func (v *a11yModalTestView) Render(_ *Window, _ *Context[a11yModalTestView]) IntoElement {
	root := NewDiv().
		Child(
			NewDiv().
				ID("bg-panel").
				Role(a11y.RoleGroup).
				AriaLabel("Background Panel").
				Child(
					NewDiv().
						ID("bg-btn").
						Role(a11y.RoleButton).
						AriaLabel("Background Button").
						TrackFocus(v.bgFocus),
				),
		)
	if v.openModal {
		modal := NewDiv().
			ID("modal-dialog").
			Role(a11y.RoleDialog).
			AriaLabel("Primary Modal").
			AriaModal(true).
			AriaHidden(v.hiddenModal).
			Child(
				NewDiv().
					ID("modal-btn").
					Role(a11y.RoleButton).
					AriaLabel("Modal Action").
					TrackFocus(v.modalFocus),
			)
		if v.openNested {
			modal = modal.Child(
				NewDiv().
					ID("nested-modal").
					Role(a11y.RoleAlertDialog).
					AriaLabel("Confirm Modal").
					AriaModal(true).
					Child(
						NewDiv().
							ID("nested-btn").
							Role(a11y.RoleButton).
							AriaLabel("Confirm Action").
							TrackFocus(v.nestedFocus),
					),
			)
		}
		root = root.Child(modal)
	}
	return root
}

func TestA11y_ModalHidesBackgroundSubtrees(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, cx *Context[a11yModalTestView]) *a11yModalTestView {
			return &a11yModalTestView{
				openModal:   true,
				bgFocus:     cx.FocusHandle(),
				modalFocus:  cx.FocusHandle(),
				nestedFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()

		cx.Update(func(window *Window, cx *App) {
			window.ActivateWindow()
			window.Focus(view.Read(cx).bgFocus, cx)
		})
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing tree update")
		}
		_, bgPanel, _ := a11yTestFindNodeByLabel(update, "Background Panel")
		_, bgBtn, _ := a11yTestFindNodeByLabel(update, "Background Button")
		modalID, modalNode, _ := a11yTestFindNodeByLabel(update, "Primary Modal")
		_, modalBtn, _ := a11yTestFindNodeByLabel(update, "Modal Action")

		if !bgPanel.IsHidden() || !bgBtn.IsHidden() {
			t.Fatal("background nodes should be hidden while modal is open")
		}
		if modalNode.IsHidden() || modalBtn.IsHidden() {
			t.Fatal("active modal and its children must remain visible")
		}
		if update.Focus != modalID {
			t.Fatalf("background focus should redirect to modal %v, got %v", modalID, update.Focus)
		}

		cx.Update(func(window *Window, cx *App) {
			window.Focus(view.Read(cx).modalFocus, cx)
		})
		cx.Refresh()
		update, _ = cx.LastA11yTreeUpdate()
		modalBtnID, _, _ := a11yTestFindNodeByLabel(update, "Modal Action")
		if update.Focus != modalBtnID {
			t.Fatalf("modal child focus = %v, want %v", update.Focus, modalBtnID)
		}

		view.Update(tcx, func(v *a11yModalTestView, cx *Context[a11yModalTestView]) {
			v.openNested = true
			cx.Notify()
		})
		cx.Refresh()
		update, _ = cx.LastA11yTreeUpdate()
		_, bgBtn, _ = a11yTestFindNodeByLabel(update, "Background Button")
		_, primaryModal, _ := a11yTestFindNodeByLabel(update, "Primary Modal")
		_, primaryBtn, _ := a11yTestFindNodeByLabel(update, "Modal Action")
		nestedID, nestedModal, _ := a11yTestFindNodeByLabel(update, "Confirm Modal")
		_, nestedBtn, _ := a11yTestFindNodeByLabel(update, "Confirm Action")
		if !bgBtn.IsHidden() || !primaryBtn.IsHidden() {
			t.Fatal("background and outer modal sibling should be hidden when nested modal is active")
		}
		if primaryModal.IsHidden() {
			t.Fatal("ancestor of nested modal must stay unhidden for tree connectivity")
		}
		if nestedModal.IsHidden() || nestedBtn.IsHidden() {
			t.Fatal("nested modal subtree must stay visible")
		}
		if update.Focus != nestedID {
			t.Fatalf("outer modal focus should redirect to nested modal %v, got %v", nestedID, update.Focus)
		}

		view.Update(tcx, func(v *a11yModalTestView, cx *Context[a11yModalTestView]) {
			v.openNested = false
			v.hiddenModal = true
			cx.Notify()
		})
		cx.Refresh()
		update, _ = cx.LastA11yTreeUpdate()
		_, bgPanel, _ = a11yTestFindNodeByLabel(update, "Background Panel")
		_, bgBtn, _ = a11yTestFindNodeByLabel(update, "Background Button")
		if bgPanel.IsHidden() || bgBtn.IsHidden() {
			t.Fatal("hidden modal must not hide background nodes")
		}

		view.Update(tcx, func(v *a11yModalTestView, cx *Context[a11yModalTestView]) {
			v.openModal = false
			v.hiddenModal = false
			cx.Notify()
		})
		cx.Refresh()
		update, _ = cx.LastA11yTreeUpdate()
		_, bgPanel, _ = a11yTestFindNodeByLabel(update, "Background Panel")
		_, bgBtn, _ = a11yTestFindNodeByLabel(update, "Background Button")
		if bgPanel.IsHidden() || bgBtn.IsHidden() {
			t.Fatal("closing modal must restore background visibility")
		}
	})
}

func TestTooltip_HoverableWaitingForHidePreservesFlags(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(_ *Window, _ *Context[EmptyView]) *EmptyView {
			return &EmptyView{}
		})
		defer view.Release()

		cx.Update(func(window *Window, cx *App) {
			tooltipView := AnyViewFromEntity(cx.New(func(*Context[EmptyView]) *EmptyView { return &EmptyView{} }))
			cell := &activeTooltipCell{
				value: Some(activeTooltipState{
					kind:        activeTooltipVisible,
					tooltip:     AnyTooltip{View: tooltipView},
					isHoverable: true,
					byFocus:     true,
				}),
			}
			defer func() {
				if taken, ok := cell.take().Get(); ok {
					taken.drop()
				}
			}()

			bounds := Bounds[Pixels]{Origin: Point[Pixels]{X: 100, Y: 100}, Size: Size[Pixels]{Width: 50, Height: 20}}
			visible := handleTooltipCheckVisibleAndUpdate(cell, true, func(*Window) bool { return false }, bounds, window, cx)
			if !visible {
				t.Fatal("hoverable tooltip should stay active during hide grace window")
			}
			state, ok := cell.value.Get()
			if !ok || state.kind != activeTooltipWaitingForHide {
				t.Fatalf("state kind = %v (ok=%v), want activeTooltipWaitingForHide", state.kind, ok)
			}
			if !state.isHoverable || !state.byFocus {
				t.Fatalf("waiting-for-hide dropped flags: isHoverable=%v byFocus=%v", state.isHoverable, state.byFocus)
			}

			visible = handleTooltipCheckVisibleAndUpdate(cell, true, func(*Window) bool { return true }, bounds, window, cx)
			if !visible {
				t.Fatal("re-hovered tooltip should remain visible")
			}
			state, ok = cell.value.Get()
			if !ok || state.kind != activeTooltipVisible || !state.isHoverable || !state.byFocus {
				t.Fatalf("cancel-hide state = %+v (ok=%v)", state, ok)
			}
		})
		cx.RunUntilParked()
	})
}
