//go:build js && wasm

package web

import (
	"syscall/js"
	"testing"
)

func TestSecurity_SEC018_OpenURLAllowlistAndNoopener(t *testing.T) {
	type openCall struct {
		url      string
		target   string
		features string
	}
	var calls []openCall
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		var c openCall
		if len(args) > 0 {
			c.url = args[0].String()
		}
		if len(args) > 1 {
			c.target = args[1].String()
		}
		if len(args) > 2 {
			c.features = args[2].String()
		}
		calls = append(calls, c)
		return js.Undefined()
	})
	defer fn.Release()

	win := js.Global().Get("Object").New()
	win.Set("open", fn)
	p := &WebPlatform{browserWindow: win}

	for _, blocked := range []string{
		"",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		"custom://evil",
		"http:-x",
		"https://example.invalid/\n",
	} {
		p.OpenURL(blocked)
	}
	if len(calls) != 0 {
		t.Fatalf("blocked URLs reached window.open: %+v", calls)
	}

	p.OpenURL("https://example.invalid/a")
	p.OpenURL("HTTP://example.invalid/b")
	p.OpenURL("mailto:a@example.invalid?to=a@example.invalid&attach=/etc/passwd&subject=hi")

	want := []openCall{
		{url: "https://example.invalid/a", target: "_blank", features: "noopener,noreferrer"},
		{url: "http://example.invalid/b", target: "_blank", features: "noopener,noreferrer"},
		{url: "mailto:a@example.invalid?to=a@example.invalid&subject=hi", target: "_blank", features: "noopener,noreferrer"},
	}
	if len(calls) != len(want) {
		t.Fatalf("got %d window.open calls (%+v), want %d", len(calls), calls, len(want))
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("call[%d] = %+v, want %+v", i, calls[i], want[i])
		}
	}
}

func TestSecurity_OpenURLAllowedCustomSchemes(t *testing.T) {
	type openCall struct {
		url      string
		target   string
		features string
	}
	var calls []openCall
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		var c openCall
		if len(args) > 0 {
			c.url = args[0].String()
		}
		if len(args) > 1 {
			c.target = args[1].String()
		}
		if len(args) > 2 {
			c.features = args[2].String()
		}
		calls = append(calls, c)
		return js.Undefined()
	})
	defer fn.Release()

	win := js.Global().Get("Object").New()
	win.Set("open", fn)
	p := &WebPlatform{browserWindow: win}

	input := []string{" ZED ", "file", "javascript", "data", "1bad"}
	p.SetAllowedURLSchemes(input)
	input[0] = "mutated"

	p.OpenURL("zed://file/tmp/a")
	p.OpenURL("other://blocked")
	p.OpenURL("file:///etc/passwd")
	p.OpenURL("javascript:alert(1)")

	want := []openCall{
		{url: "zed://file/tmp/a", target: "_blank", features: "noopener,noreferrer"},
	}
	if len(calls) != len(want) || calls[0] != want[0] {
		t.Fatalf("calls = %+v, want %+v", calls, want)
	}
}
