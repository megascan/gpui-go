package lists

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestTable_RendersOnlyVisibleRows(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		table, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Table]) *Table {
			return NewTable(10_000)
		})
		defer table.Release()

		visible := table.ReadWith(vcx, func(t *Table, _ *gpui.App) gpui.Range { return t.lastVisible })
		if visible.End == 0 || visible.End-visible.Start >= 10_000 {
			t.Fatalf("visible range = %+v, want a small window of rows", visible)
		}
	})
}

func TestLog_Append(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		log, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Log]) *Log {
			return NewLog()
		})
		defer log.Release()

		for ix := range 100 {
			log.Update(vcx, func(l *Log, cx *gpui.Context[Log]) {
				l.Append("line", cx)
			})
			if ix%10 == 0 {
				vcx.RunUntilParked()
			}
		}
		vcx.RunUntilParked()

		got := log.ReadWith(vcx, func(l *Log, _ *gpui.App) int { return l.state.ItemCount() })
		if got != 100 {
			t.Fatalf("items = %d, want 100", got)
		}
	})
}

func TestMenu_PinsHeader(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		menu, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Menu]) *Menu {
			return NewMenu()
		})
		defer menu.Release()
		vcx.RunUntilParked()

		menu.Update(vcx, func(m *Menu, cx *gpui.Context[Menu]) {
			m.sticky.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(-80)))
			cx.Notify()
		})
		vcx.RunUntilParked()

		vcx.Update(func(_ *gpui.Window, cx *gpui.App) {
			pin, ok := menu.Read(cx).sticky.Pinned()
			if !ok || pin.Section != 0 {
				t.Fatalf("pinned = (%+v, %v), want section 0 pinned", pin, ok)
			}
		})
	})
}

func TestFeed_ListStateMethodsAndFocusReveal(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		feed, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[Feed]) *Feed {
			return NewFeed(8, cx)
		})
		defer feed.Release()
		vcx.RunUntilParked()

		feed.Update(vcx, func(f *Feed, cx *gpui.Context[Feed]) {
			f.Resize(10, cx)
		})
		vcx.RunUntilParked()
		if got := feed.ReadWith(vcx, func(f *Feed, _ *gpui.App) int { return f.state.ItemCount() }); got != 10 {
			t.Fatalf("after SyncCount(10), ItemCount = %d, want 10", got)
		}

		feed.Update(vcx, func(f *Feed, cx *gpui.Context[Feed]) {
			f.JumpTo(5, gpui.ScrollStrategyTop, cx)
		})
		vcx.RunUntilParked()
		if top := feed.ReadWith(vcx, func(f *Feed, _ *gpui.App) gpui.ListOffset { return f.state.LogicalScrollTop() }); top.ItemIx != 5 {
			t.Fatalf("after ScrollToItem(5, Top), top item = %d, want 5", top.ItemIx)
		}

		feed.Update(vcx, func(f *Feed, cx *gpui.Context[Feed]) {
			f.JumpToWithInset(2, gpui.ScrollStrategyTop, gpui.Px(10), cx)
		})
		vcx.RunUntilParked()
		if top := feed.ReadWith(vcx, func(f *Feed, _ *gpui.App) gpui.ListOffset { return f.state.LogicalScrollTop() }); top.ItemIx > 2 {
			t.Fatalf("after ScrollToItemWithOffset(2, Top, 10), top item = %d, want <= 2", top.ItemIx)
		}

		feed.Update(vcx, func(f *Feed, cx *gpui.Context[Feed]) {
			f.JumpTo(0, gpui.ScrollStrategyTop, cx)
		})
		vcx.RunUntilParked()

		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Focus(feed.Read(cx).handles[2], cx)
			window.ScrollIntoView(feed.Read(cx).handles[2])
		})
		vcx.RunUntilParked()

		scrollTop := func() gpui.Pixels {
			return vcx.UpdateR(func(_ *gpui.Window, cx *gpui.App) gpui.Pixels {
				return -feed.Read(cx).state.ScrollPxOffsetForScrollbar().Y
			})
		}
		if got := scrollTop(); got != gpui.Px(20) {
			t.Fatalf("ScrollIntoView on clipped item 2 scrolled to %v, want 20px", got)
		}

		vcx.SimulateKeystrokes("shift-tab")
		vcx.SimulateKeystrokes("shift-tab")
		if got := scrollTop(); got != gpui.Px(0) {
			t.Fatalf("shift-tab back to item 0 scrolled to %v, want 0px", got)
		}
	})
}
