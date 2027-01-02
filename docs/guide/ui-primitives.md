# UI Primitives

Package `ui` (`github.com/megascan/gpui-go/ui`) provides unstyled-by-default accessible form and chrome primitives built on `gpui` and `a11y`: `Button`, `Checkbox`, `Switch`, `Scrollbar`, `Tooltip`, and `VirtualGrid`. The snippets below are in [snippets/ui](snippets/ui/), with tests in [ui_test.go](snippets/ui/ui_test.go). Run the demo with `go run ./examples/ui_primitives`.

## Pattern

Each primitive handles input, tab stops, keyboard activation, and ARIA roles while delegating visual styling to `Style` hooks. State structs carry `Disabled`, `Focused`, and `FocusVisible` (true only when focus followed keyboard input via `Window.LastInputWasKeyboard`).

Pass an optional `FocusHandle` to read focus state in your `Style` hooks or call `window.Focus` directly. Omit `FocusHandle` to let `Div.Focusable()` manage a tab stop automatically; `.Focus(...)` and `.FocusVisible(...)` style refinements work in both cases.

## Button

`ui.Button` sets `RoleButton` (or `RoleDefaultButton` when `Default` is true), `AriaDisabled`, and optional `Pressed`, `Expanded`, and `HasPopup` attributes. Clicking, pressing Enter or Space while focused, or dispatching `a11y.ActionClick` triggers `OnClick`. When `Disabled` is true, the button leaves the tab order and ignores all input.

```go
save := ui.Button(ui.ButtonOptions{
	ID:      gpui.ElementIDName("save"),
	Label:   "Save",
	Default: true,
	OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
		saveDocument(cx)
	},
	Style: ui.ButtonStyle{
		Container: func(el *gpui.Stateful[*gpui.Div], st ui.ButtonState) *gpui.Stateful[*gpui.Div] {
			return el.Px(gpui.Px(12)).H(gpui.Px(30)).Rounded(gpui.Px(6)).Bg(accent)
		},
	},
}, window, cx.App)
```

## Checkbox

`ui.Checkbox` supports `ui.Unchecked`, `ui.Checked`, and `ui.Indeterminate`. `CheckState.Next()` cycles `Unchecked -> Checked`, `Checked -> Unchecked`, and `Indeterminate -> Checked`. `CheckState.Toggled()` maps to `a11y.ToggledFalse`, `ToggledTrue`, and `ToggledMixed`.

Following WAI-ARIA, Space, pointer click, and `a11y.ActionClick` toggle the checkbox. Enter does not toggle and keeps propagating so enclosing forms can submit.

```go
cb := ui.Checkbox(ui.CheckboxOptions{
	ID:    gpui.ElementIDName("autosave"),
	State: v.autoSave,
	Label: "Auto-save drafts",
	OnChange: func(next ui.CheckState, _ *gpui.Window, cx *gpui.App) {
		v.autoSave = next
	},
}, window, cx.App)
```

## Switch

`ui.Switch` exposes `RoleSwitch` and toggles on Space, Enter, pointer click, and `a11y.ActionClick`. Thumb motion uses `gpui.WithSpring` and snaps immediately when `App.ReduceMotion()` is active.

```go
sw := ui.Switch(ui.SwitchOptions{
	ID:      gpui.ElementIDName("reduce-motion"),
	Checked: v.reduceMotion,
	Label:   "Reduced motion",
	OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
		cx.SetReduceMotion(checked)
	},
}, window, cx.App)
```

## Scrollbar

`ui.Scrollbar` binds to any `ui.Scrollable` target via built-in adapters:

- `ui.ScrollableHandle(h)` for `gpui.ScrollHandle`
- `ui.ScrollableUniformList(h)` for `gpui.UniformListScrollHandle`
- `ui.ScrollableList(s)` for `gpui.ListState` (also implements `ui.ScrollableDragHooks` so list extent stays stable while dragging)

Store a `ui.ScrollbarHandle` created with `ui.NewScrollbarHandle()` on your view. Clicking the track jumps to that position and begins a drag; dragging uses capture-phase mouse listeners so pointer movement outside the track stays smooth and release always ends the drag. `AutoHide` defaults to true (`gpui.Option[bool]`), hiding visuals when content fits.

```go
bar := ui.Scrollbar(v.bar, ui.ScrollbarOptions{
	ID:        gpui.ElementIDName("list-bar"),
	Axis:      gpui.AxisVertical,
	Target:    ui.ScrollableList(v.listState),
	AriaLabel: "List scrollbar",
}, window, cx.App)
```

`ui.ScrollbarMetrics` and `ui.ScrollbarOffsetForThumb` expose the pure thumb geometry for headless tests.

## Tooltip

`ui.WithTooltip` attaches an anchored accessible tooltip (`gpui.AnchoredTooltipOptions` plus `a11y.RoleTooltip`) with optional placement, delay, style, hoverable, and keyboard shortcut overrides. Use `ui.TooltipView` for custom tooltip elements without defining a wrapper view type.

```go
btn := ui.WithTooltip(
	save,
	"Save changes",
	ui.TooltipShortcut("Ctrl+S"),
	ui.TooltipPlacement(gpui.TooltipPlacementBelow),
)
```

## VirtualGrid

`ui.VirtualGrid` renders a responsive multi-column virtualized grid backed by `gpui.List` and `gpui.ListState`. `OnSizeChanged` computes `columns = max(1, floor((width + gap) / (minColumnWidth + gap)))`, syncs the row count, and remeasures when the column count changes. Only visible rows are laid out and painted.

The outer container emits `a11y.RoleGrid` with `AriaRowCount` and `AriaColumnCount`, holds a single `gpui.FocusHandle` (caller-provided or state-owned), and reports the active cell via `AriaActiveDescendant` on `a11y.RoleGridCell` children inside `a11y.RoleRow` rows. Arrow keys, `Home`/`End`, `Ctrl+Home`/`Ctrl+End`, and `PageUp`/`PageDown` move the active item and scroll it into view while preserving focus across virtualization and resize. Use `ui.VirtualGridWithOptions` to configure `AriaLabel`, `FocusHandle`, `TabIndex`, `OnActivate`, `OnActiveChange`, and container/cell `Style` hooks.

Store `ui.VirtualGridState` on your view, call `WithEstimatedRowHeight` for accurate first-frame scrollbar sizing, pair `ui.ScrollableList(grid.ListState())` with `ui.Scrollbar`, and call `Release()` in `Drop`.

```go
grid := ui.VirtualGrid(
	gpui.ElementIDName("items"),
	&v.grid,
	len(v.items),
	func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
		return renderCard(v.items[ix])
	},
)
```
