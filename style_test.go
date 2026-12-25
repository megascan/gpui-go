package gpui

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/megascan/gpui-go/gpuiutil"
)

func TestStyle_BasicHighlightStyleCombination(t *testing.T) {
	styleA := HighlightStyle{}
	styleB := HighlightStyle{}
	styleA = styleA.Highlight(styleB)
	if styleA != (HighlightStyle{}) {
		t.Fatalf("Combining empty styles should not produce a non-empty style.")
	}

	styleB = HighlightStyle{
		Color:           Some(Red()),
		Strikethrough:   Some(StrikethroughStyle{Thickness: Px(2.), Color: Some(Blue())}),
		FadeOut:         Some[float32](0.),
		FontStyle:       Some(FontStyleItalic),
		FontWeight:      Some(FontWeight(300.)),
		BackgroundColor: Some(Yellow()),
		Underline:       Some(UnderlineStyle{Thickness: Px(2.), Color: Some(Red()), Wavy: true}),
	}
	expectedStyle := styleB

	styleA = styleA.Highlight(styleB)
	if styleA != expectedStyle {
		t.Fatalf("Blending an empty style with another style should return the other style\n got %+v\nwant %+v", styleA, expectedStyle)
	}

	styleB = styleB.Highlight(HighlightStyle{})
	if styleB != expectedStyle {
		t.Fatalf("Blending a style with an empty style should not change the style.\n got %+v\nwant %+v", styleB, expectedStyle)
	}

	styleC := expectedStyle

	styleD := HighlightStyle{
		Color:           Some(Blue().Alpha(0.7)),
		Strikethrough:   Some(StrikethroughStyle{Thickness: Px(4.), Color: Some(Red())}),
		FadeOut:         Some[float32](0.),
		FontStyle:       Some(FontStyleOblique),
		FontWeight:      Some(FontWeight(800.)),
		BackgroundColor: Some(Green()),
		Underline:       Some(UnderlineStyle{Thickness: Px(4.), Color: None[Hsla](), Wavy: false}),
	}

	expectedStyle = HighlightStyle{
		Color:           Some(Red().Blend(Blue().Alpha(0.7))),
		Strikethrough:   Some(StrikethroughStyle{Thickness: Px(4.), Color: Some(Red())}),
		FadeOut:         Some[float32](0.),
		FontStyle:       Some(FontStyleOblique),
		FontWeight:      Some(FontWeight(800.)),
		BackgroundColor: Some(Green()),
		Underline:       Some(UnderlineStyle{Thickness: Px(4.), Color: None[Hsla](), Wavy: false}),
	}

	styleC = styleC.Highlight(styleD)
	if styleC != expectedStyle {
		t.Fatalf("Blending styles should blend properties where possible and override all others\n got %+v\nwant %+v", styleC, expectedStyle)
	}
}

type rangedHighlight struct {
	r Range
	h HighlightStyle
}

func rangedHighlights(items ...rangedHighlight) func(func(Range, HighlightStyle) bool) {
	return func(yield func(Range, HighlightStyle) bool) {
		for _, item := range items {
			if !yield(item.r, item.h) {
				return
			}
		}
	}
}

