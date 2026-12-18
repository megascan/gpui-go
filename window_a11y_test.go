package gpui

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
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

type a11yTestRenderView struct {
	render func(window *Window, cx *Context[a11yTestRenderView]) IntoElement
}

func (v *a11yTestRenderView) Render(window *Window, cx *Context[a11yTestRenderView]) IntoElement {
	return v.render(window, cx)
}

func a11yTestFindByAuthorID(t *testing.T, update a11y.TreeUpdate, authorID string) (a11y.NodeID, a11y.Node) {
	t.Helper()
	for _, entry := range update.Nodes {
		if id, ok := entry.Node.AuthorID(); ok && id == authorID {
			return entry.ID, entry.Node
		}
	}
	t.Fatalf("a11y node with author id %q not found in tree update", authorID)
	return 0, a11y.Node{}
}

func TestA11y_DivAriaStatesAndEnums(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("all-on").
								Role(a11y.RoleTextInput).
								AccessibilityID("all-on").
								AriaRequired(true).
								AriaInvalid(a11y.InvalidTrue).
								AriaCurrent(a11y.AriaCurrentPage).
								AriaBusy(true).
								AriaLiveAtomic(true).
								AriaSort(a11y.SortDirectionAscending),
						).
						Child(
							NewDiv().
								ID("all-off").
								Role(a11y.RoleTextInput).
								AccessibilityID("all-off").
								AriaRequired(false).
								AriaBusy(false).
								AriaLiveAtomic(false),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		_, onNode := a11yTestFindByAuthorID(t, update, "all-on")
		if !onNode.IsRequired() {
			t.Fatal("expected IsRequired() == true")
		}
		if invalid, ok := onNode.Invalid(); !ok || invalid != a11y.InvalidTrue {
			t.Fatalf("Invalid() = %v (%v), want InvalidTrue", invalid, ok)
		}
		if current, ok := onNode.AriaCurrent(); !ok || current != a11y.AriaCurrentPage {
			t.Fatalf("AriaCurrent() = %v (%v), want AriaCurrentPage", current, ok)
		}
		if !onNode.IsBusy() {
			t.Fatal("expected IsBusy() == true")
		}
		if !onNode.IsLiveAtomic() {
			t.Fatal("expected IsLiveAtomic() == true")
		}
		if sort, ok := onNode.SortDirection(); !ok || sort != a11y.SortDirectionAscending {
			t.Fatalf("SortDirection() = %v (%v), want SortDirectionAscending", sort, ok)
		}

		_, offNode := a11yTestFindByAuthorID(t, update, "all-off")
		if offNode.IsRequired() {
			t.Fatal("AriaRequired(false) should not set Required flag")
		}
		if offNode.IsBusy() {
			t.Fatal("AriaBusy(false) should not set Busy flag")
		}
		if offNode.IsLiveAtomic() {
			t.Fatal("AriaLiveAtomic(false) should not set LiveAtomic flag")
		}
	})
}

