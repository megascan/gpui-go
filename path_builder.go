package gpui

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/megascan/gpui-go/internal/lyon"
	"github.com/megascan/gpui-go/internal/lyon/geom"
	skiapath "github.com/xo/okage/path"
)

// Transform is lyon's 2D transform, a row-major 3x2 matrix.
type Transform = lyon.Transform

// FillRule is how overlapping contours combine into the filled region.
type FillRule = lyon.FillRule

// LineCap is the shape at the ends of open subpaths and dashes.
type LineCap = lyon.LineCap

// LineJoin is the shape of corners.
type LineJoin = lyon.LineJoin

const (
	// FillRuleEvenOdd fills where the winding number is odd.
	FillRuleEvenOdd = lyon.FillRuleEvenOdd
	// FillRuleNonZero fills where the winding number is not zero.
	FillRuleNonZero = lyon.FillRuleNonZero

	// LineCapButt ends the stroke at the endpoint.
	LineCapButt = lyon.LineCapButt
	// LineCapSquare extends the stroke by half its width.
	LineCapSquare = lyon.LineCapSquare
	// LineCapRound ends the stroke with a half circle.
	LineCapRound = lyon.LineCapRound

	// LineJoinMiter extends to the miter limit, then bevels.
	LineJoinMiter = lyon.LineJoinMiter
	// LineJoinMiterClip extends to the miter limit, then clips the corner.
	LineJoinMiterClip = lyon.LineJoinMiterClip
	// LineJoinRound joins with a circular arc.
	LineJoinRound = lyon.LineJoinRound
	// LineJoinBevel connects the outside edges.
	LineJoinBevel = lyon.LineJoinBevel
)

// PathStyle is the style of a PathBuilder: PathStyleStroke or PathStyleFill.
type PathStyle interface {
	isPathStyle()
}

// PathStyleStroke strokes the path.
type PathStyleStroke struct{ StrokeOptions }

// PathStyleFill fills the path.
type PathStyleFill struct{ FillOptions }

func (PathStyleStroke) isPathStyle() {}
func (PathStyleFill) isPathStyle()   {}

// StrokeOptions is how to stroke a path.
type StrokeOptions struct {
	// LineWidth is the width of the stroke.
	LineWidth float32
	// LineCap is the shape of the ends of open subpaths and dashes.
	LineCap LineCap
	// LineJoin is the shape of corners.
	LineJoin LineJoin
	// MiterLimit is how long a miter join may get, as a multiple of the line width, before it is beveled.
	MiterLimit float32
}

// DefaultStrokeOptions returns a 1px butt-capped, miter-joined stroke with a miter limit of 4.
func DefaultStrokeOptions() StrokeOptions {
	return StrokeOptions{
		LineWidth:  1.0,
		LineCap:    LineCapButt,
		LineJoin:   LineJoinMiter,
		MiterLimit: 4.0,
	}
}

// FillOptions is how to fill a path.
type FillOptions struct {
	// FillRule is how overlapping contours combine into the filled region.
	FillRule FillRule
}

// DefaultFillOptions returns the even-odd fill.
func DefaultFillOptions() FillOptions {
	return FillOptions{FillRule: FillRuleEvenOdd}
}

const (
	defaultPathBuilderVerbsCap  = 16
	defaultPathBuilderPointsCap = 32
	maxPooledPathBuilderVerbs   = 1024
	maxPooledPathBuilderPoints  = 2048
	maxPooledStrokedVerbs       = 4096
	maxPooledStrokedPoints      = 8192
)

var (
	skiaPathBuilderPool = sync.Pool{
		New: func() any {
			return skiapath.NewPathBuilderWithCapacity(defaultPathBuilderVerbsCap, defaultPathBuilderPointsCap)
		},
	}
	pathStrokerPool = sync.Pool{
		New: func() any {
			return skiapath.NewPathStroker()
		},
	}
)

func getSkiaPathBuilder() *skiapath.PathBuilder {
	pb := skiaPathBuilderPool.Get().(*skiapath.PathBuilder)
	pb.Clear()
	return pb
}

func putSkiaPathBuilder(p *skiapath.Path) {
	if p == nil {
		return
	}
	if cap(p.Verbs()) > maxPooledPathBuilderVerbs || cap(p.Points()) > maxPooledPathBuilderPoints {
		return
	}
	skiaPathBuilderPool.Put(p.Clear())
}