func TestStyle_CombineHighlights(t *testing.T) {
	var got []rangedHighlight
	for r, h := range CombineHighlights(
		rangedHighlights(
			rangedHighlight{Range{0, 5}, Green().ToHighlightStyle()},
			rangedHighlight{Range{4, 10}, FontWeightBold.ToHighlightStyle()},
			rangedHighlight{Range{15, 20}, Yellow().ToHighlightStyle()},
		),
		rangedHighlights(
			rangedHighlight{Range{2, 6}, FontStyleItalic.ToHighlightStyle()},
			rangedHighlight{Range{1, 3}, Blue().ToHighlightStyle()},
			rangedHighlight{Range{21, 23}, Red().ToHighlightStyle()},
		),
	) {
		got = append(got, rangedHighlight{r, h})
	}
	want := []rangedHighlight{
		{Range{0, 1}, HighlightStyle{Color: Some(Green())}},
		{Range{1, 2}, HighlightStyle{Color: Some(Blue())}},
		{Range{2, 3}, HighlightStyle{Color: Some(Blue()), FontStyle: Some(FontStyleItalic)}},
		{Range{3, 4}, HighlightStyle{Color: Some(Green()), FontStyle: Some(FontStyleItalic)}},
		{Range{4, 5}, HighlightStyle{Color: Some(Green()), FontWeight: Some(FontWeightBold), FontStyle: Some(FontStyleItalic)}},
		{Range{5, 6}, HighlightStyle{FontWeight: Some(FontWeightBold), FontStyle: Some(FontStyleItalic)}},
		{Range{6, 10}, HighlightStyle{FontWeight: Some(FontWeightBold)}},
		{Range{15, 20}, HighlightStyle{Color: Some(Yellow())}},
		{Range{21, 23}, HighlightStyle{Color: Some(Red())}},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestStyle_TextStyleRefinement(t *testing.T) {
	style := DefaultStyle()
	style.Refine(newTestStyled().TextSize(Px(20.0)))
	style.Refine(newTestStyled().FontWeight(FontWeightSemibold))

	if got := style.TextStyle().FontSize; got != Some(Px(20.0).ToAbsoluteLength()) {
		t.Fatalf("font_size = %v", got)
	}
	if got := style.TextStyle().FontWeight; got != Some(FontWeightSemibold) {
		t.Fatalf("font_weight = %v", got)
	}
}

func TestStyle_StyleFromRefinement(t *testing.T) {
	got := StyleFromRefinement(StyleRefinement{})
	want := DefaultStyle()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("StyleFromRefinement(empty) != DefaultStyle()\n got %+v\nwant %+v", got, want)
	}
	if got.Display != DisplayBlock {
		t.Errorf("Display = %v, want DisplayBlock", got.Display)
	}
	if got.FlexShrink != 1.0 {
		t.Errorf("FlexShrink = %v, want 1.0", got.FlexShrink)
	}
	if got.Overflow != (PointOf[Overflow]{X: OverflowVisible, Y: OverflowVisible}) {
		t.Errorf("Overflow = %+v, want OverflowVisible", got.Overflow)
	}
	if got.Inset != EdgesLengthAuto() {
		t.Errorf("Inset = %+v, want EdgesLengthAuto()", got.Inset)
	}
	if got.Size != SizeLengthAuto() || got.MinSize != SizeLengthAuto() || got.MaxSize != SizeLengthAuto() {
		t.Errorf("Size/MinSize/MaxSize = %+v/%+v/%+v, want SizeLengthAuto()", got.Size, got.MinSize, got.MaxSize)
	}
	if got.FlexBasis != LengthAuto() {
		t.Errorf("FlexBasis = %+v, want LengthAuto()", got.FlexBasis)
	}
	if got.Margin != EdgesLengthZero() {
		t.Errorf("Margin = %+v, want EdgesLengthZero()", got.Margin)
	}

	partial := StyleRefinement{
		Display:    Some(DisplayFlex),
		FlexGrow:   Some[float32](2.0),
		Inset:      EdgesOfRefinement[Length]{Top: Some(LengthDefinite(DefiniteLengthAbsolute(Px(8).ToAbsoluteLength())))},
		Size:       SizeOfRefinement[Length]{Width: Some(LengthDefinite(DefiniteLengthAbsolute(Px(100).ToAbsoluteLength())))},
		Margin:     EdgesOfRefinement[Length]{Left: Some(LengthDefinite(DefiniteLengthAbsolute(Px(4).ToAbsoluteLength())))},
		Background: Some[Fill](Red().ToFill()),
	}
	gotPartial := StyleFromRefinement(partial)
	wantPartial := DefaultStyle().Refined(partial)
	if !reflect.DeepEqual(gotPartial, wantPartial) {
		t.Fatalf("StyleFromRefinement(partial) != DefaultStyle().Refined(partial)\n got %+v\nwant %+v", gotPartial, wantPartial)
	}
	if gotPartial.Display != DisplayFlex {
		t.Errorf("partial Display = %v, want DisplayFlex", gotPartial.Display)
	}
	if gotPartial.FlexGrow != 2.0 || gotPartial.FlexShrink != 1.0 {
		t.Errorf("partial FlexGrow/FlexShrink = %v/%v, want 2.0/1.0", gotPartial.FlexGrow, gotPartial.FlexShrink)
	}
	if gotPartial.Inset.Top != LengthDefinite(DefiniteLengthAbsolute(Px(8).ToAbsoluteLength())) || gotPartial.Inset.Bottom != LengthAuto() {
		t.Errorf("partial Inset = %+v, want Top=8px and Bottom=Auto", gotPartial.Inset)
	}
	if gotPartial.Size.Width != LengthDefinite(DefiniteLengthAbsolute(Px(100).ToAbsoluteLength())) || gotPartial.Size.Height != LengthAuto() {
		t.Errorf("partial Size = %+v, want Width=100px and Height=Auto", gotPartial.Size)
	}
	if gotPartial.Margin.Left != LengthDefinite(DefiniteLengthAbsolute(Px(4).ToAbsoluteLength())) || gotPartial.Margin.Right != LengthDefinite(DefiniteLengthAbsolute(AbsoluteLength{})) {
		t.Errorf("partial Margin = %+v, want Left=4px and Right=0px", gotPartial.Margin)
	}
}

func TestStyle_TextStyleFromRefinement(t *testing.T) {
	got := TextStyleFromRefinement(TextStyleRefinement{})
	want := DefaultTextStyle()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TextStyleFromRefinement(empty) != DefaultTextStyle()\n got %+v\nwant %+v", got, want)
	}
	if got.Color != Black() {
		t.Errorf("Color = %+v, want Black()", got.Color)
	}
	if got.FontFamily != ".SystemUIFont" {
		t.Errorf("FontFamily = %q, want .SystemUIFont", got.FontFamily)
	}
	if got.FontSize != Rems(1.).ToAbsoluteLength() {
		t.Errorf("FontSize = %+v, want 1rem", got.FontSize)
	}
	if got.LineHeight != Phi() {
		t.Errorf("LineHeight = %+v, want Phi()", got.LineHeight)
	}
	if got.FontWeight != DefaultFontWeight() {
		t.Errorf("FontWeight = %v, want DefaultFontWeight()", got.FontWeight)
	}

	partial := TextStyleRefinement{
		Color:      Some(Blue()),
		FontWeight: Some(FontWeightBold),
		LineClamp:  Some(3),
	}
	gotPartial := TextStyleFromRefinement(partial)
	wantPartial := DefaultTextStyle().Refined(partial)
	if !reflect.DeepEqual(gotPartial, wantPartial) {
		t.Fatalf("TextStyleFromRefinement(partial) != DefaultTextStyle().Refined(partial)\n got %+v\nwant %+v", gotPartial, wantPartial)
	}
	if gotPartial.Color != Blue() {
		t.Errorf("partial Color = %+v, want Blue()", gotPartial.Color)
	}
	if gotPartial.FontWeight != FontWeightBold {
		t.Errorf("partial FontWeight = %v, want FontWeightBold", gotPartial.FontWeight)
	}
	if gotPartial.LineClamp != Some(3) {
		t.Errorf("partial LineClamp = %v, want Some(3)", gotPartial.LineClamp)
	}
	if gotPartial.FontFamily != ".SystemUIFont" || gotPartial.FontSize != Rems(1.).ToAbsoluteLength() || gotPartial.LineHeight != Phi() {
		t.Errorf("partial unset fields changed: family=%q size=%+v lineHeight=%+v", gotPartial.FontFamily, gotPartial.FontSize, gotPartial.LineHeight)
	}
}

