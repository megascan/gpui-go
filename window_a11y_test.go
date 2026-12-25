package gpui

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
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

type a11yDropOrderWindow struct {
	*TestWindow
	onClose func()
}

func (w *a11yDropOrderWindow) Close() {
	if w.onClose != nil {
		w.onClose()
	}
}

type a11yCaptureLogHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *a11yCaptureLogHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return true
}

func (h *a11yCaptureLogHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	h.records = append(h.records, r.Clone())
	h.mu.Unlock()
	return nil
}

func (h *a11yCaptureLogHandler) WithAttrs(_ []slog.Attr) slog.Handler {
	return h
}

func (h *a11yCaptureLogHandler) WithGroup(_ string) slog.Handler {
	return h
}

func (h *a11yCaptureLogHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.records)
}

func TestA11y_DropClosesPlatformWindowBeforeA11yChannels(t *testing.T) {
	var order []string
	pw := &a11yDropOrderWindow{
		TestWindow: newTestWindowFromState(&testWindowState{}),
		onClose: func() {
			order = append(order, "platformWindow.Close")
		},
	}

	w := &Window{
		platformWindow: pw,
		renderedFrame:  newFrame(&dispatchTree{}),
		nextFrame:      newFrame(&dispatchTree{}),
		closeA11yChannels: func() {
			order = append(order, "closeA11yChannels")
		},
	}
	w.drop()

	expected := []string{"platformWindow.Close", "closeA11yChannels"}
	if !slices.Equal(order, expected) {
		t.Fatalf("drop order = %v, want %v", order, expected)
	}
	if w.closeA11yChannels != nil {
		t.Fatal("closeA11yChannels should be cleared after drop")
	}
}

func TestA11y_LateCallbacksAfterWindowDropAreNoOps(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		handle := windowTestAddEmpty(cx)
		var testWin *TestWindow
		var activeFlag *atomic.Bool
		windowTestMust(handle.Update(cx, func(_ *windowTestEmptyView, window *Window, _ *Context[windowTestEmptyView]) {
			testWin = window.platformWindow.AsTest()
			activeFlag = window.a11y.activeFlag
			window.RemoveWindow()
		}))
		cx.RunUntilParked()

		if activeFlag.Load() {
			t.Fatal("a11yActiveFlag should be false before late callbacks")
		}

		capture := &a11yCaptureLogHandler{}
		prevLogger := slog.Default()
		slog.SetDefault(slog.New(capture))
		defer slog.SetDefault(prevLogger)

		update, ok := testWin.ActivateA11y()
		if ok {
			t.Fatal("ActivateA11y should return ok == false after window drop")
		}
		if len(update.Nodes) != 0 || update.Tree.IsSome() {
			t.Fatalf("ActivateA11y returned non-empty update: %#v", update)
		}
		if activeFlag.Load() {
			t.Fatal("a11yActiveFlag should remain false after late ActivateA11y")
		}

		testWin.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: rootNodeID,
		})
		testWin.DeactivateA11y()

		if activeFlag.Load() {
			t.Fatal("a11yActiveFlag should remain false after late DeactivateA11y")
		}
		if n := capture.count(); n != 0 {
			t.Fatalf("expected zero log records for late callbacks, got %d", n)
		}
	})
}

func TestA11y_ConcurrentCallbacksAndTeardown(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		handle := windowTestAddEmpty(cx)
		var testWin *TestWindow
		windowTestMust(handle.Update(cx, func(_ *windowTestEmptyView, window *Window, _ *Context[windowTestEmptyView]) {
			testWin = window.platformWindow.AsTest()
		}))

		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(3)
			go func() {
				defer wg.Done()
				<-start
				for range 200 {
					_, _ = testWin.ActivateA11y()
				}
			}()
			go func() {
				defer wg.Done()
				<-start
				for range 200 {
					testWin.SimulateA11yAction(a11y.ActionRequest{
						Action:     a11y.ActionClick,
						TargetNode: rootNodeID,
					})
				}
			}()
			go func() {
				defer wg.Done()
				<-start
				for range 200 {
					testWin.DeactivateA11y()
				}
			}()
		}

		close(start)
		windowTestMust(handle.Update(cx, func(_ *windowTestEmptyView, window *Window, _ *Context[windowTestEmptyView]) {
			window.RemoveWindow()
		}))
		wg.Wait()
		cx.RunUntilParked()
	})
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

