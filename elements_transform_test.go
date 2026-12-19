package gpui

import (
	"math"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

type transformTestView struct {
	outer   func(*Div) *Div
	inner   func(*Stateful[*Div]) *Stateful[*Div]
	clicks  int
	painted bool
}

func (v *transformTestView) Render(_ *Window, cx *Context[transformTestView]) IntoElement {
	target := NewDiv().
		ID("target").
		W(Px(100)).
		H(Px(40)).
		Bg(Red()).
		OnClick(cx.Listener(func(this *transformTestView, _ *ClickEvent, _ *Window, _ *Context[transformTestView]) {
			this.clicks++
		})).
		Child(NewDiv().Size(Px(10)).Bg(Blue()))
	if v.inner != nil {
		target = v.inner(target)
	}
	outer := NewDiv().Absolute().Left(Px(50)).Top(Px(60)).W(Px(100)).H(Px(40))
	if v.outer != nil {
		outer = v.outer(outer)
	}
	return NewDiv().SizeFull().Child(outer.Child(target))
}

type transformFixture struct {
	cx     *TestAppContext
	window AnyWindowHandle
	view   Entity[transformTestView]
}

func newTransformFixture(view *transformTestView) *transformFixture {
	cx := TestAppContextSingle()
	window := cx.AddWindow(func(_ *Window, _ *Context[transformTestView]) *transformTestView { return view })
	f := &transformFixture{cx: cx, window: window.AnyWindowHandle}
	divTestDraw(cx, f.window)
	return f
}

func (f *transformFixture) quads() ([]Quad, float32) {
	var quads []Quad
	var scale float32
	divTestUpdateWindow(f.cx, f.window, func(window *Window, _ *App) {
		quads = window.PaintedQuads()
		scale = window.ScaleFactor()
	})
	return quads, scale
}

func (f *transformFixture) quadWithColor(t *testing.T, color Hsla) (Quad, float32) {
	t.Helper()
	quads, scale := f.quads()
	for _, q := range quads {
		if q.Background.solid == color {
			return q, scale
		}
	}
	t.Fatalf("no quad with background %v in %d quads", color, len(quads))
	return Quad{}, scale
}

func (f *transformFixture) click(x, y Pixels) {
	position := NewPoint(x, y)
	divTestUpdateWindow(f.cx, f.window, func(window *Window, cx *App) {
		window.DispatchEvent(MouseMoveEvent{Position: position}.ToPlatformInput(), cx)
		window.DispatchEvent(MouseDownEvent{Button: MouseButtonLeft, Position: position, ClickCount: 1}.ToPlatformInput(), cx)
		window.DispatchEvent(MouseUpEvent{Button: MouseButtonLeft, Position: position, ClickCount: 1}.ToPlatformInput(), cx)
	})
	f.cx.RunUntilParked()
	divTestDraw(f.cx, f.window)
}

func expectBounds(t *testing.T, what string, got Bounds[ScaledPixels], scale float32, want Bounds[Pixels]) {
	t.Helper()
	w := want.Scale(scale)
	near := func(a, b ScaledPixels) bool { return a-b < 0.01 && b-a < 0.01 }
	if !near(got.Origin.X, w.Origin.X) || !near(got.Origin.Y, w.Origin.Y) || !near(got.Size.Width, w.Size.Width) || !near(got.Size.Height, w.Size.Height) {
		t.Fatalf("%s bounds = %v, want %v", what, got, w)
	}
}

func TestTransform_ScaleAboutCentrePaintsChildrenScaled(t *testing.T) {
	view := &transformTestView{inner: func(d *Stateful[*Div]) *Stateful[*Div] { return d.Scale(0.5) }}
	f := newTransformFixture(view)
	defer f.cx.Close()

	target, scale := f.quadWithColor(t, Red())
	expectBounds(t, "target", target.Bounds, scale, NewBounds(NewPoint(Px(75), Px(70)), Size[Pixels]{Width: Px(50), Height: Px(20)}))
	child, _ := f.quadWithColor(t, Blue())
	expectBounds(t, "child", child.Bounds, scale, NewBounds(NewPoint(Px(75), Px(70)), Size[Pixels]{Width: Px(5), Height: Px(5)}))
}

func TestTransform_OriginAndTranslate(t *testing.T) {
	view := &transformTestView{inner: func(d *Stateful[*Div]) *Stateful[*Div] {
		return d.TransformOrigin(0, 0).ScaleXY(2, 0.5).Translate(Px(10), Px(-5))
	}}
	f := newTransformFixture(view)
	defer f.cx.Close()

	target, scale := f.quadWithColor(t, Red())
	expectBounds(t, "target", target.Bounds, scale, NewBounds(NewPoint(Px(60), Px(55)), Size[Pixels]{Width: Px(200), Height: Px(20)}))
	child, _ := f.quadWithColor(t, Blue())
	expectBounds(t, "child", child.Bounds, scale, NewBounds(NewPoint(Px(60), Px(55)), Size[Pixels]{Width: Px(20), Height: Px(5)}))
}

func TestTransform_HitTestingFollowsTheTransform(t *testing.T) {
	view := &transformTestView{inner: func(d *Stateful[*Div]) *Stateful[*Div] { return d.Scale(0.5) }}
	f := newTransformFixture(view)
	defer f.cx.Close()

	f.click(Px(55), Px(65))
	if view.clicks != 0 {
		t.Fatalf("click outside the scaled bounds but inside the layout bounds hit the element")
	}
	f.click(Px(100), Px(80))
	if view.clicks != 1 {
		t.Fatalf("click inside the scaled bounds: clicks = %d, want 1", view.clicks)
	}
}

func TestTransform_AncestorClipIsNotScaled(t *testing.T) {
	view := &transformTestView{
		outer: func(d *Div) *Div { return d.OverflowHidden() },
		inner: func(d *Stateful[*Div]) *Stateful[*Div] { return d.Scale(2) },
	}
	f := newTransformFixture(view)
	defer f.cx.Close()

	target, scale := f.quadWithColor(t, Red())
	expectBounds(t, "target", target.Bounds, scale, NewBounds(NewPoint(Px(0), Px(40)), Size[Pixels]{Width: Px(200), Height: Px(80)}))
	expectBounds(t, "target mask", target.ContentMask.Bounds, scale, NewBounds(NewPoint(Px(50), Px(60)), Size[Pixels]{Width: Px(100), Height: Px(40)}))
}

func TestTransform_NestedTransformsCompose(t *testing.T) {
	view := &transformTestView{
		outer: func(d *Div) *Div { return d.TransformOrigin(0, 0).Scale(2) },
		inner: func(d *Stateful[*Div]) *Stateful[*Div] { return d.TransformOrigin(0, 0).Translate(Px(5), Px(0)) },
	}
	f := newTransformFixture(view)
	defer f.cx.Close()

	target, scale := f.quadWithColor(t, Red())
	expectBounds(t, "target", target.Bounds, scale, NewBounds(NewPoint(Px(60), Px(60)), Size[Pixels]{Width: Px(200), Height: Px(80)}))
}

func TestTransform_AffineMatrixConjugatesSpriteTransformation(t *testing.T) {
	a := affine2{scale: NewPoint[float32](2, 3), offset: NewPoint[float32](10, 20)}
	m := TransformationMatrix{RotationScale: [2][2]float32{{0, -1}, {1, 0}}, Translation: [2]float32{4, 5}}
	got := affineMatrix(a, m)
	p := NewPoint[float32](7, 11)
	inv := a.inverse()
	apply := func(m TransformationMatrix, p Point[float32]) Point[float32] {
		return NewPoint(m.RotationScale[0][0]*p.X+m.RotationScale[0][1]*p.Y+m.Translation[0], m.RotationScale[1][0]*p.X+m.RotationScale[1][1]*p.Y+m.Translation[1])
	}
	want := affinePoint(a, apply(m, affinePoint(inv, p)))
	have := apply(got, p)
	if d := have.X - want.X + have.Y - want.Y; d > 1e-3 || d < -1e-3 {
		t.Fatalf("conjugated matrix maps %v to %v, want %v", p, have, want)
	}
}

type a11yTransformFixture struct {
	cx     *VisualTestContext
	view   Entity[transformTestView]
	clicks *int
}

func newA11yTransformFixture(tc *TestRun, outer func(*Div) *Div, inner func(*Stateful[*Div]) *Stateful[*Div]) *a11yTransformFixture {
	viewVal := &transformTestView{
		outer: outer,
		inner: func(d *Stateful[*Div]) *Stateful[*Div] {
			d = d.Role(a11y.RoleButton)
			if inner != nil {
				d = inner(d)
			}
			return d
		},
	}
	view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[transformTestView]) *transformTestView { return viewVal })
	cx.ActivateA11y()
	return &a11yTransformFixture{cx: cx, view: view, clicks: &viewVal.clicks}
}

