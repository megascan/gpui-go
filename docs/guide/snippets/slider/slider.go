// Package slider holds the snippets of docs/guide/slider.md.
package slider

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/slider"
)

var speedStyle = slider.Style{
	Height:    gpui.Px(20),
	ThumbSize: gpui.Px(16),
	Track: func(_ slider.State) gpui.IntoElement {
		return gpui.NewDiv().WFull().H(gpui.Px(4)).Rounded(gpui.Px(2)).Bg(gpui.Rgb(0x444444))
	},
	Fill: func(seg slider.Segment, _ slider.State) gpui.IntoElement {
		if seg.Index != 1 {
			return nil
		}
		return gpui.NewDiv().WFull().H(gpui.Px(4)).Bg(gpui.Rgb(0x3584e4))
	},
	Thumb: func(t slider.ThumbState) gpui.IntoElement {
		bg := gpui.Rgb(0xffffff)
		if t.Focused {
			bg = gpui.Rgb(0x3584e4)
		}
		return gpui.NewDiv().Size(gpui.Px(14)).Rounded(gpui.Px(7)).Bg(bg)
	},
}

// Settings is a view with a two-thumb speed range slider.
type Settings struct {
	speed  slider.Handle
	lo, hi float64
}

// NewSettings creates a Settings view with initial low and high speed values.
func NewSettings(lo, hi float64) *Settings {
	return &Settings{
		speed: slider.NewHandle(),
		lo:    lo,
		hi:    hi,
	}
}

// Drop releases the slider handle.
func (s *Settings) Drop(_ *gpui.App) {
	s.speed.Release()
}

// Render renders the view.
func (s *Settings) Render(window *gpui.Window, cx *gpui.Context[Settings]) gpui.IntoElement {
	weak := cx.WeakEntity()
	return gpui.NewDiv().W(gpui.Px(300)).P(gpui.Px(16)).Child(
		slider.New(s.speed, slider.Options{
			ID:     gpui.ElementIDName("speed"),
			Values: []float64{s.lo, s.hi},
			Model:  slider.Model{Min: 1, Max: 30, Step: 1},
			Labels: []string{"Minimum speed", "Maximum speed"},
			Style:  speedStyle,
			OnChange: func(values []float64, _ int, _ *gpui.Window, cx *gpui.App) {
				_ = weak.Update(cx, func(s *Settings, cx *gpui.Context[Settings]) {
					s.lo, s.hi = values[0], values[1]
					cx.Notify()
				})
			},
		}, window, cx.App),
	)
}
