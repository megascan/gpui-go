package gpui

import (
	"math"
	"slices"
	"testing"

	"github.com/megascan/gpui-go/internal/lyon"
	"github.com/megascan/gpui-go/internal/lyon/geom"
	skiapath "github.com/xo/okage/path"
)

func referenceBuildLyon(
	style PathStyle,
	transform Option[Transform],
	dashArray Option[[]Pixels],
	record func(b *lyon.WithSvg[*lyon.BuilderImpl]),
) (Path, error) {
	raw := lyon.PathSvgBuilder()
	record(raw)
	path := raw.Build()
	if t, ok := transform.Get(); ok {
		path = path.Transformed(t)
	}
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
	switch s := style.(type) {
	case PathStyleStroke:
		builder := skiapath.NewPathBuilder()
		for event := range path.Iter() {
			switch event.Kind {
			case lyon.EventBegin:
				builder.MoveTo(event.At.X, event.At.Y)
			case lyon.EventLine:
				builder.LineTo(event.To.X, event.To.Y)
			case lyon.EventQuadratic:
				builder.QuadTo(event.Ctrl.X, event.Ctrl.Y, event.To.X, event.To.Y)
			case lyon.EventCubic:
				builder.CubicTo(event.Ctrl1.X, event.Ctrl1.Y, event.Ctrl2.X, event.Ctrl2.Y, event.To.X, event.To.Y)
			case lyon.EventEnd:
				if event.Close {
					builder.Close()
				}
			}
		}
		skia, ok := builder.Finish()
		if ok {
			if da, hasDash := dashArray.Get(); hasDash {
				array := make([]float32, len(da))
				for i, length := range da {
					array[i] = float32(length)
				}
				if dash, valid := skiapath.NewStrokeDash(array, 0.0); valid {
					if dashed, dok := skia.Dash(dash, strokeResolutionScale); dok {
						skia = dashed
					}
				}
			}
			stroke := skiapath.Stroke{
				Width:      s.LineWidth,
				MiterLimit: s.MiterLimit,
			}
			switch s.LineCap {
			case LineCapButt:
				stroke.LineCap = skiapath.LineCapButt
			case LineCapSquare:
				stroke.LineCap = skiapath.LineCapSquare
			case LineCapRound:
				stroke.LineCap = skiapath.LineCapRound
			}
			switch s.LineJoin {
			case LineJoinMiter:
				stroke.LineJoin = skiapath.LineJoinMiter
			case LineJoinMiterClip:
				stroke.LineJoin = skiapath.LineJoinMiterClip
			case LineJoinRound:
				stroke.LineJoin = skiapath.LineJoinRound
			case LineJoinBevel:
				stroke.LineJoin = skiapath.LineJoinBevel
			}
			stroked, sok := skia.Stroke(&stroke, strokeResolutionScale)
			if !sok {
				return pathFromCurves(nil, FillRuleNonZero), nil
			}
			curves, err := outlineFromSkia(stroked)
			if err != nil {
				return Path{}, err
			}
			return pathFromCurves(curves, FillRuleNonZero), nil
		}
		return pathFromCurves(nil, FillRuleNonZero), nil
	case PathStyleFill:
		var output outline
		for event := range path.Iter() {
			switch event.Kind {
			case lyon.EventBegin:
				output.moveTo(NewPoint(event.At.X, event.At.Y))
			case lyon.EventLine:
				output.lineTo(NewPoint(event.To.X, event.To.Y))
			case lyon.EventQuadratic:
				output.curveTo(NewPoint(event.To.X, event.To.Y), NewPoint(event.Ctrl.X, event.Ctrl.Y))
			case lyon.EventCubic:
				output.cubicTo(
					NewPoint(event.To.X, event.To.Y),
					NewPoint(event.Ctrl1.X, event.Ctrl1.Y),
					NewPoint(event.Ctrl2.X, event.Ctrl2.Y),
				)
			case lyon.EventEnd:
				output.close()
			}
		}
		curves, err := output.intoCurves()
		if err != nil {
			return Path{}, err
		}
		return pathFromCurves(curves, s.FillRule), nil
	}
	return Path{}, errPathStyle
}

