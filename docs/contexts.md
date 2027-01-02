# Contexts

GPUI passes _context parameters_ (usually named `cx`) to your code. A context gives access to application state and services: global state, windows, entities and the platform.

---

## `*gpui.App`

The root context, with access to the application's global state. It owns the data of every entity and can read or update the data behind an `Entity[T]`.

## `*gpui.Context[T]`

The context you get when you work with an `Entity[T]`. It adds methods for that entity, such as notifying observers (`cx.Notify()`) and emitting events (`cx.Emit(event)`). `Context[T]` embeds `*App`, so it has every `App` method, and `cx.App` passes it to any function that takes an `*App`.

## `*gpui.AsyncApp` and `*gpui.AsyncWindowContext`

The contexts above are only valid during the call they are passed to. Call `cx.ToAsync()` to get an async context, or use the one a foreground task receives from `cx.Spawn` (or `cx.SpawnIn` for an `*AsyncWindowContext`). An async context can be kept across awaits (`task.Await(acx)`). It holds the app weakly. Window calls (`(*AsyncApp).ReadWindow`, `gpui.AppContextUpdateWindow`, `WindowHandle[V].Update`, and `Update`/`UpdateRoot`/`ReadGlobal`/`UpdateGlobal` on `AsyncWindowContext`) return an `error`, because the window may be closed or the app may be quitting by the time the call runs; `gpui.AppContextWithWindow` reports `false` instead. (`(*AsyncApp).ReadWindow` is exported, whereas `AsyncApp`'s underlying `updateWindow` and `withWindow` methods are unexported.) App and entity calls (`AsyncApp.Update`/`UpdateR`, `New`, `entity.Update(acx, ...)`, `ReadGlobal`, ...) return no error and panic with "app was released before async operation completed" if the app is gone, which does not happen in foreground tasks spawned with `cx.Spawn`. To stop work when an entity is gone, hold a `WeakEntity` and check the `error` from `weak.Update(acx, ...)`.

## `*gpui.TestAppContext`

An app context backed by the deterministic test platform, adding test helpers (simulated input, prompts, `RunUntilParked`, ...). Tests usually call `gpui.RunTest`, which passes a `*TestRun` whose `tc.Cx()` and `tc.NewContext()` methods return `*TestAppContext`. Window calls (`(*TestAppContext).ReadWindow`, `gpui.AppContextUpdateWindow`, `gpui.AppContextReadWindow`, and `WindowHandle[V].Update`) return an `error` when a window is missing (and `gpui.AppContextWithWindow` reports `false`) instead of panicking.

## `*gpui.VisualTestContext`

A test context bound to a single test window. It embeds `*TestAppContext`, implements `VisualContext`, and provides window-scoped test helpers (`Update`, `UpdateR`, `DispatchAction`, `SimulateKeystrokes`, `SimulateClick`, `Draw`, `Focus`, ...). Obtain one from `cx.AddWindowView(...)`, `cx.AddEmptyWindow()`, or `gpui.VisualTestContextFromWindow(window, cx)`. Unlike `TestAppContext` window calls, `VisualTestContext.Update` and `VisualTestContext.UpdateR` panic if the window no longer exists.

## `*gpui.VisualTestAppContext`

A test context that uses real platform rendering instead of the mocked test renderer, with deterministic task scheduling through a `TestDispatcher`, for visual tests that open off-screen windows (`OpenOffscreenWindow`, `OpenOffscreenWindowDefault`) and capture screenshots. Create one with `gpui.NewVisualTestAppContext(platform)` or `gpui.VisualTestAppContextWithAssetSource(platform, assetSource)`, and call `Close` when finished.

## `*gpui.HeadlessAppContext`

A cross-platform headless test context backed by `TestPlatform` for deterministic scheduling with a pluggable `PlatformTextSystem` for real text shaping and glyph measurements; an optional headless renderer factory enables GPU rendering and `CaptureScreenshot`. Create one with `gpui.NewHeadlessAppContext(platformTextSystem)`, `gpui.HeadlessAppContextWithAssetSource(platformTextSystem, assetSource)`, or `gpui.HeadlessAppContextWithPlatform(platformTextSystem, assetSource, rendererFactory)`, and call `Close` when finished.

## `*gpui.BenchAppContext`

An app context for GPUI benchmarks backed by a `ThreadedDispatcher` platform, exposing the app and window setup operations benchmarks need while `testing.B` drives the measured loop. Benchmarks usually receive one from `gpui.RunBench` (or `RunBenchRng`, `RunBenchInputs`, `RunBenchInputsRng`), or construct one with `gpui.NewBenchAppContext(platform, benchmarkName, bencher)` or `gpui.NewBenchAppContextWithPlatformAndReport(platform, benchmarkName, bencher, report)`.

---

# Other core types

## `*gpui.Window`

The state of one application window. A window has a root view (an `Entity` whose `*T` implements `Render[T]`) that it can read and update. `Window` is not a context: functions that also touch global state take the window and an `*App` (or a context that embeds one) side by side. `WindowHandle[V].Update` gives you the `*Window` for a handle.

## `gpui.Entity[T]`

A handle to a piece of state. The `App` owns the data; you read and change it through a context: `entity.Read(cx)`, `entity.Update(cx, func(state *T, cx *gpui.Context[T]) {...})`. If `*T` implements `Render[T]`, the entity is also called a view. Other entities and windows can observe an entity; their callbacks run when the entity's `Context` calls `Notify`.

An `Entity[T]` value is a counted handle: `Clone()` makes another one, and `Release()` drops yours. Release every handle you create, usually with `defer`.
