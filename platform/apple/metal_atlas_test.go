//go:build darwin

package apple

import (
	"bytes"
	"math"
	"runtime"
	"testing"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/apple/mtl"
)

func TestMetalAtlas_RemoveClearsStaleKeysFromTilesByKey(t *testing.T) {
	atlas := createAtlas(t)
	small := gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64}

	keyA := makeImageKey(1, 0)
	keyB := makeImageKey(2, 0)
	keyC := makeImageKey(3, 0)

	tileA := insertTile(t, atlas, keyA, small)
	tileB := insertTile(t, atlas, keyB, small)
	tileC := insertTile(t, atlas, keyC, small)

	if tileA.TextureID != tileB.TextureID || tileB.TextureID != tileC.TextureID {
		t.Fatalf("texture ids %v %v %v differ", tileA.TextureID, tileB.TextureID, tileC.TextureID)
	}

	atlas.Remove(keyA)
	atlas.Remove(keyB)
	atlas.Remove(keyC)

	tileA2 := insertTile(t, atlas, keyA, small)
	if tileA2.TextureID != tileA.TextureID {
		t.Fatalf("re-inserted texture id = %v, want %v", tileA2.TextureID, tileA.TextureID)
	}
	texture, ok := atlas.MetalTexture(tileA2.TextureID)
	if !ok {
		t.Fatal("metal_texture(tile_a2.texture_id) is None")
	}
	mtl.Release(texture)
}

func TestMetalAtlas_MetalTextureIsNoneAfterLastTileRemoved(t *testing.T) {
	atlas := createAtlas(t)
	key := makeImageKey(1, 0)
	tile := insertTile(t, atlas, key, gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64})
	texture, ok := atlas.MetalTexture(tile.TextureID)
	if !ok {
		t.Fatal("metal_texture is None before removal")
	}
	mtl.Release(texture)

	atlas.Remove(key)
	if _, ok := atlas.MetalTexture(tile.TextureID); ok {
		t.Fatal("metal_texture is Some after the last tile was removed")
	}
}

func TestMetalAtlas_RemoveDeallocatesTileSpaceForReuse(t *testing.T) {
	atlas := createAtlas(t)
	small := gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64}
	big := gpui.Size[gpui.DevicePixels]{Width: 700, Height: 700}

	keeperKey := makeImageKey(1, 0)
	bigKeyA := makeImageKey(2, 0)
	bigKeyB := makeImageKey(3, 0)

	keeperTile := insertTile(t, atlas, keeperKey, small)
	tileA := insertTile(t, atlas, bigKeyA, big)
	if keeperTile.TextureID != tileA.TextureID {
		t.Fatalf("big tile texture = %v, want %v", tileA.TextureID, keeperTile.TextureID)
	}

	atlas.Remove(bigKeyA)
	tileB := insertTile(t, atlas, bigKeyB, big)
	if tileB.TextureID != keeperTile.TextureID {
		t.Fatalf("reused tile texture = %v, want %v", tileB.TextureID, keeperTile.TextureID)
	}
}

func TestMetalAtlas_RemoveNonexistentKeyIsNoop(t *testing.T) {
	atlas := createAtlas(t)
	atlas.Remove(makeImageKey(999, 0))
}