func assertPathParity(
	t *testing.T,
	name string,
	newBuilder func() *PathBuilder,
	buildNew func(*PathBuilder),
	buildRef func(*lyon.WithSvg[*lyon.BuilderImpl]),
) {
	t.Helper()
	b := newBuilder()
	buildNew(b)
	style := b.Style
	transform := b.transform
	dashArray := b.dashArray

	got, gotErr := b.Build()
	want, wantErr := referenceBuildLyon(style, transform, dashArray, buildRef)

	if (gotErr != nil) != (wantErr != nil) {
		t.Fatalf("%s: gotErr=%v, wantErr=%v", name, gotErr, wantErr)
	}
	if gotErr != nil {
		return
	}
	if got.evenOdd() != want.evenOdd() {
		t.Fatalf("%s: evenOdd=%v, want %v", name, got.evenOdd(), want.evenOdd())
	}
	if !slices.Equal(got.curves, want.curves) {
		t.Fatalf("%s: curves mismatch: got %d curves, want %d curves\ngot:  %+v\nwant: %+v", name, len(got.curves), len(want.curves), got.curves, want.curves)
	}
}

func TestPathBuilder_DashArrayRepeatsOddLengths(t *testing.T) {
	b := PathBuilderStroke(Px(1.)).DashArray([]Pixels{Px(5.), Px(3.), Px(2.)})
	got, ok := b.dashArray.Get()
	want := []Pixels{Px(5.), Px(3.), Px(2.), Px(5.), Px(3.), Px(2.)}
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("dash array = %v, %v; want %v", got, ok, want)
	}
}

func TestPathBuilder_Defaults(t *testing.T) {
	if got := DefaultStrokeOptions(); got != (StrokeOptions{LineWidth: 1.0, LineCap: LineCapButt, LineJoin: LineJoinMiter, MiterLimit: 4.0}) {
		t.Fatalf("DefaultStrokeOptions() = %+v", got)
	}
	style, ok := PathBuilderStroke(Px(3.)).Style.(PathStyleStroke)
	if !ok || style.LineWidth != 3.0 || style.MiterLimit != 4.0 {
		t.Fatalf("PathBuilderStroke style = %#v", style)
	}
	fill, ok := PathBuilderFill().Style.(PathStyleFill)
	if !ok || fill.FillRule != FillRuleEvenOdd {
		t.Fatalf("PathBuilderFill style = %#v", fill)
	}
}

func TestPathBuilder_StrokeIsNonZeroAndClosed(t *testing.T) {
	b := PathBuilderStroke(Px(2.))
	b.MoveTo(NewPoint(Px(0.), Px(0.)))
	b.LineTo(NewPoint(Px(10.), Px(0.)))
	path, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	if path.evenOdd() {
		t.Fatal("strokes fill by the non-zero rule")
	}
	if len(path.curves) == 0 {
		t.Fatal("stroke produced no curves")
	}
}

func TestPathBuilder_TransformAppliesToFill(t *testing.T) {
	b := PathBuilderFill()
	b.Translate(NewPoint(Px(5.), Px(7.)))
	b.AddPolygon([]Point[Pixels]{NewPoint(Px(0.), Px(0.)), NewPoint(Px(1.), Px(0.)), NewPoint(Px(1.), Px(1.))}, true)
	path, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	for _, curve := range path.curves {
		if curve.P0.X < 5 || curve.P0.Y < 7 {
			t.Fatalf("curve %+v is not translated", curve)
		}
	}
}

func TestPathBuilder_PointerStylesBuild(t *testing.T) {
	stroke := PathBuilderStroke(Px(2.))
	stroke.Style = &PathStyleStroke{DefaultStrokeOptions()}
	stroke.MoveTo(NewPoint(Px(0.), Px(0.)))
	stroke.LineTo(NewPoint(Px(10.), Px(0.)))
	path, err := stroke.Build()
	if err != nil || len(path.curves) == 0 || path.evenOdd() {
		t.Fatalf("pointer stroke: err = %v, curves = %d, evenOdd = %v", err, len(path.curves), path.evenOdd())
	}

	fill := PathBuilderFill()
	fill.Style = &PathStyleFill{FillOptions{FillRule: FillRuleEvenOdd}}
	fill.AddPolygon([]Point[Pixels]{NewPoint(Px(0.), Px(0.)), NewPoint(Px(1.), Px(0.)), NewPoint(Px(1.), Px(1.))}, true)
	path, err = fill.Build()
	if err != nil || len(path.curves) == 0 || !path.evenOdd() {
		t.Fatalf("pointer fill: err = %v, curves = %d, evenOdd = %v", err, len(path.curves), path.evenOdd())
	}
}

