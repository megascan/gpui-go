# Root API contracts

Binding for every package that implements or calls package `gpui`. `docs/port/DESIGN.md` sections 5 and 6 give the design rationale and deviation rules (`D-*`); this file records the root `gpui` contracts as built at `HEAD`.

## 1. Contract ownership and verification

All root `gpui` contracts are implemented directly in package `gpui`. Each area owns its corresponding root files (`app*.go`, `window*.go`, `elements_*.go`, `platform*.go`, `scene.go`, `style*.go`, `text_system*.go`, `profiler*.go`, `tab_stop.go`, `inspector*.go`).

- **Compile-time pinning**: `contracts_test.go` pins sealed context interfaces (`AppContext`, `VisualContext`, `BorrowAppContext`), mixin bindings, shared vs. mutable `AppCell` borrow guards, and exported method signatures across core, post-M3, and Issue #4 APIs so signature drift fails compilation immediately.
- **Automated freshness checks**: `go run ./internal/cmd/paritycheck -lint` and `TestContracts_DocsFreshness` in `contracts_test.go` parse this document with `go/parser` and `go/ast` and verify that every referenced `.go` filename and exported root Go symbol exists in package `gpui`.
- **Import boundary**: package `gpui` imports no platform, renderer, cgo, or purego packages (enforced by `paritycheck -lint`).
- **Profiler and journal**: `profilerFeatureEnabled` lives in `profiler_on.go` / `profiler_off.go` (`//go:build gpui_profiler` vs. `!gpui_profiler`), and the foreground journal and hang monitor live in `profiler_journal.go`, `profiler_hang.go`, and `profiler_hang_monitor.go`.

## 2. Contexts (`gpui.go`, `app.go`)

This section supersedes the earlier all-error `AppContext` primitive sketch in `docs/port/DESIGN.md` section 6.2. `AppContext` is sealed: its primitives are unexported, so only gpui's contexts and types that embed one (`*App`, which `Context[T]` embeds; a type in another package that embeds `*App` replaces `#[derive(AppContext)]`) implement it. The primitives, in upstream's trait order:

| Primitive | Upstream | Contract |
|---|---|---|
| `newEntity(t, build func(slot AnyEntity, cx *App) any) AnyEntity` | `new` | reserve a slot, call `build` with it, push `Effect::EntityCreated`, insert (app.rs:3484). `insertEntity` does not push the effect, so `New` cannot be composed from reserve + insert |
| `reserveEntity(t) AnyEntity` | `reserve_entity` | the slot's handle |
| `insertEntity(slot, build func(cx *App) any) AnyEntity` | `insert_entity` | |
| `updateEntity(h, f func(state any, cx *App))` | `update_entity` | lease the entity for `f`; `state` is the `*T` |
| `asMut(h) *App` | `as_mut` | the App to lease from; async contexts panic with upstream's message |
| `readEntity(h, f func(state any, cx *App))` | `read_entity` | |
| `updateWindow(h AnyWindowHandle, f func(AnyView, *Window, *App)) error` | `update_window` | |
| `withWindow(id EntityID, f func(*Window, *App)) bool` | `with_window` | false where upstream returns `None` |
| `readWindow(h AnyWindowHandle, f func(root AnyView, cx *App)) error` | `read_window` | the free function downcasts the root and returns "root view's type has changed" |
| `backgroundExecutor() BackgroundExecutor` | `background_spawn` | |
| `readGlobal(t, f func(global any, cx *App))` | `read_global` | `global` is the `*G`; a missing global panics as `App::global` does |

Each `AppContext*` free function wraps one primitive with types; return types follow upstream's trait at zed@6501df1: plain values, except `AppContextUpdateWindow` / `AppContextReadWindow` `(R, error)` and `AppContextWithWindow` `(R, bool)`. Implementations panic where upstream panics (`AsyncApp` after the app is released: "app was released before async operation completed").

`VisualContext` adds `WindowHandle()` and the primitive `updateWindowContext(f func(*Window, *App)) error`, which runs `f` inside the context's window (`self.app.update_window(self.window, ...)` upstream). `VisualContextNewWindowEntity`, `VisualContextUpdateWindowEntity`, `VisualContextReplaceRootView`, `VisualContextFocus` are built on it and return `error` / `(R, error)` for upstream's `Self::Result` (gpui.rs:265). `Entity[T].UpdateIn` / `UpdateInR` call `VisualContextUpdateWindowEntity`.

Per context type, the upstream-named generic methods (`New`, `ReserveEntity`, `InsertEntity`, `ReadGlobal`, `BackgroundSpawn`, `ReadWindow`, `WithWindow`, `AsMut`, `Update` / `UpdateR`) are one-line delegates to the free functions, so ported call sites read `cx.New(...)` in any context. `App` declares its delegates (`App.New`, `App.ReserveEntity`, `App.InsertEntity`, `App.AsMut`, `App.ReadWindow`, `App.BackgroundSpawn`, `App.ReadGlobal`) plus `App.Observe`, `App.ToAsync`, `App.ForegroundExecutor`, `App.WithWindow`, and `App.Spawn` in `app.go`; `Context[T]` gets the shared delegates by embedding `*App` (generic methods are promoted) and declares only the ones upstream gives different signatures (`Context.Observe`, `Context.Spawn`, ...). `AsyncApp`, `AsyncWindowContext`, the test contexts, and the bench contexts declare their own. Return types follow each upstream method.

`BorrowAppContext` (unexported `borrowApp() *App`, implemented by `*App` in `gpui.go` and promoted to `Context[T]`) carries `SetGlobal[G](cx, g)`, `UpdateGlobal` / `UpdateGlobalR[G](cx, func(*G, C) R)` and `UpdateDefaultGlobal` / `UpdateDefaultGlobalR`; `C` is the caller's own context type, upstream's `&mut Self`. Call as `gpui.UpdateGlobal(cx, func(s *Settings, cx *gpui.App) {...})`. `SetGlobal`, `UpdateGlobal`, `UpdateGlobalR`, `UpdateDefaultGlobal` and `UpdateDefaultGlobalR` are taken at package level, so global.rs's `UpdateGlobal` trait cannot become a Go type of that name (`ReadGlobal` exists only as methods and `AppContextReadGlobal`, so that name is free).

Globals and events are keyed by `reflect.Type` of `G` / `E`; the stored value of a global is `*G`.

Background work: `BackgroundSpawn` / `BackgroundExecutor.Spawn` take `func(s *scheduler.Scope) (R, error)`, the scheduler's task body, so the body can await (`t.Await(s)`). Foreground task bodies get `*AsyncApp`, which embeds `*scheduler.Scope` and is therefore a `scheduler.Awaiter`: `v, err := task.Await(acx)`.

