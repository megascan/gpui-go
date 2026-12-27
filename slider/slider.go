package slider

import (
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/scheduler"
)

// SnapDuration is how long a thumb eases onto its snapped value after a pointer drag.
const SnapDuration = 140 * time.Millisecond

// KeyRejectDuration is how long a Stop rejection from the keyboard stays shown when no other key
// clears it.
const KeyRejectDuration = 1600 * time.Millisecond

// WheelStep is the scroll distance that moves a focused thumb by one step when Options.Wheel is set.
const WheelStep = gpui.Pixels(20)

// StackThreshold is how far the pointer must move before stacked thumbs pick one by direction.
const StackThreshold = gpui.Pixels(3)

// ThumbState is passed to the Thumb hook.
type ThumbState struct {
	Index    int
	Value    float64
	Fraction float64
	Focused  bool
	// FocusVisible is Focused after keyboard input, for focus rings that hide on pointer focus.
	FocusVisible bool
	Dragging     bool
	Rejected     bool
	Disabled     bool
}

// Segment is the stretch of track between two neighbouring thumbs, as fractions of the track.
// Index 0 runs from the track start to thumb 0 and Index len(values) from the last thumb to the
// track end.
type Segment struct {
	Index    int
	From, To float64
}

// Zone is a value range the host wants drawn on the track; Kind is free for the host.
type Zone struct {
	From, To float64
	Kind     int
}

// Tick is a mark at Value with an optional label.
type Tick struct {
	Value float64
	Label string
}

// State is passed to the track-level hooks.
type State struct {
	Values    []float64
	Fractions []float64
	Dragging  bool
	Disabled  bool
	Rejected  bool
	Rejection Rejection
}

// Style holds the rendering hooks. Each hook's element is placed by the slider: Track fills the
// slider, Fill and Zone span their stretch, Tick and Thumb are centred on their point. Every
// placement box spans the slider's height and centres its child vertically. A nil hook or a nil
// result draws nothing.
type Style struct {
	// Height is the slider's height; defaults to 24px.
	Height gpui.Pixels
	// ThumbSize is the square hit area of a thumb; defaults to Height.
	ThumbSize gpui.Pixels
	Track     func(state State) gpui.IntoElement
	Fill      func(segment Segment, state State) gpui.IntoElement
	Zone      func(zone Zone, from, to float64, state State) gpui.IntoElement
	Tick      func(tick Tick, fraction float64, state State) gpui.IntoElement
	Thumb     func(thumb ThumbState) gpui.IntoElement
	// Container styles the root element after the slider's own setup.
	Container func(el *gpui.Stateful[*gpui.Div], state State) *gpui.Stateful[*gpui.Div]
}

// Options describe one slider render. Values are owned by the host and passed on every render;
// the slider reports new ones through the callbacks.
type Options struct {
	ID     gpui.ElementID
	Values []float64
	Model  Model
	// Labels are the per-thumb accessible names.
	Labels []string
	// ValueText formats a thumb's value for accessibility; defaults to the plain number.
	ValueText func(thumb int, value float64) string
	Disabled  bool
	TabIndex  int
	Zones     []Zone
	Ticks     []Tick
	Style     Style
	// OnChange runs for every value change; thumb is the moved thumb after swaps.
	OnChange func(values []float64, thumb int, window *gpui.Window, cx *gpui.App)
	// OnCommit runs when a pointer drag that changed values ends, and after each keyboard or
	// accessibility change.
	OnCommit func(values []float64, window *gpui.Window, cx *gpui.App)
	// OnReset runs when a thumb is double-clicked; the host usually restores its default.
	OnReset func(thumb int, window *gpui.Window, cx *gpui.App)
	// OnReject runs when a Stop rule holds a thumb back.
	OnReject func(rejection Rejection, window *gpui.Window, cx *gpui.App)
	// Wheel lets the scroll wheel step the focused thumb, one step per WheelStep; scrolling an
	// unfocused slider passes through to the scroll container.
	Wheel bool
}

type drag struct {
	thumb       int
	x0          gpui.Pixels
	stack       []int
	changed     bool
	raw         float64
	startValues []float64
}

type anim struct {
	from  []float64
	start scheduler.Instant
}

