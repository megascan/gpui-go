//go:build linux

package wgpu

import (
	"image"
	"slices"
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/render/wgpu/internal/gpu"
)

func testDeviceAndQueue(t *testing.T, features gpu.Features) (gpu.Device, gpu.Queue) {
	t.Helper()
	instance := createInstance(gpu.InstanceDescriptor{Backends: gpu.BackendsAll})
	adapter, err := instance.RequestAdapter(&gpu.RequestAdapterOptions{
		PowerPreference: gpu.PowerPreferenceLowPower,
	})
	if err != nil || adapter == nil {
		t.Skipf("no GPU adapter: %v", err)
	}
	if !adapter.Features().Contains(features) {
		t.Skipf("adapter %q lacks features %#x", adapter.GetInfo().Name, uint64(features))
	}
	device, queue, err := adapter.RequestDevice(&gpu.DeviceDescriptor{
		Label:            "wgpu_atlas_test_device",
		RequiredFeatures: features,
		RequiredLimits:   gpu.DownlevelDefaults().UsingResolution(adapter.Limits()).UsingAlignment(adapter.Limits()),
	})
	if err != nil {
		t.Fatalf("failed to request device: %v", err)
	}
	return device, queue
}

func imageKey(id uint) gpui.AtlasKey {
	return gpui.AtlasKeyFromImage(gpui.RenderImageParams{ImageID: gpui.ImageID(id), FrameIndex: 0})
}

func insertTile(t *testing.T, atlas *WgpuAtlas, key gpui.AtlasKey, size gpui.Size[gpui.DevicePixels]) gpui.AtlasTile {
	t.Helper()
	byteCount := int(size.Width) * int(size.Height) * 4
	tile, ok, err := atlas.GetOrInsertWith(key, func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		return size, make([]byte, byteCount), true, nil
	})
	if err != nil {
		t.Fatalf("allocation should succeed: %v", err)
	}
	if !ok {
		t.Fatal("callback returns Some")
	}
	return tile
}

func TestWgpuAtlas_BeforeFrameSkipsUploadsForRemovedTexture(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)

	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)
	key := imageKey(1)
	size := gpui.Size[gpui.DevicePixels]{Width: 1, Height: 1}
	build := func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		return size, []byte{0, 0, 0, 255}, true, nil
	}

	if _, ok, err := atlas.GetOrInsertWith(key, build); err != nil || !ok {
		t.Fatalf("tile should be created: %v", err)
	}
	atlas.Remove(key)
	atlas.BeforeFrame()
}

func TestWgpuAtlas_RemoveDeallocatesTileSpaceForReuse(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)

	small := gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64}
	big := gpui.Size[gpui.DevicePixels]{Width: 700, Height: 700}

	keeperKey := imageKey(1)
	bigKeyA := imageKey(2)
	bigKeyB := imageKey(3)

	keeperTile := insertTile(t, atlas, keeperKey, small)
	tileA := insertTile(t, atlas, bigKeyA, big)
	if keeperTile.TextureID != tileA.TextureID {
		t.Fatalf("keeper %v and big tile %v should share a texture", keeperTile.TextureID, tileA.TextureID)
	}

	atlas.Remove(bigKeyA)
	tileB := insertTile(t, atlas, bigKeyB, big)
	if tileB.TextureID != keeperTile.TextureID {
		t.Fatalf("reinserted big tile %v should reuse texture %v", tileB.TextureID, keeperTile.TextureID)
	}
}

func TestWgpuAtlas_ReusedTextureIDHasNewGeneration(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)
	size := gpui.Size[gpui.DevicePixels]{Width: 700, Height: 700}

	firstKey := imageKey(1)
	firstTile := insertTile(t, atlas, firstKey, size)
	firstInfo, ok := atlas.GetTextureInfo(firstTile.TextureID)
	if !ok {
		t.Fatal("first texture should exist")
	}
	atlas.Remove(firstKey)
	if _, ok := atlas.GetTextureInfo(firstTile.TextureID); ok {
		t.Fatal("removed texture should be gone")
	}

	secondTile := insertTile(t, atlas, imageKey(2), size)
	secondInfo, ok := atlas.GetTextureInfo(secondTile.TextureID)
	if !ok {
		t.Fatal("second texture should exist")
	}

	if secondTile.TextureID != firstTile.TextureID {
		t.Fatalf("texture id %v should be reused, got %v", firstTile.TextureID, secondTile.TextureID)
	}
	if secondInfo.Generation == firstInfo.Generation {
		t.Fatalf("generation %d should change", firstInfo.Generation)
	}
}

