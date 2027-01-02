// Package lists holds the snippets of docs/guide/lists-and-scrolling.md.
package lists

import (
	"fmt"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/sticky"
)

func weakProcessor[T, E, R any](cx *gpui.Context[T], f func(this *T, event E, window *gpui.Window, cx *gpui.Context[T]) R) func(event E, window *gpui.Window, cx *gpui.App) R {
	view := cx.WeakEntity()
	return func(event E, window *gpui.Window, cx *gpui.App) R {
		result, _ := view.UpdateR(cx, func(this *T, cx *gpui.Context[T]) R {
			return f(this, event, window, cx)
		})
		return result
	}
}

// Table shows many rows of the same height.
type Table struct {
	rows         []string
	scrollHandle gpui.UniformListScrollHandle
	lastVisible  gpui.Range
}

// NewTable creates a table with count rows.
func NewTable(count int) *Table {
	rows := make([]string, count)
	for ix := range rows {
		rows[ix] = fmt.Sprintf("Row %d", ix)
	}
	return &Table{rows: rows, scrollHandle: gpui.NewUniformListScrollHandle()}
}

// Reveal scrolls row ix into view.
func (t *Table) Reveal(ix int, cx *gpui.Context[Table]) {
	t.scrollHandle.ScrollToItem(ix, gpui.ScrollStrategyCenter)
	cx.Notify()
}

// Render renders the view.
func (t *Table) Render(_ *gpui.Window, cx *gpui.Context[Table]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Child(
			gpui.NewUniformList(
				"rows",
				len(t.rows),
				weakProcessor(cx, func(this *Table, visible gpui.Range, _ *gpui.Window, _ *gpui.Context[Table]) []*gpui.Stateful[*gpui.Div] {
					this.lastVisible = visible
					items := make([]*gpui.Stateful[*gpui.Div], 0, visible.End-visible.Start)
					for ix := visible.Start; ix < visible.End; ix++ {
						items = append(items, gpui.NewDiv().
							ID(ix).
							H(gpui.Px(24)).
							Px2().
							ChildText(this.rows[ix]))
					}
					return items
				}),
			).
				TrackUniformListScroll(t.scrollHandle).
				HFull(),
		)
}

// Log shows lines of different heights, newest at the bottom.
type Log struct {
	lines []string
	state gpui.ListState
}

// NewLog creates an empty log.
func NewLog() *Log {
	return &Log{state: gpui.NewListState(0, gpui.ListAlignmentBottom, gpui.Px(200))}
}

// Append adds a line and keeps the view at the end.
func (l *Log) Append(line string, cx *gpui.Context[Log]) {
	n := len(l.lines)
	l.lines = append(l.lines, line)
	l.state.Splice(gpui.Range{Start: n, End: n}, 1)
	l.state.ScrollToEnd()
	cx.Notify()
}

// Render renders the view.
func (l *Log) Render(_ *gpui.Window, cx *gpui.Context[Log]) gpui.IntoElement {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		SizeFull().
		Child(
			gpui.NewList(l.state, weakProcessor(cx, func(this *Log, ix int, _ *gpui.Window, _ *gpui.Context[Log]) gpui.AnyElement {
				return gpui.NewDiv().
					P(gpui.Px(4)).
					ChildText(this.lines[ix]).
					IntoAnyElement()
			})).
				Flex1(),
		)
}

// Notes is a plain scrollable column.
type Notes struct {
	notes        []string
	scrollHandle gpui.ScrollHandle
}

// NewNotes creates the view.
func NewNotes(notes []string) *Notes {
	return &Notes{notes: notes, scrollHandle: gpui.NewScrollHandle()}
}

// ScrollToTop scrolls back to the first note.
func (n *Notes) ScrollToTop(cx *gpui.Context[Notes]) {
	n.scrollHandle.SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(0)))
	cx.Notify()
}

// Render renders the view.
func (n *Notes) Render(_ *gpui.Window, _ *gpui.Context[Notes]) gpui.IntoElement {
	column := gpui.NewDiv().
		ID("notes").
		H(gpui.Px(300)).
		OverflowYScroll().
		TrackScroll(n.scrollHandle).
		Flex().
		FlexCol().
		Gap2()
	for _, note := range n.notes {
		column = column.Child(gpui.NewDiv().P(gpui.Px(8)).ChildText(note))
	}
	return column
}

// Menu is a sectioned list with pinned section headers.
type Menu struct {
	sticky sticky.Handle
}

// NewMenu creates a Menu view with a sticky handle.
func NewMenu() *Menu {
	return &Menu{sticky: sticky.NewHandle()}
}

