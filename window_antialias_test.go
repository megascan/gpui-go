package gpui

import "testing"

type windowAntialiasFlags struct {
	quad, shadow, path, underline bool
}

func windowAntialiasPaint(t *testing.T, window *Window) windowAntialiasFlags {
	t.Helper()
	bounds := NewBounds(NewPoint(Px(10.), Px(10.)), NewSize(Px(20.), Px(20.)))
	radii := Corners[Pixels]{TopLeft: Px(6.), TopRight: Px(6.), BottomRight: Px(6.), BottomLeft: Px(6.)}
	window.nextFrame.scene.Clear()
	window.PaintQuad(NewQuad(bounds, radii, White().ToBackground(), Edges[Pixels]{}, Hsla{}, BorderStyleSolid))
	window.PaintDropShadows(bounds, radii, []BoxShadow{NewBoxShadow(Px(0.), Px(2.), Black())})
	builder := PathBuilderFill()
	builder.MoveTo(NewPoint(Px(0.), Px(0.)))
	builder.LineTo(NewPoint(Px(10.), Px(1.)))
	builder.LineTo(NewPoint(Px(3.), Px(9.)))
	builder.Close()
	path, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	window.PaintPath(path, Red().ToBackground())
	window.PaintUnderline(NewPoint(Px(0.), Px(40.)), Px(30.), UnderlineStyle{Thickness: Px(1.), Color: Some(Red()), Wavy: true})
	scene := &window.nextFrame.scene
	if len(scene.Quads) == 0 || len(scene.Shadows) != 1 || len(scene.Paths) != 1 || len(scene.Underlines) != 1 {
		t.Fatalf("primitives: %d quads, %d shadows, %d paths, %d underlines", len(scene.Quads), len(scene.Shadows), len(scene.Paths), len(scene.Underlines))
	}
	flags := windowAntialiasFlags{
		quad:      scene.Quads[0].Background.pad != 0,
		shadow:    scene.Shadows[0].Aliased.AsBool(),
		path:      scene.Paths[0].paint.Aliased.AsBool(),
		underline: scene.Underlines[0].Aliased.AsBool(),
	}
	for _, quad := range scene.Quads {
		if (quad.Background.pad != 0) != flags.quad {
			t.Fatalf("quads of one PaintQuad disagree: %+v", scene.Quads)
		}
	}
	return flags
}

func TestWindow_AntialiasOffMarksEveryEdgePrimitiveAndNests(t *testing.T) {
	windowTestRunPaint(t, func(t *testing.T, window *Window) {
		on := windowAntialiasFlags{}
		off := windowAntialiasFlags{quad: true, shadow: true, path: true, underline: true}
		if got := windowAntialiasPaint(t, window); got != on || !window.Antialias() {
			t.Fatalf("default: %+v", got)
		}
		window.withElementAntialias(Some(false), func(window *Window) struct{} {
			if got := windowAntialiasPaint(t, window); got != off || window.Antialias() {
				t.Fatalf("off: %+v", got)
			}
			window.withElementAntialias(None[bool](), func(window *Window) struct{} {
				if got := windowAntialiasPaint(t, window); got != off {
					t.Fatalf("inherited off: %+v", got)
				}
				return struct{}{}
			})
			window.withElementAntialias(Some(true), func(window *Window) struct{} {
				if got := windowAntialiasPaint(t, window); got != on {
					t.Fatalf("child back on: %+v", got)
				}
				return struct{}{}
			})
			return struct{}{}
		})
		if got := windowAntialiasPaint(t, window); got != on {
			t.Fatalf("after the scope: %+v", got)
		}
	})
}

type windowAntialiasView struct {
	child Option[bool]
}

func (v *windowAntialiasView) Render(_ *Window, _ *Context[windowAntialiasView]) IntoElement {
	child := NewDiv().Size(Px(20.)).Rounded(Px(6.)).Bg(White())
	if enabled, ok := v.child.Get(); ok {
		child = child.Antialias(enabled)
	}
	return NewDiv().Size(Px(100.)).Child(child)
}

