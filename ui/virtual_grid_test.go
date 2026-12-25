package ui

import (
	"fmt"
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

func simulateKeyPressWithMods(cx *gpui.VisualTestContext, key string, mods gpui.Modifiers) {
	ks := gpui.Keystroke{Key: key, Modifiers: mods}
	cx.SimulateEvent(gpui.KeyDownEvent{Keystroke: ks})
	cx.SimulateEvent(gpui.KeyUpEvent{Keystroke: ks})
}

func a11yNodeMap(update a11y.TreeUpdate) map[a11y.NodeID]a11y.Node {
	m := make(map[a11y.NodeID]a11y.Node, len(update.Nodes))
	for _, entry := range update.Nodes {
		m[entry.ID] = entry.Node
	}
	return m
}

func findA11yCell(update a11y.TreeUpdate, row, col int) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.Node.Role() != a11y.RoleGridCell {
			continue
		}
		r, okR := entry.Node.RowIndex()
		c, okC := entry.Node.ColumnIndex()
		if okR && okC && r == row && c == col {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

type a11yVirtualGridHost struct {
	grid           VirtualGridState
	focus          gpui.FocusHandle
	useCallerFocus bool
	count          int
	width          gpui.Pixels
	height         gpui.Pixels
	ariaLabel      string
	rendered       map[int]bool
	activated      []int
	activeChanges  []int
	parentKeys     []string
	lastContainer  VirtualGridContainerState
	cellStates     map[int]VirtualGridCellState
}

func (h *a11yVirtualGridHost) Drop(_ *gpui.App) {
	h.grid.Release()
	if h.useCallerFocus {
		h.focus.Release()
	}
}

func (h *a11yVirtualGridHost) Render(window *gpui.Window, cx *gpui.Context[a11yVirtualGridHost]) gpui.IntoElement {
	h.rendered = map[int]bool{}
	h.cellStates = map[int]VirtualGridCellState{}
	weak := cx.WeakEntity()
	opts := VirtualGridOptions{
		AriaLabel: h.ariaLabel,
		OnActivate: func(ix int, _ *gpui.Window, app *gpui.App) {
			_ = weak.Update(app, func(h *a11yVirtualGridHost, cx *gpui.Context[a11yVirtualGridHost]) {
				h.activated = append(h.activated, ix)
				cx.Notify()
			})
		},
		OnActiveChange: func(ix int, _ *gpui.Window, app *gpui.App) {
			_ = weak.Update(app, func(h *a11yVirtualGridHost, cx *gpui.Context[a11yVirtualGridHost]) {
				h.activeChanges = append(h.activeChanges, ix)
				cx.Notify()
			})
		},
		Style: VirtualGridStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st VirtualGridContainerState) *gpui.Stateful[*gpui.Div] {
				h.lastContainer = st
				return el
			},
			Cell: func(el *gpui.Stateful[*gpui.Div], st VirtualGridCellState) *gpui.Stateful[*gpui.Div] {
				h.cellStates[st.Index] = st
				return el
			},
		},
	}
	if h.useCallerFocus {
		opts.FocusHandle = &h.focus
	}
	gridEl := VirtualGridWithOptions(
		gpui.ElementIDName("a11y-vgrid"),
		&h.grid,
		h.count,
		func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			h.rendered[ix] = true
			return gpui.NewDiv().
				WFull().
				H(gpui.Px(50)).
				ChildText(fmt.Sprintf("Item %d", ix))
		},
		opts,
		window,
		cx.App,
	)
	return gpui.NewDiv().
		W(h.width).
		H(h.height).
		OnKeyDown(func(ev *gpui.KeyDownEvent, _ *gpui.Window, app *gpui.App) {
			_ = weak.Update(app, func(h *a11yVirtualGridHost, _ *gpui.Context[a11yVirtualGridHost]) {
				h.parentKeys = append(h.parentKeys, ev.Keystroke.Key)
			})
		}).
		Child(gridEl)
}

