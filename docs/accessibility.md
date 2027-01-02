# Accessibility in GPUI

"Accessibility" means that everyone can use your application, with or without a disability. It has many parts, all of them important, for example:

- Sufficient text contrast.
- A way to turn off animations.
- A way to make text larger.

This guide covers **programmatic accessibility** — letting assistive technology, such as screen readers and Braille displays, inspect and operate your app — as well as reduced motion and accessibility testing.

GPUI's accessibility tree follows [AccessKit]'s model. Contributors working on accessibility support itself should read the docs for these packages:

- `a11y`: core tree, node, role, property, and action types.
- `a11y/consumer`: tree state and incremental update consumer shared by adapters.
- `a11y/atspi`: Linux AT-SPI D-Bus adapter (`a11y/atspi/bus`).
- `a11y/macos`: macOS NSAccessibility adapter.
- `a11y/windows`: Windows UI Automation adapter.
- `a11y/ios`: iOS UIAccessibility adapter (`UIAccessibilityElement` proxies).
- `platform/web/a11y.go`: browser semantic DOM / ARIA overlay bridge built on `a11y/consumer`.

Platform adapter status:

| Platform | Native adapter | Wiring |
| --- | --- | --- |
| Linux (X11) | AT-SPI (`a11y/atspi`) | `platform/linux/x11/a11y.go` |
| Linux (Wayland) | AT-SPI (`a11y/atspi`) | `platform/linux/wayland/a11y.go` |
| macOS | NSAccessibility (`a11y/macos`) | `platform/macos/a11y.go` |
| Windows | UI Automation (`a11y/windows`) | `platform/windows/a11y.go` |
| Web (`GOOS=js`) | Semantic DOM / ARIA overlay (`a11y/consumer`) | `platform/web/a11y.go` |
| iOS | UIAccessibility (`a11y/ios`) | `platform/ios/a11y.go` |

See [the platforms guide](guide/platforms.md) for OS setup and build details. The rest of this guide calls programmatic accessibility simply "accessibility".

A minimal runnable demo is in [`examples/a11y`](../examples/a11y/main.go), and the Go snippets in this guide are compiled and tested in [`docs/guide/snippets/accessibility/`](guide/snippets/accessibility/).

## Background

Accessibility rests on two capabilities:

- Telling assistive technology what the UI currently shows.
- Carrying out actions that assistive technology requests.

For example, a screen reader may announce that a new button has appeared, and the user may then press it with a voice control program.

### IDs in GPUI: `ElementID` and `GlobalElementID`

Each element can have an ID:

```go
divWithID := gpui.NewDiv().ID("my-id").Child(gpui.TextMacro("hello"))

// IDs are optional
divWithoutID := gpui.NewDiv().Child(gpui.TextMacro("hello"))
```

An element with an ID also gets a `GlobalElementID`, made of the IDs of all its ancestors that have one. For example:

```go
inner := gpui.NewDiv().ID("inner-id")
middle := gpui.NewDiv().Child(inner) // no ID
outer := gpui.NewDiv().ID("outer-id").Child(middle)
```

Here the global ID of `inner` is, roughly, `["outer-id", "inner-id"]`. `middle` has no ID, so it has no global ID either.

Global IDs should be unique within a frame. Two elements with the same global ID in one frame will probably cause bugs.

### IDs and accessibility

When GPUI renders a frame, it walks the element tree, finds the elements with global IDs and reports them to assistive technology.

To be reported, an element also needs a role, which tells assistive technology what kind of node it is (button, label, table, ...). Set it with `Role` after `ID`: `gpui.NewDiv().ID(...).Role(a11y.RoleButton)`. A custom element reports its role by implementing `gpui.ElementA11y`.

Nodes with the same global ID in different frames are treated as the same node. For example:

```go
// The UI in frame 1
frame1 := gpui.NewDiv().
	ID("parent").
	Role(a11y.RoleButton).
	Child(
		gpui.NewDiv().
			ID("id-1").
			Role(a11y.RoleLabel).
			Child(gpui.TextMacro("hello")),
	)

// The UI in the next frame
frame2 := gpui.NewDiv().
	ID("parent").
	Role(a11y.RoleButton).
	Child(
		gpui.NewDiv().
			ID("id-2"). // <- different ID
			Role(a11y.RoleLabel).
			Child(gpui.TextMacro("hello")),
	)
```