### 2.1 Context, AsyncApp, AsyncWindowContext (`app_context.go`, `app_async_context.go`)

- `Context[T]` is `struct{ *App; entityState WeakEntity[T] }`, built by `newContext(app, weak)`. Its own methods keep upstream's names and argument order; window-taking methods take `window *Window` where upstream takes `&mut Window`. `Emit[E](event E)` pushes `effectEmit{event: &event}`; subscribers receive `*E`. `Entity()` returns a strong handle the caller releases; every temporary strong handle inside these methods is released where Rust drops it. `Processor` keeps a strong handle in the returned closure, as upstream. `OnDrop` / `AsyncAppOnDrop` return `gpuiutil.Deferred`; run it where upstream drops the value. `OnAction(actionType reflect.Type, window, func(this *T, action any, phase, window, cx))`.
- The window-taking `Context` methods (`ObserveIn`, `SubscribeIn`, `OnFocus`, `OnFocusIn`, `OnFocusOut`, `OnBlur`, `ObserveWindowBounds`, `ObserveWindowAppearance`, `ObserveWindowActivation`, `ObservePendingInput`, `SpawnIn`, `OnAction`, `FocusSelf`, `FocusView`) delegate to `Window`'s focus, observer, spawn, and dispatch methods in `window.go`, `window_paint.go`, and `window_dispatch.go`.
- `AsyncApp` is `struct{ *scheduler.Scope; app weak.Pointer[AppCell]; bgExecutor; foregroundExecutor }`. Every method reaches the App through the AppCell guard with upstream's borrow kind (`readEntity`, `readWindow`: shared; the rest mutable; `updateWindow` / `withWindow` use `tryBorrowMut` and return the borrow error / false). A foreground task body is an `iter.Pull` coroutine that the main thread resumes synchronously (`runtime/coro.go` hands the locked OS thread to the coroutine), so calling into the App from the body runs on the main thread while the poller is suspended: that is how `Update` "parks and runs on the poller". It also works outside a task (`App.ToAsync` in tests). Errors: "app was released", "app is quitting"; panics: "app was released before async operation completed", "Cannot as_mut with an async context. Try calling update() first".
- `AsyncApp.Spawn` / `AsyncWindowContext.Spawn` copy the context and set the copy's `Scope` to the new task's; a context value never changes its Scope.
- `AsyncWindowContext` is `struct{ *AsyncApp; window AnyWindowHandle }` and implements `VisualContext` (`updateWindowContext` = `update_window(self.window)`). Upstream's `update_window_entity` uses `with_window(view)`; the shared `VisualContextUpdateWindowEntity` uses the context window instead. Methods that return `Result` upstream return `error` / `(R, error)` with `R`-suffixed forms (`UpdateR`, `UpdateRootR`, `UpdateGlobalR`). `Prompt(level, message, detail Option[string], answers []PromptButton) *scheduler.OneshotReceiver[int]` returns a closed receiver when the window is gone.

### 2.2 Assets (`asset_cache.go`)

`Asset[S, O]` is implemented by a marker type: `Load(source S, cx *App) func(s *scheduler.Scope) O`, the body run on the background executor. `App.FetchAsset`, `App.RemoveAsset`, `App.HasAsset` infer `S` and `O` from `A`. `RemoveAsset` cancels a pending load. `AssetLogger[A, S, R]` wraps an asset whose output is `scheduler.Result[R]`. `Hash[T](data)` is rustc-hash 2.1's FxHasher (`FxHasher`); types with a custom Rust `Hash` implement `Hashable`.

### 2.3 Test runtime (`testing.go`)

`RunTest(t, fn, Seed/Seeds/Iterations/Retries/OnFailure)` runs `fn(*TestRun)` on the test goroutine per seed from `CalculateSeeds` with a fresh `TestDispatcher`. `tc.Cx()` / `tc.NewContext()` call `TestAppContextBuild(dispatcher.Clone(), Some(t.Name()))`; after `fn` each context is run until parked, quit (`ForbidParking`, `Quit`), run until parked and released (`releaseAppWindows` + `onQuit` callbacks), then `DrainTasks` runs, followed by the leak report (`reportAppLeaks`) and `scheduler.TestDispatcher.EndTest`. Retries apply to panics only: a `t.Fatal` / `t.Error` failure cannot be undone; `OnFailure` and the failing-seed report run for both. `tc.BlockTest(body)` runs an async test body. `PropertyTest(t, func(tc, rng), Cases(n))` draws each case's scheduler seed with `SeedStrategy` from a generator seeded with `PropertyTestRNGSeed()` (no shrinking, D-PROPTEST). `Observe(entity, cx) *Observation[struct{}]` (`Next(awaiter)`, `Close()`).

### 2.4 Test contexts (`app_test_context.go`, `app_test_app.go`, `app_headless_app_context.go`, `app_visual_test_context.go`)

`TestAppContext`, `HeadlessAppContext`, `VisualTestAppContext` implement `AppContext`; `VisualTestContext` (embeds `*TestAppContext`) implements `VisualContext`. Each has the same-named generic methods (`New`, `ReserveEntity`, `InsertEntity`, `ReadWindow`, `BackgroundSpawn`, `ReadGlobal`) plus `Update(func(*App))` / `UpdateR[R]`; entity access is `entity.Update(cx, ...)` / `entity.ReadWith(cx, ...)`. `TestAppContext` adds the platform simulators (`SimulatePathPromptResponse`, `SimulateSystemNotificationResponse`, `ExpectRestart`, `SimulateWindowResize`, ...), `Notifications`, `Events[T, E]`, `Condition(awaiter, entity, pred)`, `Spawn`, `ToAsync`, and `entity.NextEvent[E](cx)`, `NextNotification`, `Condition[Evt]` futures. Every context ends with the leak report: `RunTest`'s teardown releases windows, drains tasks, and reports leaks; standalone contexts (`TestAppContextSingle()`, `NewTestApp()`, `NewHeadlessAppContext(ts)`, `NewVisualTestAppContext(p)`) must be ended with `defer cx.Close()`. Tests release every entity handle and unsubscribe or detach every subscription they create; strict leak mode fails the test otherwise.

Writing a headless test from another package (e.g. a text system):

```go
func TestFoo(t *testing.T) {
	cx := gpui.NewHeadlessAppContext(mytext.NewTextSystem())
	defer cx.Close()
	cx.Update(func(app *gpui.App) { /* app.TextSystem()... */ })
	cx.RunUntilParked()
}
```

or, for a seeded run with upstream's `#[gpui::test]` semantics, `gpui.RunTest(t, func(tc *gpui.TestRun) { cx := gpui.TestAppContextBuildWithTextSystem(tc.Dispatcher().Clone(), gpui.Some(t.Name()), ts); defer cx.Close(); ... })` (plain `tc.Cx()` uses `NoopTextSystem`). Async bodies run inside `tc.BlockTest(func(s *scheduler.Scope) { ... })` and await with `task.Await(s)` / `rx.Recv(s)`.

