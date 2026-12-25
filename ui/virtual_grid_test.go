package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestVirtualGridColumnsAndRowCount(t *testing.T) {
	cases := []struct {
		width, minCol, gap gpui.Pixels
		want               int
	}{
		{0, 100, 10, 1},
		{100, 0, 10, 1},
		{50, 100, 10, 1},
		{100, 100, 10, 1},
		{209, 100, 10, 1},
		{210, 100, 10, 2},
		{430, 100, 10, 4},
		{650, 100, 10, 6},
	}
	for _, c := range cases {
		if got := VirtualGridColumns(c.width, c.minCol, c.gap); got != c.want {
			t.Errorf("VirtualGridColumns(%v,%v,%v) = %d, want %d", c.width, c.minCol, c.gap, got, c.want)
		}
	}

	if got := VirtualGridRowCount(0, 4); got != 0 {
		t.Fatalf("row count for 0 items = %d, want 0", got)
	}
	if got := VirtualGridRowCount(10, 4); got != 3 {
		t.Fatalf("row count for 10 items / 4 cols = %d, want 3", got)
	}
	if got := VirtualGridRowCount(12, 4); got != 3 {
		t.Fatalf("row count for 12 items / 4 cols = %d, want 3", got)
	}
	if got := VirtualGridRowCount(10000, 4); got != 2500 {
		t.Fatalf("row count for 10000 items / 4 cols = %d, want 2500", got)
	}
}

type virtualGridHost struct {
	grid     VirtualGridState
	count    int
	width    gpui.Pixels
	height   gpui.Pixels
	rendered map[int]bool
}

func (h *virtualGridHost) Drop(_ *gpui.App) {
	h.grid.Release()
}

func (h *virtualGridHost) Render(_ *gpui.Window, _ *gpui.Context[virtualGridHost]) gpui.IntoElement {
	h.rendered = map[int]bool{}
	gridEl := VirtualGrid(
		gpui.ElementIDName("vgrid"),
		&h.grid,
		h.count,
		func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			h.rendered[ix] = true
			return gpui.NewDiv().WFull().H(gpui.Px(50))
		},
	)
	return gpui.NewDiv().W(h.width).H(h.height).Child(gridEl)
}

func TestVirtualGrid_VirtualizesResizeAndScrollToItem(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[virtualGridHost]) *virtualGridHost {
			g := NewVirtualGridState(10000, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &virtualGridHost{
				grid:   g,
				count:  10000,
				width:  gpui.Px(430),
				height: gpui.Px(300),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *virtualGridHost {
			var h *virtualGridHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		if cols := read().grid.Columns(); cols != 4 {
			t.Fatalf("columns at width 430 = %d, want 4", cols)
		}
		if rows := read().grid.ListState().ItemCount(); rows != 2500 {
			t.Fatalf("row count = %d, want 2500", rows)
		}
		renderedCount := len(read().rendered)
		if renderedCount == 0 || renderedCount > 80 {
			t.Fatalf("rendered %d items out of 10000; expected small visible subset", renderedCount)
		}
		if !read().rendered[0] || !read().rendered[3] {
			t.Fatalf("expected first row items 0..3 rendered, got %v", read().rendered)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *virtualGridHost, cx *gpui.Context[virtualGridHost]) {
				h.width = gpui.Px(210)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if cols := read().grid.Columns(); cols != 2 {
			t.Fatalf("columns after resize to 210 = %d, want 2", cols)
		}
		if rows := read().grid.ListState().ItemCount(); rows != 5000 {
			t.Fatalf("row count at 2 cols = %d, want 5000", rows)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *virtualGridHost, cx *gpui.Context[virtualGridHost]) {
				h.width = gpui.Px(650)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if cols := read().grid.Columns(); cols != 6 {
			t.Fatalf("columns after resize to 650 = %d, want 6", cols)
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			view.Read(app).grid.ScrollToItem(5000, gpui.ScrollStrategyTop)
			window.Refresh()
		})
		cx.RunUntilParked()
		if !read().rendered[5000] {
			t.Fatalf("ScrollToItem(5000) did not render item 5000; rendered keys=%d", len(read().rendered))
		}
		if read().rendered[0] {
			t.Fatal("item 0 should not be rendered when scrolled to item 5000")
		}
	})
}

type virtualGridElementStateDropView struct {
	mounted bool
	weaks   []gpui.WeakFocusHandle
}

func (v *virtualGridElementStateDropView) Render(_ *gpui.Window, _ *gpui.Context[virtualGridElementStateDropView]) gpui.IntoElement {
	if !v.mounted {
		return gpui.NewDiv().SizeFull()
	}
	return gpui.NewDiv().SizeFull().Child(gpui.NewCanvas(
		func(gpui.Bounds[gpui.Pixels], *gpui.Window, *gpui.App) struct{} { return struct{}{} },
		func(_ gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, cx *gpui.App) {
			window.WithGlobalID(gpui.NewElementID("drop-virtual-grid-state"), func(id *gpui.GlobalElementID, window *gpui.Window) struct{} {
				return window.WithElementState(id, func(state gpui.Option[VirtualGridState], _ *gpui.Window) (struct{}, VirtualGridState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					g := NewVirtualGridState(0, gpui.Px(100), gpui.Px(8))
					f1 := cx.FocusHandle()
					f2 := cx.FocusHandle()
					v.weaks = []gpui.WeakFocusHandle{f1.Downgrade(), f2.Downgrade()}
					g.ListState().SpliceFocusable(gpui.Range{}, gpui.Some(f1), gpui.Some(f2))
					return struct{}{}, g
				})
			})
			window.WithGlobalID(gpui.NewElementID("drop-virtual-grid-state-zero"), func(id *gpui.GlobalElementID, window *gpui.Window) struct{} {
				return window.WithElementState(id, func(state gpui.Option[VirtualGridState], _ *gpui.Window) (struct{}, VirtualGridState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, VirtualGridState{}
				})
			})
		},
	).SizeFull())
}

func TestVirtualGridState_DropElementStateOnUnmountAndWindowClose(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[virtualGridElementStateDropView]) *virtualGridElementStateDropView {
			return &virtualGridElementStateDropView{mounted: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		var weaks []gpui.WeakFocusHandle
		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(v *virtualGridElementStateDropView, cx *gpui.Context[virtualGridElementStateDropView]) {
				weaks = v.weaks
				if len(weaks) != 2 {
					t.Fatalf("grid focus count = %d, want 2", len(weaks))
				}
				for i, w := range weaks {
					fh, ok := w.Upgrade()
					if !ok {
						t.Fatalf("grid focus handle %d not live while mounted", i)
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
				t.Fatalf("grid focus handle %d still live after unmount", i)
			}
		}

		view2, cx2 := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[virtualGridElementStateDropView]) *virtualGridElementStateDropView {
			return &virtualGridElementStateDropView{mounted: true}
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
			t.Fatalf("window2 grid focus count = %d, want 2", len(weaks2))
		}
		for i, w := range weaks2 {
			if fh, ok := w.Upgrade(); ok {
				fh.Release()
				t.Fatalf("grid focus handle %d still live after window close", i)
			}
		}
	})
}