func menuHeader(title string) gpui.IntoElement {
	return gpui.NewDiv().H(gpui.Px(28)).Px2().Bg(gpui.Rgb(0x222222)).ChildText(title)
}

func menuRow(label string) gpui.IntoElement {
	return gpui.NewDiv().H(gpui.Px(32)).Px2().ChildText(label)
}

// Render renders the view.
func (m *Menu) Render(_ *gpui.Window, _ *gpui.Context[Menu]) gpui.IntoElement {
	sections := []sticky.Section{
		{
			Header: func(pinned bool) gpui.IntoElement { return menuHeader("Tempo") },
			Rows: []gpui.IntoElement{
				menuRow("Drift"), menuRow("Wave"), menuRow("Pulse"), menuRow("Glide"),
				menuRow("Surge"), menuRow("Swell"), menuRow("Ripple"), menuRow("Tide"),
			},
		},
		{
			Header: func(pinned bool) gpui.IntoElement { return menuHeader("Tone") },
			Rows: []gpui.IntoElement{
				menuRow("Warm"), menuRow("Bright"), menuRow("Dark"), menuRow("Crisp"),
				menuRow("Soft"), menuRow("Deep"),
			},
		},
	}
	return sticky.New(m.sticky, sticky.Options{ID: gpui.ElementIDName("menu"), Sections: sections}).
		H(gpui.Px(300))
}

// Feed is a variable-height list with height estimation, targeted scrolling, and focusable rows.
type Feed struct {
	items   []string
	handles []gpui.FocusHandle
	state   gpui.ListState
}

// NewFeed creates a feed with count focusable rows and an estimated height hint.
func NewFeed(count int, cx *gpui.Context[Feed]) *Feed {
	state := gpui.NewListState(0, gpui.ListAlignmentTop, gpui.Px(0)).
		WithEstimatedHeight(func(_ int) gpui.Pixels { return gpui.Px(40) })
	items := make([]string, count)
	handles := make([]gpui.FocusHandle, count)
	opts := make([]gpui.Option[gpui.FocusHandle], count)
	for ix := range count {
		items[ix] = fmt.Sprintf("Item %d", ix)
		handles[ix] = cx.FocusHandle().WithTabStop(true)
		opts[ix] = gpui.Some(handles[ix].Clone())
	}
	state.SpliceFocusable(gpui.Range{Start: 0, End: 0}, opts...)
	return &Feed{items: items, handles: handles, state: state}
}

// Drop releases the list state's focus handles and the view's own focus handles.
func (f *Feed) Drop(_ *gpui.App) {
	f.state.Release()
	for _, h := range f.handles {
		h.Release()
	}
}

// Resize appends or truncates items and synchronizes the list state count.
func (f *Feed) Resize(count int, cx *gpui.Context[Feed]) {
	for len(f.items) < count {
		ix := len(f.items)
		f.items = append(f.items, fmt.Sprintf("Item %d", ix))
		f.handles = append(f.handles, cx.FocusHandle().WithTabStop(true))
	}
	if count < len(f.items) {
		for _, h := range f.handles[count:] {
			h.Release()
		}
		f.items = f.items[:count]
		f.handles = f.handles[:count]
	}
	f.state.SyncCount(count)
	cx.Notify()
}

// JumpTo scrolls item ix into view using strategy.
func (f *Feed) JumpTo(ix int, strategy gpui.ScrollStrategy, cx *gpui.Context[Feed]) {
	f.state.ScrollToItem(ix, strategy)
	cx.Notify()
}

// JumpToWithInset scrolls item ix into view with a viewport edge inset.
func (f *Feed) JumpToWithInset(ix int, strategy gpui.ScrollStrategy, offset gpui.Pixels, cx *gpui.Context[Feed]) {
	f.state.ScrollToItemWithOffset(ix, strategy, offset)
	cx.Notify()
}

// Render renders the feed in a bounded viewport.
func (f *Feed) Render(_ *gpui.Window, cx *gpui.Context[Feed]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Child(
			gpui.NewList(f.state, weakProcessor(cx, func(this *Feed, ix int, _ *gpui.Window, _ *gpui.Context[Feed]) gpui.AnyElement {
				return gpui.NewDiv().
					H(gpui.Px(40)).
					WFull().
					TrackFocus(this.handles[ix]).
					ChildText(this.items[ix]).
					IntoAnyElement()
			})).
				W(gpui.Px(200)).
				H(gpui.Px(100)),
		)
}