type handleState struct {
	values   []float64
	focus    []gpui.FocusHandle
	bounds   gpui.Bounds[gpui.Pixels]
	drag     *drag
	disp     []float64
	anim     *anim
	rejected bool
	rej      Rejection
	keyRej   bool
	rejGen   int
	wheel    gpui.Pixels
}

// Handle is the interaction state of one slider: drag, focus, rejection and the release ease.
// Store it in the host and pass it to New on every render, like gpui.ScrollHandle. Copies share
// state; the zero value is not usable, create one with NewHandle. It owns one focus handle per thumb, which the garbage collector frees; Release frees
// them at once.
type Handle struct{ s *handleState }

// NewHandle returns a new handle.
func NewHandle() Handle { return Handle{s: &handleState{}} }

// Dragging reports whether a pointer drag is in progress.
func (h Handle) Dragging() bool { return h.s.drag != nil }

// Rejection returns the current Stop rejection, if any.
func (h Handle) Rejection() (Rejection, bool) { return h.s.rej, h.s.rejected }

// FocusedThumb returns the index of the focused thumb, or -1.
func (h Handle) FocusedThumb(window *gpui.Window) int {
	for k, f := range h.s.focus {
		if f.IsFocused(window) {
			return k
		}
	}
	return -1
}

// ClearRejection clears the current rejection.
func (h Handle) ClearRejection() { h.s.rejected, h.s.keyRej = false, false }

// Focus focuses thumb i once the slider has rendered.
func (h Handle) Focus(i int, window *gpui.Window, cx *gpui.App) {
	if i >= 0 && i < len(h.s.focus) {
		window.Focus(h.s.focus[i], cx)
	}
}

// Release frees the thumb focus handles; the handle stays usable.
func (h Handle) Release() {
	for _, f := range h.s.focus {
		f.Release()
	}
	h.s.focus = nil
}

func (h Handle) ensureFocus(n int, opts Options, cx *gpui.App) {
	for len(h.s.focus) > n {
		last := len(h.s.focus) - 1
		h.s.focus[last].Release()
		h.s.focus = h.s.focus[:last]
	}
	for len(h.s.focus) < n {
		h.s.focus = append(h.s.focus, cx.FocusHandle())
	}
	for k, f := range h.s.focus {
		f = f.WithTabStop(!opts.Disabled)
		if opts.TabIndex != 0 {
			f = f.WithTabIndex(opts.TabIndex)
		}
		h.s.focus[k] = f
	}
}

func easeOut(t float64) float64 { return 1 - math.Pow(1-t, 3) }

func (h Handle) fractions(opts Options, window *gpui.Window, cx *gpui.App) []float64 {
	out, animating := h.current(opts, cx)
	if animating {
		window.RequestAnimationFrame()
	}
	return out
}

func (h Handle) current(opts Options, cx *gpui.App) ([]float64, bool) {
	s := h.s
	out := make([]float64, len(s.values))
	for k, v := range s.values {
		out[k] = opts.Model.Fraction(v)
	}
	if s.drag != nil && len(s.disp) == len(out) {
		return slices.Clone(s.disp), false
	}
	if s.anim != nil && len(s.anim.from) == len(out) {
		p := float64(cx.BackgroundExecutor().Now().Sub(s.anim.start)) / float64(SnapDuration)
		if p >= 1 || cx.ReduceMotion() {
			s.anim = nil
			return out, false
		}
		e := easeOut(math.Max(0, p))
		for k := range out {
			out[k] = s.anim.from[k] + (out[k]-s.anim.from[k])*e
		}
		return out, true
	}
	s.anim = nil
	return out, false
}

func (h Handle) display(opts Options, thumb int, raw float64) []float64 {
	m := opts.Model
	vals := h.s.values
	out := make([]float64, len(vals))
	for k, v := range vals {
		out[k] = m.Fraction(v)
	}
	if thumb < 0 || thumb >= len(out) {
		return out
	}
	d := math.Max(0, math.Min(1, raw))
	for j := thumb + 1; j < len(out); j++ {
		if r := m.rule(thumb, j); r == Stop {
			d = math.Min(d, out[j])
			break
		} else if r == Swap {
			break
		}
	}
	for j := thumb - 1; j >= 0; j-- {
		if r := m.rule(thumb, j); r == Stop {
			d = math.Max(d, out[j])
			break
		} else if r == Swap {
			break
		}
	}
	out[thumb] = d
	for j := thumb + 1; j < len(out) && m.rule(thumb, j) == Push; j++ {
		out[j] = math.Max(out[j], d)
	}
	for j := thumb - 1; j >= 0 && m.rule(thumb, j) == Push; j-- {
		out[j] = math.Min(out[j], d)
	}
	return out
}

