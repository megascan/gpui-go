package gpui

import (
	"slices"
	"strings"
	"testing"

	"github.com/megascan/gpui-go/internal/taffy"
)

func TestTaffy_BorderWidthsToTaffyUseStrokeSnapping(t *testing.T) {
	borderWidths := EdgesOf[AbsoluteLength]{
		Top:    Px(0.0).ToAbsoluteLength(),
		Right:  Px(0.4).ToAbsoluteLength(),
		Bottom: Px(0.5).ToAbsoluteLength(),
		Left:   Px(1.6).ToAbsoluteLength(),
	}
	taffyBorder := borderWidthsToTaffy(&borderWidths, Px(16.0), 1.0)

	if taffyBorder.Top != taffy.LengthPercentageLength(0.0) {
		t.Errorf("top = %v", taffyBorder.Top)
	}
	if taffyBorder.Right != taffy.LengthPercentageLength(1.0) {
		t.Errorf("right = %v", taffyBorder.Right)
	}
	if taffyBorder.Bottom != taffy.LengthPercentageLength(1.0) {
		t.Errorf("bottom = %v", taffyBorder.Bottom)
	}
	if taffyBorder.Left != taffy.LengthPercentageLength(2.0) {
		t.Errorf("left = %v", taffyBorder.Left)
	}
}

type taffyTestFrame func(window *Window) AnyElement

type taffyTestFrameView struct {
	frame  *int
	frames []taffyTestFrame
}

func (v *taffyTestFrameView) Render(window *Window, _ *Context[taffyTestFrameView]) IntoElement {
	return v.frames[*v.frame](window)
}

type taffyTestBounds struct {
	selector string
	bounds   Bounds[Pixels]
}

func assertFramesMatchUncached(t *testing.T, cx *TestAppContext, frames []taffyTestFrame) {
	t.Helper()
	assertFramesMatchUncachedWith(t, cx, frames, func(*Window) {}, func(*Window) int { return 0 })
}

func assertFramesMatchUncachedWith(t *testing.T, cx *TestAppContext, frames []taffyTestFrame, beforeCached func(*Window), afterCached func(*Window) int) []int {
	t.Helper()
	frame := 0
	var windows [2]AnyWindowHandle
	for i := range windows {
		windows[i] = cx.OpenWindow(Size[Pixels]{Width: Px(800.), Height: Px(600.)}, func(_ *Window, _ *Context[taffyTestFrameView]) *taffyTestFrameView {
			return &taffyTestFrameView{frame: &frame, frames: frames}
		}).AnyWindowHandle
	}
	var observations []int
	for index := range frames {
		frame = index
		var drawn [2][]taffyTestBounds
		for i, window := range windows {
			rebuild := i == 1
			divTestUpdateWindow(cx, window, func(window *Window, cx *App) {
				if rebuild {
					window.clearLayoutCache()
				} else {
					beforeCached(window)
				}
				window.Refresh()
				window.Draw(cx).Clear(cx)
				if !rebuild {
					observations = append(observations, afterCached(window))
				}
				var bounds []taffyTestBounds
				for selector, b := range window.renderedFrame.debugBounds {
					bounds = append(bounds, taffyTestBounds{selector: selector, bounds: b})
				}
				slices.SortFunc(bounds, func(a, b taffyTestBounds) int { return strings.Compare(a.selector, b.selector) })
				drawn[i] = bounds
			})
		}
		if len(drawn[1]) == 0 {
			t.Fatalf("frame %d has no debug selectors", index)
		}
		if !slices.Equal(drawn[0], drawn[1]) {
			t.Fatalf("frame %d: cached %v, uncached %v", index, drawn[0], drawn[1])
		}
	}
	return observations
}

func taffyTestSelector(name string) func() string {
	return func() string { return name }
}

type taffyTestMeasuredLeaf struct {
	size         Size[Pixels]
	measurements *int
}

func (l *taffyTestMeasuredLeaf) ElementID() (ElementID, bool) { return ElementID{}, false }

func (l *taffyTestMeasuredLeaf) SourceLocation() *SourceLocation { return nil }

func (l *taffyTestMeasuredLeaf) RequestLayout(_ *GlobalElementID, _ *InspectorElementID, window *Window, _ *App) (LayoutID, struct{}) {
	measured := l.size
	measurements := l.measurements
	layoutID := window.RequestKeyedMeasuredLayout(DefaultStyle(), measured, func(SizeOf[Option[Pixels]], SizeOf[AvailableSpace], *Window, *App) Size[Pixels] {
		if measurements != nil {
			*measurements++
		}
		return measured
	})
	return layoutID, struct{}{}
}

func (l *taffyTestMeasuredLeaf) Prepaint(*GlobalElementID, *InspectorElementID, Bounds[Pixels], *struct{}, *Window, *App) struct{} {
	return struct{}{}
}

func (l *taffyTestMeasuredLeaf) Paint(*GlobalElementID, *InspectorElementID, Bounds[Pixels], *struct{}, *struct{}, *Window, *App) {
}