func (f *a11yTransformFixture) release() {
	f.view.Release()
}

func (f *a11yTransformFixture) redQuad(t *testing.T) (Quad, float32) {
	t.Helper()
	var quads []Quad
	var scale float32
	f.cx.Update(func(window *Window, _ *App) {
		quads = window.PaintedQuads()
		scale = window.ScaleFactor()
	})
	for _, q := range quads {
		if q.Background.solid == Red() {
			return q, scale
		}
	}
	t.Fatalf("no red quad in %d quads", len(quads))
	return Quad{}, scale
}

func findA11yNodeByRole(t *testing.T, update a11y.TreeUpdate, role a11y.Role) (a11y.NodeID, a11y.Node) {
	t.Helper()
	for _, entry := range update.Nodes {
		if entry.Node.Role() == role {
			return entry.ID, entry.Node
		}
	}
	t.Fatalf("no a11y node with role %v in %d nodes", role, len(update.Nodes))
	return 0, a11y.Node{}
}

func expectA11yRectNear(t *testing.T, what string, got, want a11y.Rect) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.05 }
	if !near(got.X0, want.X0) || !near(got.Y0, want.Y0) || !near(got.X1, want.X1) || !near(got.Y1, want.Y1) {
		t.Fatalf("%s rect = %+v, want %+v", what, got, want)
	}
}