func (h Handle) state(opts Options, fr []float64) State {
	return State{
		Values:    slices.Clone(h.s.values),
		Fractions: fr,
		Dragging:  h.s.drag != nil,
		Disabled:  opts.Disabled,
		Rejected:  h.s.rejected,
		Rejection: h.s.rej,
	}
}

func (h Handle) rawAt(x gpui.Pixels) float64 {
	b := h.s.bounds
	if b.Size.Width <= 0 {
		return 0
	}
	return float64((x - b.Left()) / b.Size.Width)
}

func (h Handle) apply(opts Options, thumb int, want float64, window *gpui.Window, cx *gpui.App) Result {
	res := opts.Model.Move(h.s.values, thumb, want)
	if res.Rejected {
		h.s.rejected, h.s.rej = true, res.Rejection
	} else if h.s.rejected {
		h.s.rejected, h.s.keyRej = false, false
	}
	if res.Changed {
		h.s.values = res.Values
		if h.s.drag != nil {
			h.s.drag.changed = true
		}
		if opts.OnChange != nil {
			opts.OnChange(slices.Clone(res.Values), res.Thumb, window, cx)
		}
	}
	if res.Rejected && opts.OnReject != nil {
		opts.OnReject(res.Rejection, window, cx)
	}
	if res.Thumb != thumb {
		h.Focus(res.Thumb, window, cx)
	}
	window.Refresh()
	return res
}

func (h Handle) press(opts Options, thumb int, x gpui.Pixels, window *gpui.Window, cx *gpui.App) {
	if opts.Disabled || len(h.s.values) == 0 {
		return
	}
	h.s.anim = nil
	raw := h.rawAt(x)
	d := &drag{thumb: thumb, x0: x, raw: raw, startValues: slices.Clone(h.s.values)}
	h.s.drag = d
	if thumb < 0 {
		d.thumb = opts.Model.Nearest(h.s.values, opts.Model.ValueAt(raw))
		h.Focus(d.thumb, window, cx)
		res := h.apply(opts, d.thumb, opts.Model.ValueAt(raw), window, cx)
		d.thumb = res.Thumb
		h.s.disp = h.display(opts, d.thumb, raw)
		return
	}
	for k, v := range h.s.values {
		if v == h.s.values[thumb] {
			d.stack = append(d.stack, k)
		}
	}
	if len(d.stack) < 2 {
		d.stack = nil
	}
	h.Focus(thumb, window, cx)
	h.s.disp = h.display(opts, -1, 0)
	window.Refresh()
}

func (h Handle) moveTo(opts Options, x gpui.Pixels, window *gpui.Window, cx *gpui.App) {
	d := h.s.drag
	if d == nil {
		return
	}
	if d.stack != nil {
		if (x - d.x0).Abs() < StackThreshold {
			return
		}
		if x > d.x0 {
			d.thumb = slices.Max(d.stack)
		} else {
			d.thumb = slices.Min(d.stack)
		}
		d.stack = nil
		h.Focus(d.thumb, window, cx)
	}
	raw := h.rawAt(x)
	d.raw = raw
	res := h.apply(opts, d.thumb, opts.Model.ValueAt(raw), window, cx)
	d.thumb = res.Thumb
	h.s.disp = h.display(opts, d.thumb, raw)
}

func (h Handle) releaseDrag(opts Options, window *gpui.Window, cx *gpui.App) {
	d := h.s.drag
	if d == nil {
		return
	}
	h.s.drag = nil
	if !cx.ReduceMotion() && len(h.s.disp) == len(h.s.values) {
		h.s.anim = &anim{from: h.s.disp, start: cx.BackgroundExecutor().Now()}
	}
	h.s.disp = nil
	h.s.rejected, h.s.keyRej = false, false
	if d.changed && opts.OnCommit != nil {
		opts.OnCommit(slices.Clone(h.s.values), window, cx)
	}
	window.Refresh()
}

