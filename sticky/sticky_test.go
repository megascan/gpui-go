package sticky

import (
	"fmt"
	"slices"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

func TestCompute(t *testing.T) {
	headers := []Span{{Top: 0, Height: 20}, {Top: 100, Height: 30}, {Top: 180, Height: 20}}
	cases := []struct {
		scroll  gpui.Pixels
		ok      bool
		section int
		y       gpui.Pixels
	}{
		{0, false, 0, 0},
		{10, true, 0, 0},
		{70, true, 0, 0},
		{85, true, 0, -5},
		{99, true, 0, -19},
		{100, false, 0, 0},
		{120, true, 1, 0},
		{165, true, 1, -15},
		{185, true, 2, 0},
		{1000, true, 2, 0},
	}
	for _, c := range cases {
		pin, ok := Compute(headers, c.scroll)
		if ok != c.ok || (ok && (pin.Section != c.section || pin.Y != c.y)) {
			t.Errorf("scroll %v: got %+v %v, want section %d y %v ok %v", c.scroll, pin, ok, c.section, c.y, c.ok)
		}
	}
	if _, ok := Compute(nil, 50); ok {
		t.Error("no headers pinned something")
	}
}

type host struct {
	handle  Handle
	clicks  []string
	focus   []gpui.FocusHandle
	focusIx int
}

func (v *host) Render(_ *gpui.Window, cx *gpui.Context[host]) gpui.IntoElement {
	weak := cx.WeakEntity()
	var sections []Section
	k := 0
	for s := range 3 {
		var rows []gpui.IntoElement
		for r := range 4 {
			rows = append(rows, gpui.NewDiv().ID(fmt.Sprintf("row-%d-%d", s, r)).H(gpui.Px(float32(30+10*r))).TrackFocus(v.focus[k]))
			k++
		}
		sections = append(sections, Section{
			Header: func(pinned bool) gpui.IntoElement {
				return gpui.NewDiv().ID(fmt.Sprintf("h%d", s)).H(gpui.Px(24)).
					OnClick(func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
						_ = weak.Update(cx, func(v *host, _ *gpui.Context[host]) {
							v.clicks = append(v.clicks, fmt.Sprintf("%d:%v", s, pinned))
						})
					})
			},
			Rows: rows,
		})
	}
	return gpui.NewDiv().SizeFull().Child(New(v.handle, Options{ID: gpui.ElementIDName("menu"), Sections: sections}).W(gpui.Px(200)).H(gpui.Px(100)))
}

func TestSticky_PinsPushesAndClicks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[host]) *host {
			v := &host{handle: NewHandle()}
			for range 12 {
				v.focus = append(v.focus, cx.FocusHandle())
			}
			return v
		})
		cx.RunUntilParked()
		h := func() *host {
			var out *host
			cx.Update(func(_ *gpui.Window, cx *gpui.App) { out = view.Read(cx) })
			return out
		}
		v := h()
		defer func() {
			for _, f := range v.focus {
				f.Release()
			}
			view.Release()
		}()
		scrollTo := func(y float32) {
			cx.Update(func(window *gpui.Window, _ *gpui.App) {
				v.handle.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(-y)))
				window.Refresh()
			})
			cx.RunUntilParked()
		}
		if _, ok := h().handle.Pinned(); ok {
			t.Fatal("pinned at top")
		}
		scrollTo(50)
		pin, ok := h().handle.Pinned()
		if !ok || pin.Section != 0 || pin.Y != 0 {
			t.Fatalf("scroll 50: %+v %v", pin, ok)
		}
		vp := h().handle.Scroll().Bounds()
		cx.SimulateClick(gpui.NewPoint(vp.Left()+10, vp.Top()+5), gpui.Modifiers{})
		if got := h().clicks; len(got) != 1 || got[0] != "0:true" {
			t.Fatalf("clicks %v", got)
		}
		section1 := float32(24 + 30 + 40 + 50 + 60)
		scrollTo(section1 - 10)
		pin, ok = h().handle.Pinned()
		if !ok || pin.Section != 0 || pin.Y != -14 {
			t.Fatalf("push: %+v %v", pin, ok)
		}
		scrollTo(section1 + 5)
		pin, ok = h().handle.Pinned()
		if !ok || pin.Section != 1 || pin.Y != 0 {
			t.Fatalf("section 1: %+v %v", pin, ok)
		}
		scrollTo(400)
		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ScrollIntoView(v.focus[4])
			window.Refresh()
		})
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()
		vp = h().handle.Scroll().Bounds()
		row, ok := h().handle.Scroll().BoundsForItem(h().handle.s.headerIx[1] + 1)
		if !ok {
			t.Fatal("no row bounds")
		}
		top := row.Top() + h().handle.Scroll().Offset().Y - vp.Top()
		if top < 24 {
			t.Fatalf("revealed row top %v is under the pinned header", top)
		}
	})
}

type a11yStickyHost struct {
	handle      Handle
	headerFocus []gpui.FocusHandle
	rowFocus    []gpui.FocusHandle
	clicks      []string
}

