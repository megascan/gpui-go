package gpui

// ElementTransform is a paint-time scale and translation of an element and its subtree, like CSS
// transform with scale() and translate() (D-ELEMENTTRANSFORM). It never changes layout.
type ElementTransform struct {
	// Scale is the horizontal and vertical scale; 1 keeps the size.
	Scale Point[float32]
	// Translate moves the element after scaling.
	Translate Point[Pixels]
	// Origin is the fixed point of the scale as a fraction of the element's size: (0.5, 0.5) is
	// the centre, (0.5, 0) the middle of the top edge.
	Origin Point[float32]
}

// IdentityElementTransform returns the transform that changes nothing, scaling about the centre.
func IdentityElementTransform() ElementTransform {
	return ElementTransform{Scale: NewPoint[float32](1, 1), Translate: Point[Pixels]{}, Origin: NewPoint[float32](0.5, 0.5)}
}

// IsIdentity reports whether the transform changes nothing.
func (t ElementTransform) IsIdentity() bool {
	return t.Scale.X == 1 && t.Scale.Y == 1 && t.Translate.X == 0 && t.Translate.Y == 0
}

func (s *Styled[S]) transform(f func(t *ElementTransform)) S {
	style := s.self.Style()
	t := style.Transform.UnwrapOr(IdentityElementTransform())
	f(&t)
	style.Transform = Some(t)
	return s.self
}

// Scale scales the element and its children by factor about the transform origin at paint
// time; layout, and the space the element takes, are unchanged. Hit testing follows the scaled
// bounds (D-ELEMENTTRANSFORM).
func (s *Styled[S]) Scale(factor float32) S {
	return s.transform(func(t *ElementTransform) { t.Scale = NewPoint(factor, factor) })
}

// ScaleXY scales the element horizontally by x and vertically by y about the transform origin.
func (s *Styled[S]) ScaleXY(x, y float32) S {
	return s.transform(func(t *ElementTransform) { t.Scale = NewPoint(x, y) })
}

// Translate moves the element and its children by (x, y) at paint time, without changing
// layout. Hit testing follows the moved bounds.
func (s *Styled[S]) Translate(x, y Pixels) S {
	return s.transform(func(t *ElementTransform) { t.Translate = NewPoint(x, y) })
}

// TransformOrigin sets the fixed point of Scale as a fraction of the element's size; the
// default is the centre (0.5, 0.5).
func (s *Styled[S]) TransformOrigin(x, y float32) S {
	return s.transform(func(t *ElementTransform) { t.Origin = NewPoint(x, y) })
}

type affine2 struct {
	scale  Point[float32]
	offset Point[float32]
}

func identityAffine() affine2 {
	return affine2{scale: NewPoint[float32](1, 1)}
}

func (a affine2) isIdentity() bool {
	return a.scale.X == 1 && a.scale.Y == 1 && a.offset.X == 0 && a.offset.Y == 0
}

func (a affine2) then(outer affine2) affine2 {
	return affine2{
		scale:  NewPoint(outer.scale.X*a.scale.X, outer.scale.Y*a.scale.Y),
		offset: NewPoint(outer.scale.X*a.offset.X+outer.offset.X, outer.scale.Y*a.offset.Y+outer.offset.Y),
	}
}

func (a affine2) inverse() affine2 {
	inv := func(s float32) float32 {
		if s == 0 {
			return 0
		}
		return 1 / s
	}
	sx, sy := inv(a.scale.X), inv(a.scale.Y)
	return affine2{scale: NewPoint(sx, sy), offset: NewPoint(-a.offset.X*sx, -a.offset.Y*sy)}
}

func (a affine2) scaled(factor float32) affine2 {
	return affine2{scale: a.scale, offset: NewPoint(a.offset.X*factor, a.offset.Y*factor)}
}

func (a affine2) uniform() float32 {
	return min(a.scale.X, a.scale.Y)
}

func affinePoint[T Number](a affine2, p Point[T]) Point[T] {
	return Point[T]{X: T(float32(p.X)*a.scale.X + a.offset.X), Y: T(float32(p.Y)*a.scale.Y + a.offset.Y)}
}

func affineBounds[T Number](a affine2, b Bounds[T]) Bounds[T] {
	origin := affinePoint(a, b.Origin)
	return Bounds[T]{Origin: origin, Size: Size[T]{Width: T(float32(b.Size.Width) * a.scale.X), Height: T(float32(b.Size.Height) * a.scale.Y)}}
}