func quadToA11yRect(q Quad) a11y.Rect {
	return a11y.Rect{
		X0: float64(q.Bounds.Origin.X),
		Y0: float64(q.Bounds.Origin.Y),
		X1: float64(q.Bounds.Origin.X + q.Bounds.Size.Width),
		Y1: float64(q.Bounds.Origin.Y + q.Bounds.Size.Height),
	}
}

func TestTransform_A11yTranslatedButtonBoundsAndClick(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		f := newA11yTransformFixture(tc, nil, func(d *Stateful[*Div]) *Stateful[*Div] {
			return d.Translate(Px(120), Px(80))
		})
		defer f.release()

		quad, _ := f.redQuad(t)
		wantRect := quadToA11yRect(quad)

		update, ok := f.cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		btnID, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("button a11y node has no bounds")
		}
		expectA11yRectNear(t, "translated node", gotRect, wantRect)

		tree := consumer.NewTree(update, true)
		state := tree.State()
		cNode, ok := state.NodeByTreeLocalID(btnID, a11y.TreeIDRoot())
		if !ok {
			t.Fatal("consumer missing button node")
		}
		bbox, ok := cNode.BoundingBox()
		if !ok {
			t.Fatal("consumer button has no bounding box")
		}
		expectA11yRectNear(t, "consumer translated bbox", bbox, wantRect)

		hit, ok := state.Root().NodeAtPoint(a11y.Point{X: (wantRect.X0 + wantRect.X1) / 2, Y: (wantRect.Y0 + wantRect.Y1) / 2}, func(n *consumer.Node) consumer.FilterResult {
			if n.Role() == a11y.RoleButton {
				return consumer.FilterResultInclude
			}
			return consumer.FilterResultExcludeNode
		})
		if !ok || hit.ID() != cNode.ID() {
			t.Fatalf("NodeAtPoint at translated center = (%v, %v), want button", hit, ok)
		}

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: btnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if *f.clicks != 1 {
			t.Fatalf("a11y ActionClick on translated button: clicks = %d, want 1", *f.clicks)
		}
	})
}