Nothing changed for the user, but a screen reader cannot tell that the two child divs are the same, so it sees one node removed and another added. That is disorienting, because announcements usually mean something *meaningful* changed.

So the ID of an element decides whether a change to it counts as meaningful, and the role decides whether the element is reported at all: nodes without a role are left out.

That is why `Role`, `AriaLabel` and the other a11y setters exist only after `ID`, as upstream (`StatefulInteractiveElement`): a plain `Div` has no global ID, so it has no node to carry a role, and an ID made up per frame would make every frame look like a new node. Give a container such as a tab list a stable ID that names it (`ID("tabs").Role(a11y.RoleTabList)`); the ID costs nothing beyond an element-state slot.

#### IDs and text

Text needs care.

`gpui.TextMacro` (upstream's `text!` macro) wraps a string in a `Text` element and gives it an ID automatically. That is usually what you want, but the way the ID is chosen can be surprising.

The ID comes from **the place in the source code where `TextMacro` is called**. For example:

```go
a := gpui.TextMacro("a")
b := gpui.TextMacro("b")

// Different call sites, different IDs
idA, _ := a.ElementID()
idB, _ := b.ElementID()
// idA != idB

// However:

makeText := func(s gpui.SharedString) gpui.Text { return gpui.TextMacro(s) }

a = makeText("a")
b = makeText("b")

// Both come from the same TextMacro call, so their IDs are equal
```

This leads to a common mistake:

```go
todos := []gpui.SharedString{"eat lunch", "drink water", "go to gym"}
var todoDivs []gpui.IntoElement
for _, todo := range todos {
	todoDivs = append(todoDivs, gpui.TextMacro(todo))
}

gpui.NewDiv().
	ID("todo-list").
	Role(a11y.RoleDocument).
	Children(todoDivs...) // WRONG: several nodes with the same global ID
```

`TextMacro` is called from one place, so every item gets the same ID, and with the same ancestors they all get the same global ID. In default debug builds (`gpuiutil.DebugAssertions` enabled), duplicate accessibility node IDs panic; only in release builds are the duplicate nodes silently dropped.

To fix it, give each one an ID:

```go
for index, todo := range todos {
	todoDivs = append(todoDivs, gpui.TextMacro(todo).WithID(gpui.NewElementID(index))) // or gpui.NewText(id, todo)
}
```

Or wrap each `TextMacro` in an element that *does* have a unique global ID:

```go
for index, todo := range todos {
	todoDivs = append(todoDivs, gpui.NewDiv().ID(index).Child(gpui.TextMacro(todo)))
}
```

This works too, because the accessibility node ID (`a11y.NodeID`) is derived from the global ID, which includes the IDs of all ancestors.

Sometimes you need a `Text` element with *no* ID; create it with `gpui.NewTextInaccessible`. This is useful in custom components such as buttons, where you set a label on the parent div and do not want the text to appear twice in the accessibility tree.

### Handling actions

Assistive technology can send actions to the UI. Many of its users use ordinary input devices such as a keyboard, but some use other systems: people with limited mobility may control the app by voice, for example.

An action is sent *to a specific node*, and each element decides how it responds.

These actions have **nothing to do** with GPUI's `Action` interface. They are AccessKit's actions, `a11y.Action`, also available as `gpui.AccessibleAction`.

To respond to one, capture a weak handle to the view with `cx.WeakEntity()` and register a handler with `OnA11yAction`:

```go
this := cx.WeakEntity()
return gpui.NewDiv().
	ID("my-slider").
	Role(a11y.RoleSlider).
	AriaLabel("Volume").
	AriaNumericValue(float64(s.position)).
	OnA11yAction(a11y.ActionIncrement, func(_ a11y.ActionData, _ *gpui.Window, cx *gpui.App) {
		_ = this.Update(cx, func(slider *Slider, cx *gpui.Context[Slider]) {
			slider.position += 1
			cx.Notify()
		})
	}).
	Child(myCoolSlider())
```

Capturing `cx.WeakEntity()` avoids holding a strong entity handle inside the callback closure (which would otherwise leak if not explicitly released). Note the signature difference between the two handle types: `Entity[T].Update` (`app_entity_map.go`) has no return value, whereas `WeakEntity[T].Update` returns `error` (non-nil if the entity has already been released), which is why the handler discards it with `_ = this.Update(...)`.

Some common actions are registered for you. `OnClick`, for example, also adds an `a11y.ActionClick` handler that runs the click handler.

## Synthetic children

A custom element may want to look like several nodes. A custom text editor element, say, may have `a11y.RoleTextInput` and present its content as children with `a11y.RoleTextRun`.

Implement `gpui.ElementA11ySyntheticChildren[PP]` on the element, where `PP` is its prepaint state type:

```go
func (f *MyCustomTextField) A11yRole() (a11y.Role, bool) {
	return a11y.RoleTextInput, true
}

func (f *MyCustomTextField) WriteA11yInfo(node *a11y.Node) {}

func (f *MyCustomTextField) ElementA11ySyntheticChildren(prepaint *myPrepaintState, builder *gpui.A11ySubtreeBuilder) {
	run := a11y.NewNode(a11y.RoleTextRun)
	run.SetValue(f.text)
	lengths := make([]uint8, 0, len(f.text))
	for _, r := range f.text {
		lengths = append(lengths, uint8(utf8.RuneLen(r)))
	}
	run.SetCharacterLengths(lengths)

	runID := builder.SyntheticNodeID(0)
	builder.PushChild(runID, run)

	caret := a11y.TextPosition{Node: runID, CharacterIndex: f.cursor}
	builder.ParentNode().SetTextSelection(a11y.TextSelection{Anchor: caret, Focus: caret})
}
```

A `Div` can also add synthetic children without a custom element: because `A11ySyntheticChildren` is defined on `*StatefulInteractive[S]`, chain `.ID(...)` on the `Div` first, then call `.A11ySyntheticChildren(func(builder *gpui.A11ySubtreeBuilder) {...})`.

Synthetic children are added *after* the element is prepainted, so the hook can use the prepaint state, for example to find out what is visible.

## Reduced motion

`App` exposes four methods (`app.go`) for respecting the user's reduced-motion preference and letting applications override it:

- `App.ReduceMotion() bool`: reports whether non-essential animations should render in a static state. It follows the OS preference until overridden with `SetReduceMotion`.
- `App.SetReduceMotion(bool)`: overrides the system preference, including later OS changes, until `FollowSystemReduceMotion` is called.
- `App.SystemReduceMotion() bool`: returns the platform's reduced-motion setting (the desktop portal or GNOME's `enable-animations` on Linux, `SPI_GETCLIENTAREAANIMATION` on Windows, Reduce Motion on macOS and iOS, and `prefers-reduced-motion` on web; platforms without one report `false`).
- `App.FollowSystemReduceMotion()`: drops any `SetReduceMotion` override so `ReduceMotion()` follows the system preference again.