func affineCorners[T Number](a affine2, c Corners[T]) Corners[T] {
	s := a.uniform()
	return Corners[T]{TopLeft: T(float32(c.TopLeft) * s), TopRight: T(float32(c.TopRight) * s), BottomRight: T(float32(c.BottomRight) * s), BottomLeft: T(float32(c.BottomLeft) * s)}
}

func affineEdges[T Number](a affine2, e Edges[T]) Edges[T] {
	return Edges[T]{Top: T(float32(e.Top) * a.scale.Y), Right: T(float32(e.Right) * a.scale.X), Bottom: T(float32(e.Bottom) * a.scale.Y), Left: T(float32(e.Left) * a.scale.X)}
}

func affineMatrix(a affine2, m TransformationMatrix) TransformationMatrix {
	sx, sy := a.scale.X, a.scale.Y
	r := m.RotationScale
	if sx == 0 || sy == 0 {
		return TransformationMatrix{}
	}
	rs := [2][2]float32{{r[0][0], r[0][1] * sx / sy}, {r[1][0] * sy / sx, r[1][1]}}
	ox, oy := a.offset.X, a.offset.Y
	tx := sx*m.Translation[0] + ox - (rs[0][0]*ox + rs[0][1]*oy)
	ty := sy*m.Translation[1] + oy - (rs[1][0]*ox + rs[1][1]*oy)
	return TransformationMatrix{RotationScale: rs, Translation: [2]float32{tx, ty}}
}

type sceneTransform struct {
	affine affine2
	clip   Bounds[ScaledPixels]
}

func (t sceneTransform) mask(m ContentMask[ScaledPixels]) ContentMask[ScaledPixels] {
	return ContentMask[ScaledPixels]{Bounds: affineBounds(t.affine, m.Bounds).Intersect(t.clip)}
}

func (t sceneTransform) apply(primitive Primitive) Primitive {
	a := t.affine
	switch p := primitive.(type) {
	case PrimitiveQuad:
		q := p.Quad
		q.Bounds = affineBounds(a, q.Bounds)
		q.ContentMask = t.mask(q.ContentMask)
		q.CornerRadii = affineCorners(a, q.CornerRadii)
		q.BorderWidths = affineEdges(a, q.BorderWidths)
		return PrimitiveQuad{q}
	case PrimitiveShadow:
		s := p.Shadow
		s.BlurRadius = ScaledPixels(float32(s.BlurRadius) * a.uniform())
		s.Bounds = affineBounds(a, s.Bounds)
		s.ContentMask = t.mask(s.ContentMask)
		s.CornerRadii = affineCorners(a, s.CornerRadii)
		s.ShapeBounds = affineBounds(a, s.ShapeBounds)
		s.ShapeCornerRadii = affineCorners(a, s.ShapeCornerRadii)
		return PrimitiveShadow{s}
	case PrimitiveUnderline:
		u := p.Underline
		u.Bounds = affineBounds(a, u.Bounds)
		u.ContentMask = t.mask(u.ContentMask)
		u.Thickness = ScaledPixels(float32(u.Thickness) * a.scale.Y)
		return PrimitiveUnderline{u}
	case PrimitiveMonochromeSprite:
		s := p.MonochromeSprite
		s.Bounds = affineBounds(a, s.Bounds)
		s.ContentMask = t.mask(s.ContentMask)
		s.Transformation = affineMatrix(a, s.Transformation)
		return PrimitiveMonochromeSprite{s}
	case PrimitiveSubpixelSprite:
		s := p.SubpixelSprite
		s.Bounds = affineBounds(a, s.Bounds)
		s.ContentMask = t.mask(s.ContentMask)
		s.Transformation = affineMatrix(a, s.Transformation)
		return PrimitiveSubpixelSprite{s}
	case PrimitivePolychromeSprite:
		s := p.PolychromeSprite
		s.Bounds = affineBounds(a, s.Bounds)
		s.ContentMask = t.mask(s.ContentMask)
		s.CornerRadii = affineCorners(a, s.CornerRadii)
		return PrimitivePolychromeSprite{s}
	case PrimitiveSurface:
		s := p.PaintSurface
		s.Bounds = affineBounds(a, s.Bounds)
		s.ContentMask = t.mask(s.ContentMask)
		return PrimitiveSurface{s}
	}
	return primitive
}