func a11yTestFindNodeByID(update a11y.TreeUpdate, id a11y.NodeID) (a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.ID == id {
			return entry.Node, true
		}
	}
	return a11y.Node{}, false
}

func TestA11y_ResolveAuthorIDRelationsForwardBackwardMissingAndDuplicate(t *testing.T) {
	builder := a11yTestNewBuilder()

	backID := a11y.NodeID(10)
	backNode := a11y.NewNode(a11y.RoleLabel)
	backNode.SetAuthorID("back-label")
	a11yTestAssert(t, builder.push(backID, backNode))
	builder.pop()

	ctrlID := a11y.NodeID(20)
	ctrlNode := a11y.NewNode(a11y.RoleTextInput)
	a11yTestAssert(t, builder.push(ctrlID, ctrlNode))
	builder.recordPendingRelations(a11yPendingRelations{
		nodeID:       ctrlID,
		labelledBy:   []SharedString{"back-label", "missing-id", "back-label"},
		describedBy:  []SharedString{"fwd-desc", "dup-id"},
		controls:     []SharedString{"fwd-panel"},
		owns:         []SharedString{"fwd-menu"},
		errorMessage: Some(SharedString("fwd-err")),
	})
	builder.pop()

	fwdDescID := a11y.NodeID(30)
	fwdDescNode := a11y.NewNode(a11y.RoleLabel)
	fwdDescNode.SetAuthorID("fwd-desc")
	a11yTestAssert(t, builder.push(fwdDescID, fwdDescNode))
	builder.pop()

	dupFirstID := a11y.NodeID(31)
	dupFirstNode := a11y.NewNode(a11y.RoleLabel)
	dupFirstNode.SetAuthorID("dup-id")
	a11yTestAssert(t, builder.push(dupFirstID, dupFirstNode))
	builder.pop()

	dupSecondID := a11y.NodeID(32)
	dupSecondNode := a11y.NewNode(a11y.RoleLabel)
	dupSecondNode.SetAuthorID("dup-id")
	a11yTestAssert(t, builder.push(dupSecondID, dupSecondNode))
	builder.pop()

	fwdPanelID := a11y.NodeID(40)
	fwdPanelNode := a11y.NewNode(a11y.RoleGroup)
	fwdPanelNode.SetAuthorID("fwd-panel")
	a11yTestAssert(t, builder.push(fwdPanelID, fwdPanelNode))
	builder.pop()

	fwdMenuID := a11y.NodeID(50)
	fwdMenuNode := a11y.NewNode(a11y.RoleMenu)
	fwdMenuNode.SetAuthorID("fwd-menu")
	a11yTestAssert(t, builder.push(fwdMenuID, fwdMenuNode))
	builder.pop()

	fwdErrID := a11y.NodeID(60)
	fwdErrNode := a11y.NewNode(a11y.RoleAlert)
	fwdErrNode.SetAuthorID("fwd-err")
	a11yTestAssert(t, builder.push(fwdErrID, fwdErrNode))
	builder.pop()

	update := builder.finalize()
	got, found := a11yTestFindNodeByID(update, ctrlID)
	if !found {
		t.Fatal("missing control node")
	}
	if !slices.Equal(got.LabelledBy(), []a11y.NodeID{backID}) {
		t.Fatalf("LabelledBy = %v, want [%v]", got.LabelledBy(), backID)
	}
	if !slices.Equal(got.DescribedBy(), []a11y.NodeID{fwdDescID, dupFirstID}) {
		t.Fatalf("DescribedBy = %v, want [%v %v]", got.DescribedBy(), fwdDescID, dupFirstID)
	}
	if !slices.Equal(got.Controls(), []a11y.NodeID{fwdPanelID}) {
		t.Fatalf("Controls = %v, want [%v]", got.Controls(), fwdPanelID)
	}
	if !slices.Equal(got.Owns(), []a11y.NodeID{fwdMenuID}) {
		t.Fatalf("Owns = %v, want [%v]", got.Owns(), fwdMenuID)
	}
	if errID, ok := got.ErrorMessage(); !ok || errID != fwdErrID {
		t.Fatalf("ErrorMessage = (%v, %v), want (%v, true)", errID, ok, fwdErrID)
	}
}