func TestVirtualGrid_A11yTreeRolesIndicesAndActiveDescendant(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[a11yVirtualGridHost]) *a11yVirtualGridHost {
			g := NewVirtualGridState(10, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &a11yVirtualGridHost{
				grid:           g,
				focus:          cx.FocusHandle(),
				useCallerFocus: true,
				count:          10,
				width:          gpui.Px(430),
				height:         gpui.Px(300),
				ariaLabel:      "Media Grid",
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.ActivateWindow()
			window.Focus(view.Read(app).focus, app)
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}

		gridID, gridNode, ok := findA11yNodeByRole(update, a11y.RoleGrid)
		if !ok {
			t.Fatal("RoleGrid node missing from a11y tree")
		}
		if label, ok := gridNode.Label(); !ok || label != "Media Grid" {
			t.Fatalf("grid label = %q (%v), want %q", label, ok, "Media Grid")
		}
		if rc, ok := gridNode.RowCount(); !ok || rc != 3 {
			t.Fatalf("grid RowCount = %d (%v), want 3", rc, ok)
		}
		if cc, ok := gridNode.ColumnCount(); !ok || cc != 4 {
			t.Fatalf("grid ColumnCount = %d (%v), want 4", cc, ok)
		}

		nodes := a11yNodeMap(update)
		rowCount := 0
		cellCount := 0
		for _, childID := range gridNode.Children() {
			rowNode := nodes[childID]
			if rowNode.Role() != a11y.RoleRow {
				t.Fatalf("expected RoleRow child of grid, got %v", rowNode.Role())
			}
			rIdx, ok := rowNode.RowIndex()
			if !ok || rIdx != rowCount {
				t.Fatalf("row %d RowIndex = %d (%v)", rowCount, rIdx, ok)
			}
			rowCount++
			for colIdx, cellID := range rowNode.Children() {
				cellNode := nodes[cellID]
				if cellNode.Role() != a11y.RoleGridCell {
					t.Fatalf("expected RoleGridCell child of row %d, got %v", rIdx, cellNode.Role())
				}
				cr, okR := cellNode.RowIndex()
				cc, okC := cellNode.ColumnIndex()
				if !okR || !okC || cr != rIdx || cc != colIdx {
					t.Fatalf("cell (%d,%d) got RowIndex=%d(%v) ColumnIndex=%d(%v)", rIdx, colIdx, cr, okR, cc, okC)
				}
				cellCount++
			}
		}
		if rowCount != 3 {
			t.Fatalf("rowCount = %d, want 3", rowCount)
		}
		if cellCount != 10 {
			t.Fatalf("cellCount = %d, want 10 (trailing placeholders must not emit RoleGridCell)", cellCount)
		}

		cell0ID, _, ok := findA11yCell(update, 0, 0)
		if !ok {
			t.Fatal("cell (0,0) missing")
		}
		if update.Focus != cell0ID {
			t.Fatalf("TreeUpdate.Focus = %v, want cell (0,0) %v (grid=%v)", update.Focus, cell0ID, gridID)
		}
	})
}

