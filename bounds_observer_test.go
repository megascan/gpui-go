package gpui

import (
	"slices"
	"testing"
)

type boundsObserverView struct {
	top    Pixels
	width  Pixels
	height Pixels
	bounds []Bounds[Pixels]
	sizes  []Size[Pixels]
}

func (v *boundsObserverView) Render(*Window, *Context[boundsObserverView]) IntoElement {
	return NewDiv().SizeFull().Pt(v.top).Child(
		NewDiv().
			ID("observed").
			W(v.width).
			H(v.height).
			OnBoundsChanged(func(bounds Bounds[Pixels], _ *Window, _ *App) {
				v.bounds = append(v.bounds, bounds)
			}).
			OnSizeChanged(func(size Size[Pixels], _ *Window, _ *App) {
				v.sizes = append(v.sizes, size)
			}),
	)
}

func TestBounds_OnBoundsChangedAndOnSizeChanged(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	view := &boundsObserverView{top: Px(10), width: Px(100), height: Px(50)}
	window := cx.AddWindow(func(*Window, *Context[boundsObserverView]) *boundsObserverView { return view })
	win := window.AnyWindowHandle

	divTestDraw(cx, win)
	wantBounds := []Bounds[Pixels]{NewBounds(NewPoint(Px(0), Px(10)), NewSize(Px(100), Px(50)))}
	wantSizes := []Size[Pixels]{NewSize(Px(100), Px(50))}
	if !slices.Equal(view.bounds, wantBounds) {
		t.Fatalf("first frame bounds = %v, want %v", view.bounds, wantBounds)
	}
	if !slices.Equal(view.sizes, wantSizes) {
		t.Fatalf("first frame sizes = %v, want %v", view.sizes, wantSizes)
	}

	divTestDraw(cx, win)
	divTestDraw(cx, win)
	if len(view.bounds) != 1 || len(view.sizes) != 1 {
		t.Fatalf("steady frames fired callbacks: bounds=%d sizes=%d", len(view.bounds), len(view.sizes))
	}

	view.top = Px(40)
	divTestDraw(cx, win)
	wantBounds = append(wantBounds, NewBounds(NewPoint(Px(0), Px(40)), NewSize(Px(100), Px(50))))
	if !slices.Equal(view.bounds, wantBounds) {
		t.Fatalf("origin shift bounds = %v, want %v", view.bounds, wantBounds)
	}
	if !slices.Equal(view.sizes, wantSizes) {
		t.Fatalf("origin shift should not fire OnSizeChanged: sizes = %v", view.sizes)
	}

	view.width = Px(160)
	view.height = Px(80)
	divTestDraw(cx, win)
	wantBounds = append(wantBounds, NewBounds(NewPoint(Px(0), Px(40)), NewSize(Px(160), Px(80))))
	wantSizes = append(wantSizes, NewSize(Px(160), Px(80)))
	if !slices.Equal(view.bounds, wantBounds) {
		t.Fatalf("resize bounds = %v, want %v", view.bounds, wantBounds)
	}
	if !slices.Equal(view.sizes, wantSizes) {
		t.Fatalf("resize sizes = %v, want %v", view.sizes, wantSizes)
	}

	divTestDraw(cx, win)
	if len(view.bounds) != 3 || len(view.sizes) != 2 {
		t.Fatalf("steady frame after resize fired callbacks: bounds=%d sizes=%d", len(view.bounds), len(view.sizes))
	}
}

type boundsObserverScrollView struct {
	scroll ScrollHandle
	bounds []Bounds[Pixels]
	sizes  []Size[Pixels]
}

