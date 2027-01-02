package gpui

import (
	"math"
	"slices"
	"testing"
)

func TestPathWinding_RectangleIsNineTiles(t *testing.T) {
	path := pathWindingTestSquare(t, 100., 40., 900., 600.)
	if got := len(path.bin(1.25).tiles()); got != 9 {
		t.Fatalf("got %d tiles, want 9", got)
	}
}

func TestPathWinding_HugePathPaintsOnlyVisibleTiles(t *testing.T) {
	path := pathWindingTestSquare(t, -20000., -20000., 20000., 20000.)
	tileCount := len(path.bin(1.5).tiles())
	if !(tileCount < 10_000) {
		t.Fatalf("%d tiles", tileCount)
	}

	mask := Bounds[Pixels]{
		Origin: NewPoint(Px(300.), Px(200.)),
		Size:   NewSize(Px(120.), Px(90.)),
	}
	var scene Scene
	scene.InsertPrimitive(NewPaintedPath(
		path,
		1.5,
		ContentMask[Pixels]{Bounds: mask},
		Black().ToBackground(),
	))
	scene.Finish()
	painted := 0
	for _, path := range scene.Paths {
		painted += path.TileCount()
	}
	if !(painted > 0 && painted < 20) {
		t.Fatalf("%d tiles", painted)
	}
}

func TestPathWinding_OverflowingPathsAreSkipped(t *testing.T) {
	radius := float32(math.MaxFloat32) / 4.0
	path := pathWindingTestSquare(t, -radius, -radius, radius, radius)
	if len(path.bin(1.0).tiles()) == 0 {
		t.Fatal("expected tiles at scale 1")
	}
	if len(path.bin(4.0).tiles()) != 0 {
		t.Fatal("expected no tiles at scale 4")
	}
	radius = float32(math.MaxFloat32) * 0.75
	path = pathWindingTestSquare(t, -radius, -radius, radius, radius)
	if len(path.bin(1.0).tiles()) != 0 {
		t.Fatal("expected no tiles")
	}
}

func TestPathWinding_NonFinitePointFailsPath(t *testing.T) {
	var o outline
	o.moveTo(NewPoint[float32](0., 0.))
	o.lineTo(NewPoint[float32](10., 0.))
	o.lineTo(NewPoint[float32](10., 10.))
	o.moveTo(NewPoint[float32](20., 0.))
	o.lineTo(NewPoint(float32(math.NaN()), 5.))
	o.lineTo(NewPoint[float32](30., 10.))
	if _, err := o.intoCurves(); err == nil {
		t.Fatal("expected an error")
	}
}

func TestPathWinding_EndpointsBalance(t *testing.T) {
	curvedFill := PathBuilderFill()
	curvedFill.MoveTo(NewPoint(Px(450.3), Px(280.7)))
	curvedFill.CurveTo(NewPoint(Px(530.3), Px(230.7)), NewPoint(Px(450.3), Px(230.7)))
	curvedFill.ArcTo(
		NewPoint(Px(30.), Px(30.)),
		Px(0.),
		false,
		false,
		NewPoint(Px(590.3), Px(230.7)),
	)
	curvedFill.Close()

	stroke := PathBuilderStroke(Px(2.))
	stroke.MoveTo(NewPoint(Px(80.3), Px(500.7)))
	stroke.CubicBezierTo(
		NewPoint(Px(900.), Px(250.)),
		NewPoint(Px(300.), Px(50.)),
		NewPoint(Px(700.), Px(800.)),
	)

	dashed := PathBuilderStroke(Px(3.)).DashArray([]Pixels{Px(9.), Px(4.)})
	dashed.MoveTo(NewPoint(Px(50.3), Px(10.7)))
	dashed.ArcTo(
		NewPoint(Px(40.), Px(40.)),
		Px(0.),
		false,
		true,
		NewPoint(Px(90.3), Px(50.7)),
	)

	for _, tc := range []struct {
		name    string
		builder *PathBuilder
	}{
		{"curved fill", curvedFill},
		{"stroke", stroke},
		{"dashed stroke", dashed},
	} {
		curves, _, err := tc.builder.outline()
		if err != nil {
			t.Fatal(err)
		}
		type key struct{ x, y uint32 }
		balance := map[key]int32{}
		for i := range curves {
			for _, endpoint := range curves[i].endpoints() {
				balance[key{math.Float32bits(endpoint.point.X), math.Float32bits(endpoint.point.Y)}] += endpoint.step
			}
		}
		if len(balance) == 0 {
			t.Fatalf("%s produced no curves", tc.name)
		}
		for k, sum := range balance {
			if sum != 0 {
				t.Fatalf("%s: endpoints at (%v, %v) do not balance", tc.name, math.Float32frombits(k.x), math.Float32frombits(k.y))
			}
		}
	}
}

