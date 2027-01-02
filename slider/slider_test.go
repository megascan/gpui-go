package slider

import (
	"slices"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

type sliderHost struct {
	handle   Handle
	values   []float64
	model    Model
	disabled bool
	changes  int
	commits  int
	rejects  []Rejection
	thumbs   []ThumbState
	downs    int
	resets   []int
}

func (s *sliderHost) Render(window *gpui.Window, cx *gpui.Context[sliderHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	s.thumbs = nil
	opts := Options{
		ID:       gpui.ElementIDName("s"),
		Values:   s.values,
		Model:    s.model,
		Labels:   []string{"A", "B", "C", "D"},
		Disabled: s.disabled,
		Wheel:    true,
		Style: Style{
			Thumb: func(t ThumbState) gpui.IntoElement {
				s.thumbs = append(s.thumbs, t)
				return nil
			},
		},
		OnChange: func(values []float64, _ int, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(s *sliderHost, cx *gpui.Context[sliderHost]) {
				s.values = values
				s.changes++
				cx.Notify()
			})
		},
		OnCommit: func(_ []float64, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(s *sliderHost, _ *gpui.Context[sliderHost]) { s.commits++ })
		},
		OnReset: func(thumb int, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(s *sliderHost, _ *gpui.Context[sliderHost]) { s.resets = append(s.resets, thumb) })
		},
		OnReject: func(r Rejection, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(s *sliderHost, _ *gpui.Context[sliderHost]) { s.rejects = append(s.rejects, r) })
		},
	}
	return gpui.NewDiv().ID("parent").SizeFull().P(gpui.Px(40)).Flex().FlexCol().
		OnMouseDown(gpui.MouseButtonLeft, func(_ *gpui.MouseDownEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(s *sliderHost, _ *gpui.Context[sliderHost]) { s.downs++ })
		}).
		Child(New(s.handle, opts, window, cx.App)).
		Child(gpui.NewDiv().ID("blocker").WFull().H(gpui.Px(60)).
			OnMouseUp(gpui.MouseButtonLeft, func(_ *gpui.MouseUpEvent, _ *gpui.Window, cx *gpui.App) { cx.StopPropagation() }))
}

type sliderFixture struct {
	view gpui.Entity[sliderHost]
	cx   *gpui.VisualTestContext
}

func newSliderFixture(tc *gpui.TestRun, values []float64, model Model) sliderFixture {
	view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[sliderHost]) *sliderHost {
		return &sliderHost{handle: NewHandle(), values: values, model: model}
	})
	cx.RunUntilParked()
	return sliderFixture{view: view, cx: cx}
}

func (f sliderFixture) host() *sliderHost {
	var h *sliderHost
	f.cx.Update(func(_ *gpui.Window, cx *gpui.App) { h = f.view.Read(cx) })
	return h
}

func (f sliderFixture) at(fraction float64) gpui.Point[gpui.Pixels] {
	b := f.host().handle.s.bounds
	return gpui.NewPoint(b.Left()+b.Size.Width*gpui.Pixels(fraction), b.Top()+b.Size.Height/2)
}

func (f sliderFixture) release() {
	f.host().handle.Release()
	f.view.Release()
}

func none() gpui.Option[gpui.MouseButton] { return gpui.None[gpui.MouseButton]() }

func left() gpui.Option[gpui.MouseButton] { return gpui.Some(gpui.MouseButtonLeft) }

func TestSlider_TrackClickMovesNearestAndDragFollowsOutside(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{2, 8}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		if f.host().handle.s.bounds.Size.Width <= 0 {
			t.Fatal("no track bounds")
		}
		f.cx.SimulateMouseDown(f.at(0.71), gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "track click", f.host().values, []float64{2, 7})
		check(t, "dragging", f.host().handle.Dragging(), true)
		p := f.at(0.05)
		f.cx.SimulateMouseMove(p, left(), gpui.Modifiers{})
		check(t, "drag swaps", f.host().values, []float64{1, 2})
		p.Y -= 200
		p.X = f.at(1.4).X
		f.cx.SimulateMouseMove(p, left(), gpui.Modifiers{})
		check(t, "drag outside", f.host().values, []float64{2, 10})
		f.cx.SimulateMouseUp(p, gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "released", f.host().handle.Dragging(), false)
		check(t, "one commit", f.host().commits, 1)
		f.cx.SimulateMouseMove(f.at(0.5), none(), gpui.Modifiers{})
		check(t, "no drag after release", f.host().values, []float64{2, 10})
	})
}

