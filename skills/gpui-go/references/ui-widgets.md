# UI widgets (Go-only packages)

gpui-go ships four top-level UI widget packages not present in upstream Rust GPUI. Prefer these built-in primitives over hand-rolling inputs, controls, scrollbars, or sticky headers.

## Contents
- Package overview
- textinput (`github.com/megascan/gpui-go/textinput`)
- slider (`github.com/megascan/gpui-go/slider`)
- sticky (`github.com/megascan/gpui-go/sticky`)
- ui (`github.com/megascan/gpui-go/ui`)
- Ownership and `Release()` summary

## Package overview

| Package | What it provides | State model | Full guide / example |
|---|---|---|---|
| `textinput` | Single-line and multi-line text field (`TextInput` view + pure `Model`) | `gpui.Entity[textinput.TextInput]` | `docs/guide/text-input.md`, `examples/text_input` |
| `slider` | Single, range, or nested multi-thumb horizontal slider + pure `Model` | `slider.Handle` (non-entity) | `docs/guide/slider.md`, `examples/slider` |
| `sticky` | Scrolling sections with pinned top headers | `sticky.Handle` (non-entity) | `docs/guide/lists-and-scrolling.md#pinned-section-headers`, `examples/sticky` |
| `ui` | Unstyled accessible `Button`, `Checkbox`, `Switch`, `Scrollbar`, `Tooltip`, `VirtualGrid` | Stateless or handle (`ScrollbarHandle`, `VirtualGridState`) | `docs/guide/ui-primitives.md`, `examples/ui_primitives` |

## textinput (`github.com/megascan/gpui-go/textinput`)

Single- and multi-line text field built on `EntityInputHandler`, clipboard, and focus APIs. Never build a text field by collecting characters in `OnKeyDown`.

- **Create & render**: Create inside `cx.New` with `textinput.New(cx, textinput.Options{...})`, store the `gpui.Entity[textinput.TextInput]`, render with `Child(input.Clone())`, and release it in `Drop(cx *gpui.App)`.
- **Key `Options`**: `Text`, `Placeholder`, `MaxRunes`, `Multiline`, `NoSoftWrap`, `Password`, `Mask`, `ReadOnly`, `Disabled`, `Style`, `ID`, `AriaLabel`, `NoTabStop`, `TabIndex`.
- **Events** (via `cx.Subscribe`):
  - `ChangedEvent{Text}`: typing, paste, cut, undo/redo, IME, or a11y mutation.
  - `SubmittedEvent{Text}`: Enter (single-line) or Cmd/Ctrl+Enter (multi-line) outside IME composition.
  - `CancelledEvent{}`: Escape outside IME composition (keeps propagating so enclosing dialogs can close).
- **Keyboard & interception**: Handles grapheme/word navigation, Shift/mouse/double-click/triple-click selection, clipboard shortcuts, bounded undo/redo, and IME preedit without app key bindings. Tab (and Up/Down in single-line mode) keep propagating. Use `SetKeyInterceptor(func(*gpui.KeyDownEvent, *gpui.Window, *gpui.App) bool)` or ancestor `CaptureKeyDown` to intercept keys first.
- **Styling**: Unstyled by default; inherits text style. `textinput.Style` offers `TextColor`, `PlaceholderColor`, `SelectionColor`, `CaretColor`, `CaretWidth`, `Container(el *gpui.Stateful[*gpui.Div], state textinput.State)`, `Prefix`, and `Suffix`. Caret blink respects `App.ReduceMotion()`.
- **Accessibility & pure model**: Emits `RoleTextInput`/`RoleMultilineTextInput`/`RolePasswordInput` with `RoleTextRun` children and text actions. `textinput.Model` (`NewModel` / `NewMultilineModel`) is pure and testable without a window.

See `docs/guide/text-input.md` for the full walkthrough.

## slider (`github.com/megascan/gpui-go/slider`)

Horizontal slider supporting one or more ordered thumbs (single value, min/max range, or nested limits).

