package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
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

type virtualGridA11yHost struct {
	grid               VirtualGridState
	focus              gpui.FocusHandle
	count              int
	width              gpui.Pixels
	height             gpui.Pixels
	rendered           map[int]bool
	activeDuringRender int
	parentKeys         int
}

func (h *virtualGridA11yHost) Drop(_ *gpui.App) {
	h.grid.Release()
	h.focus.Release()
}

func (h *virtualGridA11yHost) Render(_ *gpui.Window, cx *gpui.Context[virtualGridA11yHost]) gpui.IntoElement {
	h.rendered = map[int]bool{}
	h.activeDuringRender = -1
	weak := cx.WeakEntity()
	gridEl := VirtualGrid(
		gpui.ElementIDName("a11y-vgrid"),
		&h.grid,
		h.count,
		func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			h.rendered[ix] = true
			if ix == h.grid.ActiveItem() {
				h.activeDuringRender = ix
			}
			return gpui.NewDiv().WFull().H(gpui.Px(50))
		},
	).
		AriaLabel("Items grid").
		TrackFocus(h.focus)

	return gpui.NewDiv().
		W(h.width).
		H(h.height).
		OnKeyDown(func(_ *gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *virtualGridA11yHost, _ *gpui.Context[virtualGridA11yHost]) {
				h.parentKeys++
			})
		}).
		Child(gridEl)
}

func a11yNodeMap(update a11y.TreeUpdate) map[a11y.NodeID]a11y.Node {
	nodes := make(map[a11y.NodeID]a11y.Node, len(update.Nodes))
	for _, pair := range update.Nodes {
		nodes[pair.ID] = pair.Node
	}
	return nodes
}

