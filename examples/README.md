# Examples

`examples/` contains **57 runnable programs**: **49 upstream GPUI ports** and **8 Go-only additions** (`antialias`, `counter`, `frame_pacing`, `motion`, `slider`, `sticky`, `text_input`, and `ui_primitives`). `examples/internal` holds shared helper code (`support`) and is not a runnable example.

Run any desktop example from the repository root:

```sh
go run ./examples/<name>
```

Build the web gallery for WebAssembly:

```sh
GOOS=js GOARCH=wasm go build -o web/gpui-web-examples.wasm ./examples/web_hello_web
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
cp examples/web_hello_web/index.html examples/web_hello_web/gallery.js web/
```

`web/gpui-web-examples.wasm` powers the `/prime-sieve` and `/dynamic-fonts` routes. See [Platforms](../docs/guide/platforms.md#web-goosjs) for building the remaining five gallery routes and serving path-based routes locally.

Five examples also include `go test` suites (`animation`, `input`, `ownership_post`, `testing`, and `view_example`):

```sh
go test ./examples/testing
```

## Platform notes

- **Build-tagged off-platform**: `web_hello_web` (`//go:build js && wasm`) only builds with `GOOS=js GOARCH=wasm`.
- **Compile everywhere with off-platform runtime stubs**:
  - `layer_shell`: runs on Linux Wayland (`example_linux.go`); panics at runtime on `!linux` (`main_other.go`).
  - `ios_ios`: runs on iOS (`//go:build ios`, packaged with `build-simulator.sh`); prints build instructions to stderr on `!ios` (`main_other.go`).
  - `native_view` and `native_view_appkit_field`: run on macOS (`//go:build darwin && !ios`); print a macOS-only message to stderr on `!darwin || ios` (`main_other.go`).
- **Web stub**: `toggle_headless` runs on desktop platforms (`//go:build !js`) and has an empty `main()` stub on `js` (`main_js.go`).

## Getting started and core concepts

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`hello_world`](hello_world/) | Minimal window with a styled div and color swatches. | Upstream port | [Coming from Rust GPUI](../docs/guide/from-rust-gpui.md) | All desktop platforms |
| [`counter`](counter/) | Interactive counter app built step by step in the tutorial. | Go-only | [Getting started](../docs/guide/getting-started.md) | All desktop platforms |
| [`ownership_post`](ownership_post/) | Entity ownership, observers, and event emission without opening a window. | Upstream port | [Ownership and data flow](../docs/ownership-and-data-flow.md) | Headless (no window); includes `go test` suite |
| [`testing`](testing/) | Interactive counter plus `TestAppContext` and `VisualTestContext` test patterns in `main_test.go`. | Upstream port | [Testing](../docs/guide/testing.md) | All desktop platforms; includes `go test` suite |

## Layout, styling and visual effects

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`grid_layout`](grid_layout/) | Responsive "Holy Grail" CSS grid layout with container queries. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`gradient`](gradient/) | Linear gradients across color spaces and custom canvas drawing. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`pattern`](pattern/) | Repeating diagonal stripe (`PatternSlash`) backgrounds. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`shadow`](shadow/) | Box drop shadows with varied blur, spread, and colors. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`opacity`](opacity/) | Element and nested subtree opacity compositing. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`antialias`](antialias/) | Compares anti-aliased and crisp/aliased borders and custom elements. | Go-only | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`painting`](painting/) | Custom `Canvas` path painting, including the Rust logo via `lyon`. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`paths_bench`](paths_bench/) | Stress benchmark painting 2,000 star paths every frame. | Upstream port | — | All desktop platforms |
| [`tree`](tree/) | Deeply nested div hierarchy for layout and rendering checks. | Upstream port | — | All desktop platforms |
| [`active_state_bug`](active_state_bug/) | Reproduces and exercises `:active` styling during pointer interaction. | Upstream port | — | All desktop platforms |
| [`anchor`](anchor/) | Anchored popovers and dropdown menus for each `Anchor` corner. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`popover`](popover/) | Floating deferred popover layers painted over page content. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |

