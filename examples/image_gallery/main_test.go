package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestImageGallery_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[ImageGallery]) *ImageGallery {
			return &ImageGallery{
				imageKey:   "",
				itemsCount: 0,
				totalCount: 0,
				imageCache: gpui.NewRetainAllImageCache(cx.App),
			}
		})
		defer view.Release()

		cx.SimulateResize(gpui.NewSize(gpui.Px(800.0), gpui.Px(600.0)))
		cx.RunUntilParked()

		if err := view.UpdateIn(cx, func(g *ImageGallery, window *gpui.Window, cx *gpui.Context[ImageGallery]) {
			g.onNextImage(&gpui.ClickEvent{}, window, cx)
		}); err != nil {
			t.Fatalf("onNextImage update failed: %v", err)
		}
		cx.RunUntilParked()

		if key := view.ReadWith(cx, func(g *ImageGallery, _ *gpui.App) string { return g.imageKey }); key == "" {
			t.Fatalf("expected imageKey to be populated after onNextImage")
		}

		cx.Update(func(window *gpui.Window, _ *gpui.App) {
			window.RemoveWindow()
		})
		cx.RunUntilParked()
	})
}
