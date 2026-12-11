package gpui

import (
	"reflect"
	"slices"
	"testing"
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