func TestTransform_A11yScaledButtonBoundsAndClick(t *testing.T) {
	cases := []struct {
		name  string
		inner func(*Stateful[*Div]) *Stateful[*Div]
	}{
		{
			name:  "ScaleHalf",
			inner: func(d *Stateful[*Div]) *Stateful[*Div] { return d.Scale(0.5) },
		},
		{
			name: "OriginZeroScaleXY",
			inner: func(d *Stateful[*Div]) *Stateful[*Div] {
				return d.TransformOrigin(0, 0).ScaleXY(2, 0.5)
			},
		},
	}

	for _, tcCase := range cases {
		t.Run(tcCase.name, func(t *testing.T) {
			RunTest(t, func(tc *TestRun) {
				f := newA11yTransformFixture(tc, nil, tcCase.inner)
				defer f.release()

				quad, _ := f.redQuad(t)
				wantRect := quadToA11yRect(quad)

				update, ok := f.cx.LastA11yTreeUpdate()
				if !ok {
					t.Fatal("missing a11y tree update")
				}
				btnID, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
				gotRect, ok := btnNode.Bounds()
				if !ok {
					t.Fatal("button a11y node has no bounds")
				}
				expectA11yRectNear(t, tcCase.name, gotRect, wantRect)

				f.cx.SimulateA11yAction(a11y.ActionRequest{
					Action:     a11y.ActionClick,
					TargetNode: btnID,
					TargetTree: a11y.TreeIDRoot(),
				})
				if *f.clicks != 1 {
					t.Fatalf("a11y ActionClick on %s: clicks = %d, want 1", tcCase.name, *f.clicks)
				}
			})
		})
	}
}

func TestTransform_A11yChildInheritsNonAccessibleWrapperTransform(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		f := newA11yTransformFixture(tc, func(d *Div) *Div {
			return d.TransformOrigin(0, 0).Scale(2).Translate(Px(100), Px(50))
		}, nil)
		defer f.release()

		quad, _ := f.redQuad(t)
		wantRect := quadToA11yRect(quad)

		update, ok := f.cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		btnID, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("button a11y node has no bounds")
		}
		expectA11yRectNear(t, "inherited wrapper transform", gotRect, wantRect)

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: btnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if *f.clicks != 1 {
			t.Fatalf("a11y ActionClick on wrapped button: clicks = %d, want 1", *f.clicks)
		}
	})
}

func TestTransform_A11yNestedTransformsCompose(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		f := newA11yTransformFixture(tc, func(d *Div) *Div {
			return d.TransformOrigin(0, 0).Scale(2)
		}, func(d *Stateful[*Div]) *Stateful[*Div] {
			return d.TransformOrigin(0, 0).Translate(Px(40), Px(30)).ScaleXY(1.5, 0.5)
		})
		defer f.release()

		quad, _ := f.redQuad(t)
		wantRect := quadToA11yRect(quad)

		update, ok := f.cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		btnID, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("button a11y node has no bounds")
		}
		expectA11yRectNear(t, "nested transform", gotRect, wantRect)

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: btnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if *f.clicks != 1 {
			t.Fatalf("a11y ActionClick on nested transformed button: clicks = %d, want 1", *f.clicks)
		}
	})
}

