package ui

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

const (
	defaultSwitchTrackWidth  = gpui.Pixels(36)
	defaultSwitchTrackHeight = gpui.Pixels(20)
	defaultSwitchThumbInset  = gpui.Pixels(2)
)

// SwitchState is passed to SwitchStyle hooks.
type SwitchState struct {
	Checked  bool
	Disabled bool
	Focused  bool
	// FocusVisible is true when Focused follows keyboard input.
	FocusVisible bool
}

// SwitchStyle configures how Switch draws its container, track, and sliding thumb.
type SwitchStyle struct {
	// TrackWidth is the width of the switch track; defaults to 36px.
	TrackWidth gpui.Pixels
	// TrackHeight is the height of the switch track; defaults to 20px.
	TrackHeight gpui.Pixels
	// ThumbInset is the gap between the track edge and the thumb; defaults to 2px.
	ThumbInset gpui.Pixels
	// Container styles the switch root element after its interaction and ARIA setup.
	Container func(*gpui.Stateful[*gpui.Div], SwitchState) *gpui.Stateful[*gpui.Div]
	// Track builds the background track element; nil uses a minimal neutral track.
	Track func(SwitchState) gpui.IntoElement
	// Thumb builds the sliding thumb element; nil uses a minimal circular thumb.
	Thumb func(SwitchState) gpui.IntoElement
}

// SwitchOptions configure a single Switch render.
type SwitchOptions struct {
	ID          gpui.ElementID
	Checked     bool
	Label       string
	LabelEl     gpui.IntoElement
	AriaLabel   string
	FocusHandle *gpui.FocusHandle
	TabIndex    gpui.Option[int]
	Disabled    bool
	OnChange    func(checked bool, window *gpui.Window, cx *gpui.App)
	Style       SwitchStyle
}

// Switch builds an accessible toggle switch element. Space, Enter, pointer click, and
// a11y.ActionClick toggle it; thumb motion respects App.ReduceMotion.
func Switch(opts SwitchOptions, window *gpui.Window, _ *gpui.App) *gpui.Stateful[*gpui.Div] {
	toggled := a11y.ToggledFalse
	if opts.Checked {
		toggled = a11y.ToggledTrue
	}
	el := gpui.NewDiv().
		ID(opts.ID).
		Role(a11y.RoleSwitch).
		AriaToggled(toggled).
		AriaDisabled(opts.Disabled).
		MinW(gpui.Px(24)).
		MinH(gpui.Px(24)).
		Flex().
		FlexRow().
		ItemsCenter().
		Gap(gpui.Px(8))
	if label := firstNonEmpty(opts.AriaLabel, opts.Label); label != "" {
		el = el.AriaLabel(gpui.SharedString(label))
	}
	var focused, focusVisible bool
	el, focused, focusVisible = applyFocus(el, opts.FocusHandle, opts.TabIndex, opts.Disabled, window)
	if !opts.Disabled {
		el = el.CursorPointer()
		if opts.OnChange != nil {
			next := !opts.Checked
			onChange := opts.OnChange
			el = el.OnClick(func(_ *gpui.ClickEvent, window *gpui.Window, cx *gpui.App) {
				onChange(next, window, cx)
			})
		}
	}
	state := SwitchState{
		Checked:      opts.Checked,
		Disabled:     opts.Disabled,
		Focused:      focused,
		FocusVisible: focusVisible,
	}
	trackW := opts.Style.TrackWidth
	if trackW <= 0 {
		trackW = defaultSwitchTrackWidth
	}
	trackH := opts.Style.TrackHeight
	if trackH <= 0 {
		trackH = defaultSwitchTrackHeight
	}
	inset := opts.Style.ThumbInset
	if inset <= 0 {
		inset = defaultSwitchThumbInset
	}
	thumbSize := max(trackH-2*inset, gpui.Px(4))
	travel := max(trackW-thumbSize-2*inset, gpui.Px(0))
	targetX := gpui.Px(0)
	if opts.Checked {
		targetX = travel
	}

	trackBox := gpui.NewDiv().
		FlexNone().
		Relative().
		W(trackW).
		H(trackH)
	var trackEl gpui.IntoElement
	if opts.Style.Track != nil {
		trackEl = opts.Style.Track(state)
	} else {
		trackEl = defaultSwitchTrack(state, trackH, window)
	}
	if trackEl != nil {
		trackBox = trackBox.Child(gpui.NewDiv().Absolute().Inset0().Child(trackEl))
	}

	var thumbEl gpui.IntoElement
	if opts.Style.Thumb != nil {
		thumbEl = opts.Style.Thumb(state)
	} else {
		thumbEl = defaultSwitchThumb(state, thumbSize, window)
	}
	if thumbEl != nil {
		holder := gpui.NewDiv().
			Absolute().
			Top(inset).
			Size(thumbSize).
			Flex().
			ItemsCenter().
			JustifyCenter().
			Child(thumbEl)
		spring := gpui.NewSpringAnimation(gpui.NewSpringConfig(500, 36, 1)).To(targetX)
		animated := gpui.WithSpring(holder, gpui.ElementIDName("switch-thumb"), spring, func(d *gpui.Div, x gpui.Pixels) *gpui.Div {
			return d.Left(inset + x)
		})
		trackBox = trackBox.Child(animated)
	}

	el = el.Child(trackBox)
	if opts.LabelEl != nil {
		el = el.Child(opts.LabelEl)
	} else if opts.Label != "" {
		el = el.Child(gpui.NewDiv().ChildText(opts.Label))
	}
	if opts.Style.Container != nil {
		el = opts.Style.Container(el, state)
	}
	return el
}

func defaultSwitchTrack(state SwitchState, height gpui.Pixels, window *gpui.Window) gpui.IntoElement {
	light := isLightAppearance(window)
	bg := gpui.Rgb(0x2a2f3a)
	border := gpui.Rgb(0x8c94a3)
	if light {
		bg = gpui.Rgb(0x596070)
		border = bg
	}
	if state.Checked {
		bg = gpui.Rgb(0x1b6ec2)
		border = bg
	}
	if state.Disabled {
		bg.A = 0.4
		border.A = 0.4
	}
	return gpui.NewDiv().SizeFull().Rounded(height / 2).Bg(bg).Border1().BorderColor(border)
}

func defaultSwitchThumb(state SwitchState, size gpui.Pixels, _ *gpui.Window) gpui.IntoElement {
	bg := gpui.Rgb(0xffffff)
	if state.Disabled {
		bg.A = 0.6
	}
	return gpui.NewDiv().Size(size).Rounded(size / 2).Bg(bg)
}