- **Handle & values**: Not an entity. Create `slider.NewHandle()` once, store the `slider.Handle` on the view (copies share state; zero value panics), and pass sorted `Options.Values` on every render. Update your own values from `OnChange` / `OnCommit` (capture `cx.WeakEntity()`).
- **Release**: `slider.Handle` owns one `gpui.FocusHandle` per thumb. Call `handle.Release()` in your view's `Drop(cx *gpui.App)` (required for clean strict leak checks in tests; handle remains usable afterwards).
- **Signature**: `slider.New(h slider.Handle, opts slider.Options, window *gpui.Window, cx *gpui.App) *gpui.Stateful[*gpui.Div]`.
- **Model & rules**: `slider.Model{Min, Max, Step, Relation}`. `Relation(mover, other int) slider.Rule` returns `Swap` (default), `Push`, or `Stop` (records a `Rejection`, calls `OnReject`, marks `ThumbState.Rejected`). `slider.Nested(n)` builds outer-push / inner-stop rules. `Model.Move` is pure.
- **Callbacks**: `OnChange(values, thumb, window, cx)`, `OnCommit(values, window, cx)`, `OnReset(thumb, window, cx)` (double-click on thumb), `OnReject(rejection, window, cx)`.
- **Keyboard, pointer & a11y**: Smooth drag with capture-phase move/release and `SnapDuration` ease on release (instant under `App.ReduceMotion()`). Each thumb is a tab stop with `a11y.RoleSlider`, supporting Left/Right/Up/Down, PageUp/PageDown, Home/End, optional `Options.Wheel` (when focused), and Increment/Decrement/SetValue a11y actions. `Disabled` removes thumbs from tab order and ignores input. `Handle.Focus(i, window, cx)` focuses thumb `i` in tests.
- **Style hooks**: `slider.Style` (`Height`, `ThumbSize`, `Track`, `Fill`, `Zone`, `Tick`, `Thumb`, `Container`). `State` and `ThumbState` expose `Focused`, `FocusVisible`, `Dragging`, `Rejected`, and `Disabled`.

See `docs/guide/slider.md` for the full walkthrough.

## sticky (`github.com/megascan/gpui-go/sticky`)

Scrolling list of sections whose active header stays pinned at the top of the viewport and is pushed off by the next section header.

- **Handle**: Create `sticky.NewHandle()` once and store `sticky.Handle` on the view (copies share state; zero value panics; no `Release()` needed). Methods: `Scroll() gpui.ScrollHandle`, `Pinned() (sticky.Pin, bool)`, `ScrollToSection(i int)`.
- **Signature**: `sticky.New(h sticky.Handle, opts sticky.Options) *gpui.Stateful[*gpui.Div]`.
- **Options & sections**: `sticky.Options{ID, Sections, ScrollPadding, List}` where each `sticky.Section` has `Header func(pinned bool) gpui.IntoElement` and `Rows []gpui.IntoElement`.
- **Pitfalls & layout**:
  - Give the returned element a bounded height (`H(...)` or `Flex1()` inside a bounded parent), like any scroll container.
  - `Header` runs twice for the pinned section (`pinned == false` in the list, `pinned == true` in the overlay). Return the same structure and give it an **opaque background** so scrolling rows do not show through.
  - Top scroll padding automatically includes the tallest header plus `Options.ScrollPadding` so keyboard focus reveal keeps rows below the pinned header.
  - Put rounded borders on a wrapper around `sticky.New` (the pinned overlay clips to a rectangle).
  - `sticky.Compute(spans, scrollTop)` exposes the pure pinning math.

See `docs/guide/lists-and-scrolling.md#pinned-section-headers` for details.

## ui (`github.com/megascan/gpui-go/ui`)

Unstyled-by-default accessible form and chrome primitives built on `gpui` and `a11y`.

### Shared pattern
- Each interactive control (`Button`, `Checkbox`, `Switch`) manages ARIA roles/attributes, tab stops, and keyboard activation, delegating visuals to `Style` hooks whose state struct carries `Disabled`, `Focused`, and `FocusVisible` (keyboard-initiated focus via `Window.LastInputWasKeyboard`).
- Pass an optional `*gpui.FocusHandle` to read focus state or call `window.Focus` directly; omit it to let `Div.Focusable()` manage a tab stop automatically.

