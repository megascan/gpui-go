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
