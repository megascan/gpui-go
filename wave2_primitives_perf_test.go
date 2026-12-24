package gpui

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/megascan/gpui-go/internal/taffy"
)

func TestMouseButtonsBitmaskAndChordMoveEvent(t *testing.T) {
	buttons := MouseButtonsNone
	if buttons.Any() {
		t.Fatal("MouseButtonsNone.Any() = true, want false")
	}
	if buttons.Primary().IsSome() {
		t.Fatalf("MouseButtonsNone.Primary() = %v, want None", buttons.Primary())
	}

	// Press LMB, then add RMB (FL Studio fine-drag chord), then release RMB, then release LMB.
	buttons = buttons.With(MouseButtonLeft)
	if !buttons.Contains(MouseButtonLeft) || buttons.Contains(MouseButtonRight) {
		t.Fatalf("after LMB press: %08b", buttons)
	}
	if buttons.Primary() != Some(MouseButtonLeft) {
		t.Fatalf("after LMB press: Primary = %v, want Left", buttons.Primary())
	}

	buttons = buttons.With(MouseButtonRight)
	if !buttons.ContainsAll(MouseButtonsLeft | MouseButtonsRight) {
		t.Fatalf("after LMB+RMB chord: %08b", buttons)
	}
	if buttons.Primary() != Some(MouseButtonLeft) {
		t.Fatalf("after LMB+RMB chord: Primary = %v, want Left", buttons.Primary())
	}

	// Release RMB while keeping LMB pressed.
	buttons = buttons.Without(MouseButtonRight)
	if !buttons.Contains(MouseButtonLeft) || buttons.Contains(MouseButtonRight) {
		t.Fatalf("after RMB release: %08b", buttons)
	}
	if buttons.Primary() != Some(MouseButtonLeft) {
		t.Fatalf("after RMB release: Primary = %v, want Left", buttons.Primary())
	}

	// Add RMB again, then release LMB first -> RMB remains primary.
	buttons = buttons.With(MouseButtonRight).Without(MouseButtonLeft)
	if buttons.Contains(MouseButtonLeft) || !buttons.Contains(MouseButtonRight) {
		t.Fatalf("after LMB release while RMB held: %08b", buttons)
	}
	if buttons.Primary() != Some(MouseButtonRight) {
		t.Fatalf("after LMB release while RMB held: Primary = %v, want Right", buttons.Primary())
	}

	// Release RMB -> empty.
	buttons = buttons.Without(MouseButtonRight)
	if buttons.Any() || buttons.Primary().IsSome() {
		t.Fatalf("after all released: %08b, Primary=%v", buttons, buttons.Primary())
	}

	// Verify backward-compatible MouseMoveEvent helpers and DispatchEvent mirroring.
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		var observed []MouseMoveEvent
		view, cx := tcx.AddWindowView(func(*Window, *Context[emptyTestView]) *emptyTestView {
			return &emptyTestView{
				render: func(window *Window) IntoElement {
					return NewDiv().SizeFull().OnMouseMove(func(ev *MouseMoveEvent, _ *Window, _ *App) {
						observed = append(observed, *ev)
					})
				},
			}
		})
		defer view.Release()

		cx.SimulateEvent(MouseMoveEvent{
			Position:      NewPoint(Px(10), Px(10)),
			PressedButton: Some(MouseButtonLeft),
		})
		cx.SimulateEvent(MouseMoveEvent{
			Position:       NewPoint(Px(20), Px(20)),
			PressedButtons: MouseButtonsLeft | MouseButtonsRight,
		})

		if len(observed) != 2 {
			t.Fatalf("observed %d MouseMoveEvents, want 2", len(observed))
		}
		if observed[0].PressedButtons != MouseButtonsLeft || !observed[0].Dragging() || !observed[0].IsButtonPressed(MouseButtonLeft) {
			t.Fatalf("legacy PressedButton not mirrored: %+v", observed[0])
		}
		if observed[1].PressedButton != Some(MouseButtonLeft) ||
			!observed[1].PressedButtons.ContainsAll(MouseButtonsLeft|MouseButtonsRight) ||
			!observed[1].IsButtonPressed(MouseButtonRight) ||
			!observed[1].Dragging() {
			t.Fatalf("chord PressedButtons not preserved/mirrored: %+v", observed[1])
		}
	})
}

type emptyTestView struct {
	render func(window *Window) IntoElement
}

func (v *emptyTestView) Render(window *Window, _ *Context[emptyTestView]) IntoElement {
	return v.render(window)
}

