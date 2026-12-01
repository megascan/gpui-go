package gpui

import (
	"image"
	"testing"

	"github.com/megascan/gpui-go/scheduler"
)

type evictImageAsset struct{}

func (evictImageAsset) Load(source int, _ *App) func(s *scheduler.Scope) scheduler.Result[*RenderImage] {
	return func(*scheduler.Scope) scheduler.Result[*RenderImage] {
		return scheduler.Result[*RenderImage]{Value: NewRenderImage([]ImageFrame{{Buffer: image.NewRGBA(image.Rect(0, 0, 1, 1))}})}
	}
}

type evictImageView struct{ offset int }

func (v *evictImageView) Render(window *Window, cx *Context[evictImageView]) IntoElement {
	for i := range maxAssetCacheEntries {
		window.UseAsset[evictImageAsset](v.offset+i, cx.App)
	}
	return NewDiv()
}

func TestAssetCache_EvictedRenderImageLeavesTheAtlas(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		app := tc.Cx()
		view, cx := app.AddWindowView(func(*Window, *Context[evictImageView]) *evictImageView { return &evictImageView{} })
		cx.RunUntilParked()
		var first *RenderImage
		cx.Update(func(window *Window, app *App) {
			result, ok := app.FetchAsset[evictImageAsset](0)
			if !ok || result.Value == nil {
				t.Fatal("first image did not load")
			}
			first = result.Value
			bytes, _ := first.AsBytes(0)
			_, _, err := window.spriteAtlas.GetOrInsertWith(AtlasKeyFromImage(RenderImageParams{ImageID: first.ID}), func() (Size[DevicePixels], []byte, bool, error) {
				return Size[DevicePixels]{Width: 1, Height: 1}, bytes, true, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !window.HasImageAtlasEntry(first) {
				t.Fatal("tile was not inserted")
			}
		})
		app.Update(func(cx *App) {
			view.Update(cx, func(v *evictImageView, cx *Context[evictImageView]) {
				v.offset = maxAssetCacheEntries
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		cx.Update(func(window *Window, app *App) {
			if app.HasAsset[evictImageAsset](0) {
				t.Fatal("scrolled-out image was not evicted")
			}
			if window.HasImageAtlasEntry(first) {
				t.Error("evicted image still holds its atlas tile")
			}
		})
		view.Release()
	})
}