Check `cx.ReduceMotion()` in `Render` to skip or snap non-essential animations:

```go
status := "Animations enabled"
if cx.ReduceMotion() {
	status = "Reduced motion active"
}
return gpui.NewDiv().
	ID("motion-status").
	Role(a11y.RoleLabel).
	AriaLabel(gpui.SharedString(status)).
	Child(gpui.NewTextInaccessible(gpui.SharedString(status)))
```

See [`examples/motion/main.go`](../examples/motion/main.go) for a runnable example showing animations and transitions that snap to their final frame when `cx.ReduceMotion()` is true.

## Built-in accessible widgets

Before building custom accessible controls from scratch, check the built-in packages that already wire roles, states, actions, and focus:

- **`textinput`** (`textinput/a11y.go`): exposes text content as synthetic `a11y.RoleTextRun` children with character lengths, positions, widths, and `TextSelection` bounds. When password masking is enabled, the accessibility tree receives masked display characters and mapped selection offsets rather than the raw secret text. See [the text input guide](guide/text-input.md).
- **`ui`** ([UI primitives guide](guide/ui-primitives.md)): unstyled-by-default accessible form and chrome primitives:
  - `ui/button.go`: `RoleButton` (or `RoleDefaultButton`), `AriaDisabled`, optional `AriaToggled` / `AriaExpanded` / `AriaHasPopup`, and `a11y.ActionClick`.
  - `ui/checkbox.go`: `RoleCheckBox`, tri-state `AriaToggled` (`ToggledFalse`, `ToggledTrue`, `ToggledMixed`), `AriaDisabled`, and `a11y.ActionClick`.
  - `ui/scrollbar.go`: `RoleScrollBar`, `AriaOrientation`, and numeric range (`0`–`100`).
  - `ui/switch.go`: `RoleSwitch`, `AriaToggled`, `AriaDisabled`, `a11y.ActionClick`, and spring motion that snaps when `App.ReduceMotion()` is active.
  - `ui/tooltip.go`: `RoleTooltip` with `AriaLabel` and optional `AriaKeyshortcuts`.