func (p Path) transformed(a affine2) Path {
	curves := make([]PathCurve, len(p.curves))
	for i, c := range p.curves {
		c.P0 = affinePoint(a, c.P0)
		c.P1 = affinePoint(a, c.P1)
		c.A = NewPoint(c.A.X*a.scale.X, c.A.Y*a.scale.Y)
		c.B = NewPoint(c.B.X*a.scale.X, c.B.Y*a.scale.Y)
		curves[i] = c
	}
	return Path{curves: curves, evenOddFill: p.evenOddFill}
}

type windowTransform struct {
	affine affine2
	clip   Bounds[Pixels]
}

func (w *Window) currentTransform() (windowTransform, bool) {
	if n := len(w.transformStack); n != 0 {
		return w.transformStack[n-1], true
	}
	return windowTransform{}, false
}

func (w *Window) syncSceneTransform() {
	if t, ok := w.currentTransform(); ok {
		scale := w.ScaleFactor()
		w.nextFrame.scene.transform = Some(sceneTransform{affine: t.affine.scaled(scale), clip: t.clip.Scale(scale)})
	} else {
		w.nextFrame.scene.transform = None[sceneTransform]()
	}
}

func (w *Window) withElementTransform[R any](transform Option[ElementTransform], bounds Bounds[Pixels], f func(window *Window) R) R {
	t, ok := transform.Get()
	if !ok || t.IsIdentity() {
		return f(w)
	}
	scale := NewPoint(max(t.Scale.X, 0), max(t.Scale.Y, 0))
	origin := NewPoint(
		float32(bounds.Origin.X)+float32(bounds.Size.Width)*t.Origin.X,
		float32(bounds.Origin.Y)+float32(bounds.Size.Height)*t.Origin.Y,
	)
	local := affine2{
		scale:  scale,
		offset: NewPoint(origin.X-scale.X*origin.X+float32(t.Translate.X), origin.Y-scale.Y*origin.Y+float32(t.Translate.Y)),
	}
	outerMask := w.ContentMask()
	parent, hasParent := w.currentTransform()
	cumulative := local
	clip := outerMask.Bounds
	if hasParent {
		cumulative = local.then(parent.affine)
		clip = affineBounds(parent.affine, outerMask.Bounds).Intersect(parent.clip)
	}
	w.transformStack = append(w.transformStack, windowTransform{affine: cumulative, clip: clip})
	w.contentMaskStack = append(w.contentMaskStack, ContentMask[Pixels]{Bounds: affineBounds(local.inverse(), outerMask.Bounds)})
	w.syncSceneTransform()
	if w.a11y.isActive() {
		w.a11y.applyActiveElementTransform(cumulative, w.ScaleFactor())
	}
	defer func() {
		w.contentMaskStack = w.contentMaskStack[:len(w.contentMaskStack)-1]
		w.transformStack = w.transformStack[:len(w.transformStack)-1]
		w.syncSceneTransform()
	}()
	return f(w)
}

func (w *Window) withCapturedTransform[R any](transform Option[affine2], f func(window *Window) R) R {
	a, ok := transform.Get()
	if !ok || a.isIdentity() {
		return f(w)
	}
	outerMask := w.ContentMask()
	w.transformStack = append(w.transformStack, windowTransform{affine: a, clip: outerMask.Bounds})
	w.contentMaskStack = append(w.contentMaskStack, ContentMask[Pixels]{Bounds: affineBounds(a.inverse(), outerMask.Bounds)})
	w.syncSceneTransform()
	defer func() {
		w.contentMaskStack = w.contentMaskStack[:len(w.contentMaskStack)-1]
		w.transformStack = w.transformStack[:len(w.transformStack)-1]
		w.syncSceneTransform()
	}()
	return f(w)
}

func (w *Window) transformHitbox(bounds Bounds[Pixels], mask ContentMask[Pixels]) (Bounds[Pixels], ContentMask[Pixels]) {
	t, ok := w.currentTransform()
	if !ok {
		return bounds, mask
	}
	return affineBounds(t.affine, bounds), ContentMask[Pixels]{Bounds: affineBounds(t.affine, mask.Bounds).Intersect(t.clip)}
}

func (w *Window) transformPath(path Path, mask ContentMask[Pixels]) (Path, ContentMask[Pixels]) {
	t, ok := w.currentTransform()
	if !ok {
		return path, mask
	}
	return path.transformed(t.affine), ContentMask[Pixels]{Bounds: affineBounds(t.affine, mask.Bounds).Intersect(t.clip)}
}

func (w *Window) transformCacheKey() affine2 {
	if t, ok := w.currentTransform(); ok {
		return t.affine
	}
	return identityAffine()
}