### Primitives

| Primitive | Signature / state | Keyboard & ARIA | Styling hooks |
|---|---|---|---|
| `Button` | `ui.Button(ui.ButtonOptions, window, cx)` | `RoleButton` (or `RoleDefaultButton` when `Default: true`), `AriaDisabled`, optional `Pressed`/`Expanded`/`HasPopup`. Activates on click, Enter, Space, `a11y.ActionClick`. `Disabled` leaves tab order. | `ButtonStyle{Container}` |
| `Checkbox` | `ui.Checkbox(ui.CheckboxOptions, window, cx)` | Tri-state `ui.Unchecked`/`Checked`/`Indeterminate` (`Next()`, `Toggled()`). Toggles on click, Space, `a11y.ActionClick` (Enter propagates for form submit). | `CheckboxStyle{Container, Box}` |
| `Switch` | `ui.Switch(ui.SwitchOptions, window, cx)` | `RoleSwitch`, `AriaToggled`. Toggles on click, Space, Enter, `a11y.ActionClick`. Thumb uses `gpui.WithSpring` and snaps under `App.ReduceMotion()`. | `SwitchStyle{TrackWidth, TrackHeight, ThumbInset, Container, Track, Thumb}` |
| `Scrollbar` | `ui.Scrollbar(h ui.ScrollbarHandle, ui.ScrollbarOptions, window, cx)` | Draggable track/thumb using capture-phase mouse listeners; `AutoHide` defaults to `true`. Adapters: `ui.ScrollableHandle(h)`, `ui.ScrollableUniformList(h)`, `ui.ScrollableList(s)` (stabilizes list extent via `ScrollableDragHooks`). Pure geometry: `ScrollbarMetrics`, `ScrollbarOffsetForThumb`. | `ScrollbarStyle{Thickness, Container, Track, Thumb}` |
| `Tooltip` | `ui.WithTooltip(el, text, opts...)` | Attaches `gpui.AnchoredTooltipOptions()` with `a11y.RoleTooltip`. Options: `TooltipPlacement`, `TooltipDelay`, `TooltipStyleOpt`, `TooltipShortcut`, `TooltipHoverable`. Also `ui.TooltipView`, `ui.TextTooltip`, `ui.TooltipWithShortcut`. | `TooltipStyle{Container, Shortcut}` |
| `VirtualGrid` | `ui.VirtualGrid(id, &state, itemCount, renderItem)` | Responsive multi-column virtualized grid backed by `gpui.List` + `gpui.ListState` (`OnSizeChanged` updates column count and remeasures). Create with `ui.NewVirtualGridState(count, minColW, gap)` + optional `.WithEstimatedRowHeight(fn)`. Pair `ui.ScrollableList(state.ListState())` with `ui.Scrollbar`. | Returns `*gpui.Stateful[*gpui.Div]` |

See `docs/guide/ui-primitives.md` for full examples.

## Ownership and `Release()` summary

| Type | How to create | Needs `Release()` in `Drop`? |
|---|---|---|
| `gpui.Entity[textinput.TextInput]` | `cx.New(func(cx) { return textinput.New(cx, opts) })` | Yes (`input.Release()`), and pass `input.Clone()` to `Child(...)` |
| `slider.Handle` | `slider.NewHandle()` | Yes (`h.Release()` frees per-thumb focus handles) |
| `sticky.Handle` | `sticky.NewHandle()` | No (wraps `gpui.ScrollHandle`) |
| `ui.ScrollbarHandle` | `ui.NewScrollbarHandle()` | No |
| `ui.VirtualGridState` | `ui.NewVirtualGridState(...)` | Yes (`state.Release()` forwards to backing `gpui.ListState.Release()`) |
| Optional `*gpui.FocusHandle` passed to `ui.Button`/`Checkbox`/`Switch` | `cx.FocusHandle()` | Yes (caller owns and releases its focus handle) |