## 3. Mixins and elements

The fluent traits are self-typed mixins. Each stores `self S` and returns it, so chains keep the concrete type. An element embeds the mixins and binds each one in its constructor:

```go
type Div struct {
	gpui.Styled[*Div]; gpui.Interactive[*Div]; gpui.InteractiveID[*Div]; gpui.Parent[*Div]; gpui.Fluent[*Div]
	// ...
}

func NewDiv() *Div {
	d := &Div{}
	gpui.BindStyled(&d.Styled, d)
	gpui.BindInteractive(&d.Interactive, d)
	gpui.BindInteractiveID(&d.InteractiveID, d)
	gpui.BindParent(&d.Parent, d)
	gpui.BindFluent(&d.Fluent, d)
	return d
}
```

| Mixin | Constraint the element implements | Upstream |
|---|---|---|
| `Styled[S Styler]` | `Style() *StyleRefinement` | `Styled::style` |
| `Interactive[S InteractiveElement]` | `Interactivity() *Interactivity` | `InteractiveElement::interactivity` |
| `InteractiveID[S InteractiveElement]` | same | `InteractiveElement::id` (D-IDMIXIN) |
| `StatefulInteractive[S StatefulInteractiveElement]` | same | `StatefulInteractiveElement` |
| `Parent[S ParentElement]` | `Extend(elements []AnyElement)` | `ParentElement::extend` |
| `Fluent[S any]` | none | `FluentBuilder` |

