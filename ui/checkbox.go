package ui

import (
	"fmt"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// CheckState is the tri-state value of a Checkbox.
type CheckState uint8

const (
	// Unchecked is the unchecked state.
	Unchecked CheckState = iota
	// Checked is the checked state.
	Checked
	// Indeterminate is the mixed state.
	Indeterminate
)

// Next returns the next state when toggled: Unchecked and Indeterminate become Checked; Checked becomes Unchecked.
func (s CheckState) Next() CheckState {
	if s == Checked {
		return Unchecked
	}
	return Checked
}

// Toggled maps s to its accessibility toggle state.
func (s CheckState) Toggled() a11y.Toggled {
	switch s {
	case Checked:
		return a11y.ToggledTrue
	case Indeterminate:
		return a11y.ToggledMixed
	default:
		return a11y.ToggledFalse
	}
}

// String returns the variant name.
func (s CheckState) String() string {
	switch s {
	case Unchecked:
		return "Unchecked"
	case Checked:
		return "Checked"
	case Indeterminate:
		return "Indeterminate"
	default:
		return fmt.Sprintf("CheckState(%d)", uint8(s))
	}
}

// CheckboxState is passed to CheckboxStyle hooks.
type CheckboxState struct {
	CheckState CheckState
	Disabled   bool
	// Focused is true when the checkbox has focus. Render-time Focused and
	// FocusVisible booleans require an explicit FocusHandle; container
	// .FocusVisible(...) styling (including the default focus ring) works for
	// both explicit and auto-managed focus.
	Focused bool
	// FocusVisible is true when Focused follows keyboard input. Requires an
	// explicit FocusHandle; use container .FocusVisible(...) for auto-managed
	// focus.
	FocusVisible bool
}

// CheckboxStyle configures how Checkbox draws its container and check indicator.
type CheckboxStyle struct {
	// Container styles the checkbox root element after its interaction and ARIA setup.
	Container func(*gpui.Stateful[*gpui.Div], CheckboxState) *gpui.Stateful[*gpui.Div]
	// Box builds the check indicator element; nil uses a minimal neutral indicator.
	Box func(CheckboxState) gpui.IntoElement
}

// CheckboxOptions configure a single Checkbox render.
type CheckboxOptions struct {
	ID          gpui.ElementID
	State       CheckState
	Label       string
	LabelEl     gpui.IntoElement
	AriaLabel   string
	FocusHandle *gpui.FocusHandle
	TabIndex    gpui.Option[int]
	Disabled    bool
	OnChange    func(next CheckState, window *gpui.Window, cx *gpui.App)
	Style       CheckboxStyle
}

// Checkbox builds an accessible tri-state checkbox element. Per WAI-ARIA, Space, pointer click,
// and a11y.ActionClick toggle it; Enter does not toggle and continues to propagate.
func Checkbox(opts CheckboxOptions, window *gpui.Window, _ *gpui.App) *gpui.Stateful[*gpui.Div] {
	el := gpui.NewDiv().
		ID(opts.ID).
		Role(a11y.RoleCheckBox).
		AriaToggled(opts.State.Toggled()).
		AriaDisabled(opts.Disabled).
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
			next := opts.State.Next()
			onChange := opts.OnChange
			el = el.
				OnClick(func(ev *gpui.ClickEvent, window *gpui.Window, cx *gpui.App) {
					if ev.Kind == gpui.ClickEventKindKeyboard {
						return
					}
					onChange(next, window, cx)
				}).
				OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
					if ev.Keystroke.Key == "space" && !ev.Keystroke.Modifiers.Modified() {
						cx.StopPropagation()
						onChange(next, window, cx)
					}
				}).
				OnA11yAction(a11y.ActionClick, func(_ a11y.ActionData, window *gpui.Window, cx *gpui.App) {
					onChange(next, window, cx)
				})
		}
	}
	state := CheckboxState{
		CheckState:   opts.State,
		Disabled:     opts.Disabled,
		Focused:      focused,
		FocusVisible: focusVisible,
	}
	var box gpui.IntoElement
	if opts.Style.Box != nil {
		box = opts.Style.Box(state)
	} else {
		box = defaultCheckboxBox(state)
	}
	if box != nil {
		el = el.Child(box)
	}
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

func defaultCheckboxBox(state CheckboxState) gpui.IntoElement {
	border := gpui.Rgba{R: 0.55, G: 0.58, B: 0.64, A: 1}
	mark := gpui.Rgba{R: 0.9, G: 0.92, B: 0.96, A: 1}
	if state.Disabled {
		border.A = 0.4
		mark.A = 0.4
	}
	box := gpui.NewDiv().
		FlexNone().
		Size(gpui.Px(16)).
		Rounded(gpui.Px(3)).
		Border1().
		BorderColor(border).
		Flex().
		ItemsCenter().
		JustifyCenter()
	switch state.CheckState {
	case Checked:
		box = box.Child(gpui.NewDiv().Size(gpui.Px(8)).Rounded(gpui.Px(1.5)).Bg(mark))
	case Indeterminate:
		box = box.Child(gpui.NewDiv().W(gpui.Px(8)).H(gpui.Px(2)).Rounded(gpui.Px(1)).Bg(mark))
	}
	return box
}
