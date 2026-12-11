// Package slider holds the snippets of docs/guide/slider.md.
package slider

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/slider"
)

var speedStyle = slider.Style{
	Height: gpui.Px(20),
	Track: func(slider.State) gpui.IntoElement {
		return gpui.NewDiv().WFull().H(gpui.Px(4)).Rounded(gpui.Px(2)).Bg(gpui.Rgb(0x3e4451))
	},
	Fill: func(seg slider.Segment, _ slider.State) gpui.IntoElement {
		if seg.Index != 1 {
			return nil
		}
		return gpui.NewDiv().WFull().H(gpui.Px(4)).Rounded(gpui.Px(2)).Bg(gpui.Rgb(0x61afef))
	},
	Thumb: func(t slider.ThumbState) gpui.IntoElement {
		el := gpui.NewDiv().Size(gpui.Px(14)).RoundedFull().Bg(gpui.Rgb(0xf5f6f7)).Border1().BorderColor(gpui.Rgb(0x61afef))
		if t.FocusVisible {
			el = el.Border2()
		}
		return el
	},
}

// Settings is a view with a min/max speed slider.
type Settings struct {
	speed  slider.Handle
	lo, hi float64
}

// NewSettings creates Settings with an initialized slider handle.
func NewSettings() *Settings {
	return &Settings{speed: slider.NewHandle(), lo: 5, hi: 20}
}

// Drop releases the slider's focus handles.
func (s *Settings) Drop(_ *gpui.App) {
	s.speed.Release()
}

// Render renders the view.
func (s *Settings) Render(window *gpui.Window, cx *gpui.Context[Settings]) gpui.IntoElement {
	weak := cx.WeakEntity()
	return slider.New(s.speed, slider.Options{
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
	}, window, cx.App)
}

func nestedModel() slider.Model {
	return slider.Model{Min: 1, Max: 30, Step: 1, Relation: slider.Nested(4)}
}
