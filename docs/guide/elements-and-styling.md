# Elements and styling

This guide shows how to build and style element trees. The code comes from [snippets/elements/elements.go](snippets/elements/elements.go), which compiles as part of the repo.

## Build a layout with divs

`gpui.NewDiv()` is the general-purpose element. Chain style methods on it and add children with `Child`, `Children` or `ChildText`:

```go
func card(title string, body string) *gpui.Div {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap2().
		P(gpui.Px(16)).
		W(gpui.Px(280)).
		RoundedLg().
		Border1().
		BorderColor(gpui.Rgb(0x45475a)).
		Bg(gpui.Rgb(0x1e1e2e)).
		ShadowLg().
		Child(gpui.NewDiv().TextLg().FontWeight(gpui.FontWeightBold).ChildText(title)).
		Child(gpui.NewDiv().TextSm().TextColor(gpui.Rgb(0xa6adc8)).ChildText(body))
}
```

Layout is flexbox (and CSS grid with `Grid` and `GridCols`), computed by a port of the Taffy layout engine. The method names follow Tailwind: `Flex`, `FlexCol`, `FlexRow`, `ItemsCenter`, `JustifyBetween`, `Gap2`, `P4`, `RoundedMd`. Most scale shortcuts exist (`Size8`, `W64`, `Px2`, `Gap3`), along with versions that take a length (`Size`, `W`, `Px`, `Gap`).

`ChildText` takes a Go `string`. To pass a `gpui.SharedString`, use `Child`, since `SharedString` is an element too.

A row that spreads its children across the full width:

```go
func toolbar() *gpui.Div {
	return gpui.NewDiv().
		Flex().
		FlexRow().
		ItemsCenter().
		JustifyBetween().
		WFull().
		H(gpui.Px(40)).
		Px(gpui.Px(12)).
		Child(gpui.NewDiv().ChildText("Left")).
		Child(gpui.NewDiv().ChildText("Right"))
}
```

`SizeFull`, `WFull` and `HFull` mean 100% of the parent. They do nothing useful when the parent has no size of its own, so give some ancestor a definite size (the window root is sized by the window).

## Lengths

Length arguments are typed, so untyped numbers do not compile:

```go
func lengths() *gpui.Div {
	return gpui.NewDiv().
		W(gpui.Relative(0.5)).
		H(gpui.Rems(2)).
		MinW(gpui.Px(120)).
		Mx(gpui.Auto())
}
```

- `gpui.Px(n)` is logical pixels.
- `gpui.Rems(n)` is a multiple of the window's rem size.
- `gpui.Relative(f)` is a fraction of the parent.
- `gpui.Auto()` is `auto`. Padding and gap take a definite length, so they reject `Auto()`.

The name `Px` appears twice. `gpui.Px(12)` builds a length; `.Px(...)` on an element sets horizontal padding.

## Colors and backgrounds

```go
func colors() *gpui.Div {
	accent := gpui.NewHsla(0.6, 0.8, 0.6, 1)
	return gpui.NewDiv().
		Bg(gpui.Rgb(0x313244)).
		TextColor(gpui.White()).
		BorderColor(accent.Opacity(0.5)).
		Child(gpui.NewDiv().Size8().Bg(gpui.NewRgba(0xff000080))).
		Child(gpui.NewDiv().Size8().Bg(gpui.LinearGradient(
			90,
			gpui.NewLinearColorStop(gpui.Red(), 0),
			gpui.NewLinearColorStop(gpui.Blue(), 1),
		)))
}
```

`gpui.Rgb(0xRRGGBB)` and `gpui.NewRgba(0xRRGGBBAA)` take hex values. `gpui.NewHsla(h, s, l, a)` takes values from 0 to 1. `Bg` also accepts gradients and patterns; see [examples/gradient](../../examples/gradient/main.go) and [examples/pattern](../../examples/pattern/main.go). `PatternSlash(color, width, interval)` draws 45° stripes rising to the right (CSS `repeating-linear-gradient(135deg, color 0 a, transparent a b)` is `PatternSlash(color, a·√2, (b−a)·√2)`); stack it over a solid div for a tinted hatch.

