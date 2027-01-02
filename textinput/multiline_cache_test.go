package textinput

import (
	"strings"
	"testing"

	"github.com/megascan/gpui-go"
)

type styledMultilineHost struct {
	input       gpui.Entity[TextInput]
	width       gpui.Pixels
	fixedHeight gpui.Option[gpui.Pixels]
	fontSize    gpui.Pixels
	lineHeight  gpui.Pixels
	fontFamily  string
}

func (h *styledMultilineHost) Drop(_ *gpui.App) {
	h.input.Release()
}

func (h *styledMultilineHost) Render(_ *gpui.Window, _ *gpui.Context[styledMultilineHost]) gpui.IntoElement {
	container := gpui.NewDiv().
		Flex().
		FlexCol().
		ItemsStart().
		SizeFull().
		P(gpui.Px(10))
	if h.fontSize > 0 {
		container = container.TextSize(h.fontSize.ToAbsoluteLength())
	}
	if h.lineHeight > 0 {
		container = container.LineHeight(h.lineHeight.ToDefiniteLength())
	}
	if h.fontFamily != "" {
		container = container.FontFamily(h.fontFamily)
	}
	wrapper := gpui.NewDiv().W(h.width)
	if fh, ok := h.fixedHeight.Get(); ok {
		wrapper = wrapper.H(fh)
	}
	return container.Child(wrapper.Child(h.input.Clone()))
}

func assertPaintedRangeMatchesViewport(t *testing.T, in *TextInput, clipBounds gpui.Bounds[gpui.Pixels]) {
	t.Helper()
	cache := in.multilineCache
	if cache == nil {
		t.Fatalf("multilineCache is nil")
	}
	if cache.lastPaintedEnd <= cache.lastPaintedFirst {
		t.Fatalf("expected at least one painted paragraph, got [%d, %d)", cache.lastPaintedFirst, cache.lastPaintedEnd)
	}
	originY := in.textBounds.Top() - in.scrollY
	for p := range len(in.wrappedLines) {
		pTop := originY + cache.paraY[p]
		pBottom := originY + cache.paraY[p+1]
		overlaps := pBottom > clipBounds.Top() && pTop < clipBounds.Bottom()
		painted := p >= cache.lastPaintedFirst && p < cache.lastPaintedEnd
		if overlaps != painted {
			t.Fatalf("paragraph %d span [%.1f, %.1f) vs clip [%.1f, %.1f): overlaps=%v painted=%v (painted range [%d, %d))",
				p, float32(pTop), float32(pBottom), float32(clipBounds.Top()), float32(clipBounds.Bottom()),
				overlaps, painted, cache.lastPaintedFirst, cache.lastPaintedEnd)
		}
	}
}

func TestMultiline_SteadyStateBlinkDoesNotReshapeOrRebuild(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		doc := makeMultilineBenchDoc(1000)
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[styledMultilineHost]) *styledMultilineHost {
			input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput {
				return New(cx, Options{
					Text:      doc,
					Multiline: true,
					Style: Style{
						Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
							return el.W(gpui.Px(360)).H(gpui.Px(200))
						},
					},
				})
			})
			return &styledMultilineHost{
				input:       input,
				width:       gpui.Px(360),
				fixedHeight: gpui.Some(gpui.Px(200)),
			}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			view.Read(cx).input.Read(cx).Focus(window, cx)
		})
		cx.RunUntilParked()

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			in := view.Read(cx).input.Read(cx)
			check(t, "initial shapeCount", in.multilineCache.shapeCount, 1)
			check(t, "initial buildVisCount", in.multilineCache.buildVisCount, 1)
			painted := in.multilineCache.lastPaintedEnd - in.multilineCache.lastPaintedFirst
			if painted <= 0 || painted >= 50 {
				t.Fatalf("expected culled painted paragraph count in (0, 50), got %d", painted)
			}
			assertPaintedRangeMatchesViewport(t, in, in.textBounds)
		})

		for range 4 {
			cx.Executor().AdvanceClock(BlinkInterval)
			cx.RunUntilParked()
		}

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			in := view.Read(cx).input.Read(cx)
			check(t, "blink shapeCount", in.multilineCache.shapeCount, 1)
			check(t, "blink buildVisCount", in.multilineCache.buildVisCount, 1)
			assertPaintedRangeMatchesViewport(t, in, in.textBounds)
		})
	})
}