func (v *boundsObserverScrollView) Render(*Window, *Context[boundsObserverScrollView]) IntoElement {
	return NewDiv().SizeFull().Child(
		NewDiv().
			ID("scroller").
			W(Px(200)).
			H(Px(100)).
			Flex().
			FlexCol().
			OverflowYScroll().
			TrackScroll(v.scroll).
			Child(NewDiv().H(Px(80)).W(Px(200)).FlexShrink0()).
			Child(
				NewDiv().
					ID("scrolled-child").
					H(Px(60)).
					W(Px(200)).
					FlexShrink0().
					OnBoundsChanged(func(b Bounds[Pixels], _ *Window, _ *App) {
						v.bounds = append(v.bounds, b)
					}).
					OnSizeChanged(func(s Size[Pixels], _ *Window, _ *App) {
						v.sizes = append(v.sizes, s)
					}),
			).
			Child(NewDiv().H(Px(120)).W(Px(200)).FlexShrink0()),
	)
}

func TestBounds_ScrollShiftFiresBoundsNotSize(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	view := &boundsObserverScrollView{scroll: NewScrollHandle()}
	window := cx.AddWindow(func(*Window, *Context[boundsObserverScrollView]) *boundsObserverScrollView { return view })
	win := window.AnyWindowHandle

	divTestDraw(cx, win)
	if len(view.bounds) != 1 || len(view.sizes) != 1 {
		t.Fatalf("initial callbacks: bounds=%d sizes=%d", len(view.bounds), len(view.sizes))
	}

	view.scroll.SetOffset(NewPoint(Px(0), Px(-50)))
	divTestDraw(cx, win)
	if len(view.bounds) != 2 || view.bounds[1].Origin.Y != Px(30) {
		t.Fatalf("after scroll bounds = %v, want origin Y=30", view.bounds)
	}
	if len(view.sizes) != 1 {
		t.Fatalf("scroll shift fired OnSizeChanged: sizes = %v", view.sizes)
	}
}

type trackScrollChildrenPrepaintedView struct {
	scroll      ScrollHandle
	childBounds []Bounds[Pixels]
}

func (v *trackScrollChildrenPrepaintedView) Render(*Window, *Context[trackScrollChildrenPrepaintedView]) IntoElement {
	container := NewDiv().
		W(Px(200)).
		H(Px(100)).
		Flex().
		FlexCol().
		OnChildrenPrepainted(func(bounds []Bounds[Pixels], _ *Window, _ *App) {
			v.childBounds = slices.Clone(bounds)
		}).
		Child(NewDiv().H(Px(40)).W(Px(200)).FlexShrink0()).
		Child(NewDiv().H(Px(60)).W(Px(200)).FlexShrink0()).
		Child(NewDiv().H(Px(80)).W(Px(200)).FlexShrink0())
	return NewDiv().SizeFull().Child(container.ID("scroll-box").OverflowYScroll().TrackScroll(v.scroll))
}

func TestBounds_TrackScrollWithOnChildrenPrepainted(t *testing.T) {
	cx := TestAppContextSingle()
	defer cx.Close()

	view := &trackScrollChildrenPrepaintedView{scroll: NewScrollHandle()}
	window := cx.AddWindow(func(*Window, *Context[trackScrollChildrenPrepaintedView]) *trackScrollChildrenPrepaintedView {
		return view
	})
	divTestDraw(cx, window.AnyWindowHandle)

	want := []Bounds[Pixels]{
		NewBounds(NewPoint(Px(0), Px(0)), NewSize(Px(200), Px(40))),
		NewBounds(NewPoint(Px(0), Px(40)), NewSize(Px(200), Px(60))),
		NewBounds(NewPoint(Px(0), Px(100)), NewSize(Px(200), Px(80))),
	}
	if !slices.Equal(view.childBounds, want) {
		t.Fatalf("OnChildrenPrepainted with TrackScroll = %v, want %v", view.childBounds, want)
	}
	if got := view.scroll.ChildrenCount(); got != 3 {
		t.Fatalf("scroll.ChildrenCount() = %d, want 3", got)
	}
	for i, wantBounds := range want {
		gotBounds, ok := view.scroll.BoundsForItem(i)
		if !ok || gotBounds != wantBounds {
			t.Fatalf("scroll.BoundsForItem(%d) = %v %v, want %v", i, gotBounds, ok, wantBounds)
		}
	}
}