func TestWgpuAtlas_SwizzleUploadDataPreservesBgraUploads(t *testing.T) {
	input := []byte{0x10, 0x20, 0x30, 0x40}
	var scratch []byte
	got := swizzleUploadData(&scratch, input, gpu.TextureFormatBgra8Unorm)
	if !slices.Equal(got, input) {
		t.Fatalf("got %x, want %x", got, input)
	}
	if scratch != nil {
		t.Fatalf("bgra upload allocated scratch buffer of len %d", len(scratch))
	}
}

func TestWgpuAtlas_SwizzleUploadDataConvertsBgraToRgba(t *testing.T) {
	input := []byte{0x10, 0x20, 0x30, 0x40, 0xAA, 0xBB, 0xCC, 0xDD}
	orig := slices.Clone(input)
	want := []byte{0x30, 0x20, 0x10, 0x40, 0xCC, 0xBB, 0xAA, 0xDD}
	var scratch []byte
	got := swizzleUploadData(&scratch, input, gpu.TextureFormatRgba8Unorm)
	if !slices.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}
	if !slices.Equal(input, orig) {
		t.Fatalf("input mutated: got %x, want %x", input, orig)
	}
	allocs := testing.AllocsPerRun(100, func() {
		_ = swizzleUploadData(&scratch, input, gpu.TextureFormatRgba8Unorm)
	})
	if allocs != 0 {
		t.Fatalf("steady-state rgba swizzle allocs = %v, want 0", allocs)
	}
}

func atlasTextureCounts(atlas *WgpuAtlas, kind gpui.AtlasTextureKind) (int, int) {
	atlas.mu.Lock()
	defer atlas.mu.Unlock()
	list := atlas.state.Backend.storage.index(kind)
	return len(list.Textures), len(list.FreeList)
}

func TestWgpuAtlas_OversizedInsertDoesNotKeepTexture(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)
	max := gpui.DevicePixels(device.Limits().MaxTextureDimension2D)

	insertTile(t, atlas, imageKey(1), gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16})
	beforeTextures, beforeFree := atlasTextureCounts(atlas, gpui.AtlasTextureKindPolychrome)

	for _, size := range []gpui.Size[gpui.DevicePixels]{{Width: max + 1, Height: 1}, {Width: 1, Height: max + 1}} {
		calls := 0
		_, _, err := atlas.GetOrInsertWith(imageKey(2), func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
			calls++
			return size, make([]byte, int(size.Width)*int(size.Height)*4), true, nil
		})
		if err == nil {
			t.Fatalf("oversized insert %v should fail", size)
		}
		if calls != 1 {
			t.Fatalf("build called %d times", calls)
		}
		textures, free := atlasTextureCounts(atlas, gpui.AtlasTextureKindPolychrome)
		if textures != beforeTextures || free != beforeFree {
			t.Fatalf("textures/free = %d/%d, want %d/%d", textures, free, beforeTextures, beforeFree)
		}
	}
}

func TestWgpuAtlas_ShortUploadDataIsRejected(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)
	size := gpui.Size[gpui.DevicePixels]{Width: 8, Height: 8}

	calls := 0
	build := func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		calls++
		return size, make([]byte, 8*8*4-1), true, nil
	}
	for range 2 {
		if _, _, err := atlas.GetOrInsertWith(imageKey(1), build); err == nil {
			t.Fatal("short upload data should fail")
		}
	}
	if calls != 2 {
		t.Fatalf("build called %d times, want 2 (failed tiles are not cached)", calls)
	}
	if textures, _ := atlasTextureCounts(atlas, gpui.AtlasTextureKindPolychrome); textures != 0 {
		t.Fatalf("%d textures allocated for rejected uploads", textures)
	}
	atlas.BeforeFrame()
}

func TestWgpuAtlas_Contains(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)
	key := imageKey(42)

	if atlas.Contains(key) {
		t.Fatal("atlas reports containing missing key")
	}
	insertTile(t, atlas, key, gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16})
	if !atlas.Contains(key) {
		t.Fatal("atlas does not report containing inserted key")
	}
	atlas.Remove(key)
	if atlas.Contains(key) {
		t.Fatal("atlas still reports containing removed key")
	}
}