func TestA11y_DivAriaRelationshipsForwardAndBackward(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("label-before").
								Role(a11y.RoleLabel).
								AccessibilityID("email-label").
								AriaValue("Email address"),
						).
						Child(
							NewDiv().
								ID("hint-before").
								Role(a11y.RoleLabel).
								AccessibilityID("email-hint").
								AriaValue("Use your work email"),
						).
						Child(
							NewDiv().
								ID("email-input").
								Role(a11y.RoleTextInput).
								AccessibilityID("email-input").
								AriaRequired(true).
								AriaInvalid(a11y.InvalidTrue).
								AriaLabelledBy("email-label", "email-suffix").
								AriaDescribedBy("email-hint", "email-more-hint").
								AriaControls("email-suggestions", "email-preview").
								AriaErrorMessage("email-error"),
						).
						Child(
							NewDiv().
								ID("label-after").
								Role(a11y.RoleLabel).
								AccessibilityID("email-suffix").
								AriaValue("(required)"),
						).
						Child(
							NewDiv().
								ID("hint-after").
								Role(a11y.RoleLabel).
								AccessibilityID("email-more-hint").
								AriaValue("Example: ada@example.com"),
						).
						Child(
							NewDiv().
								ID("panel-after-1").
								Role(a11y.RoleListBox).
								AccessibilityID("email-suggestions"),
						).
						Child(
							NewDiv().
								ID("panel-after-2").
								Role(a11y.RoleGroup).
								AccessibilityID("email-preview"),
						).
						Child(
							NewDiv().
								ID("error-after").
								Role(a11y.RoleAlert).
								AccessibilityID("email-error").
								AriaLabel("Enter a valid email address"),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		labelBeforeID, _ := a11yTestFindByAuthorID(t, update, "email-label")
		labelAfterID, _ := a11yTestFindByAuthorID(t, update, "email-suffix")
		hintBeforeID, _ := a11yTestFindByAuthorID(t, update, "email-hint")
		hintAfterID, _ := a11yTestFindByAuthorID(t, update, "email-more-hint")
		panel1ID, _ := a11yTestFindByAuthorID(t, update, "email-suggestions")
		panel2ID, _ := a11yTestFindByAuthorID(t, update, "email-preview")
		errorID, _ := a11yTestFindByAuthorID(t, update, "email-error")
		inputID, inputNode := a11yTestFindByAuthorID(t, update, "email-input")

		wantLabelledBy := []a11y.NodeID{labelBeforeID, labelAfterID}
		if got := inputNode.LabelledBy(); !slices.Equal(got, wantLabelledBy) {
			t.Fatalf("LabelledBy() = %v, want %v", got, wantLabelledBy)
		}
		wantDescribedBy := []a11y.NodeID{hintBeforeID, hintAfterID}
		if got := inputNode.DescribedBy(); !slices.Equal(got, wantDescribedBy) {
			t.Fatalf("DescribedBy() = %v, want %v", got, wantDescribedBy)
		}
		wantControls := []a11y.NodeID{panel1ID, panel2ID}
		if got := inputNode.Controls(); !slices.Equal(got, wantControls) {
			t.Fatalf("Controls() = %v, want %v", got, wantControls)
		}
		if got, ok := inputNode.ErrorMessage(); !ok || got != errorID {
			t.Fatalf("ErrorMessage() = %v (%v), want %v", got, ok, errorID)
		}

		tree := consumer.NewTree(update, true)
		consumerNode, ok := tree.State().NodeByTreeLocalID(inputID, a11y.TreeIDRoot())
		if !ok {
			t.Fatal("input node missing from consumer tree")
		}
		if label, ok := consumerNode.Label(); !ok || label != "Email address (required)" {
			t.Fatalf("consumer Label() = %q (%v), want %q", label, ok, "Email address (required)")
		}
	})
}

func TestA11y_DivAriaUnresolvedRelationshipsAndConsumer(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("known-label").
								Role(a11y.RoleLabel).
								AccessibilityID("known-label").
								AriaValue("Username"),
						).
						Child(
							NewDiv().
								ID("field").
								Role(a11y.RoleTextInput).
								AccessibilityID("field").
								AriaLabelledBy("known-label", "missing-label").
								AriaDescribedBy("missing-desc").
								AriaControls("missing-panel").
								AriaErrorMessage("missing-error"),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		knownLabelID, _ := a11yTestFindByAuthorID(t, update, "known-label")
		fieldID, fieldNode := a11yTestFindByAuthorID(t, update, "field")

		if got := fieldNode.LabelledBy(); !slices.Equal(got, []a11y.NodeID{knownLabelID}) {
			t.Fatalf("LabelledBy() = %v, want [%v]", got, knownLabelID)
		}
		if got := fieldNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("DescribedBy() = %v, want empty", got)
		}
		if got := fieldNode.Controls(); len(got) != 0 {
			t.Fatalf("Controls() = %v, want empty", got)
		}
		if got, ok := fieldNode.ErrorMessage(); ok {
			t.Fatalf("ErrorMessage() = %v, want absent", got)
		}

		tree := consumer.NewTree(update, true)
		consumerNode, ok := tree.State().NodeByTreeLocalID(fieldID, a11y.TreeIDRoot())
		if !ok {
			t.Fatal("field node missing from consumer tree")
		}
		if label, ok := consumerNode.Label(); !ok || label != "Username" {
			t.Fatalf("consumer Label() = %q (%v), want %q", label, ok, "Username")
		}
	})
}

