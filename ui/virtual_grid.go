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

func clampVirtualGridIndex(ix, itemCount int) int {
	if itemCount <= 0 || ix < 0 {
		return 0
	}
	if ix >= itemCount {
		return itemCount - 1
	}
	return ix
}

type virtualGridInner struct {
	list            gpui.ListState
	columns         int
	itemCount       int
	activeItem      int
	minColumnWidth  gpui.Pixels
	gap             gpui.Pixels
	lastRowHeight   gpui.Pixels
	focusHandle     gpui.FocusHandle
	ownsFocusHandle bool
	hasSized        bool
	hasPending      bool
	pendingItemIx   int
	pendingStrategy gpui.ScrollStrategy
}

// VirtualGridState stores layout, focus, active item, and scroll state for a VirtualGrid.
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

// Release forwards cleanup to the backing gpui.ListState and releases any state-owned
// FocusHandle. It is idempotent and safe on a zero VirtualGridState.
func (s VirtualGridState) Release() {
	if s.inner == nil {
		return
	}
	if s.inner.ownsFocusHandle {
		s.inner.focusHandle.Release()
		s.inner.focusHandle = gpui.FocusHandle{}
		s.inner.ownsFocusHandle = false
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

// ActiveItem returns the current 0-based active item index, clamped to the current item count.
func (s VirtualGridState) ActiveItem() int {
	if s.inner == nil {
		return 0
	}
	return clampVirtualGridIndex(s.inner.activeItem, s.inner.itemCount)
}

// SetActiveItem sets the 0-based active item index, clamped to the current item count.
func (s VirtualGridState) SetActiveItem(ix int) {
	if s.inner == nil {
		return
	}
	s.inner.activeItem = clampVirtualGridIndex(ix, s.inner.itemCount)
}

// Focus focuses the grid's state-owned FocusHandle, lazily allocating one if needed.
func (s VirtualGridState) Focus(window *gpui.Window, cx *gpui.App) {
	if s.inner == nil || window == nil || cx == nil {
		return
	}
	if !s.inner.ownsFocusHandle {
		s.inner.focusHandle = cx.FocusHandle()
		s.inner.ownsFocusHandle = true
	}
	window.Focus(s.inner.focusHandle, cx)
}

// IsFocused reports whether the grid's state-owned FocusHandle currently holds focus.
func (s VirtualGridState) IsFocused(window *gpui.Window) bool {
	if s.inner == nil || window == nil || !s.inner.ownsFocusHandle {
		return false
	}
	return s.inner.focusHandle.IsFocused(window)
}

// ScrollToItem scrolls the grid so the row containing item ix is positioned according to strategy.
func (s VirtualGridState) ScrollToItem(ix int, strategy gpui.ScrollStrategy) {
	if s.inner == nil || s.inner.itemCount <= 0 {
		return
	}
	ix = clampVirtualGridIndex(ix, s.inner.itemCount)
	cols := s.Columns()
	s.inner.list.ScrollToItem(ix/cols, strategy)
	if !s.inner.hasSized {
		s.inner.hasPending = true
		s.inner.pendingItemIx = ix
		s.inner.pendingStrategy = strategy
	}
}

// VirtualGridContainerState is passed to VirtualGridStyle.Container.
type VirtualGridContainerState struct {
	Focused bool
	// FocusVisible is true when Focused follows keyboard input.
	FocusVisible bool
	Columns      int
	Rows         int
	ActiveItem   int
}

// VirtualGridCellState is passed to VirtualGridStyle.Cell.
type VirtualGridCellState struct {
	Index  int
	Row    int
	Column int
	Active bool
	// Focused is true when the grid container is focused and this cell is the active item.
	Focused bool
	// FocusVisible is true when Focused follows keyboard input.
	FocusVisible bool
}

// VirtualGridStyle configures how VirtualGridWithOptions styles its container and populated cells.
type VirtualGridStyle struct {
	// Container styles the outer grid element after its focus, keyboard, and ARIA setup.
	Container func(*gpui.Stateful[*gpui.Div], VirtualGridContainerState) *gpui.Stateful[*gpui.Div]
	// Cell styles each populated grid cell after its interaction and ARIA setup.
	Cell func(*gpui.Stateful[*gpui.Div], VirtualGridCellState) *gpui.Stateful[*gpui.Div]
}

// VirtualGridOptions configure accessibility, focus, callbacks, and styling for VirtualGridWithOptions.
type VirtualGridOptions struct {
	AriaLabel      string
	FocusHandle    *gpui.FocusHandle
	TabIndex       gpui.Option[int]
	OnActivate     func(ix int, window *gpui.Window, cx *gpui.App)
	OnActiveChange func(ix int, window *gpui.Window, cx *gpui.App)
	Style          VirtualGridStyle
}

func virtualGridResolveFocusHandle(optsHandle *gpui.FocusHandle, inner *virtualGridInner, cx *gpui.App) *gpui.FocusHandle {
	if optsHandle != nil {
		return optsHandle
	}
	if !inner.ownsFocusHandle && cx != nil {
		inner.focusHandle = cx.FocusHandle()
		inner.ownsFocusHandle = true
	}
	if inner.ownsFocusHandle {
		return &inner.focusHandle
	}
	return nil
}

func virtualGridIsFocused(optsHandle *gpui.FocusHandle, inner *virtualGridInner, window *gpui.Window) bool {
	if window == nil {
		return false
	}
	if optsHandle != nil {
		return optsHandle.IsFocused(window)
	}
	if inner.ownsFocusHandle {
		return inner.focusHandle.IsFocused(window)
	}
	return false
}

func virtualGridFocusContainer(optsHandle *gpui.FocusHandle, inner *virtualGridInner, window *gpui.Window, cx *gpui.App) {
	if window == nil || cx == nil {
		return
	}
	h := virtualGridResolveFocusHandle(optsHandle, inner, cx)
	if h != nil {
		window.Focus(*h, cx)
	}
}

func virtualGridPageRows(inner *virtualGridInner, curRow int) int {
	vpHeight := inner.list.ViewportBounds().Size.Height
	if vpHeight <= 0 {
		return 1
	}
	var rowHeight gpui.Pixels
	if bounds, ok := inner.list.BoundsForItem(curRow); ok && bounds.Size.Height > 0 {
		rowHeight = bounds.Size.Height
	} else if bounds, ok := inner.list.BoundsForItem(inner.list.LogicalScrollTop().ItemIx); ok && bounds.Size.Height > 0 {
		rowHeight = bounds.Size.Height
	} else {
		rowHeight = inner.lastRowHeight
	}
	if rowHeight <= 0 {
		return 1
	}
	inner.lastRowHeight = rowHeight
	gap := max(inner.gap, gpui.Pixels(0))
	rows := int(math.Floor(float64((vpHeight + gap) / (rowHeight + gap))))
	if rows < 1 {
		return 1
	}
	return rows
}

// VirtualGrid builds a responsive virtualized multi-column grid backed by gpui.List.
// Only visible rows are laid out and painted. Default ARIA grid semantics and 2D keyboard
// navigation are enabled.
func VirtualGrid(
	id gpui.ElementID,
	state *VirtualGridState,
	itemCount int,
	renderItem func(ix int, window *gpui.Window, cx *gpui.App) gpui.IntoElement,
) *gpui.Stateful[*gpui.Div] {
	return VirtualGridWithOptions(id, state, itemCount, renderItem, VirtualGridOptions{}, nil, nil)
}

// VirtualGridWithOptions builds a responsive virtualized multi-column grid with configurable
// ARIA metadata, focus handling, activation/selection callbacks, and styling hooks.
func VirtualGridWithOptions(
	id gpui.ElementID,
	state *VirtualGridState,
	itemCount int,
	renderItem func(ix int, window *gpui.Window, cx *gpui.App) gpui.IntoElement,
	opts VirtualGridOptions,
	window *gpui.Window,
	cx *gpui.App,
) *gpui.Stateful[*gpui.Div] {
	if state == nil || state.inner == nil {
		panic("ui: zero VirtualGridState, create one with NewVirtualGridState")
	}
	inner := state.inner
	if itemCount < 0 {
		itemCount = 0
	}
	inner.itemCount = itemCount
	inner.activeItem = clampVirtualGridIndex(inner.activeItem, itemCount)

	cols := max(inner.columns, 1)
	rows := VirtualGridRowCount(itemCount, cols)
	inner.list.SyncCount(rows)

	activeHandle := virtualGridResolveFocusHandle(opts.FocusHandle, inner, cx)

	setActive := func(ix int, window *gpui.Window, cx *gpui.App) {
		if inner.itemCount <= 0 {
			return
		}
		next := clampVirtualGridIndex(ix, inner.itemCount)
		prev := inner.activeItem
		inner.activeItem = next
		if next != prev && opts.OnActiveChange != nil {
			opts.OnActiveChange(next, window, cx)
		}
	}

	gap := inner.gap
	list := gpui.NewList(inner.list, func(row int, window *gpui.Window, cx *gpui.App) gpui.AnyElement {
		curCols := max(inner.columns, 1)
		start := row * curCols
		activeItem := clampVirtualGridIndex(inner.activeItem, inner.itemCount)
		gridFocused := virtualGridIsFocused(opts.FocusHandle, inner, window)
		gridFocusVisible := gridFocused && window != nil && window.LastInputWasKeyboard()

		rowDiv := gpui.NewDiv().
			ID(gpui.ElementIDNamedUsize("virtual-grid-row", row)).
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

			isActive := ix == activeItem
			cell := gpui.NewDiv().
				ID(gpui.ElementIDNamedUsize("virtual-grid-cell", ix)).
				Flex1().
				MinW(gpui.Px(0)).
				Role(a11y.RoleGridCell).
				AriaRowIndex(row).
				AriaColumnIndex(col)
			if isActive {
				cell = cell.AriaActiveDescendant()
			}

			cellIx := ix
			cell = cell.
				OnClick(func(ev *gpui.ClickEvent, window *gpui.Window, cx *gpui.App) {
					if ev.Kind == gpui.ClickEventKindKeyboard {
						return
					}
					setActive(cellIx, window, cx)
					virtualGridFocusContainer(opts.FocusHandle, inner, window, cx)
					window.Refresh()
				}).
				OnA11yAction(a11y.ActionFocus, func(_ a11y.ActionData, window *gpui.Window, cx *gpui.App) {
					setActive(cellIx, window, cx)
					virtualGridFocusContainer(opts.FocusHandle, inner, window, cx)
					window.Refresh()
				}).
				OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, window *gpui.Window, cx *gpui.App) {
					setActive(cellIx, window, cx)
					virtualGridFocusContainer(opts.FocusHandle, inner, window, cx)
					if opts.OnActivate != nil {
						opts.OnActivate(cellIx, window, cx)
					}
					window.Refresh()
				})

			if renderItem != nil {
				if el := renderItem(ix, window, cx); el != nil {
					cell = cell.Child(el)
				}
			}
			if opts.Style.Cell != nil {
				cell = opts.Style.Cell(cell, VirtualGridCellState{
					Index:        ix,
					Row:          row,
					Column:       col,
					Active:       isActive,
					Focused:      gridFocused && isActive,
					FocusVisible: gridFocusVisible && isActive,
				})
			}
			rowDiv = rowDiv.Child(cell)
		}
		return rowDiv.IntoAnyElement()
	}).SizeFull().Gap(gap)

	el := gpui.NewDiv().
		ID(id).
		Role(a11y.RoleGrid).
		AriaRowCount(rows).
		AriaColumnCount(cols).
		SizeFull()
	if opts.AriaLabel != "" {
		el = el.AriaLabel(gpui.SharedString(opts.AriaLabel))
	}

	var focused, focusVisible bool
	el, focused, focusVisible = applyFocus(el, id, activeHandle, opts.TabIndex, false, window, cx)

	stateCopy := *state
	el = el.
		OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
			count := inner.itemCount
			if count <= 0 {
				return
			}
			curCols := max(inner.columns, 1)
			cur := clampVirtualGridIndex(inner.activeItem, count)
			curRow := cur / curCols
			curCol := cur % curCols
			lastRow := VirtualGridRowCount(count, curCols) - 1
			mods := ev.Keystroke.Modifiers
			ctrlOnly := mods.Control && !mods.Alt && !mods.Shift && !mods.Platform && !mods.Function
			noMods := !mods.Modified()

			next := cur
			handled := false

			switch ev.Keystroke.Key {
			case "left":
				if noMods {
					next = max(cur-1, 0)
					handled = true
				}
			case "right":
				if noMods {
					next = min(cur+1, count-1)
					handled = true
				}
			case "up":
				if noMods {
					if curRow > 0 {
						next = cur - curCols
					}
					handled = true
				}
			case "down":
				if noMods {
					if curRow < lastRow {
						next = min(cur+curCols, count-1)
					}
					handled = true
				}
			case "home":
				if ctrlOnly {
					next = 0
					handled = true
				} else if noMods {
					next = curRow * curCols
					handled = true
				}
			case "end":
				if ctrlOnly {
					next = count - 1
					handled = true
				} else if noMods {
					next = min(curRow*curCols+curCols-1, count-1)
					handled = true
				}
			case "pageup":
				if noMods {
					pageRows := virtualGridPageRows(inner, curRow)
					targetRow := max(curRow-pageRows, 0)
					next = targetRow*curCols + curCol
					handled = true
				}
			case "pagedown":
				if noMods {
					pageRows := virtualGridPageRows(inner, curRow)
					targetRow := min(curRow+pageRows, lastRow)
					next = min(targetRow*curCols+curCol, count-1)
					handled = true
				}
			case "enter", "space":
				if noMods && opts.OnActivate != nil {
					cx.StopPropagation()
					opts.OnActivate(cur, window, cx)
				}
				return
			}

			if !handled {
				return
			}
			cx.StopPropagation()
			setActive(next, window, cx)
			stateCopy.ScrollToItem(next, gpui.ScrollStrategyNearest)
			window.Refresh()
		}).
		OnSizeChanged(func(size gpui.Size[gpui.Pixels], window *gpui.Window, cx *gpui.App) {
			newCols := VirtualGridColumns(size.Width, inner.minColumnWidth, inner.gap)
			changed := newCols != inner.columns
			firstPending := !inner.hasSized && inner.hasPending
			inner.hasSized = true

			focusInit := false
			if opts.FocusHandle == nil && !inner.ownsFocusHandle {
				inner.focusHandle = cx.FocusHandle()
				inner.ownsFocusHandle = true
				focusInit = true
			}

			if changed {
				inner.columns = newCols
				inner.list.SyncCount(VirtualGridRowCount(inner.itemCount, newCols))
				inner.list.Remeasure()
			}
			if inner.hasPending {
				ix := clampVirtualGridIndex(inner.pendingItemIx, inner.itemCount)
				inner.list.ScrollToItem(ix/newCols, inner.pendingStrategy)
				inner.hasPending = false
			} else if changed && inner.itemCount > 0 && virtualGridIsFocused(opts.FocusHandle, inner, window) {
				ix := clampVirtualGridIndex(inner.activeItem, inner.itemCount)
				inner.list.ScrollToItem(ix/newCols, gpui.ScrollStrategyNearest)
			}
			if changed || firstPending || focusInit {
				window.Defer(cx, func(window *gpui.Window, _ *gpui.App) {
					window.Refresh()
				})
			}
		}).
		Child(list)

	if opts.Style.Container != nil {
		el = opts.Style.Container(el, VirtualGridContainerState{
			Focused:      focused,
			FocusVisible: focusVisible,
			Columns:      cols,
			Rows:         rows,
			ActiveItem:   inner.activeItem,
		})
	}
	return el
}
