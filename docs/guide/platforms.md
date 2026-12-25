# Platforms

`platform.Application()` picks the backend for the OS you build for. This page lists what each backend needs, how to choose between backends where there is a choice, and what is known not to work.

| OS | Windowing | Renderer | cgo | Status |
|---|---|---|---|---|
| Linux | Wayland or X11 | wgpu (Vulkan, or GL) | required | runs; the examples are checked by screenshot |
| macOS | AppKit | Metal | no | cross-compiled, hosted tests report failures, interactive checks pending |
| Windows | Win32 | Direct3D 11 + DirectComposition | no | full test suite and examples ran successfully on Windows 11 x64 (clipboard, Narrator spoken output, per-monitor DPI scaling, IME composition and toast banners unconfirmed) |
| Web | browser canvas | WebGPU, WebGL2 fallback | no | compiles; not checked in a browser yet |
| iOS | UIKit | Metal | required | compiles; not run on a simulator or device yet |

The unverified rows are tracked in [TECH_DEBT.md](../../TECH_DEBT.md#pending-real-os-tests). If you run gpui-go on one of these platforms, reports are welcome.

On any other `GOOS`, `platform.Application()` panics with "gpui: the current platform is not ported yet".

## Linux

### Build requirements

- Go 1.27.3 or newer.
- cgo and a C compiler. The renderer links wgpu-native statically through cgo, so `CGO_ENABLED=0` does not build.

### Runtime libraries

These are loaded at startup with `dlopen`, so they are needed on the machine that runs the program, not at build time:

| Library | Needed for |
|---|---|
| `libwayland-client.so.0`, `libwayland-cursor.so.0` | Wayland |
| `libxkbcommon.so.0` | keyboard handling |
| `libxkbcommon-x11.so.0`, `libxcb.so.1` | X11 |
| `libpipewire-0.3.so.0` | screen capture only |
| a Vulkan driver (or OpenGL) | rendering |

### Wayland or X11

At startup the Linux platform picks, in order:

1. Wayland, if `WAYLAND_DISPLAY` is set and not empty.
2. X11, if `DISPLAY` is set and not empty.
3. Headless (no windows), otherwise.

Setting `ZED_HEADLESS` to any value forces headless mode.

To force X11 on a Wayland session for one run, clear `WAYLAND_DISPLAY`:

```sh
WAYLAND_DISPLAY= go run ./examples/hello_world
```

To restrict the choice in code, use `platform.Linux` with the modes you allow, for example `platform.Linux(gpui.WindowingModesX11 | gpui.WindowingModesHeadless)`. `App.RequestWindowing` switches mode at runtime; [examples/toggle_headless](../../examples/toggle_headless/main.go) shows it.

Other environment variables:

- `ZED_DEVICE_ID` picks a GPU by device id when you have more than one.
- `GPUI_X11_SCALE_FACTOR` overrides the X11 scale factor.
- `XCURSOR_THEME`, `XCURSOR_SIZE` and `XCURSOR_PATH` set the cursor theme.

Wayland layer-shell surfaces (panels, overlays) are supported; see [examples/layer_shell](../../examples/layer_shell/main.go).

A window opened with `IsResizable` set to false gets equal minimum and maximum size hints, on Wayland and X11, so the user cannot resize it and tiling compositors such as Hyprland float it at its size. Zed's GPUI ignores `IsResizable` on Linux.

`window.Resize` returns before the size is applied: Wayland waits for the compositor's configure, X11 for ConfigureNotify, Windows for WM_SIZE. A layout that needs the new size should wait for it with `window.ResizeThen(size, cx, func(applied gpui.Size[gpui.Pixels], window *gpui.Window, cx *gpui.App) {...})`, which runs once the size changes (with the size the window manager allowed, which may differ) or after `gpui.ResizeTimeout` if nothing changes (D-RESIZEDONE).

### Renderer

Linux uses wgpu-native v29 through [oliverbestmann/webgpu](https://github.com/oliverbestmann/webgpu). Zed's GPUI targets wgpu 30. Where v29 lacks a feature (adapter enumeration, dual-source blending, transient attachments), gpui-go uses the fallback paths (limit L-WGPUVER). The renderer logs the adapter it picked at startup.

## macOS

- No cgo. The AppKit and Metal bindings go through [purego](https://github.com/ebitengine/purego), so `CGO_ENABLED=0` builds work, including cross-builds from Linux.
- Metal shaders are compiled from source when the app starts.
- Native views (`examples/native_view`, `examples/native_view_appkit_field`) are macOS only.
- Application menus from `cx.SetMenus` show in the macOS menu bar.

Status: cross-compilation, `go vet` and test builds pass. Hosted macOS tests [report failures](../../TECH_DEBT.md#ci-billing). Interactive checks on a Mac are pending.

## Windows

- No cgo. Win32, COM, Direct3D 11, DirectComposition and DirectWrite are called through `golang.org/x/sys/windows`.
- HLSL shaders are compiled when the app starts, with `D3DCompile` from `d3dcompiler_47.dll`.
- Set `GPUI_DISABLE_DIRECT_COMPOSITION=1` (or `true`) to render without DirectComposition.
- `platform.CurrentHeadlessRenderer` uses `DirectXHeadlessRenderer`, rendering offscreen with Direct3D 11 and falling back to WARP when hardware DXGI device creation fails.
- Importing `platform/windows` links upstream gpui's application manifest into your binary: per-monitor-v2 DPI awareness, common controls v6 and the segment heap. A binary holds only one manifest, so if you need your own, build with `-tags gpui_no_manifest` and copy those settings into it. Without per-monitor-v2 awareness Windows bitmap-scales the window on displays above 100%. To regenerate the `.syso` files, run `platform/windows/winmanifest/gen.sh` (needs `llvm-windres`).
- System notifications need `cx.SetAppIdentity(id, name)` at startup. Unpackaged apps get an AppUserModelID registered under `HKCU\Software\Classes\AppUserModelId\<id>` with a `DisplayName`, the same as upstream gpui. Nothing else is registered: no Start-menu shortcut and no COM activator. Whether Windows shows a banner for an app registered this way is unconfirmed (see TECH_DEBT WIN-REAL).

The full test suite and examples ran successfully on Windows 11 x64. The native checks covered dialogs and UIA caret and selection reporting. Clipboard, Narrator spoken output, per-monitor DPI scaling, IME composition and toast banners are unconfirmed (see [TECH_DEBT.md](../../TECH_DEBT.md#win-real)). Unit tests also run under Wine, where a few tests fail because Wine lacks some DirectWrite, UI Automation and WinRT functions (see [TECH_DEBT.md](../../TECH_DEBT.md#wine-test)).

## Web (GOOS=js)

Build the web gallery to WebAssembly:

```sh
GOOS=js GOARCH=wasm go build -o web/gpui-web-examples.wasm ./examples/web_hello_web
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
cp examples/web_hello_web/index.html examples/web_hello_web/gallery.js web/
```

`web/gpui-web-examples.wasm` serves the `/prime-sieve` and `/dynamic-fonts` gallery routes. To enable the five other links in [examples/web_hello_web/index.html](../../examples/web_hello_web/index.html), build each example into `web/` using its hyphenated module name:

```sh
GOOS=js GOARCH=wasm go build -o web/hello-world.wasm ./examples/hello_world
GOOS=js GOARCH=wasm go build -o web/text.wasm ./examples/text
GOOS=js GOARCH=wasm go build -o web/text-layout.wasm ./examples/text_layout
GOOS=js GOARCH=wasm go build -o web/text-wrapper.wasm ./examples/text_wrapper
GOOS=js GOARCH=wasm go build -o web/input.wasm ./examples/input
```

Serve `web/` over HTTP. Because the gallery uses path-based routes (`/prime-sieve`, `/dynamic-fonts`, etc.), configure your local web server to fall back to `index.html` for unknown paths.

Three things differ from desktop:

- `Application.Run` blocks on `GOOS=js` just like on desktop so standard apps stay alive for browser callbacks. `Application.RunEmbedded` returns `*ApplicationHandle` immediately, so embedders that use it must keep `main` alive (for example with `select {}`), as [examples/web_hello_web/main.go](../../examples/web_hello_web/main.go) does:

```go
func main() {
	platform.WebInit()
	name := ""
	if len(os.Args) > 1 {
		name = os.Args[1]
	}
	switch name {
	case "dynamic-fonts":
		RunDynamicFonts()
	default:
		runHelloWeb()
	}
	select {}
}
```

- The browser has no system fonts for GPUI to use. Load font files before you render text:

```go
//go:embed fonts/IBMPlexSans-Regular.ttf
var IBMPlexSansRegular []byte

func runHelloWeb() {
	runApplication(func(cx *gpui.App) {
		if err := cx.TextSystem().AddFonts([][]byte{IBMPlexSansRegular}); err != nil {
			js.Global().Get("console").Call("error", fmt.Sprintf("failed to load application fonts: %v", err))
			return
		}
	})
}
```

- There is one thread (limit L-WEBTHREADS). Background tasks run on the same thread as the UI, so long CPU work still blocks rendering. Split it into steps that yield.

The renderer uses WebGPU when the browser has it and falls back to WebGL2. `platform.ApplicationWithWebBackend` forces one or the other.

Status: compiles (`go vet` and `go test -c` with `GOOS=js`). Not yet checked in a browser.

## iOS

The iOS backend (UIKit + Metal) is ported but not yet run. Building needs macOS with Xcode, because the Go code is built as a C archive and linked into an app bundle. [examples/ios_ios/build-simulator.sh](../../examples/ios_ios/build-simulator.sh) builds the example for the simulator.

## Known limits

These differences from Zed's GPUI are accepted and will not be fixed in this port (full list in [PARITY.md section 5](../port/PARITY.md#5-deviations-and-limits)):

| Id | Limit |
|---|---|
| L-GLYPH | Linux glyph rasterization differs slightly in pixels from Zed's (different font rasterizer). |
| L-JPEG | JPEG decoding can produce slightly different pixel values. |
| L-SVGTEXT | Text and embedded images inside SVG files are not drawn. |
| L-WGPUVER | wgpu-native v29 instead of wgpu 30, with fallbacks for missing features. |
| L-WEBTHREADS | No multi-threaded web dispatcher. |

Other known issues are listed in [TECH_DEBT.md](../../TECH_DEBT.md). One you may hit: on Hyprland, `examples/window_positioning` sometimes aborts inside `wgpuSurfaceConfigure`.