func TestMediaKeystrokeParsing(t *testing.T) {
	mediaKeys := []string{
		"media_play",
		"media_pause",
		"media_play_pause",
		"media_stop",
		"media_next",
		"media_prev",
	}
	for _, name := range mediaKeys {
		ks, err := KeystrokeParse(name)
		if err != nil {
			t.Fatalf("KeystrokeParse(%q) failed: %v", name, err)
		}
		if ks.Key != name {
			t.Fatalf("KeystrokeParse(%q).Key = %q, want %q", name, ks.Key, name)
		}
		if ks.IsIMEInProgress() {
			t.Fatalf("Keystroke(%q).IsIMEInProgress() = true, want false", name)
		}
		sim := ks.WithSimulatedIME()
		if sim.KeyChar.IsSome() {
			t.Fatalf("Keystroke(%q).WithSimulatedIME().KeyChar = %v, want None", name, sim.KeyChar)
		}
		if got := ks.Unparse(OperatingSystemLinux); got != name {
			t.Fatalf("Unparse(%q) = %q, want %q", name, got, name)
		}

		modified, err := KeystrokeParse("ctrl-" + name)
		if err != nil {
			t.Fatalf("KeystrokeParse(ctrl-%s) failed: %v", name, err)
		}
		if !modified.Modifiers.Control || modified.Key != name {
			t.Fatalf("KeystrokeParse(ctrl-%s) = %+v", name, modified)
		}
	}
}

func TestWindowSetWindowBoundsAndMoveWindow(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		view, cx := tcx.AddWindowView(func(*Window, *Context[emptyTestView]) *emptyTestView {
			return &emptyTestView{render: func(*Window) IntoElement { return NewDiv().SizeFull() }}
		})
		defer view.Release()

		target := NewBounds(NewPoint(Px(120), Px(80)), NewSize(Px(640), Px(480)))
		cx.Update(func(window *Window, _ *App) {
			window.SetWindowBounds(target)
			if got := window.Bounds(); got != target {
				t.Fatalf("after SetWindowBounds: Bounds() = %v, want %v", got, target)
			}

			newOrigin := NewPoint(Px(300), Px(150))
			window.MoveWindow(newOrigin)
			want := NewBounds(newOrigin, target.Size)
			if got := window.Bounds(); got != want {
				t.Fatalf("after MoveWindow: Bounds() = %v, want %v", got, want)
			}
		})
	})
}

func TestRotateEventDispatchAndDivHandlers(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		var divBubbled []RotateEvent
		var divCaptured []RotateEvent
		var winRotated []RotateEvent

		view, cx := tcx.AddWindowView(func(*Window, *Context[emptyTestView]) *emptyTestView {
			return &emptyTestView{
				render: func(window *Window) IntoElement {
					return NewDiv().
						SizeFull().
						CaptureRotate(func(ev *RotateEvent, _ *Window, _ *App) {
							divCaptured = append(divCaptured, *ev)
						}).
						OnRotate(func(ev *RotateEvent, _ *Window, _ *App) {
							divBubbled = append(divBubbled, *ev)
						}).
						Child(NewCanvas(
							func(bounds Bounds[Pixels], _ *Window, _ *App) struct{} { return struct{}{} },
							func(_ Bounds[Pixels], _ struct{}, window *Window, _ *App) {
								window.OnRotate(func(ev *RotateEvent, phase DispatchPhase, _ *Window, _ *App) {
									if phase == DispatchPhaseBubble {
										winRotated = append(winRotated, *ev)
									}
								})
							},
						).SizeFull())
				},
			}
		})
		defer view.Release()

		cx.SimulateEvent(RotateEvent{
			Position: NewPoint(Px(25), Px(25)),
			Delta:    15.5,
			Phase:    TouchPhaseMoved,
		})

		if len(divCaptured) != 1 || divCaptured[0].Delta != 15.5 {
			t.Fatalf("CaptureRotate got %+v, want 1 event with Delta=15.5", divCaptured)
		}
		if len(divBubbled) != 1 || divBubbled[0].Delta != 15.5 {
			t.Fatalf("OnRotate got %+v, want 1 event with Delta=15.5", divBubbled)
		}
		if len(winRotated) != 1 || winRotated[0].Delta != 15.5 {
			t.Fatalf("Window.OnRotate got %+v, want 1 event with Delta=15.5", winRotated)
		}
	})
}