func TestMetalAtlas_InvalidUploadDoesNotAllocate(t *testing.T) {
	atlas := createAtlas(t)
	atlas.mu.Lock()
	defer atlas.mu.Unlock()
	state := atlas.state
	for _, outer := range []struct {
		kind       gpui.AtlasTextureKind
		shortBytes []byte
		shortError string
	}{
		{gpui.AtlasTextureKindMonochrome, []byte{}, "atlas upload byte length is 0, expected at least 1"},
		{gpui.AtlasTextureKindPolychrome, []byte{0}, "atlas upload byte length is 1, expected at least 4"},
	} {
		for _, inner := range []struct {
			width, height int32
			bytes         []byte
			expectedError string
		}{
			{1, 1, outer.shortBytes, outer.shortError},
			{0, 1, []byte{}, "atlas dimensions must be positive"},
			{1, 0, []byte{}, "atlas dimensions must be positive"},
			{math.MinInt32, 1, []byte{}, "atlas dimensions must be positive"},
			{1, math.MinInt32, []byte{}, "atlas dimensions must be positive"},
		} {
			_, err := state.Backend.Insert(outer.kind, gpui.Size[gpui.DevicePixels]{
				Width:  gpui.DevicePixels(inner.width),
				Height: gpui.DevicePixels(inner.height),
			}, inner.bytes)
			if err == nil || err.Error() != inner.expectedError {
				t.Fatalf("insert(%v, %dx%d) error = %v, want %q", outer.kind, inner.width, inner.height, err, inner.expectedError)
			}
			for _, textures := range []*gpui.AtlasTextureList[*metalAtlasTexture]{
				&state.Backend.monochromeTextures,
				&state.Backend.polychromeTextures,
			} {
				if len(textures.Textures) != 0 || len(textures.FreeList) != 0 {
					t.Fatalf("(textures, free_list) = (%d, %d), want (0, 0)", len(textures.Textures), len(textures.FreeList))
				}
			}
		}
	}
}

func TestMetalAtlas_TextureUploadPreservesPixelLayout(t *testing.T) {
	atlas := createAtlas(t)
	atlas.mu.Lock()
	defer atlas.mu.Unlock()
	state := atlas.state
	for _, c := range []struct {
		kind          gpui.AtlasTextureKind
		bytesPerPixel int
	}{
		{gpui.AtlasTextureKindMonochrome, 1},
		{gpui.AtlasTextureKindPolychrome, 4},
	} {
		texture, err := state.Backend.pushTexture(gpui.Size[gpui.DevicePixels]{Width: 8, Height: 8}, c.kind)
		if err != nil {
			t.Fatal(err)
		}
		upload, err := newAtlasUpload(c.kind, gpui.Size[gpui.DevicePixels]{Width: 8, Height: 8}, make([]byte, 8*8*c.bytesPerPixel))
		if err != nil {
			t.Fatal(err)
		}
		if err := texture.upload(gpui.Point[gpui.DevicePixels]{}, &upload); err != nil {
			t.Fatal(err)
		}
		pixels := make([]byte, 3*2*c.bytesPerPixel)
		for i := range pixels {
			pixels[i] = byte(i + 1)
		}
		upload, err = newAtlasUpload(c.kind, gpui.Size[gpui.DevicePixels]{Width: 3, Height: 2}, pixels)
		if err != nil {
			t.Fatal(err)
		}
		if err := texture.upload(gpui.Point[gpui.DevicePixels]{X: 2, Y: 3}, &upload); err != nil {
			t.Fatal(err)
		}
		actual := make([]byte, 8*8*c.bytesPerPixel)
		texture.metalTexture.GetBytes(unsafe.Pointer(&actual[0]), uint(8*c.bytesPerPixel), mtl.Region{
			Origin: mtl.Origin{X: 0, Y: 0, Z: 0},
			Size:   mtl.Size{Width: 8, Height: 8, Depth: 1},
		}, 0)
		expected := make([]byte, len(actual))
		for row := range 2 {
			start := ((row+3)*8 + 2) * c.bytesPerPixel
			source := row * 3 * c.bytesPerPixel
			copy(expected[start:start+3*c.bytesPerPixel], pixels[source:source+3*c.bytesPerPixel])
		}
		if !bytes.Equal(actual, expected) {
			t.Fatalf("kind %v pixels = %v, want %v", c.kind, actual, expected)
		}
	}
}

func createAtlas(t *testing.T) *MetalAtlas {
	t.Helper()
	if err := mtl.Load(); err != nil {
		t.Skipf("Metal unavailable: %v", err)
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		t.Skip("no Metal device")
	}
	defer mtl.Release(device)
	supportsSharedStorage := runtime.GOOS == "ios" || device.SupportsFamily(mtl.GPUFamilyApple1)
	atlas := NewMetalAtlas(device, supportsSharedStorage)
	t.Cleanup(atlas.Release)
	return atlas
}