## Text and typography

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`text`](text/) | Rich text styling, fonts, decorations, and inline runs. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`text_layout`](text_layout/) | Text alignment (left, center, right), highlights, and underline decorations. | Upstream port | — | All desktop platforms |
| [`text_wrapper`](text_wrapper/) | Multi-script (Latin, CJK, URLs) line wrapping and truncation. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |

## Images, SVG and animation

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`image_example`](image_example/) | Local PNG, JPEG (EXIF orientation), GIF, and SVG rendering with `ObjectFit`. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`image_loading`](image_loading/) | Image loading placeholders and fallback error states. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`image_gallery`](image_gallery/) | Remote image gallery comparing manual and automatic image caches. | Upstream port | — | All desktop platforms (fetches remote images) |
| [`gif_viewer`](gif_viewer/) | Animated GIF playback. | Upstream port | — | All desktop platforms |
| [`svg_example`](svg_example/) | Loading and rendering SVG assets via a custom `AssetSource`. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`svg_animation`](svg_animation/) | Compares `Svg.WithTimedTransformation` against `WithAnimation` re-renders. | Upstream port | — | All desktop platforms |
| [`animation`](animation/) | Element animations, easings, and spring physics. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms; includes `go test` suite |
| [`motion`](motion/) | Element transforms, anchored keyboard tooltips, exit animations, clipped drop shadows, and reduced-motion. | Go-only | — | All desktop platforms |

## Lists, tables and scrolling

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`scrollable`](scrollable/) | Scrollable `Div` containers with overflow scrolling. | Upstream port | [Lists and scrolling](../docs/guide/lists-and-scrolling.md) | All desktop platforms |
| [`uniform_list`](uniform_list/) | Virtualized fixed-height `UniformList`. | Upstream port | [Lists and scrolling](../docs/guide/lists-and-scrolling.md) | All desktop platforms |
| [`list_example`](list_example/) | Bottom-aligned variable-height `List` with a hand-drawn scrollbar. | Upstream port | [Lists and scrolling](../docs/guide/lists-and-scrolling.md) | All desktop platforms |
| [`data_table`](data_table/) | Large virtualized data table with a custom canvas-drawn scrollbar. | Upstream port | [Lists and scrolling](../docs/guide/lists-and-scrolling.md) | All desktop platforms |
| [`sticky`](sticky/) | Scrollable sections with pinned sticky headers using the `sticky` package. | Go-only | [Lists and scrolling](../docs/guide/lists-and-scrolling.md) | All desktop platforms |

## Input, focus, widgets and accessibility

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`input`](input/) | Custom text input element with cursor, selection, and IME handling. | Upstream port | — | All desktop platforms; includes `go test` suite |
| [`text_input`](text_input/) | Single- and multi-line `textinput.TextInput` demo with undo/redo, masking, and drag selection. | Go-only | [Text input](../docs/guide/text-input.md) | All desktop platforms |
| [`view_example`](view_example/) | Composing `Editor`, `Input`, and `TextArea` views from primitives. | Upstream port | — | All desktop platforms; includes `go test` suite |
| [`slider`](slider/) | Single-thumb, range, and nested-limit horizontal sliders using the `slider` package. | Go-only | [Slider](../docs/guide/slider.md) | All desktop platforms |
| [`ui_primitives`](ui_primitives/) | Accessible `ui` primitives (`Button`, `Checkbox`, `Switch`, `Scrollbar`, `Tooltip`, `VirtualGrid`). | Go-only | [UI primitives](../docs/guide/ui-primitives.md) | All desktop platforms |
| [`tab_stop`](tab_stop/) | Keyboard tab navigation (`FocusNext` / `FocusPrev`) and tab stop ordering. | Upstream port | [Actions, keymaps and focus](../docs/guide/actions-keymaps-focus.md) | All desktop platforms |
| [`focus_visible`](focus_visible/) | Styling `:focus-visible` outlines for keyboard versus pointer focus. | Upstream port | — | All desktop platforms |
| [`drag_drop`](drag_drop/) | Drag-and-drop payloads, drag previews, and drop targets. | Upstream port | [Elements and styling](../docs/guide/elements-and-styling.md) | All desktop platforms |
| [`mouse_pressure`](mouse_pressure/) | Displays the latest mouse force-touch / pressure stage event. | Upstream port | — | All desktop platforms (pressure hardware dependent) |
| [`a11y`](a11y/) | AccessKit accessibility tree roles, labels, and programmatic actions. | Upstream port | — | All desktop platforms |