func findA11yGridNode(update a11y.TreeUpdate) (a11y.NodeID, a11y.Node, bool) {
	for _, pair := range update.Nodes {
		if pair.Node.Role() == a11y.RoleGrid {
			return pair.ID, pair.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func assertActiveCell(t *testing.T, update a11y.TreeUpdate, wantRow, wantCol int) {
	t.Helper()
	nodes := a11yNodeMap(update)
	focused, ok := nodes[update.Focus]
	if !ok {
		t.Fatalf("focused node %v missing from a11y update", update.Focus)
	}
	if focused.Role() != a11y.RoleGridCell {
		t.Fatalf("focused role = %v, want RoleGridCell", focused.Role())
	}
	row, ok := focused.RowIndex()
	if !ok || row != wantRow {
		t.Fatalf("focused row index = %d (%v), want %d", row, ok, wantRow)
	}
	col, ok := focused.ColumnIndex()
	if !ok || col != wantCol {
		t.Fatalf("focused column index = %d (%v), want %d", col, ok, wantCol)
	}
}

func TestVirtualGrid_A11ySemanticsAndKeyboardNavigation(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[virtualGridA11yHost]) *virtualGridA11yHost {
			g := NewVirtualGridState(98, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &virtualGridA11yHost{
				grid:   g,
				focus:  cx.FocusHandle(),
				count:  98,
				width:  gpui.Px(430),
				height: gpui.Px(300),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *virtualGridA11yHost {
			var h *virtualGridA11yHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.ActivateA11y()
		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).focus, app)
		})
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, gridNode, ok := findA11yGridNode(update)
		if !ok {
			t.Fatal("RoleGrid node missing from a11y tree")
		}
		if rowCount, ok := gridNode.RowCount(); !ok || rowCount != 25 {
			t.Fatalf("grid rowCount = %d (%v), want 25", rowCount, ok)
		}
		if colCount, ok := gridNode.ColumnCount(); !ok || colCount != 4 {
			t.Fatalf("grid columnCount = %d (%v), want 4", colCount, ok)
		}
		if label, ok := gridNode.Label(); !ok || label != "Items grid" {
			t.Fatalf("grid label = %q (%v), want %q", label, ok, "Items grid")
		}

		nodes := a11yNodeMap(update)
		if len(gridNode.Children()) == 0 {
			t.Fatal("expected rendered RoleRow children under RoleGrid")
		}
		firstRowNode := nodes[gridNode.Children()[0]]
		if firstRowNode.Role() != a11y.RoleRow {
			t.Fatalf("first child role = %v, want RoleRow", firstRowNode.Role())
		}
		if rowIx, ok := firstRowNode.RowIndex(); !ok || rowIx != 0 {
			t.Fatalf("first row index = %d (%v), want 0", rowIx, ok)
		}
		if len(firstRowNode.Children()) != 4 {
			t.Fatalf("first row cell count = %d, want 4", len(firstRowNode.Children()))
		}
		for col, cellID := range firstRowNode.Children() {
			cellNode := nodes[cellID]
			if cellNode.Role() != a11y.RoleGridCell {
				t.Fatalf("cell %d role = %v, want RoleGridCell", col, cellNode.Role())
			}
			if r, ok := cellNode.RowIndex(); !ok || r != 0 {
				t.Fatalf("cell %d row index = %d (%v), want 0", col, r, ok)
			}
			if c, ok := cellNode.ColumnIndex(); !ok || c != col {
				t.Fatalf("cell %d col index = %d (%v), want %d", col, c, ok, col)
			}
		}
		assertActiveCell(t, update, 0, 0)
		if read().activeDuringRender != 0 {
			t.Fatalf("activeDuringRender = %d, want 0", read().activeDuringRender)
		}

		cx.SimulateKeystrokes("right")
		if got := read().grid.ActiveItem(); got != 1 {
			t.Fatalf("after right: ActiveItem = %d, want 1", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 0, 1)

		cx.SimulateKeystrokes("down")
		if got := read().grid.ActiveItem(); got != 5 {
			t.Fatalf("after down: ActiveItem = %d, want 5", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 1, 1)

		cx.SimulateKeystrokes("left")
		if got := read().grid.ActiveItem(); got != 4 {
			t.Fatalf("after left: ActiveItem = %d, want 4", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 1, 0)

		cx.SimulateKeystrokes("up")
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("after up: ActiveItem = %d, want 0", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 0, 0)

		cx.SimulateKeystrokes("up")
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("after up at top: ActiveItem = %d, want 0", got)
		}

		cx.SimulateKeystrokes("pagedown")
		pageDownIx := read().grid.ActiveItem()
		if pageDownIx <= 4 {
			t.Fatalf("after pagedown: ActiveItem = %d, want > 4", pageDownIx)
		}
		if !read().rendered[pageDownIx] {
			t.Fatalf("after pagedown: active item %d was not rendered", pageDownIx)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, pageDownIx/4, pageDownIx%4)

		cx.SimulateKeystrokes("pageup")
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("after pageup: ActiveItem = %d, want 0", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 0, 0)

		cx.SimulateKeystrokes("end")
		if got := read().grid.ActiveItem(); got != 97 {
			t.Fatalf("after end: ActiveItem = %d, want 97", got)
		}
		if !read().rendered[97] {
			t.Fatal("after end: offscreen item 97 was not scrolled into view")
		}
		if read().activeDuringRender != 97 {
			t.Fatalf("after end: activeDuringRender = %d, want 97", read().activeDuringRender)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 24, 1)

		nodes = a11yNodeMap(update)
		_, gridNode, _ = findA11yGridNode(update)
		var lastRowNode a11y.Node
		foundLastRow := false
		for _, rowID := range gridNode.Children() {
			rn := nodes[rowID]
			if r, ok := rn.RowIndex(); ok && r == 24 {
				lastRowNode = rn
				foundLastRow = true
				break
			}
		}
		if !foundLastRow {
			t.Fatal("last row (row 24) missing from a11y tree after End")
		}
		if len(lastRowNode.Children()) != 2 {
			t.Fatalf("partial last row has %d a11y cells, want 2 (no filler cells)", len(lastRowNode.Children()))
		}

		cx.SimulateKeystrokes("home")
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("after home: ActiveItem = %d, want 0", got)
		}
		if !read().rendered[0] {
			t.Fatal("after home: item 0 was not scrolled into view")
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 0, 0)

		if got := read().parentKeys; got != 0 {
			t.Fatalf("handled navigation keys propagated to parent: parentKeys = %d, want 0", got)
		}

		cx.SimulateKeystrokes("shift-right")
		cx.SimulateKeystrokes("ctrl-down")
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("modified keystrokes changed ActiveItem to %d, want 0", got)
		}
		if got := read().parentKeys; got != 2 {
			t.Fatalf("modified keystrokes did not propagate to parent: parentKeys = %d, want 2", got)
		}
	})
}