func TestVirtualGrid_KeyboardNavigationActivationAndScrolling(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[a11yVirtualGridHost]) *a11yVirtualGridHost {
			g := NewVirtualGridState(102, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &a11yVirtualGridHost{
				grid:           g,
				focus:          cx.FocusHandle(),
				useCallerFocus: true,
				count:          102,
				width:          gpui.Px(430),
				height:         gpui.Px(300),
				ariaLabel:      "Nav Grid",
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *a11yVirtualGridHost {
			var h *a11yVirtualGridHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.ActivateWindow()
			window.Focus(view.Read(app).focus, app)
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		assertFocusCell := func(wantIx int) {
			t.Helper()
			if got := read().grid.ActiveItem(); got != wantIx {
				t.Fatalf("ActiveItem = %d, want %d", got, wantIx)
			}
			update, ok := cx.LastA11yTreeUpdate()
			if !ok {
				t.Fatal("missing a11y tree update")
			}
			wantRow := wantIx / 4
			wantCol := wantIx % 4
			cellID, _, ok := findA11yCell(update, wantRow, wantCol)
			if !ok {
				t.Fatalf("expected cell (%d,%d) for item %d to be mounted in a11y tree", wantRow, wantCol, wantIx)
			}
			if update.Focus != cellID {
				t.Fatalf("TreeUpdate.Focus = %v, want cell (%d,%d) %v", update.Focus, wantRow, wantCol, cellID)
			}
		}

		simulateKeyPress(cx, "right")
		cx.RunUntilParked()
		assertFocusCell(1)

		simulateKeyPress(cx, "right")
		cx.RunUntilParked()
		assertFocusCell(2)

		simulateKeyPress(cx, "down")
		cx.RunUntilParked()
		assertFocusCell(6)

		simulateKeyPress(cx, "left")
		cx.RunUntilParked()
		assertFocusCell(5)

		simulateKeyPress(cx, "up")
		cx.RunUntilParked()
		assertFocusCell(1)

		simulateKeyPress(cx, "up")
		cx.RunUntilParked()
		assertFocusCell(1)

		simulateKeyPress(cx, "end")
		cx.RunUntilParked()
		assertFocusCell(3)

		simulateKeyPress(cx, "home")
		cx.RunUntilParked()
		assertFocusCell(0)

		simulateKeyPress(cx, "right")
		cx.RunUntilParked()
		assertFocusCell(1)

		simulateKeyPress(cx, "pagedown")
		cx.RunUntilParked()
		assertFocusCell(21)

		simulateKeyPress(cx, "pagedown")
		cx.RunUntilParked()
		assertFocusCell(41)

		simulateKeyPress(cx, "pageup")
		cx.RunUntilParked()
		assertFocusCell(21)

		simulateKeyPressWithMods(cx, "end", gpui.Modifiers{Control: true})
		cx.RunUntilParked()
		assertFocusCell(101)

		simulateKeyPress(cx, "down")
		cx.RunUntilParked()
		assertFocusCell(101)

		simulateKeyPress(cx, "up")
		cx.RunUntilParked()
		assertFocusCell(97)
		simulateKeyPress(cx, "end")
		cx.RunUntilParked()
		assertFocusCell(99)
		simulateKeyPress(cx, "down")
		cx.RunUntilParked()
		assertFocusCell(101)

		simulateKeyPressWithMods(cx, "home", gpui.Modifiers{Control: true})
		cx.RunUntilParked()
		assertFocusCell(0)

		simulateKeyPress(cx, "right")
		cx.RunUntilParked()
		simulateKeyPress(cx, "enter")
		cx.RunUntilParked()
		simulateKeyPress(cx, "space")
		cx.RunUntilParked()
		if got := read().activated; len(got) != 2 || got[0] != 1 || got[1] != 1 {
			t.Fatalf("activated = %v, want [1 1]", got)
		}

		if len(read().parentKeys) != 0 {
			t.Fatalf("handled navigation/activation keys propagated to parent: %v", read().parentKeys)
		}
		simulateKeyPress(cx, "a")
		cx.RunUntilParked()
		if got := read().parentKeys; len(got) != 1 || got[0] != "a" {
			t.Fatalf("unhandled key did not propagate to parent: %v", got)
		}
	})
}

func TestVirtualGrid_ResizePreservesFocusAndActiveItem(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[a11yVirtualGridHost]) *a11yVirtualGridHost {
			g := NewVirtualGridState(200, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &a11yVirtualGridHost{
				grid:           g,
				focus:          cx.FocusHandle(),
				useCallerFocus: true,
				count:          200,
				width:          gpui.Px(430),
				height:         gpui.Px(300),
				ariaLabel:      "Resize Grid",
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *a11yVirtualGridHost {
			var h *a11yVirtualGridHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.ActivateWindow()
			window.Focus(view.Read(app).focus, app)
			view.Read(app).grid.SetActiveItem(42)
			view.Read(app).grid.ScrollToItem(42, gpui.ScrollStrategyNearest)
			window.Refresh()
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		checkState := func(wantCols, wantRows, wantRow, wantCol int) {
			t.Helper()
			var isFocused bool
			cx.Update(func(window *gpui.Window, app *gpui.App) {
				isFocused = view.Read(app).focus.IsFocused(window)
			})
			if !isFocused {
				t.Fatal("grid container lost GPUI focus after resize")
			}
			if got := read().grid.ActiveItem(); got != 42 {
				t.Fatalf("ActiveItem = %d, want 42", got)
			}
			if got := read().grid.Columns(); got != wantCols {
				t.Fatalf("Columns = %d, want %d", got, wantCols)
			}
			update, ok := cx.LastA11yTreeUpdate()
			if !ok {
				t.Fatal("missing a11y tree update")
			}
			_, gridNode, ok := findA11yNodeByRole(update, a11y.RoleGrid)
			if !ok {
				t.Fatal("RoleGrid missing")
			}
			if rc, ok := gridNode.RowCount(); !ok || rc != wantRows {
				t.Fatalf("RowCount = %d (%v), want %d", rc, ok, wantRows)
			}
			if cc, ok := gridNode.ColumnCount(); !ok || cc != wantCols {
				t.Fatalf("ColumnCount = %d (%v), want %d", cc, ok, wantCols)
			}
			cellID, _, ok := findA11yCell(update, wantRow, wantCol)
			if !ok {
				t.Fatalf("active cell (%d,%d) not mounted after resize to %d cols", wantRow, wantCol, wantCols)
			}
			if update.Focus != cellID {
				t.Fatalf("TreeUpdate.Focus = %v, want cell (%d,%d) %v", update.Focus, wantRow, wantCol, cellID)
			}
		}

		checkState(4, 50, 10, 2)

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *a11yVirtualGridHost, cx *gpui.Context[a11yVirtualGridHost]) {
				h.width = gpui.Px(210)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		checkState(2, 100, 21, 0)

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *a11yVirtualGridHost, cx *gpui.Context[a11yVirtualGridHost]) {
				h.width = gpui.Px(650)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		checkState(6, 34, 7, 0)
	})
}

func TestVirtualGrid_OffscreenScrollAndResumeNavigation(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[a11yVirtualGridHost]) *a11yVirtualGridHost {
			g := NewVirtualGridState(10000, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &a11yVirtualGridHost{
				grid:           g,
				focus:          cx.FocusHandle(),
				useCallerFocus: true,
				count:          10000,
				width:          gpui.Px(430),
				height:         gpui.Px(300),
				ariaLabel:      "Large Grid",
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *a11yVirtualGridHost {
			var h *a11yVirtualGridHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.ActivateWindow()
			window.Focus(view.Read(app).focus, app)
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			view.Read(app).grid.ScrollToItem(5000, gpui.ScrollStrategyTop)
			window.Refresh()
		})
		cx.RunUntilParked()

		if read().rendered[0] {
			t.Fatal("expected item 0 to be unmounted after scrolling to item 5000")
		}
		var stillFocused bool
		cx.Update(func(window *gpui.Window, app *gpui.App) {
			stillFocused = view.Read(app).focus.IsFocused(window)
		})
		if !stillFocused {
			t.Fatal("grid container lost GPUI focus when active row unmounted")
		}
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		gridID, _, ok := findA11yNodeByRole(update, a11y.RoleGrid)
		if !ok {
			t.Fatal("RoleGrid missing")
		}
		if update.Focus != gridID {
			t.Fatalf("while active row is offscreen, TreeUpdate.Focus = %v, want grid container %v (not root)", update.Focus, gridID)
		}

		simulateKeyPress(cx, "down")
		cx.RunUntilParked()

		if got := read().grid.ActiveItem(); got != 4 {
			t.Fatalf("ActiveItem after resuming navigation = %d, want 4", got)
		}
		if !read().rendered[4] {
			t.Fatal("expected item 4 to be scrolled into view and rendered")
		}
		update, ok = cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update after resuming navigation")
		}
		cell4ID, _, ok := findA11yCell(update, 1, 0)
		if !ok {
			t.Fatal("cell (1,0) missing from a11y tree after resuming navigation")
		}
		if update.Focus != cell4ID {
			t.Fatalf("TreeUpdate.Focus = %v, want cell (1,0) %v", update.Focus, cell4ID)
		}
	})
}