func TestPathBuilder_InvalidStyleReturnsError(t *testing.T) {
	for _, style := range []PathStyle{nil, (*PathStyleStroke)(nil), (*PathStyleFill)(nil)} {
		b := PathBuilderFill()
		b.Style = style
		b.AddPolygon([]Point[Pixels]{NewPoint(Px(0.), Px(0.)), NewPoint(Px(1.), Px(0.)), NewPoint(Px(1.), Px(1.))}, true)
		if _, err := b.Build(); err == nil {
			t.Fatalf("Build with style %#v returned no error", style)
		}
	}
}

func TestPathBuilder_ParityFillAndStroke(t *testing.T) {
	pt := func(x, y float32) Point[Pixels] { return NewPoint(Px(x), Px(y)) }
	lpt := func(x, y float32) lyon.Point { return lyon.NewPoint(x, y) }
	lvec := func(x, y float32) lyon.Vector { return lyon.NewVector(x, y) }

	styles := []struct {
		name       string
		newBuilder func() *PathBuilder
	}{
		{"fill_evenodd", func() *PathBuilder { return PathBuilderFill() }},
		{"fill_nonzero", func() *PathBuilder {
			return PathBuilderFill().WithStyle(PathStyleFill{FillOptions{FillRule: FillRuleNonZero}})
		}},
		{"fill_ptr", func() *PathBuilder {
			return PathBuilderFill().WithStyle(&PathStyleFill{FillOptions{FillRule: FillRuleEvenOdd}})
		}},
		{"stroke_default", func() *PathBuilder { return PathBuilderStroke(Px(2.5)) }},
		{"stroke_round_join_cap", func() *PathBuilder {
			return PathBuilderStroke(Px(3.0)).WithStyle(PathStyleStroke{StrokeOptions{
				LineWidth:  3.0,
				LineCap:    LineCapRound,
				LineJoin:   LineJoinRound,
				MiterLimit: 4.0,
			}})
		}},
		{"stroke_ptr", func() *PathBuilder {
			opts := DefaultStrokeOptions()
			opts.LineWidth = 2.0
			opts.LineCap = LineCapSquare
			opts.LineJoin = LineJoinBevel
			return PathBuilderStroke(Px(2.0)).WithStyle(&PathStyleStroke{opts})
		}},
		{"stroke_dash_even", func() *PathBuilder { return PathBuilderStroke(Px(2.0)).DashArray([]Pixels{Px(4.), Px(2.)}) }},
		{"stroke_dash_odd", func() *PathBuilder { return PathBuilderStroke(Px(2.0)).DashArray([]Pixels{Px(5.), Px(3.), Px(2.)}) }},
	}

	cases := []struct {
		name     string
		buildNew func(*PathBuilder)
		buildRef func(*lyon.WithSvg[*lyon.BuilderImpl])
	}{
		{
			name: "open_path",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(20, 5))
				b.CurveTo(pt(40, 20), pt(30, -10))
				b.CubicBezierTo(pt(60, 0), pt(45, 30), pt(55, -15))
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(20, 5))
				r.QuadraticBezierTo(lpt(30, -10), lpt(40, 20))
				r.CubicBezierTo(lpt(45, 30), lpt(55, -15), lpt(60, 0))
			},
		},
		{
			name: "closed_path",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(10, 10))
				b.CurveTo(pt(110, 90), pt(22, -2))
				b.LineTo(pt(-2, 90))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(10, 10))
				r.QuadraticBezierTo(lpt(22, -2), lpt(110, 90))
				r.LineTo(lpt(-2, 90))
				r.Close()
			},
		},
		{
			name: "consecutive_moveto",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(1, 2))
				b.MoveTo(pt(5, 6))
				b.MoveTo(pt(10, 10))
				b.LineTo(pt(30, 10))
				b.LineTo(pt(30, 30))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(1, 2))
				r.MoveTo(lpt(5, 6))
				r.MoveTo(lpt(10, 10))
				r.LineTo(lpt(30, 10))
				r.LineTo(lpt(30, 30))
				r.Close()
			},
		},
		{
			name: "lineto_before_moveto",
			buildNew: func(b *PathBuilder) {
				b.LineTo(pt(10, 10))
				b.LineTo(pt(30, 10))
				b.LineTo(pt(30, 30))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.LineTo(lpt(10, 10))
				r.LineTo(lpt(30, 10))
				r.LineTo(lpt(30, 30))
				r.Close()
			},
		},
		{
			name: "curves_before_moveto_and_after_close",
			buildNew: func(b *PathBuilder) {
				b.CurveTo(pt(5, 5), pt(99, 99))
				b.LineTo(pt(25, 5))
				b.LineTo(pt(25, 25))
				b.Close()
				b.LineTo(pt(40, 40))
				b.CurveTo(pt(60, 40), pt(50, 20))
				b.Close()
				b.CubicBezierTo(pt(80, 10), pt(20, 60), pt(60, 60))
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.QuadraticBezierTo(lpt(99, 99), lpt(5, 5))
				r.LineTo(lpt(25, 5))
				r.LineTo(lpt(25, 25))
				r.Close()
				r.LineTo(lpt(40, 40))
				r.QuadraticBezierTo(lpt(50, 20), lpt(60, 40))
				r.Close()
				r.CubicBezierTo(lpt(20, 60), lpt(60, 60), lpt(80, 10))
			},
		},
		{
			name: "arc_to_and_relative_arc_to",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(10, 20))
				b.ArcTo(pt(25, 15), Px(30), false, true, pt(60, 40))
				b.RelativeArcTo(pt(20, 20), Px(0), true, false, pt(30, -10))
				b.ArcTo(pt(0, 10), Px(0), false, false, pt(100, 50))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(10, 20))
				r.ArcTo(lvec(25, 15), geom.AngleDegrees(30), lyon.ArcFlags{LargeArc: false, Sweep: true}, lpt(60, 40))
				r.RelativeArcTo(lvec(20, 20), geom.AngleDegrees(0), lyon.ArcFlags{LargeArc: true, Sweep: false}, lvec(30, -10))
				r.ArcTo(lvec(0, 10), geom.AngleDegrees(0), lyon.ArcFlags{LargeArc: false, Sweep: false}, lpt(100, 50))
				r.Close()
			},
		},
		{
			name: "add_polygon_open_and_closed",
			buildNew: func(b *PathBuilder) {
				b.AddPolygon(nil, true)
				b.AddPolygon([]Point[Pixels]{pt(0, 0), pt(15, 0), pt(15, 15)}, true)
				b.AddPolygon([]Point[Pixels]{pt(30, 0), pt(45, 5), pt(40, 20)}, false)
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.AddPolygon(lyon.Polygon[lyon.Point]{Points: nil, Closed: true})
				r.AddPolygon(lyon.Polygon[lyon.Point]{Points: []lyon.Point{lpt(0, 0), lpt(15, 0), lpt(15, 15)}, Closed: true})
				r.AddPolygon(lyon.Polygon[lyon.Point]{Points: []lyon.Point{lpt(30, 0), lpt(45, 5), lpt(40, 20)}, Closed: false})
			},
		},
		{
			name: "transforms",
			buildNew: func(b *PathBuilder) {
				b.Translate(pt(12, -4))
				b.Scale(1.5)
				b.Rotate(35)
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(20, 0))
				b.CurveTo(pt(20, 20), pt(30, 10))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(20, 0))
				r.QuadraticBezierTo(lpt(30, 10), lpt(20, 20))
				r.Close()
			},
		},
		{
			name: "explicit_transform",
			buildNew: func(b *PathBuilder) {
				b.Transform(geom.NewTransform(1.2, 0.3, -0.2, 0.9, 10, 20))
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(15, 0))
				b.LineTo(pt(15, 15))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(15, 0))
				r.LineTo(lpt(15, 15))
				r.Close()
			},
		},
		{
			name: "empty_path",
			buildNew: func(*PathBuilder) {
			},
			buildRef: func(*lyon.WithSvg[*lyon.BuilderImpl]) {
			},
		},
		{
			name: "single_moveto",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(5, 5))
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(5, 5))
			},
		},
	}

	for _, sc := range styles {
		for _, tc := range cases {
			t.Run(sc.name+"/"+tc.name, func(t *testing.T) {
				assertPathParity(t, sc.name+"/"+tc.name, sc.newBuilder, tc.buildNew, tc.buildRef)
			})
		}
	}
}