func newTestStyled() *Styled[*StyleRefinement] {
	var s Styled[*StyleRefinement]
	BindStyled(&s, &StyleRefinement{})
	return &s
}

type styleTestPaintView struct {
	paint func(bounds Bounds[Pixels], window *Window, cx *App)
}

func (v *styleTestPaintView) Render(_ *Window, _ *Context[styleTestPaintView]) IntoElement {
	return &windowTestCanvas{sizeFull: true, paint: v.paint}
}

func TestStyle_BorderIsCompositedIntoTheBackgroundQuad(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		type result struct {
			composited, clearedBorder, borderQuads, beforeContent int
		}
		var results []result
		cases := []struct {
			border  Hsla
			radius  Pixels
			opacity float32
			content bool
		}{
			{Black(), Px(9.), 1, false},
			{Black().Opacity(0.5), Px(9.), 1, false},
			{Black(), Px(9.), 0.5, false},
			{Black(), Px(0.), 1, false},
			{Black(), Px(9.), 1, true},
			{Black().Opacity(0.5), Px(9.), 1, true},
		}
		bounds := NewBounds(NewPoint(Px(10.3), Px(20.6)), NewSize(Px(18.), Px(18.)))
		paint := func(_ Bounds[Pixels], window *Window, cx *App) {
			results = results[:0]
			for _, c := range cases {
				style := DefaultStyle()
				styled := newTestStyled()
				styled.Bg(White())
				styled.Border(Px(2.))
				styled.BorderColor(c.border)
				style.Refine(styled.Rounded(c.radius))
				window.nextFrame.scene.Clear()
				var r result
				window.withElementOpacity(Some(c.opacity), func(window *Window) struct{} {
					style.Paint(bounds, window, cx, func(window *Window, _ *App) {
						r.beforeContent = len(window.nextFrame.scene.Quads)
						if c.content {
							window.PaintQuad(NewFill(bounds, Red().ToBackground()))
						}
					})
					return struct{}{}
				})
				border := c.border.Opacity(c.opacity)
				for i, quad := range window.nextFrame.scene.Quads {
					if quad.BorderWidths == (Edges[ScaledPixels]{}) {
						continue
					}
					r.borderQuads++
					if i < r.beforeContent && quad.BorderColor == border {
						r.composited++
					}
					if i < r.beforeContent && quad.BorderColor.A == 0 {
						r.clearedBorder++
					}
				}
				results = append(results, r)
			}
		}
		window := cx.AddWindow(func(*Window, *Context[styleTestPaintView]) *styleTestPaintView {
			return &styleTestPaintView{paint: paint}
		})
		windowTestMust(cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) { window.Draw(cx).Clear(cx) }))
		if len(results) != len(cases) {
			t.Fatalf("results = %v", results)
		}
		for i, name := range []string{"opaque", "translucent", "faded"} {
			if r := results[i]; r.composited == 0 || r.borderQuads != r.composited {
				t.Errorf("%s border without content reaching it: %+v", name, r)
			}
		}
		if r := results[3]; r.borderQuads != 0 || r.beforeContent != 5 {
			t.Errorf("square opaque border: %+v", r)
		}
		if r := results[4]; r.composited == 0 || r.borderQuads <= r.composited {
			t.Errorf("opaque border under content: %+v", r)
		}
		if r := results[5]; r.composited != 0 || r.clearedBorder == 0 || r.borderQuads <= r.clearedBorder {
			t.Errorf("translucent border under content: %+v", r)
		}
	})
}

