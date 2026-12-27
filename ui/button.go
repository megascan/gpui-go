package ui

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// ButtonState is passed to ButtonStyle hooks.
type ButtonState struct {
	Disabled bool
	Focused  bool
	// FocusVisible is true when Focused follows keyboard input.
	FocusVisible bool
}

// ButtonStyle configures how Button draws its container.
type ButtonStyle struct {
	// Container styles the button root element after its interaction and ARIA setup.
	Container func(*gpui.Stateful[*gpui.Div], ButtonState) *gpui.Stateful[*gpui.Div]
}

// ButtonOptions configure a single Button render.
type ButtonOptions struct {
	ID          gpui.ElementID
	Label       string
	Child       gpui.IntoElement
	Children    []gpui.IntoElement
	AriaLabel   string
	FocusHandle *gpui.FocusHandle
	TabIndex    gpui.Option[int]
	Disabled    bool
	// Default reports a11y.RoleDefaultButton instead of a11y.RoleButton.
	Default  bool
	Pressed  gpui.Option[bool]
	Expanded gpui.Option[bool]
	HasPopup gpui.Option[a11y.HasPopup]
	OnClick  func(ev *gpui.ClickEvent, window *gpui.Window, cx *gpui.App)
	Style    ButtonStyle
}

// Button builds an accessible button element from opts.
func Button(opts ButtonOptions, window *gpui.Window, _ *gpui.App) *gpui.Stateful[*gpui.Div] {
	role := a11y.RoleButton
	if opts.Default {
		role = a11y.RoleDefaultButton
	}
	el := gpui.NewDiv().
		ID(opts.ID).
		Role(role).
		AriaDisabled(opts.Disabled).
		MinW(gpui.Px(24)).
		MinH(gpui.Px(24)).
		Flex().
		ItemsCenter().
		JustifyCenter()
	if label := firstNonEmpty(opts.AriaLabel, opts.Label); label != "" {
		el = el.AriaLabel(gpui.SharedString(label))
	}
	if pressed, ok := opts.Pressed.Get(); ok {
		if pressed {
			el = el.AriaToggled(a11y.ToggledTrue)
		} else {
			el = el.AriaToggled(a11y.ToggledFalse)
		}
	}
	if expanded, ok := opts.Expanded.Get(); ok {
		el = el.AriaExpanded(expanded)
	}
	if popup, ok := opts.HasPopup.Get(); ok {
		el = el.AriaHasPopup(popup)
	}
	var focused, focusVisible bool
	el, focused, focusVisible = applyFocus(el, opts.FocusHandle, opts.TabIndex, opts.Disabled, window)
	if !opts.Disabled {
		el = el.CursorPointer()
		if opts.OnClick != nil {
			el = el.OnClick(opts.OnClick)
		}
	}
	if opts.Label != "" {
		el = el.ChildText(opts.Label)
	}
	if opts.Child != nil {
		el = el.Child(opts.Child)
	}
	for _, child := range opts.Children {
		if child != nil {
			el = el.Child(child)
		}
	}
	if opts.Style.Container != nil {
		el = opts.Style.Container(el, ButtonState{
			Disabled:     opts.Disabled,
			Focused:      focused,
			FocusVisible: focusVisible,
		})
	}
	return el
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func isLightAppearance(window *gpui.Window) bool {
	if window == nil {
		return false
	}
	a := window.Appearance()
	return a == gpui.WindowAppearanceLight || a == gpui.WindowAppearanceVibrantLight
}

func defaultFocusRingColor(window *gpui.Window) gpui.Rgba {
	if isLightAppearance(window) {
		return gpui.Rgb(0x1b6ec2)
	}
	return gpui.Rgb(0x7ab4f5)
}

func applyDefaultFocusVisible(el *gpui.Stateful[*gpui.Div], window *gpui.Window) *gpui.Stateful[*gpui.Div] {
	ring := defaultFocusRingColor(window)
	return el.FocusVisible(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
		s.BoxShadow = gpui.Some([]gpui.BoxShadow{
			gpui.NewBoxShadow(0, 0, ring.ToHsla()).SpreadRadius(gpui.Px(2)).ClipOutside(),
		})
		return s
	})
}

func applyFocus(
	el *gpui.Stateful[*gpui.Div],
	handle *gpui.FocusHandle,
	tabIndex gpui.Option[int],
	disabled bool,
	window *gpui.Window,
) (*gpui.Stateful[*gpui.Div], bool, bool) {
	if handle != nil {
		if disabled {
			(*handle).WithTabStop(false)
			return el.TabStop(false), false, false
		}
		h := (*handle).WithTabStop(true)
		if idx, ok := tabIndex.Get(); ok {
			h = h.WithTabIndex(idx)
		}
		el = applyDefaultFocusVisible(el.TrackFocus(h), window)
		focused := window != nil && h.IsFocused(window)
		focusVisible := focused && window.LastInputWasKeyboard()
		return el, focused, focusVisible
	}
	if disabled {
		return el.TabStop(false), false, false
	}
	el = el.Focusable().TabStop(true)
	if idx, ok := tabIndex.Get(); ok {
		el = el.TabIndex(idx)
	}
	el = applyDefaultFocusVisible(el, window)
	return el, false, false
}
