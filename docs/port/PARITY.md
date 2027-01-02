# Parity matrix

Upstream: zed-industries/zed @ `6501df15765d66d6c2a2b66b1eb22434ccef3f86`, read from `_ref/` (all upstream paths below are relative to it). Design and rationale: [DESIGN.md](DESIGN.md).

## 1. What this is

The matrix maps every upstream public item and every upstream test to a Go symbol, a Go test, or a registered deviation. It is split so that parallel stages never edit the same file:

- This file: totals, the naming rules, the file-level map (every upstream `.rs` file to its Go file), the deviation registry, examples, external ports.
- `parity/<area>.md`: one row per public item and per test, grouped by upstream file. One area file per ownership unit.
- `parity/styled-methods.tsv`: the 3099 `Styled` methods the style macros generate, one per line with the Go name.
- `parity/_collisions.md`: Go names that more than one upstream item maps to.

All rows start as `todo` and transition to `done`, `dev:<id>`, or `n/a:<id>` as each item is ported. The port is complete across all 32 core areas and 10 external crate areas; the Go column records the actual Go symbol in this repository, and `go run ./internal/cmd/paritycheck -all-done -lint` validates the matrix against the codebase (run `go run ./internal/cmd/paritycheck -sync` after editing an area file to refresh section 2 counts and fold deviations into section 5).

## 2. Totals

| Crate | Files | LOC | Public items | Tests |
|---|---|---|---|---|
| gpui | 154 | 109267 | 6071 | 578 |
| gpui_platform | 5 | 2820 | 10 | 30 |
| gpui_linux | 28 | 17620 | 91 | 55 |
| gpui_wgpu | 6 | 6335 | 57 | 48 |
| gpui_macos | 12 | 12007 | 60 | 18 |
| gpui_apple | 10 | 4750 | 53 | 21 |
| gpui_windows | 21 | 13443 | 6 | 20 |
| gpui_web | 21 | 8064 | 23 | 21 |
| gpui_ios | 10 | 3705 | 11 | 12 |
| gpui_macros | 15 | 3631 | 19 | 3 |
| gpui_util | 2 | 846 | 37 | 2 |
| gpui_shared_string | 1 | 223 | 4 | 0 |
| gpui_tokio | 1 | 100 | 6 | 0 |
| refineable | 2 | 680 | 15 | 0 |
| scheduler | 5 | 3215 | 100 | 31 |
| sum_tree | 4 | 3555 | 116 | 11 |
| collections | 3 | 418 | 27 | 19 |
| Total | 300 | 190679 | 6706 | 869 |

Public items in gpui include the 3099 macro-generated `Styled` methods. Test attributes: 630 `#[test]`, 178 `#[gpui::test]`, 30 `#[gpui::bench]`, 27 `#[crate::test]`, 3 `#[perf]`, 1 `#[gpui::property_test]`; 5 carry `#[ignore]`.