func TestStyle_NestedPaddedBorderedContainersSkipPrimitiveScans(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		style := DefaultStyle()
		styled := newTestStyled()
		styled.Bg(White())
		styled.Border(Px(2.))
		styled.BorderColor(Black())
		style.Refine(styled.Rounded(Px(4.)))

		const depth = 8
		const leaves = 64
		levelBounds := make([]Bounds[Pixels], depth)
		for d := range depth {
			inset := Px(float32(d) * 8)
			side := Px(400) - inset*2
			levelBounds[d] = NewBounds(NewPoint(inset, inset), NewSize(side, side))
		}
		inner := levelBounds[depth-1].Inset(Px(16))
		leafBounds := make([]Bounds[Pixels], leaves)
		for i := range leaves {
			x := inner.Origin.X + Px(float32(i%8)*12)
			y := inner.Origin.Y + Px(float32(i/8)*12)
			leafBounds[i] = NewBounds(NewPoint(x, y), NewSize(Px(4), Px(4)))
		}

		var paddedScans, reachingScans, stackLen int
		var paddedPostBorderQuads, reachingPostBorderQuads int
		paint := func(_ Bounds[Pixels], window *Window, cx *App) {
			window.nextFrame.scene.Clear()
			var paintLevel func(d int, w *Window, cx *App)
			paintLevel = func(d int, w *Window, cx *App) {
				if d == depth {
					for i := range leafBounds {
						w.PaintQuad(NewFill(leafBounds[i], Blue().ToBackground()))
					}
					return
				}
				var afterContent int
				style.Paint(levelBounds[d], w, cx, func(w *Window, cx *App) {
					paintLevel(d+1, w, cx)
					afterContent = len(w.nextFrame.scene.Quads)
				})
				for _, quad := range w.nextFrame.scene.Quads[afterContent:] {
					if quad.BorderWidths != (Edges[ScaledPixels]{}) {
						paddedPostBorderQuads++
					}
				}
			}
			paintLevel(0, window, cx)
			paddedScans = window.nextFrame.scene.anyPrimitiveSinceScans
			stackLen = len(window.nextFrame.scene.subtreeBoundsStack)

			window.nextFrame.scene.Clear()
			var afterReaching int
			style.Paint(levelBounds[0], window, cx, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(levelBounds[0], Red().ToBackground()))
				afterReaching = len(w.nextFrame.scene.Quads)
			})
			for _, quad := range window.nextFrame.scene.Quads[afterReaching:] {
				if quad.BorderWidths != (Edges[ScaledPixels]{}) {
					reachingPostBorderQuads++
				}
			}
			reachingScans = window.nextFrame.scene.anyPrimitiveSinceScans
		}

		window := cx.AddWindow(func(*Window, *Context[styleTestPaintView]) *styleTestPaintView {
			return &styleTestPaintView{paint: paint}
		})
		windowTestMust(cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) {
			window.Draw(cx).Clear(cx)
		}))

		if paddedScans != 0 {
			t.Fatalf("nested padded bordered containers scanned %d primitives, want 0", paddedScans)
		}
		if stackLen != 0 {
			t.Fatalf("subtreeBoundsStack len = %d, want 0", stackLen)
		}
		if paddedPostBorderQuads != 0 {
			t.Fatalf("padded nested containers emitted %d post-content border quads, want 0", paddedPostBorderQuads)
		}
		if reachingScans == 0 {
			t.Fatalf("border-reaching child scanned 0 primitives, expected fallback scan")
		}
		if reachingPostBorderQuads == 0 {
			t.Fatalf("border-reaching child emitted 0 post-content border quads")
		}
	})
}