## Testing accessibility

`TestAppContext` and `VisualTestContext` (`app_test_context.go`) provide headless helpers for asserting against the accessibility tree, dispatching assistive technology actions, and toggling reduced motion without opening a native window:

- `VisualTestContext.ActivateA11y()`: activates accessibility on the test window and runs until the accessibility tree is updated.
- `VisualTestContext.LastA11yTreeUpdate() (a11y.TreeUpdate, bool)`: returns the latest accessibility tree update emitted by the test window.
- `VisualTestContext.SimulateA11yAction(a11y.ActionRequest)`: delivers an accessibility action to the test window and runs until parked.
- `TestAppContext.SimulateSystemReduceMotion(bool)`: changes the test platform's reduced-motion preference and notifies the app.

The following test verifies `Slider`'s accessibility node and `a11y.ActionIncrement` handler (compiled in [`docs/guide/snippets/accessibility/accessibility_test.go`](guide/snippets/accessibility/accessibility_test.go)):

```go
gpui.RunTest(t, func(tc *gpui.TestRun) {
	slider, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[Slider]) *Slider {
		return &Slider{}
	})
	defer slider.Release()

	vcx.ActivateA11y()
	update, ok := vcx.LastA11yTreeUpdate()
	if !ok {
		t.Fatal("missing accessibility tree update")
	}

	sliderID, node, ok := findNodeByRole(update, a11y.RoleSlider)
	if !ok {
		t.Fatal("slider node missing from accessibility tree")
	}
	if !node.SupportsAction(a11y.ActionIncrement) {
		t.Fatal("slider node does not advertise ActionIncrement")
	}

	vcx.SimulateA11yAction(a11y.ActionRequest{
		Action:     a11y.ActionIncrement,
		TargetNode: sliderID,
		TargetTree: a11y.TreeIDRoot(),
	})

	got := slider.ReadWith(vcx, func(s *Slider, _ *gpui.App) int { return s.position })
	if got != 1 {
		t.Fatalf("position = %d, want 1", got)
	}
})
```

To test reduced motion and overrides:

```go
gpui.RunTest(t, func(tc *gpui.TestRun) {
	cx := tc.Cx()
	cx.SimulateSystemReduceMotion(true)
	cx.Update(func(cx *gpui.App) { cx.SetReduceMotion(false) })
	cx.SimulateSystemReduceMotion(true) // override stays in effect
	cx.Update(func(cx *gpui.App) { cx.FollowSystemReduceMotion() })
})
```

## Further reading

Building accessible interfaces well takes the same care as building any interface well. These pages help:

- [AccessKit]: the cross-platform accessibility toolkit whose model GPUI follows.
- [MDN WAI-ARIA basics][mdn-aria]: an introduction to roles, properties and states.
- [ARIA Authoring Practices Guide][apg]: W3C patterns for accessible widgets.

GPUI borrows from web APIs, but it does not always behave *exactly* as a browser would with the same attributes.

[AccessKit]: https://accesskit.dev/
[mdn-aria]: https://developer.mozilla.org/en-US/docs/Learn_web_development/Core/Accessibility/WAI-ARIA_basics
[apg]: https://www.w3.org/WAI/ARIA/apg/
