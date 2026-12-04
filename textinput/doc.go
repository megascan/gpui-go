// Package textinput provides TextInput, a single-line or multi-line text input view for
// gpui-go, and Model, the editing state behind it.
//
// Upstream GPUI has no text input (Zed's editor lives in a separate crate), so this package is a
// gpui-go addition built on gpui's EntityInputHandler, clipboard and focus APIs. It handles
// caret movement by grapheme and by UAX #29 word, Shift and mouse selection, double-click
// word-drag and triple-click line-drag selection, clipboard shortcuts, bounded undo/redo with
// edit coalescing, word deletion, an optional rune cap, password masking, read-only and disabled
// states, multi-line editing with soft wrapping and scrolling, a placeholder, caret blinking
// (solid while App.ReduceMotion is set), IME preedit through the platform input handler, and
// accessibility nodes with RoleTextRun children, caret/selection reporting and text actions.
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