func makeImageKey(imageID uint, frameIndex int) gpui.AtlasKey {
	return gpui.AtlasKeyFromImage(gpui.RenderImageParams{
		ImageID:    gpui.ImageID(imageID),
		FrameIndex: frameIndex,
	})
}

func insertTile(t *testing.T, atlas *MetalAtlas, key gpui.AtlasKey, size gpui.Size[gpui.DevicePixels]) gpui.AtlasTile {
	t.Helper()
	tile, ok, err := atlas.GetOrInsertWith(key, func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		byteCount := int(size.Width) * int(size.Height) * 4
		return size, make([]byte, byteCount), true, nil
	})
	if err != nil {
		t.Fatalf("inserting atlas tile: %v", err)
	}
	if !ok {
		t.Fatal("retrieving inserted atlas tile")
	}
	return tile
}

func TestMetalAtlas_Contains(t *testing.T) {
	atlas := createAtlas(t)
	key := makeImageKey(42, 0)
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

func TestMetalAtlas_UpdateInPlaceAndResize(t *testing.T) {
	if err := mtl.Load(); err != nil {
		t.Skipf("Metal unavailable: %v", err)
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		t.Skip("no Metal device")
	}
	defer mtl.Release(device)
	queue := device.NewCommandQueue()
	if queue == 0 {
		t.Fatal("failed to create Metal command queue")
	}
	defer mtl.Release(queue)
	supportsSharedStorage := runtime.GOOS == "ios" || device.SupportsFamily(mtl.GPUFamilyApple1)

	for _, tc := range []struct {
		name  string
		queue mtl.CommandQueue
	}{
		{"replace_region", 0},
		{"blit_queue", queue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			atlas := NewMetalAtlasWithQueue(device, tc.queue, supportsSharedStorage)
			defer atlas.Release()

			key := makeImageKey(10, 0)
			sizeA := gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16}
			sizeB := gpui.Size[gpui.DevicePixels]{Width: 32, Height: 32}

			if ok, err := atlas.Update(key, sizeA, make([]byte, 16*16*4)); err != nil || ok {
				t.Fatalf("missing key update = %v, %v", ok, err)
			}

			tile1 := insertTile(t, atlas, key, sizeA)
			pixelsA := make([]byte, 16*16*4)
			for i := range pixelsA {
				pixelsA[i] = byte(i + 1)
			}
			if ok, err := atlas.Update(key, sizeA, pixelsA); err != nil || !ok {
				t.Fatalf("same-size update failed: %v, %v", ok, err)
			}
			tile2, ok := atlas.GetTile(key)
			if !ok || tile2 != tile1 {
				t.Fatalf("same-size update tile = %v, want %v", tile2, tile1)
			}

			if _, err := atlas.Update(key, sizeA, make([]byte, 16*16*4-1)); err == nil {
				t.Fatal("short data update should fail")
			}

			if ok, err := atlas.Update(key, sizeB, make([]byte, 32*32*4)); err != nil || !ok {
				t.Fatalf("resize update failed: %v, %v", ok, err)
			}
			tile3, ok := atlas.GetTile(key)
			if !ok || tile3.Bounds.Size != sizeB || tile3.TileID == tile1.TileID {
				t.Fatalf("resized tile = %v, orig = %v", tile3, tile1)
			}
		})
	}
}