func (l *taffyTestMeasuredLeaf) IntoAnyElement() AnyElement {
	return NewAnyElement[struct{}, struct{}](l)
}

func TestTaffy_StretchedRootStyleIsRestoredWhenItsNodeIsReused(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		assertFramesMatchUncached(t, tc.Cx(), []taffyTestFrame{
			func(*Window) AnyElement { return NewDiv().DebugSelector(taffyTestSelector("root")).IntoAnyElement() },
			func(*Window) AnyElement {
				return NewDiv().Size(Px(100.)).Child(NewDiv().DebugSelector(taffyTestSelector("child"))).IntoAnyElement()
			},
		})
	})
}

func TestTaffy_RootIsDetachedFromAParentNoLongerRequested(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		assertFramesMatchUncached(t, tc.Cx(), []taffyTestFrame{
			func(*Window) AnyElement {
				return NewDiv().P(Px(10.)).Child(
					NewDiv().P(Px(7.)).Child(NewDiv().Size(Px(5.)).DebugSelector(taffyTestSelector("leaf"))),
				).IntoAnyElement()
			},
			func(*Window) AnyElement {
				return NewDiv().Size(Px(50.)).DebugSelector(taffyTestSelector("root")).IntoAnyElement()
			},
		})
	})
}

func TestTaffy_HiddenElementIsLaidOutAgainWhenShown(t *testing.T) {
	withChildShown := func(shown bool) taffyTestFrame {
		return func(*Window) AnyElement {
			child := NewDiv().Size(Px(20.)).DebugSelector(taffyTestSelector("child"))
			if !shown {
				child.Style().Display = Some(DisplayNone)
			}
			return NewDiv().Flex().Child(NewDiv().DebugSelector(taffyTestSelector("wrapper")).Child(child)).IntoAnyElement()
		}
	}
	RunTest(t, func(tc *TestRun) {
		assertFramesMatchUncached(t, tc.Cx(), []taffyTestFrame{
			withChildShown(false),
			withChildShown(false),
			withChildShown(true),
			withChildShown(false),
			withChildShown(true),
		})
	})
}

func TestTaffy_MeasuredLeafIsMeasuredAgainOnlyWhenItsKeyChanges(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		counter := 0
		measured := func(width, height float32) taffyTestFrame {
			return func(*Window) AnyElement {
				return NewDiv().Flex().Child(NewDiv().DebugSelector(taffyTestSelector("wrapper")).Child(
					&taffyTestMeasuredLeaf{size: Size[Pixels]{Width: Px(width), Height: Px(height)}, measurements: &counter},
				)).IntoAnyElement()
			}
		}
		measurements := assertFramesMatchUncachedWith(t, tc.Cx(), []taffyTestFrame{
			measured(10., 10.),
			measured(10., 10.),
			measured(30., 20.),
			measured(30., 20.),
			measured(5., 40.),
		}, func(*Window) { counter = 0 }, func(*Window) int { return counter })
		got := make([]bool, len(measurements))
		for i, count := range measurements {
			got[i] = count > 0
		}
		if want := []bool{false, false, true, false, true}; !slices.Equal(got, want) {
			t.Fatalf("measured %v, want %v (measurements per frame: %v)", got, want, measurements)
		}
	})
}

func TestTaffy_RemSizeChangesResolveLengthsAgain(t *testing.T) {
	withRemSize := func(remSize float32) taffyTestFrame {
		return func(window *Window) AnyElement {
			window.SetRemSize(Px(remSize))
			return NewDiv().Flex().Child(
				NewDiv().W(Rems(2.5)).H(Rems(1.25)).DebugSelector(taffyTestSelector("sized")),
			).IntoAnyElement()
		}
	}
	RunTest(t, func(tc *TestRun) {
		assertFramesMatchUncached(t, tc.Cx(), []taffyTestFrame{withRemSize(16.), withRemSize(13.), withRemSize(13.)})
	})
}

func TestTaffy_ElementIDsReusedByDifferentElements(t *testing.T) {
	leaf := func(*Window) AnyElement {
		return NewDiv().Flex().Child(
			NewDiv().ID("reused").DebugSelector(taffyTestSelector("reused")).Child(&taffyTestMeasuredLeaf{size: Size[Pixels]{Width: Px(12.), Height: Px(9.)}}),
		).IntoAnyElement()
	}
	RunTest(t, func(tc *TestRun) {
		assertFramesMatchUncached(t, tc.Cx(), []taffyTestFrame{
			leaf,
			func(*Window) AnyElement {
				return NewDiv().Flex().Child(NewDiv().Size(Px(3.)).DebugSelector(taffyTestSelector("other"))).IntoAnyElement()
			},
			func(*Window) AnyElement {
				return NewDiv().Flex().Child(
					NewDiv().ID("reused").FlexCol().P(Px(4.)).DebugSelector(taffyTestSelector("reused")).
						Child(NewDiv().Size(Px(20.))).
						Child(NewDiv().Size(Px(8.)).DebugSelector(taffyTestSelector("inner"))),
				).IntoAnyElement()
			},
			leaf,
		})
	})
}