func TestWgpuAtlas_UpdateInPlaceAndResize(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	atlas := NewWgpuAtlas(device, queue, gpu.TextureFormatBgra8Unorm)
	key := imageKey(10)
	sizeA := gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16}
	sizeB := gpui.Size[gpui.DevicePixels]{Width: 32, Height: 32}

	if ok, err := atlas.Update(key, sizeA, make([]byte, 16*16*4)); err != nil || ok {
		t.Fatalf("missing key update = %v, %v", ok, err)
	}

	tile1 := insertTile(t, atlas, key, sizeA)
	info1, ok := atlas.GetTextureInfo(tile1.TextureID)
	if !ok {
		t.Fatal("missing texture info after insert")
	}

	pixelsA := make([]byte, 16*16*4)
	for i := range pixelsA {
		pixelsA[i] = byte(i)
	}
	if ok, err := atlas.Update(key, sizeA, pixelsA); err != nil || !ok {
		t.Fatalf("same-size update failed: %v, %v", ok, err)
	}
	tile2, ok := atlas.GetTile(key)
	if !ok || tile2 != tile1 {
		t.Fatalf("same-size update tile = %v, want %v", tile2, tile1)
	}
	info2, ok := atlas.GetTextureInfo(tile2.TextureID)
	if !ok || info2.Generation != info1.Generation {
		t.Fatalf("same-size update changed texture generation: %d vs %d", info2.Generation, info1.Generation)
	}

	if _, err := atlas.Update(key, sizeA, make([]byte, 16*16*4-1)); err == nil {
		t.Fatal("short data update should fail")
	}
	if tileAfterErr, ok := atlas.GetTile(key); !ok || tileAfterErr != tile1 {
		t.Fatalf("failed update altered cached tile: %v", tileAfterErr)
	}

	if ok, err := atlas.Update(key, sizeB, make([]byte, 32*32*4)); err != nil || !ok {
		t.Fatalf("resize update failed: %v, %v", ok, err)
	}
	tile3, ok := atlas.GetTile(key)
	if !ok || tile3.Bounds.Size != sizeB || tile3.TileID == tile1.TileID {
		t.Fatalf("resized tile = %v, orig = %v", tile3, tile1)
	}
}

func TestWgpuAtlas_UpdateAllocs(t *testing.T) {
	device, queue := testDeviceAndQueue(t, 0)
	size := gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64}
	pixels := make([]byte, 64*64*4)

	for _, tc := range []struct {
		name   string
		format gpu.TextureFormat
	}{
		{"bgra8", gpu.TextureFormatBgra8Unorm},
		{"rgba8", gpu.TextureFormatRgba8Unorm},
	} {
		t.Run(tc.name, func(t *testing.T) {
			atlas := NewWgpuAtlas(device, queue, tc.format)
			key := imageKey(100)
			insertTile(t, atlas, key, size)
			if ok, err := atlas.Update(key, size, pixels); err != nil || !ok {
				t.Fatalf("warmup update failed: %v, %v", ok, err)
			}
			allocs := testing.AllocsPerRun(50, func() {
				ok, err := atlas.Update(key, size, pixels)
				if err != nil || !ok {
					t.Fatalf("update failed: %v, %v", ok, err)
				}
			})
			t.Logf("%s WgpuAtlas.Update allocs/op = %.2f", tc.name, allocs)
			if allocs != 0 {
				t.Fatalf("%s WgpuAtlas.Update allocated %.2f allocs/op, want 0", tc.name, allocs)
			}
		})
	}
}

func solidRenderImageFrame(w, h int, b, g, r, a byte) gpui.ImageFrame {
	pix := make([]byte, w*h*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i] = b
		pix[i+1] = g
		pix[i+2] = r
		pix[i+3] = a
	}
	return gpui.ImageFrame{
		Buffer: &image.RGBA{
			Pix:    pix,
			Stride: w * 4,
			Rect:   image.Rect(0, 0, w, h),
		},
	}
}