func pathWindingTestSquare(t *testing.T, left, top, right, bottom float32) Path {
	t.Helper()
	builder := PathBuilderFill()
	corners := [][2]float32{{left, top}, {right, top}, {right, bottom}, {left, bottom}}
	points := make([]Point[Pixels], len(corners))
	for i, c := range corners {
		points[i] = NewPoint(Px(c[0]), Px(c[1]))
	}
	builder.AddPolygon(points, true)
	path, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func pathWindingTestCurved(t *testing.T) Path {
	t.Helper()
	builder := PathBuilderFill()
	builder.MoveTo(NewPoint(Px(120.), Px(80.)))
	builder.CurveTo(NewPoint(Px(240.), Px(40.)), NewPoint(Px(160.), Px(20.)))
	builder.ArcTo(NewPoint(Px(30.), Px(30.)), Px(0.), false, false, NewPoint(Px(280.), Px(140.)))
	builder.Close()
	path, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func pathWindingTestStroke(t *testing.T) Path {
	t.Helper()
	builder := PathBuilderStroke(Px(3.))
	builder.MoveTo(NewPoint(Px(40.), Px(200.)))
	builder.CubicBezierTo(NewPoint(Px(320.), Px(120.)), NewPoint(Px(120.), Px(40.)), NewPoint(Px(260.), Px(280.)))
	path, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func collectScenePathData(scene *Scene) ([]PathPaint, []PathCurve, []PathTile) {
	var paints []PathPaint
	var curves []PathCurve
	var tiles []PathTile
	for _, p := range scene.Paths {
		p.AppendTo(&paints, &curves, &tiles)
	}
	return paints, curves, tiles
}

func TestPathWinding_ScenePaintPathMatchesNewPaintedPath(t *testing.T) {
	rect := pathWindingTestSquare(t, 20., 30., 260., 190.)
	curved := pathWindingTestCurved(t)
	stroke := pathWindingTestStroke(t)
	offscreen := pathWindingTestSquare(t, 2000., 2000., 2200., 2200.)
	overflowRadius := float32(math.MaxFloat32) * 0.75
	overflow := pathWindingTestSquare(t, -overflowRadius, -overflowRadius, overflowRadius, overflowRadius)

	mask := ContentMask[Pixels]{Bounds: Bounds[Pixels]{
		Origin: NewPoint(Px(0.), Px(0.)),
		Size:   NewSize(Px(400.), Px(320.)),
	}}
	scale := float32(1.5)
	colors := []Background{Black().ToBackground(), Red().ToBackground(), Blue().ToBackground()}

	var arenaScene Scene
	arenaScene.paintPath(rect, scale, mask, colors[0], 0)
	arenaScene.paintPath(curved, scale, mask, colors[1], 0)
	arenaScene.paintPath(stroke, scale, mask, colors[2], 0)
	tilesBeforeCulled := len(arenaScene.pathTiles)
	curvesBeforeCulled := len(arenaScene.pathCurves)

	arenaScene.paintPath(offscreen, scale, mask, colors[0], 0)
	arenaScene.paintPath(Path{}, scale, mask, colors[0], 0)
	arenaScene.paintPath(overflow, scale, mask, colors[0], 0)
	if len(arenaScene.pathTiles) != tilesBeforeCulled || len(arenaScene.pathCurves) != curvesBeforeCulled {
		t.Fatalf("culled/empty/overflowing paths grew arenas: tiles %d->%d, curves %d->%d",
			tilesBeforeCulled, len(arenaScene.pathTiles), curvesBeforeCulled, len(arenaScene.pathCurves))
	}
	arenaScene.Finish()

	var refScene Scene
	refScene.InsertPrimitive(NewPaintedPath(rect, scale, mask, colors[0]))
	refScene.InsertPrimitive(NewPaintedPath(curved, scale, mask, colors[1]))
	refScene.InsertPrimitive(NewPaintedPath(stroke, scale, mask, colors[2]))
	refScene.InsertPrimitive(NewPaintedPath(offscreen, scale, mask, colors[0]))
	refScene.InsertPrimitive(NewPaintedPath(Path{}, scale, mask, colors[0]))
	refScene.InsertPrimitive(NewPaintedPath(overflow, scale, mask, colors[0]))
	refScene.Finish()

	gotPaints, gotCurves, gotTiles := collectScenePathData(&arenaScene)
	wantPaints, wantCurves, wantTiles := collectScenePathData(&refScene)
	if len(gotTiles) == 0 || len(gotCurves) == 0 {
		t.Fatalf("expected non-empty tiles and curves, got %d tiles and %d curves", len(gotTiles), len(gotCurves))
	}
	if !slices.Equal(gotPaints, wantPaints) {
		t.Fatalf("paints mismatch: got %v, want %v", gotPaints, wantPaints)
	}
	if !slices.Equal(gotCurves, wantCurves) {
		t.Fatalf("curves mismatch: got %d, want %d", len(gotCurves), len(wantCurves))
	}
	if !slices.Equal(gotTiles, wantTiles) {
		t.Fatalf("tiles mismatch: got %d, want %d", len(gotTiles), len(wantTiles))
	}
}

func TestPathWinding_SceneReplayIsolatesArenas(t *testing.T) {
	mask := ContentMask[Pixels]{Bounds: Bounds[Pixels]{
		Origin: NewPoint(Px(0.), Px(0.)),
		Size:   NewSize(Px(500.), Px(400.)),
	}}
	p1 := pathWindingTestSquare(t, 10., 20., 200., 160.)
	p2 := pathWindingTestCurved(t)

	var prev Scene
	prev.paintPath(p1, 1.25, mask, Red().ToBackground(), 0)
	prev.paintPath(p2, 1.25, mask, Blue().ToBackground(), 0)
	replayRange := Range{Start: 0, End: len(prev.paintOperations)}

	var next Scene
	next.Replay(replayRange, &prev)
	next.Finish()

	wantPaints, wantCurves, wantTiles := collectScenePathData(&next)
	if len(wantTiles) == 0 || len(wantCurves) == 0 {
		t.Fatal("expected replayed path tiles and curves")
	}

	prev.Clear()
	prev.paintPath(pathWindingTestStroke(t), 2.0, mask, Green().ToBackground(), 1)
	prev.paintPath(pathWindingTestSquare(t, 50., 50., 450., 350.), 2.0, mask, Black().ToBackground(), 0)
	prev.Finish()

	gotPaints, gotCurves, gotTiles := collectScenePathData(&next)
	if !slices.Equal(gotPaints, wantPaints) {
		t.Fatal("replayed paints changed after prev.Clear and overwrite")
	}
	if !slices.Equal(gotCurves, wantCurves) {
		t.Fatal("replayed curves changed after prev.Clear and overwrite")
	}
	if !slices.Equal(gotTiles, wantTiles) {
		t.Fatal("replayed tiles changed after prev.Clear and overwrite")
	}
}

func TestPathWinding_BinIntoSteadyStateZeroAllocs(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("sync.Pool randomly drops pooled pathBinners under -race")
	}
	paths := []Path{
		pathWindingTestSquare(t, 10., 20., 300., 220.),
		pathWindingTestCurved(t),
		pathWindingTestStroke(t),
	}
	mask := ContentMask[Pixels]{Bounds: Bounds[Pixels]{
		Origin: NewPoint(Px(0.), Px(0.)),
		Size:   NewSize(Px(500.), Px(400.)),
	}}

	var dstTiles []PathTile
	var dstCurves []PathCurve
	for _, p := range paths {
		p.binInto(1.5, &dstTiles, &dstCurves)
	}
	binAllocs := testing.AllocsPerRun(50, func() {
		dstTiles = dstTiles[:0]
		dstCurves = dstCurves[:0]
		for _, p := range paths {
			p.binInto(1.5, &dstTiles, &dstCurves)
		}
	})
	if binAllocs != 0 {
		t.Fatalf("steady-state binInto allocated %.2f allocs/run, want 0", binAllocs)
	}

	var scene Scene
	for i := 0; i < 2; i++ {
		scene.Clear()
		for _, p := range paths {
			scene.paintPath(p, 1.5, mask, Black().ToBackground(), 0)
		}
		scene.Finish()
	}
	sceneAllocs := testing.AllocsPerRun(50, func() {
		scene.Clear()
		for _, p := range paths {
			scene.paintPath(p, 1.5, mask, Black().ToBackground(), 0)
		}
		scene.Finish()
	})
	if sceneAllocs != 0 {
		t.Fatalf("steady-state Scene.paintPath allocated %.2f allocs/run, want 0", sceneAllocs)
	}
}