func TestTransform_A11yNonAccessibleChildTransformDoesNotOverwriteParent(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		f := newA11yTransformFixture(tc, nil, func(d *Stateful[*Div]) *Stateful[*Div] {
			return d.Child(NewDiv().Size(Px(20)).Translate(Px(200), Px(150)).Scale(3))
		})
		defer f.release()

		quad, _ := f.redQuad(t)
		wantRect := quadToA11yRect(quad)

		update, ok := f.cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		_, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("button a11y node has no bounds")
		}
		expectA11yRectNear(t, "parent unaffected by non-accessible child transform", gotRect, wantRect)
	})
}

func TestTransform_A11yZeroScaleProducesEmptyRectWithoutNaN(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		f := newA11yTransformFixture(tc, nil, func(d *Stateful[*Div]) *Stateful[*Div] {
			return d.Scale(0)
		})
		defer f.release()

		var scale float32
		f.cx.Update(func(window *Window, _ *App) {
			scale = window.ScaleFactor()
		})
		wantX := float64(float32(Px(100)) * scale)
		wantY := float64(float32(Px(80)) * scale)
		wantRect := a11y.Rect{X0: wantX, Y0: wantY, X1: wantX, Y1: wantY}

		update, ok := f.cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		btnID, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("button a11y node has no bounds")
		}
		for _, v := range []float64{gotRect.X0, gotRect.Y0, gotRect.X1, gotRect.Y1} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("zero-scale a11y bounds contain non-finite value: %+v", gotRect)
			}
		}
		expectA11yRectNear(t, "zero-scale node", gotRect, wantRect)

		tree := consumer.NewTree(update, true)
		state := tree.State()
		cNode, ok := state.NodeByTreeLocalID(btnID, a11y.TreeIDRoot())
		if !ok {
			t.Fatal("consumer missing zero-scale button")
		}
		bbox, ok := cNode.BoundingBox()
		if !ok {
			t.Fatal("consumer zero-scale button missing bbox")
		}
		for _, v := range []float64{bbox.X0, bbox.Y0, bbox.X1, bbox.Y1} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("consumer BoundingBox contains non-finite value: %+v", bbox)
			}
		}
		expectA11yRectNear(t, "consumer zero-scale bbox", bbox, wantRect)

		if _, hit := state.Root().NodeAtPoint(a11y.Point{X: wantX, Y: wantY}, func(n *consumer.Node) consumer.FilterResult {
			if n.Role() == a11y.RoleButton {
				return consumer.FilterResultInclude
			}
			return consumer.FilterResultExcludeNode
		}); hit {
			t.Fatal("expected zero-area button not to be hit by NodeAtPoint")
		}
	})
}

type deferredTransformTestView struct {
	outer   func(*Div) *Div
	inner   func(*Stateful[*Div]) *Stateful[*Div]
	clicks  int
	maskOpt Option[ContentMask[Pixels]]
}

func (v *deferredTransformTestView) Render(_ *Window, cx *Context[deferredTransformTestView]) IntoElement {
	target := NewDiv().
		ID("deferred-target").
		Role(a11y.RoleButton).
		W(Px(100)).
		H(Px(40)).
		Bg(Red()).
		OnClick(cx.Listener(func(this *deferredTransformTestView, _ *ClickEvent, _ *Window, _ *Context[deferredTransformTestView]) {
			this.clicks++
		}))
	if v.inner != nil {
		target = v.inner(target)
	}
	var child IntoElement
	if v.maskOpt.IsSome() {
		mask := v.maskOpt
		child = NewCanvas(
			func(bounds Bounds[Pixels], window *Window, cx *App) struct{} {
				el := target.IntoAnyElement()
				el.LayoutAsRoot(AvailableSpaceMinSize(), window, cx)
				window.DeferDraw(el, bounds.Origin, 0, mask)
				return struct{}{}
			},
			func(Bounds[Pixels], struct{}, *Window, *App) {},
		).W(Px(100)).H(Px(40))
	} else {
		child = NewDeferred(target)
	}
	outer := NewDiv().Absolute().Left(Px(50)).Top(Px(60)).W(Px(100)).H(Px(40))
	if v.outer != nil {
		outer = v.outer(outer)
	}
	return NewDiv().SizeFull().Child(outer.Child(child))
}