func TestPathBuilder_NonFiniteCoordinates(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	pt := func(x, y float32) Point[Pixels] { return NewPoint(Px(x), Px(y)) }
	lpt := func(x, y float32) lyon.Point { return lyon.NewPoint(x, y) }

	cases := []struct {
		name     string
		buildNew func(*PathBuilder)
		buildRef func(*lyon.WithSvg[*lyon.BuilderImpl])
	}{
		{
			name: "nan_lineto",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(nan, 10))
				b.LineTo(pt(10, 10))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(nan, 10))
				r.LineTo(lpt(10, 10))
				r.Close()
			},
		},
		{
			name: "inf_lineto",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(inf, 10))
				b.LineTo(pt(10, -inf))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(inf, 10))
				r.LineTo(lpt(10, -inf))
				r.Close()
			},
		},
		{
			name: "single_nan_moveto",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(nan, 0))
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(nan, 0))
			},
		},
		{
			name: "overwritten_nan_moveto",
			buildNew: func(b *PathBuilder) {
				b.MoveTo(pt(nan, 0))
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(10, 0))
				b.LineTo(pt(10, 10))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(nan, 0))
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(10, 0))
				r.LineTo(lpt(10, 10))
				r.Close()
			},
		},
		{
			name: "nan_transform",
			buildNew: func(b *PathBuilder) {
				b.Scale(nan)
				b.MoveTo(pt(0, 0))
				b.LineTo(pt(10, 0))
				b.LineTo(pt(10, 10))
				b.Close()
			},
			buildRef: func(r *lyon.WithSvg[*lyon.BuilderImpl]) {
				r.MoveTo(lpt(0, 0))
				r.LineTo(lpt(10, 0))
				r.LineTo(lpt(10, 10))
				r.Close()
			},
		},
	}

	for _, tc := range cases {
		t.Run("fill/"+tc.name, func(t *testing.T) {
			assertPathParity(t, "fill/"+tc.name, PathBuilderFill, tc.buildNew, tc.buildRef)
		})
		t.Run("stroke/"+tc.name, func(t *testing.T) {
			assertPathParity(t, "stroke/"+tc.name, func() *PathBuilder { return PathBuilderStroke(Px(2.)) }, tc.buildNew, tc.buildRef)
		})
	}
}