// PathBuilder builds a Path.
type PathBuilder struct {
	raw             *skiapath.PathBuilder
	firstPosition   lyon.Point
	currentPosition lyon.Point
	needMoveto      bool
	isEmpty         bool
	hasNonFinite    bool
	transform       Option[Transform]
	// Style is the style of the PathBuilder.
	Style     PathStyle
	dashArray Option[[]Pixels]
}

func lyonPoint(p Point[Pixels]) lyon.Point {
	return lyon.NewPoint(float32(p.X), float32(p.Y))
}

func lyonVector(p Point[Pixels]) lyon.Vector {
	return lyon.NewVector(float32(p.X), float32(p.Y))
}

func skiaTransform(t Transform) skiapath.Transform {
	return skiapath.TransformFromRow(t.M11, t.M12, t.M21, t.M22, t.M31, t.M32)
}

// DefaultPathBuilder returns an empty builder for an even-odd fill.
func DefaultPathBuilder() *PathBuilder {
	return &PathBuilder{
		raw:        getSkiaPathBuilder(),
		needMoveto: true,
		isEmpty:    true,
		Style:      PathStyleFill{DefaultFillOptions()},
		transform:  None[Transform](),
		dashArray:  None[[]Pixels](),
	}
}

// PathBuilderStroke returns a builder for a stroke of the given width.
func PathBuilderStroke(width Pixels) *PathBuilder {
	b := DefaultPathBuilder()
	options := DefaultStrokeOptions()
	options.LineWidth = float32(width)
	b.Style = PathStyleStroke{options}
	return b
}

// PathBuilderFill returns a builder for a fill.
func PathBuilderFill() *PathBuilder {
	return DefaultPathBuilder()
}

// WithStyle sets the style of the builder.
func (b *PathBuilder) WithStyle(style PathStyle) *PathBuilder {
	b.Style = style
	return b
}

// DashArray sets the dash array of the builder; fills ignore it. An odd number of
// values is repeated to yield an even number, so 5,3,2 is 5,3,2,5,3,2.
func (b *PathBuilder) DashArray(dashArray []Pixels) *PathBuilder {
	var array []Pixels
	if len(dashArray)%2 == 1 {
		array = make([]Pixels, 0, 2*len(dashArray))
		array = append(array, dashArray...)
		array = append(array, dashArray...)
	} else {
		array = append(make([]Pixels, 0, len(dashArray)), dashArray...)
	}
	b.dashArray = Some(array)
	return b
}

func (b *PathBuilder) ensureRaw() {
	if b.raw == nil {
		b.raw = getSkiaPathBuilder()
	}
}

func (b *PathBuilder) checkFinite(p lyon.Point) {
	if !(isFiniteF32(p.X) && isFiniteF32(p.Y)) {
		b.hasNonFinite = true
	}
}

func (b *PathBuilder) moveTo(to lyon.Point) {
	b.ensureRaw()
	b.checkFinite(to)
	b.raw.MoveTo(to.X, to.Y)
	b.isEmpty = false
	b.needMoveto = false
	b.firstPosition = to
	b.currentPosition = to
}

func (b *PathBuilder) beginIfNeeded(def lyon.Point) bool {
	if !b.needMoveto {
		return false
	}
	if b.isEmpty {
		b.moveTo(def)
		return true
	}
	b.moveTo(b.firstPosition)
	return false
}

func (b *PathBuilder) lineTo(to lyon.Point) {
	if b.beginIfNeeded(to) {
		return
	}
	b.ensureRaw()
	b.checkFinite(to)
	b.currentPosition = to
	b.raw.LineTo(to.X, to.Y)
}

func (b *PathBuilder) arcTo(radii lyon.Vector, xRotation geom.Angle, flags lyon.ArcFlags, to lyon.Point) {
	svgArc := geom.SvgArc{
		From:      b.currentPosition,
		To:        to,
		Radii:     radii,
		XRotation: xRotation,
		Flags:     flags,
	}
	if svgArc.IsStraightLine() {
		b.lineTo(to)
		return
	}
	arc := svgArc.ToArc()
	b.arc(arc.Center, arc.Radii, arc.SweepAngle, arc.XRotation)
}