func TestA11y_TooltipLinkAppendsAndDeduplicatesDescribedBy(t *testing.T) {
	builder := a11yTestNewBuilder()

	descID := a11y.NodeID(10)
	descNode := a11y.NewNode(a11y.RoleLabel)
	descNode.SetAuthorID("desc")
	a11yTestAssert(t, builder.push(descID, descNode))
	builder.pop()

	triggerID := a11y.NodeID(20)
	a11yTestAssert(t, builder.push(triggerID, a11y.NewNode(a11y.RoleButton)))
	builder.recordPendingRelations(a11yPendingRelations{
		nodeID:      triggerID,
		describedBy: []SharedString{"desc"},
	})
	builder.pop()

	tipID := a11y.NodeID(30)
	a11yTestAssert(t, builder.push(tipID, a11y.NewNode(a11y.RoleTooltip)))
	builder.pop()

	builder.recordTooltipLink(triggerID, tipID)
	builder.recordTooltipLink(triggerID, tipID)

	update := builder.finalize()
	got, found := a11yTestFindNodeByID(update, triggerID)
	if !found {
		t.Fatal("missing trigger node")
	}
	if !slices.Equal(got.DescribedBy(), []a11y.NodeID{descID, tipID}) {
		t.Fatalf("DescribedBy = %v, want [%v %v]", got.DescribedBy(), descID, tipID)
	}
}

func TestA11y_RepairTreeUpdateStripsDanglingRelationIDs(t *testing.T) {
	validID := a11y.NodeID(2)
	missingID := a11y.NodeID(999)

	src := a11y.NewNode(a11y.RoleButton)
	src.SetDescribedBy([]a11y.NodeID{validID, missingID})
	src.SetLabelledBy([]a11y.NodeID{missingID})
	src.SetControls([]a11y.NodeID{missingID, validID})
	src.SetOwns([]a11y.NodeID{missingID})
	src.SetErrorMessage(missingID)

	root := a11y.NewNode(a11y.RoleWindow)
	root.SetChildren([]a11y.NodeID{1, validID})

	repaired := repairTreeUpdate(a11y.TreeUpdate{
		Nodes: []a11y.NodeEntry{
			{ID: rootNodeID, Node: root},
			{ID: 1, Node: src},
			{ID: validID, Node: a11y.NewNode(a11y.RoleLabel)},
		},
		Tree:   Some(a11y.NewTree(rootNodeID)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}, nil)

	got, found := a11yTestFindNodeByID(repaired, 1)
	if !found {
		t.Fatal("missing source node")
	}
	if !slices.Equal(got.DescribedBy(), []a11y.NodeID{validID}) {
		t.Fatalf("DescribedBy = %v, want [%v]", got.DescribedBy(), validID)
	}
	if len(got.LabelledBy()) != 0 {
		t.Fatalf("LabelledBy = %v, want empty", got.LabelledBy())
	}
	if !slices.Equal(got.Controls(), []a11y.NodeID{validID}) {
		t.Fatalf("Controls = %v, want [%v]", got.Controls(), validID)
	}
	if len(got.Owns()) != 0 {
		t.Fatalf("Owns = %v, want empty", got.Owns())
	}
	if errID, ok := got.ErrorMessage(); ok {
		t.Fatalf("ErrorMessage = (%v, true), want cleared", errID)
	}
}