func TestPathBuilder_LargePathDoesNotPoolOversizedBuffers(t *testing.T) {
	b := PathBuilderStroke(Px(2.))
	b.MoveTo(NewPoint(Px(0.), Px(0.)))
	for i := 1; i <= maxPooledPathBuilderVerbs+64; i++ {
		b.LineTo(NewPoint(Px(float32(i)), Px(float32(i%7))))
	}
	path, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	if len(path.curves) == 0 {
		t.Fatal("large stroke produced no curves")
	}
}

func BenchmarkPathBuilder_Build(b *testing.B) {
	b.Run("Fill", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			pb := PathBuilderFill()
			pb.MoveTo(NewPoint(Px(10), Px(10)))
			pb.CurveTo(NewPoint(Px(110), Px(90)), NewPoint(Px(22), Px(-2)))
			pb.LineTo(NewPoint(Px(-2), Px(90)))
			pb.Close()
			if _, err := pb.Build(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Stroke", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			pb := PathBuilderStroke(Px(2.5))
			pb.MoveTo(NewPoint(Px(10), Px(10)))
			pb.CurveTo(NewPoint(Px(110), Px(90)), NewPoint(Px(22), Px(-2)))
			pb.LineTo(NewPoint(Px(-2), Px(90)))
			pb.Close()
			if _, err := pb.Build(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