func TestSlider_StackedThumbsPickByDirection(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{5, 5}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		f.cx.SimulateMouseDown(f.at(0.5), gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "press keeps values", f.host().values, []float64{5, 5})
		p := f.at(0.5)
		p.X += 1
		f.cx.SimulateMouseMove(p, left(), gpui.Modifiers{})
		check(t, "below threshold", f.host().values, []float64{5, 5})
		f.cx.SimulateMouseMove(f.at(0.2), left(), gpui.Modifiers{})
		check(t, "left picks lower", f.host().values, []float64{2, 5})
		f.cx.SimulateMouseUp(f.at(0.2), gpui.MouseButtonLeft, gpui.Modifiers{})
	})
}

func TestSlider_KeyboardStepsAndSwapsFocus(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{4, 5}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) { f.view.Read(cx).handle.Focus(0, window, cx) })
		f.cx.RunUntilParked()
		f.cx.SimulateKeystrokes("right right")
		check(t, "arrow swaps", f.host().values, []float64{5, 6})
		f.cx.SimulateKeystrokes("pageup")
		check(t, "page up follows swap", f.host().values, []float64{5, 7})
		f.cx.SimulateKeystrokes("home")
		check(t, "home", f.host().values, []float64{0, 5})
		f.cx.SimulateKeystrokes("end")
		check(t, "end", f.host().values, []float64{5, 10})
		check(t, "commits per key", f.host().commits, 5)
		f.cx.SimulateKeystrokes("tab")
		f.cx.SimulateKeystrokes("left")
		check(t, "other thumb is a tab stop", f.host().values, []float64{4, 10})
	})
}

func TestSlider_NestedStopRejectsAndClears(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{6, 8, 17, 20}, Model{Min: 1, Max: 30, Step: 1, Relation: Nested(4)})
		defer f.release()
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) { f.view.Read(cx).handle.Focus(1, window, cx) })
		f.cx.RunUntilParked()
		f.cx.SimulateKeystrokes("left left left")
		check(t, "stopped", f.host().values, []float64{6, 6, 17, 20})
		r, ok := f.host().handle.Rejection()
		check(t, "rejected", ok, true)
		check(t, "rejection", r, Rejection{Thumb: 1, Limit: 0, Value: 6})
		check(t, "reject callback", len(f.host().rejects), 1)
		th := f.host().thumbs
		check(t, "thumb styled rejected", th[0].Rejected && th[1].Rejected && !th[2].Rejected, true)
		f.cx.SimulateKeystrokes("right")
		_, ok = f.host().handle.Rejection()
		check(t, "valid move clears", ok, false)
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) { f.view.Read(cx).handle.Focus(0, window, cx) })
		f.cx.SimulateKeystrokes("end")
		check(t, "hard pushes then swaps", f.host().values, []float64{20, 20, 20, 30})
	})
}

func TestSlider_ReleaseEasesAndOffStepStays(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{2.4, 7.6}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		check(t, "off-step shown", f.host().thumbs[0].Fraction, 0.24)
		f.cx.SimulateMouseDown(f.at(0.76), gpui.MouseButtonLeft, gpui.Modifiers{})
		f.cx.SimulateMouseMove(f.at(0.63), left(), gpui.Modifiers{})
		check(t, "snapped value", f.host().values, []float64{2.4, 6})
		fr := f.host().thumbs[1].Fraction
		if fr < 0.62 || fr > 0.64 {
			t.Fatalf("drag fraction follows pointer: %v", fr)
		}
		f.cx.SimulateMouseUp(f.at(0.63), gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "easing", f.host().handle.s.anim != nil, true)
		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) { cx.SetReduceMotion(true) })
		f.cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		f.cx.RunUntilParked()
		check(t, "reduced motion lands", f.host().thumbs[1].Fraction, 0.6)
		check(t, "other thumb untouched", f.host().values[0], 2.4)
	})
}

func TestSlider_DisabledIgnoresInput(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{3}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.view.Update(cx, func(s *sliderHost, cx *gpui.Context[sliderHost]) {
				s.disabled = true
				cx.Notify()
			})
		})
		f.cx.RunUntilParked()
		f.cx.SimulateMouseDown(f.at(0.9), gpui.MouseButtonLeft, gpui.Modifiers{})
		f.cx.SimulateMouseUp(f.at(0.9), gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "unchanged", f.host().values, []float64{3})
		check(t, "disabled state", f.host().thumbs[0].Disabled, true)
		f.cx.SimulateKeystrokes("tab right")
		check(t, "no keyboard", f.host().values, []float64{3})
		check(t, "no changes", slices.Equal(f.host().values, []float64{3}) && f.host().changes == 0, true)
	})
}