func (b *PathBuilder) arc(center lyon.Point, radii lyon.Vector, sweepAngle, xRotation geom.Angle) {
	if b.currentPosition.ApproxEq(center) {
		return
	}
	startAngle := b.currentPosition.Sub(center).AngleFromXAxis().Sub(xRotation)
	arc := geom.Arc{
		Center:     center,
		Radii:      radii,
		StartAngle: startAngle,
		SweepAngle: sweepAngle,
		XRotation:  xRotation,
	}
	arcStart := arc.From()
	if b.needMoveto {
		b.moveTo(arcStart)
	} else if arcStart.Sub(b.currentPosition).SquareLength() > 0.01 {
		b.ensureRaw()
		b.checkFinite(arcStart)
		b.raw.LineTo(arcStart.X, arcStart.Y)
	}
	arc.ForEachQuadraticBezier(func(curve *geom.QuadraticBezierSegment) {
		b.ensureRaw()
		b.checkFinite(curve.Ctrl)
		b.checkFinite(curve.To)
		b.raw.QuadTo(curve.Ctrl.X, curve.Ctrl.Y, curve.To.X, curve.To.Y)
		b.currentPosition = curve.To
	})
}

// MoveTo moves the current point to the given point.
func (b *PathBuilder) MoveTo(to Point[Pixels]) {
	b.moveTo(lyonPoint(to))
}

// LineTo draws a straight line from the current point to the given point.
func (b *PathBuilder) LineTo(to Point[Pixels]) {
	b.lineTo(lyonPoint(to))
}

// CurveTo draws a quadratic curve from the current point to the given point.
func (b *PathBuilder) CurveTo(to Point[Pixels], ctrl Point[Pixels]) {
	end := lyonPoint(to)
	if b.beginIfNeeded(end) {
		return
	}
	control := lyonPoint(ctrl)
	b.ensureRaw()
	b.checkFinite(control)
	b.checkFinite(end)
	b.currentPosition = end
	b.raw.QuadTo(control.X, control.Y, end.X, end.Y)
}

// CubicBezierTo adds a cubic Bézier given its two control points and its end point.
func (b *PathBuilder) CubicBezierTo(to Point[Pixels], controlA Point[Pixels], controlB Point[Pixels]) {
	end := lyonPoint(to)
	if b.beginIfNeeded(end) {
		return
	}
	c1 := lyonPoint(controlA)
	c2 := lyonPoint(controlB)
	b.ensureRaw()
	b.checkFinite(c1)
	b.checkFinite(c2)
	b.checkFinite(end)
	b.currentPosition = end
	b.raw.CubicTo(c1.X, c1.Y, c2.X, c2.Y, end.X, end.Y)
}

// ArcTo adds an elliptical arc.
func (b *PathBuilder) ArcTo(radii Point[Pixels], xRotation Pixels, largeArc bool, sweep bool, to Point[Pixels]) {
	b.arcTo(
		lyonVector(radii),
		geom.AngleDegrees(float32(xRotation)),
		lyon.ArcFlags{LargeArc: largeArc, Sweep: sweep},
		lyonPoint(to),
	)
}

// RelativeArcTo is ArcTo in relative coordinates.
func (b *PathBuilder) RelativeArcTo(radii Point[Pixels], xRotation Pixels, largeArc bool, sweep bool, to Point[Pixels]) {
	end := b.currentPosition.Add(lyonVector(to))
	b.arcTo(
		lyonVector(radii),
		geom.AngleDegrees(float32(xRotation)),
		lyon.ArcFlags{LargeArc: largeArc, Sweep: sweep},
		end,
	)
}

// AddPolygon adds a polygon.
func (b *PathBuilder) AddPolygon(points []Point[Pixels], closed bool) {
	if len(points) == 0 {
		return
	}
	b.MoveTo(points[0])
	for _, p := range points[1:] {
		b.LineTo(p)
	}
	if closed {
		b.Close()
	}
}

// Close closes the current sub-path.
func (b *PathBuilder) Close() {
	if b.needMoveto {
		return
	}
	b.currentPosition = b.firstPosition
	b.needMoveto = true
	b.ensureRaw()
	b.raw.Close()
}

// Transform applies a transform to the path.
func (b *PathBuilder) Transform(transform Transform) {
	b.transform = Some(transform)
}

