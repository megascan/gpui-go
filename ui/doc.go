// Package ui provides unstyled-by-default accessible form and chrome primitives
// built on gpui and a11y: Button, Checkbox, Switch, Scrollbar, Tooltip, and VirtualGrid.
//
// Each primitive handles interaction, keyboard activation, tab stops, and accessibility
// roles while delegating visual styling to Style hooks that receive interaction state
// including Focused, FocusVisible (keyboard-initiated focus via Window.LastInputWasKeyboard),
// and Disabled. Animated primitives such as Switch respect App.ReduceMotion automatically.
package ui