Accessibility setters (`Role`, `AriaLabel`, `AriaExpanded`, `AriaDisabled`, `AriaLive`, `AriaHasPopup`, `AriaModal` and the rest) need an element ID. Use `AriaModal(true)` on modal containers (typically paired with `Role(a11y.RoleDialog)` and `FocusTrapOptions`).

### Anti-aliasing

Rounded corners, borders, shadow edges, paths, wavy underlines and rounded images are anti-aliased. An element with a background and a border paints both in one pass, so no background colour shows around the border, including translucent borders, faded elements and scaled elements (D-BORDERAA).

`Antialias(false)` paints hard, pixel-aligned edges for an element and everything inside it; a descendant can turn it back on with `Antialias(true)`. `cx.SetAntialias(false)` changes the default for every window (Go-only, D-DEFAULTAA):

```go
gpui.NewDiv().Antialias(false).Child(
	gpui.NewDiv().Size(gpui.Px(32)).RoundedFull().Bg(gpui.White()),
)
```

Text and SVG icons keep their anti-aliasing. In a custom element, `window.Antialias()` tells you the current setting. See [examples/antialias](../../examples/antialias/main.go).

## Hover and active styles

`Hover`, `Active`, `Focus` and `FocusVisible` take a function that edits a `*gpui.StyleRefinement`. That type has no chainable style methods of its own, so bind it to a `gpui.Styled` first. A small helper does this once:

```go
func styled(style *gpui.StyleRefinement) *gpui.Styled[*gpui.StyleRefinement] {
	var s gpui.Styled[*gpui.StyleRefinement]
	gpui.BindStyled(&s, style)
	return &s
}

func hoverBg(style *gpui.StyleRefinement) *gpui.StyleRefinement {
	return styled(style).Bg(gpui.Rgb(0x45475a))
}

func activeBg(style *gpui.StyleRefinement) *gpui.StyleRefinement {
	return styled(style).Bg(gpui.Rgb(0x585b70))
}
```

Then use it on a button:

```go
func button(id string, label string, onClick func(event *gpui.ClickEvent, window *gpui.Window, cx *gpui.App)) *gpui.Stateful[*gpui.Div] {
	return gpui.NewDiv().
		ID(id).
		Px3().
		Py1().
		RoundedMd().
		Bg(gpui.Rgb(0x313244)).
		Hover(hoverBg).
		Active(activeBg).
		CursorPointer().
		OnClick(onClick).
		ChildText(label)
}
```

`Hover` works on any element. `Active`, `OnClick`, `Tooltip`, `OnDrag` and scrolling need an id, so they only exist after `ID`.

## Tooltips

`Tooltip(builder)` shows a view after the mouse rests on the element for 500ms, just below and right of the cursor, as in Zed. `TooltipOptions` adds what an accessible tooltip needs (Go-only, D-TOOLTIPOPTS):

```go
gpui.NewDiv().
	ID("save").
	TrackFocus(saveHandle).
	Child("Save").
	Tooltip(func(_ *gpui.Window, cx *gpui.App) gpui.AnyView {
		return gpui.AnyViewFromEntity(cx.New(func(*gpui.Context[Tip]) *Tip { return &Tip{Text: "Save (Ctrl+S)"} }))
	}).
	TooltipOptions(gpui.AnchoredTooltipOptions())
```

`AnchoredTooltipOptions` opens the tooltip at once when the element gets keyboard focus (it needs `TrackFocus` or `Focusable`), closes it on Escape, centres it 6px below the element, flips it above when it doesn't fit, keeps it 8px inside the window and skips the delay when another tooltip was visible in the last 300ms. Set the fields of `gpui.TooltipOptions` yourself for other values; its zero value is upstream's behaviour. A tooltip dismissed with Escape stays closed until the element is neither hovered nor focused.

A plain text tooltip needs no view type: `.Tooltip(gpui.TextTooltip("Copy", nil))`. Pass a `func(box *gpui.Div) *gpui.Div` instead of nil to restyle the box (D-TEXTTOOLTIP).

## Conditional styling

`When` applies a function only if a condition is true. `WhenSome` applies it only if an `Option` has a value:

```go
func row(selected bool, subtitle gpui.Option[string]) *gpui.Div {
	return gpui.NewDiv().
		Flex().
		Gap2().
		When(selected, func(this *gpui.Div) *gpui.Div {
			return this.Bg(gpui.Rgb(0x45475a))
		}).
		WhenSome(subtitle, func(this *gpui.Div, text string) *gpui.Div {
			return this.Child(gpui.NewDiv().TextXs().ChildText(text))
		})
}
```