func (h Handle) cancelDrag(opts Options, window *gpui.Window, cx *gpui.App) {
	d := h.s.drag
	if d == nil {
		return
	}
	h.s.drag = nil
	h.s.disp = nil
	h.s.anim = nil
	h.s.rejected, h.s.keyRej = false, false
	if d.changed && len(d.startValues) == len(h.s.values) {
		h.s.values = slices.Clone(d.startValues)
		if opts.OnChange != nil {
			opts.OnChange(slices.Clone(h.s.values), d.thumb, window, cx)
		}
	}
	window.Refresh()
}

func (h Handle) stepTo(opts Options, thumb int, want float64, window *gpui.Window, cx *gpui.App) {
	from, _ := h.current(opts, cx)
	h.s.anim = nil
	res := h.apply(opts, thumb, want, window, cx)
	if res.Changed && !cx.ReduceMotion() && len(from) == len(h.s.values) {
		h.s.anim = &anim{from: from, start: cx.BackgroundExecutor().Now()}
	}
	if res.Rejected {
		h.s.keyRej = true
		h.s.rejGen++
		gen := h.s.rejGen
		window.Spawn(cx, func(acx *gpui.AsyncWindowContext) (struct{}, error) {
			if _, err := acx.BackgroundExecutor().Timer(KeyRejectDuration).Await(acx); err != nil {
				return struct{}{}, err
			}
			return struct{}{}, acx.Update(func(window *gpui.Window, _ *gpui.App) {
				if h.s.rejGen == gen && h.s.keyRej && h.s.drag == nil {
					h.s.rejected, h.s.keyRej = false, false
					window.Refresh()
				}
			})
		}).Detach()
	}
	if res.Changed && opts.OnCommit != nil {
		opts.OnCommit(slices.Clone(res.Values), window, cx)
	}
}

func (h Handle) key(opts Options, thumb int, ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) bool {
	m := ev.Keystroke.Modifiers
	if m.Control || m.Alt || m.Platform || m.Shift || thumb >= len(h.s.values) {
		return false
	}
	step := opts.Model.Step
	if step <= 0 {
		step = (opts.Model.Max - opts.Model.Min) / 100
	}
	cur := h.s.values[thumb]
	var want float64
	switch ev.Keystroke.Key {
	case "right", "up":
		want = cur + step
	case "left", "down":
		want = cur - step
	case "pageup":
		want = cur + opts.Model.BigStep()
	case "pagedown":
		want = cur - opts.Model.BigStep()
	case "home":
		want = opts.Model.Min
	case "end":
		want = opts.Model.Max
	default:
		return false
	}
	h.stepTo(opts, thumb, want, window, cx)
	return true
}