func TestApp_SetAntialiasIsTheDefaultThatStyleAntialiasOverrides(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		aliased := func(child Option[bool], appDefault bool) bool {
			cx.Update(func(cx *App) { cx.SetAntialias(appDefault) })
			window := cx.AddWindow(func(*Window, *Context[windowAntialiasView]) *windowAntialiasView {
				return &windowAntialiasView{child: child}
			})
			var quads []Quad
			windowTestMust(cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) {
				window.Draw(cx).Clear(cx)
				quads = window.PaintedQuads()
			}))
			if len(quads) == 0 {
				t.Fatal("no quads painted")
			}
			return quads[0].Background.pad != 0
		}
		if aliased(None[bool](), true) {
			t.Error("default should anti-alias")
		}
		if !aliased(None[bool](), false) {
			t.Error("SetAntialias(false) should turn anti-aliasing off")
		}
		if aliased(Some(true), false) {
			t.Error("Antialias(true) should override the app default")
		}
		if !aliased(Some(false), true) {
			t.Error("Antialias(false) should override the app default")
		}
		cx.Update(func(cx *App) {
			if !cx.Antialias() {
				t.Error("App.Antialias after SetAntialias(true)")
			}
		})
	})
}

type windowAntialiasCanvasView struct{}

func (*windowAntialiasCanvasView) Render(_ *Window, _ *Context[windowAntialiasCanvasView]) IntoElement {
	return NewCanvas(func(Bounds[Pixels], *Window, *App) struct{} { return struct{}{} },
		func(bounds Bounds[Pixels], _ struct{}, window *Window, _ *App) {
			window.PaintQuad(NewQuad(bounds, CornersAll(Px(4.)), White().ToBackground(), Edges[Pixels]{}, Hsla{}, BorderStyleSolid))
		}).Size(Px(20.)).Antialias(false)
}

func TestCanvas_AntialiasOffReachesItsPaintCallback(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(*Window, *Context[windowAntialiasCanvasView]) *windowAntialiasCanvasView {
			return &windowAntialiasCanvasView{}
		})
		windowTestMust(cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) {
			window.Draw(cx).Clear(cx)
			quads := window.PaintedQuads()
			if len(quads) == 0 || quads[0].Background.pad == 0 {
				t.Fatalf("canvas quads = %+v", quads)
			}
		}))
	})
}

type windowAntialiasCachedRoot struct {
	antialias bool
	child     Entity[windowTestCachedChild]
}

func (r *windowAntialiasCachedRoot) Render(_ *Window, _ *Context[windowAntialiasCachedRoot]) IntoElement {
	var childStyle StyleRefinement
	divTestStyled(&childStyle).Size(Px(100.))
	return NewDiv().Size(Px(200.)).Antialias(r.antialias).Child(r.child.Clone().Cached(childStyle))
}

func TestWindow_CachedViewFollowsInheritedAntialias(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		child := cx.New(func(*Context[windowTestCachedChild]) *windowTestCachedChild { return &windowTestCachedChild{} })
		window := cx.AddWindow(func(*Window, *Context[windowAntialiasCachedRoot]) *windowAntialiasCachedRoot {
			return &windowAntialiasCachedRoot{antialias: true, child: child.Clone()}
		})
		defer func() {
			_ = window.Update(cx, func(root *windowAntialiasCachedRoot, _ *Window, _ *Context[windowAntialiasCachedRoot]) {
				root.child.Release()
			})
			child.Release()
		}()
		draw := func(antialias bool) (aliased bool, renders int) {
			t.Helper()
			windowTestMust(window.Update(cx, func(root *windowAntialiasCachedRoot, _ *Window, cx *Context[windowAntialiasCachedRoot]) {
				root.antialias = antialias
				cx.Notify()
			}))
			windowTestMust(cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) {
				window.Draw(cx).Clear(cx)
				quads := window.renderedFrame.scene.Quads
				if len(quads) != 1 {
					t.Fatalf("quads = %d", len(quads))
				}
				aliased, renders = quads[0].Background.pad != 0, child.Read(cx).renders
			}))
			return aliased, renders
		}
		if aliased, renders := draw(true); aliased || renders != 1 {
			t.Fatalf("first frame: aliased %v, renders %d", aliased, renders)
		}
		if aliased, renders := draw(true); aliased || renders != 1 {
			t.Fatalf("unchanged frame re-rendered the cached child: aliased %v, renders %d", aliased, renders)
		}
		if aliased, _ := draw(false); !aliased {
			t.Fatal("cached child kept its anti-aliased primitives after the parent turned anti-aliasing off")
		}
		if aliased, _ := draw(true); aliased {
			t.Fatal("cached child stayed aliased after the parent turned anti-aliasing back on")
		}
	})
}