The closure type follows the element's current type. After `ID`, the element is a `*gpui.Stateful[*gpui.Div]`, and so is the closure's parameter:

```go
func statefulRow(ix int, selected bool) *gpui.Stateful[*gpui.Div] {
	return gpui.NewDiv().
		Px2().
		ID(ix).
		When(selected, func(this *gpui.Stateful[*gpui.Div]) *gpui.Stateful[*gpui.Div] {
			return this.Bg(gpui.Rgb(0x45475a))
		})
}
```

`ID` accepts strings, integers and `gpui.ElementID` values. For ids built from a name and a number, use `gpui.ElementIDNamedInteger("item", uint64(ix))`. GPUI combines an element's id with the ids of its ancestors, so an id only has to be unique under its nearest ancestor with an id. Keep ids stable across frames: state such as hover, click and scroll position is stored under them.

## Observing layout bounds

Stateful elements (after `ID`) can observe their laid-out bounds and size during prepaint (see [snippets/elements/bounds_image.go](snippets/elements/bounds_image.go)):

- `OnBoundsChanged(func(bounds gpui.Bounds[gpui.Pixels], window *gpui.Window, cx *gpui.App))` runs on first layout and whenever the element's origin or size changes.
- `OnSizeChanged(func(size gpui.Size[gpui.Pixels], window *gpui.Window, cx *gpui.App))` runs on first layout and whenever the element's size changes, ignoring origin shifts.

```go
gpui.NewDiv().
	ID("pane").
	Role(a11y.RoleDialog).
	AriaModal(true).
	W(p.width).
	H(p.height).
	OnBoundsChanged(cx.ListenerValue(func(this *ResponsivePane, bounds gpui.Bounds[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[ResponsivePane]) {
		this.lastBounds = bounds
	})).
	OnSizeChanged(cx.ListenerValue(func(this *ResponsivePane, size gpui.Size[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[ResponsivePane]) {
		this.lastSize = size
		this.sizeEvents++
	}))
```

## Reusable components

A view is an entity with state. For a stateless piece of UI, write a *component*: a value type with a `Render(window, cx *gpui.App)` method, plus an `IntoAnyElement` method that wraps it with `gpui.NewComponent`:

```go
type Badge struct {
	Label string
	Color gpui.Hsla
}

// IntoAnyElement renders the badge as a component.
func (b Badge) IntoAnyElement() gpui.AnyElement {
	return gpui.NewComponent(b)
}

// Render renders the badge.
func (b Badge) Render(_ *gpui.Window, _ *gpui.App) gpui.IntoElement {
	return gpui.NewDiv().
		Px2().
		RoundedFull().
		TextXs().
		Bg(b.Color.Opacity(0.2)).
		TextColor(b.Color).
		ChildText(b.Label)
}
```

A `Badge` value can now go anywhere an element can:

```go
func badges() *gpui.Div {
	return gpui.NewDiv().
		Flex().
		Gap1().
		Child(Badge{Label: "new", Color: gpui.Green()}).
		Child(Badge{Label: "beta", Color: gpui.Yellow()})
}
```

This replaces Rust GPUI's `#[derive(IntoElement)]` on a `RenderOnce` type. Plain functions that return `*gpui.Div` (like `card` above) are often enough too.