func TestA11y_RepairTreeUpdateStripsDanglingRelations(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, 2})

	validTarget := a11y.NewNode(a11y.RoleLabel)
	validTarget.SetValue("Valid")

	source := a11y.NewNode(a11y.RoleTextInput)
	source.SetLabelledBy([]a11y.NodeID{2, 999})
	source.SetDescribedBy([]a11y.NodeID{888})
	source.SetControls([]a11y.NodeID{777, 2})
	source.SetErrorMessage(666)

	repaired := repairTreeUpdate(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: rootNodeID, Node: root},
			{ID: 1, Node: source},
			{ID: 2, Node: validTarget},
		},
		Tree:   Some(a11y.NewTree(rootNodeID)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  rootNodeID,
	})

	var repairedSource a11y.Node
	for _, entry := range repaired.Nodes {
		if entry.ID == 1 {
			repairedSource = entry.Node
		}
	}
	if got := repairedSource.LabelledBy(); !slices.Equal(got, []a11y.NodeID{2}) {
		t.Fatalf("repaired LabelledBy() = %v, want [2]", got)
	}
	if got := repairedSource.DescribedBy(); len(got) != 0 {
		t.Fatalf("repaired DescribedBy() = %v, want empty", got)
	}
	if got := repairedSource.Controls(); !slices.Equal(got, []a11y.NodeID{2}) {
		t.Fatalf("repaired Controls() = %v, want [2]", got)
	}
	if got, ok := repairedSource.ErrorMessage(); ok {
		t.Fatalf("repaired ErrorMessage() = %v, want absent", got)
	}
}

func TestA11y_DuplicateAuthorIDPanicsInDebugAndFallsBackInRelease(t *testing.T) {
	var update a11y.TreeUpdate
	a11yTestShouldPanicInDebug(t, "Duplicate a11y author id", func() {
		builder := a11yTestNewBuilder()
		first := a11y.NewNode(a11y.RoleLabel)
		first.SetAuthorID("dup-id")
		second := a11y.NewNode(a11y.RoleLabel)
		second.SetAuthorID("dup-id")
		source := a11y.NewNode(a11y.RoleTextInput)

		a11yTestAssert(t, builder.push(1, first))
		builder.pop()
		a11yTestAssert(t, builder.push(2, second))
		builder.pop()
		a11yTestAssert(t, builder.push(3, source))
		builder.recordPendingRelations(3, a11yPendingRelations{
			labelledBy: []SharedString{"dup-id"},
		})
		builder.pop()
		update = builder.finalize()
	})
	if !gpuiutil.DebugAssertions {
		for _, entry := range update.Nodes {
			if entry.ID == 3 {
				if got := entry.Node.LabelledBy(); !slices.Equal(got, []a11y.NodeID{1}) {
					t.Fatalf("release fallback LabelledBy() = %v, want [1]", got)
				}
				return
			}
		}
		t.Fatal("source node missing from release tree update")
	}
}

func TestA11y_InactiveSkipsRelationResolution(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[a11yTestRenderView]) *a11yTestRenderView {
			return &a11yTestRenderView{
				render: func(_ *Window, _ *Context[a11yTestRenderView]) IntoElement {
					return NewDiv().
						Child(
							NewDiv().
								ID("dup-1").
								Role(a11y.RoleLabel).
								AccessibilityID("same-id"),
						).
						Child(
							NewDiv().
								ID("dup-2").
								Role(a11y.RoleLabel).
								AccessibilityID("same-id").
								AriaLabelledBy("same-id"),
						)
				},
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		if _, ok := cx.LastA11yTreeUpdate(); ok {
			t.Fatal("expected no a11y tree update while inactive")
		}
	})
}