func TestSlider_PressStaysInSliderAndReleaseAlwaysEnds(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{2, 8}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		f.cx.SimulateMouseDown(f.at(0.4), gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "parent not pressed", f.host().downs, 0)
		p := f.at(0.3)
		p.Y += 40
		f.cx.SimulateMouseMove(p, left(), gpui.Modifiers{})
		f.cx.SimulateMouseUp(p, gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "release over a blocker ends the drag", f.host().handle.Dragging(), false)
		check(t, "one commit", f.host().commits, 1)
		f.cx.SimulateMouseDown(f.at(0.8), gpui.MouseButtonLeft, gpui.Modifiers{})
		f.cx.SimulateMouseMove(f.at(0.9), none(), gpui.Modifiers{})
		check(t, "lost release ends the drag", f.host().handle.Dragging(), false)
	})
}

func TestSlider_DoubleClickResetsThumb(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{2, 8}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		f.cx.SimulateClick(f.at(0.8), gpui.Modifiers{})
		f.cx.SimulateEvent(gpui.MouseDownEvent{Position: f.at(0.8), Button: gpui.MouseButtonLeft, ClickCount: 2})
		f.cx.SimulateMouseUp(f.at(0.8), gpui.MouseButtonLeft, gpui.Modifiers{})
		check(t, "reset", slices.Equal(f.host().resets, []int{1}), true)
		check(t, "not dragging", f.host().handle.Dragging(), false)
	})
}

func TestSlider_WheelStepsFocusedThumbOnly(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{4}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		up := gpui.ScrollEvent{Position: f.at(0.5), Delta: gpui.ScrollDeltaPixels(gpui.NewPoint(gpui.Px(0), WheelStep))}
		f.cx.SimulateEvent(up)
		check(t, "unfocused ignores wheel", f.host().values, []float64{4})
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) { f.view.Read(cx).handle.Focus(0, window, cx) })
		f.cx.RunUntilParked()
		f.cx.SimulateEvent(up)
		f.cx.SimulateEvent(up)
		check(t, "wheel up steps", f.host().values, []float64{6})
		down := gpui.ScrollEvent{Position: f.at(0.5), Delta: gpui.ScrollDeltaPixels(gpui.NewPoint(gpui.Px(0), -WheelStep/2))}
		f.cx.SimulateEvent(down)
		check(t, "half step waits", f.host().values, []float64{6})
		f.cx.SimulateEvent(down)
		check(t, "wheel down steps", f.host().values, []float64{5})
	})
}

func TestSlider_KeyRejectionClearsAfterTimeout(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{6, 8, 17, 20}, Model{Min: 1, Max: 30, Step: 1, Relation: Nested(4)})
		defer f.release()
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) { f.view.Read(cx).handle.Focus(1, window, cx) })
		f.cx.RunUntilParked()
		f.cx.SimulateKeystrokes("left left left")
		_, ok := f.host().handle.Rejection()
		check(t, "rejected", ok, true)
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			check(t, "focused thumb", f.view.Read(cx).handle.FocusedThumb(window), 1)
		})
		check(t, "focus visible after keys", f.host().thumbs[1].FocusVisible, true)
		f.cx.Executor().AdvanceClock(KeyRejectDuration)
		f.cx.RunUntilParked()
		_, ok = f.host().handle.Rejection()
		check(t, "cleared by timer", ok, false)
		check(t, "thumb not styled rejected", f.host().thumbs[1].Rejected, false)
	})
}

func TestSlider_KeyboardStepEases(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{4}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) { f.view.Read(cx).handle.Focus(0, window, cx) })
		f.cx.RunUntilParked()
		f.cx.SimulateKeystrokes("right")
		check(t, "easing", f.host().handle.s.anim != nil, true)
		f.cx.Executor().AdvanceClock(SnapDuration)
		f.cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		f.cx.RunUntilParked()
		check(t, "lands", f.host().thumbs[0].Fraction, 0.5)
	})
}

