package gpui_test

import (
	"slices"
	"testing"

	gpui "github.com/megascan/gpui-go"
)

type runnableTestPlatform struct {
	*gpui.TestPlatform
	lastSetSchemes []string
}

func (p *runnableTestPlatform) Run(onFinishLaunching func()) {
	onFinishLaunching()
}

func (p *runnableTestPlatform) SetAllowedURLSchemes(schemes []string) {
	p.lastSetSchemes = slices.Clone(schemes)
	p.TestPlatform.SetAllowedURLSchemes(schemes)
}

func TestAllowedURLSchemes_ApplicationBuilder(t *testing.T) {
	dispatcher := gpui.NewTestDispatcher(0)
	base := gpui.NewTestPlatform(gpui.NewBackgroundExecutor(dispatcher), gpui.NewForegroundExecutor(dispatcher))
	platform := &runnableTestPlatform{TestPlatform: base}

	input := []string{" ZED ", "My-App", "file", "javascript", "1invalid"}
	ran := false
	gpui.ApplicationWithPlatform(platform).
		WithAllowedURLSchemes(input...).
		Run(func(cx *gpui.App) {
			ran = true
			input[0] = "mutated"
			cx.OpenURL("zed://file/tmp/a")
			cx.SetAllowedURLSchemes("slack")
			cx.OpenURL("slack://channel/1")
		})
	if !ran {
		t.Fatal("Application.Run did not invoke onFinishLaunching")
	}
	if !slices.Equal(platform.lastSetSchemes, []string{"slack"}) {
		t.Fatalf("lastSetSchemes = %q, want [slack]", platform.lastSetSchemes)
	}
}

func TestAllowedURLSchemes_TestAppAndTestPlatform(t *testing.T) {
	app := gpui.NewTestApp()
	defer app.Close()

	app.Update(func(cx *gpui.App) {
		cx.OpenURL("zed://file/tmp/blocked-by-default")
	})
	if got, ok := app.OpenedURL(); ok {
		t.Fatalf("unconfigured custom scheme opened by default: %q", got)
	}

	input := []string{" ZED ", "My-App", "file", "javascript", "data", "vbscript", "smb", "1invalid"}
	app.Update(func(cx *gpui.App) {
		cx.SetAllowedURLSchemes(input...)
		input[0] = "mutated"
		cx.OpenURL("zed://file/tmp/a")
	})
	if got, ok := app.OpenedURL(); !ok || got != "zed://file/tmp/a" {
		t.Fatalf("OpenedURL after zed:// = %q, %v; want zed://file/tmp/a, true", got, ok)
	}

	app.Update(func(cx *gpui.App) {
		cx.OpenURL("slack://open")
		cx.OpenURL("file:///etc/passwd")
		cx.OpenURL("javascript:alert(1)")
		cx.OpenURL("smb://127.0.0.1/share")
	})
	if got, ok := app.OpenedURL(); !ok || got != "zed://file/tmp/a" {
		t.Fatalf("blocked URL overwrote OpenedURL: %q, %v", got, ok)
	}

	app.Update(func(cx *gpui.App) {
		cx.SetAllowedURLSchemes("slack")
		cx.OpenURL("slack://channel/1")
	})
	if got, ok := app.OpenedURL(); !ok || got != "slack://channel/1" {
		t.Fatalf("OpenedURL after SetAllowedURLSchemes(slack) = %q, %v; want slack://channel/1, true", got, ok)
	}

	app.Update(func(cx *gpui.App) {
		cx.OpenURL("zed://file/tmp/b")
	})
	if got, ok := app.OpenedURL(); !ok || got != "slack://channel/1" {
		t.Fatalf("replaced scheme still allowed: %q, %v", got, ok)
	}

	app.Update(func(cx *gpui.App) {
		cx.OpenURL("https://example.invalid/ok")
	})
	if got, ok := app.OpenedURL(); !ok || got != "https://example.invalid/ok" {
		t.Fatalf("default https scheme failed: %q, %v", got, ok)
	}
}

func TestAllowedURLSchemes_VisualTestPlatform(t *testing.T) {
	dispatcher := gpui.NewTestDispatcher(0)
	base := gpui.NewTestPlatform(gpui.NewBackgroundExecutor(dispatcher), gpui.NewForegroundExecutor(dispatcher))
	inner := &runnableTestPlatform{TestPlatform: base}
	visual := gpui.NewVisualTestPlatform(inner, 0)

	input := []string{" ZED ", "smb", "bad:"}
	visual.SetAllowedURLSchemes(input)
	input[0] = "mutated"

	if !slices.Equal(inner.lastSetSchemes, []string{"zed"}) {
		t.Fatalf("inner.lastSetSchemes = %q, want [zed]", inner.lastSetSchemes)
	}

	visual.OpenURL("zed://workspace/demo")
	visual.OpenURL("other://blocked")
}