func TestMetalAtlas_ManagedStorageUpdateCoherency(t *testing.T) {
	if runtime.GOOS == "ios" {
		t.Skip("MTLStorageModeManaged is unavailable on iOS")
	}
	if err := mtl.Load(); err != nil {
		t.Skipf("Metal unavailable: %v", err)
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		t.Skip("no Metal device")
	}
	defer mtl.Release(device)
	queue := device.NewCommandQueue()
	if queue == 0 {
		t.Fatal("failed to create Metal command queue")
	}
	defer mtl.Release(queue)

	atlas := NewMetalAtlasWithQueue(device, queue, false)
	defer atlas.Release()

	size := gpui.Size[gpui.DevicePixels]{Width: 8, Height: 8}
	byteCount := int(size.Width) * int(size.Height) * 4

	key1 := makeImageKey(101, 0)
	initial1 := make([]byte, byteCount)
	for i := range initial1 {
		initial1[i] = 0x11
	}
	tile1, ok, err := atlas.GetOrInsertWith(key1, func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		return size, initial1, true, nil
	})
	if err != nil || !ok {
		t.Fatalf("insert key1 = (%v, %v, %v)", tile1, ok, err)
	}

	updated1 := make([]byte, byteCount)
	for i := range updated1 {
		updated1[i] = byte(i + 1)
	}
	if ok, err := atlas.Update(key1, size, updated1); err != nil || !ok {
		t.Fatalf("in-place update key1 = (%v, %v)", ok, err)
	}
	tile1After, ok := atlas.GetTile(key1)
	if !ok || tile1After != tile1 {
		t.Fatalf("updated key1 tile = %v, want %v", tile1After, tile1)
	}

	key2 := makeImageKey(102, 0)
	pixels2 := make([]byte, byteCount)
	for i := range pixels2 {
		pixels2[i] = byte(0xA0 + i)
	}
	tile2, ok, err := atlas.GetOrInsertWith(key2, func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		return size, pixels2, true, nil
	})
	if err != nil || !ok {
		t.Fatalf("insert key2 = (%v, %v, %v)", tile2, ok, err)
	}
	if tile2.TextureID != tile1.TextureID {
		t.Fatalf("tile2 texture id = %v, want %v", tile2.TextureID, tile1.TextureID)
	}

	texture, ok := atlas.MetalTexture(tile1.TextureID)
	if !ok {
		t.Fatal("MetalTexture returned false for live atlas texture")
	}
	defer mtl.Release(texture)

	readRegion := func(tile gpui.AtlasTile) []byte {
		out := make([]byte, int(tile.Bounds.Size.Width)*int(tile.Bounds.Size.Height)*4)
		texture.GetBytes(unsafe.Pointer(&out[0]), uint(tile.Bounds.Size.Width)*4, mtl.Region{
			Origin: mtl.Origin{X: uint(tile.Bounds.Origin.X), Y: uint(tile.Bounds.Origin.Y), Z: 0},
			Size:   mtl.Size{Width: uint(tile.Bounds.Size.Width), Height: uint(tile.Bounds.Size.Height), Depth: 1},
		}, 0)
		return out
	}

	if got := readRegion(tile1); !bytes.Equal(got, updated1) {
		t.Fatalf("tile1 pixels mismatch after managed update")
	}
	if got := readRegion(tile2); !bytes.Equal(got, pixels2) {
		t.Fatalf("tile2 pixels mismatch after second insert")
	}
}

func TestMetalAtlas_CachedTextureSizeMatchesMetalTexture(t *testing.T) {
	atlas := createAtlas(t)
	key := makeImageKey(77, 0)
	tile := insertTile(t, atlas, key, gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64})

	texture, size, ok := atlas.metalTextureWithSize(tile.TextureID)
	if !ok {
		t.Fatal("metalTextureWithSize returned false for live texture")
	}
	defer mtl.Release(texture)

	wantWidth := gpui.DevicePixels(int32(texture.Width()))
	wantHeight := gpui.DevicePixels(int32(texture.Height()))
	if size.Width != wantWidth || size.Height != wantHeight {
		t.Fatalf("cached texture size = %v, want %dx%d", size, wantWidth, wantHeight)
	}

	atlas.Remove(key)
	if _, _, ok := atlas.metalTextureWithSize(tile.TextureID); ok {
		t.Fatal("metalTextureWithSize returned true after last tile removed")
	}
}
