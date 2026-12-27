package sticky

import (
	"fmt"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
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

type a11yHost struct {
	handle Handle
}

func (v *a11yHost) Render(_ *gpui.Window, _ *gpui.Context[a11yHost]) gpui.IntoElement {
	var sections []Section
	for s := range 3 {
		var rows []gpui.IntoElement
		for r := range 4 {
			rows = append(rows, gpui.NewDiv().ID(fmt.Sprintf("r-%d-%d", s, r)).H(gpui.Px(40)))
		}
		secIdx := s
		sections = append(sections, Section{
			Header: func(_ bool) gpui.IntoElement {
				return gpui.NewDiv().
					ID(fmt.Sprintf("hdr-%d", secIdx)).
					Role(a11y.RoleButton).
					AriaLabel(gpui.SharedString(fmt.Sprintf("Section %d", secIdx))).
					Focusable().
					TabStop(true).
					H(gpui.Px(24))
			},
			Rows: rows,
		})
	}
	return gpui.NewDiv().SizeFull().Child(New(v.handle, Options{ID: gpui.ElementIDName("menu"), Sections: sections}).W(gpui.Px(200)).H(gpui.Px(100)))
}

func TestSticky_NoDuplicateHeaderA11yAndFrame1Padding(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[a11yHost]) *a11yHost {
			return &a11yHost{handle: NewHandle()}
		})
		defer view.Release()
		cx.ActivateA11y()
		cx.RunUntilParked()

		var h Handle
		cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app).handle })
		if h.s.maxHeader != 24 {
			t.Fatalf("frame-1 maxHeader = %v, want 24", h.s.maxHeader)
		}

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			h.Scroll().SetOffset(gpui.NewPoint(gpui.Px(0), gpui.Px(-50)))
			window.Refresh()
		})
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		sec0Count := 0
		for _, entry := range update.Nodes {
			if l, ok := entry.Node.Label(); ok && l == "Section 0" {
				sec0Count++
			}
		}
		if sec0Count != 1 {
			t.Fatalf("expected strictly 1 a11y node for pinned Section 0 header, got %d", sec0Count)
		}
	})
}