func TestVirtualGrid_ActiveItemResizeAndShrink(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[virtualGridA11yHost]) *virtualGridA11yHost {
			g := NewVirtualGridState(20, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &virtualGridA11yHost{
				grid:   g,
				focus:  cx.FocusHandle(),
				count:  20,
				width:  gpui.Px(430),
				height: gpui.Px(300),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *virtualGridA11yHost {
			var h *virtualGridA11yHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.ActivateA11y()
		cx.Update(func(window *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			h.grid.SetActiveItem(-5)
			if got := h.grid.ActiveItem(); got != 0 {
				t.Fatalf("SetActiveItem(-5) = %d, want 0", got)
			}
			h.grid.SetActiveItem(999)
			if got := h.grid.ActiveItem(); got != 19 {
				t.Fatalf("SetActiveItem(999) = %d, want 19", got)
			}
			h.grid.SetActiveItem(5)
			window.Focus(h.focus, app)
			window.Refresh()
		})
		cx.RunUntilParked()

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *virtualGridA11yHost, cx *gpui.Context[virtualGridA11yHost]) {
				h.width = gpui.Px(210)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := read().grid.Columns(); got != 2 {
			t.Fatalf("columns after resize = %d, want 2", got)
		}
		if got := read().grid.ActiveItem(); got != 5 {
			t.Fatalf("ActiveItem after resize = %d, want 5", got)
		}
		update, _ := cx.LastA11yTreeUpdate()
		_, gridNode, ok := findA11yGridNode(update)
		if !ok {
			t.Fatal("RoleGrid missing after resize")
		}
		if colCount, ok := gridNode.ColumnCount(); !ok || colCount != 2 {
			t.Fatalf("columnCount after resize = %d (%v), want 2", colCount, ok)
		}
		if rowCount, ok := gridNode.RowCount(); !ok || rowCount != 10 {
			t.Fatalf("rowCount after resize = %d (%v), want 10", rowCount, ok)
		}
		assertActiveCell(t, update, 2, 1)

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *virtualGridA11yHost, cx *gpui.Context[virtualGridA11yHost]) {
				h.count = 3
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 2 {
			t.Fatalf("ActiveItem after shrink to 3 = %d, want 2", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		assertActiveCell(t, update, 1, 0)

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *virtualGridA11yHost, cx *gpui.Context[virtualGridA11yHost]) {
				h.count = 0
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("ActiveItem on empty grid = %d, want 0", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		gridID, gridNode, ok := findA11yGridNode(update)
		if !ok {
			t.Fatal("RoleGrid missing on empty grid")
		}
		if rowCount, ok := gridNode.RowCount(); !ok || rowCount != 0 {
			t.Fatalf("rowCount on empty grid = %d (%v), want 0", rowCount, ok)
		}
		if len(gridNode.Children()) != 0 {
			t.Fatalf("empty grid has %d children, want 0", len(gridNode.Children()))
		}
		if update.Focus != gridID {
			t.Fatalf("empty grid focus = %v, want grid node %v", update.Focus, gridID)
		}
	})
}