func TestTransform_DeferredChildPaintsHitTestsAndReportsA11yBounds(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		viewVal := &deferredTransformTestView{
			outer: func(d *Div) *Div {
				return d.TransformOrigin(0, 0).Scale(2).Translate(Px(20), Px(10))
			},
		}
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[deferredTransformTestView]) *deferredTransformTestView {
			return viewVal
		})
		defer view.Release()
		cx.ActivateA11y()

		var redQuad Quad
		var found bool
		var scale float32
		cx.Update(func(window *Window, _ *App) {
			scale = window.ScaleFactor()
			for _, q := range window.PaintedQuads() {
				if q.Background.solid == Red() {
					redQuad = q
					found = true
					break
				}
			}
		})
		if !found {
			t.Fatal("missing deferred red quad")
		}
		expectBounds(t, "deferred target", redQuad.Bounds, scale, NewBounds(NewPoint(Px(70), Px(70)), NewSize(Px(200), Px(80))))

		cx.SimulateClick(NewPoint(Px(55), Px(65)), Modifiers{})
		if viewVal.clicks != 0 {
			t.Fatalf("click at untransformed position hit deferred target: clicks = %d", viewVal.clicks)
		}
		cx.SimulateClick(NewPoint(Px(200), Px(120)), Modifiers{})
		if viewVal.clicks != 1 {
			t.Fatalf("click at transformed position missed deferred target: clicks = %d, want 1", viewVal.clicks)
		}

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		btnID, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("deferred button a11y node has no bounds")
		}
		expectA11yRectNear(t, "deferred a11y bounds", gotRect, quadToA11yRect(redQuad))

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: btnID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if viewVal.clicks != 2 {
			t.Fatalf("a11y ActionClick on deferred button: clicks = %d, want 2", viewVal.clicks)
		}
	})
}

func TestTransform_DeferredChildEscapesOverflowHiddenWithoutViewportShrink(t *testing.T) {
	cases := []struct {
		name       string
		outer      func(*Div) *Div
		inner      func(*Stateful[*Div]) *Stateful[*Div]
		wantBounds Bounds[Pixels]
	}{
		{
			name: "ScaleDown",
			outer: func(d *Div) *Div {
				return d.OverflowHidden().TransformOrigin(0, 0).Scale(0.5).Translate(Px(10), Px(20))
			},
			inner: func(d *Stateful[*Div]) *Stateful[*Div] {
				return d.W(Px(300)).H(Px(200))
			},
			wantBounds: NewBounds(NewPoint(Px(60), Px(80)), NewSize(Px(150), Px(100))),
		},
		{
			name: "ScaleUp",
			outer: func(d *Div) *Div {
				return d.OverflowHidden().TransformOrigin(0, 0).Scale(2)
			},
			inner: func(d *Stateful[*Div]) *Stateful[*Div] {
				return d.W(Px(150)).H(Px(80))
			},
			wantBounds: NewBounds(NewPoint(Px(50), Px(60)), NewSize(Px(300), Px(160))),
		},
	}

	for _, tcCase := range cases {
		t.Run(tcCase.name, func(t *testing.T) {
			RunTest(t, func(tc *TestRun) {
				view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[deferredTransformTestView]) *deferredTransformTestView {
					return &deferredTransformTestView{
						outer: tcCase.outer,
						inner: tcCase.inner,
					}
				})
				defer view.Release()

				var redQuad Quad
				var found bool
				var scale float32
				var viewport Size[Pixels]
				cx.Update(func(window *Window, _ *App) {
					scale = window.ScaleFactor()
					viewport = window.ViewportSize()
					for _, q := range window.PaintedQuads() {
						if q.Background.solid == Red() {
							redQuad = q
							found = true
							break
						}
					}
				})
				if !found {
					t.Fatal("missing deferred red quad")
				}
				expectBounds(t, tcCase.name+" bounds", redQuad.Bounds, scale, tcCase.wantBounds)
				expectBounds(t, tcCase.name+" mask", redQuad.ContentMask.Bounds, scale, NewBounds(Point[Pixels]{}, viewport))
			})
		})
	}
}