func TestSlider_DefaultTargetSizeAndA11yBounds(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newSliderFixture(tc, []float64{2, 8}, Model{Min: 0, Max: 10, Step: 1})
		defer f.release()

		trackBounds := f.host().handle.s.bounds
		if trackBounds.Size.Height < gpui.Px(24) {
			t.Fatalf("default slider track height = %v, want >= 24px", trackBounds.Size.Height)
		}

		var scale float32
		f.cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		slidersFound := 0
		for _, entry := range update.Nodes {
			if entry.Node.Role() != a11y.RoleSlider {
				continue
			}
			slidersFound++
			bounds, ok := entry.Node.Bounds()
			if !ok {
				t.Fatal("slider thumb missing a11y bounds")
			}
			w := (bounds.X1 - bounds.X0) / float64(scale)
			h := (bounds.Y1 - bounds.Y0) / float64(scale)
			if w < 24 || h < 24 {
				t.Fatalf("slider thumb a11y bounds = %.1fx%.1f logical px, want >= 24x24", w, h)
			}
		}
		if slidersFound != 2 {
			t.Fatalf("found %d slider a11y nodes, want 2", slidersFound)
		}
	})
}

type sliderElementStateDropView struct {
	mounted bool
	weaks   []gpui.WeakFocusHandle
}

func (v *sliderElementStateDropView) Render(_ *gpui.Window, _ *gpui.Context[sliderElementStateDropView]) gpui.IntoElement {
	if !v.mounted {
		return gpui.NewDiv().SizeFull()
	}
	return gpui.NewDiv().SizeFull().Child(gpui.NewCanvas(
		func(gpui.Bounds[gpui.Pixels], *gpui.Window, *gpui.App) struct{} { return struct{}{} },
		func(_ gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, cx *gpui.App) {
			window.WithGlobalID(gpui.NewElementID("drop-slider-handle"), func(id *gpui.GlobalElementID, window *gpui.Window) struct{} {
				return window.WithElementState(id, func(state gpui.Option[Handle], _ *gpui.Window) (struct{}, Handle) {
					if h, ok := state.Get(); ok {
						return struct{}{}, h
					}
					h := NewHandle()
					h.ensureFocus(2, Options{}, cx)
					v.weaks = make([]gpui.WeakFocusHandle, len(h.s.focus))
					for i, fh := range h.s.focus {
						v.weaks[i] = fh.Downgrade()
					}
					return struct{}{}, h
				})
			})
			window.WithGlobalID(gpui.NewElementID("drop-slider-handle-zero"), func(id *gpui.GlobalElementID, window *gpui.Window) struct{} {
				return window.WithElementState(id, func(state gpui.Option[Handle], _ *gpui.Window) (struct{}, Handle) {
					if h, ok := state.Get(); ok {
						return struct{}{}, h
					}
					return struct{}{}, Handle{}
				})
			})
		},
	).SizeFull())
}

func TestSliderHandle_DropElementStateOnUnmountAndWindowClose(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		var zero Handle
		zero.Release()

		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[sliderElementStateDropView]) *sliderElementStateDropView {
			return &sliderElementStateDropView{mounted: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		var weaks []gpui.WeakFocusHandle
		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(v *sliderElementStateDropView, cx *gpui.Context[sliderElementStateDropView]) {
				weaks = v.weaks
				if len(weaks) != 2 {
					t.Fatalf("thumb focus count = %d, want 2", len(weaks))
				}
				for i, w := range weaks {
					fh, ok := w.Upgrade()
					if !ok {
						t.Fatalf("slider focus handle %d not live while mounted", i)
					}
					fh.Release()
				}
				v.mounted = false
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		for i, w := range weaks {
			if fh, ok := w.Upgrade(); ok {
				fh.Release()
				t.Fatalf("slider focus handle %d still live after unmount", i)
			}
		}

		view2, cx2 := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[sliderElementStateDropView]) *sliderElementStateDropView {
			return &sliderElementStateDropView{mounted: true}
		})
		cx2.RunUntilParked()

		var weaks2 []gpui.WeakFocusHandle
		cx2.Update(func(window *gpui.Window, app *gpui.App) {
			weaks2 = view2.Read(app).weaks
			window.RemoveWindow()
		})
		view2.Release()
		cx2.RunUntilParked()

		if len(weaks2) != 2 {
			t.Fatalf("window2 thumb focus count = %d, want 2", len(weaks2))
		}
		for i, w := range weaks2 {
			if fh, ok := w.Upgrade(); ok {
				fh.Release()
				t.Fatalf("slider focus handle %d still live after window close", i)
			}
		}
	})
}