To show a child view, pass its entity to `Child`. That moves the handle into the element tree, so pass a clone if you keep the handle. See [Concepts](concepts.md#views-inside-views).

## Images and SVG

`Svg.Path` and image paths given to `gpui.ImageSourceFromString` load through the app's asset source. Give the app one with `WithAssets`. This one serves files embedded in the binary:

```go
//go:embed assets
var assetFS embed.FS

// Assets serves embedded files to Svg.Path and image asset paths.
type Assets struct{}

// Load returns the bytes of the asset at path.
func (Assets) Load(path string) ([]byte, bool, error) {
	data, err := fs.ReadFile(assetFS, path)
	if err != nil {
		return nil, false, fmt.Errorf("load asset %s: %w", path, err)
	}
	return data, true, nil
}

// List returns the names of the assets under path.
func (Assets) List(path string) ([]gpui.SharedString, error) {
	entries, err := fs.ReadDir(assetFS, path)
	if err != nil {
		return nil, fmt.Errorf("list assets %s: %w", path, err)
	}
	names := make([]gpui.SharedString, 0, len(entries))
	for _, entry := range entries {
		names = append(names, gpui.SharedString(entry.Name()))
	}
	return names, nil
}
```

Register it before `Run`, as [examples/svg_example](../../examples/svg_example/main.go) does with its own asset source:

```go
	platform.Application().
		WithAssets(Assets{}).
		Run(func(cx *gpui.App) {
```

Then draw:

```go
func media() *gpui.Div {
	return gpui.NewDiv().
		Flex().
		Gap2().
		Child(gpui.NewSvg().Path("assets/check.svg").Size6().TextColor(gpui.Green())).
		Child(gpui.NewImg(gpui.ImageSourceFromPath("/usr/share/pixmaps/example.png")).Size16()).
		Child(gpui.NewImg(gpui.ImageSourceFromString("https://example.com/avatar.png")).Size16().RoundedFull())
}
```

- `NewSvg().Path(...)` reads through the asset source. `TextColor` sets the fill color. Text and embedded images inside SVG files are not drawn (limit L-SVGTEXT).
- `ImageSourceFromPath` reads the file system directly and needs no asset source.
- `ImageSourceFromString` treats a value with a URL scheme (`https:`, `file:`, ...) as a URL and everything else as an asset path.

On an `Img`, call the image methods (`ObjectFit`, `Grayscale`, `WithLoading`, `WithFallback`) before `ID`. See [examples/image_example](../../examples/image_example/main.go) and [examples/image_loading](../../examples/image_loading/main.go) for loading states and fallbacks.

### Updating dynamic images

When rendering procedural or streaming frames through a `*gpui.RenderImage` (created with `gpui.NewRenderImage` and passed to `gpui.ImageSourceFromRenderImage`), you can update pixels in place without allocating a new image ID (see [snippets/elements/bounds_image.go](snippets/elements/bounds_image.go)):

- `(*gpui.RenderImage).SetFrame(frameIndex int, frame gpui.ImageFrame)` replaces frame `frameIndex` in place (panics if `frameIndex` is out of range). `ImageFrame.Buffer` holds BGRA8 pixels.
- `(*gpui.Window).UpdateImageFrame(data *gpui.RenderImage, frameIndex int) error` uploads new pixels for one cached frame into that window's sprite atlas, updating the GPU tile in place when dimensions are unchanged.
- `(*gpui.Window).UpdateImage(data *gpui.RenderImage) error` uploads new pixels for every cached frame of `data` in that window.
- `(*gpui.App).UpdateImage(image *gpui.RenderImage, currentWindow *gpui.Window)` updates cached frames across all windows. Pass the currently updating window as `currentWindow` (since it is not in the app's window map during its update), or `nil` outside a window update.

```go
func (t *DynamicTexture) ReplaceFrame(window *gpui.Window, b, g, r, a uint8) error {
	t.image.SetFrame(0, solidBGRAFrame(4, 4, b, g, r, a))
	return window.UpdateImageFrame(t.image, 0)
}

func (t *DynamicTexture) ReplaceAllFrames(window *gpui.Window, cx *gpui.App, b, g, r, a uint8) error {
	t.image.SetFrame(0, solidBGRAFrame(4, 4, b, g, r, a))
	t.image.SetFrame(1, solidBGRAFrame(4, 4, r, g, b, a))
	if err := window.UpdateImage(t.image); err != nil {
		return err
	}
	cx.UpdateImage(t.image, window)
	return nil
}
```

## Animation

Animations are free functions that wrap an element:

```go
func spinner() gpui.IntoElement {
	return gpui.WithAnimation(
		gpui.NewSvg().Path("assets/check.svg").Size6().TextColor(gpui.White()),
		"spinner",
		gpui.NewAnimation(time.Second).Repeat(),
		func(svg *gpui.Svg, delta float32) *gpui.Svg {
			return svg.WithTransformation(gpui.TransformationRotate(gpui.NewPercentage(delta).ToRadians()))
		},
	)
}
```

The callback receives `delta` from 0 to 1 and returns the element styled for that point. Add easing with `.WithEasing(gpui.EaseInOut)` and friends. [examples/animation](../../examples/animation/main.go) has more.

### Transforms

`Scale`, `ScaleXY`, `Translate` and `TransformOrigin` move and resize an element and everything inside it when it is painted, like CSS `transform` (Go-only, D-ELEMENTTRANSFORM). Layout doesn't change, so animating them never reflows the window:

```go
gpui.WithAnimation(menu, "menu-open", gpui.NewAnimation(150*time.Millisecond).WithEasing(gpui.EaseOutQuint()),
	func(m *gpui.Stateful[*gpui.Div], t float32) *gpui.Stateful[*gpui.Div] {
		return m.TransformOrigin(0.5, 0).Scale(0.95 + 0.05*t).Opacity(t)
	})
```

A pressed button can scale in its `Active` refinement, through the same `BindStyled` helper the hover examples use: `Active(func(s *gpui.StyleRefinement) *gpui.StyleRefinement { return styled(s).Scale(0.97) })`. Hitboxes follow the transform, so clicks and hover land on what you see. Clips of ancestors are not scaled. Children rendered through `Deferred` paint outside the scope and are not transformed: put the transform on the div inside the `Deferred`. Text and images are scaled from their rasterised size, so they can look soft while scaled up.

### Shadows under transparent elements

Drop shadows paint under the whole element, as upstream does, so a transparent or translucent card shows its own shadow through the background. `ClipOutside()` cuts the shadow out of the element's border box, like CSS `box-shadow` (Go-only, D-SHADOWCLIP):

```go
div.Shadow([]gpui.BoxShadow{
	gpui.NewBoxShadow(gpui.Px(0), gpui.Px(6), gpui.NewHsla(0, 0, 0, 0.8)).BlurRadius(gpui.Px(10)).ClipOutside(),
})
```

It costs nothing extra on opaque elements, but changes nothing there either, so use it where the background is see-through. Inset shadows ignore it.

### Exit animations

An element removed from the tree is gone the same frame. `gpui.NewPresence` keeps it painted while it animates out (Go-only, D-PRESENCE). Render it every frame and pass whether the content should be shown; the builder gets the eased visibility:

```go
gpui.NewPresence("menu", v.menuOpen, func(state gpui.PresenceState) *gpui.Div {
	return gpui.NewDiv().Child(gpui.NewDeferred(gpui.NewAnchored().Child(
		menuCard().Opacity(state.Visibility).TransformOrigin(0.5, 0).Scale(0.95 + 0.05*state.Visibility),
	)))
}).Exit(gpui.NewAnimation(120 * time.Millisecond))
```

Enter and exit default to 150ms. While it exits (`state.Exiting`), the content is painted but takes no input: no hitboxes, clicks, hover, key listeners, tab stops or focus, including content inside `Deferred`. Closing and reopening mid-animation continues from the current visibility. `Initial(false)` skips the enter animation when the element is present on its first render. With reduced motion both happen at once. Custom elements can check `window.IsInert()`.

`cx.ReduceMotion()` tells animations to render their final frame. It follows the system setting: the desktop portal's `reduced-motion` (or GNOME's `enable-animations`) on Linux, "Animation effects" on Windows, "Reduce motion" on macOS and `prefers-reduced-motion` on the web, and updates when the setting changes. `cx.SetReduceMotion(v)` overrides it (an in-app setting, say) until `cx.FollowSystemReduceMotion()`; `cx.SystemReduceMotion()` reads the system value. Upstream has no system feed (D-OSREDUCEMOTION).

## Popovers and overlays

`gpui.NewDeferred` paints its child after everything else, and `gpui.NewAnchored` positions it relative to a point and keeps it inside the window. Together they make popovers and menus. From [examples/anchor](../../examples/anchor/main.go):

```go
				return this.Child(gpui.NewDeferred(
					gpui.NewAnchored().
						Anchor(corner).
						Position(position).
						PositionMode(gpui.AnchoredPositionModeLocal).
						SnapToWindow().
						Child(
							gpui.NewDiv().
								Py0p5().
								Px2().
								Bg(gpui.Black().Opacity(0.75)).
								TextColor(gpui.Rgb(0xffffff)).
								RoundedSm().
								ShadowSm().
								MinW(gpui.Px(100.0)).
								TextSm().
								Child(button.label),
						),
				))
```

To drop a menu or card from a trigger, put the anchored element inside the trigger and attach it to its parent. No wrapper or target bounds are needed, and the parent's alignment (a centring flex parent) does not move it (D-ANCHOREDPARENT):

```go
gpui.NewDiv().ID("trigger").Child(label).Child(gpui.NewDeferred(
	gpui.NewAnchored().
		AttachToParent(gpui.AnchorBottomRight).
		Anchor(gpui.AnchorTopRight).
		Offset(gpui.NewPoint(gpui.Px(0), gpui.Px(4))).
		ClampToWindowWithMargin(gpui.Edges[gpui.Pixels]{Top: gpui.Px(8), Right: gpui.Px(8), Bottom: gpui.Px(8), Left: gpui.Px(8)}).
		Child(menu),
))
```

- `AttachToParent(corner)` puts the element's `Anchor` corner on `corner` of the parent's padding box and flips to the other side when that side has more room, as `Attach` does.
- `PositionModeLocal` with `Position`/`Attach` measures from where the anchored element would sit in flow (the static position, as upstream), so inside a centring flex parent it starts at the parent's centre. Use `AttachToParent` when you mean the parent's box.
- `SnapToWindowWithMargin` adds its margin only once the element crosses the window edge. `ClampToWindowWithMargin` keeps it inside the window inset by the margin, overflowing or not (D-ANCHOREDCLAMP).
- `MatchTargetWidth()` makes an attached element at least as wide as its target (the trigger), capped to the window less the clamp margins. End-aligned triggers use `AttachToParent(gpui.AnchorBottomRight).Anchor(gpui.AnchorTopRight)` so right edges line up.
- `FitHeight()` keeps an attached element below its target when it fits, else above when that fits, else on the side with more room with its height capped to that room. The gap is the `Offset`, the room ends at the `ClampToWindowWithMargin` margin. Give the child that should shrink `OverflowYScroll()` so its content scrolls.
- With either option the children are stacked in a column and stretched to the element's width. See the dropdown in [examples/anchor](../../examples/anchor/main.go).

## Custom painting

`gpui.NewCanvas` takes a prepaint function and a paint function that draw straight into the window. See [examples/gradient](../../examples/gradient/main.go) and [examples/painting](../../examples/painting/main.go).

Mouse input in a canvas: `window.OnMouseEvent` sees every event in the window, so a bounds check still fires where a scroll container or overflow clip hides the canvas, and under elements drawn above it. Insert a hitbox in prepaint and register through it in paint; the listener then runs only while the hitbox is hovered, as element listeners do (D-HITBOXLISTENER):

```go
gpui.NewCanvas(
	func(bounds gpui.Bounds[gpui.Pixels], window *gpui.Window, _ *gpui.App) gpui.Hitbox {
		return window.InsertHitbox(bounds, gpui.HitboxBehaviorNormal)
	},
	func(bounds gpui.Bounds[gpui.Pixels], hitbox gpui.Hitbox, window *gpui.Window, _ *gpui.App) {
		window.OnHitboxMouseEvent(hitbox, func(e *gpui.MouseDownEvent, phase gpui.DispatchPhase, window *gpui.Window, cx *gpui.App) {
			if phase == gpui.DispatchPhaseBubble {
				startDrag(e.Position)
			}
		})
	},
)
```

Keep `OnMouseEvent` for the moves and the release of a drag that started there, since those must arrive outside the hitbox too.

## Debugging layout

Call `.Debug()` on an element to draw a debug border around it. In tests, `DebugSelector` names an element so `VisualTestContext.DebugBounds` can find it (see [Testing](testing.md#click-an-element)).

## More examples

| Topic | Example |
|---|---|
| Grid layout | [examples/grid_layout](../../examples/grid_layout/main.go) |
| Text styles and wrapping | [examples/text](../../examples/text/main.go), [examples/text_wrapper](../../examples/text_wrapper/main.go) |
| Shadows | [examples/shadow](../../examples/shadow/main.go) |
| Opacity | [examples/opacity](../../examples/opacity/main.go) |
| Drag and drop | [examples/drag_drop](../../examples/drag_drop/main.go) |
| Popovers | [examples/popover](../../examples/popover/main.go) |
