package gpui

import (
	"testing"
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
