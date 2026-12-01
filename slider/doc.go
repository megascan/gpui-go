// Package slider provides a horizontal slider with any number of ordered thumbs, and Model, the
// pure value logic behind it.
//
// Upstream GPUI has no slider, so this package is a gpui-go addition. Thumbs stay sorted. When a
// moving thumb meets another, a Relation picks the Rule: Swap (the thumbs trade places, as in a
// min/max pair), Push (the other thumb moves along) or Stop (the mover halts and a Rejection is
// reported). Nested builds the rules of nested limits such as hard ⊇ soft.
//
// The slider is not an entity. Its interaction state lives in a Handle the host stores and
// passes to New on every render, together with the values it owns:
//
//	type View struct {
//		volume slider.Handle
//		lo, hi float64
//	}
//
//	el := slider.New(v.volume, slider.Options{
//		ID:     gpui.ElementIDName("volume"),
//		Values: []float64{v.lo, v.hi},
//		Model:  slider.Model{Min: 0, Max: 100, Step: 1},
//		Labels: []string{"Minimum", "Maximum"},
//		Style:  style,
//		OnChange: func(values []float64, _ int, _ *gpui.Window, cx *gpui.App) {
//			_ = weak.Update(cx, func(v *View, cx *gpui.Context[View]) {
//				v.lo, v.hi = values[0], values[1]
//				cx.Notify()
//			})
//		},
//	}, window, cx.App)
//
// A pointer drag follows the pointer smoothly while the value snaps to the step, then eases onto
// the snapped value over SnapDuration on release (instantly while App.ReduceMotion is set). A
// track press moves the nearest thumb; pressing stacked thumbs picks one by drag direction. Each
// thumb is a tab stop with RoleSlider and handles Left/Right/Up/Down, PageUp/PageDown and
// Home/End (keyboard moves ease over SnapDuration too), plus the Increment, Decrement and SetValue accessibility actions. Values off the
// step grid are drawn where they are and snap only when their thumb is moved. Drawing is up to
// the host through the Style hooks.
package slider