func TestMultiline_AutoHeightSharesLayoutCache(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		doc := makeMultilineBenchDoc(1000)
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[styledMultilineHost]) *styledMultilineHost {
			input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput {
				return New(cx, Options{
					Text:      doc,
					Multiline: true,
				})
			})
			return &styledMultilineHost{
				input: input,
				width: gpui.Px(360),
			}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			view.Read(cx).input.Read(cx).Focus(window, cx)
		})
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			in := view.Read(cx).input.Read(cx)
			if in.textBounds.Size.Height < gpui.Px(1000) {
				t.Fatalf("expected auto-height bounds >= 1000px, got %v", in.textBounds.Size.Height)
			}
			check(t, "auto-height initial shapeCount", in.multilineCache.shapeCount, 1)
			check(t, "auto-height initial buildVisCount", in.multilineCache.buildVisCount, 1)
			painted := in.multilineCache.lastPaintedEnd - in.multilineCache.lastPaintedFirst
			if painted <= 0 || painted >= 150 {
				t.Fatalf("expected culled auto-height painted paragraph count in (0, 150), got %d", painted)
			}
			viewportBounds := gpui.NewBounds(gpui.Point[gpui.Pixels]{}, window.ViewportSize())
			assertPaintedRangeMatchesViewport(t, in, in.textBounds.Intersect(viewportBounds))
		})

		for range 3 {
			cx.Executor().AdvanceClock(BlinkInterval)
			cx.RunUntilParked()
		}

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			in := view.Read(cx).input.Read(cx)
			check(t, "auto-height blink shapeCount", in.multilineCache.shapeCount, 1)
			check(t, "auto-height blink buildVisCount", in.multilineCache.buildVisCount, 1)
		})
	})
}

func TestMultiline_SteadyStateScrollDoesNotReshapeAndCullsPaint(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		doc := makeMultilineBenchDoc(1000)
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[styledMultilineHost]) *styledMultilineHost {
			input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput {
				return New(cx, Options{
					Text:      doc,
					Multiline: true,
					Style: Style{
						Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
							return el.W(gpui.Px(360)).H(gpui.Px(200))
						},
					},
				})
			})
			return &styledMultilineHost{
				input:       input,
				width:       gpui.Px(360),
				fixedHeight: gpui.Some(gpui.Px(200)),
			}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			view.Read(cx).input.Read(cx).Focus(window, cx)
		})
		cx.RunUntilParked()

		var scrollFractions = []float32{0.0, 0.25, 0.5, 0.75, 1.0}
		for _, frac := range scrollFractions {
			cx.Update(func(_ *gpui.Window, cx *gpui.App) {
				view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
					maxY := max(gpui.PixelsZero, in.contentH-in.textBounds.Size.Height)
					in.scrollY = gpui.Pixels(float32(maxY) * frac)
					in.scrollToCaret = false
					cx.Notify()
				})
			})
			cx.RunUntilParked()

			cx.Update(func(_ *gpui.Window, cx *gpui.App) {
				in := view.Read(cx).input.Read(cx)
				check(t, "scroll shapeCount", in.multilineCache.shapeCount, 1)
				check(t, "scroll buildVisCount", in.multilineCache.buildVisCount, 1)
				painted := in.multilineCache.lastPaintedEnd - in.multilineCache.lastPaintedFirst
				if painted <= 0 || painted >= 50 {
					t.Fatalf("frac=%.2f: expected culled painted count in (0, 50), got %d", frac, painted)
				}
				assertPaintedRangeMatchesViewport(t, in, in.textBounds)
				if frac >= 0.5 && in.multilineCache.lastPaintedFirst < 400 {
					t.Fatalf("frac=%.2f: expected lastPaintedFirst >= 400, got %d", frac, in.multilineCache.lastPaintedFirst)
				}
			})
		}
	})
}