func TestWgpuHeadlessRenderer_UpdateImageInPlace(t *testing.T) {
	var renderer *WgpuHeadlessRenderer
	cx := gpui.HeadlessAppContextWithPlatform(gpui.NewNoopTextSystem(), gpui.NoAssets{}, func() (gpui.PlatformHeadlessRenderer, error) {
		r, err := NewWgpuHeadlessRenderer()
		if err != nil {
			return nil, err
		}
		renderer = r
		t.Cleanup(r.Destroy)
		return r, nil
	})
	defer cx.Close()

	renderImg := gpui.NewRenderImage([]gpui.ImageFrame{solidRenderImageFrame(64, 64, 0, 0, 255, 255)})
	window, err := cx.OpenWindow(gpui.NewSize(gpui.Px(64), gpui.Px(64)), func(_ *gpui.Window, cx *gpui.App) gpui.Entity[antialiasView] {
		return cx.New(func(*gpui.Context[antialiasView]) *antialiasView {
			return &antialiasView{root: func() gpui.IntoElement {
				return gpui.NewImg(gpui.ImageSourceFromRenderImage(renderImg)).SizeFull()
			}}
		})
	})
	if renderer == nil {
		t.Skipf("no GPU adapter: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	cx.RunUntilParked()

	shot1, err := cx.CaptureScreenshot(window.AnyWindowHandle)
	if err != nil {
		t.Fatal(err)
	}
	p1 := shot1.RGBAAt(32, 32)
	if p1.R < 240 || p1.G > 10 || p1.B > 10 || p1.A < 240 {
		t.Fatalf("initial pixel = %v, want red", p1)
	}

	atlas := renderer.SpriteAtlas().(*WgpuAtlas)
	key := gpui.AtlasKeyFromImage(gpui.RenderImageParams{ImageID: renderImg.ID, FrameIndex: 0})
	tile1, ok := atlas.GetTile(key)
	if !ok {
		t.Fatal("image tile missing from atlas")
	}
	info1, ok := atlas.GetTextureInfo(tile1.TextureID)
	if !ok {
		t.Fatal("texture info missing from atlas")
	}

	renderImg.SetFrame(0, solidRenderImageFrame(64, 64, 0, 255, 0, 255))
	if err := cx.UpdateWindow(window.AnyWindowHandle, func(_ gpui.AnyView, w *gpui.Window, _ *gpui.App) {
		if err := w.UpdateImage(renderImg); err != nil {
			t.Fatalf("UpdateImage: %v", err)
		}
		w.Refresh()
	}); err != nil {
		t.Fatal(err)
	}
	cx.RunUntilParked()

	shot2, err := cx.CaptureScreenshot(window.AnyWindowHandle)
	if err != nil {
		t.Fatal(err)
	}
	p2 := shot2.RGBAAt(32, 32)
	if p2.R > 10 || p2.G < 240 || p2.B > 10 || p2.A < 240 {
		t.Fatalf("updated pixel = %v, want green", p2)
	}

	tile2, ok := atlas.GetTile(key)
	if !ok || tile2 != tile1 {
		t.Fatalf("tile changed after in-place update: got %v, want %v", tile2, tile1)
	}
	info2, ok := atlas.GetTextureInfo(tile2.TextureID)
	if !ok || info2.Generation != info1.Generation {
		t.Fatalf("texture generation changed after in-place update: got %d, want %d", info2.Generation, info1.Generation)
	}
}

func TestWgpuHeadlessRenderer_DestroyClearsAtlas(t *testing.T) {
	renderer, err := NewWgpuHeadlessRenderer()
	if err != nil {
		t.Skipf("no GPU adapter: %v", err)
	}
	atlas := renderer.SpriteAtlas().(*WgpuAtlas)
	key := imageKey(999)
	tile := insertTile(t, atlas, key, gpui.Size[gpui.DevicePixels]{Width: 32, Height: 32})
	if _, ok := atlas.GetTile(key); !ok {
		t.Fatal("expected tile in atlas before Destroy")
	}
	if _, ok := atlas.GetTextureInfo(tile.TextureID); !ok {
		t.Fatal("expected texture info in atlas before Destroy")
	}
	renderer.Destroy()
	if _, ok := atlas.GetTile(key); ok {
		t.Fatal("tile remained in atlas after Destroy")
	}
	if _, ok := atlas.GetTextureInfo(tile.TextureID); ok {
		t.Fatal("texture remained in atlas after Destroy")
	}
}