func TestTaffy_TextIsMeasuredAgainOnlyWhenItChanges(t *testing.T) {
	text := func(width float32, text string, fontSize float32) taffyTestFrame {
		return func(*Window) AnyElement {
			return NewDiv().Flex().
				Child(NewDiv().W(Px(width)).TextSize(Px(fontSize)).DebugSelector(taffyTestSelector("wrapper")).ChildText(text)).
				Child(NewDiv().Size(Px(10.)).DebugSelector(taffyTestSelector("sibling"))).
				IntoAnyElement()
		}
	}
	short := "Some text"
	sameLength := "Same text"
	long := "Some longer text that wraps in narrow parents"
	frames := []struct {
		frame    taffyTestFrame
		measured bool
	}{
		{text(200., short, 14.), false},
		{text(200., short, 14.), false},
		{text(200., sameLength, 14.), true},
		{text(200., long, 14.), true},
		{text(200., long, 14.), false},
		{text(60., long, 14.), true},
		{text(60., long, 18.), true},
		{text(60., long, 18.), false},
		{text(200., long, 14.), true},
	}
	RunTest(t, func(tc *TestRun) {
		var render []taffyTestFrame
		var want []bool
		for _, f := range frames {
			render = append(render, f.frame)
			want = append(want, f.measured)
		}
		measurements := assertFramesMatchUncachedWith(t, tc.Cx(), render, func(*Window) {}, func(window *Window) int {
			return window.TextSystem().lastFrameWrappedLineCount()
		})
		got := make([]bool, len(measurements))
		for i, count := range measurements {
			got[i] = count > 0
		}
		if !slices.Equal(got, want) {
			t.Fatalf("measured %v, want %v (text measurements per frame: %v)", got, want, measurements)
		}
	})
}

func TestTaffy_MeasuredLeafUpdatesWhenScaleFactorChanges(t *testing.T) {
	atScale := func(scaleFactor float32) taffyTestFrame {
		return func(window *Window) AnyElement {
			window.SetScaleFactor(scaleFactor)
			return NewDiv().Flex().Child(
				NewDiv().DebugSelector(taffyTestSelector("wrapper")).Child(&taffyTestMeasuredLeaf{size: Size[Pixels]{Width: Px(100.), Height: Px(40.)}}),
			).IntoAnyElement()
		}
	}
	RunTest(t, func(tc *TestRun) {
		assertFramesMatchUncached(t, tc.Cx(), []taffyTestFrame{atScale(1.0), atScale(2.0), atScale(1.0)})
	})
}

func TestTaffy_TextIsMeasuredAgainWhenFontsAreAdded(t *testing.T) {
	withText := func(*Window) AnyElement {
		return NewDiv().Flex().Child(NewDiv().W(Px(200.)).DebugSelector(taffyTestSelector("wrapper")).ChildText("Some text")).IntoAnyElement()
	}
	RunTest(t, func(tc *TestRun) {
		frameIndex := 0
		measurements := assertFramesMatchUncachedWith(t, tc.Cx(), []taffyTestFrame{withText, withText, withText}, func(window *Window) {
			if frameIndex == 1 {
				if err := window.TextSystem().AddFonts(nil); err != nil {
					t.Fatalf("noop text system accepts empty font list: %v", err)
				}
			}
			frameIndex++
		}, func(window *Window) int {
			return window.TextSystem().lastFrameWrappedLineCount()
		})
		got := make([]bool, len(measurements))
		for i, count := range measurements {
			got[i] = count > 0
		}
		if want := []bool{false, true, false}; !slices.Equal(got, want) {
			t.Fatalf("measured %v, want %v (text measurements per frame: %v)", got, want, measurements)
		}
	})
}

func TestTaffy_EvictedNodesDoNotAccumulateWhenIDsChangeEveryFrame(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.OpenWindow(Size[Pixels]{Width: Px(800.), Height: Px(600.)}, func(_ *Window, cx *Context[RandomizedElementTree]) *RandomizedElementTree {
			return NewRandomizedElementTreeWithConfig(NewRandomizedElementTreeConfig(3, 64), cx)
		})
		root, err := window.Root(cx)
		if err != nil {
			t.Fatalf("window should have a root: %v", err)
		}
		defer root.Release()
		var nodeCounts []int
		for range 20 {
			root.Update(cx, func(tree *RandomizedElementTree, cx *Context[RandomizedElementTree]) { tree.ChurnElementIDs(cx) })
			divTestUpdateWindow(cx, window.AnyWindowHandle, func(window *Window, cx *App) {
				window.Draw(cx).Clear(cx)
				nodeCounts = append(nodeCounts, window.layoutNodeCount())
			})
		}
		for i := 1; i < len(nodeCounts); i++ {
			if nodeCounts[i] != nodeCounts[i-1] {
				t.Fatalf("node counts %v", nodeCounts)
			}
		}
	})
}