// Translate applies a translation to the path.
func (b *PathBuilder) Translate(to Point[Pixels]) {
	if transform, ok := b.transform.Get(); ok {
		b.transform = Some(transform.ThenTranslate(lyon.NewVector(float32(to.X), float32(to.Y))))
	} else {
		b.transform = Some(geom.TransformTranslation(float32(to.X), float32(to.Y)))
	}
}

// Scale applies a uniform scale to the path.
func (b *PathBuilder) Scale(scale float32) {
	if transform, ok := b.transform.Get(); ok {
		b.transform = Some(transform.ThenScale(scale, scale))
	} else {
		b.transform = Some(geom.TransformScale(scale, scale))
	}
}

// Rotate applies a rotation to the path; angle is in degrees, from 0 to 360.
func (b *PathBuilder) Rotate(angle float32) {
	radians := geom.ToRadians(angle)
	if transform, ok := b.transform.Get(); ok {
		b.transform = Some(transform.ThenRotate(geom.AngleRadians(radians)))
	} else {
		b.transform = Some(geom.TransformRotation(geom.AngleRadians(radians)))
	}
}

// Build builds the path.
func (b *PathBuilder) Build() (Path, error) {
	curves, fillRule, err := b.outline()
	if err != nil {
		return Path{}, err
	}
	return pathFromCurves(curves, fillRule), nil
}

func (b *PathBuilder) outline() ([]PathCurve, FillRule, error) {
	var skia *skiapath.Path
	var ok bool
	if b.raw != nil {
		if b.raw.Len() <= 1 {
			b.raw.Clear()
			skiaPathBuilderPool.Put(b.raw)
			b.raw = nil
		} else {
			skia, ok = b.raw.Finish()
			b.raw = nil
			if ok {
				defer putSkiaPathBuilder(skia)
			}
		}
	}
	if ok {
		if transform, hasTransform := b.transform.Get(); hasTransform {
			transformed, tok := skia.Transform(skiaTransform(transform))
			if tok {
				skia = transformed
			} else {
				ok = false
			}
		}
	}

	style := b.Style
	switch s := style.(type) {
	case *PathStyleStroke:
		if s != nil {
			style = *s
		}
	case *PathStyleFill:
		if s != nil {
			style = *s
		}
	}

	switch style := style.(type) {
	case PathStyleStroke:
		if !ok {
			return nil, FillRuleNonZero, nil
		}
		dashArray, hasDash := b.dashArray.Get()
		curves, err := strokeOutline(skia, style.StrokeOptions, dashArray, hasDash)
		return curves, FillRuleNonZero, err
	case PathStyleFill:
		if b.hasNonFinite {
			return nil, style.FillRule, errNonFinitePoint
		}
		if skia == nil {
			return nil, style.FillRule, nil
		}
		curves, err := fillOutline(skia)
		return curves, style.FillRule, err
	}
	return nil, FillRuleNonZero, errPathStyle
}

var (
	errPathStyle      = errors.New("gpui: PathBuilder.Style must be a PathStyleStroke or PathStyleFill")
	errNonFinitePoint = errors.New("path has a non-finite point")
)

func strokeOutline(skia *skiapath.Path, options StrokeOptions, dashArray []Pixels, hasDash bool) ([]PathCurve, error) {
	if hasDash {
		array := make([]float32, len(dashArray))
		for i, length := range dashArray {
			array[i] = float32(length)
		}
		if dash, valid := skiapath.NewStrokeDash(array, 0.0); valid {
			if dashed, ok := skia.Dash(dash, strokeResolutionScale); ok {
				skia = dashed
			}
		}
	}
	stroke := skiapath.Stroke{
		Width:      options.LineWidth,
		MiterLimit: options.MiterLimit,
		Dash:       nil,
	}
	switch options.LineCap {
	case LineCapButt:
		stroke.LineCap = skiapath.LineCapButt
	case LineCapSquare:
		stroke.LineCap = skiapath.LineCapSquare
	case LineCapRound:
		stroke.LineCap = skiapath.LineCapRound
	}
	switch options.LineJoin {
	case LineJoinMiter:
		stroke.LineJoin = skiapath.LineJoinMiter
	case LineJoinMiterClip:
		stroke.LineJoin = skiapath.LineJoinMiterClip
	case LineJoinRound:
		stroke.LineJoin = skiapath.LineJoinRound
	case LineJoinBevel:
		stroke.LineJoin = skiapath.LineJoinBevel
	}
	stroker := pathStrokerPool.Get().(*skiapath.PathStroker)
	stroked, ok := stroker.Stroke(skia, &stroke, strokeResolutionScale)
	canPoolStroker := len(skia.Verbs()) <= maxPooledPathBuilderVerbs &&
		len(skia.Points()) <= maxPooledPathBuilderPoints &&
		(!ok || (len(stroked.Verbs()) <= maxPooledStrokedVerbs && len(stroked.Points()) <= maxPooledStrokedPoints))
	if !ok {
		if canPoolStroker {
			pathStrokerPool.Put(stroker)
		}
		return nil, nil
	}
	curves, err := outlineFromSkia(stroked)
	if canPoolStroker {
		pathStrokerPool.Put(stroker)
	}
	return curves, err
}