- An element never declares a method that a mixin provides (`paritycheck -lint`, `styled-methods.tsv` plus the mixin method sets); the required methods above are declared by the element, never by the mixin.
- `InteractiveID[S].ID[I ElementIDSource](id I) *Stateful[S]` is separate from `Interactive` because `Stateful[E]` embeds `Interactive[*Stateful[E]]`: an `ID` on `Interactive` would instantiate `Stateful[*Stateful[E]]`, an instantiation cycle Go rejects. `Stateful[E]` embeds every mixin except `InteractiveID`. Elements that upstream gives `id` (every `InteractiveElement`) embed and bind `InteractiveID`.
- `Stateful[E]` implements `IntoElement` only (D-COND, DESIGN 6.5): `Style`, `Interactivity`, `Extend` type-assert the inner element and panic naming the type when it lacks the method; `IntoAnyElement` returns the inner element's `AnyElement`.
- `Element[RL, PP]` methods: `ElementID`, `SourceLocation`, `RequestLayout`, `Prepaint`, `Paint`. Optional hooks are separate interfaces the drawable type-asserts: `ElementA11y`, `ElementA11ySyntheticChildren[PP]` (asserted with the drawable's own `PP`). `NewAnyElement(e)` infers `RL` and `PP` from `e`'s methods.
- `IntoElement` is `IntoAnyElement() AnyElement`. `AnyElement`, `SharedString`, `*Div`, `*Stateful[E]` and `Entity[T]` (panics unless `*T` implements `Render[T]`, D-COND) implement it; plain strings go through `Parent.ChildText`.
- `Render[T]` is implemented by `*T` (`Render(w *Window, cx *Context[T]) IntoElement`); `RenderOnce` by component values.

### 3.1 Style (`style.go`, `styled.go`, `style_gen.go`, `styled_gen.go`)

- `Style` fields are upstream's, in upstream's order; `StyleRefinement`, `TextStyleRefinement`, `GridTemplateRefinement`, `UnderlineStyleRefinement`, `StrikethroughStyleRefinement` are generated into `style_gen.go` by refinegen. Non-numeric geometry fields use the D-GEOM `Of` family (`PointOf[Overflow]`, `EdgesOf[Length]`, `SizeOf[Length]`, `CornersOf[AbsoluteLength]`).
- Defaults: `DefaultStyle()`, `DefaultTextStyle()`, `DefaultFill()`. A zero `Style` is not upstream's default (`StyleFromRefinement` fills unset fields with Go zero values, so an unset `FontWeight` is 0, not 400); callers that need upstream's `Default` refine `DefaultStyle()`.
- Field-less enums are `uint8` with `<Type><Variant>` constants; `Display`'s zero value is `DisplayFlex` (upstream's `#[default]`), `DisplayBlock` is 1. JSON uses the variant names. `JustifyItems`, `AlignSelf`, `JustifySelf` alias `AlignItems`; `JustifyContent` aliases `AlignContent`.
- `TextOverflow` is a comparable tagged struct: `TextOverflowTruncate(s)`, `TextOverflowTruncateStart(s)`, `TextOverflowTruncateMiddle(s)`, read with `AsTruncate`, `AsTruncateStart`, `AsTruncateMiddle`.
- `Fill` is a sealed interface whose only variant is `FillColor` (`type FillColor Background`); `(Fill).Color() (Background, bool)`. `IntoFill{ToFill() Fill}` is implemented by `Hsla`, `Rgba`, `Background` and `Fill`.
- `IntoHighlightStyle{ToHighlightStyle() HighlightStyle}` is implemented by `HighlightStyle`, `TextStyle`, `Hsla`, `Rgba`, `FontWeight`, `FontStyle`. `HighlightStyleColor(c)` is upstream's `HighlightStyle::color`.
- `CombineHighlights(a, b iter.Seq2[Range, HighlightStyle]) iter.Seq2[Range, HighlightStyle]`; active highlights fold in ascending insertion order.
- `BoxShadow{Color, Offset, Blur, Spread, IsInset}`: the fields are renamed because the builder methods `BlurRadius`, `SpreadRadius`, `Inset` keep upstream's names; JSON keys stay `blur_radius`, `spread_radius`, `inset`.
- `(*Style).Paint(bounds, window, cx, continuation func(*Window, *App))`, `(*Style).OverflowMask(bounds, remSize) (ContentMask[Pixels], bool)`, `(*Style).TextStyle() *TextStyleRefinement` (nil when unset).
- `Styled[S]` carries the hand-written methods of `styled.go` and the generated ones (`styled_gen.go`, stylegen); `Styled.TextStyle()` returns `*TextStyleRefinement`. `Style()` is never a mixin method: the element declares it. `*StyleRefinement` implements `Styler` (upstream's `impl Styled for StyleRefinement`), so `Styled[*StyleRefinement]` styles a bare refinement.
- `(*StyleRefinement).GridLocationMut() *GridLocation` inserts the default location first.

### 3.2 Elements, views, layout, a11y, inspector (`element.go`, `view.go`, `taffy.go`, `window_a11y.go`, `inspector.go`, `inspector_reflection_docs.go`, `inspector_reflection_docs_release.go`)

- `AnyElement` holds an unexported `elementObject` (a `drawableObject[RL, PP]` over `*Drawable[RL, PP]`); copying the value aliases the element. `Prepaint`, `PrepaintAt`, `PrepaintAsRoot` return nothing (D-PREPAINTFOCUS). `(*AnyElement).DowncastMut[T]() (*T, bool)` matches when the stored element is a `*T`. `AnyElement` does not implement `Element` (D-INTOELEMENT). `Empty{}` is the empty element (value receivers) and also `Render[Empty]`.
- `GlobalElementID{ids, hash}` is not comparable: use `Equal` (hash, then full path) and `Hash(*FxHasher)` (writes the precomputed hash, so `Hash(id)` is upstream's `fx_hash`); the zero value is the empty path. Internal hooks for window drawing: `emptyPathHash`, `extendPathHash(prefix, id)`, `newGlobalElementID(ids)`, `globalElementIDWithHash(ids, hash)` (copies `ids`), `accesskitNodeID()`. `elementIDStack` keeps `ids` and `hashes` so `globalID()` is `globalElementIDWithHash(ids, last hash)`. Maps keyed by element id (element states, `nextInspectorInstanceIds`) key on `Hash` plus `Equal`, e.g. `map[uint64][]entry`.
- `InspectorElementID{Path *InspectorElementPath, InstanceID int}` and `InspectorElementPath{GlobalID, SourceLocation *SourceLocation}` have `Equal` and `Hash`. `SourceLocation{File, Line, Column}` (Column 0, D-SRCLOC); `CallerSourceLocation(skip)` interns one per call site.
- Views (D-VIEWADAPT): `View` is `EntityID() (EntityID, bool)` + `Render(window, cx *App) IntoElement`. `Entity[T].IntoAnyElement()` and `AnyView.IntoAnyElement()` move the handle into the element (pass `e.Clone()` to keep yours, as upstream's `.child(e.clone())`); the element releases it after rendering, or at `deferArenaDrop` when it was never rendered. `Entity[T].Cached(style)` / `AnyView.Cached(style)` return `*ViewElement`. `NewViewElement(view View)`, `NewComponent[C RenderOnce](c) AnyElement` (`#[derive(IntoElement)]`). `AnyViewFromEntity[V](e)` takes over `e`'s count; `anyViewDowncast` aliases it; `AnyView.Clone` / `Release` / `Equal`; `AnyWeakView` (`AnyView.Downgrade`, `AnyWeakViewFromWeakEntity`, `Upgrade`) is a plain value. Rendering an `Entity[T]` whose `*T` lacks `Render[T]` panics naming the type (D-COND).
- `ViewElement` drives the window through `withRenderedView`, `Window.WithID`, `Window.SetViewID`, `Window.WithElementState`, `Window.ContentMask`, `Window.TextStyle`, `elementOpacity`, `dirtyViews`, `refreshing`, `prepaintIndex` / `reusePrepaint(start, end)`, `paintIndex` / `reusePaint(start, end)`, `Window.RequestAnimationFrame`, `Window.IsInspectorPicking`, `cx.detectAccessedEntities`, `cx.entities.extendAccessed`; the profiler calls run only when `profilerFeatureEnabled`.
- `TaffyLayoutEngine` (`NewTaffyLayoutEngine() *TaffyLayoutEngine`): `RequestLayout(style, remSize, scaleFactor, children)`, `RequestMeasuredLayout(style, remSize, scaleFactor, measure func(known SizeOf[Option[Pixels]], available SizeOf[AvailableSpace], *Window, *App) Size[Pixels])`, `StretchAutoSizeToFill`, `ComputeLayout(id, available, window, cx)` (reads `window.ScaleFactor()`), `LayoutBounds(id, scaleFactor)`, `Clear`. `Window.RequestLayout` / `Window.RequestMeasuredLayout` / `Window.ComputeLayout` / `Window.LayoutBounds` wrap it (`window_dispatch.go`). All gpui-to-taffy conversions are unexported helpers in `taffy.go` (`(*Style).toTaffy`, `borderWidthsToTaffy`, ...).
- `LayoutID` wraps the taffy node id (comparable, `Hash`). `AvailableSpace` is a comparable tagged struct whose zero value is MinContent (upstream's default): `AvailableSpaceDefinite(px)`, `AvailableSpaceMinContent()`, `AvailableSpaceMaxContent()`, `AsDefinite`, `IsMinContent`, `IsMaxContent`, `AvailableSpaceMinSize()`, `SizeAvailableSpaceFromPixels(size)`.
- Window accessibility (`window_a11y.go`): `windowA11y` (upstream `A11y`) is constructed by `newWindowA11y`, gated per frame via `isActive()`, and tracks focus and active-descendant state with `setFocusable`, `setFocus`, `noteFocusWithoutNode`, `setActiveDescendant`, `beginFrame`, and `endFrame`. `A11ySubtreeBuilder` exposes `SyntheticNodeID`, `PushChild`, and `ParentNode` for elements implementing `ElementA11ySyntheticChildren`.
- `Inspector` (`newInspector`, `selectElement` for upstream's `select`, `hover`, `setActiveElementID`, `withActiveElementState[T, R]`): `Inspector.ActiveElementID`, `Inspector.StartPicking`, `Inspector.IsPicking`, `Inspector.RenderInspectorStates` (insertion order, D-INSPECTORORDER), `Inspector.Render`. `inspectorElementRegistry.factoriesByTypeID` and `register[T, R]` back `App.RegisterInspectorElement`. `FunctionReflection[T]{Name, Function func(any) any, Documentation}`.
- Inspector reflection docs build-tag split: `inspector_reflection_docs.go` (`//go:build !release && !quiet`) embeds `styled.go` and `styled_gen.go` via `//go:embed` and lazily parses `Styled` method doc comments with `go/parser` for `styledMethodDocs()`; `inspector_reflection_docs_release.go` (`//go:build release || quiet`) returns `nil` so release and quiet builds omit the embedded Go sources.

### 3.3 Bounds observers, focus traps, and list scrolling (`elements_div.go`, `window_paint.go`, `tab_stop.go`, `elements_list.go`)

- **Bounds observers (`elements_div.go`)**:
  - `Interactivity.OnBoundsChanged` and `StatefulInteractive.OnBoundsChanged` register `func(bounds Bounds[Pixels], window *Window, cx *App)`, invoked during prepaint on first layout and whenever the element's bounds change.
  - `Interactivity.OnSizeChanged` and `StatefulInteractive.OnSizeChanged` register `func(size Size[Pixels], window *Window, cx *App)`, invoked during prepaint on first layout and whenever the element's size changes, ignoring origin shifts.
- **Focus traps and modal ARIA (`elements_div.go`, `window_paint.go`, `tab_stop.go`)**:
  - `FocusTrapOptions` configures stateful focus traps: `Active bool`, `AutoFocus bool` (moves focus into the trap on activation if focus is outside), `RestoreFocus bool` (saves focus on activation and restores it on deactivation or unmount), and `InitialFocus Option[FocusHandle]` (overrides the first tab stop for `AutoFocus`).
  - `Interactivity.FocusTrap` / `Interactive.FocusTrap` and `Interactivity.FocusTrapWhen` / `Interactive.FocusTrapWhen` restrict `Tab` and `Shift-Tab` traversal to the element's subtree while painted.
  - `Interactivity.FocusTrapOptions` / `StatefulInteractive.FocusTrapOptions` enables full stateful trapping, auto-focus, and focus restoration.
  - `Interactivity.AriaModal` / `StatefulInteractive.AriaModal` marks a stateful element as a modal container for accessibility.
  - `Window.WithFocusTrap` (`func (w *Window) WithFocusTrap[R any](active bool, f func(window *Window) R) R` in `window_paint.go`) pushes a focus trap scope onto `nextFrame.tabStops` when `active && !w.IsInert()`.
  - `TabStopOperationTrapStart` and `TabStopOperationTrapEnd` (`tab_stop.go`) delimit focus trap scopes in the `TabStopOperation` stream.
- **List scrolling (`elements_list.go`)**:
  - `ListState.WithEstimatedHeight(fn func(ix int) Pixels) ListState` sets an estimator consulted for the initial height hint of unmeasured items on creation, `Splice`, `Reset`, and width-change invalidation.
  - `ListState.SyncCount(count int)` adjusts the item count by appending or truncating at the end while preserving measured heights of surviving prefix items.
  - `ListState.ScrollToItem(ix int, strategy ScrollStrategy)` and `ListState.ScrollToItemWithOffset(ix int, strategy ScrollStrategy, offset Pixels)` scroll item `ix` into view according to `strategy`, insetting the effective viewport edge by `offset` pixels.

## 4. Handles and Drop (D-RAII)

- A handle value aliases one counted handle: copying an `Entity[T]`, `AnyEntity`, `FocusHandle` is a Rust move or borrow. `Clone()` makes a new counted handle; `Release()` is the explicit drop, idempotent per handle; use after release panics. `Entity[T]` embeds `AnyEntity` (upstream's `Deref`); `IntoAny()` returns the same counted handle, so release one of the two, not both. The free functions pass `e.IntoAny()` to primitives as a borrow and never release it.
- A handle gpui passes into a callback (the root in `read(root, cx)`, the entity in `Observe` / `Subscribe` callbacks) is borrowed for the call: the callback calls `Clone()` to keep it, and whoever created a count releases it. A handle a callee returns (`Clone()`, `Focusable.FocusHandle`) is a new count the caller releases. `anyViewDowncast` returns an alias of the root the primitive passes, with no new count. `newGpuiBorrow(handle, app)` borrows `handle` for the lease; upstream clones it into `GpuiBorrow::new` and drops the clone when `new` returns (app.rs:3779), which nets to no count change.
- Call the drop method exactly where upstream drops the value (end of scope: usually `defer`), moves it into `detach()`, or overwrites it. `runtime.AddCleanup` is only the safety net for entity and focus handles and the leak reporter; subscriptions and tasks never stop because of garbage collection.
- Drop table (DESIGN 5.2):
  - `AnyEntity.Release` / `Entity.Release` / `FocusHandle.Release`
  - `Subscription.Unsubscribe` / `Subscription.Detach`
  - `Task.Cancel` / `Task.Detach`
  - `AppRef.Release` / `AppRefMut.Release` (ends the borrow group)
  - `GpuiBorrow.Release` (notify, end the lease, finish the update); `leaseInner` checked by `endLeaseErased`
  - `Window.drop` (`window_paint.go`: releases root, prompt, both frames' element states / tooltip requests / input handlers / tab stops, the platform input handler, and a11y channels; run on window removal, `App.Shutdown`, and test teardown)
  - `ElementInputHandler.Release` (`input.go`: releases the handler's view; called when the owning frame drops it)
  - `FallbackPromptRenderer.Drop` (`window_prompts.go`: releases its focus handle when the entity is released)
  - `ElementStateDropper` (`window.go`: `DropElementState()` called on element state stored with `Window.WithElementState` when evicted at frame swap or window close)
  - `Window.DeferFrameDrop` (`window.go`: schedules a cleanup callback to run when the current frame's element arena is cleared at the end of the draw)
  - `ListState.Release` (`elements_list.go`: releases all focus handles held by the list state and clears its items; idempotent and safe on a zero `ListState`)
  - `HeadlessAppContext.Close` (`app_headless_app_context.go`) and Go-only `Close` methods on `TestApp.Close` (`app_test_app.go`), `TestAppContext.Close` (`app_test_context.go`, for standalone `TestAppContextSingle` / `NewApp` contexts), and `VisualTestAppContext.Close` (`app_visual_test_context.go`)
  - executor `Scope.Close`; queue senders and receivers `Close`; `MissingGlyphReceiver.Close`; `LineWrapperHandle.Release`
  - profiler guards (`WindowProfiler.Close`, `ThreadTimings.Release`); journal guards `End`; `entityMap.report` (leak detector); `ScreenCaptureStream.Stop`; `gpuiutil.Deferred` `Run` / `Abort`; platform owners (`Platform.Close`, `PlatformWindow.Close`, `NativeViewAttachment.Close`); renderer `Destroy`; scope guards `End` / `Close`; bench helpers `Close` / `End`
  - Note: `scheduler.RendezvousReceiver` has no exported `Close`: the rendezvous is internal to `scheduler.Task` and ends with the task.
- `AppCell.Borrow` / `AppCell.BorrowMut` / `AppCell.TryBorrowMut` return guards; callers `defer g.Release()`. A conflicting borrow panics with upstream's text; `TryBorrowMut` returns the error instead.
- `AppRefMut` embeds `*App` (upstream's `DerefMut`), so it is an `AppContext` and `BorrowAppContext`. `AppRef` (upstream's `Deref` to `&App`) holds the App in an unexported field and exposes only `Get() *App` and `Release()`: it implements neither interface, so a shared borrow cannot be passed to `SetGlobal` / `UpdateGlobal` / `AppContextNew` or call mutating methods by promotion. Code behind `Get()` only reads (fields, `&self` methods); anything that mutates takes `BorrowMut`. `TestContracts_SealedInterfaces` pins this.

### 4.1 Entity map and subscriber sets (`app_entity_map.go`, `subscription.go`)

- `App.entities *entityMap` (from `newEntityMap()`). Primitives for the App methods: `reserveErased(t) AnyEntity`, `insertErased(slot, state any) AnyEntity` (state is the `*T`), `leaseErased(h, typeName) *leaseInner` / `endLeaseErased(id, lease)`, `readErased(h) any`; typed forms `reserve[T]`, `insert[T]`, `lease[T]` / `endLease[T]` (`lease[T].get() *T`), `read[T]`. Access tracking: `pushAccessScope`, `popAccessScope`, `takeAccessed`, `restoreAccessed`, `extendAccessed([]EntityID)`, `clearAccessed`. `takeDropped() []droppedEntity{entityID, entity}` drains the dropped-ids queue in release order; the App runs release observers and `Drop(cx)` on the returned states.
- A nested update or read panics with upstream's "cannot {update|read} {type} while it is already being updated". `endLeaseErased` on an ended lease panics.
- Handles: zero `Entity` / `AnyEntity` values are allowed (`var e Entity[T]`); `Release` on them is a no-op, every other method panics. Equality of entities is `a.EntityID() == b.EntityID()`; `==` on strong handles is handle identity. `AnyWeakEntity` / `WeakEntity` are plain values. `WeakEntity.Update` / `WeakEntity.UpdateR` / `WeakEntity.UpdateIn` / `WeakEntity.UpdateInR` / `WeakEntity.ReadWith` upgrade, run, and release the strong handle; errors "entity released" and "entity has no current window".
- Leak detection: `GPUI_LEAK_DETECTION` unset in a test binary or `strict` = strict; any other value in a test binary (`0` included: detection cannot be turned off in tests, as upstream's `cfg(test)`), or non-empty outside tests (`0` included, upstream `gpui/build.rs:13-16`) = on; else off. Evaluated once per process. The harness ends a run with `cx.entities.report()` (upstream `LeakDetector::drop`), after quitting, draining tasks and GC. Strict reports (entity and focus handles, subscriptions, leases collected without their drop method; tasks are not tracked) are process-global, so tests that check them must not run in parallel with tests that leak.
- `subscriberSet[K comparable, C any]` (`newSubscriberSet`) and `singleSubscriberSet[C]` (`newSingleSubscriberSet`): `insert`, `insertPending` (returns `(Subscription, activate func())`), `remove` (`iter.Seq[C]`, lazily filtered to active subscribers), `retain(f func(*C) bool)`. No lock; main thread only, as upstream's `Rc<RefCell>`.
- `Subscription`: `NewSubscription(func())`, `Subscription.Unsubscribe` (Drop, idempotent), `Subscription.Detach`, `SubscriptionJoin(a, b)`. Store subscriptions an entity owns in its state and unsubscribe them in its `Drop(cx *App)`.

## 5. Naming

- D-VOID: a closure API generic over its return type has a void form and an `R`-suffixed form: `Update` / `UpdateR`, `UpdateIn` / `UpdateInR`, `UpdateGlobal` / `UpdateGlobalR`. The `R` suffix is the only spelling.
- Generic trait methods of a sealed context trait are free functions named `<Trait><Method>` (D-CTX): `AppContextNew`, `VisualContextFocus`.
- `anyhow::Result<T>` is `(T, error)`, `Result<()>` is `error`, returned `Option<T>` is `(T, bool)` or a nil-able type, `Option<T>` fields are `Option[T]`.
- Re-exports: `Task`, `FallibleTask`, `Priority`, `DedicatedExecutor`, `SchedulerLocalExecutor` alias package `scheduler`; `AccessibleAction`, `Orientation`, `Role`, `Toggled` alias package `a11y`.

## 6. Platform interfaces, frame pacing, and dynamic images (`platform.go`, `window.go`, `window_paint.go`, `app.go`, `assets.go`)

`docs/port/DESIGN.md` section 6.9 gives the reasons for the platform seam.

- `Platform`, `PlatformWindow`, `PlatformDisplay`, `PlatformDispatcher`, `PlatformTextSystem`, `PlatformAtlas`, `AtlasBackend`, `PlatformHeadlessRenderer`, `ScreenCaptureSource`, `ScreenCaptureStream`, `PlatformKeyboardLayout`, `PlatformKeyboardMapper` carry upstream's methods in upstream order. Methods upstream gates by `cfg` (`ReadFromPrimary`, `WriteToPrimary`, `ReadFromFindPasteboard`, `WriteToFindPasteboard`, `WriteCredentialsIfNotExists`, `SetTrafficLightPosition`, `SetNativeTitlebarVisibility`, `GetRawHandle`, `SetExclusiveEdge`, `AsTest`, `AsThreaded`, `RenderToImage`, `Contains`) exist on every GOOS.
- Provided methods (D-DEFAULTS): embed the matching `Platform*Defaults` struct. `PlatformDefaults`, `PlatformWindowDefaults`, `PlatformDisplayDefaults` and `PlatformDispatcherDefaults` must be bound in the constructor, because some defaults call other methods of the implementor (`ReadFromClipboardAsync`, `VisualViewportBounds`, `InnerWindowBounds`, `VisibleBounds`, `DefaultBounds`, `DispatchOnMainThreadWhenIdle`); an unbound default panics. `PlatformTextSystemDefaults` and `PlatformAtlasDefaults` need no binding.

```go
type MacWindow struct {
	gpui.PlatformWindowDefaults
	// ...
}

func newMacWindow() *MacWindow {
	w := &MacWindow{}
	gpui.BindPlatformWindowDefaults(&w.PlatformWindowDefaults, w)
	return w
}
```

- cfg-gated methods with no upstream default get a no-op default: an implementation for the OS that has them (Linux `ReadFromPrimary` / `WriteToPrimary`, macOS find pasteboard, Windows `GetRawHandle`) must override it.
- Drop (D-PLATSEAM): `Platform.Close` and `PlatformWindow.Close` are the drop of the platform and window values (default no-op; owners with an upstream `impl Drop` override them). `ScreenCaptureStream.Stop` stops capture. `AttachNativeView` returns a `NativeViewAttachment` (nil when unsupported) whose `Close` removes the view. `ActivityGuard.Release` and `TimerResolutionGuard.Run` (a `gpuiutil.Deferred`) end their activity.
- Return shapes: `Task<Result<()>>` and `Task<()>` are `*Task[struct{}]`; `Task<Result<Option<T>>>` is `*Task[Option[T]]`. `oneshot::Receiver<Result<T>>` is `*scheduler.OneshotReceiver[scheduler.Result[T]]`: `Recv`'s error is the cancellation, `scheduler.Result.Err` the platform's error. A returned `Option<Rc<dyn X>>` / `Option<Box<dyn X>>` is a nil-able interface; other returned options are `(T, bool)`. `Option<&[T]>` and `Option<Vec<T>>` parameters are `Option[[]T]` where `Some` of an empty slice means something else than `None` (`SetInputRegion`). `serde_json::Value` is `jsontext.Value` (`"null"` by default). Paths are `string`. `Uuid` is `UUID`.
- `RawWindowHandle` is a tagged struct: `Kind` selects which fields are set (Wayland display + surface, Xcb connection + window + visual, AppKit view, UIKit view, Win32 HWND + HINSTANCE, Web canvas element id). Native pointers are `uintptr`.
- `AtlasKey` is comparable and built only with `AtlasKeyFromGlyph` / `AtlasKeyFromSvg` / `AtlasKeyFromImage`, so `RenderGlyphParams`, `RenderSvgParams` and `RenderImageParams` must stay comparable. `AtlasTile`, `AtlasTextureID`, `AtlasTextureKind` (`uint32`, D-GPUENUM) and `TileID` are GPU data: 32-byte `AtlasTile` in upstream field order. `AtlasState[B AtlasBackend]` is used with a pointer backend (`NewAtlasState(&myTextures{})`); `HeadlessAtlas`'s zero value is ready to use. Conversions between `TileID` and etagere `AllocID` live in the atlas implementations.
- `PlatformFrameSignal` must be created with `NewPlatformFrameSignal` and not copied; it stores nothing while `profilerFeatureEnabled` is false.
- `GraphicalEnvironment` has one struct per OS family (`platform_cfg_freedesktop.go` for `linux || freebsd`, `platform_cfg_windows.go`, `platform_cfg_other.go` for the rest); code that reads its fields must carry the same build constraint. `GuessCompositor` and `WindowingModes` are Linux and FreeBSD only (`linux || freebsd`); `WindowButtonLayoutLinuxDefault`, `WindowButtonLayoutParse` and the unexported `format` build everywhere (Linux-only upstream). `PlatformScreenCaptureFrame` is `ScapFrame` on Linux and Windows (`platform_cfg_linux.go`, `platform_cfg_windows.go`) and a `uintptr` elsewhere: a CVImageBufferRef on macOS (the macOS back end owns its retain and release), zero on FreeBSD (`platform_cfg_freebsd.go`) and the rest (`platform_cfg_other.go`).
- Screen capture seam (`platform_scap_screen_capture.go`): `ScapBackend` (`GetAllTargets`, `BuildCapturer`) and `ScapCapturer` (`StartCapture`, `StopCapture`, `GetNextFrame`, `Target`) mirror the zed-scap calls of `scap_screen_capture.rs`; targets are `*ScapDisplay` / `*ScapWindow`, frames the `ScapFrame` types. Code that builds a `ScreenCaptureFrame` from a `ScapFrame` needs `//go:build linux || windows`. A back end registers once from `init` with `RegisterScapBackend` (a nil or second registration panics); `platform_scap_screen_capture.go` reads it with the unexported `registeredScapBackend`.
- Shared platform/text/image field contracts: `FontMetrics` (`UnitsPerEm`, `Ascent`, `Descent`, `LineGap`, `UnderlinePosition`, `UnderlineThickness`, `CapHeight`, `XHeight`, `BoundingBox`), `LineLayout`, `ShapedRun`, `ShapedGlyph`, `RenderGlyphParams`, `RenderSvgParams`, `RenderImageParams`, and `Capslock.On` carry upstream's public fields; `FontID` is `uint`, `GlyphID` `uint32`, `ImageID` `uint`.

### 6.1 Frame pacing (`platform.go`, `window.go`)

- `WindowOptions.InactiveFrameInterval` (`platform.go`, alongside `WindowOptions.LowPowerFrameInterval` and `WindowOptions.ThermalFrameInterval`) is `Option[time.Duration]` and defaults to `None` (D-FRAMEPACING: visible windows render at display refresh without fixed caps unless opted in).
- `Window.InactiveFrameInterval` (`window.go`) returns the current `Option[time.Duration]` minimum frame interval while the window is inactive without sustained high-rate input.
- `Window.SetInactiveFrameInterval` (`window.go`) updates the minimum frame interval; a non-positive duration disables throttling (normalizes to `None`). When the window is visible and dirty or has pending frames/animations, changing the interval reschedules the platform frame.

### 6.2 Dynamic images (`assets.go`, `window_paint.go`, `app.go`, `platform.go`)

- `RenderImage.SetFrame` (`assets.go`: `(frameIndex int, frame ImageFrame)`) replaces frame `frameIndex` in place and panics if `frameIndex` is out of range.
- `Window.UpdateImageFrame` (`window_paint.go`: `(data *RenderImage, frameIndex int) error`) uploads new pixels for a cached frame into the window's sprite atlas, updating the GPU tile in place when dimensions are unchanged.
- `Window.UpdateImage` (`window_paint.go`: `(data *RenderImage) error`) uploads new pixels for every cached frame of `data`.
- `App.UpdateImage` (`app.go`: `(image *RenderImage, currentWindow *Window)`) updates cached frames on every open window plus `currentWindow` when non-nil (since the currently updated window is leased out of the App's window map).
- `PlatformAtlas.Update` (`platform.go`: `(key AtlasKey, size Size[DevicePixels], bytes []byte) (bool, error)`) replaces the pixel data of an existing cached tile (`PlatformAtlasDefaults.Update` returns `false, nil`).
- `AtlasState.Update` (`platform.go`: `(key AtlasKey, size Size[DevicePixels], bytes []byte) (AtlasTile, bool, error)`) updates the existing tile in place via `AtlasBackend.Update` when `size` matches, or inserts a new tile and removes the old one when `size` changes; returns `false, nil` when `key` is not cached.
- `HeadlessAtlas.Update` (`platform.go`: `(key AtlasKey, size Size[DevicePixels], bytes []byte) (bool, error)`) delegates to `AtlasState.Update` under the atlas mutex.

## 7. Scene and renderer (`scene.go`, `path_builder.go`, `render/render.go`)

`docs/port/DESIGN.md` sections 6.8 and 6.9 give the reasons.

- `Scene`'s zero value is an empty scene. Its primitive slices are exported fields (`Shadows`, `Quads`, `Paths`, `Underlines`, `MonochromeSprites`, `SubpixelSprites`, `PolychromeSprites`, `Surfaces`, `NativeViews`), sorted into drawing order by `Scene.Finish`. Renderers upload them with `unsafe.Slice`; `scene_layout_test.go` pins every GPU struct's size and offsets against the WGSL, HLSL and Metal (cbindgen C) layouts.
- `Scene.InsertPrimitive` takes any primitive struct (`Quad`, `Shadow`, `Underline`, `MonochromeSprite`, `SubpixelSprite`, `PolychromeSprite`, `PaintSurface`, `PaintNativeView`, `PaintedPath`) or a `Primitive`. `Primitive` is a sealed interface over the wrappers `PrimitiveQuad{Quad}` and so on (D-PRIMITIVE); `Bounds()` and `ContentMask()` are wrapper methods.
- `Scene.Batches` returns `iter.Seq[PrimitiveBatch]` (call `Scene.Finish` first). Batches are `PrimitiveBatchShadows{Range}`, `PrimitiveBatchQuads`, `PrimitiveBatchPaths`, `PrimitiveBatchUnderlines`, `PrimitiveBatchSurfaces`, `PrimitiveBatchNativeViews` (each embeds `Range`) and `PrimitiveBatchMonochromeSprites` / `PrimitiveBatchSubpixelSprites` / `PrimitiveBatchPolychromeSprites` with `TextureID` and `Range`; type-switch on them. `Label()` gives upstream's debug label. Paths are uploaded with `PaintedPath.AppendTo(&paints, &curves, &tiles)`; `TileCount` counts instances. `QuadDepthScale` / `QuadDepth` are the quad depth helpers.
- Zero values that are not upstream's defaults: a zero `TransformationMatrix` is not the unit matrix and a zero `SpriteAnimationID` is not `SpriteAnimationIDNone`. Every sprite built by ported code sets `Transformation: TransformationMatrixUnit()` (or the element's matrix) and `Animation: SpriteAnimationIDNone`, as upstream's call sites do; a zero matrix collapses the sprite's bounds and the scene drops it. `BorderStyle` is a `uint32` (D-GPUENUM) with JSON as `"Solid"` / `"Dashed"`.
- `PaintSurface.ImageBuffer` is a `uintptr` CVPixelBufferRef on macOS and iOS, zero elsewhere (D-SURFACEBUF); the Apple back end retains it when painting and releases it when the scene is cleared.
- Paths: `PathBuilderFill()` / `PathBuilderStroke(width)` return `*PathBuilder`; the drawing methods mutate it, `WithStyle` / `DashArray` return it, `Build() (Path, error)`. `PathStyle` is `PathStyleStroke{StrokeOptions}` or `PathStyleFill{FillOptions}`. `Transform`, `FillRule`, `LineCap`, `LineJoin` alias `internal/lyon` with their variant constants re-declared in gpui. `NewPaintedPath(path, scaleFactor, ContentMask[Pixels], Background)` bins a path for painting (`Window.PaintPath`).
- `render.Renderer` (package `render`, imports only gpui) is the method set platform windows hold: `Draw`, `UpdateDrawableSize`, `UpdateTransparency`, `SetSubpixelLayout`, `SpriteAtlas`, `SupportsDualSourceBlending`, `GPUSpecs`, `DeviceLost`, `Recover(RawWindowHandle) error`, `Destroy`. `Destroy` runs before the window's surface and display connection close.

## 8. Text system (`text_system*.go`, `elements_text.go`)

- `NewTextSystem(PlatformTextSystem) *TextSystem` is shared and safe for concurrent use; `NewWindowTextSystem(*TextSystem) *WindowTextSystem` embeds it (upstream's Deref) and is used from its window's thread only. Unexported package-level hooks for window/element drawing: `(*TextSystem).getRasterBounds`, `rasterizeGlyph`, `glyphDilationForColor`, `recommendedRenderingMode`, `takeMissingGlyphReceiver`, `enableMissingGlyphReporting`, `disableMissingGlyphReporting`; `(*WindowTextSystem).layoutIndex`, `reuseLayouts(start, end LineLayoutIndex)` (upstream's `Range<LineLayoutIndex>`), `truncateLayouts`, `finishFrame`.
- `Font` is comparable by value and is a map key. `FontFeatures` and `FontFallbacks` intern their lists by content (`NewFontFeatures`, `FontFallbacksFromFonts`), so equal lists compare equal; `TagValueList` and `FallbackList` return the shared interned slice, which is read-only; the zero `FontFeatures` is `DefaultFontFeatures()`. Zero values are not upstream's defaults: use `DefaultFont()` (".SystemUIFont", weight 400), `NewFont(family)`, `DefaultFontWeight()`, `DefaultTextRun()`.
- `FontFeature{Tag, Value}` is upstream's `(String, u32)`. `FontStyle` and `FallbackFontClass` are `uint8` enums; `FontWeight` is `float32`.
- `FontMetrics` keeps upstream's field names; its pixel methods are `AscentPixels`, `DescentPixels`, ..., `BoundingBoxPixels` (D-FIELDMETHOD). `WrappedLineLayout::wrap_boundaries` is not declared; read the `WrappedLineLayout.WrapBoundaries` field (D-GETTER).
- Layouts are shared pointers: `LayoutLine` returns `*LineLayout`, `ShapeText` returns `[]WrappedLine` with `*WrappedLineLayout`. `ShapedLine` embeds `*LineLayout` and `WrappedLine` embeds `*WrappedLineLayout` (upstream's Deref); both carry `Text` and the unexported `decorationRuns []DecorationRun` (`text_system_line.go`). `WrappedLine.Paint` and `WrappedLine.PaintBackground` live in `text_system_line.go`, and `WrappedLine.Size` is promoted from `*WrappedLineLayout`. Their zero values embed nil layouts and panic on use.
- Returned options: `(LineLayout).IndexForX`, `FontIDForIndex`, `(WrappedLineLayout).PositionForIndex` return `(T, bool)`; `IndexForPosition` / `ClosestIndexForPosition` return `(int, bool)` where `false` carries upstream's `Err` index. `ShapeText`'s `line_clamp` is `Option[int]`; `force_width` / `wrap_width` are `Option[Pixels]`.
- Offsets are UTF-8 byte offsets throughout (`TextRun.Len`, `FontRun.Len`, `ShapedGlyph.Index`).
- Drop: `MissingGlyphReceiver.Close` closes and drains the channel; `LineWrapperHandle.Release` returns the wrapper's character widths to the pool (idempotent; the embedded `*LineWrapper` is nil afterwards). `MissingGlyphReceiver.Recv(cx scheduler.Awaiter)` returns `scheduler.ErrClosed` when the channel is closed.
- Line wrapping and decorations: `LineWrapper` and `Boundary` live in `text_system_line_wrapper.go` (using `lineWrapperBreakIndices(text) iter.Seq[int]`, the go-text segmenter yielding 0, each break offset, and `len(text)`, matching ICU's `segment_str`); `DecorationRun`, `ShapedLine`, `ShapedLineCursor`, and `WrappedLine` live in `text_system_line.go`; `UnderlineStyle` and `StrikethroughStyle` live in `style.go`.