| Area file | Upstream scope | Milestone | Go paths owned | Files | Public items | Tests |
|---|---|---|---|---|---|---|
| [parity/foundation.md](parity/foundation.md) | collections, gpui_util, gpui_shared_string, gpui_tokio, refineable | M0 | `collections/`, `gpuiutil/`, `refineable/`, `internal/cmd/refinegen`, root `shared_string.go` | 9 | 89 | 21 |
| [parity/sumtree.md](parity/sumtree.md) | sum_tree | M0 | `sumtree/` | 4 | 124 | 11 |
| [parity/scheduler.md](parity/scheduler.md) | scheduler | M0 | `scheduler/` | 5 | 100 | 31 |
| [parity/macros.md](parity/macros.md) | gpui_macros | M0 | `internal/cmd/{stylegen,actiongen}`, root helpers | 4 | 19 | 3 |
| [parity/core-geometry.md](parity/core-geometry.md) | gpui: geometry, color, bounds tree, util, arena, shared_uri, crate root | M0 | root | 8 | 241 | 26 |
| [parity/core-app.md](parity/core-app.md) | gpui: app, entities, contexts, executor, subscriptions, actions, globals, assets, test harness | M0 | root | 18 | 619 | 48 |
| [parity/core-input.md](parity/core-input.md) | gpui: keymap, key dispatch, interactive events, input handler, gestures, tab stops | M0 | root | 10 | 185 | 111 |
| [parity/core-platform.md](parity/core-platform.md) | gpui: platform interfaces, TestPlatform, dispatchers | M0 | root | 11 | 550 | 32 |
| [parity/core-window.md](parity/core-window.md) | gpui: window, element, view, inspector, a11y, native views, prompts | M0 | root | 7 | 373 | 74 |
| [parity/core-style.md](parity/core-style.md) | gpui: style, styled, taffy bridge, scene, paths, spring | M0 | root, `internal/cmd/stylegen` | 7 | 3550 | 24 |
| [parity/core-text.md](parity/core-text.md) | gpui: text system, line layout and wrapping, svg renderer | M0, M2 | root | 7 | 174 | 58 |
| [parity/core-elements.md](parity/core-elements.md) | gpui: elements/* | M0, M3 | root | 13 | 413 | 102 |
| [parity/core-profiler.md](parity/core-profiler.md) | gpui: profiler, debug overlay, hot reload, randomized element tree, bench context | M3 | root | 10 | 244 | 88 |
| [parity/examples-m2.md](parity/examples-m2.md) | gpui: examples (M1, M2 subset) | M1, M2 | `examples/` (hello_world, text, svg, image, internal/support) | 0 | 0 | 0 |
| [parity/examples-a.md](parity/examples-a.md) | gpui: examples | M3 | `examples/` (active_state_bug to popover) | 0 | 0 | 0 |
| [parity/examples-b.md](parity/examples-b.md) | gpui: examples | M3 | `examples/` (text_layout to painting) | 0 | 0 | 0 |
| [parity/examples-c.md](parity/examples-c.md) | gpui: examples | M3 | `examples/` (window to native_view_appkit_field) | 0 | 0 | 0 |
| [parity/examples-d.md](parity/examples-d.md) | gpui: examples (view_example, testing, input, animation) | M3 | `examples/view_example/`, `examples/testing/`, `examples/input/`, `examples/animation/` | 4 | 0 | 15 |
| [parity/core-tests.md](parity/core-tests.md) | gpui: integration tests and benches | M0, M3 | root `_test` files, `bench_focus_cleanup_test.go` | 3 | 0 | 6 |
| [parity/platform-select.md](parity/platform-select.md) | gpui_platform | M1 | `platform/` | 5 | 10 | 34 |
| [parity/linux-common.md](parity/linux-common.md) | gpui_linux: shared state (dispatcher, platform, headless, keyboard, text system) | M1 | `platform/linux/internal/common/`, `platform/linux/platform.go` | 6 | 77 | 17 |
| [parity/linux-dbus.md](parity/linux-dbus.md) | gpui_linux: D-Bus services (power, notifications, portal) | M1 | `platform/linux/internal/dbus/` | 3 | 3 | 4 |
| [parity/linux-platform.md](parity/linux-platform.md) | gpui_linux: entry points, display connection | M1 | `platform/linux/linux.go`, `platform/linux/display_connection.go` | 2 | 30 | 0 |
| [parity/linux-wayland.md](parity/linux-wayland.md) | gpui_linux: Wayland back end | M1 | `platform/linux/wayland/` | 9 | 86 | 22 |
| [parity/linux-x11.md](parity/linux-x11.md) | gpui_linux: X11 back end | M1 | `platform/linux/x11/` | 5 | 18 | 12 |
| [parity/wgpu.md](parity/wgpu.md) | gpui_wgpu: renderer, atlas, context | M1, M4 | `render/wgpu` | 3 | 52 | 18 |
| [parity/gotext.md](parity/gotext.md) | gpui_wgpu: cosmic-text system | M2 | `text/gotext` | 18 | 132 | 30 |
| [parity/apple.md](parity/apple.md) | gpui_apple | M4 | `platform/apple` | 10 | 53 | 21 |
| [parity/macos.md](parity/macos.md) | gpui_macos | M4 | `platform/macos` | 12 | 109 | 18 |
| [parity/ios.md](parity/ios.md) | gpui_ios | M4 | `platform/ios` | 8 | 11 | 13 |
| [parity/windows.md](parity/windows.md) | gpui_windows | M4 | `platform/windows` | 9 | 27 | 20 |
| [parity/web.md](parity/web.md) | gpui_web | M4 | `platform/web` | 16 | 75 | 21 |
| [parity/ext-a11y.md](parity/ext-a11y.md) | accesskit (schema only) | M0 | `a11y` | 3 | 511 | 340 |
| [parity/ext-a11y-atspi.md](parity/ext-a11y-atspi.md) | accesskit_atspi_common, accesskit_unix | M3 | `a11y/atspi` | 34 | 607 | 14 |
| [parity/ext-a11y-consumer.md](parity/ext-a11y-consumer.md) | accesskit_consumer | M3 | `a11y/consumer` | 7 | 370 | 221 |
| [parity/ext-a11y-macos.md](parity/ext-a11y-macos.md) | accesskit_macos | M4 | `a11y/macos` | 10 | 169 | 4 |
| [parity/ext-a11y-windows.md](parity/ext-a11y-windows.md) | accesskit_windows | M4 | `a11y/windows` | 11 | 302 | 27 |
| [parity/ext-etagere.md](parity/ext-etagere.md) | etagere | M0 | `internal/etagere` | 3 | 52 | 25 |
| [parity/ext-lyon.md](parity/ext-lyon.md) | lyon_path, tiny-skia-path | M0 | `internal/lyon` | 11 | 339 | 74 |
| [parity/ext-scap-linux.md](parity/ext-scap-linux.md) | zed-scap (Linux engines: portal + PipeWire, X11) | M1 | `platform/linux/internal/screencap`, `internal/linux/pw` | 15 | 171 | 3 |
| [parity/ext-scap-windows.md](parity/ext-scap-windows.md) | zed-scap (Windows engine), windows-capture | M4 | `internal/win/wgc`, `internal/win/screencap` | 19 | 211 | 16 |
| [parity/ext-taffy.md](parity/ext-taffy.md) | taffy | M0 | `internal/taffy` | 82 | 1145 | 385 |

## 3. Naming and file rules

The rules are deterministic so that two builders derive the same Go name for the same upstream item without seeing each other's work. DESIGN.md section 5.1 gives the reasons.

Symbols:

| # | Upstream | Go |
|---|---|---|
| N1 | type name | same, with whole-word initialisms upper-cased: ID, URL, URI, HTTP, JSON, UTF8, UTF16, IME, GPU, CPU, UUID (`EntityId` -> `EntityID`) |
| N2 | free `fn foo_bar` | `FooBar` (same initialisms per snake segment) |
| N3 | free fn whose Go name equals a type in the same Go package | `New<Type>`; `Type::new` maps to the same function |
| N4 | `rems`, `radians`, `percentage` | the Go conversion `Rems(x)` etc. |
| N5 | method taking `self` | `(Type).FooBar` |
| N6 | associated fn without `self` | `new` -> `NewType`; `new_x` -> `NewTypeX`; `default` -> `DefaultType`; otherwise `TypeFooBar` |
| N7 | inherent impl on one concrete instantiation, e.g. `impl Edges<Length>` | numeric instantiations (`Pixels`, `ScaledPixels`, `DevicePixels`, `Rems`, primitive numbers): method on the generic numeric type. Others: free function `<Type><Inst><Name>` |
| N8 | trait | interface of the same name; the five fluent traits become mixins: `Styled[S]`, `Interactive[S]`, `StatefulInteractive[S]`, `Parent[S]`, `Fluent[S]` |
| N9 | trait method | `Trait.FooBar`, or `(Mixin[S]).FooBar` |
| N10 | `SCREAMING_CONST`, statics | `ScreamingConst` |
| N11 | snake boundary between two digits (`w_1_2`) | underscore kept: `W1_2`; `w_12` is `W12` |
| N12 | enum variants (not listed as rows) | `<Enum><Variant>` constants, or one struct per variant for data-carrying enums |
| N13 | `#[cfg]` alternatives of one item | one Go symbol, bodies in per-GOOS files |
| N14 | test `fn test_foo` or `fn foo` in `bar.rs` | `TestBar_Foo`; benches `BenchmarkBar_Foo`; a named inner test module is inserted after the file stem |

Files:

| # | Rule |
|---|---|
| F1 | One upstream file maps to one Go file. gpui: the path under `src/` with `/` replaced by `_` (`app/entity_map.rs` -> `app_entity_map.go`). Other crates: the path under `src/` inside the crate's Go package. |
| F2 | A path segment `test` or `tests` becomes `testing` (`platform/test/window.rs` -> `platform_testing_window.go`), and a stem ending in `_test` gets `ing` appended, so no production file ends in `_test.go`. |
| F3 | A stem that would end in a GOOS or GOARCH word gets `_impl` appended, so no file picks up an implicit build constraint. |
| F4 | Tests for `x.go` live in `x_test.go` in the same package. Upstream `tests/` directories and `benches/` become `integration_*_test.go` and `bench_*_test.go` in an external test package. |
| F5 | Generated files end in `_gen.go`. |
| F6 | No Go file name starts with `_` or `.` (the go tool ignores them). The doc-only modules `gpui/src/_accessibility.rs` and `gpui/src/_ownership_and_data_flow.rs` (`cfg(doc)`, `gpui/src/gpui.rs:96-99`) become pages under lowercase `docs/` (never `DOCS/`: the macOS and Windows runners have case-insensitive file systems). |

## 4. File map

Every upstream `.rs` file, its Go target, and how many rows it has in its area file. `-` means no Go file (build scripts, crates not ported).

### foundation

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_util/src/arc_cow.rs` | 141 | `-` | 1 | 0 |
| `gpui_util/src/lib.rs` | 705 | `gpuiutil/lib.go` | 36 | 2 |
| `gpui_shared_string/gpui_shared_string.rs` | 223 | `shared_string.go` | 4 | 0 |
| `gpui_tokio/src/gpui_tokio.rs` | 100 | `-` | 6 | 0 |
| `refineable/derive_refineable/src/derive_refineable.rs` | 548 | `internal/cmd/refinegen/main.go` | 1 | 0 |
| `refineable/src/refineable.rs` | 132 | `refineable/refineable.go` | 14 | 0 |
| `collections/src/collections.rs` | 15 | `collections/collections.go` | 6 | 0 |
| `collections/src/vecmap.rs` | 192 | `collections/vecmap.go` | 21 | 0 |
| `collections/src/vecmap_tests.rs` | 211 | `collections/vecmap_test.go` | 0 | 19 |

### sumtree

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `sum_tree/src/cursor.rs` | 861 | `sumtree/cursor.go` | 28 | 0 |
| `sum_tree/src/property_test.rs` | 32 | `sumtree/property_testing.go` | 1 | 0 |
| `sum_tree/src/sum_tree.rs` | 2131 | `sumtree/sum_tree.go` | 53 | 6 |
| `sum_tree/src/tree_map.rs` | 531 | `sumtree/tree_map.go` | 34 | 5 |

### scheduler

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `scheduler/src/clock.rs` | 49 | `scheduler/clock.go` | 7 | 0 |
| `scheduler/src/executor.rs` | 859 | `scheduler/executor.go` | 38 | 0 |
| `scheduler/src/scheduler.rs` | 266 | `scheduler/scheduler.go` | 21 | 0 |
| `scheduler/src/test_scheduler.rs` | 971 | `scheduler/test_scheduler.go` | 34 | 0 |
| `scheduler/src/tests.rs` | 1070 | `scheduler/scheduler_test.go` | 0 | 31 |

### macros

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_macros/src/bench.rs` | 304 | `bench.go` | 0 | 0 |
| `gpui_macros/src/derive_action.rs` | 211 | `internal/cmd/actiongen/main.go` | 0 | 0 |
| `gpui_macros/src/derive_app_context.rs` | 119 | `gpui.go` | 0 | 0 |
| `gpui_macros/src/derive_inspector_reflection.rs` | 305 | `inspector_reflection.go` | 0 | 0 |
| `gpui_macros/src/derive_into_element.rs` | 30 | `element.go` | 0 | 0 |
| `gpui_macros/src/derive_render.rs` | 21 | `element.go` | 0 | 0 |
| `gpui_macros/src/derive_visual_context.rs` | 73 | `gpui.go` | 0 | 0 |
| `gpui_macros/src/gpui_macros.rs` | 331 | `internal/cmd` | 19 | 0 |
| `gpui_macros/src/property_test.rs` | 273 | `testing.go` | 0 | 0 |
| `gpui_macros/src/register_action.rs` | 47 | `action.go` | 0 | 0 |
| `gpui_macros/src/styles.rs` | 1417 | `internal/cmd/stylegen/main.go` | 0 | 0 |
| `gpui_macros/src/test.rs` | 347 | `testing.go` | 0 | 0 |
| `gpui_macros/tests/derive_context.rs` | 13 | `macros_derive_context_test.go` | 0 | 1 |
| `gpui_macros/tests/derive_inspector_reflection.rs` | 133 | `macros_derive_inspector_reflection_test.go` | 0 | 1 |
| `gpui_macros/tests/render_test.rs` | 7 | `macros_render_test_test.go` | 0 | 1 |

### core-geometry

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/arena.rs` | 401 | `-` | 9 | 7 |
| `gpui/src/bounds_tree.rs` | 500 | `bounds_tree.go` | 0 | 2 |
| `gpui/src/color.rs` | 1070 | `color.go` | 46 | 10 |
| `gpui/src/colors.rs` | 123 | `colors.go` | 9 | 0 |
| `gpui/src/geometry.rs` | 4165 | `geometry.go` | 139 | 3 |
| `gpui/src/gpui.rs` | 355 | `gpui.go` | 27 | 0 |
| `gpui/src/prelude.rs` | 9 | `-` | 0 | 0 |
| `gpui/src/shared_uri.rs` | 25 | `shared_uri.go` | 1 | 0 |
| `gpui/src/util.rs` | 252 | `util.go` | 10 | 4 |

### core-app

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/_ownership_and_data_flow.rs` | 140 | `-` | 0 | 0 |
| `gpui/src/action.rs` | 456 | `action.go` | 19 | 0 |
| `gpui/src/app.rs` | 4031 | `app.go` | 209 | 5 |
| `gpui/src/asset_cache.rs` | 358 | `asset_cache.go` | 5 | 5 |
| `gpui/src/assets.rs` | 133 | `assets.go` | 11 | 1 |
| `gpui/src/executor.rs` | 626 | `executor.go` | 43 | 2 |
| `gpui/src/global.rs` | 75 | `global.go` | 6 | 0 |
| `gpui/src/platform_scheduler.rs` | 457 | `platform_scheduler.go` | 3 | 6 |
| `gpui/src/queue.rs` | 541 | `queue.go` | 15 | 3 |
| `gpui/src/seeds.rs` | 67 | `seeds.go` | 1 | 1 |
| `gpui/src/subscription.rs` | 559 | `subscription.go` | 4 | 8 |
| `gpui/src/test.rs` | 172 | `testing.go` | 6 | 0 |
| `gpui/src/app/async_context.rs` | 559 | `app_async_context.go` | 24 | 0 |
| `gpui/src/app/context.rs` | 938 | `app_context.go` | 44 | 0 |
| `gpui/src/app/entity_map.rs` | 1421 | `app_entity_map.go` | 31 | 5 |
| `gpui/src/app/headless_app_context.rs` | 293 | `app_headless_app_context.go` | 16 | 0 |
| `gpui/src/app/test_app.rs` | 647 | `app_test_app.go` | 50 | 4 |
| `gpui/src/app/test_context.rs` | 1562 | `app_test_context.go` | 94 | 8 |
| `gpui/src/app/visual_test_context.rs` | 485 | `app_visual_test_context.go` | 33 | 0 |

### core-input

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/gestures.rs` | 2331 | `gestures.go` | 17 | 37 |
| `gpui/src/input.rs` | 611 | `input.go` | 18 | 2 |
| `gpui/src/interactive.rs` | 998 | `interactive.go` | 56 | 2 |
| `gpui/src/key_dispatch.rs` | 2200 | `key_dispatch.go` | 0 | 25 |
| `gpui/src/keymap.rs` | 1143 | `keymap.go` | 12 | 24 |
| `gpui/src/tab_stop.rs` | 501 | `tab_stop.go` | 1 | 10 |
| `gpui/src/keymap/binding.rs` | 166 | `keymap_binding.go` | 12 | 0 |
| `gpui/src/keymap/context.rs` | 888 | `keymap_context.go` | 19 | 11 |
| `gpui/src/platform/keyboard.rs` | 41 | `platform_keyboard.go` | 7 | 0 |
| `gpui/src/platform/keystroke.rs` | 813 | `platform_keystroke.go` | 43 | 0 |

### core-platform

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/platform.rs` | 4116 | `platform.go` | 426 | 22 |
| `gpui/src/platform/app_menu.rs` | 426 | `platform_app_menu.go` | 23 | 2 |
| `gpui/src/platform/layer_shell.rs` | 83 | `platform_layer_shell.go` | 4 | 0 |
| `gpui/src/platform/platform_info.rs` | 49 | `platform_platform_info.go` | 4 | 0 |
| `gpui/src/platform/popup.rs` | 134 | `platform_popup.go` | 4 | 0 |
| `gpui/src/platform/scap_screen_capture.rs` | 325 | `platform_scap_screen_capture.go` | 1 | 0 |
| `gpui/src/platform/test.rs` | 12 | `platform_testing.go` | 0 | 0 |
| `gpui/src/platform/threaded_dispatcher.rs` | 744 | `platform_threaded_dispatcher.go` | 6 | 8 |
| `gpui/src/platform/visual_test.rs` | 280 | `platform_visual_testing.go` | 3 | 0 |
| `gpui/src/platform/test/dispatcher.rs` | 148 | `platform_testing_dispatcher.go` | 15 | 0 |
| `gpui/src/platform/test/display.rs` | 44 | `platform_testing_display.go` | 0 | 0 |
| `gpui/src/platform/test/platform.rs` | 861 | `platform_testing_platform.go` | 3 | 0 |
| `gpui/src/platform/test/window.rs` | 742 | `platform_testing_window.go` | 26 | 0 |

### core-window

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/_accessibility.rs` | 295 | `-` | 0 | 0 |
| `gpui/src/element.rs` | 1000 | `element.go` | 32 | 3 |
| `gpui/src/inspector.rs` | 271 | `inspector.go` | 10 | 0 |
| `gpui/src/view.rs` | 667 | `view.go` | 15 | 0 |
| `gpui/src/window.rs` | 11169 | `window.go` | 299 | 47 |
| `gpui/src/window/a11y.rs` | 905 | `window_a11y.go` | 4 | 13 |
| `gpui/src/window/native_view.rs` | 897 | `window_native_view.go` | 6 | 11 |
| `gpui/src/window/prompts.rs` | 232 | `window_prompts.go` | 7 | 0 |
| `gpui/src/window/a11y/debug.rs` | 330 | `window_a11y_debug.go` | 0 | 0 |

### core-style

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/path_builder.rs` | 577 | `path_builder.go` | 22 | 0 |
| `gpui/src/path_winding.rs` | 842 | `path_winding.go` | 0 | 5 |
| `gpui/src/scene.rs` | 1475 | `scene.go` | 44 | 4 |
| `gpui/src/spring.rs` | 830 | `spring.go` | 28 | 11 |
| `gpui/src/style.rs` | 1529 | `style.go` | 44 | 3 |
| `gpui/src/styled.rs` | 904 | `styled.go` | 3216 | 0 |
| `gpui/src/taffy.rs` | 787 | `taffy.go` | 11 | 1 |

### core-text

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/svg_renderer.rs` | 854 | `svg_renderer.go` | 11 | 10 |
| `gpui/src/text_system.rs` | 1401 | `text_system.go` | 72 | 4 |
| `gpui/src/text_system/font_fallbacks.rs` | 21 | `text_system_font_fallbacks.go` | 3 | 0 |
| `gpui/src/text_system/font_features.rs` | 163 | `text_system_font_features.go` | 4 | 0 |
| `gpui/src/text_system/line.rs` | 1871 | `text_system_line.go` | 20 | 12 |
| `gpui/src/text_system/line_layout.rs` | 1091 | `text_system_line_layout.go` | 22 | 11 |
| `gpui/src/text_system/line_wrapper.rs` | 2068 | `text_system_line_wrapper.go` | 12 | 21 |

### core-elements

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/elements/anchored.rs` | 571 | `elements_anchored.go` | 12 | 4 |
| `gpui/src/elements/animation.rs` | 1142 | `elements_animation.go` | 22 | 14 |
| `gpui/src/elements/canvas.rs` | 87 | `elements_canvas.go` | 2 | 0 |
| `gpui/src/elements/container_query.rs` | 118 | `elements_container_query.go` | 2 | 0 |
| `gpui/src/elements/deferred.rs` | 311 | `elements_deferred.go` | 4 | 2 |
| `gpui/src/elements/div.rs` | 5865 | `elements_div.go` | 176 | 28 |
| `gpui/src/elements/image_cache.rs` | 322 | `elements_image_cache.go` | 21 | 0 |
| `gpui/src/elements/img.rs` | 910 | `elements_img.go` | 19 | 5 |
| `gpui/src/elements/list.rs` | 3883 | `elements_list.go` | 43 | 41 |
| `gpui/src/elements/mod.rs` | 27 | `elements_mod.go` | 0 | 0 |
| `gpui/src/elements/surface.rs` | 126 | `elements_surface.go` | 4 | 0 |
| `gpui/src/elements/svg.rs` | 729 | `elements_svg.go` | 29 | 4 |
| `gpui/src/elements/text.rs` | 1312 | `elements_text.go` | 33 | 2 |
| `gpui/src/elements/uniform_list.rs` | 928 | `elements_uniform_list.go` | 26 | 2 |

### core-profiler

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/src/bench.rs` | 65 | `bench.go` | 2 | 0 |
| `gpui/src/debug_overlay.rs` | 428 | `debug_overlay.go` | 2 | 6 |
| `gpui/src/hot_reload.rs` | 248 | `-` | 0 | 2 |
| `gpui/src/profiler.rs` | 2226 | `profiler.go` | 88 | 15 |
| `gpui/src/randomized_element_tree.rs` | 2058 | `randomized_element_tree.go` | 50 | 6 |
| `gpui/src/app/bench_context.rs` | 1614 | `app_bench_context.go` | 32 | 6 |
| `gpui/src/profiler/actions.rs` | 213 | `profiler_actions.go` | 13 | 0 |
| `gpui/src/profiler/hang.rs` | 1865 | `profiler_hang.go` | 16 | 20 |
| `gpui/src/profiler/journal.rs` | 3544 | `profiler_journal.go` | 34 | 27 |
| `gpui/src/profiler/hang/monitor.rs` | 120 | `profiler_hang_monitor.go` | 4 | 0 |

### examples-m2

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/examples/hello_world.rs` | 127 | `examples/hello_world/main.go` | 0 | 0 |
| `gpui/examples/text.rs` | 432 | `examples/text/main.go` | 0 | 0 |
| `gpui/examples/example_support/fonts.rs` | 44 | `examples/internal/support/fonts.go` | 0 | 0 |
| `gpui/examples/image/image.rs` | 220 | `examples/image_example/main.go` | 0 | 0 |
| `gpui/examples/svg/svg.rs` | 108 | `examples/svg_example/main.go` | 0 | 0 |

### examples-a

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/examples/active_state_bug.rs` | 47 | `examples/active_state_bug/main.go` | 0 | 0 |
| `gpui/examples/anchor.rs` | 207 | `examples/anchor/main.go` | 0 | 0 |
| `gpui/examples/data_table.rs` | 494 | `examples/data_table/main.go` | 0 | 0 |
| `gpui/examples/gradient.rs` | 278 | `examples/gradient/main.go` | 0 | 0 |
| `gpui/examples/grid_layout.rs` | 95 | `examples/grid_layout/main.go` | 0 | 0 |
| `gpui/examples/list_example.rs` | 176 | `examples/list_example/main.go` | 0 | 0 |
| `gpui/examples/opacity.rs` | 195 | `examples/opacity/main.go` | 0 | 0 |
| `gpui/examples/paths_bench.rs` | 113 | `examples/paths_bench/main.go` | 0 | 0 |
| `gpui/examples/pattern.rs` | 136 | `examples/pattern/main.go` | 0 | 0 |
| `gpui/examples/popover.rs` | 197 | `examples/popover/main.go` | 0 | 0 |
| `gpui/examples/scrollable.rs` | 78 | `examples/scrollable/main.go` | 0 | 0 |
| `gpui/examples/tree.rs` | 64 | `examples/tree/main.go` | 0 | 0 |
| `gpui/examples/uniform_list.rs` | 71 | `examples/uniform_list/main.go` | 0 | 0 |

### examples-b

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/examples/a11y.rs` | 272 | `examples/a11y/main.go` | 0 | 0 |
| `gpui/examples/drag_drop.rs` | 158 | `examples/drag_drop/main.go` | 0 | 0 |
| `gpui/examples/focus_visible.rs` | 235 | `examples/focus_visible/main.go` | 0 | 0 |
| `gpui/examples/mouse_pressure.rs` | 87 | `examples/mouse_pressure/main.go` | 0 | 0 |
| `gpui/examples/ownership_post.rs` | 56 | `examples/ownership_post/main.go` | 0 | 0 |
| `gpui/examples/painting.rs` | 533 | `examples/painting/main.go` | 0 | 0 |
| `gpui/examples/shadow.rs` | 622 | `examples/shadow/main.go` | 0 | 0 |
| `gpui/examples/svg_animation.rs` | 222 | `examples/svg_animation/main.go` | 0 | 0 |
| `gpui/examples/tab_stop.rs` | 220 | `examples/tab_stop/main.go` | 0 | 0 |
| `gpui/examples/text_layout.rs` | 117 | `examples/text_layout/main.go` | 0 | 0 |
| `gpui/examples/text_wrapper.rs` | 144 | `examples/text_wrapper/main.go` | 0 | 0 |

### examples-c

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/examples/gif_viewer.rs` | 62 | `examples/gif_viewer/main.go` | 0 | 0 |
| `gpui/examples/image_gallery.rs` | 300 | `examples/image_gallery/main.go` | 0 | 0 |
| `gpui/examples/image_loading.rs` | 232 | `examples/image_loading/main.go` | 0 | 0 |
| `gpui/examples/layer_shell.rs` | 101 | `examples/layer_shell/main.go` | 0 | 0 |
| `gpui/examples/move_entity_between_windows.rs` | 160 | `examples/move_entity_between_windows/main.go` | 0 | 0 |
| `gpui/examples/native_view.rs` | 571 | `examples/native_view/example_macos.go`, `examples/native_view/main_other.go` | 0 | 0 |
| `gpui/examples/native_view_appkit_field.rs` | 226 | `examples/native_view_appkit_field/example_macos.go`, `examples/native_view_appkit_field/main_other.go` | 0 | 0 |
| `gpui/examples/on_window_close_quit.rs` | 103 | `examples/on_window_close_quit/main.go` | 0 | 0 |
| `gpui/examples/set_menus.rs` | 134 | `examples/set_menus/main.go` | 0 | 0 |
| `gpui/examples/system_notifications.rs` | 155 | `examples/system_notifications/main.go` | 0 | 0 |
| `gpui/examples/toggle_headless.rs` | 309 | `examples/toggle_headless/main.go` | 0 | 0 |
| `gpui/examples/window.rs` | 355 | `examples/window/main.go` | 0 | 0 |
| `gpui/examples/window_movable.rs` | 131 | `examples/window_movable/main.go` | 0 | 0 |
| `gpui/examples/window_positioning.rs` | 246 | `examples/window_positioning/main.go` | 0 | 0 |
| `gpui/examples/window_shadow.rs` | 252 | `examples/window_shadow/main.go` | 0 | 0 |

### examples-d

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/examples/animation.rs` | 373 | `examples/animation/main.go` | 0 | 1 |
| `gpui/examples/input.rs` | 912 | `examples/input/main.go` | 0 | 3 |
| `gpui/examples/testing.rs` | 561 | `examples/testing/main.go` | 0 | 7 |
| `gpui/examples/view_example/example_editor.rs` | 541 | `examples/view_example/example_editor.go` | 0 | 0 |
| `gpui/examples/view_example/example_input.rs` | 121 | `examples/view_example/example_input.go` | 0 | 0 |
| `gpui/examples/view_example/example_tests.rs` | 131 | `examples/view_example/example_tests_test.go` | 0 | 4 |
| `gpui/examples/view_example/example_text_area.rs` | 118 | `examples/view_example/example_text_area.go` | 0 | 0 |
| `gpui/examples/view_example/view_example_main.rs` | 179 | `examples/view_example/view_example_main.go` | 0 | 0 |

### core-tests

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui/build.rs` | 47 | `-` | 0 | 0 |
| `gpui/benches/focus_cleanup.rs` | 141 | `bench_focus_cleanup_test.go` | 0 | 3 |
| `gpui/tests/action_macros.rs` | 55 | `integration_action_macros_test.go` | 0 | 1 |
| `gpui/tests/eq_hash.rs` | 36 | `integration_eq_hash_test.go` | 0 | 2 |
### platform-select

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_platform/benches/atlas_upload.rs` | 264 | `platform/bench_atlas_upload_test.go` | 0 | 0 |
| `gpui_platform/benches/inspector_render.rs` | 279 | `platform/bench_inspector_render_test.go` | 0 | 2 |
| `gpui_platform/benches/primitives.rs` | 443 | `platform/bench_primitives_test.go` | 0 | 1 |
| `gpui_platform/benches/randomized_element_tree.rs` | 1603 | `platform/bench_randomized_element_tree_test.go` | 0 | 24 |
| `gpui_platform/src/gpui_platform.rs` | 231 | `platform/platform.go` | 10 | 3 |

### linux-common

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_linux/src/linux/dispatcher.rs` | 369 | `platform/linux/internal/common/dispatcher.go` | 4 | 1 |
| `gpui_linux/src/linux/headless.rs` | 47 | `platform/linux/internal/common/headless.go` | 0 | 0 |
| `gpui_linux/src/linux/keyboard.rs` | 22 | `platform/linux/internal/common/keyboard.go` | 0 | 0 |
| `gpui_linux/src/linux/platform.rs` | 2223 | `platform/linux/platform.go`, `platform/linux/internal/common/common.go` | 1 | 16 |
| `gpui_linux/src/linux/text_system.rs` | 1 | `platform/linux/internal/common/text_system.go` | 0 | 0 |
| `gpui_linux/src/linux/headless/window.rs` | 208 | `platform/linux/internal/common/headless_window.go` | 0 | 0 |

### linux-dbus

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_linux/src/linux/power.rs` | 265 | `platform/linux/internal/dbus/power.go` | 0 | 2 |
| `gpui_linux/src/linux/system_notifications.rs` | 154 | `platform/linux/internal/dbus/system_notifications.go` | 0 | 1 |
| `gpui_linux/src/linux/xdg_desktop_portal.rs` | 249 | `platform/linux/internal/dbus/xdg_desktop_portal.go` | 3 | 1 |

### linux-platform

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_linux/src/gpui_linux.rs` | 4 | `platform/linux/linux.go` | 0 | 0 |
| `gpui_linux/src/linux.rs` | 54 | `platform/linux/linux.go` | 2 | 0 |
| `gpui_linux/src/linux/display_connection.rs` | 222 | `platform/linux/display_connection.go` | 0 | 0 |

### linux-wayland

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_linux/src/linux/wayland.rs` | 42 | `platform/linux/wayland/wayland.go` | 0 | 0 |
| `gpui_linux/src/linux/wayland/client.rs` | 3454 | `platform/linux/wayland/client.go` (1-1967), `platform/linux/wayland/client_input.go` (1968-3454) | 20 | 10 |
| `gpui_linux/src/linux/wayland/clipboard.rs` | 257 | `platform/linux/wayland/clipboard.go` | 0 | 0 |
| `gpui_linux/src/linux/wayland/cursor.rs` | 152 | `platform/linux/wayland/cursor.go` | 0 | 0 |
| `gpui_linux/src/linux/wayland/display.rs` | 77 | `platform/linux/wayland/display.go` | 0 | 1 |
| `gpui_linux/src/linux/wayland/layer_shell.rs` | 26 | `platform/linux/wayland/layer_shell.go` | 0 | 0 |
| `gpui_linux/src/linux/wayland/popup.rs` | 38 | `platform/linux/wayland/popup.go` | 0 | 0 |
| `gpui_linux/src/linux/wayland/serial.rs` | 169 | `platform/linux/wayland/serial.go` | 0 | 5 |
| `gpui_linux/src/linux/wayland/window.rs` | 2627 | `platform/linux/wayland/window.go` | 45 | 6 |

### linux-x11

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_linux/src/linux/x11.rs` | 13 | `platform/linux/x11/x11.go` | 0 | 0 |
| `gpui_linux/src/linux/x11/client.rs` | 3219 | `platform/linux/x11/client.go` | 8 | 11 |
| `gpui_linux/src/linux/x11/clipboard.rs` | 1287 | `platform/linux/x11/clipboard.go` | 2 | 0 |
| `gpui_linux/src/linux/x11/display.rs` | 56 | `platform/linux/x11/display.go` | 0 | 0 |
| `gpui_linux/src/linux/x11/event.rs` | 154 | `platform/linux/x11/event.go` | 0 | 1 |
| `gpui_linux/src/linux/x11/window.rs` | 2098 | `platform/linux/x11/window.go` | 3 | 0 |
| `gpui_linux/src/linux/x11/xim_handler.rs` | 133 | `platform/linux/x11/xim_handler.go` | 3 | 0 |
### wgpu

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_wgpu/src/gpui_wgpu.rs` | 15 | `render/wgpu/gpui_wgpu.go` | 0 | 0 |
| `gpui_wgpu/src/wgpu_atlas.rs` | 568 | `render/wgpu/wgpu_atlas.go` | 8 | 5 |
| `gpui_wgpu/src/wgpu_context.rs` | 848 | `render/wgpu/wgpu_context.go` | 21 | 3 |
| `gpui_wgpu/src/wgpu_renderer.rs` | 2900 | `render/wgpu/wgpu_renderer.go` | 23 | 10 |

### gotext

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_wgpu/benches/layout_line.rs` | 104 | `text/gotext/bench_layout_line_test.go` | 0 | 0 |
| `gpui_wgpu/src/cosmic_text_system.rs` | 1900 | `text/gotext/text_system.go` | 5 | 30 |
### apple

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_apple/build.rs` | 222 | `-` | 1 | 0 |
| `gpui_apple/src/dispatcher.rs` | 201 | `platform/apple/dispatcher.go` | 4 | 0 |
| `gpui_apple/src/display_link.rs` | 104 | `platform/apple/display_link.go` | 5 | 0 |
| `gpui_apple/src/gpui_apple.rs` | 47 | `platform/apple/gpui_apple.go` | 1 | 1 |
| `gpui_apple/src/keychain.rs` | 283 | `platform/apple/keychain.go` | 6 | 4 |
| `gpui_apple/src/metal_atlas.rs` | 572 | `platform/apple/metal_atlas.go` | 1 | 6 |
| `gpui_apple/src/metal_renderer.rs` | 1903 | `platform/apple/metal_renderer.go` | 26 | 3 |
| `gpui_apple/src/open_type.rs` | 171 | `platform/apple/open_type.go` | 1 | 0 |
| `gpui_apple/src/process_info.rs` | 182 | `platform/apple/process_info.go` | 5 | 1 |
| `gpui_apple/src/text_system.rs` | 1065 | `platform/apple/text_system.go` | 3 | 6 |

### macos

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_macos/src/display.rs` | 182 | `platform/macos/display.go` | 0 | 0 |
| `gpui_macos/src/display_link.rs` | 712 | `platform/macos/display_link.go` | 40 | 4 |
| `gpui_macos/src/events.rs` | 579 | `platform/macos/events.go` | 0 | 0 |
| `gpui_macos/src/gpui_macos.rs` | 126 | `platform/macos/gpui_macos.go` | 0 | 0 |
| `gpui_macos/src/keyboard.rs` | 1508 | `platform/macos/keyboard.go` | 0 | 0 |
| `gpui_macos/src/pasteboard.rs` | 512 | `platform/macos/pasteboard.go` | 15 | 6 |
| `gpui_macos/src/platform.rs` | 1680 | `platform/macos/platform.go` | 2 | 0 |
| `gpui_macos/src/screen_capture.rs` | 291 | `platform/macos/screen_capture.go` | 2 | 0 |
| `gpui_macos/src/system_notifications.rs` | 415 | `platform/macos/system_notifications.go` | 0 | 1 |
| `gpui_macos/src/window.rs` | 4344 | `platform/macos/window.go` | 1 | 1 |
| `gpui_macos/src/window_appearance.rs` | 36 | `platform/macos/window_appearance.go` | 0 | 0 |
| `gpui_macos/src/window/native_views.rs` | 1622 | `platform/macos/window_native_views.go` | 0 | 6 |

### ios

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_ios/examples/ios.rs` | 64 | `examples/ios_ios/main.go` | 0 | 0 |
| `gpui_ios/src/gpui_ios.rs` | 21 | `platform/ios/gpui_ios_impl.go` | 1 | 0 |
| `gpui_ios/src/ios.rs` | 58 | `platform/ios/ios.go` | 1 | 0 |
| `gpui_ios/src/ios/application.rs` | 543 | `platform/ios/application.go` | 0 | 6 |
| `gpui_ios/src/ios/display.rs` | 97 | `platform/ios/display.go` | 0 | 0 |
| `gpui_ios/src/ios/events.rs` | 128 | `platform/ios/events.go` | 6 | 0 |
| `gpui_ios/src/ios/platform.rs` | 519 | `platform/ios/platform.go` | 2 | 0 |
| `gpui_ios/src/ios/text_input.rs` | 1111 | `platform/ios/text_input.go` | 0 | 2 |
| `gpui_ios/src/ios/window.rs` | 1105 | `platform/ios/window.go` | 1 | 4 |
| `gpui_ios/tests/text_input.rs` | 59 | `platform/ios/integration_text_input_test.go` | 0 | 0 |

### windows

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_windows/build.rs` | 232 | `-` | 2 | 0 |
| `gpui_windows/src/clipboard.rs` | 402 | `platform/windows/clipboard.go` | 0 | 0 |
| `gpui_windows/src/destination_list.rs` | 207 | `platform/windows/destination_list.go` | 0 | 0 |
| `gpui_windows/src/dialog.rs` | 340 | `platform/windows/dialog.go` | 0 | 6 |
| `gpui_windows/src/direct_manipulation.rs` | 361 | `platform/windows/direct_manipulation.go` | 0 | 0 |
| `gpui_windows/src/direct_write.rs` | 2076 | `platform/windows/direct_write.go` | 0 | 4 |
| `gpui_windows/src/directx_atlas.rs` | 420 | `platform/windows/directx_atlas.go` | 0 | 1 |
| `gpui_windows/src/directx_devices.rs` | 194 | `platform/windows/directx_devices.go` | 0 | 0 |
| `gpui_windows/src/directx_renderer.rs` | 2083 | `platform/windows/directx_renderer.go` | 1 | 0 |
| `gpui_windows/src/dispatcher.rs` | 191 | `platform/windows/dispatcher.go` | 0 | 0 |
| `gpui_windows/src/display.rs` | 244 | `platform/windows/display.go` | 0 | 0 |
| `gpui_windows/src/events.rs` | 1844 | `platform/windows/events.go` | 0 | 0 |
| `gpui_windows/src/gpui_windows.rs` | 43 | `platform/windows/gpui_windows_impl.go` | 0 | 0 |
| `gpui_windows/src/keyboard.rs` | 371 | `platform/windows/keyboard.go` | 0 | 1 |
| `gpui_windows/src/platform.rs` | 2045 | `platform/windows/platform.go` | 2 | 4 |
| `gpui_windows/src/system_notifications.rs` | 198 | `platform/windows/system_notifications.go` | 0 | 0 |
| `gpui_windows/src/system_settings.rs` | 87 | `platform/windows/system_settings.go` | 0 | 0 |
| `gpui_windows/src/util.rs` | 191 | `platform/windows/util.go` | 0 | 0 |
| `gpui_windows/src/vsync.rs` | 119 | `platform/windows/vsync.go` | 0 | 2 |
| `gpui_windows/src/window.rs` | 1742 | `platform/windows/window.go` | 1 | 2 |
| `gpui_windows/src/wrapper.rs` | 53 | `platform/windows/wrapper.go` | 0 | 0 |

### web

| Upstream file | LOC | Go file | Public items | Tests |
|---|---|---|---|---|
| `gpui_web/examples/hello_web/dynamic_fonts.rs` | 130 | `examples/web_hello_web/dynamic_fonts.go` | 0 | 0 |
| `gpui_web/examples/hello_web/font_fallback_test.rs` | 117 | `examples/web_hello_web/font_fallback_testing.go` | 0 | 0 |
| `gpui_web/examples/hello_web/http_client_test.rs` | 50 | `examples/web_hello_web/http_client_testing.go` | 0 | 0 |
| `gpui_web/examples/hello_web/main.rs` | 464 | `examples/web_hello_web/main.go` | 0 | 0 |
| `gpui_web/examples/hello_web/queue_test.rs` | 122 | `examples/web_hello_web/queue_testing.go` | 0 | 0 |
| `gpui_web/src/canvas_fallback.rs` | 490 | `platform/web/canvas_fallback.go` | 3 | 7 |
| `gpui_web/src/canvas_text.rs` | 197 | `platform/web/canvas_text.go` | 0 | 0 |
| `gpui_web/src/dispatcher.rs` | 425 | `platform/web/dispatcher.go` | 2 | 0 |
| `gpui_web/src/display.rs` | 107 | `platform/web/display.go` | 2 | 0 |
| `gpui_web/src/events.rs` | 1516 | `platform/web/events.go` | 1 | 2 |
| `gpui_web/src/glyph_cache.rs` | 133 | `platform/web/glyph_cache.go` | 0 | 3 |
| `gpui_web/src/gpui_web.rs` | 54 | `platform/web/gpui_web.go` | 0 | 0 |
| `gpui_web/src/http_client.rs` | 312 | `platform/web/http_client.go` | 5 | 0 |
| `gpui_web/src/ime_mirror.rs` | 618 | `platform/web/ime_mirror.go` | 0 | 0 |
| `gpui_web/src/keyboard.rs` | 13 | `platform/web/keyboard.go` | 1 | 0 |
| `gpui_web/src/logging.rs` | 45 | `platform/web/logging.go` | 1 | 0 |
| `gpui_web/src/platform.rs` | 846 | `platform/web/platform.go` | 7 | 0 |
| `gpui_web/src/run_replacements.rs` | 594 | `platform/web/run_replacements.go` | 0 | 9 |
| `gpui_web/src/text_system.rs` | 509 | `platform/web/text_system.go` | 0 | 0 |
| `gpui_web/src/viewport.rs` | 268 | `platform/web/viewport.go` | 0 | 0 |
| `gpui_web/src/window.rs` | 1054 | `platform/web/window.go` | 1 | 0 |

## 5. Deviations and limits

A row may leave `todo` only as `done`, `dev:<id>` or `n/a:<id>` with an id from these tables, or temporarily as `blocked:<stage>` while it waits for a later stage. `blocked:owner` is not used. New ids are registered by the stage that needs them in a `## Deviations registered here` table at the end of its own area file, with the upstream location and the reason; exit stages fold them into this section.

A row that uses a limit cites it as `dev:L-<x>` when the behaviour differs and `n/a:L-<x>` when the item cannot exist in Go.

Known parity limits (behaviour differs):

| Id | Limit | Upstream | Source |
|---|---|---|---|
| L-GLYPH | Linux glyph rasterisation differs from swash | `gpui_wgpu/src/cosmic_text_system.rs:18`, `:52` | RESEARCH-deps.md |
| L-JPEG | JPEG decode may differ in pixel values | `gpui/src/platform.rs:3462-3486` | RESEARCH-deps.md |
| L-SVGTEXT | text and embedded images inside SVG | `gpui/src/svg_renderer.rs:369-517` | RESEARCH-deps.md |
| L-WGPUVER | the binding is wgpu-native v29 (oliverbestmann/webgpu v1.38.1) while upstream targets wgpu 30; where v29 lacks `EnumerateAdapters`, `DUAL_SOURCE_BLENDING` or `TRANSIENT_ATTACHMENT`, M1-wgpu-context's fallbacks apply (RequestAdapter with the compositor hint, the non-subpixel path, plain RENDER_ATTACHMENT) | `gpui_wgpu/src/wgpu_context.rs:215`, `:531`, `:442-446`, `gpui_wgpu/src/wgpu_renderer.rs:1571` | owner decision (DESIGN.md 14.3); TECH_DEBT.md tracks bumping the binding |
| L-WEBTHREADS | Go wasm has no threads, so the multi-threaded web dispatcher mode is absent; shared paths follow the single-threaded branch | `gpui_web/src/platform.rs:147-156`, `gpui_web/src/dispatcher.rs` | owner decision (DESIGN.md 14.3) |

Intentional deviations (behaviour kept, form changed):

| Id | Deviation | Upstream evidence | DESIGN |
|---|---|---|---|
| D-NAME | Constructor functions that collide with a type become `New<Type>`; `Element::id` and `Element::a11y_synthetic_children` are `ElementID` and `ElementA11ySyntheticChildren`; digit boundaries keep `_` | `gpui/src/elements/div.rs:1844` (`div()` next to `Div` at `:1905`), `gpui/src/element.rs:66`, `gpui/src/elements/div.rs:803` | 5.1, 6.5 |
| D-RAII | No `Drop`: `Release`, `Cancel`, `Unsubscribe` are explicit, with a GC cleanup as safety net for handles only | `gpui/src/app/entity_map.rs:440-466`, `gpui/src/window.rs:674`, `gpui/src/subscription.rs:300`, `scheduler/src/executor.rs:437` | 5.2 |
| D-OPT | `Option` and `Result` become `(T, bool)`, `(T, error)`, nil-able types, or `Option[T]` fields | `gpui/src/style.rs:240` | 5.3 |
| D-VOID | Closure APIs generic over a return type get a void form and an `R`-suffixed generic form | `gpui/src/app/entity_map.rs:577-585` | 5.4 |
| D-EMIT | `EventEmitter<E>` is not enforced at compile time | `gpui/src/gpui.rs:299`, `gpui/src/app/context.rs:93-108` | 5.4 |
| D-COND | Conditional trait impls are always-present methods with a run-time check | `gpui/src/elements/div.rs:4281`, `gpui/src/view.rs:112` | 5.4 |
| D-INTO | `impl Into<X>` parameters are concrete types, sealed `IntoX` interfaces, or union-constrained generic methods | `gpui_macros/src/styles.rs:689`, `gpui/src/elements/div.rs:803` | 5.4 |
| D-GEOM | Geometry containers split into a numeric family with arithmetic and an `...Of[T]` family; impls on one instantiation become free functions | `gpui/src/geometry.rs:86`, `:397`, `:724`, `:1785`, `:2349`, `gpui/src/style.rs:190` | 6.1 |
| D-STRING | `SharedString` is a Go string type; `ArcCow` is not ported | `gpui_shared_string/gpui_shared_string.rs:15`, `gpui_util/src/arc_cow.rs:9` | 5.5 |
| D-ASYNC | Futures become coroutine tasks; `.await` is `Await(cx)`; `Task<T>` and `Task<Result<T>>` are both `*Task[T]` returning `(T, error)`; app access from tasks goes through `AsyncApp.Update` | `scheduler/src/scheduler.rs:100-135`, `gpui/src/app/async_context.rs:22-34` | 5.6, 6.3 |
| D-RNG | Seeded PCG instead of Rust `StdRng`: same determinism, different interleavings per seed | `scheduler/src/test_scheduler.rs:904` | 5.6 |
| D-ARENA | Element arena replaced by the GC and frame pools | `gpui/src/arena.rs:81`, `:218` | 5.7 |
| D-TOKIO | `gpui_tokio` not ported | `gpui_tokio/src/gpui_tokio.rs:12-97` | 5.7 |
| D-HOTRELOAD | subsecond hot reload not ported | `gpui/src/gpui.rs:69-70`, `gpui/src/hot_reload.rs` | 5.7 |
| D-PROPTEST | Property tests run seeded generators without shrinking | `gpui/src/test.rs:43-66`, `sum_tree/src/property_test.rs` | 5.7 |
| D-BENCH | Criterion benches become `testing.B` benchmarks | `gpui_macros/src/gpui_macros.rs:222`, `gpui/src/bench.rs:18-51` | 5.7 |
| D-SCHEMA | Action JSON schema from an in-repo reflector instead of schemars | `gpui/src/action.rs:139` | 5.7 |
| D-FEATURE | Cargo features become always-compiled code, run-time switches, or the build tag `gpui_profiler` | `gpui/Cargo.toml:20-57` | 5.7 |
| D-HTTP | `http_client` crate becomes the `HTTPClient` interface over `net/http` | `gpui/src/gpui.rs:6`, `gpui/src/app.rs:3747` | 5.7 |
| D-MACRO | Proc macros become generators, embedding, reflection or helpers | `gpui_macros/src/gpui_macros.rs:20-317` | 9 |

Area-registered deviations (folded from `parity/*.md` by `paritycheck -sync`):

| Id | Area | Deviation | Upstream | Reason |
|---|---|---|---|---|
| D-A11YHASH | `core-window` | `A11ySubtreeBuilder.SyntheticNodeID` hashes the parent id and `gpui.Hash(key)` with FxHasher instead of std `DefaultHasher` (SipHash-1-3), so synthetic node ids differ numerically from upstream; uniqueness and stability per parent and key are the same | `gpui/src/window/a11y.rs:335` | Go has no std SipHash-1-3 and keys are generic, not `impl Hash` |
| D-ACTIONDATA | `core-app` | The `Self: Sized` associated functions of `Action` (`name_for_type`, `build`, `action_json_schema`, `deprecated_aliases`, `deprecation_message`, `documentation`) are fields of the `ActionData` registration record (upstream's `MacroActionData`); `MacroActionBuilder` / `inventory` are `RegisterAction` from `init`; `as_any` is a Go type assertion | `gpui/src/action.rs:117-190`, `:267-290` | Go interfaces have no static methods; DESIGN 6.4 |
| D-ALT | `ext-a11y` | Rust's alternate `{:#?}` Debug form is not provided; `String` returns the default form only. |  | M0-a11y-geometry |
| D-ANCHOREDCLAMP | `core-elements` | Added `AnchoredFitModeClampToWindowWithMargin(edges)` / `Anchored.ClampToWindowWithMargin`: the `Attach` side flip measures room inside the viewport inset by `edges`, then the bounds are clamped into the viewport inset by `edges` plus the client inset, left/top winning when the element is larger | `gpui/src/elements/anchored.rs:255-285` | `SnapToWindowWithMargin` adds its margin only when the element crosses the window edge, so an overlay ending 1-7 px inside the edge keeps that gap instead of the margin |
| D-ANCHOREDPARENT | `core-elements` | Added `Anchored.AttachToParent(corner)`: the anchored node gets `top: 0; left: 0` insets inside an extra absolute node inset 0 on every side, so that node's bounds are the parent's padding box; prepaint uses them as the `Attach` target in window mode (offset and side flip as `Attach`). Children keep the parent's size as available space, as an in-place anchored element does | `gpui/src/elements/anchored.rs:124-300` | upstream anchors to an explicit point or bounds, or to its own static position, which in a centring flex parent is the parent's centre; popovers need a zero-size absolute wrapper at the trigger's corner, and a render function has no target bounds for `Attach` |
| D-ANIMEXT | `core-elements` | `AnimationExt`, a blanket extension trait over every `IntoElement`, is three free generic functions `WithAnimation(e, id, animation, animator)`, `WithAnimations`, `WithSpring`; `WithSpring`'s animator takes the resolved output type `O` (inferred from the closure) | `gpui/src/elements/animation.rs:95-170` | Go cannot add methods to every element type; mirrors D-TASKEXT / D-GLOBAL |
| D-APPLE-METALHDR | `apple` | The build script becomes `internal/cmd/metalhdr` (go:generate in platform/apple/shaders.go, output committed as shaders_scene_gen.go) plus the runtime_shaders path (`stitchedShaderSource` compiled with newLibraryWithSource at start); the prebuilt metallib path is not ported. cbindgen gets the six sources concatenated into one file with inner attributes stripped, where build.rs passes them through Builder::with_src | `gpui_apple/build.rs:19-120`, `gpui_apple/src/metal_renderer.rs:37-40` | Go has no build scripts and cannot run the Metal compiler at build time; DESIGN 8.3 |
| D-APPLE-NESTEDLOOP | `apple` | Main-queue runnables run only when `scheduler.CallbackDepth()` is 1; one that arrives inside a nested AppKit loop entered from a Go callback (live resize or title-bar drag through `sendEvent:`, `performWindowDragWithEvent:`, menu tracking, modal sessions) is queued and retried every 8 ms until the loop returns, and later main-queue runnables run the queue first | `gpui_apple/src/dispatcher.rs:dispatch_on_main_thread`, `trampoline` | resuming an `iter.Pull` coroutine (D-ASYNC) at a different cgo-callback depth than it started at is a fatal runtime error |
| D-ARIASTATE | `core-elements` | Go-only `StatefulInteractive.AriaDisabled`, `AriaLive` and `AriaHasPopup`, written to the node's Disabled flag, Live and HasPopup properties by `writeA11yInfo` | `gpui/src/elements/div.rs` aria setters | upstream has no setters for these accesskit properties, so disabled controls, live regions and popup openers could not be announced |
| D-ATSPIBUSEXEC | `ext-a11y-atspi` | The async executor (`executor.rs`, `util::block_on`, the zbus `tick` tasks, the `tokio` / `async-io` features) is one goroutine that owns the event loop and selects over an unbounded mutex-guarded message queue and the session-bus signal channel; godbus runs its own reader goroutines. `Task` drop is `(*Bus).close`. |  | M3-a11y-atspi-bus |
| D-ATSPIBUSPANIC | `ext-a11y-atspi` | An unrecoverable event-loop error is printed to stderr with upstream's message and ends the loop goroutine; upstream panics its own thread, which does not end the process, whereas a goroutine panic would. |  | M3-a11y-atspi-bus |
| D-ATSPIBUSPKG | `ext-a11y-atspi` | accesskit_unix is package `a11y/atspi/bus`, because its public `Adapter` would collide with accesskit_atspi_common's `atspi.Adapter`; the `atspi/` and `atspi/interfaces/` submodules are flattened into the same package (one Go file per upstream file, `interfaces/mod.rs` is `interfaces.go`). |  | M3-a11y-atspi-bus |
| D-ATSPIBUSSERVER | `ext-a11y-atspi` | zbus's `ObjectServer` and `#[interface]` macro are `objectServer` in `object_server.go`: per-path godbus method tables, an `org.freedesktop.DBus.Properties` handler (live getters, `Set` for `Application.Id` and `Value.CurrentValue` with a `PropertiesChanged` signal, zbus's fdo error names) and an `Introspectable` handler on each exported path whose XML lists the same interfaces, members and child nodes as zbus's but is not byte-identical; paths with no exported object (`/`, `/org/a11y/atspi/accessible`, `/org/a11y/atspi/accessible/<adapter>`) answer `UnknownObject` where zbus would list child nodes. The `IsEnabled` property stream is `statusStream` (initial `Get`, then `PropertiesChanged` and `NameOwnerChanged`, as zbus's caching proxy does). |  | M3-a11y-atspi-bus |
| D-ATSPIBUSSTATE | `ext-a11y-atspi` | `Arc<Mutex<AdapterState>>` shared by `Adapter` and the loop's `AdapterEntry` is `*adapterState` with a reference count of two; the inner `atspi.Adapter` is released where upstream drops it (on deactivation, or when the last of the two references goes). |  | M3-a11y-atspi-bus |
| D-ATSPIBUSWIRE | `ext-a11y-atspi` | zvariant serde impls are explicit wire structs with exported fields: `ownedObjectAddress` (also used for `ObjectRefOwned`, same `(so)` encoding), `cacheItem`, `relation`; `StateSet` is `[]uint32{lo, hi}`, `InterfaceSet` is `[]string` in bit order; the relation set (a `HashMap` upstream) is sorted by relation type. Bodies are flattened exactly as zbus flattens a struct body (`GetCharacterExtents` is `iiii`, `GetExtents` is `(iiii)`, `AddAccessible` / `RemoveAccessible` carry the item's fields as top-level args). |  | M3-a11y-atspi-bus |
| D-ATSPICOMMON | `ext-a11y-atspi` | The atspi-common 0.13.0 types the crate uses (`Role`, `State`, `StateSet`, `Interface`, `InterfaceSet`, `CoordType`, `Granularity`, `Layer`, `ScrollType`, `Politeness`, `RelationType`) are ported into `atspi_common.go` with their discriminants, bit order and names; their serde / zvariant impls belong to the D-Bus layer. |  | M3-a11y-atspi-node |
| D-ATSPIRESULT | `ext-a11y-atspi` | The crate's `Result<T>` alias has no Go counterpart; functions return `(T, error)` with an `Error` value. |  | M3-a11y-atspi-node |
| D-ATSPISIMPLIFIED | `ext-a11y-atspi` | The `simplified-api` feature module is the always-built package `a11y/atspi/simplified`; a separate package keeps its `Event` struct apart from events.rs `Event`. `Accessible` is a struct with `AccessibleNode` / `AccessibleRoot` constructors and `Equal`; `Option<Accessible>` returns are `(Accessible, bool, error)`. |  | M3-a11y-atspi-adapter |
| D-ATSPITESTHELPERS | `ext-a11y-atspi` | Helper fns and trait impls inside upstream `mod tests` live in `_test.go` files (`adapter_test.go`, `simplified/simplified_test.go`) rather than in the package, so they have no production symbol. |  | M3-a11y-atspi-adapter |
| D-ATSPIWEAK | `ext-a11y-atspi` | `Weak` upgrades use `weak.Pointer`, which only fails after garbage collection, so `Context` also carries a `released` flag the adapter sets where upstream drops its `Arc<Context>`; `PlatformNode` equality is `Equal` / `Key` (adapter ID and node ID) because Go `==` would also compare the weak pointer. |  | M3-a11y-atspi-node |
| D-BENCHMETRICS | `core-profiler` | The `bench_metrics` crate (not vendored in `_ref`) becomes `BenchMeasurement` / `MetricReport` / `Bencher` in app_bench_context.go: testing.B's wall time is the primary measurement, secondary counters are `BenchCounter` funcs; `BENCH_MEASUREMENT` accepts `default` (heap allocations and bytes from runtime/metrics instead of `CountingAllocator` and hardware counters) and `wall-time`; `bench_task` / `bench_batched_task` outputs and inputs are dropped by calling their `Release` method when they have one | `gpui/src/app/bench_context.rs:13`, `gpui/src/bench.rs:51` | Go cannot replace the global allocator or read perf counters without cgo; Criterion's `Bencher` is testing.B (D-BENCH) |
| D-BORDERAA | `core-style` | `Style.Paint` paints an element with both a visible background and a visible border as one quad that composites the border over the fill per fragment, before the content, for any border alpha, element opacity and shape. The border pass after the content is kept only when a primitive painted by the content (or an inset shadow) reaches the border ring: its clipped bounds leave the inner rounded rect inset by half a device pixel (`Window.reachesBorder`, mapped through an active element transform). Then an opaque border keeps the first quad's border (the second pass only meets its own colour), while a translucent border or a faded element gets the first quad's border colour cleared (`Scene.updateQuads`) and paints exactly as upstream | `gpui/src/style.rs:688-760` | upstream anti-aliases the background and the border as two quads on the same outer edge, so the background shows through the border's edge pixels (up to 25% of the fill at half coverage): a light halo around a dark border on circles and rounded rects, also on square elements under a transform and on translucent borders and fading elements (still so on zed main, 2026-11-30) |
| D-BORROWLOC | `core-app` | AppCell borrow diagnostics print `file:line` from `runtime.Caller` (absolute path, no `:column`), and `TRACK_THREAD_BORROWS` is read from the environment once at process start, printing the goroutine id as `ThreadId(N)` | `gpui/src/app.rs:85-207` | Go has no `#[track_caller]` column or compile-time `option_env!`; app.go |
| D-BOUNDS-SPLIT | `core-geometry` | `BoundsTree.Insert` splits full nodes bottom-up and propagates splits to the root, replacing downward leaf wrapping. | `gpui/src/bounds_tree.rs:214` | Keep the tree shallow on ordered inserts. Bounds-tree and scene fixtures verify depth and preserve overlap draw ordering. |
| D-CDEBUG | `ext-a11y-consumer` | Rust's derived `Debug` for `Tree` and `State` has no Go counterpart; no caller formats them. |  | M3-a11y-consumer-tree |
| D-CONV | `ext-a11y` | Rust `From`/`Into` impls for tuples and between types have no Go equivalent; values are built with `New*` constructors or composite literals. |  | M0-a11y-geometry |
| D-CSIZEHINT | `ext-a11y-consumer` | Rust iterator trait plumbing (`size_hint` on non-exact iterators, `FusedIterator` markers) has no Go counterpart; Go iterator structs stay exhausted once they return false. |  | M3-a11y-consumer-node |
| D-CTX | `core-geometry` | Generic methods of the context traits (`AppContext`, `VisualContext`, `BorrowAppContext`) become free generic functions over a sealed interface of unexported, type-erased primitives (`AppContextNew`, `VisualContextFocus`, `SetGlobal`, ...); each concrete context also has the upstream-named generic methods as delegates. The `Sealed` marker has no Go symbol: the unexported primitives seal the interface | `gpui/src/gpui.rs:169-339` | A Go interface cannot declare generic methods (DESIGN 5.4, 6.2) |
| D-DEFAULTAA | `core-style` | Go-only edge anti-aliasing switch: `Style.Antialias Option[bool]` with `Styled.Antialias(bool)`, inherited by children through `Window.withElementAntialias` (run inside the element's opacity scope, like opacity); the root default is `App.Antialias` (true; `App.SetAntialias` changes it and redraws every window), and custom elements read `Window.Antialias()`. When off, `PaintQuad`, `PaintDropShadows`, `PaintInsetShadows`, `PaintPath`, `PaintUnderline`, `PaintStrikethrough` and `PaintImage` set a flag in an existing alignment word (the `Background` padding word of `Quad`, `Shadow.Aliased`, `Underline.Aliased`, `PolychromeSprite.Aliased`, `PathPaint.Aliased`, which were `Pad`), so no GPU layout changes; the WGSL (WebGPU, Vulkan, WebGL via glslgen), HLSL and Metal shaders replace the 1-pixel ramp `saturate(0.5 - d)` of quad edges, borders, dashes, blur-0 and inset shadow edges, wavy underlines and rounded sprites with a step at the edge (`edge_coverage`), and paths round their analytic coverage at 0.5. Glyphs, SVG icons, blurred shadow falloff and background patterns keep their anti-aliasing. With the flag clear the shader math is unchanged | none (zed main 2026-11-30 always anti-aliases) | one universal opt-out for hard, pixel-aligned edges (pixel-art UIs, debugging), with anti-aliasing as the default (Elf #17 follow-up) |
| D-DEFAULTS | `core-platform` | Provided trait methods live on embeddable `PlatformDefaults`, `PlatformWindowDefaults`, `PlatformDisplayDefaults`, `PlatformDispatcherDefaults`, `PlatformTextSystemDefaults`, `PlatformAtlasDefaults`; the first four are bound to the implementor with `Bind<Name>(&d, self)` because some defaults call other trait methods. `cfg`-gated trait methods exist on every GOOS with a no-op default where upstream has none (`read_from_primary`, `get_raw_handle`, ...), and the Linux-only button-layout functions (`WindowButtonLayoutLinuxDefault`, `WindowButtonLayoutParse`, `format`) build on every GOOS so their tests compile everywhere. Rust `#[default]` variants that are not the first become `Default<Type>` constructors (`DefaultLayer`, `DefaultKeyboardInteractivity`, `DefaultLayerShellOptions`, `DefaultWindowControls`) | `gpui/src/platform.rs:394-1552`, `gpui/src/platform/layer_shell.rs:21`, `:55` | `platform.go`, `platform_layer_shell.go` |
| D-ELEMENTTRANSFORM | `core-style` | Go-only `Style.Transform Option[ElementTransform]` (scale, translate, origin as a fraction of the size) with `Styled.Scale`, `ScaleXY`, `Translate`, `TransformOrigin`. `Interactivity` prepaint and paint run inside `Window.withElementTransform`, which keeps a stack of cumulative axis-aligned affines; `Scene.tryInsertPrimitive` maps quads, shadows, underlines, sprites (bounds, radii, border widths, blur, thickness; sprite matrices conjugated, scene sprite animations too) and surfaces, `PaintPath` maps the curves before binning, and `InsertHitbox` maps hitbox bounds, so hit testing follows. The content mask inside is the outer mask mapped into the subtree's untransformed space, and primitive masks are intersected with the untransformed ancestor clip (CSS: ancestors' clips are not scaled). Cached views key their reuse on the cumulative transform; `Scene.Replay` inserts already-mapped primitives. Not transformed: deferred draws (they paint later, outside the scope), native views, and listeners that test layout bounds directly instead of a hitbox. Non-uniform scale scales radii and blur by the smaller factor. Rotation is not supported | none (zed main 2026-11-30 has transforms only for SVG sprites) | press-scale, scale-from-origin menus and slide-ins without touching layout (Elf #18) |
| D-ETAGERE-ATLAS | `ext-etagere` | `AtlasAllocator` (`src/allocator.rs`) is not ported; gpui uses only `BucketedAtlasAllocator` | `src/allocator.rs` | - |
| D-ETAGERE-FFI | `ext-etagere` | the C ABI module `ffi` is not ported; Go callers use the package directly | `src/lib.rs:84`, `src/ffi.rs` | - |
| D-ETAGERE-SERDE | `ext-etagere` | the `serialization` feature (serde derives) is not ported; `AllocId` serializes through `Serialize` and `AllocIDDeserialize` | `src/lib.rs:78`, `:96`, `:129`, `:138` | `internal/etagere/lib.go` |
| D-EUCLID | `ext-etagere` | euclid `Point2D<i32>`, `Size2D<i32>` and `Box2D<i32>` become the `Point`, `Size` and `Rectangle` structs with the same methods used here; the euclid re-export is not ported | `src/lib.rs:79`, `:90-92` | `internal/etagere/lib.go` |
| D-EXB-SVGINTO | `examples-b` | painting builds the Rust logo with `lyon.PathSvgBuilder()` and replays its events into `gpui.PathBuilderFill()` instead of converting the lyon builder | `gpui/examples/painting.rs:184-190` | `From<WithSvg<BuilderImpl>> for PathBuilder` is unexported in Go (`newPathBuilderFromSvg`) |
| D-EXC-IVAR | `examples-c` | the background reporter's sender lives in a Go map keyed by the reporter object instead of an objc ivar | `gpui/examples/native_view.rs:494-540` | purego class registration has no typed ivar access; the map gives the same per-object lookup |
| D-EXC-NVHANDLE | `examples-c` | native_view and native_view_appkit_field pass the view's own `NativeView` handle as the child instead of `Clone()` | `gpui/examples/native_view.rs:464`, `native_view_appkit_field.rs:198` | the native view element never releases the handle it is built from, so a per-frame clone would grow the ref count (handoff M3-examples-c) |
| D-FIELDMETHOD | `core-text` | Go forbids a field and a method of the same name: `FontMetrics`' pixel-scaling methods (`ascent`, `descent`, `line_gap`, `underline_position`, `underline_thickness`, `cap_height`, `x_height`, `bounding_box`) get a `Pixels` suffix; the fields keep upstream's names | `gpui/src/text_system.rs:1224-1262` | `text_system.go` |
| D-FLATENUM | `core-input` | `MouseButton::Navigate(NavigationDirection)` is flattened into `MouseButtonNavigateBack` / `MouseButtonNavigateForward` of one comparable `uint8` enum (`MouseButtonNavigate(dir)`, `(MouseButton).Navigation()`); `TouchPhase` puts `Moved` first so the zero value is upstream's `#[default]` (no `Ord` is derived, so order carries no meaning) | `gpui/src/interactive.rs:88-101`, `:453-480` | Keeps the button usable in `switch`, as a map key and as a constant; keeps zero-valued events equal to upstream's `Default` |
| D-FOCUSREVEAL | `core-window` | `Interactivity` prepaint records, for every tracked focus handle inside a scrolling div, its bounds and the chain of scroll containers (offset pointer, captured offset, max offset, viewport inset by `ScrollPadding`) in `frame.focusTargets`, replayed by `reusePrepaint`. `Window.Focus` while the last input was the keyboard, and `Window.ScrollIntoView`, scroll the chain innermost first by the nearest-edge delta (start-aligned when the element is larger than the viewport), clamped to each container's range; a handle not in the last frame is revealed after the next draw. `SetScrollFocusIntoView(false)` turns the keyboard reveal off | `gpui/src/window.rs:2764` (focus), `gpui/src/elements/div.rs` (scroll offset) | upstream has no generic reveal (Zed's editor and lists autoscroll themselves), so Tab into a scrolled-out child of a scrolling div left focus invisible; browsers scroll focused elements into view |
| D-FRAMEBORROW | `core-window` | The `on_request_frame` callback also defers (like `draw_in_progress`) when the App is already borrowed | `gpui/src/window.rs:on_request_frame` | a platform that pumps messages inside an App update (Windows COM calls such as toast `Show`/`Hide` from a click handler) otherwise logs `RefCell already borrowed` for every pumped frame; upstream logs the same error and skips the frame |
| D-FRAMEPACING | `core-platform` | Frame pacing follows the display like a game: while a window is visible, animation frames (`RequestAnimationFrame`, scene animations) run at the display refresh rate whether the window is focused or not, and a hidden window (minimized, occluded, cloaked, on a hidden workspace, suspended) gets no frames. `DefaultWindowOptions()` sets `InactiveFrameInterval`, `LowPowerFrameInterval` and `ThermalFrameInterval` to None, so neither focus, Low Power Mode nor thermal pressure caps the rate; a window can still opt into any of them. The `OnRequestFrame` handler returns without drawing or asking for another frame while `Window.visibility` is Hidden (forced renders and required presentations still draw), `App` flush does not call `ScheduleFrame` for hidden windows, and `refreshVisibility` calls `ScheduleFrame` (not the frame waker, as `test_window_visibility` requires) when a window with pending work (dirty, needs present, next-frame callbacks, scene animation) becomes visible again | `gpui/src/platform.rs:2903` (`inactive_frame_interval: Some(Duration::from_micros(33_333))`, low power 33.333 ms, thermal 16.667 ms), `gpui/src/window.rs:1985` (frame handler throttles, no visibility check), `gpui/src/app.rs:2333`, `gpui/src/window.rs:2577` | `platform.go` `DefaultWindowOptions`, `window.go` `OnRequestFrame` handler, `app.go` flush, `window_paint.go` `refreshVisibility`. Owner requirement: animation always runs at exactly the display refresh rate while visible and pauses while invisible; fixed 30 fps (unfocused, Low Power Mode) or 60 fps (thermal) caps are not acceptable (measured 27 fps on a 144 Hz output on Wayland, 30 fps on X11 for an unfocused window before this) |
| D-FUTUREEXT | `core-geometry` | `FutureExt::with_timeout` (a blanket extension trait on every Future) is the free function `FutureWithTimeout(future, timeout, executor)` returning `*WithTimeout[T]`, a `scheduler.Future[scheduler.Result[T]]` whose error is `Timeout` | `gpui/src/util.rs:64-112` | Go cannot add methods to an interface's implementors |
| D-GESTUREDEFAULTS | `core-input` | `PlatformGestures` default methods live on `NullPlatformGestures`, which implementations embed; `GestureTuning::default()` is `DefaultGestureTuning()`; `LongPressEvent::default()` (phase Started) is `DefaultLongPressEvent()`, the zero value has `TouchPhaseMoved`; `ScrollPhysics` is a sealed interface over `ScrollPhysicsExponential` / `ScrollPhysicsFrictionSpline`; `GestureKinds::NONE` / `ALL` are package vars | `gpui/src/gestures.rs:110-200`, `:349-375`, `:445-500` | Go interfaces have no default methods and Go has no struct constants or custom zero values |
| D-GETTER | `core-platform` | A getter that returns a public field of the same name is not declared; callers read the exported field (`Image.ID`, `Image.Format`, `Image.Bytes`, `ClipboardItem.Entries`, `ClipboardString.Text`) | `gpui/src/platform.rs:3326`, `:3555`, `:3615`, `:3620`, `:3651` | `platform.go` |
| D-GLOBAL | `core-app` | global.rs's blanket traits are free generic functions: `ReadGlobal::global` is `Global[G](cx)`, `UpdateGlobal::update_global` / `set_global` are gpui.go's `UpdateGlobal` / `UpdateGlobalR` / `SetGlobal`; the `Global` marker trait is dropped (any type can be a global) | `gpui/src/global.rs:22-75` | marker traits are dropped (DESIGN 5.4); blanket impls cannot be expressed |
| D-GOTEXT-CTOR | `gotext` | `CosmicTextSystem::new` / `new_without_system_fonts` are `NewTextSystem` / `NewTextSystemWithoutSystemFonts` (the type keeps upstream's name); cosmic-text, fontdb, swash metrics and skrifa line metrics are re-expressed on go-text/typesetting in `fontdb.go`, `font.go`, `shape.go` and `fallback_*.go` | `gpui_wgpu/src/cosmic_text_system.rs:131`, `:147` | Constructor names fixed by STAGES.md M2-gotext-layout; cosmic-text has no Go port |
| D-GPUENUM | `core-platform` | `repr(C)` enums that are part of GPU data are 4-byte `uint32` types, not `uint8` (`AtlasTextureKind`), so `AtlasTile` keeps upstream's 32-byte layout | `gpui/src/platform.rs:2103` | `platform.go` |
| D-HITBOXLISTENER | `core-window` | Added `Window.OnHitboxMouseEvent[E](hitbox, listener)`: `OnMouseEvent` whose listener runs only when `hitbox.IsHovered(window)`. `OnMouseEvent` is unchanged | `gpui/src/window.rs:5948` | raw window listeners see every event; canvases that check `bounds.Contains` react where a scroll container clips them. Upstream elements gate on `hitbox.is_hovered` inline; the helper gives canvases the same gate in one call |
| D-IDMIXIN | `core-geometry` | `InteractiveElement::id` lives on its own mixin `InteractiveID[S]` (bound with `BindInteractiveID`), which `Div` and the other interactive elements embed and `Stateful[E]` does not; `Stateful<E>::id` (re-wrapping) is absent | `gpui/src/elements/div.rs:803` | `Interactive[S].ID` returning `*Stateful[S]` while `Stateful[E]` embeds `Interactive[*Stateful[E]]` is an instantiation cycle the Go type checker rejects; re-wrapping a Stateful only re-sets the id on the shared Interactivity |
| D-IMAGECACHEENTITY | `core-elements` | `impl From<Entity<I>> for AnyImageCache` and `impl ImageCacheProvider for Entity<T>` are `AnyImageCacheFromEntity[I, *I](entity)`, and `AnyImageCache` is its own `ImageCacheProvider`; `Img::image_cache(&Entity<I>)` takes that `AnyImageCache` | `gpui/src/elements/image_cache.rs:34-41`, `:207-211`, `gpui/src/elements/img.rs:226` | Go cannot implement an interface on `Entity[T]` conditionally on `T` |
| D-IMAGEFRAME | `core-platform` | The image crate's `Frame` is `ImageFrame` (window.rs owns a `Frame`), with the BGRA bytes in an `*image.RGBA` container (not premultiplied) and `Delay` as `time.Duration` instead of `image::Delay`'s millisecond ratio | `gpui/src/platform.rs:57`, `:3462-3531` | `platform.go` |
| D-IMGDECODE | `core-platform` | Decoders are the Go standard library (png, jpeg, gif), x/image (bmp, tiff, webp still images and frame bitstreams) and in-repo ports of the image crate's ICO, PNM, EXIF-orientation and WebP animation compositing (image-webp 0.2.4). Differences: `image/gif` decodes all frames or fails, so one bad GIF frame fails the image where the image crate skips that frame; BMP files cover x/image/bmp's subset (1/4/8/24/32-bit uncompressed), and BMP entries inside ICO the same subset via the in-repo DIB reader; lossy WebP pixel values come from x/image's YCbCr conversion (as L-JPEG for JPEG); TIFF orientation is read from IFD0 tag 274 directly; the animated WebP canvas is capped at 512 MiB (the image crate's default `Limits::max_alloc`) and a frame that fails to decode is yielded as an error and skipped | `gpui/src/platform.rs:3462-3531` | `platform.go` |
| D-INSPECTORORDER | `core-window` | `Inspector.RenderInspectorStates` renders the active element's states in the order they were first stored; upstream iterates a `TypeIdHashMap` | `gpui/src/inspector.rs:158-196` | Go map iteration is randomized per run; insertion order is the deterministic choice |
| D-INTOELEMENT | `core-window` | `IntoElement` has only `IntoAnyElement`; `into_element` and the associated `Element` type do not exist, and `AnyElement` does not implement `Element` (its own `RequestLayout(window, cx)` / `Paint` / `Prepaint` would clash with the trait's) | `gpui/src/element.rs:154-166`, `:741-792` | a Go interface cannot carry an associated type; every use goes through `AnyElement` |
| D-JOURNALTHREAD | `core-profiler` | The thread-local foreground journal and runnable counter become one process-wide journal behind a mutex; record calls from any goroutine reach it, and an unbalanced `end_turn` returns without the debug assertion (tests share the journal that earlier Apps installed, where upstream gives each test thread none) | `gpui/src/profiler/journal.rs:526-529`, `:727-731` | Go has no thread-local storage; the dispatchers must only journal the main thread's polls (handoff) |
| D-LAYOUTCACHE | `core-style` | Post-pin port of zed main 90549abcfd (#67222, layout nodes kept between frames, keyed by element-ID path hash and request order, unrequested nodes evicted after each frame, cache cleared on scale-factor change) and 79af38b26c (#67223, keyed measured layouts: `requestKeyedMeasure` replaces `request_measured_layout`, `Window.RequestKeyedMeasuredLayout[K]` exported, text measured through a `textMeasure` key with font generation and `maxLines` in the line-layout cache key). Go differences: style equality compares a flattened `layoutStyle` value instead of `taffy::Style: PartialEq`; `TextLayout` measurements are always cloned on reuse and `LineLayoutCache::keep_held_layouts` is not ported (no strong counts in Go). Same change also ports 77228009dd (#67443, `BoundsTree` nodes store min/max corners). `TestRandomizedElementTree_LayoutCacheMatchesRebuildingEveryFrame` runs 2 iterations of 16 steps with paths off (upstream: 16 x 48, paths on) because the Go scene snapshot makes the upstream size take minutes; the upstream size (16 x 48, paths off) was run once before merging and passed. Non-semantic: `Interactivity` prepaint/paint borrow a pooled `Style` per window; the scene stores primitives unboxed in typed slices indexed by its paint operations, and per-frame absolute layout bounds live in a slice indexed by taffy slot (perf/review-port, 2026-12-01) | `gpui/src/taffy.rs:31-200`, `gpui/src/elements/text.rs` (zed main) | the pinned engine rebuilt every taffy node each frame, so any animation re-ran full-window layout (about 30% of a core at 200 Hz in Elf); upstream fixed it after the pin |
| D-LINUX-BOUNDS | `linux-common` | `ReadFdWithTimeout` fails once a pipe delivers more than `MaxPipeReadSize` (256 MiB); a portal request waits at most `PortalResponseTimeout` (5 min) for its Response, then closes the Request and fails | `gpui_linux/src/linux/platform.rs` read_fd / ashpd request | review: another client could stream unbounded clipboard / drag data, and a silent portal left a worker and signal subscription forever |
| D-LINUX-BUS | `linux-common` | LinuxCommon opens the session and system buses lazily through the replaceable `ConnectSessionBus` / `ConnectSystemBus` fields; `SystemNotifications()` creates the notification state on first use; `Close` ends the dispatcher's goroutines and closes the buses | `gpui_linux/src/linux/platform.rs:91-162` | zbus connects per call site; D-Bus code takes its connection as a parameter (STAGES M1-linux-common) and tests must not reach the user's buses |
| D-LINUX-CALLOOP | `linux-common` | calloop is replaced by `event_loop.go`: the goroutine that calls `Dispatch` / `Run` polls the registered fds plus an eventfd wakeup with `poll(2)`, fires due timers, then runs idle callbacks, with calloop's `PostAction`, `LoopSignal` (stop flag + wakeup ping), ping (eventfd), channel, generic and timer sources and the before-sleep / before-handle-events hooks; callbacks are bound when a source is inserted (`InsertSource`). The dispatcher's timer thread runs its own `EventLoop` as upstream's does | `gpui_linux/src/linux/dispatcher.rs:1-310`, calloop-0.14.5 `loop_logic.rs` | calloop has no Go port; poll on the loop goroutine keeps Wayland's prepare_read / read_events on the polling thread (DESIGN 8.1) |
| D-LINUX-CLIENT | `linux-common` | The Wayland and X11 connections satisfy the `LinuxClient` interface, which LinuxPlatform's DisplayConnection holds, instead of an enum matched by the `dispatch!` macro | `gpui_linux/src/linux/display_connection.rs:68-221` | `platform/linux/wayland` and `x11` are separate packages that import `internal/common` (DESIGN section 4) |
| D-LINUX-FILECHOOSER | `linux-common` | The FileChooser portal is called with godbus (`fileChooserRequest`) instead of ashpd: a missing portal is detected from the `version` property or the D-Bus error name and reported as `FILE_PICKER_PORTAL_MISSING`; the blocking call runs on the background executor while the foreground task awaits it | `gpui_linux/src/linux/platform.rs:822-943` | ashpd has no Go port; D-Bus calls block, and foreground tasks must not |
| D-LINUX-GPUHINT | `linux-common` | `CompositorGPUHintFromDevT` returns `(vendorID, deviceID, ok)` instead of `gpui_wgpu::CompositorGpuHint`; callers build `wgpu.CompositorGPUHint` | `gpui_linux/src/linux/platform.rs:1681-1714` | importing render/wgpu (cgo) into the shared package would make every common test link wgpu-native |
| D-LINUX-NOCELL | `linux-common` | LinuxPlatform's `RefCell` fields and `with_common` become plain fields used on the main goroutine; replacing a connection swaps the field before closing the old one, as upstream does outside the borrow | `gpui_linux/src/linux/platform.rs:295-439` | Go has no borrow checker; the platform is only touched from the main goroutine |
| D-LINUX-NORESIZE | `linux-wayland` | A Linux window opened with `IsResizable` false locks its min and max size to its current size (Wayland: xdg_toplevel min/max set to window geometry size inset by CSD and re-sent on inset change or `Resize`; X11: `WM_NORMAL_HINTS` `PMinSize` and `PMaxSize` set to device-pixel size and updated by `Resize`), omits `WindowMinSize` and the texture-size max, and makes `StartWindowResize` a no-op. Resizable windows are unchanged | `gpui_linux/src/linux/wayland/window.rs:287`, `:606`, `gpui_linux/src/linux/x11/window.rs` (`X11WindowState::new`) | upstream ignores `is_resizable` on Linux (still so on zed main 9fa23a0, 2026-11-29), so fixed-size windows stay resizable and tiling compositors/window managers tile them instead of floating them at their size |
| D-LINUX-OPEN | `linux-common` | open::commands is ported without its WSL PowerShell launcher; launchers, order and option-safe paths match open-5.4.5 | `open-5.4.5/src/unix.rs:58-149` | WSL needs a Windows host to test; tracked in docs/port/debt/M1-linux-common.md |
| D-LINUX-RTPRIO | `linux-common` | `SpawnRealtime` runs f on a plain goroutine without SCHED_FIFO priority 65 | `gpui_linux/src/linux/dispatcher.rs:145-164` | setting a per-thread scheduling policy needs `runtime.LockOSThread`, which `paritycheck -lint` allows only in package platform; handoff in docs/port/handoff/M1-linux-common.md |
| D-LISTCELL | `core-elements` | `ListState`'s tuple field `.0` (`Rc<RefCell<StateInner>>`) is an unexported pointer shared by copies, with no `RefCell` borrow tracking: a scroll handler or measurement-readiness predicate that calls back into the same `ListState` while the list holds it does not panic with `already borrowed` as upstream does; `SpliceFocusable` takes over the passed focus handles and releases those of removed items | `gpui/src/elements/list.rs:54`, `:497-538` | Go has no `RefCell`; D-RAII for the moved `FocusHandle`s |
| D-LISTENERVALUE | `core-app` | Added `Context.ListenerValue[E]`: `Listener` for callbacks taking the argument by value (`OnHover`, element `OnAction`) | `gpui/src/app/context.rs` (`listener`) | `Listener` returns `func(*E, ...)` (upstream `&E`); Go has no implicit conversion to the by-value callbacks, so every app wrote the same adapter |
| D-LOG | `foundation` | `log` records go through `log/slog` (`slog.Default()`); `log::Level` is `slog.Level`; the record's `target` is `<package>::<file stem>` and `module_path` is `<import path>/<file>` of the Go caller instead of the `crates/<crate>/src/` split; `{:#}` is `err.Error()` and `{:?}` is `%+v`. `debug_assertions` is the `gpuiutil.DebugAssertions` constant (false under `-tags gpui_release`). Futures from `TryFutureExt` are fallible bodies `func() (T, error)` whose wrappers expose `Run` (D-ASYNC). | `gpui_util/src/lib.rs:201-525` | `gpuiutil/lib.go` |
| D-LYON-DEBUG | `ext-lyon` | `debug_assert!` checks follow two rules: the DebugValidator's begin / end / edge / build checks are always on with upstream's messages, while `nan_check` and the NaN / tolerance debug_asserts are off, as in a release build, because gpui feeds non-finite points through the builder and rejects them later (`path_builder.rs:418-484`) | `lyon_path/src/private.rs:13-55`, `path.rs:810`, `builder.rs:1665`, `lyon_geom/src/arc.rs:59-65` | `internal/lyon/private.go`, `internal/lyon/path.go` |
| D-LYON-EUCLID | `ext-lyon` | the euclid types lyon uses become plain f32 structs `Point`, `Vector`, `Angle`, `Transform`, `Rotation`, `Range` in `geom/euclid.go`, with operators as methods (`Add`, `Sub`, `SubVector`, `Mul`, `Div`) and only the methods the subset needs; lyon_path re-exports them as aliases | euclid 0.22.14 | `internal/lyon/geom/euclid.go`, `internal/lyon/lib.go` |
| D-LYON-EVENT | `ext-lyon` | `Event<Ep, Cp>` is a comparable tagged struct (`Kind` plus the variant fields `At`, `From`, `Ctrl`, `Ctrl1`, `Ctrl2`, `To`, `Last`, `First`, `Close`; unused fields are zero); its `from()` / `to()` methods are `FromEndpoint` / `ToEndpoint` because the fields take the names | `lyon_path/src/events.rs:8-75` | `internal/lyon/events.go` |
| D-LYON-F32 | `ext-lyon` | lyon_geom's `Scalar` generics are instantiated at f32 only (lyon_path uses nothing else); `cast` is absent and the two tests written for inferred f64 (`test_from_svg_arc`, the first half of `test_cubic_to_quadratics`) run at f32 with upstream's tolerances | `lyon_geom/src/lib.rs:121`, `arc.rs:835`, `cubic_bezier.rs:2123` | `internal/lyon/geom` |
| D-LYON-NOATTR | `ext-lyon` | `NO_ATTRIBUTES` is a nil `Attributes` slice | `lyon_path/src/lib.rs:463` | `internal/lyon/lib.go` |
| D-LYON-SUBSET | `ext-lyon` | only what `gpui/src/path_builder.rs:3-9` and its callees use is ported; attribute builders, flattening, bounding boxes, intersections, reversal, polygon iterators and the unported modules are not | lyon_path 1.0.19, lyon_geom 1.0.20 | `internal/lyon`, `internal/lyon/geom` |
| D-LYON-SVGRET | `ext-lyon` | `SvgPathBuilder`'s `move_to`, `line_to`, `quadratic_bezier_to` and `cubic_bezier_to` return `EndpointID` in Go, because `WithSvg`'s inherent methods of the same names do and Go allows one method per name | `lyon_path/src/builder.rs:738-777`, `:1193-1259` | `internal/lyon/builder.go` |
| D-LYON-TRAITDEF | `ext-lyon` | trait default methods become free functions over the interface (`PathBuilderPathEvent`, `PathBuilderAddPolygon`); `Build` bounds are checked by a type assertion in `NoAttributes.Build` / `WithSvg.Build` instead of a where clause | `lyon_path/src/builder.rs:354`, `:512-575`, `:1171` | `internal/lyon/builder.go` |
| D-LYON-TRIG | `ext-lyon` | f32 `sin`, `cos`, `tan` and `powf` are computed in float64 and rounded, where Rust calls libm's `sinf` etc.; results can differ by one ulp on rare inputs (the golden test is bit-exact) | euclid `src/trig.rs:24-35`, num_traits Float | `internal/lyon/geom/euclid.go` |
| D-MACA11YIVARS | `ext-a11y-macos` | Rust ivars of `AccessKitNode` and the `AccessKitSubclassAssociatedObject` attached with `objc_setAssociatedObject` are Go side tables keyed by the object pointer (`platformNodeIvarMap`, `associatedObjects`), as platform/macos does for its own classes; `AccessKitNode` overrides `dealloc` to drop its entry. No associated-object class is registered. |  | M4-macos-a11y |
| D-MACA11YOBJC | `ext-a11y-macos` | objc2 / objc2-foundation re-exports and encoding helpers (`NSArray`, `NSObject`, `NSPoint`, `CGColor` + `RefEncode`) have no Go type of their own: objects are `objc.ID`, points `objc.CGPoint`. |  | M4-macos-a11y |
| D-MACA11YWEAK | `ext-a11y-macos` | `Weak<Context>` is `weak.Pointer[Context]` plus a `released` flag; the drop of the last `Rc<Context>` is the explicit `Context.Release`, run when the placeholder context is replaced and from `Adapter.Release` (the implicit drop of `Adapter`, reached through `SubclassingAdapter.Release`). Contexts still referenced by unraised `QueuedEvents` are released with the adapter, not when the events are dropped. |  | M4-macos-a11y |
| D-MACOS-CARBON | `macos` | The Carbon / HIToolbox externs of `platform.rs` (TIS*, UCKeyTranslate, LMGetKbdType, kTIS* statics) are lazily resolved purego bindings in `platform.go`, loaded by `loadCarbon`; `CFDataGetBytePtr` is bound there too | `gpui_macos/src/platform.rs:1652-1680` | `#[link(name = "Carbon")]` has no purego counterpart; resolved on first use instead of at link time |
| D-MACOS-OBJCBOOL | `macos` | `BoolExt::to_objc` has no Go symbol: Go `bool` is passed to and returned from `objc.Send` directly and purego marshals it as Objective-C `BOOL` | `gpui_macos/src/gpui_macos.rs:47-55` | objc2's `Bool` newtype has no Go counterpart |
| D-MACOS-PLATFORMIVAR | `macos` | The `platform` ivar of `GPUIApplication` / `GPUIApplicationDelegate` is a package map from the object to its `*MacPlatform` (`setMacPlatformIvar` / `getMacPlatform`, same panic messages); the classes are registered lazily by `NewMacPlatform` instead of a `#[ctor]` | `gpui_macos/src/platform.rs:60-163,1324-1346` | Go pointers cannot be stored in Objective-C ivars |
| D-MACOS-SCKFRAME | `macos` | `ScreenCaptureFrame.Frame` is the sample buffer's CVImageBufferRef borrowed for the duration of the frame callback, not a retained `CVImageBuffer` released on drop | `gpui_macos/src/screen_capture.rs:264-277` | Go has no drop to release a retained frame; callers that keep a frame retain it |
| D-MACOS-WINDOWIVAR | `macos` | The `windowState` ivar of `GPUIWindow` / `GPUIPanel` / `GPUIView` is the package map behind `storeWindowState` / `loadWindowState` / `clearWindowState`; `get_window_state` panics with the ivar's `expect` message when the object has no entry, and the classes are registered lazily on first use (`sync.OnceValue`) instead of a `#[ctor]` | `gpui_macos/src/window.rs:78-545,2651-2720` | Go pointers cannot be stored in Objective-C ivars |
| D-MEDIA-A11Y | `core-elements` | `Img` and `Svg` implement `ElementA11y`. A nonempty label supplies `RoleImage` by default. Explicit roles and node properties are supported, and unlabeled decorative images stay out of the accessibility tree. | `gpui/src/elements/img.rs:261`, `gpui/src/elements/svg.rs:88` | Expose meaningful image labels and actions to assistive technology. |
| D-OSREDUCEMOTION | `core-app` | `App.reduceMotion` starts from `Platform.ReduceMotion()` and follows `Platform.OnReduceMotionChange`; `SetReduceMotion` stores an override that system changes do not touch until the Go-only `FollowSystemReduceMotion`; Go-only `SystemReduceMotion` reads the platform value. Platforms: Linux reads the portal `org.freedesktop.appearance` `reduced-motion` (falling back to `org.gnome.desktop.interface` `enable-animations`), Windows `SPI_GETCLIENTAREAANIMATION` refreshed on `WM_SETTINGCHANGE`, macOS `accessibilityDisplayShouldReduceMotion` with `NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification`, web `prefers-reduced-motion`; `PlatformDefaults` reports false | `gpui/src/app.rs:1436-1448` | upstream leaves the flag to the app (Zed has a `reduce_motion` on/off setting, no system feed, zed main 2026-11-30), so apps built on gpui-go ignored the OS accessibility setting |
| D-PATHBUILDER-OKAGE | `core-style` | `PathBuilder` is backed directly by a pooled `okage/path` `PathBuilder` and `PathStroker` rather than `lyon_path::Builder` / `WithSvg<BuilderImpl>`; the unexported `lyon_path::Builder`, `WithSvg<BuilderImpl>`, and `lyon_path::math::Point` `From` conversion helpers are omitted | `gpui/src/path_builder.rs:70-92` | `PathBuilder` unifies fill and stroke construction on `okage/path` with pooled builders and strokers |
| D-PLATFORM-BENCHTS | `platform-select` | `BenchTextSystem` builds the text system once per process (`sync.OnceValue`) instead of once per thread | `gpui_platform/src/gpui_platform.rs:92-100` | Go has no thread-locals; gpui runs on the one locked main thread |
| D-PLATFORM-FAMILYSUMMARY | `platform-select` | `family_summary`, the last Criterion target, is a benchmark declared last in its file, so `go test -bench` runs it after the tree benchmarks; it prints and clears the summary on its first call | `gpui_platform/benches/randomized_element_tree.rs:345` | Go has no bench_group target list; testing runs benchmarks in declaration order |
| D-PLATSEAM | `core-platform` | Port-introduced seams with no upstream item: `RawWindowHandle` (tagged struct standing in for the `HasWindowHandle + HasDisplayHandle` supertraits of `PlatformWindow`, returned by `PlatformWindow.RawWindowHandle`); `Close` on `Platform` and `PlatformWindow` (their drop); `ScreenCaptureStream.Stop` (`ScapStream`'s drop); `NativeViewAttachment` (the `Box<dyn Any>` of `attach_native_view`, dropped with `Close`); the `ScapBackend` seam (`ScapBackend`, `ScapCapturer`, `ScapTarget`, `ScapDisplay`, `ScapWindow`, `ScapFrame*`, `ScapCapturerOptions`, `RegisterScapBackend`) mirroring the zed-scap API the glue calls; `UUID` / `NewUUIDV4` for the uuid crate | `gpui/src/platform.rs:1290`, `:811`, `:1385`, `gpui/src/platform/scap_screen_capture.rs:1-325`, zed-scap 0.0.8 | `platform.go` |
| D-POPUPREACTIVE | `linux-wayland` | The popup positioner is reactive (`xdg_positioner.set_reactive` when the bound version is 3 or later). `xdg_popup.configure` placements are stored on the popup; one equal to the last is acked without a resize or redraw. `WaylandWindow.RepositionPopup` re-sends the stored positioner at the current size and `WaylandWindow.PopupPlacement` returns the last placement relative to the parent, exported as `Window.RepositionPopup` / `Window.PopupPlacement` through an optional platform-window interface (no-op / not ok elsewhere) | `gpui_linux/src/linux/wayland/window.rs:148`, `:319`, `:1098`, `:1392` | upstream positioners are not reactive, so KWin and others leave an open popup where it was when the parent moves. Hyprland 0.56.2 ignores reactive positioners and only places a popup on create and `xdg_popup.reposition`, so apps poll `RepositionPopup` while a popup is open; unchanged placements must not cost a frame |
| D-PREPAINTFOCUS | `core-window` | `AnyElement.Prepaint`, `PrepaintAt` and `PrepaintAsRoot` return nothing; upstream returns `Option<FocusHandle>` for a focus assigned inside the subtree | `gpui/src/element.rs:689-738` | no caller in zed@6501df1 reads the result; a returned counted `FocusHandle` would have to be released by every caller (D-RAII), and ignoring it would leak a count |
| D-PRESENCE | `core-elements` | Go-only `Presence` element (`NewPresence`, `Enter`, `Exit`, `Initial`, `PresenceState`, `EaseInQuad`) and `Window.IsInert`: the element keeps per-id state (target, start, visibility), renders its builder while shown or exiting, requests animation frames while animating, and lays out `Display: none` once the exit ends. An exiting child is drawn in an inert scope (`Window.withInert`) in which `Interactivity` inserts no hitbox, focus handle, tab stop, key listeners or a11y actions; `DeferDraw` records the scope so deferred content stays inert. Reduced motion finishes both animations at once | none (zed main 2026-11-30 has no exit animations) | menus and tooltips vanished the frame they closed; Elf kept a hand-rolled non-interactive copy (Elf #19) |
| D-PRIMITIVE | `core-style` | `Primitive` is a sealed interface over wrapper variants (`PrimitiveQuad{Quad}`, `PrimitivePath{PaintedPath}`, ...); `Bounds` and `ContentMask` are methods of the wrappers. `impl Into<Primitive>` is the `IntoPrimitive` interface, implemented by every primitive struct and every wrapper, so `Scene.InsertPrimitive` takes either | `gpui/src/scene.rs:493-560`, `:220` | the primitive structs have exported `Bounds` / `ContentMask` fields, so they cannot also carry methods of those names |
| D-PROFTHREAD | `core-profiler` | The thread-local `THREAD_TIMINGS` becomes a registry keyed by an explicit `ThreadID` (allocated with `NewThreadID`); `UpdateRunningTask`, `SaveTaskTiming`, `GetCurrentThreadTaskTimings` and `GetCurrentThreadTimings` take the dispatcher's `ThreadID` as first parameter, and `ReleaseThreadTimings` is the thread-exit drop | `gpui/src/profiler.rs:42`, `:59`, `:540-556`, `:671-697` | Go has no thread-local storage and goroutines have no stable identity; the dispatcher owns its thread identity |
| D-RANGE | `core-platform` | `std::ops::Range<usize>` is the root struct `Range{Start, End int}`; `&mut Option<Range<usize>>` out-parameters are `*Option[Range]`. Later stages reuse `Range` for every `Range<usize>` in the root package | `gpui/src/platform.rs:2174-2420` | `platform.go` |
| D-RESIZEDONE | `core-window` | Added `Window.ResizeThen(size, cx, applied)` and `ResizeTimeout`: `Resize` plus a one-shot callback run from `BoundsChanged` (after bounds observers) on the first content-size change away from the size at the call, with the content size then; deferred to the end of the effect cycle when the size already matches; after `ResizeTimeout` (1 s) with the unchanged size when no change arrives. `Resize` itself is unchanged | `gpui/src/window.rs:3284` | `Resize` applies asynchronously on every platform (Wayland after the compositor configures, X11 ConfigureNotify, Windows WM_SIZE from a deferred SetWindowPos), and upstream offers only `observe_window_bounds`, which cannot tell the requested resize from other bounds changes or a refused request |
| D-S-DEDICATEDEXIT | `scheduler` | The goroutine of a `spawn_dedicated_thread` session exits after the garbage collector finds its dispatch handle unreachable, not at the last `Arc` drop | `scheduler/src/scheduler.rs:187-226` | Go has no reference counts on the dispatch closure copies; tasks themselves are never stopped by GC |
| D-S-GOID | `scheduler` | TestScheduler's wrong-thread check compares goroutine ids (parsed from runtime.Stack) instead of thread ids; goroutines created by iter.Pull count as the scheduler's goroutine because they only run while it polls them; the message names goroutines | `scheduler/src/test_scheduler.rs:564-587` | Go has no thread identity, and every coroutine body runs on its own goroutine |
| D-S-NAME | `scheduler` | Go names fixed by DESIGN 6.3 / STAGES or rule N7 instead of the scanned name: `utc_now` -> `UTCNow`, `set_utc_now` -> `SetUTCNow`, `Task::ready` -> `ReadyTask`, `Task<Box<dyn Any>>::downcast` -> `TaskAnyDowncast` | `scheduler/src/clock.rs:8`, `:29`, `scheduler/src/executor.rs:577`, `:642` | Same behaviour; DESIGN 6.3 and STAGES spell these names, and a method on one instantiation is a free function in Go |
| D-S-RANGE | `scheduler` | `RangeInclusive<usize>` is `TickRange{Start, End}`; `SharedRng::lock` returns the `*rand.Rand` and an unlock func; generic `random_range` / `random` are free functions `RandomRange(r, lo, hi)` (half-open) and `Random[T](r)` | `scheduler/src/test_scheduler.rs:208`, `:909-933` | Go has no range types or guards; methods keep the same draws |
| D-S-THREADCHECK | `scheduler` | Local tasks are not checked for being polled or dropped on the spawning thread; upstream panics with "local task polled by a thread that didn't spawn it" | `scheduler/src/executor.rs:780-859` | Go exposes no goroutine or thread identity; only the session's dispatch destination ever runs a local runnable |
| D-SCAP-BIN | `ext-scap-linux` | the zed-scap demo binary is not ported | `src/main.rs` | - |
| D-SCAP-CLOSE | `ext-scap-linux` | `Capturer.Close` stops and joins the capture goroutine (X11 and Wayland) before releasing the connection, so a capturer closed without `stop_capture` leaks nothing; upstream leaks the thread in that case | `src/capturer/mod.rs` | `platform/linux/internal/screencap/engine.go`, `x11.go`, `wayland.go` |
| D-SCAP-CTEXT | `ext-scap-linux` | COMPOUND_TEXT window titles are decoded in Go (ASCII, Latin-1 and the UTF-8 escape) instead of Xlib's `XmbTextPropertyToTextList`; other ISO 2022 charsets give "n/a" | `src/targets/linux/mod.rs:51` | `platform/linux/internal/screencap/linux_targets.go` |
| D-SCAP-DBUSCODEGEN | `ext-scap-linux` | dbus-codegen's `AppendAll` for the Response signal is only used to emit it; the port only reads it | `src/capturer/engine/linux/wayland/portal.rs:134` | - |
| D-SCAP-ERRSTOP | `ext-scap-linux` | an X11 grab error is sent once and ends the capture (the queue closes) instead of being re-sent every frame; a cursor overlay is skipped when the image is smaller than width*height*4 (non-32bpp visuals) instead of panicking | `src/capturer/engine/linux/x11/mod.rs` | `platform/linux/internal/screencap/x11.go` |
| D-SCAP-MODS | `ext-scap-linux` | Rust module declarations have no Go counterpart; the modules are files of one package | `src/lib.rs` | - |
| D-SCAP-NONLINUX | `ext-scap-linux` | macOS and Windows items are not part of the Linux back end (ported by M4 stages) | `src/lib.rs:17`, `src/capturer/engine/mod.rs` | - |
| D-SCAP-NULLDATA | `ext-scap-linux` | a buffer whose first data plane is not mapped (`data == NULL`) yields no frame; upstream builds a slice from the null pointer (undefined behaviour). A NULL `pw_buffer` from dequeue is not handed back to `pw_stream_queue_buffer`, which would dereference it now that the stream stays alive (D-SCAP-PWLIFETIME) | `src/capturer/engine/linux/wayland/mod.rs:157` | `platform/linux/internal/screencap/wayland.go` |
| D-SCAP-PACKED | `ext-scap-linux` | Wayland frames honour `chunk.offset`, `chunk.size` and `chunk.stride` and are repacked to `width*bpp` rows (matching `gpui.ScapPixels` and the X11 path); a chunk smaller than the frame gives an error. Upstream copies `maxsize` raw bytes. RGBA is no longer offered in EnumFormat (upstream offers it and then rejects every RGBA frame) | `src/capturer/engine/linux/wayland/mod.rs:157`, `:221` | `platform/linux/internal/screencap/wayland.go` |
| D-SCAP-PORTAL | `ext-scap-linux` | the portal Response match is added before each request call (filtered by the returned handle), avoiding the signal race; `Start` waits 1200x100ms like `SelectSources` since the picker can appear there; an unknown response code is an error, not `unreachable!()` | `src/capturer/engine/linux/wayland/portal.rs` | `platform/linux/internal/screencap/portal.go` |
| D-SCAP-PWLIFETIME | `ext-scap-linux` | the stream, listener, core and context live until the capture loop ends; upstream drops them when `start_pipewire_capturer` returns, which destroys the stream before any frame arrives | `src/capturer/engine/linux/wayland/mod.rs:193` | `platform/linux/internal/screencap/wayland.go` |
| D-SCAP-QUEUE | `ext-scap-linux` | the frame channel holds at most 8 items and drops the oldest when full; upstream's `mpsc::channel` is unbounded and grows by a frame per tick while the consumer stalls | `src/capturer/mod.rs` | `platform/linux/internal/screencap/queue.go` |
| D-SCAP-ROOTTYPES | `ext-scap-linux` | scap's `Target`, `Display`, `Window`, `Options`, `Area`, `Resolution`, `FrameType` and the frame structs are the root's `gpui.Scap*` types (one set shared by the seam and every back end); `Area` is flattened to x, y, width, height | `src/targets/mod.rs`, `src/capturer/mod.rs`, `src/frame/mod.rs` | `platform.go` |
| D-SCAP-STATE | `ext-scap-linux` | the Wayland capturer state and stream-error flag are per capturer, not process statics, so capturers do not start, stop or fail each other | `src/capturer/engine/linux/wayland/mod.rs:33` | `platform/linux/internal/screencap/wayland.go` |
| D-SCAP-UNUSEDFRAMES | `ext-scap-linux` | `RGB8Frame` is not a `Frame` variant and is never produced | `src/frame/mod.rs:21` | - |
| D-SCAP-XSHM | `ext-scap-linux` | frames are read through MIT-SHM `GetImage` when the server supports it, falling back to core `GetImage` (upstream always uses core `GetImage`); the bytes are the same | `src/capturer/engine/linux/x11/mod.rs:121` | `platform/linux/internal/screencap/x11.go` |
| D-SCAPW-ENCODER | `ext-scap-windows` | `encoder.rs`, `ImageFormat` and the `save_as_image` methods (with their `UnsupportedFormat`, `ImageEncoderError` and `IoError` errors) are not ported; scap never saves images | `encoder.rs`, `frame.rs:35`, `:380`, `:534` | - |
| D-SCAPW-ERRORS | `ext-scap-windows` | the thiserror enums become sentinel errors for unit variants and wrapper types (`WrappedError`, `D3D11Error`, `MonitorError`, `WindowError`, `WindowNotFoundError`, `FrameError`) for data variants, with upstream's messages | `capture.rs`, `graphics_capture_api.rs`, `frame.rs`, `monitor.rs`, `window.rs`, `d3d11.rs` | `internal/win/wgc` |
| D-SCAPW-GENERICS | `ext-scap-windows` | `GraphicsCaptureApiHandler`'s associated `Flags`/`Error` types and `Self::new` become a Go interface plus a `newHandler func(Context[Flags])` argument; `CaptureControl::callback` locks the handler for a callback instead of returning `Arc<Mutex<T>>`; the item type parameter of `Settings` is the `TryIntoCaptureItemWithType` interface, so scap's `Settings::{Window, Display}` enum is one `wgc.Settings`; `CaptureItemTypes` is a struct with one non-nil field; `MinimumUpdateIntervalSettings::Custom(Duration)` is `{IsCustom, Custom}`; `Send`/`Sync` impls have no Go counterpart | `capture.rs:217`, `settings.rs`, `src/capturer/engine/win/mod.rs:25`, `src/targets/mod.rs:56` | `internal/win/wgc`, `internal/win/screencap/win_engine.go` |
| D-SCAPW-HARDEN | `ext-scap-windows` | recoverable failures never panic on the native capture thread: `buffer_crop`/`buffer` failures return a handler error; the crop box is clamped to the frame's size each frame and the reported width/height come from the mapped buffer; the non-crop branch packs rows with `AsNopaddingBuffer`; `Frame.BufferCrop` rejects a box past the texture with `ErrFrameInvalidSize`; start, main-display and target errors are returned (`CreateCapturer`, `GetCropArea`) or delivered to the frame queue; when the capture thread ends (stop, item closed, handler error) its error is queued and the queue closed, so `GetNextFrame` returns instead of blocking | `src/capturer/engine/win/mod.rs:46-134`, `frame.rs:264` | `internal/win/screencap/win_engine.go`, `queue.go`, `internal/win/wgc/frame.go`, `capture.go` |
| D-SCAPW-NONWIN | `ext-scap-windows` | macOS and Linux items are not part of the Windows back end (ported by M1-linux-screencap and the macOS stages) | `src/lib.rs:17`, `src/capturer/engine/mod.rs` | - |
| D-SCAPW-QUEUE | `ext-scap-windows` | the frame channel holds at most 8 items and drops the oldest when full (as D-SCAP-QUEUE); it is closed when the capture thread ends (see D-SCAPW-HARDEN); `Capturer.Close` (the drop of `Capturer`, which drops the receiver) closes it, after which the frame handler's send fails, the handler returns the error and the capture thread halts, as upstream's `tx.send` error does | `src/capturer/mod.rs` | `internal/win/screencap/queue.go`, `engine.go` |
| D-SCAPW-THREAD | `ext-scap-windows` | the capture thread is a native thread from `CreateThread` running a Go callback (only package platform may lock goroutines to threads); join waits on a channel and the thread handle; there is no `JoinHandle` to hand out, and a panic on the thread ends the process instead of surfacing as `FailedToJoinThread` | `capture.rs:368`, `capture.rs:90` | `internal/win/wgc/capture.go` |
| D-SCAPW-UNMAP | `ext-scap-windows` | staging textures are unmapped and released when the frame handler returns; upstream releases the texture when `buffer`/`buffer_crop` returns and never unmaps it | `frame.rs:195`, `:264` | `internal/win/wgc/frame.go` |
| D-SCAPW-WCFORK | `ext-scap-windows` | zed pins a windows-capture git fork (rev f0d6c1b) whose `Settings::new` takes item, cursor, border, color format and flags; the port follows windows-capture 1.5.0 and passes the three extra settings (secondary windows, minimum update interval, dirty regions) as `Default`, which makes no session calls, so behaviour is the same | `settings.rs:133`, `src/capturer/engine/win/mod.rs:150` | `internal/win/wgc/settings.go`, `internal/win/screencap/win_engine.go` |
| D-SCHEMAKW | `core-text` | jsonschema.Schema has no `patternProperties`, `multipleOf` or `default`: `FontFeatures`' schema is a plain `object` and `FontWeight`'s omits `default: 400` (handoff M0-text-system) | `gpui/src/text_system/font_features.rs:146-162`, `gpui/src/text_system.rs:1037-1052` | `text_system_font_features.go`, `text_system.go` |
| D-SEC-A11YPARA | `ext-a11y-consumer` | `Position.BackwardToParagraphStart` stops when a backward line step makes no progress (an empty text run linked by `next_on_line`), instead of looping forever while holding the tree read lock (SEC-040). |  | security sweep round 1 |
| D-SEC-ASSETCACHE | `core-app` | The app's asset cache is an LRU capped at 4096 entries and 1 GiB of loaded bytes (`maxAssetCacheEntries`, `maxAssetCacheBytes`; render images count their frame bytes, `Image`s and byte slices their length). Entries that are still loading, or were used during the current frame or the last drawn frame of any open window, are pinned; trimming (after an insert and at the end of each window's frame) evicts unpinned least-recently-used entries only, cancels their background load, and does not notify views, which reload an evicted entry the next time they draw it. A failed or panicking background load resolves to the result's `Err` field (or a logged zero value) instead of a nil success (SEC-036, R2-2, R2-3, I-1) | `gpui/src/asset_cache.rs`, `gpui/src/app.rs` (`loading_assets`) | `asset_cache.go` (`assetCache`), `app.go`, `elements_image_cache.go` |
| D-SEC-ASSETHASH | `core-app` | Asset cache keys hash the source with a per-process random `maphash` seed (`keyedHash`, the FxHash word stream fed into a seeded `maphash.Hash`) instead of the unkeyed 64-bit FxHash, so two sources cannot be forged to share a cache slot; `Image.ID` (`ImageFromBytes`, `imageID`) is a seeded `maphash` of format and bytes, and the clipboard readers on X11, Wayland, Windows and macOS build images through `ImageFromBytes`; `Hash` keeps upstream's FxHash for other callers (SEC-031) | `gpui/src/asset_cache.rs:139`, `gpui/src/platform.rs:3546` | `asset_cache.go` (`keyedHash`, `assetKeySeed`), `platform.go` (`imageID`), `platform/{linux/x11,linux/wayland,windows,macos}` clipboard readers |
| D-SEC-BR-2 | `core-platform` | The decode budget is sized to fit common images: GIF and animated WebP decodes have a 2 GiB animation budget (`imageDecodeMaxAnimationBytes`, 4x the 512 MiB per-buffer cap), GIF frames are composited from the paletted frame through its palette instead of an RGBA copy and each decoded frame is dropped once composited, JPEG reserves the buffers its real component sampling needs (`jpegDecodeBytes`) instead of the worst case, and lossless WebP reserves its extra ARGB canvas (BR-2, SEC-072) | `gpui/src/platform.rs:3462-3531` | `platform.go` (`newGifFrames`, `webpDecoder.reserve`), `image_decode_limits.go` (`jpegDecodeBytes`) |
| D-SEC-DBUSSENDER | `linux-dbus` | Signals that complete a request or change state are accepted only from the unique name that owns the service (`OwnerPin`, resolved with `NameOwner` and refreshed once on a mismatch): notification `ActionInvoked` from the owner of `org.freedesktop.Notifications`, Secret Service prompt `Completed` from the owner of `org.freedesktop.secrets`, FileChooser and other portal `Request.Response` signals (`portalCall`, the ScreenCast portal) and Settings `SettingChanged` from the owner of `org.freedesktop.portal.Desktop`, logind `PrepareForSleep` from the owner of `org.freedesktop.login1`, power-profiles `PropertiesChanged` from the owner of that service and `NameOwnerChanged` only from the bus driver; the ScreenCast request token is 64 random bits and its Response wait is one overall deadline that unrelated signals do not shorten, so a same-bus peer cannot forge them (SEC-020, 021, 022, R2-9, R2-01, R2-02) | `gpui_linux/src/linux/system_notifications.rs`, `gpui_linux/src/linux/platform.rs` (keyring, file chooser via ashpd) | Signal match rules alone accept a signal from any peer on the session bus |
| D-SEC-FONTINTERN | `core-text` | `FontFeatures` and `FontFallbacks` intern their content through `unique.Handle[string]`, so interned keys are released once no value refers to them instead of living in a never-evicted `sync.Map`; a JSON feature value above `math.MaxUint32` is rejected with `strconv.ErrRange` instead of truncated (SEC-035) | `gpui/src/text_system/font_features.rs:146-162`, `gpui/src/text_system/font_fallbacks.rs` | `text_system_font_features.go`, `text_system_font_fallbacks.go` |
| D-SEC-FONTPANIC | `gotext` | Panics from the go-text font parser and shaper on malformed font data are recovered: a resource that panics while loading or parsing face info is skipped, `charmap` returns glyph 0, a face whose shaping panics is marked unloadable and the next fallback face is tried, and glyph rendering returns an error (SEC-008) | `cosmic-text` font loading and shaping (`gpui_wgpu/src/cosmic_text_system.rs`) | go-text parses tables lazily and panics on malformed glyf/loca/GDEF; Rust's parsers return errors |
| D-SEC-GLYPHSIZE | `gotext` | Bitmap glyph sizes are computed in checked 64-bit math with each side at most 16384 px and an image at most 256 MiB (`maxGlyphImageDim`, `maxGlyphImageBytes`); PNG strikes check the IHDR size against the target before decoding and the decoded size after; the strike count is bounded by the table length; a glyph data length that differs from `w*h` is rejected instead of panicking; index format 4 lookups advance with `l = i + 1` (SEC-009, 010, 011, 068) | `swash-0.2.10/src/strike.rs:106`, `:308`, `:515`; `swash-0.2.10/src/scale/bitmap/mod.rs`; `zeno` mask | u32 size math wraps on font-controlled dimensions; swash 0.2.10 itself has `l = i + i` in `get_location` (`strike.rs:636`), carried into the port |
| D-SEC-HTTPBODY | `core-elements` | `ImageAssetLoader.Load` of a URI sends the request with a 60 s context deadline (`imageRequestTimeout`), caps the response body at 512 MiB, and builds the non-2xx error from at most 4 KiB of body, cut to its first line, 1 KiB, with control and bidi-control characters removed (SEC-012, 014, 015); the `HTTPClient` contract is unchanged | `gpui/src/elements/img.rs:611` | `elements_img.go` |
| D-SEC-IMGBUDGET | `core-platform` | Raster decoders (static decoders, GIF and animated WebP frames, PNM/PAM) reserve every buffer against a per-image budget before allocating: one buffer may not exceed 512 MiB (`imageDecodeMaxAllocBytes` = `webpMaxCanvasBytes`), all buffers of one decode (every GIF/WebP animation frame plus the RGBA conversion) may not exceed 1 GiB, and `w*h*bpp` is computed with overflow checks; an image over budget fails with `errImageLimitsExceeded` instead of allocating or panicking. (SEC-001, 002, 003) | `gpui/src/platform.rs:3462-3531` | `platform.go` (`imageDecodeBudget`) |
| D-SEC-IMGPATH | `core-elements` | `ImageAssetLoader.Load` of a path resource, and the `Svg.ExternalPath` asset loader (`svgAsset.Load`), read only regular files: they stat the path and refuse anything but a regular file, open it with `O_NONBLOCK`, check the opened file is the same regular file, and cap the read at 512 MiB (`imageAssetMaxBytes`), so `/dev/zero`, FIFOs and devices fail with an error instead of exhausting memory or blocking (SEC-007, R2-05) | `gpui/src/elements/img.rs:611` | `elements_img.go` |
| D-SEC-KEYCTX | `core-input` | `KeyContextParse` returns an `unexpected character` error for a character that starts no identifier instead of recursing forever, and context predicates nest at most 128 levels (`maxPredicateDepth`, `errPredicateTooDeep`) instead of overflowing the stack (SEC-033, 034) | `gpui/src/keymap/context.rs:63` | `keymap_context.go` |
| D-SEC-KEYMAPFD | `linux-wayland` | The `wl_keyboard.keymap` handler fstat()s the fd and refuses a keymap whose file is smaller than the declared size or larger than 16 MiB (`MaxKeymapFdBytes`), then copies it with `pread` into a private buffer instead of mapping it, so a compositor shrinking the memfd after the check yields an error instead of SIGBUS; a keymap libxkbcommon rejects is logged and ignored instead of panicking, and `wl_keyboard.modifiers` and `key` events that arrive while no keymap is loaded are ignored instead of panicking (SEC-024, R2-4, FV-3) | `gpui_linux/src/linux/wayland/client.rs` (keymap event), `xkbcommon-rs` `Keymap::new_from_fd` | `internal/linux/xkb/xkb.go` `NewKeymapFromFd`, `client_input.go` |
| D-SEC-OPENURL | `linux-common` | `OpenURIInternal` opens only `http`, `https` and `mailto` URLs and logs an error for any other scheme, and keeps only the `to`, `cc`, `bcc`, `subject` and `body` fields of a `mailto:` query (so `attach=`/`attachment=` never reach the mail handler); `RevealPathInternal` opens its target with `O_NONBLOCK` and reveals the parent directory for anything that is neither a directory nor a regular file, so a FIFO never blocks a background worker; `OpenWithSystem` passes only absolute existing paths (D-SEC-R2-11) (SEC-016, 017, 018, R2-10) | `gpui_linux/src/linux/platform.rs:1218`, `:1253`, `open_with_system` | Untrusted link targets and dropped paths reach launchers as options or non-web schemes |
| D-SEC-R2-1 | `core-platform` | Animated WebP frames check that the VP8/VP8L bitstream header inside each `ANMF` chunk declares the frame's own width and height before decoding it; a mismatch fails with `errWebpInconsistentImageSize` and a frame without a readable header fails with `errWebpInvalidChunkSize`, so a small `ANMF` cannot carry a larger bitstream past the frame budget (R2-1, SEC-069) | `gpui/src/platform.rs:3462-3531` (image-webp `read_frame`) | `platform.go` (`readFrame`), `image_decode_limits.go` (`webpBitstreamDims`) |
| D-SEC-R2-11 | `linux-common` | `OpenWithSystem` on Linux opens only an existing filesystem path: an empty path is refused, a relative target shaped like a URL (a `scheme:` before any `/`) is refused, a relative path is made absolute with `filepath.Abs`, and the path must `os.Stat`; anything else is logged and not launched. This replaces SEC-017's `./` prefix: `xdg-open` always gets an absolute path, so neither an option nor a URL scheme (`file:`, `smb:`, `javascript:`, custom handlers) can reach the launcher (R2-11, SEC-083) | `gpui_linux/src/linux/platform.rs` (`open_with_system`) | Dropped paths handed to `OpenWithSystem` reached `xdg-open` as URLs and bypassed the `OpenURL` scheme allowlist |
| D-SEC-R2-13 | `core-app` | `BackgroundExecutor.Scoped` and `ScopedPriority` return `error`: the joined errors of the scoped tasks, where a panicking task contributes the `*scheduler.PanicError` from D-SEC-TASKPANIC; every task is still awaited after one fails. Upstream's `scoped` returns `()` because a panic there aborts the process (R2-13, SEC-087) | `gpui/src/executor.rs:152` (`scoped`), `:173` | After D-SEC-TASKPANIC a panicking scoped task resolved with an error that `Scoped` dropped, so the caller saw success with partial results |
| D-SEC-R2-5 | `core-platform` | TIFF decodes reserve their strip or tile buffer from the IFD before decoding: the block is `ceil(width*bitsPerPixel/8)*rowsPerStrip` (or the tile size), at most 512 MiB with each block side at most 2^24 and at most 1024 bits per pixel, and the `ceil(width/blockWidth)*ceil(height/blockHeight)` LZW, Deflate or PackBits strips or tiles the decoder reads are inflated first to prove they fit, each up to the block size and all together up to blocks times the block size, with a repeated (offset, count) pair inflated once; an IFD that lists fewer offsets or counts than the decoder reads, or an oversized block, fails with `errImageLimitsExceeded` instead of the decoder allocating `w*h*8` bytes (R2-5, SEC-070, FV-1, SEC-089) | `gpui/src/platform.rs:3462-3531` | `image_decode_limits.go` (`tiffDecodeBytes`), `platform.go` |
| D-SEC-R2-6 | `core-platform` | Raster decodes also share one process-wide memory semaphore (`imageDecodeMemory`, 1 GiB = `imageDecodeMaxInFlightBytes`): each decode acquires the bytes its budget reserved (capped at the semaphore size) before decoding and releases them when it finishes, and waiters are served first come, first served, so concurrent decodes queue instead of together exhausting memory (R2-6, SEC-071) | `gpui/src/platform.rs:3462-3531` | `image_decode_limits.go` (`imageDecodeSemaphore`), `platform.go` (`imageDecodeBudget.acquire`) |
| D-SEC-READFD | `linux-common` | `ReadFdWithTimeout` also fails once the whole read takes longer than `PipeReadDeadlineFactor` (5) times the per-chunk timeout, so a clipboard owner trickling bytes cannot hold the reader indefinitely (SEC-027) | `gpui_linux/src/linux/platform.rs:1336` | Per-chunk timeout alone lets a peer send one byte every few seconds forever |
| D-SEC-SECRETPLAIN | `linux-dbus` | When the Secret Service refuses the `dh-ietf1024-sha256-aes128-cbc-pkcs7` session, credential calls fail with `ErrPlainSessionRefused` instead of falling back to a `plain` session that would send the password unencrypted on the bus (SEC-023) | `gpui_linux/src/linux/platform.rs` (keyring, oo7 plain fallback) | A same-user bus monitor reads plain-session secrets |
| D-SEC-SVGBUDGET | `core-text` | Embedded `data:` raster images in an SVG reserve their decoded size against the raster decode budget (D-SEC-IMGBUDGET) before okage decodes them, and over-budget images are dropped; filters are costed before rasterising (filter region clipped to a 5x canvas, weighted per primitive: blur/drop shadow 5, turbulence by octaves, morphology by radius, convolve by kernel size) and a render fails with `errSvgFilterWorkExceeded` when one filter region exceeds 2^26 pixels or the total exceeds 2^28 work units; each nested SVG `<image>` costs the pixel area of the layer it is drawn into and a render whose nested total exceeds 2^27 pixels fails with `errSvgNestedImageExceeded` (SEC-005, 006, R2-7, BR-1) | `gpui/src/svg_renderer.rs:253`, `:280` | `svg_renderer.go` (`reserveSvgRasterImage`, `svgFilterWork`) |
| D-SEC-SVGHREF | `core-text` | SVG `<image href>` never resolves a string href (local path or URL): `SvgRenderer.parseOptions` installs a resolver whose `ResolveString` refuses every target, so no file is read; only `data:` hrefs decode (SEC-004) | `gpui/src/svg_renderer.rs:140` (usvg default resolver) | `svg_renderer.go` (`parseOptions`) |
| D-SEC-SVGKEY | `core-elements` | `Svg.Data` keys its atlas entry with `\x00svg-data\x00` plus two 64-bit `maphash` words under per-process random seeds instead of the unkeyed SipHash-1-3 `__binary_svg__<hash>`, `ExternalPath` sources are keyed under `\x00svg-file\x00<path>`, and `Svg.Path` refuses a path that starts with `\x00` (`errSvgReservedPath`), so neither a crafted byte string nor an asset path can collide with another SVG's cache entry (R2-04, SEC-076) | `gpui/src/elements/svg.rs` (`Svg::data`) | A collision lets attacker-supplied SVG bytes replace another SVG's rendered pixels in the atlas |
| D-SEC-SVGTEXTPATH | `core-text` | Before parsing an SVG that contains a `textPath` (or a DTD entity), `SvgRenderer.checkTextPaths` parses the XML, rewrites each `textPath`'s referenced shape into a measurable probe, parses that copy with images disabled and refuses the SVG when a probe's arc length times its text scale is not finite or exceeds 2^24 (`errSvgTextPathTooLong`), or when a probe cannot be located or measured (`errSvgTextPathUnmeasured`, e.g. paths reached through `switch`, `marker`, `defs`+`use`, `display=none` guide paths or style sheets with complex selectors); embedded `data:` SVG images get the same check (R2-8, SEC-074) | `gpui/src/svg_renderer.rs:253` (usvg `text_to_paths`) | `svg_textpath_guard.go`, `svg_renderer.go` (`parseTree`) |
| D-SEC-SVGZ | `core-text` | SVGZ data (a gzip stream, at the top level or as an embedded `data:image/svg+xml` or `text/plain` image) is decompressed once by `decompressSvgz` through a 32 MiB limit (`svgzMaxDecompressedBytes`) before the `textPath` check and the parse both read the plain bytes; a stream that inflates past the limit fails with `errSvgzTooLarge` (an embedded one is dropped) and gzip data inside the gzip data is refused as not UTF-8, instead of okage inflating the whole stream into memory (FV-2, SEC-090) | `gpui/src/svg_renderer.rs:253` (usvg `Tree::from_data`, `decompress_svgz`) | `svg_renderer.go` (`decompressSvgz`, `parseTree`, `parseOptions`), `svg_textpath_guard.go` |
| D-SEC-TASKPANIC | `scheduler` | A panic inside a background task body no longer kills the process: `BackgroundExecutor` (including `SpawnRealtime`, `SpawnDedicated` and `DedicatedExecutor.Spawn`) wraps the body in `recoverBackgroundPanic`, which prints the panic and stack to stderr and resolves the task with `*PanicError{Value, Stack}`; `Scoped` surfaces its tasks' `PanicError`s through its returned error (D-SEC-R2-13); cancellation unwinds are re-panicked and foreground task panics still propagate (SEC-037, R2-13) | `scheduler/src/executor.rs:266` | An unrecovered Go panic on any goroutine exits the process, so one malformed input reaching a background task would crash the app |
| D-SEC-XCURSOR | `linux-x11` | The Xcursor parser rejects an image whose `4*w*h` pixels exceed the bytes left in the file before allocating, and caps the decoded pixels of one cursor file at 256 MiB (`maxDecodedBytes`) across all TOC entries (SEC-026) | `xcursor` crate parser (ported in `platform/linux/x11/internal/xcursor`) | Cursor theme files can declare 65535x65535 images and thousands of TOC entries |
| D-SEC-XRMINCLUDE | `linux-x11` | `#include` in the X resource database (RESOURCE_MANAGER) opens files with `O_NONBLOCK`, reads only regular files of at most 1 MiB, skips non-UTF-8 paths, and processes at most 64 included files per database, so `/dev/zero`, FIFOs and include fan-out are refused (SEC-025) | `x11rb` `resource_manager` include handling (ported in `platform/linux/x11/internal/xrm`) | Any X client can set the root RESOURCE_MANAGER property |
| D-SHADOWCLIP | `core-style` | Go-only `BoxShadow.OutsideOnly` (builder `ClipOutside`) cuts a drop shadow out of the element's border box, as CSS box-shadow does. `PaintDropShadows` emits it as `Shadow.Inset == 2` with the element in `Bounds`/`CornerRadii`; the WGSL, Metal and HLSL shadow shaders paint the blurred extent of `ShapeBounds` and multiply by the coverage outside the element; `PrimitiveShadow.Bounds` returns that extent. Default off, matching upstream, which paints drop shadows under the whole element | none (zed main 2026-11-30 paints drop shadows under the element) | shadows on transparent or translucent cards and focus rings (Elf #2) |
| D-SHADOWSPREAD | `core-window` | Shadow shape corner radii follow CSS Backgrounds 3 for spread: a drop shadow's radius r becomes r + spread, an inset shadow's hole radius r − spread, floored at 0 and clamped to half the shape; when the shape grows and r < spread the added amount is spread·(1 + (r/spread − 1)³), and a zero radius stays square | `gpui/src/window.rs:4979-5070` | upstream keeps the element's radii on a dilated drop-shadow shape, so a spread ring around a circle or pill becomes a rounded square, and an inset shadow with negative spread rounds a square corner (still so on zed main, 2026-11-29) |
| D-SPRANGE | `core-window` | `Window.PaintUnderlineWithExclusions` takes `[]ScaledPixelsRange{Start, End ScaledPixels}` for upstream's `&[Range<ScaledPixels>]` | `gpui/src/window.rs:3620-3626` | D-RANGE covers `Range<usize>` only; Go has no generic std range type |
| D-SPRINGTARGET | `core-style` | `SpringTarget[O]` / `Interpolate[T]` are method interfaces implemented by `Pixels`, `Rems`, `AnimationPhase` (and `Rgba`, `Hsla` for Interpolate); `float32` and `bool` targets and `float32` interpolation go through the unexported dispatchers `springTargetOf` / `springResolveOf` / `interpolateValue`, which panic for other types. `AnimationPhase` is `type AnimationPhase float32`; `RangeInclusive<f32>` parameters are `start, end float32`; `SpringAnimation::new` returns `SpringAnimation[struct{}]` and `To` is a generic method; `Duration::MAX` is `time.Duration(math.MaxInt64)` (about 292 years) | `gpui/src/spring.rs:264-420`, `:472-535` | Go cannot add methods to `float32` / `bool` or constrain a receiver's type parameter in one method; `time.Duration` is an int64 of nanoseconds |
| D-SRCLOC | `core-window` | `SourceLocation.Column` is 0: Go's runtime reports file and line only. `CallerSourceLocation(skip)` replaces `#[track_caller]` + `Location::caller()` and interns one value per call site | `gpui/src/element.rs:70`, `gpui/src/view.rs:297` | `runtime.Frame` has no column |
| D-STATEFULIMG | `core-elements` | `StyledImage` is the mixin `StyledImage[*Img]`; `Stateful[*Img]` (from `ID`) does not carry it or deref to `Img`, so image style methods are called before `ID` | `gpui/src/elements/img.rs:181-246` | `Stateful[E]`'s mixins are fixed in elements_div_paint.go (D-COND) |
| D-SUBMOD | `core-platform` | An item of a public submodule whose name collides with a root item gets the submodule name as a prefix: `layer_shell::Anchor` is `LayerShellAnchor` (geometry.rs already has `Anchor`) | `gpui/src/platform/layer_shell.rs:26`, `gpui/src/geometry.rs:2247` | `platform_layer_shell.go` |
| D-SUMORD | `sumtree` | `TreeMap` / `TreeSet` keys are `cmp.Ordered` instead of any `Ord` type | `sum_tree/src/tree_map.rs:7` | `sumtree/tree_map.go` |
| D-SUMSEEK | `sumtree` | Go has no blanket impls: every key dimension implements `Cmp` itself (`OrdDimension`), a `Dimensions` cursor seeks by its first dimension through `DimensionsTarget`, and an ordered key seeks a `TreeMap` through `MapSeekKey` | `sum_tree/src/sum_tree.rs:126,155`, `sum_tree/src/tree_map.rs:236` | `sumtree/sum_tree.go`, `sumtree/tree_map.go` |
| D-SUMVALUE | `sumtree` | `add_summary(&mut self)` becomes a value method returning the updated value, `zero` is called on the zero value of the type; `with_added_summary` / `from_summary` default methods are free functions; `ContextLessSummary` is `Summary` with context `struct{}` (no blanket impl in Go) | `sum_tree/src/sum_tree.rs:51-120` | `sumtree/sum_tree.go` |
| D-SURFACE | `core-elements` | `SurfaceSource` is a struct holding the `CVPixelBufferRef` as `uintptr`, and `NewSurface` exists on every platform; `Paint` draws only on darwin / ios and reads the buffer size through a function the Apple platform registers with `RegisterSurfaceSourceSize`, since the root package may not call CoreVideo | `gpui/src/elements/surface.rs:13-35`, `:95-119` | root import rules (DESIGN 4); `Window.PaintSurface` already takes a `uintptr` |
| D-SURFACEBUF | `core-style` | `PaintSurface.ImageBuffer` (`CFRetained<CVPixelBuffer>`, macOS and iOS only) is a `uintptr` CVPixelBufferRef present on every GOOS, zero elsewhere; the Apple back end owns its retain and release | `gpui/src/scene.rs:1169-1175` | the root package imports no Apple bindings (DESIGN 4) and the struct does not vary by GOOS |
| D-SUSPENDCLOCK | `core-profiler` | `system_suspended_time` is the package variable `systemSuspendedTime`, registered by per-OS files (`CLOCK_BOOTTIME - CLOCK_MONOTONIC` on Linux in `profiler_journal_suspend_linux.go`, `CLOCK_MONOTONIC_RAW - CLOCK_UPTIME_RAW` on Darwin and iOS in `profiler_journal_suspend_darwin.go`, and `QueryInterruptTime - QueryUnbiasedInterruptTime` on Windows in `profiler_journal_suspend_windows.go`) | `gpui/src/profiler/journal.rs:882-970` | One upstream file maps to one Go file and the root package keeps OS-specific clock syscalls in per-OS `profiler_journal_suspend_*.go` files |
| D-SWASH-PNG | `gotext` | CBDT / sbix PNG strikes are decoded with Go's image/png into straight RGBA instead of swash's own inflate + PNG decoder | `swash-0.2.10/src/scale/bitmap/png.rs` | STAGES.md M2-gotext-color prescribes image/png; output format (8-bit RGBA, unpremultiplied) is the same |
| D-TABNAV | `core-window` | A Tab key down (at most Shift held) that no interceptor, binding or key listener handled, with no default prevented and at least one tab stop in the rendered frame, calls `FocusNext` (Shift: `FocusPrev`) and stops propagation, so the platform does not pass `"\t"` to the input handler. `Window.SetTabNavigation(false)` turns it off; `TabNavigation` reports it | `gpui/src/window.rs:6110`, `examples/tab_stop.rs` | upstream leaves Tab to the app keymap (Zed binds it; the tab_stop example binds it), so every gpui app re-implemented the same two bindings and focusable elements did nothing until it did. Browsers and native toolkits move focus on Tab by default |
| D-TAFFY-ALIGNFIELDS | `ext-taffy` | `AlignItems` / `AlignContent` keep their `keyword` / `safety` fields unexported because the `keyword()` method would collide with an exported field; read them with `Keyword()` / `Safety()`, build with `NewAlignItems` / `NewAlignContent` or the `AlignItems<Name>` vars. Upstream's associated consts are package vars (Go has no struct consts). | `src/style/alignment.rs:155-460` | `internal/taffy/style_alignment.go` |
| D-TAFFY-CLONE | `ext-taffy` | `OofCandidates` holds its lazily allocated list behind a pointer (nil is upstream's `None`, a non-nil pointer to an empty slice is `Some(empty)`), so Go value copies of `OofCandidates`, `LayoutOutput` and `Cache` share it; ported code calls `Clone()` where upstream clones (`Cache::get` does) and `Equal` where upstream compares. The debug-build `MODE_CHANGE_EVICTIONS` thread-local is one process-wide atomic counter, counted while `gpuiutil.DebugAssertions` is set. | `src/tree/layout.rs:355-574`, `src/tree/cache.rs:180-360` | `internal/taffy/tree_layout.go`, `tree_cache.go` |
| D-TAFFY-COMPACT | `ext-taffy` | `CompactLength` is a `{tag uint8, bits uint32}` struct instead of a tagged pointer: no pointer packing, the `compat` transmutes are `math.Float32bits` / `Float32frombits`, `tag_ptr` / `untag_ptr` do not exist. Equality stays bitwise. | `src/style/compact_length.rs:10-222` | `internal/taffy/style_compact_length.go` |
| D-TAFFY-CTXDROP | `ext-taffy` | Go has no destructors: removing or clearing nodes drops the tree's reference to their contexts, which `remove_drops_the_nodes_context` / `clear_drops_every_nodes_context` check as an empty `node_context_data` instead of a drop counter. | `src/tree/taffy_tree.rs:1502-1542` | `internal/taffy/tree_taffy_tree_test.go` |
| D-TAFFY-FEATURE | `ext-taffy` | Code behind cargo features gpui does not enable is not ported: `calc`, `serde`, `parse`, `detailed_layout_info`, `flexbox_balance`, `debug`, `profile`, `strict_provenance` and the `not(feature = "std")` branches. A test that needs one of them (also without its own cfg, as `calc_round_trips_pointer`) is n/a. | `Cargo.toml` `[features]`, `gpui/Cargo.toml:108-116` | - |
| D-TAFFY-GRIDLISTS | `ext-taffy` | The associated iterator types of `GridContainerStyle` and `GenericRepetition` are slices: template track lists are `[]GenericGridTemplateComponent[S, GenericRepetition[S]]` (the repetition is the interface, so `R` is not a trait parameter), auto track lists `[]TrackSizingFunction`, line names `TemplateLineNames[S]` (alias of `[][]S`), areas `[]GridTemplateArea[S]`. `StyleRef.GridTemplateRows` / `GridTemplateColumns` allocate the component-ref slice per call where upstream maps lazily. | `src/style/grid.rs:81-270`, `src/style/mod.rs:1386-1480` | `internal/taffy/style_grid.go`, `style_mod.go` |
| D-TAFFY-HELPERS | `ext-taffy` | `style_helpers`: `line` is `NewLine` (Go cannot have a function and the type `Line` with one name). Go cannot add methods to `float32` or `gpuiutil.Option`, so the `f32` / `Option` impls are runtime cases inside the Point / Line / Size / Rect helpers (`PointZero[float32]`, `SizeLength[Option[float32]]`) and are not usable with the top-level generic helpers; `Option<T>` is covered for `T = f32` only. `repeat`'s `TryInto<RepetitionCount>` input is the union of `uint16`, `string` and `RepetitionCount`. | `src/style_helpers.rs` | `internal/taffy/style_helpers.go` |
| D-TAFFY-MAYBEMATH | `ext-taffy` | The `MaybeMath` trait is not a Go interface: its impls for `Option<f32>` and `f32` are free functions, the two `AvailableSpace` impls are methods with an `F32` suffix for the `f32` right-hand side, and the blanket `Size<T>` impl is one function per instantiation (naming in the notes). | `src/util/math.rs:11-252` | `internal/taffy/util_math.go` |
| D-TAFFY-RANGE | `ext-taffy` | `remove_children_range`'s `RangeBounds<usize>` is the half-open pair `start, end` (`1..=2` is `1, 3`); invalid ranges panic with core's slice-range messages. | `src/tree/taffy_tree.rs:818-829` | `internal/taffy/tree_taffy_tree.go` |
| D-TAFFY-RESOLVE | `ext-taffy` | `MaybeResolve` / `ResolveOrZero` are generic interfaces implemented by `LengthPercentage`, `LengthPercentageAuto` and `Dimension` for an `Option<f32>` context; the blanket `f32`-context impl is `MaybeResolveF32`, and the `Size` / `Rect` impls are free generic functions (`SizeMaybeResolve`, `SizeMaybeResolveF32`, `SizeResolveOrZero`, `RectResolveOrZero`, `RectResolveOrZeroOptionF32`, `RectResolveOrZeroF32`). The `calc` closure is `func(unsafe.Pointer, float32) float32`. | `src/util/resolve.rs` | `internal/taffy/util_resolve.go` |
| D-TAFFY-RESULT | `ext-taffy` | `TaffyResult<T>` has no Go type: TaffyTree methods return `(T, error)` (or `error` for `()`), the error being a `TaffyError` value comparable with `==`; references (`&Style`, `&Layout`, `&[NodeId]`) are pointers / slices into the tree. `get_node_context(_mut)` return a nil-able pointer, `get_disjoint_node_context_mut` takes variadic ids and returns `([]*C, bool)`. | `src/tree/taffy_tree.rs:38-58,698-731` | `internal/taffy/tree_taffy_tree.go` |
| D-TAFFY-SIZES | `ext-taffy` | `style_sizes` checks only sizes that Go lays out like Rust; `Option<AlignItems>` (Go 3 bytes, no niche), the string-dependent grid types and `Style` sizes differ and are not asserted. | `src/style/mod.rs:1742-1815` | `internal/taffy/style_mod_test.go` |
| D-TAFFY-SMALLVEC | `ext-taffy` | `SmallVec<[T; N]>` is a Go slice: there is no inline capacity, so `spilled()` is checked as `len <= N` (`alternating_spans_merge_occupancy_and_skip_the_occupied_prefix`). | `src/compute/grid/types/cell_occupancy.rs:46,568` | `internal/taffy/compute_grid_types_cell_occupancy.go` |
| D-TAFFY-SYS | `ext-taffy` | The `sys` type aliases for `String`, `Map`, `Vec`, `Box`, `ChildrenVec` and `GridTrackVec` are not declared; ported code uses `string`, Go maps and slices directly | `src/util/sys.rs:15-28` | - |
| D-TAFFY-TESTNAMES | `ext-taffy` | Test helper constructors of `tests/common` are unexported (`testNodeContextZero`, ...) because `go vet` rejects `Test*` functions that are not tests. | `tests/common/src/lib.rs:21-46` | `internal/taffy/tests_common_test.go` |
| D-TAFFY-TRAITS | `ext-taffy` | Style traits are Go interfaces. Default method bodies live in embeddable `<Trait>Defaults` structs (`CoreStyleDefaults`, `FlexboxItemStyleDefaults`, ...); `CoreStyle::is_containing_block`, whose default calls `position()`, is the free function `CoreStyleDefaultIsContainingBlock(s)` that implementors call. The associated type `CustomIdent` is the type parameter `S` of the interfaces that use it (`OofItemStyle[S]`); `CheapCloneStr` is the constraint `~string`. `Style`'s fields share names with the trait methods, which Go forbids on one type, so `impl ... for Style` is implemented by `StyleRef[S]` (`(*Style[S]).Ref()`, upstream's `&Style`); `PhantomData` field `dummy` and the `impl for &T` forwarding impls do not exist. | `src/style/mod.rs:63-250,880-1600`, `src/style/flex.rs`, `src/style/block.rs` | `internal/taffy/style_mod.go`, `style_flex.go`, `style_block.go` |
| D-TAFFY-TREETRAITS | `ext-taffy` | Tree traits are Go interfaces with the conventions of D-TAFFY-TRAITS: associated style types are the style interfaces (`CoreStyle`, `OofItemStyle[S]`, ...), `CustomIdent` is the type parameter `S` of `LayoutContainingBlock` / `LayoutGridContainer` (`LayoutPartialTree` is not generic because `CoreStyle` is not), `ChildIter` is `iter.Seq[NodeID]`, `*const ()` is `unsafe.Pointer`, `BlockContext<'_>` is `*BlockContext`, and default bodies live in `<Trait>Defaults` structs or, when they call another trait method, in `<Trait>Default<Method>` functions. The marker trait `TraverseTree` has the marker method `TraverseTree()`. `get_detailed_layout_info` returns the value, not a reference. `print_tree` is `PrintTreeStdout`, because the trait `PrintTree` takes the name. `LayoutPartialTreeExt` methods are unexported free functions taking the tree. | `src/tree/traits.rs`, `src/util/print.rs` | `internal/taffy/tree_traits.go`, `util_print.go` |
| D-TAFFY-XMLPARSE | `ext-taffy` | The `parse` feature is not ported (D-TAFFY-FEATURE), but `tests/xml.rs` reads every style through `FromStr`; the `FromCss` impls it reaches (keyword enums, alignment, lengths, `AvailableSpace`, `Contain`, grid placement / tracks / repetitions / auto-flow) are ported test-only on a minimal cssparser-like tokenizer in `xml_css_test.go`. Numbers parse as f64 then convert to f32, as cssparser does. | `src/util/parse.rs`, `src/style/*.rs` `FromCss` impls | `internal/taffy/xml_css_test.go` |
| D-TASKEXT | `core-app` | `TaskExt`, an extension trait on `Task<Result<T, E>>`, is a pair of free generic functions `TaskDetachAndLogErr(task, cx)` / `TaskDetachAndLogErrWithBacktrace(task, cx)`, because `Task` is an alias of scheduler.Task and gets no methods in package gpui | `gpui/src/executor.rs:55-82` | executor.go |
| D-TEXTTOOLTIP | `core-app` | Added `TextTooltip(text, style)` (view.go): a tooltip builder that creates a small text view per show, restyled by an optional `func(*Div) *Div` | none (gpui-component's `Tooltip::text`) | upstream GPUI leaves tooltip views to the app; a string tooltip otherwise needs its own view type |
| D-TOOLTIPOPTS | `core-elements` | Go-only `TooltipOptions` (`Interactivity.TooltipOptions`, `StatefulInteractive.TooltipOptions`, `AnchoredTooltipOptions`) and `AnyTooltip.Anchor`: show on keyboard focus of the tracked focus handle, Escape dismissal through a per-element keystroke interceptor (released with the element state), placement below or above the element with flip and a window margin (`Window.prepaintTooltip` uses the anchor instead of the mouse position), and a grace period measured from the last frame that painted a tooltip. The zero value keeps upstream behaviour | `gpui/src/elements/div.rs:722-760`, `:3800-4130`, `gpui/src/window.rs` `prepaint_tooltip` | upstream tooltips open on hover only, at the cursor, and cannot be dismissed from the keyboard (WCAG 1.4.13); Elf had to build its own |
| D-TUPLE | `core-platform` | Tuples inside generic containers become small named structs (`Credentials` for `read_credentials`' `(String, Vec<u8>)`), same-typed tuples become arrays (`LayerShellOptions.Margin` is `Option[[4]Pixels]`), and tuple returns of closures and methods become multiple results (`AtlasBuildFunc`, `RasterizeGlyph`, `PlatformFrameSignal.Take`) | `gpui/src/platform.rs:672`, `:1659`, `:1889`, `:1190`, `gpui/src/platform/layer_shell.rs:78` | `platform.go`, `platform_layer_shell.go` |
| D-TYPEORDER | `core-input` | `DispatchTree::available_actions` orders actions by the action type's `PkgPath() + "." + String()` | `gpui/src/key_dispatch.rs:364-380` | `reflect.Type` has no ordering; upstream's `TypeId` order is arbitrary per build, so any total order keeps the binary-search dedup |
| D-UNIFORMDECOR | `core-elements` | `impl UniformListDecoration for Entity<T>` is the adapter `UniformListDecorationFromEntity[T, *T](entity)`, which borrows the handle | `gpui/src/elements/uniform_list.rs:590-614` | Go cannot implement an interface on `Entity[T]` conditionally on `T` |
| D-UNIFORMHANDLE | `core-elements` | `UniformListScrollHandle`'s tuple field `.0` (`Rc<RefCell<UniformListScrollState>>`) is the exported field `State *UniformListScrollState`; the zero handle has no state, so `Default` is `NewUniformListScrollHandle()` | `gpui/src/elements/uniform_list.rs:80` | Go has no tuple fields; `ScrollHandle`'s zero value is not usable either |
| D-UNIFORMTRACK | `core-elements` | `UniformList::track_scroll` is `TrackUniformListScroll`, because `TrackScroll` is a `StatefulInteractive` mixin method and an embedder may not declare a mixin method name (paritycheck -lint) | `gpui/src/elements/uniform_list.rs:678` | mixin shadowing rule, api-contracts 3 |
| D-VIEWADAPT | `core-window` | `Entity[T]`, `AnyView` and `RenderOnce` components are not `View` values themselves: unexported adapters (`entityView[T]`, `anyViewView`, `componentView[C]`) implement `View` for them, and `ViewElement` is a non-generic struct holding a `View` plus the type name upstream takes from `type_name::<V>()`. `IntoAnyElement`, `Cached` and `NewComponent` build it. `Entity::into_any_element` (and `AnyView`'s) moves the handle into the element, which releases it after rendering or, when the view was never rendered (a cache hit), at the window's arena clear (`Window.deferArenaDrop`) | `gpui/src/view.rs:93-120`, `:208-258`, `:266-320` | `Entity[T].EntityID() EntityID` and `AnyView.EntityID() EntityID` clash with `View.EntityID() (EntityID, bool)`, and `RenderOnce.Render` has `View.Render`'s signature |
| D-WEAKIMAGECACHE | `core-elements` | `AnyImageCache` holds an `AnyWeakEntity` and upgrades it on `Load` (panicking with `Option::unwrap` if the entity is gone), instead of a counted `AnyEntity`: Go copies the value into `Window.imageCacheStack` and `Div.provideImageCache` without a drop point, so a strong handle would leak; the caller (or the element state of `RetainAll`) keeps the entity alive | `gpui/src/elements/image_cache.rs:24-41` | D-RAII has no implicit drop for copied values |
| D-WEB-CANVASID | `web` | The canvas gets a unique `id` (`gpui-canvas-N`) because gpui.RawWindowHandle names a web canvas by id (render/wgpu surface recovery looks it up). | `WebWindow::prepare_canvas`, `HasWindowHandle` |  |
| D-WEB-EXAMPLE-DISPATCH | `web` | One wasm binary serves the five bins; `main` dispatches on `os.Args[1]` (set by gallery.js and the drivers) to the bin's run or register function. The dispatch rows name the function each bin's `main` maps to. | each bin's `fn main` |  |
| D-WEB-EXAMPLE-FIXTURE | `web` | Exported to JS as members of `globalThis.gpuiWebTests`, not Go test names; the Go symbols are the helpers that implement them. | `test_missing_glyph_notifications`, `test_worker_fetch` |  |
| D-WEB-REDIRECT | `web` | gpui.HTTPClient (D-HTTP) takes a net/http request with no `RedirectPolicy` extension, so fetch always uses the browser default (follow). Request bodies are read synchronously inside the send task; response bodies must be read from a goroutine, not a task or browser callback. | `FetchHttpClient::send` |  |
| D-WEBGLPENDING | `wgpu` | Resolved by M4-web-webgl: the WebGL2 branch (preference WebGl, or Auto without `navigator.gpu`) now creates a render/wgpu/internal/gpu/webgl2 instance and canvas surface and follows the same adapter / device path as WebGPU. That facade maps the API as wgpu-hal's GLES backend (wgpu rev cddb2f5) with three differences: Bgra8Unorm data is swizzled to RGBA on upload and readback because WebGL2 has no BGRA external format; render-only textures are textures, not renderbuffers; bind groups are resolved against the current pipeline layout at draw time (wgpu-core's lazy binding) because the facade's `SetBindGroup` has no layout argument | `gpui_wgpu/src/wgpu_context.rs:354-434`; `wgpu-hal/src/gles` | `render/wgpu/wgpu_context_js.go`, `render/wgpu/internal/gpu/webgl2` |
| D-WGPUATLASBOUNDS | `wgpu` | `insert` rejects a tile whose bytes are fewer than width x height x bytes-per-pixel (1 for monochrome, 4 otherwise) with an error before allocating, instead of queueing a short upload that fails later in `write_texture`; `allocate` returns None for a tile larger than `max_texture_dimension_2d` without creating a texture, and drops a freshly pushed texture when its first allocation fails, where upstream keeps an empty clamped texture in storage forever | `gpui_wgpu/src/wgpu_atlas.rs:128-137`, `:162-185`, `:256-265` | `render/wgpu/wgpu_atlas.go` |
| D-WGPUCAPS | `wgpu` | wgpu-native's C API has no adapter texture-format-features or downlevel-capabilities query; the webgpu facade answers `GetTextureFormatFeatures` from the usages WebGPU guarantees for the formats gpui uses (Bgra8Unorm, Rgba8Unorm, R8Unorm, Rgba32Uint, Depth32Float) and `GetDownlevelCapabilities` on GL from `MaxStorageBuffersPerShaderStage > 0` (VERTEX_STORAGE and FRAGMENT_STORAGE together). Affects `select_color_texture_format`, `headless_target_format` and `requires_texture_instance_data` | `gpui_wgpu/src/wgpu_context.rs:279-293`, `:693-747` | `render/wgpu/internal/gpu/webgpu/webgpu.go` |
| D-WGPUCONFIGURE | `wgpu` | wgpu-native v29 handles every `wgpuSurfaceConfigure` error with `handle_error_fatal` (process abort) instead of the device error sink, and the binding has no uncaptured-error callback. The webgpu facade's `Surface.Configure` therefore runs wgpu-core's `configure_surface` / `validate_surface_configuration` checks in Go first (view formats differing only in sRGB-ness, TooLarge against the device's `max_texture_dimension_2d`, present mode with Undefined as Fifo, format, alpha mode with Auto falling back to Opaque / Inherit, ZeroArea, in that order and with wgpu-core's messages) and reports a failure into the device's error scope without calling wgpu-native, so `try_adapter_with_surface` falls through to the next adapter as upstream. Not pre-checked, still fatal: the usage check (the binding drops `SurfaceCapabilities::usages`), the SURFACE_VIEW_FORMATS downlevel flag, colour space, and hal-level configure / GPU-wait failures | `gpui_wgpu/src/wgpu_context.rs:657-691`; `wgpu-core/src/device/resource.rs` `configure_surface`, `device/surface_config.rs`; wgpu-native v29.0.1.1 `src/lib.rs` `wgpuSurfaceConfigure` | `render/wgpu/wgpu_context.go`, `render/wgpu/internal/gpu/webgpu/webgpu.go` |
| D-WINCLOAK | `windows` | `visibility()` is Hidden while `DwmGetWindowAttribute(DWMWA_CLOAKED)` has `DWM_CLOAKED_SHELL` or `DWM_CLOAKED_INHERITED` set (another virtual desktop; app cloaks are ignored), and the `WM_SHOWWINDOW` draw is a forced render (it runs before the window is visible, so the hidden-window frame gate would skip it), and a `SetWinEventHook(EVENT_OBJECT_CLOAKED..UNCLOAKED)` hook installed in `Run` reports the change | `gpui_windows/src/window.rs:262` (`IsWindowVisible && !IsIconic`) | Windows on another virtual desktop kept animating at refresh rate |
| D-WINCOM | `ext-a11y-windows` | `#[implement]` is one `com.Object` with 13 native vtables built once in `buildPlatformNodeVtables` (thunks from `windows.NewCallback`); the `properties!` / `patterns!` macros are the `nodeProperties` / `nodePatterns` tables walked in the same order. |  | M4-windows-a11y-node |
| D-WINCREDNUL | `windows` | Credential username and target names containing NUL are rejected with an error (`UTF16FromString`) instead of being truncated at the Win32 boundary | `gpui_windows/src/platform.rs:write_credentials` | two distinct URLs could map to the same credential |
| D-WINDEVLOST | `windows` | A failed device-lost recovery in the vsync goroutine logs the error and retries on the next vsync instead of panicking; the platform window's `WM_GPUI_GPU_DEVICE_LOST` handler ignores (returns 1) devices that are not the current vsync goroutine's, and the goroutine then skips the per-window messages, so a stale goroutine left by a headless/windowed toggle never replaces the live devices | `gpui_windows/src/platform.rs:440-470`, `:1763-1800` | upstream's panic kills the process from a background thread; the generation check closes the detach/attach race |
| D-WINDISPFAIL | `windows` | When `TrySubmitThreadpoolCallback` or `CreateThreadpoolTimer` fails, the runnable is taken back out of the handle table and run on a goroutine (`time.AfterFunc` for the timer); a failed wake `PostMessageW` resets `WakePosted` to false | `gpui_windows/src/dispatcher.rs:54-90`, `:118-132` | upstream leaks the runnable (it cannot drop a scheduled runnable) and leaves `wake_posted` set, so the task never runs and the main queue stops being woken |
| D-WINDXIFACE | `windows` | `DirectXRenderer` keeps upstream's methods (`DrawWithAppearance`, `Resize`, `HandleDeviceLost`, `MarkDrawable`, `RenderToImage`) and adds the `render.Renderer` set: `Draw(scene)` clears with the background chosen by `UpdateTransparency`, `GPUSpecs` logs `gpu_specs`' error, `DeviceLost` is false and `Recover` a no-op because the platform detects loss and calls `HandleDeviceLost`, `SupportsDualSourceBlending` is true, `SetSubpixelLayout` a no-op (the order comes from DirectWrite) | `gpui_windows/src/directx_renderer.rs:148-830` | the shared `render.Renderer` interface has no background-appearance or devices parameter |
| D-WINFLOAT | `ext-a11y-windows` | Go callbacks cannot take floating-point arguments, so `ElementProviderFromPoint`, `IRangeValueProvider::SetValue` and (arm64, where `UiaPoint` is an HFA in d0/d1) `ITextProvider::RangeFromPoint` enter through assembly trampolines that move the float registers into integer registers before jumping to the callback. |  | M4-windows-a11y-node |
| D-WINIDLE | `windows` | The vsync thread invalidates only windows that asked for a frame (`WindowsWindow.ScheduleFrame` / `FrameWaker` set a per-window flag and wake the thread) and are shown (visible, not iconic, not DWM-cloaked), and blocks on a wake channel after a vsync in which no window wanted a frame. A failed device-lost recovery keeps the thread ticking. Direct Manipulation keeps frames coming while its viewport is Running or in Inertia, and a DM pointer hit test or a renderer resize failure requests a frame | `gpui_windows/src/platform.rs:429-490` (`begin_vsync_thread`: `RedrawWindow` on every window every vsync) | An idle visible window got a `WM_PAINT` every vblank and the vsync thread never slept |
| D-WININITDX | `windows` | `connectInitially` logs a DirectX init failure and stays headless instead of panicking | `gpui_windows/src/platform.rs:394-409` | lets apps without a usable adapter (RDP, VMs) degrade; `SetWindowingMode` already reports the same error |
| D-WINLASTERR | `windows` | `WindowsDisplayPrimaryMonitor` reads the last error captured by the `MonitorFromPoint` call itself (`win32.MonitorFromPointLastError`) | `gpui_windows/src/display.rs:85-92` | Go runtime code between the call and `GetLastError` can overwrite the thread's last error |
| D-WINMANIFEST | `windows` | gpui/build.rs's `windows-manifest` feature (embed-resource compiling resources/windows/gpui.rc + gpui.manifest.xml) becomes committed `rsrc_windows_{386,amd64,arm64}.syso` files in `platform/windows/winmanifest`, generated by its gen.sh (llvm-windres) from the byte-identical manifest and linked into every binary importing platform/windows through a blank import (platform/windows/manifest.go); `-tags gpui_no_manifest` replaces disabling the feature | `gpui/build.rs:31-47`, `gpui/resources/windows/` | Go has no build scripts; a package's .syso is the only way to link a resource into importers |
| D-WINMODALLOOP | `windows` | Main-thread runnables run only when `scheduler.CallbackDepth()` is 1 (the platform window procedure entered from `Run`'s `DispatchMessageW`). A `WM_GPUI_TASK_DISPATCHED_ON_MAIN_THREAD` dispatched inside a nested modal loop (title-bar drag, border resize, menus, modal dialogs, COM pumps) sets `ForegroundDeferred` and returns; `Run` reposts the wake-up after each top-level dispatch. The size-move `WM_TIMER` still paints but drains runnables only at depth 1, so frames stay live during a drag while foreground tasks wait for it to end | `gpui_windows/src/platform.rs:run_foreground_task`, `gpui_windows/src/events.rs:handle_timer_msg` | `async` tasks are `iter.Pull` coroutines (D-ASYNC); resuming one at a different cgo-callback depth than it started at is a fatal runtime error (`coro: OS thread locking must match`) |
| D-WINNEWCLEAN | `windows` | `NewWindowsPlatform` destroys the platform window, closes the text system and calls `OleUninitialize` on every error return after they were created, and checks `CreateWindowExW`'s error before using the create context | `gpui_windows/src/platform.rs:new` | upstream relies on Drop; Go has no Drop on early returns |
| D-WINRELEASED | `windows` | `WindowsWindow.Close` marks the window released and drops every callback except `close`; a released window's procedure only runs `WM_DESTROY`, ends a size-move timer and resets cursor visibility on deactivation, and the deferred active-status, display and visibility tasks skip released windows | `gpui_windows/src/window.rs:WindowsWindow::drop` | upstream keeps the callbacks until `DestroyWindow`, so messages for the hidden, already-removed window (deactivation, hover) reach gpui and log `window not found` |
| D-WINREVEAL | `windows` | `openTargetInExplorer` frees both PIDLs with `CoTaskMemFree` and compares against `HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND)`, so the open-parent-folder fallback runs | `gpui_windows/src/platform.rs:open_target_in_explorer` | upstream leaks the PIDLs and compares against the raw Win32 code, so its fallback is dead |
| D-WINSENDSYNC | `ext-a11y-windows` | `Send` / `Sync` impls and their static assertions have no Go counterpart. |  | M4-windows-a11y-node |
| D-WINSHADERRT | `windows` | build.rs's fxc step is replaced by compiling the embedded, byte-identical shaders.hlsl with `D3DCompile` (d3dcompiler_47) on first use (`NewRawShaderBytes`, platform/windows/directx_shaders.go, the `shader_resources` module of directx_renderer.rs), with the build.rs entry points and vs_4_1/ps_4_1 targets; flags are `D3DCOMPILE_OPTIMIZATION_LEVEL3` (fxc `/O3`), or upstream's debug flags under `gpuiutil.DebugAssertions`; the include is served by a Go `ID3DInclude` instead of fxc's file-system include; no SDK lookup | `gpui_windows/build.rs:23-201`, `gpui_windows/src/directx_renderer.rs:1722-1880` | Go has no build scripts; DESIGN 8.4 |
| D-WINSTRBUF | `ext-a11y-windows` | The thread-local `STRING_SCRATCH` pool is a mutex-guarded `stringScratch` (Go has no thread-locals); tests use a fresh pool where upstream uses a fresh thread. Property getters return comparable Go values (`optString`, `wideValue`, `localeName`, `i32Value`, ...) standing in for `StrWrapper` / `WideString` / `LocaleName`; the scratch buffer is used only to encode UTF-16 when a value becomes a VARIANT. |  | M4-windows-a11y-node |
| D-WINSTRNUL | `windows` | `com.NewHSTRING` / `NewBSTR` encode with `utf16.Encode` and `HSTRING.String` / `BSTRToString` decode the full counted length with `utf16.Decode`, so embedded NULs round-trip | windows-rs `HSTRING::from`, `BSTR::from` | as windows-rs, which never truncates or rejects interior NULs |
| D-WINSUBCLASSPROP | `ext-a11y-windows` | The `AccessKitAdapter` window property holds a key into a Go registry of `subclassImpl` values instead of a raw pointer (Go pointers may not be stored in OS memory); `SubclassingAdapter.Release` (the Drop) uninstalls and unregisters it. Test windows likewise keep their state in a map keyed by HWND instead of `GWLP_USERDATA`. |  | M4-windows-a11y |
| D-WINTESTWINDOW | `ext-a11y-windows` | `tests/subclassed.rs::has_native_uia` creates its hidden window with winit; Go has no winit, so the test subclasses a plain hidden Win32 window of the test's own class. |  | M4-windows-a11y |
| D-WINVSYNCDIV | `windows` | `retrieveDuration` returns `(time.Duration, error)`: a zero tick rate is an error (so `NewVSyncProvider` falls back to `defaultVsyncInterval`), and a tick rate under 1 MHz (the `rateRefresh` fallback passes `uiNumerator`, e.g. 60) is converted exactly as `counts*1e6/ticksPerSecond` microseconds; at 1 MHz and above upstream's formula is kept | `gpui_windows/src/vsync.rs:62-85` | upstream divides by `ticks_per_second / 1_000_000`, which is 0 on the fallback path and panics |
| D-WINWEAK | `ext-a11y-windows` | `Weak<Context>` is `weak.Pointer[Context]`, which only fails after garbage collection, so `Context` carries a `released` flag set by `Context.Release`, the drop of the last `Arc<Context>` (it also releases the held platform nodes). |  | M4-windows-a11y-node |
| D-WITH | `core-platform` | A builder method whose name equals an exported field of the same type gets a `With` prefix, because Go cannot declare both: `Menu::items` / `disabled` are `WithItems` / `WithDisabled`, `MenuItem::checked` / `disabled` are `WithChecked` / `WithDisabled` | `gpui/src/platform/app_menu.rs:26`, `:32`, `:176`, `:198` | `platform_app_menu.go` |
| D-WLFOREIGN | `linux-wayland` | `WaylandConnection.WindowIdentifier` exports the focused surface through xdg-foreign (zxdg_exporter_v2, else v1) synchronously on the main goroutine with a private event queue, as ashpd does on a helper thread, and keeps one export per surface until the window drops or the connection closes; later calls for the same surface return the same `wayland:<handle>`. Upstream creates a new export per call and destroys it when the returned identifier drops | `gpui_linux/src/linux/wayland/client.rs:1532-1549`, ashpd-0.13.13 `window_identifier/wayland.rs` | `common.LinuxClient.WindowIdentifier` returns a plain string the caller cannot release; xdg-foreign is hand-defined in `xdg_foreign.go` because wlproto has no bindings for it |
| D-WLFRAMERETRY | `linux-wayland` | `ScheduleFrameRetry` takes the interval: the shortest refresh interval of the outputs the surface has entered (wl_output mode), falling back to `frameRetryInterval` (16.667 ms) before any enter. Animation frames themselves stay paced one draw per `wl_surface.frame` callback with the Mailbox present mode, as upstream: Mailbox never blocks the event loop when a hidden or occluded surface gets no frame callbacks and its buffers are not released (Fifo can block in acquire/present then), and the frame callback already limits drawing to one frame per compositor refresh, so Mailbox does not render ahead or tear | `gpui_linux/src/linux/wayland/client.rs:200` (`FRAME_RETRY_INTERVAL`), `:639` | Throttled and failed-presentation retries ran at a fixed 60 Hz, below the refresh of 120-240 Hz outputs; measured 27 fps on a 144 Hz output for an unfocused animating window before D-FRAMEPACING and this fix, 144 fps after |
| D-WLHIDDENPARK | `linux-wayland` | `completeFrame` parks the frame loop instead of arming a retry timer while the toplevel is suspended (visibility Hidden), except for the retry-after-present path, which commits and waits for a frame callback; the next configure or `ScheduleFrame` resumes it | `gpui_linux/src/linux/wayland/window.rs:975` (`complete_frame` retries regardless of visibility) | A suspended surface gets no frame callbacks, so a pending redraw or failed presentation retried at refresh rate while invisible |
| D-X11-CLIPBOARD | `linux-x11` | Selection serving answers the advertised text/plain;charset=utf-8 / UTF-8 targets from UTF8_STRING data, uses the target as the property for ICCCM requests with property None, and sends data larger than the server's request limit (capped at 256 KiB) through INCR; reading caps INCR at 512 MiB and 30 s, pre-sizes the INCR buffer from the owner's length hint only up to 1 MiB (`maxIncrPrealloc`) and requires a 32-bit hint (SEC-029) and reports INCR TARGETS replies as ATOM; SetImage offers the image under its own format's MIME atom instead of always image/png. A failed dialog setup also removes the dialog from its parent's children | `gpui_linux/src/linux/x11/clipboard.rs:671`, `:1012`, read_single; `x11/window.rs` X11WindowState::new | Upstream bugs found in review: refused pastes, BadLength connection loss, unbounded memory, mislabelled image bytes, parent left blocked |
| D-X11HIDDEN | `linux-x11` | `windowRef.visibility()` also reports Hidden while `_NET_WM_STATE` holds `_NET_WM_STATE_HIDDEN`, and a `_NET_WM_STATE` PropertyNotify that changes visibility runs `handleVisibilityChanged` (stops the refresh loop, reports visibility) | `gpui_linux/src/linux/x11/client.rs:97` (mapped and not VisibilityFullyObscured only) | Compositing window managers keep minimized and other-desktop windows mapped and never send VisibilityFullyObscured, so the window kept animating while invisible |
| D-X11IDLE | `linux-x11` | The refresh loop runs on demand: each tick clears the window's frame request, and a tick after which the frame handler asked for no further frame (`ScheduleFrame` / `FrameWaker`, which `X11Window` now implements) drops the timer and keeps the rate and cadence; `ScheduleFrame` re-arms it on the next tick of the old cadence. Becoming visible arms one tick. A tick whose timer was replaced while it ran (visibility or RandR change inside `processX11Events`) drops itself instead of rescheduling | `gpui_linux/src/linux/x11/client.rs:1973-2080` (`update_refresh_loop`, `start_refresh_loop`: one timer per visible window firing every refresh) | An idle visible window woke the event loop every vblank; it now sleeps until something asks for a frame. Without the identity check a loop restarted from inside its own tick ran twice |
| D-X11REFRESH | `linux-x11` | The periodic refresh loop runs at the refresh rate of the RandR CRTC that overlaps the window most (ties go to the faster CRTC; no overlap falls back to the first active CRTC), not the first CRTC with a mode. CRTC rates are cached on the client and dropped on RRScreenChangeNotify / RRCrtcChangeNotify (selected on the root window); ConfigureNotify and RandR changes re-pick the rate and restart the loop when it changes. Presentation stays Fifo (the wgpu default), so frames are vsync-paced and never tear | `gpui_linux/src/linux/x11/client.rs:2014-2029` ("Ideally this would be re-queried when the window changes screens") | With mixed-refresh monitors the loop ran at the wrong monitor's rate: above it, Fifo blocked the event loop in present; below it, animation ran under the refresh rate (Xwayland on a 240 + 200 + 144 Hz setup picked 240 Hz for a window on the 144 Hz output) |
| D-ZENO-FILL | `gotext` | Only zeno's fill path is ported (no stroker, segment iterator, SVG parser or AdaptiveStorage); `Style` is reduced to `Fill`, and the unscratched render path uses `HeapStorage` | `zeno-0.3.3/src/style.rs`, `segment.rs`, `raster.rs:605` | STAGES.md M2-gotext-raster scopes the port to glyph fills; AdaptiveStorage yields identical cells |

Owner decisions (DESIGN.md section 14, all decided): the WebGL2 fallback and screen capture (Linux portal + PipeWire and X11, Windows Graphics Capture, macOS ScreenCaptureKit) are ported, not limits; the wgpu version gap and web threading are the accepted limits L-WGPUVER and L-WEBTHREADS above. No other `L-` id may be added without the owner.

## 6. Examples

Every program under `gpui/examples`, plus the web and iOS example crates. Linux column: how it is verified locally. All start as `todo`.

| Upstream | LOC | Go package | Notes | Status |
|---|---|---|---|---|
| `gpui/examples/a11y.rs` | 272 | `examples/a11y` | needs an a11y adapter to be observable | done |
| `gpui/examples/active_state_bug.rs` | 47 | `examples/active_state_bug` |  | done |
| `gpui/examples/anchor.rs` | 207 | `examples/anchor` |  | done |
| `gpui/examples/animation.rs` | 373 | `examples/animation` |  | done |
| `gpui/examples/data_table.rs` | 494 | `examples/data_table` |  | done |
| `gpui/examples/drag_drop.rs` | 158 | `examples/drag_drop` |  | done |
| `gpui/examples/focus_visible.rs` | 235 | `examples/focus_visible` |  | done |
| `gpui/examples/gif_viewer.rs` | 62 | `examples/gif_viewer` |  | done |
| `gpui/examples/gradient.rs` | 278 | `examples/gradient` |  | done |
| `gpui/examples/grid_layout.rs` | 95 | `examples/grid_layout` |  | done |
| `gpui/examples/hello_world.rs` | 127 | `examples/hello_world` |  | done |
| `gpui/examples/image_gallery.rs` | 300 | `examples/image_gallery` |  | done |
| `gpui/examples/image_loading.rs` | 232 | `examples/image_loading` |  | done |
| `gpui/examples/input.rs` | 912 | `examples/input` |  | done |
| `gpui/examples/layer_shell.rs` | 101 | `examples/layer_shell` | Linux Wayland only (`cfg(all(target_os = "linux", feature = "wayland"))`) | done |
| `gpui/examples/list_example.rs` | 176 | `examples/list_example` |  | done |
| `gpui/examples/mouse_pressure.rs` | 87 | `examples/mouse_pressure` |  | done |
| `gpui/examples/move_entity_between_windows.rs` | 160 | `examples/move_entity_between_windows` |  | done |
| `gpui/examples/native_view.rs` | 571 | `examples/native_view` | macOS only (`cfg(target_os = "macos")`); other OSes print and exit as upstream | done |
| `gpui/examples/native_view_appkit_field.rs` | 226 | `examples/native_view_appkit_field` | macOS only | done |
| `gpui/examples/on_window_close_quit.rs` | 103 | `examples/on_window_close_quit` |  | done |
| `gpui/examples/opacity.rs` | 195 | `examples/opacity` |  | done |
| `gpui/examples/ownership_post.rs` | 56 | `examples/ownership_post` |  | done |
| `gpui/examples/painting.rs` | 533 | `examples/painting` |  | done |
| `gpui/examples/paths_bench.rs` | 113 | `examples/paths_bench` | benchmark-style example | done |
| `gpui/examples/pattern.rs` | 136 | `examples/pattern` |  | done |
| `gpui/examples/popover.rs` | 197 | `examples/popover` |  | done |
| `gpui/examples/scrollable.rs` | 78 | `examples/scrollable` |  | done |
| `gpui/examples/set_menus.rs` | 134 | `examples/set_menus` | app menus; visible on macOS | done |
| `gpui/examples/shadow.rs` | 622 | `examples/shadow` |  | done |
| `gpui/examples/svg_animation.rs` | 222 | `examples/svg_animation` |  | done |
| `gpui/examples/system_notifications.rs` | 155 | `examples/system_notifications` | needs the notification back end | done |
| `gpui/examples/tab_stop.rs` | 220 | `examples/tab_stop` |  | done |
| `gpui/examples/testing.rs` | 561 | `examples/testing` | contains tests; ported with its tests | done |
| `gpui/examples/text.rs` | 432 | `examples/text` |  | done |
| `gpui/examples/text_layout.rs` | 117 | `examples/text_layout` |  | done |
| `gpui/examples/text_wrapper.rs` | 144 | `examples/text_wrapper` |  | done |
| `gpui/examples/toggle_headless.rs` | 309 | `examples/toggle_headless` | windowing-mode switch; behaviour differs per OS as upstream | done |
| `gpui/examples/tree.rs` | 64 | `examples/tree` |  | done |
| `gpui/examples/uniform_list.rs` | 71 | `examples/uniform_list` |  | done |
| `gpui/examples/window.rs` | 355 | `examples/window` |  | done |
| `gpui/examples/window_movable.rs` | 131 | `examples/window_movable` |  | done |
| `gpui/examples/window_positioning.rs` | 246 | `examples/window_positioning` |  | done |
| `gpui/examples/window_shadow.rs` | 252 | `examples/window_shadow` |  | done |
| `gpui/examples/image/` | 220 | `examples/image_example` | ships 5 asset files | done |
| `gpui/examples/svg/` | 108 | `examples/svg_example` | ships `dragon.svg` | done |
| `gpui/examples/view_example/` | 1090 | `examples/view_example` | 5 files, contains tests | done |
| `gpui/examples/example_support/fonts.rs` | 44 | `examples/internal/support` | shared helper, not a program | done |
| `gpui_web/examples/hello_web/` | 883 | `examples/web_hello_web` | GOOS=js; 5 Rust files plus html and js test drivers | done |
| `gpui_ios/examples/ios.rs` | 64 | `examples/ios_ios` | GOOS=ios; Xcode wrapper in `examples/ios_ios/build-simulator.sh`; simulator verification is an owner check | done |

47 example programs in `gpui/examples`.

## 7. External code ported in-repo, and assets

These are not in `_ref/` (they are dependencies of the crates above) but their behaviour is part of parity. The owning stage enumerates their tests from the pinned version and adds an area file.

| Dependency | Version | Go package | Tests to port | Area file to create |
|---|---|---|---|---|
| taffy | =0.15.0 (`../Cargo.toml:932`; features `gpui/Cargo.toml:108-116`) | `internal/taffy` | the generated fixture tests for flexbox, grid, block and float, plus unit tests | `parity/ext-taffy.md` |
| etagere | 0.2 (`../Cargo.toml:638`) | `internal/etagere` | its unit tests for `BucketedAtlasAllocator` | `parity/ext-etagere.md` |
| lyon_path, tiny-skia-path | 1.0.19, 0.11 (`gpui/Cargo.toml`) | `internal/lyon` | tests for the subset `gpui/src/path_builder.rs:3-6` uses | `parity/ext-lyon.md` |
| accesskit (schema only) | 0.24.1 (`../Cargo.toml:539`) | `a11y` | none upstream in scope; schema equality checks | `parity/ext-a11y.md` |
| accesskit_consumer | 0.38.0 | `a11y/consumer` | its unit tests | `parity/ext-a11y-consumer.md` |
| accesskit_atspi_common, accesskit_unix | 0.19.1, 0.22.1 | `a11y/atspi` | their unit tests; bus tests against a private dbus-daemon | `parity/ext-a11y-atspi.md` |
| accesskit_macos | 0.26.3 | `a11y/macos` | its unit tests (CI) | `parity/ext-a11y-macos.md` |
| accesskit_windows | 0.34.0 | `a11y/windows` | its unit tests and `tests/` (CI) | `parity/ext-a11y-windows.md` |
| zed-scap (Linux engines: portal + PipeWire, X11) | 0.0.8-zed (the rev `../Cargo.toml:898` pins) | `platform/linux/internal/screencap`, `internal/linux/pw` | none upstream; binding layout tests, gated capture tests | `parity/ext-scap-linux.md` |
| zed-scap (Windows engine), windows-capture | 0.0.8-zed, 1.5.0 | `internal/win/wgc`, `internal/win/screencap` | none upstream; COM layout tests (CI) | `parity/ext-scap-windows.md` |
| zeno (mask rasteriser incl. `CustomSubpixel`), swash (colour glyph sources) | 0.3.3, 0.2.10 | `text/gotext` | rows added under their own headings in `parity/gotext.md` | - |
| cbindgen header for Metal (`gpui_apple/build.rs:28-120`) | 0.28.0 | `internal/cmd/metalhdr` -> `platform/apple/shaders_scene_gen.go` | offset test against the Go scene structs | rows in `parity/apple.md` |
| wgpu GL backend (naga WGSL -> GLSL ES 3.00, wgpu-hal GLES) | wgpu rev cddb2f5 (`../Cargo.toml:1013`), wgpu-hal 30.0.1, naga 30.0.1 | `internal/cmd/glslgen`, `internal/webglsl`, `render/wgpu/internal/gpu/webgl2` | binding-table and state tests under node | rows in `parity/wgpu.md` |

Non-Rust upstream files that ship with the port:

| Upstream | Lines | Go use |
|---|---|---|
| `gpui_wgpu/src/shaders.wgsl` | 1531 | `//go:embed` in `render/wgpu`, upstream + patches (`D-SHADOWCLIP`, `D-DEFAULTAA`) |
| `gpui_wgpu/src/shaders_storage.wgsl` | 48 | `//go:embed` in `render/wgpu`, byte-identical |
| `gpui_wgpu/src/shaders_subpixel.wgsl` | 27 | `//go:embed` in `render/wgpu`, byte-identical |
| `gpui_wgpu/src/shaders_webgl.wgsl` | 286 | `//go:embed` in `render/wgpu`, byte-identical |
| `gpui_apple/src/shaders.metal` | 1383 | `//go:embed` in `platform/apple`, compiled at start after the cbindgen scene.h header; upstream + patches (`D-SHADOWCLIP`, `D-DEFAULTAA`, Metal `.aliased`) |
| `gpui_windows/src/shaders.hlsl` | 1396 | `//go:embed` in `platform/windows`, compiled at start; its `#include "alpha_correction.hlsl"` is served by an ID3DInclude; upstream + patches (`D-SHADOWCLIP`, `D-DEFAULTAA`) |
| `gpui_windows/src/alpha_correction.hlsl` | 49 | `//go:embed` in `platform/windows`, compiled at start, byte-identical |
| `gpui/examples/image/*` (png, svg, gif, jpg), `gpui/examples/svg/dragon.svg` | - | copied into the Go example directories |
| `gpui/docs/contexts.md`, `gpui/docs/key_dispatch.md` | - | rewritten for the Go API under `docs/` |
| `gpui/build.rs`, `gpui_apple/build.rs`, `gpui_windows/build.rs` | - | no Go file; their work moves to run time or `go generate` (DESIGN.md 8.3, 8.4) |

## 8. Workflow

1. A stage owns the area files listed against its Go paths in section 2 and edits only those.
2. When an item is ported, its row becomes `done`. If the Go name differs from the rule-derived one, the Go column is edited and the status is `dev:D-NAME`.
3. When a test is ported, its row becomes `done`; the Go test must exist under the listed name. Tests gated by `cfg(target_os)` keep the gate as a Go build constraint; `#[ignore]` becomes `t.Skip` with the upstream reason.
4. An item that cannot exist in Go becomes `n/a:<id>` or `dev:<id>`; a new id is registered in the stage's own area file (section 5) in the same change. A row that needs a later stage is `blocked:<stage>`; `paritycheck -all-done -allow-blocked` tolerates it until that stage is done.
5. A stage that finds a public item or test the scan missed adds the row.
6. `go run ./internal/cmd/paritycheck` (built in M0-bootstrap) must pass before a stage is complete.

## 9. How the matrix was generated

A one-off scanner walked the 300 `.rs` files of the 17 crates at the pinned commit. M0-parity-rescan reimplements it as `internal/cmd/paritycheck -rescan`, so the rules are stated here.

- Comments and string contents are blanked; brace depth tracks `mod`, `impl`, `trait` and function bodies.
- A public item is: a `pub` struct, enum, union, type alias, const, static or free fn at module level; a `pub fn` or `pub const` in an inherent impl whose type is not declared crate-private; every fn of a `pub trait`; a `#[macro_export]` macro; a `#[proc_macro*]` function. `pub(crate)` and narrower are not public. For `gpui_macros` only the proc macros count.
- Items under `#[cfg(test)]`, in `mod tests`, or in files named `tests.rs` / `*_tests.rs` / under `tests/`, `benches/`, `examples/` are not public items; functions there with a test attribute are tests.
- A test is a fn under `#[test]`, `#[gpui::test]`, `#[crate::test]`, `#[gpui::property_test]`, `#[perf]` (the `util_macros::perf` test wrapper, `gpui/src/style.rs:1339`) or `#[gpui::bench]`, with any arguments.
- The `Cfg` column lists `target_os`, `target_family` and `feature` names found on the item or its enclosing blocks.
- Style macro methods are expanded from the prefix and suffix tables in `gpui_macros/src/styles.rs:699-1417` with the rules of `generate_box_style_methods`, `generate_methods` and `border_style_methods` (`:531-621`, `:335-360`).

Known blind spots, to be closed by the owning stage reading the file: items produced by other macros (for example `slotmap::new_key_type!` is handled, `bitflags!` and `actions!` invocations are not expanded), tests declared inside macro invocations, enum variants and struct fields (covered by rule N12 and by the type row), and trait impls (which types implement which traits is in DESIGN.md 6.5 and the upstream `impl` lines).

Syntactically public items of crate-private modules are listed too (for example parts of `gpui_linux`); the owning stage may port them unexported and mark the row `done`.