func fillOutline(path *skiapath.Path) ([]PathCurve, error) {
	return outlineFromSkia(path)
}

func outlineFromSkia(path *skiapath.Path) ([]PathCurve, error) {
	output := outline{curves: make([]PathCurve, 0, len(path.Verbs()))}
	segments := path.Segments()
	for {
		segment, ok := segments.Next()
		if !ok {
			break
		}
		switch segment.Kind {
		case skiapath.PathSegmentMoveTo:
			output.moveTo(NewPoint(segment.Points[0].X, segment.Points[0].Y))
		case skiapath.PathSegmentLineTo:
			output.lineTo(NewPoint(segment.Points[0].X, segment.Points[0].Y))
		case skiapath.PathSegmentQuadTo:
			output.curveTo(
				NewPoint(segment.Points[1].X, segment.Points[1].Y),
				NewPoint(segment.Points[0].X, segment.Points[0].Y),
			)
		case skiapath.PathSegmentCubicTo:
			output.cubicTo(
				NewPoint(segment.Points[2].X, segment.Points[2].Y),
				NewPoint(segment.Points[0].X, segment.Points[0].Y),
				NewPoint(segment.Points[1].X, segment.Points[1].Y),
			)
		case skiapath.PathSegmentClose:
			output.close()
		}
	}
	return output.intoCurves()
}

type pathTileCacheEntry struct {
	scale float32
	tiles *pathTiles
}

type pathTileCache struct {
	fast    atomic.Pointer[pathTileCacheEntry]
	mu      sync.Mutex
	byScale map[float32]*pathTiles
}

// Path is a filled path, ready to paint; build one with PathBuilder.
type Path struct {
	curves      []PathCurve
	evenOddFill bool
	tileCache   *pathTileCache
}

func pathFromCurves(curves []PathCurve, fillRule FillRule) Path {
	var cache *pathTileCache
	if len(curves) != 0 {
		cache = &pathTileCache{}
	}
	return Path{
		curves:      curves,
		evenOddFill: fillRule == FillRuleEvenOdd,
		tileCache:   cache,
	}
}

func (p Path) evenOdd() bool {
	return p.evenOddFill
}