func TestMultiline_CacheInvalidation(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[styledMultilineHost]) *styledMultilineHost {
			input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput {
				return New(cx, Options{
					Text:        "first line\nsecond line",
					Placeholder: "placeholder one",
					Multiline:   true,
				})
			})
			return &styledMultilineHost{
				input:       input,
				width:       gpui.Px(300),
				fixedHeight: gpui.Some(gpui.Px(120)),
				fontSize:    gpui.Px(14),
				lineHeight:  gpui.Px(20),
			}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			view.Read(cx).input.Read(cx).Focus(window, cx)
		})
		cx.RunUntilParked()

		shapeCount := func() int {
			var n int
			cx.Update(func(_ *gpui.Window, cx *gpui.App) {
				n = view.Read(cx).input.Read(cx).multilineCache.shapeCount
			})
			return n
		}
		expectRebuild := func(label string, prev int) int {
			t.Helper()
			cx.RunUntilParked()
			cur := shapeCount()
			if cur != prev+1 {
				t.Fatalf("%s: shapeCount = %d, want %d", label, cur, prev+1)
			}
			return cur
		}

		n := shapeCount()
		check(t, "initial", n, 1)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetText("updated text\nwith two lines", cx)
			})
		})
		n = expectRebuild("SetText", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetMask('*', cx)
			})
		})
		n = expectRebuild("SetMask", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetMask(0, cx)
			})
		})
		n = expectRebuild("ClearMask", n)

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.ReplaceAndMarkTextInRange(gpui.None[gpui.Range](), "ime", gpui.None[gpui.Range](), window, cx)
			})
		})
		n = expectRebuild("IME mark", n)

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.UnmarkText(window, cx)
			})
		})
		n = expectRebuild("IME unmark", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				st := in.style
				st.TextColor = gpui.Some(gpui.Red())
				in.SetStyle(st, cx)
			})
		})
		n = expectRebuild("TextColor", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Update(cx, func(h *styledMultilineHost, cx *gpui.Context[styledMultilineHost]) {
				h.width = gpui.Px(180)
				cx.Notify()
			})
		})
		n = expectRebuild("wrapWidth", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Update(cx, func(h *styledMultilineHost, cx *gpui.Context[styledMultilineHost]) {
				h.fontSize = gpui.Px(18)
				cx.Notify()
			})
		})
		n = expectRebuild("fontSize", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Update(cx, func(h *styledMultilineHost, cx *gpui.Context[styledMultilineHost]) {
				h.lineHeight = gpui.Px(28)
				cx.Notify()
			})
		})
		n = expectRebuild("lineHeight", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetText("", cx)
			})
		})
		n = expectRebuild("empty text shows placeholder", n)

		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetPlaceholder("placeholder two", cx)
			})
		})
		n = expectRebuild("SetPlaceholder", n)

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			in := view.Read(cx).input.Read(cx)
			key := in.multilineCache.key
			key.scaleFactor += 1.0
			in.multilineCache.getOrBuild(key, window.TextStyle().Font(), window)
		})
		check(t, "scaleFactor rebuild", shapeCount(), n+1)
	})
}

func TestMultiline_PosForDispIndexBinarySearchMatchesLinear(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		doc := "\n\nshort\n" + strings.Repeat("wrapping words here ", 8) + "\ncafé naïve\n"
		f := newFixture(tc, Options{
			Text:      doc,
			Multiline: true,
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(160)).H(gpui.Px(200))
				},
			},
		})
		defer f.release()

		linearPos := func(visLines []visualLine, wrapped []gpui.WrappedLine, dispIdx int) (int, gpui.Pixels) {
			if len(visLines) == 0 {
				return 0, 0
			}
			for i, vl := range visLines {
				isParaEnd := vl.hasNewline || i == len(visLines)-1 || visLines[i+1].paraIdx != vl.paraIdx
				if dispIdx < vl.dispEnd || (dispIdx == vl.dispEnd && isParaEnd) {
					return i, xInVisualLine(vl, wrapped, dispIdx)
				}
			}
			last := len(visLines) - 1
			return last, visLines[last].width
		}

		f.read(func(in *TextInput, _ *host) {
			if len(in.visLines) < 6 {
				t.Fatalf("expected >= 6 visual lines with soft wrap, got %d", len(in.visLines))
			}
			for idx := 0; idx <= len(in.displayText)+2; idx++ {
				gotV, gotX := posForDispIndex(in.visLines, in.wrappedLines, idx)
				wantV, wantX := linearPos(in.visLines, in.wrappedLines, idx)
				if gotV != wantV || gotX != wantX {
					t.Fatalf("dispIdx=%d: got (%d, %v), want (%d, %v)", idx, gotV, gotX, wantV, wantX)
				}
			}
		})
	})
}

