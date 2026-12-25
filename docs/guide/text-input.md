# Text input

Package `textinput` adds a single-line or multi-line text field. Upstream GPUI has none (Zed's editor is a separate crate), so this is a gpui-go addition rather than a port. The snippet below is in [snippets/textinput](snippets/textinput/), with a test in [form_test.go](snippets/textinput/form_test.go). A runnable demo is `go run ./examples/text_input`.

## Create and render

`textinput.New` builds the view; call it inside `cx.New`. Render it with `Child(input.Clone())` and release the entity in your `Drop`.

```go
name := cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput {
	return textinput.New(cx, textinput.Options{
		Placeholder: "Preset name",
		MaxRunes:    24,
		AriaLabel:   "Preset name",
	})
})
```

`Options`:

| Field | Meaning |
|---|---|
| `Text`, `Placeholder` | initial text and the hint shown while empty |
| `MaxRunes` | rune cap; 0 means none. Typed and pasted text is cut on a grapheme boundary |
| `Multiline`, `NoSoftWrap` | enable multi-line editing (Enter inserts `\n`, Cmd/Ctrl+Enter submits; soft-wraps unless `NoSoftWrap` is set) |
| `Password`, `Mask` | mask rendered text with `Mask` (`'•'` by default when `Password` is true); blocks copy/cut and redacts accessibility output |
| `ReadOnly` | keeps focus, selection and copy working while blocking edits, undo/redo, IME and mutating accessibility actions |
| `Disabled` | removes the field from tab navigation, ignores interaction and hides the caret |
| `Style` | colours and hooks, see below |
| `ID` | element id, also the accessibility node id; defaults to one derived from the focus handle |
| `AriaLabel` | accessible name |
| `NoTabStop`, `TabIndex` | tab navigation (the field is a tab stop by default) |

Change it later with `SetText` (no `ChangedEvent`; the IME is updated on the next render), `SetPlaceholder`, `SetMaxRunes`, `SetStyle`, `SetAriaLabel`, `SetMask`, `SetPassword`, `SetReadOnly`, `SetDisabled`, `Undo`, `Redo`, `SelectAll`, `SetSelection` and `Focus`, all through `input.Update`. Inspect state with `IsMasked`, `ReadOnly`, `Disabled`, `CanUndo` and `CanRedo`.

## Events

The input emits three events. Subscribe with `cx.Subscribe`:

- `ChangedEvent{Text}`: the text changed through typing, paste, cut, undo/redo, IME or an accessibility mutation request.
- `SubmittedEvent{Text}`: Enter in single-line mode, or Cmd/Ctrl+Enter in multi-line mode, outside an IME composition. Enter stops there.
- `CancelledEvent{}`: Escape, outside an IME composition. Escape keeps propagating, so an ancestor can still close a dialog.

```go
cx.Subscribe(name, func(f *Form, _ gpui.Entity[textinput.TextInput], ev *textinput.SubmittedEvent, cx *gpui.Context[Form]) {
	f.saved = ev.Text
	cx.Notify()
})
```

## Keys

The input handles keys in its own key-down listener, so the app does not need to register any key bindings for it:

| Keys (Linux, Windows) | macOS | Action |
|---|---|---|
| Left, Right | same | move one grapheme; collapse a selection |
| Ctrl+Left, Ctrl+Right | Alt+Left, Alt+Right | move by word |
| Home, End | Cmd+Left, Cmd+Right, Home, End | start, end |
| Shift + any of the above | same | extend the selection |
| Ctrl+A, C, X, V | Cmd+A, C, X, V | select all, copy, cut, paste |
| Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y | Cmd+Z, Cmd+Shift+Z | undo, redo |
| Ctrl+Insert, Shift+Insert, Shift+Delete | | copy, paste, cut |
| Backspace, Delete | same | delete a grapheme or the selection |
| Ctrl+Backspace, Ctrl+Delete | Alt+Backspace, Alt+Delete, Cmd+Backspace | delete a word (Cmd: to the line start) |
| Up, Down, PageUp, PageDown (multi-line) | same (Cmd+Up/Down: document start/end) | move vertically preserving target X |
| Ctrl+Home, Ctrl+End (multi-line) | Cmd+Up, Cmd+Down | document start, end |
| | Ctrl+Cmd+Space | character palette |

In single-line mode, pasted text has its line breaks removed and tabs turned into spaces; in multi-line mode, `\r\n` and `\r` normalize to `\n`. Typed text goes through the platform input handler, which is also how IME preedit and commit arrive. Tab, and in single-line mode Up and Down, keep propagating so focus traversal (D-TABNAV) and host keys still work.

To handle a key before the input does, install an interceptor. Return true to consume the key. The form in the snippet moves on when Down is pressed:

```go
weak := cx.WeakEntity()
name.Update(cx, func(t *textinput.TextInput, _ *gpui.Context[textinput.TextInput]) {
	t.SetKeyInterceptor(func(ev *gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.App) bool {
		if ev.Keystroke.Key != "down" {
			return false
		}
		_ = weak.Update(cx, func(f *Form, cx *gpui.Context[Form]) {
			f.jumped = true
			cx.Notify()
		})
		return true
	})
})
```

The interceptor runs outside the input's update, so it may update the input. `CaptureKeyDown` on an ancestor element also sees keys first.

Two dispatch rules matter for hosts:

- Key bindings run before any key-down listener. A binding on Enter, Escape or a letter that matches while the field is focused takes the key away from the field, so scope such bindings to a key context the field is not in, or check focus in the handler.
- A typed character reaches the platform input handler only after every key-down listener on the focus path has let it through. An ancestor's `OnKeyDown` therefore sees each character typed into the field. If the ancestor uses plain letters as shortcuts, skip them while a field is focused.

## Mouse

A click places the caret, Shift-click extends the selection, dragging selects (also when the pointer leaves the field), a double click selects a word (and dragging extends word-by-word), and a triple click selects all in single-line mode or selects a line (and dragging extends line-by-line) in multi-line mode. Multi-line fields scroll vertically on wheel events.

## Styling

Nothing is themed by default. The font, size and text colour come from the inherited text style, so set them on an ancestor or in `Container`. `Style` holds the rest:

- `TextColor`, `PlaceholderColor`, `SelectionColor`, `CaretColor`: unset colours derive from the text colour (placeholder at 50% opacity, selection at 25%).
- `CaretWidth`: 1.5px when zero.
- `Container(el, state)`: styles the outer element. `state.Focused`, `state.Empty`, `state.ReadOnly`, `state.Disabled` and `state.Masked` let it adapt styling or hide controls.
- `Prefix`, `Suffix`: optional elements before and after the text, such as a search icon or a clear button.

```go
Style: textinput.Style{
	PlaceholderColor: gpui.Some(gpui.Rgb(0x888888).ToHsla()),
	SelectionColor:   gpui.Some(gpui.NewRgba(0x3584e455).ToHsla()),
	Container: func(el *gpui.Stateful[*gpui.Div], state textinput.State) *gpui.Stateful[*gpui.Div] {
		border := gpui.Rgb(0x444444)
		if state.Focused {
			border = gpui.Rgb(0x3584e4)
		}
		return el.H(gpui.Px(32)).Px(gpui.Px(8)).Border1().BorderColor(border).Rounded(gpui.Px(4))
	},
},
```

Long text scrolls sideways to keep the caret visible and is clipped to the field.

## Caret blink

The caret blinks every `textinput.BlinkInterval` (500ms) while the field is focused and stays solid for one interval after each key or click. When `App.ReduceMotion` is set, the caret is solid and no timer runs.

## Accessibility

The field reports `RoleTextInput` (`RoleMultilineTextInput` when multi-line, `RolePasswordInput` when masked) with its value (redacted when masked), placeholder, label, read-only and disabled flags. It emits `RoleTextRun` synthetic children (chunked to at most 255 characters per run and linked with `PreviousOnLine`/`NextOnLine`) with scaled bounds, character geometry, word starts and `TextSelection`, and handles `ActionSetValue`, `ActionSetTextSelection` and `ActionReplaceSelectedText`.

## The editing model

`textinput.Model` holds the text, the selection, the IME marked range and bounded undo/redo history (`Undo`, `Redo`, `CanUndo`, `CanRedo`, `Checkpoint`, `ClearHistory`), with no gpui dependency. Use `NewModel` for single-line or `NewMultilineModel` for multi-line (`LineStart`, `LineEnd`, `SelectLineAt`, `MoveLineStart`, `MoveLineEnd`, `MoveLine`, `LineCol`, `OffsetAtLineCol`, `DeleteToLineStart`). Offsets are UTF-8 byte offsets; `ToUTF16` and `FromUTF16` convert for platform APIs.

## Testing

Drive the field with a `VisualTestContext`: focus it, then use `SimulateInput` for text and `SimulateKeystrokes` for keys (on macOS, word deletion uses `alt-backspace` instead of `ctrl-backspace`):

```go
view, cx := tc.Cx().AddWindowView(NewForm)
defer view.Release()
cx.SimulateInput("Night mode")
wordDelete := "ctrl-backspace"
if runtime.GOOS == "darwin" {
	wordDelete = "alt-backspace"
}
cx.SimulateKeystrokes(wordDelete + " enter")
```