func TestTransform_DeferDrawExplicitContentMaskClipsTransformedChild(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		explicitMask := ContentMask[Pixels]{Bounds: NewBounds(NewPoint(Px(60), Px(70)), NewSize(Px(100), Px(50)))}
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[deferredTransformTestView]) *deferredTransformTestView {
			return &deferredTransformTestView{
				outer: func(d *Div) *Div {
					return d.TransformOrigin(0, 0).Scale(2)
				},
				maskOpt: Some(explicitMask),
			}
		})
		defer view.Release()

		var redQuad Quad
		var found bool
		var scale float32
		cx.Update(func(window *Window, _ *App) {
			scale = window.ScaleFactor()
			for _, q := range window.PaintedQuads() {
				if q.Background.solid == Red() {
					redQuad = q
					found = true
					break
				}
			}
		})
		if !found {
			t.Fatal("missing explicitly masked deferred red quad")
		}
		expectBounds(t, "explicitly masked deferred bounds", redQuad.Bounds, scale, NewBounds(NewPoint(Px(50), Px(60)), NewSize(Px(200), Px(80))))
		expectBounds(t, "explicitly masked deferred mask", redQuad.ContentMask.Bounds, scale, explicitMask.Bounds)
	})
}

func TestTransform_DeferredChildZeroScaleProducesFiniteBounds(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, _ *Context[deferredTransformTestView]) *deferredTransformTestView {
			return &deferredTransformTestView{
				outer: func(d *Div) *Div {
					return d.Scale(0)
				},
			}
		})
		defer view.Release()
		cx.ActivateA11y()

		var scale float32
		cx.Update(func(window *Window, _ *App) {
			scale = window.ScaleFactor()
			for _, q := range window.PaintedQuads() {
				for _, v := range []float64{
					float64(q.Bounds.Origin.X),
					float64(q.Bounds.Origin.Y),
					float64(q.Bounds.Size.Width),
					float64(q.Bounds.Size.Height),
					float64(q.ContentMask.Bounds.Origin.X),
					float64(q.ContentMask.Bounds.Origin.Y),
					float64(q.ContentMask.Bounds.Size.Width),
					float64(q.ContentMask.Bounds.Size.Height),
				} {
					if math.IsNaN(v) || math.IsInf(v, 0) {
						t.Fatalf("zero-scale deferred quad has non-finite coordinate: %+v", q)
					}
				}
			}
		})
		wantX := float64(float32(Px(100)) * scale)
		wantY := float64(float32(Px(80)) * scale)
		wantRect := a11y.Rect{X0: wantX, Y0: wantY, X1: wantX, Y1: wantY}

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		_, btnNode := findA11yNodeByRole(t, update, a11y.RoleButton)
		gotRect, ok := btnNode.Bounds()
		if !ok {
			t.Fatal("zero-scale deferred button a11y node has no bounds")
		}
		for _, v := range []float64{gotRect.X0, gotRect.Y0, gotRect.X1, gotRect.Y1} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("zero-scale deferred a11y bounds contain non-finite value: %+v", gotRect)
			}
		}
		expectA11yRectNear(t, "zero-scale deferred a11y", gotRect, wantRect)
	})
}