func TestStyle_ReachesBorderSubtreeBoundsParity(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		type caseResult struct {
			name            string
			gotReaches      bool
			refReaches      bool
			postBorderQuads int
			scans           int
			wantReaches     bool
			wantScansZero   bool
		}
		var results []caseResult

		makeStyle := func(borderWidth, radius Pixels, shadows ...BoxShadow) Style {
			style := DefaultStyle()
			styled := newTestStyled()
			styled.Bg(White())
			styled.Border(borderWidth)
			styled.BorderColor(Black())
			refinement := styled.Rounded(radius)
			if len(shadows) > 0 {
				refinement = styled.Shadow(shadows)
			}
			style.Refine(refinement)
			return style
		}

		refReachesBorder := func(w *Window, from sceneMark, bounds Bounds[Pixels], cornerRadii Corners[Pixels], borderWidths Edges[Pixels]) bool {
			probe := Quad{
				Bounds:       w.snapBounds(bounds),
				CornerRadii:  cornerRadii.Scale(w.ScaleFactor()),
				BorderWidths: w.snapBorderWidths(borderWidths),
			}
			probe.ContentMask = ContentMask[ScaledPixels]{Bounds: probe.Bounds}
			if tr, ok := w.nextFrame.scene.transform.Get(); ok {
				if transformed, ok := tr.apply(PrimitiveQuad{probe}).(PrimitiveQuad); ok {
					probe = transformed.Quad
				}
			}
			const aaBand = ScaledPixels(0.5)
			widths := probe.BorderWidths
			inner := probe.Bounds.Extend(widths.Map(func(width ScaledPixels) ScaledPixels { return -width - aaBand }))
			radius := func(radius, a, b ScaledPixels) ScaledPixels { return max(radius-min(a, b)-aaBand, 0) }
			innerRadii := Corners[ScaledPixels]{
				TopLeft:     radius(probe.CornerRadii.TopLeft, widths.Top, widths.Left),
				TopRight:    radius(probe.CornerRadii.TopRight, widths.Top, widths.Right),
				BottomRight: radius(probe.CornerRadii.BottomRight, widths.Bottom, widths.Right),
				BottomLeft:  radius(probe.CornerRadii.BottomLeft, widths.Bottom, widths.Left),
			}
			for _, op := range w.nextFrame.scene.paintOperations[from.operations:] {
				if op.kind == paintOperationPrimitive && boundsReachesBorder(w.nextFrame.scene.opClippedBounds(op), probe.Bounds, inner, innerRadii) {
					return true
				}
			}
			return false
		}

		paint := func(_ Bounds[Pixels], window *Window, cx *App) {
			results = results[:0]

			runCase := func(name string, style Style, bounds Bounds[Pixels], transform Option[sceneTransform], wantReaches, wantScansZero bool, content func(w *Window, cx *App)) {
				window.nextFrame.scene.Clear()
				window.nextFrame.scene.transform = transform

				remSize := window.RemSize()
				cornerRadii := CornersAbsoluteLengthToPixels(style.CornerRadii, remSize).ClampRadiiForQuadSize(bounds.Size)
				borderWidths := EdgesAbsoluteLengthToPixels(style.BorderWidths, remSize)

				var afterContent int
				var contentStart sceneMark
				style.Paint(bounds, window, cx, func(w *Window, cx *App) {
					content(w, cx)
					afterContent = len(w.nextFrame.scene.Quads)
				})
				postBorderQuads := 0
				for _, quad := range window.nextFrame.scene.Quads[afterContent:] {
					if quad.BorderWidths != (Edges[ScaledPixels]{}) {
						postBorderQuads++
					}
				}
				scans := window.nextFrame.scene.anyPrimitiveSinceScans

				window.nextFrame.scene.Clear()
				window.nextFrame.scene.transform = transform
				contentStart = window.nextFrame.scene.mark()
				window.nextFrame.scene.pushSubtreeBounds()
				window.PaintInsetShadows(bounds, cornerRadii, style.BoxShadow)
				content(window, cx)
				subtreeBounds := window.nextFrame.scene.popSubtreeBounds()
				gotReaches := window.reachesBorder(contentStart, subtreeBounds, bounds, cornerRadii, borderWidths)
				refReaches := refReachesBorder(window, contentStart, bounds, cornerRadii, borderWidths)

				window.nextFrame.scene.transform = None[sceneTransform]()
				results = append(results, caseResult{
					name:            name,
					gotReaches:      gotReaches,
					refReaches:      refReaches,
					postBorderQuads: postBorderQuads,
					scans:           scans,
					wantReaches:     wantReaches,
					wantScansZero:   wantScansZero,
				})
			}

			outerBounds := NewBounds(NewPoint(Px(20), Px(20)), NewSize(Px(100), Px(100)))
			roundedStyle := makeStyle(Px(2), Px(30))
			standardStyle := makeStyle(Px(2), Px(4))

			runCase("nested padded containers", standardStyle, outerBounds, None[sceneTransform](), false, true, func(w *Window, cx *App) {
				inner1 := outerBounds.Inset(Px(10))
				inner2 := inner1.Inset(Px(10))
				standardStyle.Paint(inner1, w, cx, func(w *Window, cx *App) {
					standardStyle.Paint(inner2, w, cx, func(w *Window, _ *App) {
						w.PaintQuad(NewFill(inner2.Inset(Px(10)), Blue().ToBackground()))
					})
				})
			})

			runCase("rounded corner union false positive", roundedStyle, NewBounds(NewPoint(Px(0), Px(0)), NewSize(Px(100), Px(100))), None[sceneTransform](), false, false, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(NewBounds(NewPoint(Px(45), Px(5)), NewSize(Px(10), Px(10))), Blue().ToBackground()))
				w.PaintQuad(NewFill(NewBounds(NewPoint(Px(5), Px(45)), NewSize(Px(10), Px(10))), Green().ToBackground()))
			})

			runCase("overflow visible outside with interior child", standardStyle, outerBounds, None[sceneTransform](), false, false, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(NewBounds(NewPoint(Px(0), Px(0)), NewSize(Px(10), Px(10))), Blue().ToBackground()))
				w.PaintQuad(NewFill(NewBounds(NewPoint(Px(50), Px(50)), NewSize(Px(10), Px(10))), Green().ToBackground()))
			})

			runCase("overflow visible outside only", standardStyle, outerBounds, None[sceneTransform](), false, true, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(NewBounds(NewPoint(Px(0), Px(0)), NewSize(Px(10), Px(10))), Blue().ToBackground()))
			})

			runCase("overflow visible crossing border", standardStyle, outerBounds, None[sceneTransform](), true, false, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(NewBounds(NewPoint(Px(15), Px(50)), NewSize(Px(10), Px(10))), Red().ToBackground()))
			})

			insetShadow := NewBoxShadow(Px(0), Px(0), Black().Opacity(0.5)).BlurRadius(Px(6)).Inset()
			insetStyle := makeStyle(Px(2), Px(8), insetShadow)
			runCase("inset shadow", insetStyle, outerBounds, None[sceneTransform](), true, false, func(*Window, *App) {})

			activeTransform := Some(sceneTransform{
				affine: affine2{
					scale:  NewPoint[float32](0.93, 0.93),
					offset: NewPoint[float32](12, 8),
				},
				clip: NewBounds(NewPoint(ScaledPixels(0), ScaledPixels(0)), NewSize(ScaledPixels(1000), ScaledPixels(1000))),
			})
			runCase("active sceneTransform padded", standardStyle, outerBounds, activeTransform, false, true, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(outerBounds.Inset(Px(12)), Blue().ToBackground()))
			})
			runCase("active sceneTransform reaching border", standardStyle, outerBounds, activeTransform, true, false, func(w *Window, _ *App) {
				w.PaintQuad(NewFill(outerBounds, Red().ToBackground()))
			})

			var paddedCachedScene Scene
			paddedQuad := Quad{
				Bounds:      window.snapBounds(outerBounds.Inset(Px(12))),
				ContentMask: window.snappedContentMask(),
				Background:  Blue().ToBackground(),
			}
			paddedCachedScene.InsertPrimitive(PrimitiveQuad{paddedQuad})
			paddedRange := Range{Start: 0, End: len(paddedCachedScene.paintOperations)}
			runCase("Scene.Replay padded cached view", standardStyle, outerBounds, None[sceneTransform](), false, true, func(w *Window, _ *App) {
				w.nextFrame.scene.Replay(paddedRange, &paddedCachedScene)
			})

			var reachingCachedScene Scene
			reachingQuad := Quad{
				Bounds:      window.snapBounds(outerBounds),
				ContentMask: window.snappedContentMask(),
				Background:  Red().ToBackground(),
			}
			reachingCachedScene.InsertPrimitive(PrimitiveQuad{reachingQuad})
			reachingRange := Range{Start: 0, End: len(reachingCachedScene.paintOperations)}
			runCase("Scene.Replay border-reaching cached view", standardStyle, outerBounds, None[sceneTransform](), true, false, func(w *Window, _ *App) {
				w.nextFrame.scene.Replay(reachingRange, &reachingCachedScene)
			})
		}

		window := cx.AddWindow(func(*Window, *Context[styleTestPaintView]) *styleTestPaintView {
			return &styleTestPaintView{paint: paint}
		})
		windowTestMust(cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) {
			window.Draw(cx).Clear(cx)
		}))

		if len(results) == 0 {
			t.Fatalf("no parity cases ran")
		}
		for _, r := range results {
			if r.gotReaches != r.refReaches {
				t.Errorf("%s: reachesBorder=%v, reference=%v", r.name, r.gotReaches, r.refReaches)
			}
			if r.gotReaches != r.wantReaches {
				t.Errorf("%s: reachesBorder=%v, want %v", r.name, r.gotReaches, r.wantReaches)
			}
			if r.wantReaches && r.postBorderQuads == 0 {
				t.Errorf("%s: expected post-content border quad, got 0", r.name)
			}
			if !r.wantReaches && r.postBorderQuads != 0 {
				t.Errorf("%s: expected 0 post-content border quads, got %d", r.name, r.postBorderQuads)
			}
			if r.wantScansZero && r.scans != 0 {
				t.Errorf("%s: scans=%d, want 0", r.name, r.scans)
			}
			if !r.wantScansZero && r.scans == 0 {
				t.Errorf("%s: scans=0, expected fallback scan", r.name)
			}
		}
	})
}

