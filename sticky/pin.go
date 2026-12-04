package sticky

import "github.com/megascan/gpui-go"

// Pin is where the pinned header is drawn, relative to the top of the viewport.
type Pin struct {
	Section int
	Y       gpui.Pixels
	Height  gpui.Pixels
}

// Span is a header's top and height in content coordinates, with 0 at the top of the content.
type Span struct {
	Top, Height gpui.Pixels
}

// Compute returns the header to pin when the content is scrolled down by scrollTop, given the
// header spans in section order. It reports false when no header needs pinning: the list is at
// its top, or the active header is already fully in place or fully pushed off.
func Compute(headers []Span, scrollTop gpui.Pixels) (Pin, bool) {
	active := -1
	for i, h := range headers {
		if h.Top-scrollTop >= 0 {
			break
		}
		active = i
	}
	if active < 0 {
		return Pin{}, false
	}
	h := headers[active]
	y := gpui.Px(0)
	if active+1 < len(headers) {
		y = min(y, headers[active+1].Top-scrollTop-h.Height)
	}
	if y <= -h.Height {
		return Pin{}, false
	}
	return Pin{Section: active, Y: y, Height: h.Height}, true
}