## Windows, menus and system integration

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`window`](window/) | Opening normal windows, dialogs, and custom titlebars. | Upstream port | — | All desktop platforms |
| [`window_movable`](window_movable/) | Configuring window movability settings. | Upstream port | — | All desktop platforms |
| [`window_positioning`](window_positioning/) | Compares requested window bounds against actual bounds assigned by the OS. | Upstream port | [Platforms](../docs/guide/platforms.md) | All desktop platforms |
| [`window_shadow`](window_shadow/) | Client-side window decorations with a resizable drop shadow. | Upstream port | — | All desktop platforms |
| [`on_window_close_quit`](on_window_close_quit/) | Quits the application when the last window closes. | Upstream port | — | All desktop platforms |
| [`move_entity_between_windows`](move_entity_between_windows/) | Re-hosts an entity in a new window while keeping `In` callbacks targeted at its current window. | Upstream port | — | All desktop platforms |
| [`set_menus`](set_menus/) | Sets application menus and dispatches menu actions. | Upstream port | — | All desktop platforms |
| [`system_notifications`](system_notifications/) | Posts, replaces, dismisses, and responds to OS notifications. | Upstream port | — | All desktop platforms |
| [`frame_pacing`](frame_pacing/) | Requests an animation frame on every render and logs display-paced FPS. | Go-only | — | All desktop platforms |
| [`toggle_headless`](toggle_headless/) | Switches between windowed and headless modes at runtime with `App.RequestWindowing`. | Upstream port | [Platforms](../docs/guide/platforms.md) | Desktop (`!js`); empty `main()` stub on `js` (`main_js.go`) |

## Platform-specific examples

| Example | Description | Origin | Guide | Platform notes |
|---|---|---|---|---|
| [`layer_shell`](layer_shell/) | Clock drawn on a Wayland layer-shell surface. | Upstream port | [Platforms](../docs/guide/platforms.md) | Linux Wayland only; compiles everywhere with a runtime panic stub on `!linux` (`main_other.go`) |
| [`native_view`](native_view/) | Live `WKWebView` composited inside a GPUI window with key-dispatch interop. | Upstream port | [Platforms](../docs/guide/platforms.md) | macOS only (`darwin && !ios`); compiles everywhere with an off-platform runtime stub (`main_other.go`) |
| [`native_view_appkit_field`](native_view_appkit_field/) | Native AppKit `NSTextView` keeping keyboard focus beside a `WKWebView`. | Upstream port | [Platforms](../docs/guide/platforms.md) | macOS only (`darwin && !ios`); compiles everywhere with an off-platform runtime stub (`main_other.go`) |
| [`ios_ios`](ios_ios/) | Native iOS UIKit + Metal smoke application (`build-simulator.sh`). | Upstream port | [Platforms](../docs/guide/platforms.md) | iOS only (`//go:build ios`); compiles everywhere with an off-platform runtime stub (`main_other.go`) |
| [`web_hello_web`](web_hello_web/) | WebGPU/WebGL2 browser gallery (`index.html`, `gallery.js`, dynamic fonts, HTTP, queue tests). | Upstream port | [Platforms](../docs/guide/platforms.md) | Build-tagged `//go:build js && wasm`; only builds with `GOOS=js GOARCH=wasm` |
