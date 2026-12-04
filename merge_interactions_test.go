package gpui

import (
	"slices"
	"testing"
	"time"
)

type scaledRevealView struct {
	handles []FocusHandle
	scroll  ScrollHandle
}

func (v *scaledRevealView) Drop(*App) {
	for _, h := range v.handles {
		h.Release()
	}
}

func (v *scaledRevealView) Render(*Window, *Context[scaledRevealView]) IntoElement {
	list := NewDiv().ID("list").W(Px(200)).H(Px(100)).Flex().FlexCol().OverflowYScroll().TrackScroll(v.scroll).
		ScrollPadding(Edges[Pixels]{Bottom: Px(20)}).Scale(0.97).TransformOrigin(0.5, 0)
	for _, h := range v.handles {
		list = list.Child(NewDiv().H(Px(40)).FlexShrink0().TrackFocus(h))
	}
	return NewDiv().Size(Px(400)).Child(list)
}

func TestWindow_KeyboardFocusScrollsIntoViewInsideScaledContainer(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *Window, cx *Context[scaledRevealView]) *scaledRevealView {
			v := &scaledRevealView{scroll: NewScrollHandle()}
			for range 10 {
				v.handles = append(v.handles, cx.FocusHandle().WithTabStop(true))
			}
			return v
		})
		defer view.Release()
		cx.RunUntilParked()

		var got []Pixels
		for _, k := range []string{"tab", "tab", "tab", "tab", "shift-tab", "shift-tab", "shift-tab"} {
			cx.SimulateKeystrokes(k)
			cx.Update(func(_ *Window, cx *App) { got = append(got, view.Read(cx).scroll.Offset().Y) })
		}
		want := []Pixels{0, 0, -40, -80, -80, -40, 0}
		if !slices.Equal(got, want) {
			t.Fatalf("scroll offsets = %v, want %v", got, want)
		}
	})
}

type presenceAnchoredView struct {
	present bool
	scale   float32
	states  []PresenceState
}

func (v *presenceAnchoredView) Render(*Window, *Context[presenceAnchoredView]) IntoElement {
	menu := NewPresence("menu", v.present, func(state PresenceState) *Deferred {
		v.states = append(v.states, state)
		card := anchoredCard(200, 100).Occlude().Opacity(state.Visibility)
		if v.scale != 0 {
			card = card.Scale(v.scale).TransformOrigin(1, 0)
		}
		return NewDeferred(NewAnchored().AttachToParent(AnchorBottomRight).Anchor(AnchorTopRight).Child(card))
	}).Exit(NewAnimation(time.Second)).Initial(false)
	return NewDiv().Size(Px(800.)).Child(
		NewDiv().Absolute().Left(Px(300.)).Top(Px(50.)).W(Px(80.)).H(Px(24.)).Flex().ItemsCenter().JustifyCenter().Child(menu),
	)
}

func TestPresence_AttachToParentAnchorsWhileEnteringAndExiting(t *testing.T) {
	for _, scale := range []float32{0, 0.97} {
		RunTest(t, func(tc *TestRun) {
			cx := tc.Cx()
			window := cx.OpenWindow(NewSize(Px(800.), Px(600.)), func(*Window, *Context[presenceAnchoredView]) *presenceAnchoredView {
				return &presenceAnchoredView{present: true, scale: scale}
			})
			cx.RunUntilParked()
			want := NewBounds(NewPoint(Px(180.), Px(74.)), NewSize(Px(200.), Px(100.)))
			hitboxes := func() int {
				n := 0
				windowTestMust(window.Update(cx, func(_ *presenceAnchoredView, window *Window, _ *Context[presenceAnchoredView]) {
					n = len(window.renderedFrame.hitboxes)
				}))
				return n
			}
			if got := anchoredTestMenuBounds(t, cx, window); got != want {
				t.Fatalf("scale %v: present bounds = %v, want %v", scale, got, want)
			}
			present := hitboxes()
			windowTestMust(window.Update(cx, func(v *presenceAnchoredView, _ *Window, cx *Context[presenceAnchoredView]) {
				v.present = false
				cx.Notify()
			}))
			cx.RunUntilParked()
			windowTestMust(window.Update(cx, func(v *presenceAnchoredView, _ *Window, _ *Context[presenceAnchoredView]) {
				if last := v.states[len(v.states)-1]; !last.Exiting || last.Visibility <= 0 {
					t.Fatalf("scale %v: last state %+v, want exiting and visible", scale, last)
				}
			}))
			if got := anchoredTestMenuBounds(t, cx, window); got != want {
				t.Fatalf("scale %v: exiting bounds = %v, want %v", scale, got, want)
			}
			if exiting := hitboxes(); exiting != present-1 {
				t.Fatalf("scale %v: hitboxes present %d, exiting %d; want the menu's dropped", scale, present, exiting)
			}
		})
	}
}