func TestVirtualGrid_CellClickAndA11yActions(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[a11yVirtualGridHost]) *a11yVirtualGridHost {
			g := NewVirtualGridState(12, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &a11yVirtualGridHost{
				grid:           g,
				focus:          cx.FocusHandle(),
				useCallerFocus: true,
				count:          12,
				width:          gpui.Px(430),
				height:         gpui.Px(300),
				ariaLabel:      "Action Grid",
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *a11yVirtualGridHost {
			var h *a11yVirtualGridHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		cx.SimulateClick(gpui.NewPoint(gpui.Px(160), gpui.Px(85)), gpui.Modifiers{})
		cx.RunUntilParked()

		if got := read().grid.ActiveItem(); got != 5 {
			t.Fatalf("ActiveItem after pointer click = %d, want 5", got)
		}
		if !read().lastContainer.Focused || read().lastContainer.FocusVisible {
			t.Fatalf("expected Focused=true, FocusVisible=false after pointer click, got %+v", read().lastContainer)
		}
		if len(read().activated) != 0 {
			t.Fatalf("single pointer click should not trigger OnActivate, got %v", read().activated)
		}
		update, _ := cx.LastA11yTreeUpdate()
		cell5ID, _, ok := findA11yCell(update, 1, 1)
		if !ok || update.Focus != cell5ID {
			t.Fatalf("TreeUpdate.Focus = %v, want cell (1,1) %v", update.Focus, cell5ID)
		}

		cell2ID, cell2Node, ok := findA11yCell(update, 0, 2)
		if !ok {
			t.Fatal("cell (0,2) missing")
		}
		if !cell2Node.SupportsAction(a11y.ActionFocus) || !cell2Node.SupportsAction(a11y.ActionClick) {
			t.Fatal("grid cell should advertise ActionFocus and ActionClick")
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionFocus,
			TargetNode: cell2ID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 2 {
			t.Fatalf("ActiveItem after ActionFocus = %d, want 2", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		if update.Focus != cell2ID {
			t.Fatalf("TreeUpdate.Focus after ActionFocus = %v, want %v", update.Focus, cell2ID)
		}

		cell7ID, _, ok := findA11yCell(update, 1, 3)
		if !ok {
			t.Fatal("cell (1,3) missing")
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: cell7ID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 7 {
			t.Fatalf("ActiveItem after ActionClick = %d, want 7", got)
		}
		if got := read().activated; len(got) != 1 || got[0] != 7 {
			t.Fatalf("activated after ActionClick = %v, want [7]", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		if update.Focus != cell7ID {
			t.Fatalf("TreeUpdate.Focus after ActionClick = %v, want %v", update.Focus, cell7ID)
		}
	})
}

func TestVirtualGrid_StateOwnedFocusHandleReleaseAndItemCountClamp(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[a11yVirtualGridHost]) *a11yVirtualGridHost {
			g := NewVirtualGridState(20, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &a11yVirtualGridHost{
				grid:           g,
				useCallerFocus: false,
				count:          20,
				width:          gpui.Px(430),
				height:         gpui.Px(300),
				ariaLabel:      "Fallback Focus Grid",
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *a11yVirtualGridHost {
			var h *a11yVirtualGridHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		var focused bool
		cx.Update(func(window *gpui.Window, app *gpui.App) {
			focused = view.Read(app).grid.IsFocused(window)
		})
		if !focused {
			t.Fatal("expected Tab to focus grid via state-owned FocusHandle")
		}
		if !read().lastContainer.Focused || !read().lastContainer.FocusVisible {
			t.Fatalf("expected Focused=true, FocusVisible=true after Tab, got %+v", read().lastContainer)
		}

		simulateKeyPressWithMods(cx, "end", gpui.Modifiers{Control: true})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 19 {
			t.Fatalf("ActiveItem = %d, want 19", got)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *a11yVirtualGridHost, cx *gpui.Context[a11yVirtualGridHost]) {
				h.count = 5
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 4 {
			t.Fatalf("ActiveItem after shrink to 5 = %d, want 4", got)
		}
		update, _ := cx.LastA11yTreeUpdate()
		cell4ID, _, ok := findA11yCell(update, 1, 0)
		if !ok || update.Focus != cell4ID {
			t.Fatalf("TreeUpdate.Focus after shrink = %v, want cell (1,0) %v", update.Focus, cell4ID)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *a11yVirtualGridHost, cx *gpui.Context[a11yVirtualGridHost]) {
				h.count = 0
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		if got := read().grid.ActiveItem(); got != 0 {
			t.Fatalf("ActiveItem for empty grid = %d, want 0", got)
		}
		update, _ = cx.LastA11yTreeUpdate()
		gridID, gridNode, ok := findA11yNodeByRole(update, a11y.RoleGrid)
		if !ok {
			t.Fatal("RoleGrid missing for empty grid")
		}
		if rc, ok := gridNode.RowCount(); !ok || rc != 0 {
			t.Fatalf("empty grid RowCount = %d (%v), want 0", rc, ok)
		}
		if update.Focus != gridID {
			t.Fatalf("empty grid TreeUpdate.Focus = %v, want grid %v", update.Focus, gridID)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Read(app).grid.Release()
		})
	})
}

func TestVirtualGrid_LegacySignatureHasDefaultA11yAndKeyboardNav(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[virtualGridHost]) *virtualGridHost {
			g := NewVirtualGridState(20, gpui.Px(100), gpui.Px(10)).
				WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(50) })
			return &virtualGridHost{
				grid:   g,
				count:  20,
				width:  gpui.Px(430),
				height: gpui.Px(300),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
		})
		cx.ActivateA11y()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		simulateKeyPress(cx, "right")
		cx.RunUntilParked()
		simulateKeyPress(cx, "down")
		cx.RunUntilParked()

		var active int
		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			active = view.Read(app).grid.ActiveItem()
		})
		if active != 5 {
			t.Fatalf("legacy VirtualGrid ActiveItem = %d, want 5", active)
		}
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		cell5ID, _, ok := findA11yCell(update, 1, 1)
		if !ok || update.Focus != cell5ID {
			t.Fatalf("legacy VirtualGrid TreeUpdate.Focus = %v, want cell (1,1) %v", update.Focus, cell5ID)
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
