// Package textinput provides TextInput, a single-line text input view for gpui-go, and Model,
// the editing state behind it.
//
// Upstream GPUI has no text input (Zed's editor lives in a separate crate), so this package is a
// gpui-go addition built on gpui's EntityInputHandler, clipboard and focus APIs. It handles
// caret movement by grapheme and by UAX #29 word, Shift and mouse selection, double- and
// triple-click, clipboard shortcuts, word deletion, an optional rune cap, a placeholder,
// horizontal scrolling, caret blinking (solid while App.ReduceMotion is set), IME preedit
// through the platform input handler, and an accessibility node with RoleTextInput and the
// current value.
//
// Create the view inside cx.New, render it as a child and subscribe to its events:
//
//	input := cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput {
//		return textinput.New(cx, textinput.Options{Placeholder: "Name", MaxRunes: 24})
//	})
//	sub := cx.Subscribe(input, func(this *View, _ gpui.Entity[textinput.TextInput], ev *textinput.SubmittedEvent, cx *gpui.Context[View]) {
//		this.save(ev.Text)
//	})
//
// Keys are handled in the input's own key-down listener, so no key bindings are needed. Tab and
// keys the input does not use keep propagating. A host sees keys first through
// SetKeyInterceptor, or through CaptureKeyDown on an ancestor element.
package textinput
