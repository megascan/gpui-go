package sticky

import "github.com/megascan/gpui-go"

// Section is one header and the rows under it. Header is called with pinned false for the copy
// in the list and pinned true for the copy drawn over the viewport; both should look the same.
type Section struct {
	Header func(pinned bool) gpui.IntoElement
	Rows   []gpui.IntoElement
}

// Options configures New.
type Options struct {
	ID            gpui.ElementID
	Sections      []Section
	ScrollPadding gpui.Edges[gpui.Pixels]
	List          func(*gpui.Stateful[*gpui.Div]) *gpui.Stateful[*gpui.Div]
}

type state struct {
	scroll        gpui.ScrollHandle
	headerIx      []int
	headerHeights []gpui.Pixels
	maxHeader     gpui.Pixels
	pin           Pin
	pinned        bool
}

// Handle keeps the scroll position and the last pinned header. Copies share state; create one
// with NewHandle and keep it in the view.
type Handle struct {
	s *state
}

// NewHandle creates a handle.
func NewHandle() Handle {
	return Handle{s: &state{scroll: gpui.NewScrollHandle()}}
}

// Scroll returns the scroll handle of the list.
func (h Handle) Scroll() gpui.ScrollHandle {
	return h.s.scroll
}

// Pinned returns the header pinned in the last frame.
func (h Handle) Pinned() (Pin, bool) {
	return h.s.pin, h.s.pinned
}

// ScrollToSection scrolls so section i's header is at the top of the viewport.
func (h Handle) ScrollToSection(i int) {
	if i < 0 || i >= len(h.s.headerIx) {
		return
	}
	h.s.scroll.ScrollToTopOfItem(h.s.headerIx[i])
}

func (h Handle) spans() ([]Span, gpui.Pixels, gpui.Bounds[gpui.Pixels]) {
	vp := h.s.scroll.Bounds()
	spans := make([]Span, 0, len(h.s.headerIx))
	for _, ix := range h.s.headerIx {
		b, ok := h.s.scroll.BoundsForItem(ix)
		if !ok {
			break
		}
		spans = append(spans, Span{Top: b.Top() - vp.Top(), Height: b.Size.Height})
	}
	return spans, -h.s.scroll.Offset().Y, vp
}

// New builds the sectioned list. The returned element fills the size it is given; size it like
// any scroll container (a fixed height, or Flex1 in a bounded parent).
func New(h Handle, opts Options) *gpui.Stateful[*gpui.Div] {
	if h.s == nil {
		panic("sticky: zero Handle, create one with NewHandle")
	}
	s := h.s
	s.headerIx = s.headerIx[:0]
	padding := opts.ScrollPadding
	padding.Top += s.maxHeader
	list := gpui.NewDiv().ID("list").Absolute().Inset0().Flex().FlexCol().OverflowYScroll().TrackScroll(s.scroll).ScrollPadding(padding)
	if opts.List != nil {
		list = opts.List(list)
	}
	n := 0
	for i, sec := range opts.Sections {
		s.headerIx = append(s.headerIx, n)
		if s.pinned && s.pin.Section == i && i < len(s.headerHeights) && s.headerHeights[i] > 0 {
			list = list.Child(gpui.NewDiv().FlexNone().H(s.headerHeights[i]))
		} else {
			list = list.Child(gpui.NewDiv().FlexNone().Child(sec.Header(false)))
		}
		n++
		for _, row := range sec.Rows {
			list = list.Child(gpui.NewDiv().FlexNone().Child(row))
			n++
		}
	}
	sections := opts.Sections
	overlay := gpui.NewCanvas(func(_ gpui.Bounds[gpui.Pixels], window *gpui.Window, cx *gpui.App) *pinnedHeader {
		prevMax := s.maxHeader
		prevPinned := s.pinned
		prevSection := s.pin.Section
		spans, scrollTop, vp := h.spans()
		s.maxHeader = 0
		if len(s.headerHeights) < len(spans) {
			s.headerHeights = make([]gpui.Pixels, len(spans))
		} else {
			s.headerHeights = s.headerHeights[:len(spans)]
		}
		for i, sp := range spans {
			s.maxHeader = max(s.maxHeader, sp.Height)
			s.headerHeights[i] = sp.Height
		}
		pin, ok := Compute(spans, scrollTop)
		s.pin, s.pinned = pin, ok
		if s.maxHeader != prevMax || s.pinned != prevPinned || (s.pinned && s.pin.Section != prevSection) {
			window.Defer(cx, func(window *gpui.Window, _ *gpui.App) {
				window.Refresh()
			})
		}
		if !ok || pin.Section >= len(sections) {
			return nil
		}
		el := gpui.NewDiv().ID("pinned").W(vp.Size.Width).BlockMouseExceptScroll().Child(sections[pin.Section].Header(true)).IntoAnyElement()
		mask := gpui.Some(gpui.ContentMask[gpui.Pixels]{Bounds: vp})
		window.WithContentMask(mask, func(window *gpui.Window) struct{} {
			space := gpui.SizeOf[gpui.AvailableSpace]{Width: gpui.AvailableSpaceDefinite(vp.Size.Width), Height: gpui.AvailableSpaceMinContent()}
			el.PrepaintAsRoot(gpui.NewPoint(vp.Left(), vp.Top()+pin.Y), space, window, cx)
			return struct{}{}
		})
		return &pinnedHeader{el: el, mask: mask}
	}, func(_ gpui.Bounds[gpui.Pixels], p *pinnedHeader, window *gpui.Window, cx *gpui.App) {
		if p == nil {
			return
		}
		window.WithContentMask(p.mask, func(window *gpui.Window) struct{} {
			p.el.Paint(window, cx)
			return struct{}{}
		})
	}).Absolute().Inset0()
	return gpui.NewDiv().ID(opts.ID).Relative().OverflowHidden().Child(list).Child(overlay)
}

type pinnedHeader struct {
	el   gpui.AnyElement
	mask gpui.Option[gpui.ContentMask[gpui.Pixels]]
}