func (p Path) bin(scale float32) *pathTiles {
	cache := p.tileCache
	if cache == nil {
		tiles := bin(p.curves, p.evenOddFill, scale)
		return &tiles
	}
	if entry := cache.fast.Load(); entry != nil && entry.scale == scale {
		return entry.tiles
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if tiles, ok := cache.byScale[scale]; ok {
		return tiles
	}
	binned := bin(p.curves, p.evenOddFill, scale)
	tiles := &binned
	if cache.byScale == nil {
		cache.byScale = make(map[float32]*pathTiles, 1)
	}
	cache.byScale[scale] = tiles
	if cache.fast.Load() == nil {
		cache.fast.Store(&pathTileCacheEntry{scale: scale, tiles: tiles})
	}
	return tiles
}

func (p Path) binInto(scale float32, dstTiles *[]PathTile, dstCurves *[]PathCurve) pathTiles {
	return binInto(p.curves, p.evenOddFill, scale, dstTiles, dstCurves)
}

type outline struct {
	curves    []PathCurve
	start     Point[float32]
	current   Point[float32]
	nonFinite bool
}

func (o *outline) accepts(points ...Point[float32]) bool {
	allFinite := true
	for _, point := range points {
		if !(isFiniteF32(point.X) && isFiniteF32(point.Y)) {
			allFinite = false
			break
		}
	}
	o.nonFinite = o.nonFinite || !allFinite
	return !o.nonFinite
}

func (o *outline) moveTo(to Point[float32]) {
	if !o.accepts(to) {
		return
	}
	o.close()
	o.start = to
	o.current = to
}

func (o *outline) lineTo(to Point[float32]) {
	if o.accepts(to) && to != o.current {
		o.curves = append(o.curves, pathCurveLine(o.current, to))
		o.current = to
	}
}

func (o *outline) curveTo(to Point[float32], ctrl Point[float32]) {
	if !o.accepts(to, ctrl) || (to == o.current && ctrl == o.current) {
		return
	}
	o.curves = pathCurvePushMonotone(o.curves, o.current, ctrl, to)
	o.current = to
}

func (o *outline) cubicTo(to Point[float32], ctrl1 Point[float32], ctrl2 Point[float32]) {
	const tolerance float32 = 0.25
	if !o.accepts(to, ctrl1, ctrl2) {
		return
	}
	lyonPoint := func(p Point[float32]) lyon.Point { return lyon.NewPoint(p.X, p.Y) }
	cubic := geom.CubicBezierSegment{
		From:  lyonPoint(o.current),
		Ctrl1: lyonPoint(ctrl1),
		Ctrl2: lyonPoint(ctrl2),
		To:    lyonPoint(to),
	}
	cubic.ForEachQuadraticBezier(tolerance, func(quadratic *geom.QuadraticBezierSegment) {
		o.curveTo(NewPoint(quadratic.To.X, quadratic.To.Y), NewPoint(quadratic.Ctrl.X, quadratic.Ctrl.Y))
	})
}

func (o *outline) close() {
	start := o.start
	o.lineTo(start)
}

func (o *outline) intoCurves() ([]PathCurve, error) {
	if o.nonFinite {
		return nil, errNonFinitePoint
	}
	o.close()
	return o.curves, nil
}

func newPathCurve(p0 Point[float32], ctrl Point[float32], p1 Point[float32], sign float32) PathCurve {
	return PathCurve{
		P0: p0,
		P1: p1,
		A: NewPoint(
			float32(p0.X-float32(2.0*ctrl.X))+p1.X,
			float32(p0.Y-float32(2.0*ctrl.Y))+p1.Y,
		),
		B:    NewPoint(2.0*(ctrl.X-p0.X), 2.0*(ctrl.Y-p0.Y)),
		Sign: sign,
		Pad:  0,
	}
}

func pathCurveLine(from Point[float32], to Point[float32]) PathCurve {
	p0, p1, sign := downward(from, to)
	return PathCurve{
		P0:   p0,
		P1:   p1,
		A:    NewPoint[float32](0.0, 0.0),
		B:    NewPoint(p1.X-p0.X, p1.Y-p0.Y),
		Sign: sign,
		Pad:  0,
	}
}

func pathCurvePushMonotone(curves []PathCurve, p0 Point[float32], ctrl Point[float32], p1 Point[float32]) []PathCurve {
	curve := geom.QuadraticBezierSegment{
		From: lyon.NewPoint(p0.X, p0.Y),
		Ctrl: lyon.NewPoint(ctrl.X, ctrl.Y),
		To:   lyon.NewPoint(p1.X, p1.Y),
	}
	curve.ForEachMonotonic(func(monotone *geom.QuadraticBezierSegment) {
		from := NewPoint(monotone.From.X, monotone.From.Y)
		to := NewPoint(monotone.To.X, monotone.To.Y)
		if from == to {
			return
		}
		p0, p1, sign := downward(from, to)
		ctrl := NewPoint(
			clampF32(monotone.Ctrl.X, minF32(p0.X, p1.X), maxF32(p0.X, p1.X)),
			clampF32(monotone.Ctrl.Y, p0.Y, p1.Y),
		)
		curves = append(curves, newPathCurve(p0, ctrl, p1, sign))
	})
	return curves
}

func downward(from Point[float32], to Point[float32]) (Point[float32], Point[float32], float32) {
	if from.Y > to.Y {
		return to, from, -1.0
	}
	return from, to, 1.0
}

const strokeResolutionScale float32 = 2.0