func TestTypedMouseListenerPartitioningAndGuardedRegistration(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		tcx := tc.Cx()
		var moveCalls, downCalls, upCalls, scrollCalls int

		view, cx := tcx.AddWindowView(func(*Window, *Context[emptyTestView]) *emptyTestView {
			return &emptyTestView{
				render: func(*Window) IntoElement {
					root := NewDiv().SizeFull()
					// Stateful buttons with OnClick + CursorPointer but no Hover/OnDrag/Active:
					// guarded registration should add zero MouseMove listeners for them!
					for i := 0; i < 20; i++ {
						root = root.Child(
							NewDiv().
								ID(ElementIDNamedUsize("btn", i)).
								W(Px(10)).
								H(Px(10)).
								CursorPointer().
								OnClick(func(*ClickEvent, *Window, *App) {}),
						)
					}
					root = root.Child(
						NewCanvas(
							func(Bounds[Pixels], *Window, *App) struct{} { return struct{}{} },
							func(_ Bounds[Pixels], _ struct{}, window *Window, _ *App) {
								window.OnMouseEvent(func(*MouseMoveEvent, DispatchPhase, *Window, *App) { moveCalls++ })
								window.OnMouseEvent(func(*MouseDownEvent, DispatchPhase, *Window, *App) { downCalls++ })
								window.OnMouseEvent(func(*MouseUpEvent, DispatchPhase, *Window, *App) { upCalls++ })
								window.OnMouseEvent(func(*ScrollEvent, DispatchPhase, *Window, *App) { scrollCalls++ })
							},
						).SizeFull(),
					)
					return root
				},
			}
		})
		defer view.Release()

		cx.Update(func(window *Window, _ *App) {
			// Only the single canvas MouseMove listener should be in the MouseMove bucket;
			// the 20 buttons with no Hover/Drag/Active must NOT have registered MouseMove closures.
			if got := len(window.renderedFrame.mouseListeners[mouseListenerKindMouseMove]); got != 1 {
				t.Fatalf("MouseMove listener bucket has %d entries, want 1 (guarded registration failed)", got)
			}
			// And MouseDown/MouseUp buckets hold the 20 OnClick buttons + 1 canvas listener = 21,
			// NOT 41 (no activeStyle/groupActiveStyle closures registered).
			if got := len(window.renderedFrame.mouseListeners[mouseListenerKindMouseDown]); got != 21 {
				t.Fatalf("MouseDown listener bucket has %d entries, want 21", got)
			}
		})

		cx.SimulateEvent(MouseMoveEvent{Position: NewPoint(Px(5), Px(5))})
		if moveCalls != 2 || downCalls != 0 || upCalls != 0 || scrollCalls != 0 {
			t.Fatalf("after MouseMove: move=%d down=%d up=%d scroll=%d; want 2,0,0,0", moveCalls, downCalls, upCalls, scrollCalls)
		}

		cx.SimulateEvent(ScrollEvent{Position: NewPoint(Px(5), Px(5)), Delta: ScrollDeltaLines(NewPoint[float32](0, 1))})
		if scrollCalls != 2 || moveCalls != 2 || downCalls != 0 || upCalls != 0 {
			t.Fatalf("after Scroll: move=%d down=%d up=%d scroll=%d; want 2,0,0,2", moveCalls, downCalls, upCalls, scrollCalls)
		}
	})
}

func TestUniformListRenderItemsCount(t *testing.T) {
	for _, tcCase := range []struct {
		name     string
		behavior ListSizingBehavior
		count    int
		wantMax  int
	}{
		{name: "Auto", behavior: ListSizingBehaviorAuto, count: 50, wantMax: 2},
		{name: "Infer", behavior: ListSizingBehaviorInfer, count: 50, wantMax: 2},
		{name: "EmptyAuto", behavior: ListSizingBehaviorAuto, count: 0, wantMax: 0},
	} {
		t.Run(tcCase.name, func(t *testing.T) {
			RunTest(t, func(tc *TestRun) {
				tcx := tc.Cx()
				var calls []Range
				scrollHandle := NewUniformListScrollHandle()

				view, _ := tcx.AddWindowView(func(*Window, *Context[emptyTestView]) *emptyTestView {
					return &emptyTestView{
						render: func(*Window) IntoElement {
							return NewUniformList(
								"count-list",
								tcCase.count,
								func(visibleRange Range, _ *Window, _ *App) []*Stateful[*Div] {
									calls = append(calls, visibleRange)
									items := make([]*Stateful[*Div], 0, visibleRange.End-visibleRange.Start)
									for ix := visibleRange.Start; ix < visibleRange.End; ix++ {
										items = append(items, NewDiv().ID(ix).H(Px(20)).ChildText(fmt.Sprintf("Row %d", ix)))
									}
									return items
								},
							).
								WithSizingBehavior(tcCase.behavior).
								TrackUniformListScroll(scrollHandle).
								H(Px(200))
						},
					}
				})
				defer view.Release()

				if len(calls) != tcCase.wantMax {
					t.Fatalf("%s: renderItems called %d times (%v), want %d", tcCase.name, len(calls), calls, tcCase.wantMax)
				}
			})
		})
	}
}

