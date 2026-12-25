package ui

import (
	"math"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

const defaultVirtualGridOverdraw = gpui.Pixels(120)

// VirtualGridColumns returns the responsive column count that fits inside width for cells
// of at least minColumnWidth separated by gap. Always returns at least 1.
func VirtualGridColumns(width, minColumnWidth, gap gpui.Pixels) int {
	if width <= 0 || minColumnWidth <= 0 {
		return 1
	}
	if gap < 0 {
		gap = 0
	}
	cols := int(math.Floor(float64((width + gap) / (minColumnWidth + gap))))
	if cols < 1 {
		return 1
	}
	return cols
}

// VirtualGridRowCount returns the number of rows required to display itemCount items
// across columns columns.
func VirtualGridRowCount(itemCount, columns int) int {
	if itemCount <= 0 {
		return 0
	}
	if columns < 1 {
		columns = 1
	}
	return (itemCount + columns - 1) / columns
}

type virtualGridInner struct {
	list            gpui.ListState
	columns         int
	itemCount       int
	activeIndex     int
	minColumnWidth  gpui.Pixels
	gap             gpui.Pixels
	hasSized        bool
	hasPending      bool
	pendingItemIx   int
	pendingStrategy gpui.ScrollStrategy
}

func clampVirtualGridIndex(ix, itemCount int) int {
	if itemCount <= 0 || ix < 0 {
		return 0
	}
	if ix >= itemCount {
		return itemCount - 1
	}
	return ix
}

// VirtualGridState stores layout and scroll state for a VirtualGrid.
// Copies share state; create one with NewVirtualGridState and call Release in Drop.
type VirtualGridState struct {
	inner *virtualGridInner
}

// NewVirtualGridState constructs a VirtualGridState backed by a gpui.ListState.
func NewVirtualGridState(itemCount int, minColumnWidth gpui.Pixels, gap gpui.Pixels) VirtualGridState {
	if itemCount < 0 {
		itemCount = 0
	}
	if gap < 0 {
		gap = 0
	}
	return VirtualGridState{
		inner: &virtualGridInner{
			list:           gpui.NewListState(itemCount, gpui.ListAlignmentTop, defaultVirtualGridOverdraw),
			columns:        1,
			itemCount:      itemCount,
			minColumnWidth: minColumnWidth,
			gap:            gap,
		},
	}
}

// WithEstimatedRowHeight provides an estimated row height function to the backing gpui.ListState
// so scrollbars have an accurate thumb size before offscreen rows are measured.
func (s VirtualGridState) WithEstimatedRowHeight(fn func(row int) gpui.Pixels) VirtualGridState {
	if s.inner != nil {
		s.inner.list = s.inner.list.WithEstimatedHeight(fn)
	}
	return s
}

// Release forwards cleanup to the backing gpui.ListState. It is safe on a zero VirtualGridState.
func (s VirtualGridState) Release() {
	if s.inner == nil {
		return
	}
	s.inner.list.Release()
}

// DropElementState forwards cleanup to the backing gpui.ListState when evicted from element state.
func (s VirtualGridState) DropElementState() {
	s.Release()
}

// ListState returns the backing gpui.ListState, for example to attach a Scrollbar via ScrollableList.
func (s VirtualGridState) ListState() gpui.ListState {
	if s.inner == nil {
		return gpui.ListState{}
	}
	return s.inner.list
}

// Columns returns the current responsive column count (at least 1).
func (s VirtualGridState) Columns() int {
	if s.inner == nil || s.inner.columns < 1 {
		return 1
	}
	return s.inner.columns
}

// ActiveItem returns the active cell index, clamped to [0, itemCount-1] (or 0 when empty).
func (s VirtualGridState) ActiveItem() int {
	if s.inner == nil {
		return 0
	}
	return clampVirtualGridIndex(s.inner.activeIndex, s.inner.itemCount)
}

// SetActiveItem sets the active cell index, clamped to [0, itemCount-1].
func (s VirtualGridState) SetActiveItem(ix int) {
	if s.inner == nil {
		return
	}
	s.inner.activeIndex = clampVirtualGridIndex(ix, s.inner.itemCount)
}

func virtualGridPageRows(inner *virtualGridInner, curRow int) int {
	viewportH := inner.list.ViewportBounds().Size.Height
	if viewportH <= 0 {
		return 1
	}
	rowBounds, ok := inner.list.BoundsForItem(curRow)
	if !ok || rowBounds.Size.Height <= 0 {
		rowBounds, ok = inner.list.BoundsForItem(inner.list.LogicalScrollTop().ItemIx)
	}
	if !ok || rowBounds.Size.Height <= 0 {
		return 1
	}
	step := rowBounds.Size.Height + inner.gap
	if step <= 0 {
		return 1
	}
	return max(int(viewportH/step), 1)
}

// ScrollToItem scrolls the grid so the row containing item ix is positioned according to strategy.
func (s VirtualGridState) ScrollToItem(ix int, strategy gpui.ScrollStrategy) {
	if s.inner == nil || s.inner.itemCount <= 0 {
		return
	}
	if ix < 0 {
		ix = 0
	} else if ix >= s.inner.itemCount {
		ix = s.inner.itemCount - 1
	}
	cols := s.Columns()
	s.inner.list.ScrollToItem(ix/cols, strategy)
	if !s.inner.hasSized {
		s.inner.hasPending = true
		s.inner.pendingItemIx = ix
		s.inner.pendingStrategy = strategy
	}
}

// VirtualGrid builds a responsive virtualized multi-column grid backed by gpui.List.
// Only visible rows are laid out and painted.
func VirtualGrid(
	id gpui.ElementID,
	state *VirtualGridState,
	itemCount int,
	renderItem func(ix int, window *gpui.Window, cx *gpui.App) gpui.IntoElement,
) *gpui.Stateful[*gpui.Div] {
	if state == nil || state.inner == nil {
		panic("ui: zero VirtualGridState, create one with NewVirtualGridState")
	}
	inner := state.inner
	if itemCount < 0 {
		itemCount = 0
	}
	inner.itemCount = itemCount
	inner.activeIndex = clampVirtualGridIndex(inner.activeIndex, itemCount)
	cols := max(inner.columns, 1)
	rows := VirtualGridRowCount(itemCount, cols)
	inner.list.SyncCount(rows)

	gap := inner.gap
	list := gpui.NewList(inner.list, func(row int, window *gpui.Window, cx *gpui.App) gpui.AnyElement {
		curCols := max(inner.columns, 1)
		start := row * curCols
		rowDiv := gpui.NewDiv().
			ID(gpui.ElementIDNamedUsize("row", row)).
			Role(a11y.RoleRow).
			AriaRowIndex(row).
			WFull().
			Flex().
			FlexRow().
			Gap(gap)
		for col := range curCols {
			ix := start + col
			if ix >= itemCount {
				rowDiv = rowDiv.Child(gpui.NewDiv().Flex1().MinW(gpui.Px(0)))
				continue
			}
			cell := gpui.NewDiv().
				ID(gpui.ElementIDNamedUsize("cell", ix)).
				Role(a11y.RoleGridCell).
				AriaRowIndex(row).
				AriaColumnIndex(col).
				Flex1().
				MinW(gpui.Px(0))
			if ix == inner.activeIndex {
				cell = cell.AriaActiveDescendant()
			}
			if renderItem != nil {
				if el := renderItem(ix, window, cx); el != nil {
					cell = cell.Child(el)
				}
			}
			rowDiv = rowDiv.Child(cell)
		}
		return rowDiv.IntoAnyElement()
	}).SizeFull().Gap(gap)

	gridState := *state
	return gpui.NewDiv().
		ID(id).
		Role(a11y.RoleGrid).
		AriaRowCount(rows).
		AriaColumnCount(cols).
		Focusable().
		TabStop(true).
		SizeFull().
		OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
			if ev.Keystroke.Modifiers.Modified() || inner.itemCount <= 0 {
				return
			}
			count := inner.itemCount
			cur := clampVirtualGridIndex(inner.activeIndex, count)
			curCols := max(inner.columns, 1)
			curRow := cur / curCols
			curCol := cur % curCols
			lastRow := (count - 1) / curCols

			var next int
			switch ev.Keystroke.Key {
			case "left":
				next = max(cur-1, 0)
			case "right":
				next = min(cur+1, count-1)
			case "up":
				if cur >= curCols {
					next = cur - curCols
				} else {
					next = cur
				}
			case "down":
				if curRow < lastRow {
					next = min(cur+curCols, count-1)
				} else {
					next = cur
				}
			case "home":
				next = 0
			case "end":
				next = count - 1
			case "pageup":
				targetRow := max(curRow-virtualGridPageRows(inner, curRow), 0)
				next = clampVirtualGridIndex(targetRow*curCols+curCol, count)
			case "pagedown":
				targetRow := min(curRow+virtualGridPageRows(inner, curRow), lastRow)
				next = clampVirtualGridIndex(targetRow*curCols+curCol, count)
			default:
				return
			}

			inner.activeIndex = next
			gridState.ScrollToItem(next, gpui.ScrollStrategyNearest)
			cx.StopPropagation()
			window.Refresh()
		}).
		OnSizeChanged(func(size gpui.Size[gpui.Pixels], window *gpui.Window, cx *gpui.App) {
			newCols := VirtualGridColumns(size.Width, inner.minColumnWidth, inner.gap)
			changed := newCols != inner.columns
			firstPending := !inner.hasSized && inner.hasPending
			inner.hasSized = true
			if changed {
				inner.columns = newCols
				inner.list.SyncCount(VirtualGridRowCount(inner.itemCount, newCols))
				inner.list.Remeasure()
			}
			if inner.hasPending {
				ix := inner.pendingItemIx
				if ix >= inner.itemCount {
					ix = max(inner.itemCount-1, 0)
				}
				inner.list.ScrollToItem(ix/newCols, inner.pendingStrategy)
				inner.hasPending = false
			}
			if changed || firstPending {
				window.Defer(cx, func(window *gpui.Window, _ *gpui.App) {
					window.Refresh()
				})
			}
		}).
		Child(list)
}