func TestMultiline_SelectionQuadCulling(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		doc := makeMultilineBenchDoc(1000)
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[styledMultilineHost]) *styledMultilineHost {
			input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput {
				return New(cx, Options{
					Text:      doc,
					Multiline: true,
					Style: Style{
						Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
							return el.W(gpui.Px(360)).H(gpui.Px(200))
						},
					},
				})
			})
			return &styledMultilineHost{
				input:       input,
				width:       gpui.Px(360),
				fixedHeight: gpui.Some(gpui.Px(200)),
			}
		})
		defer view.Release()

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.ActivateWindow()
			in := view.Read(cx).input
			in.Read(cx).Focus(window, cx)
			in.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
				t.SelectAll(window, cx)
			})
		})
		cx.RunUntilParked()

		for _, frac := range []float32{0.0, 0.5, 1.0} {
			cx.Update(func(_ *gpui.Window, cx *gpui.App) {
				view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
					maxY := max(gpui.PixelsZero, in.contentH-in.textBounds.Size.Height)
					in.scrollY = gpui.Pixels(float32(maxY) * frac)
					in.scrollToCaret = false
					cx.Notify()
				})
			})
			cx.RunUntilParked()

			cx.Update(func(_ *gpui.Window, cx *gpui.App) {
				in := view.Read(cx).input.Read(cx)
				selCount := in.multilineCache.lastSelectionCount
				if selCount == 0 || selCount >= 50 {
					t.Fatalf("frac=%.2f: expected culled selection quad count in (0, 50), got %d", frac, selCount)
				}
			})
		}
	})
}

func TestMultiline_A11yCacheHitAndIMEBoundsPreserved(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		doc := makeMultilineBenchDoc(50)
		f := newFixture(tc, Options{
			Text:      doc,
			Multiline: true,
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(360)).H(gpui.Px(200))
				},
			},
		})
		defer f.release()

		f.cx.Update(func(window *gpui.Window, _ *gpui.App) { window.ActivateWindow() })
		f.cx.RunUntilParked()
		f.cx.ActivateA11y()

		var firstPtr *gpui.WrappedLineLayout
		f.read(func(in *TextInput, _ *host) {
			if len(in.wrappedLines) == 0 {
				t.Fatalf("expected wrappedLines")
			}
			firstPtr = in.wrappedLines[0].WrappedLineLayout
			check(t, "a11y cache valid", in.a11yCache.valid, true)
		})

		f.cx.Executor().AdvanceClock(BlinkInterval)
		f.cx.RunUntilParked()

		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			in := f.input(cx)
			if in.wrappedLines[0].WrappedLineLayout != firstPtr {
				t.Fatalf("expected cached WrappedLineLayout pointer to be reused across blink")
			}
			check(t, "a11y cache still valid after blink", in.a11yCache.valid, true)
			check(t, "shapeCount after blink", in.multilineCache.shapeCount, 1)
			var imeBounds gpui.Bounds[gpui.Pixels]
			var ok bool
			f.host(cx).input.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
				imeBounds, ok = t.BoundsForRange(gpui.Range{Start: 0, End: 5}, t.textBounds, window, cx)
			})
			check(t, "BoundsForRange ok", ok, true)
			if imeBounds.Size.Width <= 0 || imeBounds.Size.Height <= 0 {
				t.Fatalf("expected positive IME bounds, got %v", imeBounds)
			}
		})
	})
}