func TestPathTileCacheAndNonMutatingClip(t *testing.T) {
	builder := PathBuilderFill()
	builder.MoveTo(NewPoint(Px(0), Px(0)))
	builder.LineTo(NewPoint(Px(100), Px(0)))
	builder.LineTo(NewPoint(Px(100), Px(100)))
	builder.LineTo(NewPoint(Px(0), Px(100)))
	builder.Close()
	path, err := builder.Build()
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	tiles1a := path.bin(1.0)
	tiles1b := path.bin(1.0)
	if tiles1a != tiles1b {
		t.Fatal("expected Path.bin(1.0) to return cached *pathTiles pointer on repeated call")
	}
	tiles2 := path.bin(2.0)
	if tiles2 == tiles1a {
		t.Fatal("expected distinct *pathTiles for different scaleFactor")
	}

	fullMask := ContentMask[Pixels]{Bounds: NewBounds(NewPoint(Px(0), Px(0)), NewSize(Px(200), Px(200)))}
	emptyMask := ContentMask[Pixels]{Bounds: NewBounds(NewPoint(Px(500), Px(500)), NewSize(Px(10), Px(10)))}

	fullCount := NewPaintedPath(path, 1.0, fullMask, Red().ToBackground()).TileCount()
	if fullCount == 0 {
		t.Fatal("expected non-zero tiles for unclipped path")
	}
	clippedCount := NewPaintedPath(path, 1.0, emptyMask, Red().ToBackground()).TileCount()
	if clippedCount != 0 {
		t.Fatalf("expected 0 tiles for off-screen clipped path, got %d", clippedCount)
	}
	// Cached pathTiles must NOT have been mutated by the clipped paint.
	afterCount := NewPaintedPath(path, 1.0, fullMask, Red().ToBackground()).TileCount()
	if afterCount != fullCount {
		t.Fatalf("cached pathTiles mutated by clip: got %d tiles, want %d", afterCount, fullCount)
	}
}

func TestTaffyStyleEqualMatchesReflectDeepEqual(t *testing.T) {
	base := taffy.StyleDefault[string]()
	same := taffy.StyleDefault[string]()
	if !taffyStyleEqual(&base, &same) {
		t.Fatal("identical default styles reported unequal")
	}

	diffSize := base
	diffSize.Size.Width = taffy.DimensionLength(128)
	if taffyStyleEqual(&base, &diffSize) {
		t.Fatal("different Size.Width reported equal")
	}

	gridA := base
	gridA.GridTemplateColumns = []taffy.GridTemplateComponent[string]{
		taffy.Repeat[string](uint16(3), []taffy.TrackSizingFunction{
			taffy.Minmax[taffy.TrackSizingFunction](taffy.Length[taffy.MinTrackSizingFunction](0), taffy.Fr[taffy.MaxTrackSizingFunction](1)),
		}),
	}
	gridB := base
	gridB.GridTemplateColumns = []taffy.GridTemplateComponent[string]{
		taffy.Repeat[string](uint16(3), []taffy.TrackSizingFunction{
			taffy.Minmax[taffy.TrackSizingFunction](taffy.Length[taffy.MinTrackSizingFunction](0), taffy.Fr[taffy.MaxTrackSizingFunction](1)),
		}),
	}
	gridC := base
	gridC.GridTemplateColumns = []taffy.GridTemplateComponent[string]{
		taffy.Repeat[string](uint16(4), []taffy.TrackSizingFunction{
			taffy.Minmax[taffy.TrackSizingFunction](taffy.Length[taffy.MinTrackSizingFunction](0), taffy.Fr[taffy.MaxTrackSizingFunction](1)),
		}),
	}

	if got, want := taffyStyleEqual(&gridA, &gridB), reflect.DeepEqual(gridA, gridB); got != want || !got {
		t.Fatalf("gridA vs gridB: got %v, want %v", got, want)
	}
	if got, want := taffyStyleEqual(&gridA, &gridC), reflect.DeepEqual(gridA, gridC); got != want || got {
		t.Fatalf("gridA vs gridC: got %v, want %v", got, want)
	}
}
