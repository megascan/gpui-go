package ui

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// ButtonState is passed to ButtonStyle hooks.
type ButtonState struct {
	Disabled bool
	// Focused is true when the button has focus (requires a non-nil window and cx
	// for auto-managed focus).
	Focused bool
	// FocusVisible is true when Focused follows keyboard input. Enabled controls
	// also attach DefaultFocusRing via container .FocusVisible(...).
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
func Button(opts ButtonOptions, window *gpui.Window, cx *gpui.App) *gpui.Stateful[*gpui.Div] {
	role := a11y.RoleButton
	if opts.Default {
		role = a11y.RoleDefaultButton
	}
	el := gpui.NewDiv().
		ID(opts.ID).
		Role(role).
		AriaDisabled(opts.Disabled).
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
	el, focused, focusVisible = applyFocus(el, opts.ID, opts.FocusHandle, opts.TabIndex, opts.Disabled, window, cx)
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

type uiAutoFocusHandle struct {
	handle gpui.FocusHandle
}

func (h uiAutoFocusHandle) DropElementState() {
	h.handle.Release()
}

func applyFocus(
	el *gpui.Stateful[*gpui.Div],
	id gpui.ElementID,
	handle *gpui.FocusHandle,
	tabIndex gpui.Option[int],
	disabled bool,
	window *gpui.Window,
	cx *gpui.App,
) (*gpui.Stateful[*gpui.Div], bool, bool) {
	if handle != nil {
		if disabled {
			*handle = (*handle).WithTabStop(false)
			return el.TabStop(false), false, false
		}
		*handle = (*handle).WithTabStop(true)
		if idx, ok := tabIndex.Get(); ok {
			*handle = (*handle).WithTabIndex(idx)
		}
		el = applyDefaultFocusRing(el.TrackFocus(*handle))
		focused := window != nil && handle.IsFocused(window)
		focusVisible := focused && window.LastInputWasKeyboard()
		return el, focused, focusVisible
	}
	if disabled {
		return el.TabStop(false), false, false
	}
	if window != nil && cx != nil {
		idx := 0
		if v, ok := tabIndex.Get(); ok {
			idx = v
		}
		h := window.WithGlobalID(id, func(globalID *gpui.GlobalElementID, window *gpui.Window) gpui.FocusHandle {
			return window.WithElementState(globalID, func(state gpui.Option[uiAutoFocusHandle], _ *gpui.Window) (gpui.FocusHandle, uiAutoFocusHandle) {
				var auto uiAutoFocusHandle
				if existing, ok := state.Get(); ok {
					auto = existing
				} else {
					auto = uiAutoFocusHandle{handle: cx.FocusHandle()}
				}
				auto.handle = auto.handle.WithTabStop(true).WithTabIndex(idx)
				return auto.handle.Clone(), auto
			})
		})
		defer h.Release()
		el = applyDefaultFocusRing(el.TrackFocus(h))
		focused := h.IsFocused(window)
		focusVisible := focused && window.LastInputWasKeyboard()
		return el, focused, focusVisible
	}
	el = el.Focusable().TabStop(true)
	if idx, ok := tabIndex.Get(); ok {
		el = el.TabIndex(idx)
	}
	el = applyDefaultFocusRing(el)
	return el, false, false
}
