# Slider

Package `slider` adds a horizontal slider with one or more ordered thumbs: a single value, a min/max range, or nested limits such as a hard range around a soft one. Upstream GPUI has no slider, so this is a gpui-go addition rather than a port. A runnable demo with all three shapes is `go run ./examples/slider`.

## Handle and values

The slider is not an entity. Its interaction state (drag, focus, rejection, release ease, track bounds) lives in a `slider.Handle`. Store it in your view, as you would a `gpui.ScrollHandle`, and pass it to `slider.New` on every render. Copies share state.

Your view owns the values. Pass them in `Options.Values` each frame, sorted ascending, and store the new ones from `OnChange`:

```go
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
```

The handle owns one focus handle per thumb. They are freed by the garbage collector, or at once with `Release`, which you can call from your view's `Drop`. No entity is created, so a view that keeps handles in a map leaks nothing.

## Thumb rules

`Model.Relation` decides what happens when a moving thumb meets another. It gets the mover's index and the other thumb's index and returns a `Rule`:

- `Swap`: the mover passes the other thumb and takes its index. A min/max pair uses this, so dragging the minimum past the maximum turns it into the maximum. This is the default when `Relation` is nil.
- `Push`: the other thumb moves along with the mover.
- `Stop`: the mover halts at the other thumb. If the requested value lies more than half a step past it, the slider records a `Rejection{Thumb, Limit, Value}`, calls `OnReject` and marks both thumbs `Rejected` in `ThumbState`.

`slider.Nested(n)` builds the rules for nested limits. The first and last thumbs are the outer pair and the rest are inner. Outer thumbs push inner ones and swap with each other; inner thumbs swap with each other and stop at an outer one. For a hard min, soft min, soft max, hard max arrangement:

```go
slider.Model{Min: 1, Max: 30, Step: 1, Relation: slider.Nested(4)}
```

A rejection is cleared by the next valid move, by the end of a pointer drag, when focus leaves the slider after a keyboard rejection, or `KeyRejectDuration` (1.6 s) after a keyboard rejection. `Handle.Rejection` reads it and `Handle.ClearRejection` clears it.

`Model` is pure. `Model.Move(values, i, want)` returns the new values, the mover's index after swaps and any rejection, so you can test the rules without a window.

## Pointer and keys

- A drag follows the pointer smoothly while the value snaps to `Step`. On release the thumb eases onto its value over `SnapDuration` (140 ms), or lands at once while `App.ReduceMotion` is set. The drag keeps working when the pointer leaves the slider.
- A press on the track moves the nearest thumb there and starts a drag. Presses on an enabled slider stop propagating, so a draggable or clickable parent (a reorderable card) never sees them.
- The drag listens for move and release in the capture phase, so a release over an element that stops propagation still ends it, and a move with the button already up ends a drag whose release was lost.
- A double-click on a thumb calls `OnReset` with the thumb index instead of starting a drag.
- When several thumbs share a value, a press on them waits until the pointer has moved `StackThreshold` (3 px), then takes the highest thumb when moving right and the lowest when moving left.
- Each thumb is a tab stop. Left/Down and Right/Up move one step, PageDown/PageUp move a tenth of the range (at least one step), Home and End go to `Min` and `Max`. Keyboard moves follow the same rules, move focus with a swap and ease over `SnapDuration` (instant with ReduceMotion). With `Options.Wheel`, the scroll wheel steps the focused thumb (one step per `WheelStep` of scroll); over an unfocused slider the wheel scrolls the page. `Handle.FocusedThumb(window)` returns the focused thumb or -1.
- Values off the step grid are drawn where they are. Only the thumb being moved snaps.

`OnChange` runs for every value change. `OnCommit` runs once when a drag that changed something ends, and after every keyboard or accessibility change.

## Styling

The slider positions everything. You draw it through the `Style` hooks, each returning an element or nil:

| Hook | Placed |
|---|---|
| `Track(state)` | across the whole slider |
| `Fill(segment, state)` | between two neighbouring thumbs; `segment.Index` 0 runs from the start to thumb 0, `len(values)` from the last thumb to the end |
| `Zone(zone, from, to, state)` | across `Options.Zones`, value ranges you define |
| `Tick(tick, fraction, state)` | centred on each of `Options.Ticks` |
| `Thumb(thumb)` | centred on each thumb, inside a `ThumbSize` square hit area |

Every placement box is as tall as the slider (`Style.Height`, 20 px by default) and centres its child vertically, so a 4 px bar is drawn on the slider's centre line. Ticks with labels can push their label down with a top margin. Leave room for them below the slider. `State` and `ThumbState` carry the fractions the slider is drawing, including the smooth drag position, plus `Dragging`, `Rejected` and `Disabled`; `ThumbState` also carries `Focused` and `FocusVisible` (focused after keyboard input). `Container` styles the root element last.

## Accessibility

Each thumb is a `RoleSlider` node with the label from `Options.Labels`, the numeric value, minimum, maximum and step, a horizontal orientation and the value text from `Options.ValueText` (the plain number by default). The thumbs handle the Increment, Decrement and SetValue actions with the keyboard rules.

## Disabled

`Options.Disabled` removes the thumbs from Tab navigation and ignores pointer, keyboard and accessibility input. `ThumbState.Disabled` and `State.Disabled` let the hooks dim the slider.

## Testing

Render the slider from a test view with `gpui.RunTest`, then drive it with `SimulateMouseDown`, `SimulateMouseMove`, `SimulateMouseUp` and `SimulateKeystrokes`. Focus a thumb with `Handle.Focus` before sending keys. Release the handle and the view at the end. The package tests in `slider/slider_test.go` show the pattern.