func valueText(opts Options, k int, v float64) string {
	if opts.ValueText != nil {
		return opts.ValueText(k, v)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func place(el *gpui.Div) *gpui.Div {
	return el.Absolute().Top(gpui.Px(0)).Bottom(gpui.Px(0)).Flex().FlexCol().JustifyCenter()
}

func point(fraction float64) *gpui.Div {
	return gpui.NewDiv().Absolute().Top(gpui.Px(0)).Bottom(gpui.Px(0)).
		Left(gpui.Relative(float32(fraction))).W(gpui.Px(0)).
		Flex().ItemsCenter().JustifyCenter()
}

// New builds the slider element for this frame from the handle and options.
func New(h Handle, opts Options, window *gpui.Window, cx *gpui.App) *gpui.Stateful[*gpui.Div] {
	s := h.s
	if s == nil {
		panic("slider: zero Handle, create one with NewHandle")
	}
	if s.drag == nil || len(s.values) != len(opts.Values) {
		s.values = slices.Clone(opts.Values)
		if s.drag != nil {
			s.drag, s.disp = nil, nil
		}
	}
	n := len(s.values)
	h.ensureFocus(n, opts, cx)
	focused := make([]bool, n)
	anyFocused := false
	for k, f := range s.focus {
		focused[k] = f.IsFocused(window)
		anyFocused = anyFocused || focused[k]
	}
	if s.keyRej && !anyFocused && s.drag == nil {
		s.rejected, s.keyRej = false, false
	}
	height := opts.Style.Height
	if height <= 0 {
		height = gpui.Px(24)
	}
	size := opts.Style.ThumbSize
	if size <= 0 {
		size = height
	}
	fr := h.fractions(opts, window, cx)
	st := h.state(opts, fr)

	root := gpui.NewDiv().ID(opts.ID).Relative().WFull().H(height)
	if !opts.Disabled && opts.Wheel {
		root = root.OnScroll(func(ev *gpui.ScrollEvent, window *gpui.Window, cx *gpui.App) {
			k := h.FocusedThumb(window)
			if k < 0 || s.drag != nil {
				return
			}
			cx.StopPropagation()
			d := ev.Delta.PixelDelta(WheelStep)
			s.wheel += d.Y - d.X
			for s.wheel >= WheelStep {
				s.wheel -= WheelStep
				h.stepBy(opts, h.FocusedThumb(window), 1, window, cx)
			}
			for s.wheel <= -WheelStep {
				s.wheel += WheelStep
				h.stepBy(opts, h.FocusedThumb(window), -1, window, cx)
			}
		})
	}
	if !opts.Disabled {
		root = root.OnMouseDown(gpui.MouseButtonLeft, func(ev *gpui.MouseDownEvent, window *gpui.Window, cx *gpui.App) {
			h.press(opts, -1, ev.Position.X, window, cx)
			cx.StopPropagation()
		})
	}
	root = root.Child(gpui.NewCanvas(
		func(bounds gpui.Bounds[gpui.Pixels], _ *gpui.Window, _ *gpui.App) struct{} {
			s.bounds = bounds
			return struct{}{}
		},
		func(_ gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, _ *gpui.App) {
			if s.drag == nil {
				return
			}
			window.OnMouseEvent(func(ev *gpui.MouseMoveEvent, phase gpui.DispatchPhase, window *gpui.Window, cx *gpui.App) {
				if phase != gpui.DispatchPhaseCapture || s.drag == nil {
					return
				}
				if !ev.Dragging() {
					h.releaseDrag(opts, window, cx)
					return
				}
				h.moveTo(opts, ev.Position.X, window, cx)
			})
			window.OnMouseEvent(func(ev *gpui.MouseUpEvent, phase gpui.DispatchPhase, window *gpui.Window, cx *gpui.App) {
				if phase == gpui.DispatchPhaseCapture && ev.Button == gpui.MouseButtonLeft && s.drag != nil {
					h.releaseDrag(opts, window, cx)
				}
			})
		},
	).Absolute().Top(gpui.Px(0)).Left(gpui.Px(0)).SizeFull())

	if opts.Style.Track != nil {
		if el := opts.Style.Track(st); el != nil {
			root = root.Child(place(gpui.NewDiv()).Left(gpui.Px(0)).Right(gpui.Px(0)).Child(el))
		}
	}
	if opts.Style.Zone != nil {
		for _, z := range opts.Zones {
			a, b := opts.Model.Fraction(z.From), opts.Model.Fraction(z.To)
			if el := opts.Style.Zone(z, a, b, st); el != nil && b > a {
				root = root.Child(place(gpui.NewDiv()).Left(gpui.Relative(float32(a))).W(gpui.Relative(float32(b - a))).Child(el))
			}
		}
	}
	if opts.Style.Fill != nil {
		for k := 0; k <= n; k++ {
			a, b := 0.0, 1.0
			if k > 0 {
				a = fr[k-1]
			}
			if k < n {
				b = fr[k]
			}
			if el := opts.Style.Fill(Segment{Index: k, From: a, To: b}, st); el != nil {
				root = root.Child(place(gpui.NewDiv()).Left(gpui.Relative(float32(a))).W(gpui.Relative(float32(math.Max(0, b-a)))).Child(el))
			}
		}
	}
	if opts.Style.Tick != nil {
		for _, t := range opts.Ticks {
			f := opts.Model.Fraction(t.Value)
			if el := opts.Style.Tick(t, f, st); el != nil {
				root = root.Child(point(f).Child(el))
			}
		}
	}
	for k := range n {
		root = root.Child(point(fr[k]).Child(h.thumb(opts, k, fr[k], focused[k], size, window, cx)))
	}
	if opts.Style.Container != nil {
		root = opts.Style.Container(root, st)
	}
	return root
}

func (h Handle) thumb(opts Options, k int, fraction float64, focused bool, size gpui.Pixels, window *gpui.Window, cx *gpui.App) *gpui.Stateful[*gpui.Div] {
	s := h.s
	v := s.values[k]
	ts := ThumbState{
		Index:        k,
		Value:        v,
		Fraction:     fraction,
		Focused:      focused,
		FocusVisible: focused && window.LastInputWasKeyboard(),
		Dragging:     s.drag != nil && s.drag.stack == nil && s.drag.thumb == k,
		Rejected:     s.rejected && (s.rej.Thumb == k || s.rej.Limit == k),
		Disabled:     opts.Disabled,
	}
	label := ""
	if k < len(opts.Labels) {
		label = opts.Labels[k]
	}
	el := gpui.NewDiv().
		ID(gpui.ElementIDNamedInteger("slider-thumb", uint64(k))).
		Role(a11y.RoleSlider).
		AriaDisabled(opts.Disabled).
		AriaOrientation(a11y.OrientationHorizontal).
		AriaNumericValue(v).
		AriaMinNumericValue(opts.Model.Min).
		AriaMaxNumericValue(opts.Model.Max).
		AriaValue(gpui.SharedString(valueText(opts, k, v))).
		Flex().FlexNone().ItemsCenter().JustifyCenter().
		Size(size)
	if opts.Model.Step > 0 {
		el = el.AriaNumericValueStep(opts.Model.Step)
	}
	if label != "" {
		el = el.AriaLabel(gpui.SharedString(label))
	}
	if !opts.Disabled {
		ring := gpui.Rgb(0x7ab4f5)
		if window != nil && (window.Appearance() == gpui.WindowAppearanceLight || window.Appearance() == gpui.WindowAppearanceVibrantLight) {
			ring = gpui.Rgb(0x1b6ec2)
		}
		el = el.TrackFocus(s.focus[k]).
			Rounded(size/2).
			FocusVisible(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
				s.BoxShadow = gpui.Some([]gpui.BoxShadow{
					gpui.NewBoxShadow(0, 0, ring.ToHsla()).SpreadRadius(gpui.Px(2)).ClipOutside(),
				})
				return s
			}).
			OnMouseDown(gpui.MouseButtonLeft, func(ev *gpui.MouseDownEvent, window *gpui.Window, cx *gpui.App) {
				cx.StopPropagation()
				if ev.ClickCount == 2 && opts.OnReset != nil {
					h.s.drag, h.s.disp = nil, nil
					opts.OnReset(k, window, cx)
					return
				}
				h.press(opts, k, ev.Position.X, window, cx)
			}).
			OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
				if s.drag != nil && ev.Keystroke.Key == "escape" && !ev.Keystroke.Modifiers.Modified() {
					h.cancelDrag(opts, window, cx)
					cx.StopPropagation()
					return
				}
				if h.key(opts, k, ev, window, cx) {
					cx.StopPropagation()
				}
			}).
			OnA11yAction(a11y.ActionIncrement, func(_ a11y.ActionData, window *gpui.Window, cx *gpui.App) {
				h.stepBy(opts, k, 1, window, cx)
			}).
			OnA11yAction(a11y.ActionDecrement, func(_ a11y.ActionData, window *gpui.Window, cx *gpui.App) {
				h.stepBy(opts, k, -1, window, cx)
			}).
			OnA11yAction(a11y.ActionSetValue, func(data a11y.ActionData, window *gpui.Window, cx *gpui.App) {
				switch d := data.(type) {
				case a11y.ActionDataNumericValue:
					h.stepTo(opts, k, float64(d), window, cx)
				case a11y.ActionDataValue:
					if f, err := strconv.ParseFloat(string(d), 64); err == nil {
						h.stepTo(opts, k, f, window, cx)
					}
				}
			})
	}
	if opts.Style.Thumb != nil {
		if child := opts.Style.Thumb(ts); child != nil {
			el = el.Child(child)
		}
	}
	return el
}

func (h Handle) stepBy(opts Options, k, dir int, window *gpui.Window, cx *gpui.App) {
	if k >= len(h.s.values) {
		return
	}
	step := opts.Model.Step
	if step <= 0 {
		step = (opts.Model.Max - opts.Model.Min) / 100
	}
	h.stepTo(opts, k, h.s.values[k]+float64(dir)*step, window, cx)
}
