//go:build js && wasm

package main

import (
	_ "embed"
	"fmt"
	"os"
	"strings"
	"syscall/js"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/platform"
	"github.com/megascan/gpui-go/platform/web"
)

//go:embed fonts/IBMPlexSans-Regular.ttf
var IBMPlexSansRegular []byte

var application *gpui.ApplicationHandle

func RequestedBackend() web.WebBackendPreference {
	search := js.Global().Get("location").Get("search").String()
	for _, parameter := range strings.Split(strings.TrimLeft(search, "?"), "&") {
		switch parameter {
		case "backend=webgpu":
			return web.WebBackendPreferenceWebGpu
		case "backend=webgl":
			return web.WebBackendPreferenceWebGl
		}
	}
	return web.WebBackendPreferenceAuto
}

func runApplication(onFinishLaunching func(cx *gpui.App)) {
	application = platform.ApplicationWithWebBackend(RequestedBackend()).RunEmbedded(onFinishLaunching)
}

func runHelloWeb() {
	runApplication(func(cx *gpui.App) {
		if err := cx.TextSystem().AddFonts([][]byte{IBMPlexSansRegular}); err != nil {
			js.Global().Get("console").Call("error", fmt.Sprintf("failed to load application fonts: %v", err))
			return
		}
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(640), gpui.Px(560)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		if _, err := cx.OpenWindow(options, func(_ *gpui.Window, cx *gpui.App) gpui.Entity[HelloWeb] {
			return cx.New(NewHelloWeb)
		}); err != nil {
			panic(fmt.Sprintf("failed to open window: %v", err))
		}
		cx.Activate(true)
	})
}

func main() {
	platform.WebInit()
	name := ""
	if len(os.Args) > 1 {
		name = os.Args[1]
	}
	switch name {
	case "dynamic-fonts":
		RunDynamicFonts()
	case "font-fallback-test":
		registerFontFallbackTest()
	case "queue-test":
		registerQueueTest()
	case "http-client-test":
		registerHTTPClientTest()
	default:
		runHelloWeb()
	}
	select {}
}