func (v *a11yStickyHost) Render(_ *gpui.Window, cx *gpui.Context[a11yStickyHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	var sections []Section
	k := 0
	for s := range 3 {
		var rows []gpui.IntoElement
		for r := range 4 {
			rowIdx := k
			rows = append(rows, gpui.NewDiv().
				ID(fmt.Sprintf("row-%d-%d", s, r)).
				H(gpui.Px(30)).
				Role(a11y.RoleListItem).
				TrackFocus(v.rowFocus[rowIdx]).
				OnClick(func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
					_ = weak.Update(cx, func(v *a11yStickyHost, _ *gpui.Context[a11yStickyHost]) {
						v.clicks = append(v.clicks, fmt.Sprintf("row-%d", rowIdx))
					})
				}))
			k++
		}
		secIdx := s
		sections = append(sections, Section{
			Header: func(pinned bool) gpui.IntoElement {
				return gpui.NewDiv().
					ID(fmt.Sprintf("header-%d", secIdx)).
					H(gpui.Px(24)).
					Role(a11y.RoleHeading).
					AriaLabel(gpui.SharedString(fmt.Sprintf("Section %d", secIdx))).
					TrackFocus(v.headerFocus[secIdx]).
					OnClick(func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
						_ = weak.Update(cx, func(v *a11yStickyHost, _ *gpui.Context[a11yStickyHost]) {
							v.clicks = append(v.clicks, fmt.Sprintf("header-%d:%v", secIdx, pinned))
						})
					})
			},
			Rows: rows,
		})
	}
	return gpui.NewDiv().SizeFull().Child(New(v.handle, Options{
		ID:       gpui.ElementIDName("a11y-sticky"),
		Sections: sections,
	}).W(gpui.Px(200)).H(gpui.Px(100)))
}

func TestSticky_PinnedOverlayIsPresentationOnly(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[a11yStickyHost]) *a11yStickyHost {
			v := &a11yStickyHost{handle: NewHandle()}
			for range 3 {
				v.headerFocus = append(v.headerFocus, cx.FocusHandle().WithTabStop(true))
			}
			for range 12 {
				v.rowFocus = append(v.rowFocus, cx.FocusHandle().WithTabStop(true))
			}
			return v
		})
		cx.RunUntilParked()
		read := func() *a11yStickyHost {
			var out *a11yStickyHost
			cx.Update(func(_ *gpui.Window, cx *gpui.App) { out = view.Read(cx) })
			return out
		}
		v := read()
		defer func() {
			for _, f := range v.headerFocus {
				f.Release()
			}
			for _, f := range v.rowFocus {
				f.Release()
			}
			view.Release()
		}()

		cx.ActivateA11y()
		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.ActivateWindow()
			v.handle.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(-50)))
			window.Refresh()
		})
		cx.RunUntilParked()

		pin, ok := read().handle.Pinned()
		if !ok || pin.Section != 0 {
			t.Fatalf("expected section 0 to be pinned, got %+v %v", pin, ok)
		}

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		counts := map[string]int{}
		nodeIDs := map[string]a11y.NodeID{}
		for _, entry := range update.Nodes {
			if entry.Node.Role() == a11y.RoleHeading {
				if label, ok := entry.Node.Label(); ok {
					counts[label]++
					nodeIDs[label] = entry.ID
				}
			}
		}
		for s := range 3 {
			label := fmt.Sprintf("Section %d", s)
			if counts[label] != 1 {
				t.Fatalf("a11y tree count for %q = %d, want 1", label, counts[label])
			}
		}

		if !gpuiutil.DebugAssertions {
			t.Log("gpuiutil.DebugAssertions is disabled in this build")
		}
		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			v.headerFocus[0].Focus(window, cx)
			window.Refresh()
		})
		cx.RunUntilParked()

		update, ok = cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update after focusing pinned header")
		}
		if update.Focus != nodeIDs["Section 0"] {
			t.Fatalf("a11y focus = %v, want %v (Section 0)", update.Focus, nodeIDs["Section 0"])
		}

		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			v.handle.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(-50)))
			window.Blur(cx)
			window.Refresh()
		})
		cx.RunUntilParked()

		if pin, ok := read().handle.Pinned(); !ok || pin.Section != 0 {
			t.Fatalf("expected section 0 to remain pinned, got %+v %v", pin, ok)
		}

		focusedLabel := func() string {
			var out string
			cx.Update(func(window *gpui.Window, _ *gpui.App) {
				for i, f := range v.headerFocus {
					if f.IsFocused(window) {
						out = fmt.Sprintf("h%d", i)
						return
					}
				}
				for i, f := range v.rowFocus {
					if f.IsFocused(window) {
						out = fmt.Sprintf("r%d", i)
						return
					}
				}
			})
			return out
		}

		wantOrder := []string{
			"h0", "r0", "r1", "r2", "r3",
			"h1", "r4", "r5", "r6", "r7",
			"h2", "r8", "r9", "r10", "r11",
			"h0",
		}
		var gotOrder []string
		for range len(wantOrder) {
			cx.Update(func(window *gpui.Window, cx *gpui.App) {
				window.FocusNext(cx)
			})
			cx.RunUntilParked()
			gotOrder = append(gotOrder, focusedLabel())
		}
		if !slices.Equal(gotOrder, wantOrder) {
			t.Fatalf("tab order = %v, want %v", gotOrder, wantOrder)
		}

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			v.handle.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(-50)))
			window.Refresh()
		})
		cx.RunUntilParked()
		vp := read().handle.Scroll().Bounds()
		cx.SimulateClick(gpui.NewPoint(vp.Left()+10, vp.Top()+5), gpui.Modifiers{})
		if got := read().clicks; len(got) != 1 || got[0] != "header-0:true" {
			t.Fatalf("clicks = %v, want [header-0:true]", got)
		}
	})
}