func TestScene_FinishPanicsOnUnbalancedSubtreeBounds(t *testing.T) {
	var scene Scene
	scene.pushSubtreeBounds()
	var panicked any
	func() {
		defer func() {
			panicked = recover()
		}()
		scene.Finish()
	}()
	if gpuiutil.DebugAssertions {
		if panicked != "unbalanced scene subtree bounds" {
			t.Fatalf("Finish panic = %v, want %q", panicked, "unbalanced scene subtree bounds")
		}
	} else if panicked != nil {
		t.Fatalf("Finish panicked without DebugAssertions: %v", panicked)
	}
}

func BenchmarkStyle_PaintNestedBorderedContainers(b *testing.B) {
	style := DefaultStyle()
	styled := newTestStyled()
	styled.Bg(White())
	styled.Border(Px(2.))
	styled.BorderColor(Black())
	style.Refine(styled.Rounded(Px(4.)))

	depths := []int{4, 8, 16}
	leafCounts := []int{64, 256, 1024}

	for _, depth := range depths {
		for _, leaves := range leafCounts {
			name := fmt.Sprintf("D=%d/N=%d", depth, leaves)
			b.Run(name, func(b *testing.B) {
				dispatcher := NewTestDispatcher(0)
				tc := newTestRun(nil, dispatcher, 0)
				defer func() {
					tc.teardown(!b.Failed())
					dispatcher.Scheduler().EndTest()
				}()
				cx := tc.Cx()

				levelBounds := make([]Bounds[Pixels], depth)
				for d := range depth {
					inset := Px(float32(d) * 8)
					side := Px(1000) - inset*2
					levelBounds[d] = NewBounds(NewPoint(inset, inset), NewSize(side, side))
				}
				inner := levelBounds[depth-1].Inset(Px(16))
				leafBounds := make([]Bounds[Pixels], leaves)
				cols := 32
				for i := range leaves {
					x := inner.Origin.X + Px(float32(i%cols)*8)
					y := inner.Origin.Y + Px(float32(i/cols)*8)
					leafBounds[i] = NewBounds(NewPoint(x, y), NewSize(Px(4), Px(4)))
				}

				levels := make([]func(*Window, *App), depth+1)
				levels[depth] = func(window *Window, _ *App) {
					for i := range leafBounds {
						window.PaintQuad(NewFill(leafBounds[i], Blue().ToBackground()))
					}
				}
				for d := depth - 1; d >= 0; d-- {
					next := levels[d+1]
					containerBounds := levelBounds[d]
					levels[d] = func(window *Window, cx *App) {
						style.Paint(containerBounds, window, cx, next)
					}
				}

				ran := false
				paint := func(_ Bounds[Pixels], window *Window, cx *App) {
					if ran {
						return
					}
					ran = true
					window.nextFrame.scene.Clear()
					levels[0](window, cx)
					b.ReportAllocs()
					b.ResetTimer()
					for range b.N {
						window.nextFrame.scene.Clear()
						levels[0](window, cx)
					}
					b.StopTimer()
				}
				window := cx.AddWindow(func(*Window, *Context[styleTestPaintView]) *styleTestPaintView {
					return &styleTestPaintView{paint: paint}
				})
				if err := cx.updateWindow(window.AnyWindowHandle, func(_ AnyView, window *Window, cx *App) {
					window.Draw(cx).Clear(cx)
				}); err != nil {
					b.Fatal(err)
				}
			})
		}
	}
}
