//go:build windows

package windows

import (
	"image"
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/d3d"
)

func newTestDirectXHeadlessRenderer(t *testing.T) *DirectXHeadlessRenderer {
	t.Helper()
	renderer, err := NewDirectXHeadlessRenderer()
	if err != nil {
		t.Fatalf("NewDirectXHeadlessRenderer: %v", err)
	}
	t.Cleanup(renderer.Destroy)
	return renderer
}

func headlessDeviceSize(width, height int32) gpui.Size[gpui.DevicePixels] {
	return gpui.Size[gpui.DevicePixels]{Width: gpui.DevicePixels(width), Height: gpui.DevicePixels(height)}
}

func headlessSolidQuad(x, y, width, height float32, color gpui.Hsla) gpui.Quad {
	bounds := gpui.Bounds[gpui.ScaledPixels]{
		Origin: gpui.Point[gpui.ScaledPixels]{X: gpui.ScaledPixels(x), Y: gpui.ScaledPixels(y)},
		Size:   gpui.Size[gpui.ScaledPixels]{Width: gpui.ScaledPixels(width), Height: gpui.ScaledPixels(height)},
	}
	return gpui.Quad{
		Order:       0,
		BorderStyle: gpui.BorderStyleSolid,
		Bounds:      bounds,
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: bounds},
		Background:  gpui.SolidBackground(color),
		BorderColor: color,
	}
}

func assertHeadlessPixel(t *testing.T, img *image.RGBA, x, y int, expected [4]uint8) {
	t.Helper()
	p := img.PixOffset(x, y)
	actual := [4]uint8(img.Pix[p : p+4])
	for i := range 4 {
		diff := int(actual[i]) - int(expected[i])
		if diff < -3 || diff > 3 {
			t.Fatalf("pixel (%d, %d) was %v, expected %v", x, y, actual, expected)
		}
	}
}

func assertHeadlessDimensions(t *testing.T, img *image.RGBA, width, height int) {
	t.Helper()
	if got := img.Bounds().Size(); got.X != width || got.Y != height {
		t.Fatalf("image dimensions were (%d, %d), expected (%d, %d)", got.X, got.Y, width, height)
	}
}

var (
	headlessRed   = [4]uint8{255, 0, 0, 255}
	headlessBlue  = [4]uint8{0, 0, 255, 255}
	headlessBlack = [4]uint8{0, 0, 0, 255}
)

func TestDirectXHeadlessRenderer_DrawsOneSolidQuad(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	var scene gpui.Scene
	scene.InsertPrimitive(headlessSolidQuad(4, 4, 8, 8, gpui.Blue()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(16, 16))
	if err != nil {
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 16, 16)
	for y := range 16 {
		for x := range 16 {
			expected := headlessBlack
			if x >= 4 && x < 12 && y >= 4 && y < 12 {
				expected = headlessBlue
			}
			assertHeadlessPixel(t, img, x, y, expected)
		}
	}
}

func TestDirectXHeadlessRenderer_DrawsQuadsWithDistinctColors(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	var scene gpui.Scene
	scene.InsertPrimitive(headlessSolidQuad(0, 0, 32, 32, gpui.Red()))
	scene.InsertPrimitive(headlessSolidQuad(32, 0, 32, 32, gpui.Blue()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(64, 32))
	if err != nil {
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 64, 32)
	assertHeadlessPixel(t, img, 8, 16, headlessRed)
	assertHeadlessPixel(t, img, 24, 16, headlessRed)
	assertHeadlessPixel(t, img, 40, 16, headlessBlue)
	assertHeadlessPixel(t, img, 56, 16, headlessBlue)
}

func TestDirectXHeadlessRenderer_CapturesEachRequestedSize(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	var scene gpui.Scene
	scene.InsertPrimitive(headlessSolidQuad(2, 2, 4, 3, gpui.Red()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(13, 7))
	if err != nil {
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 13, 7)
	assertHeadlessPixel(t, img, 0, 0, headlessBlack)
	assertHeadlessPixel(t, img, 3, 3, headlessRed)
	assertHeadlessPixel(t, img, 12, 6, headlessBlack)

	img, err = renderer.RenderSceneToImage(&scene, headlessDeviceSize(17, 9))
	if err != nil {
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 17, 9)
	assertHeadlessPixel(t, img, 3, 3, headlessRed)
	assertHeadlessPixel(t, img, 16, 8, headlessBlack)

	var empty gpui.Scene
	img, err = renderer.RenderSceneToImage(&empty, headlessDeviceSize(13, 7))
	if err != nil {
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 13, 7)
	for i := 0; i < len(img.Pix); i += 4 {
		if [4]uint8(img.Pix[i:i+4]) != headlessBlack {
			t.Fatalf("pixel %d was %v, expected %v", i/4, img.Pix[i:i+4], headlessBlack)
		}
	}
}

func TestDirectXHeadlessRenderer_ReusesTargetForSameSize(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	targetTexture := func() *d3d.ID3D11Texture2D {
		if renderer.renderer == nil || renderer.renderer.resources == nil {
			return nil
		}
		return renderer.renderer.resources.renderTarget
	}

	var scene gpui.Scene
	if err := renderer.RenderScene(&scene, headlessDeviceSize(16, 16)); err != nil {
		t.Fatal(err)
	}
	first := targetTexture()
	if first == nil {
		t.Fatal("expected a render target")
	}

	if err := renderer.RenderScene(&scene, headlessDeviceSize(16, 16)); err != nil {
		t.Fatal(err)
	}
	if targetTexture() != first {
		t.Fatal("render target was recreated for the same size")
	}

	if err := renderer.RenderScene(&scene, headlessDeviceSize(16, 17)); err != nil {
		t.Fatal(err)
	}
	if targetTexture() == first {
		t.Fatal("render target was not recreated for a new size")
	}
}

func TestDirectXHeadlessRenderer_RejectsInvalidSizes(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	tooLarge := int32(renderer.maxTextureDim) + 1

	var scene gpui.Scene
	for _, size := range []gpui.Size[gpui.DevicePixels]{
		headlessDeviceSize(0, 8),
		headlessDeviceSize(8, 0),
		headlessDeviceSize(-1, 8),
		headlessDeviceSize(tooLarge, 8),
	} {
		if err := renderer.RenderScene(&scene, size); err == nil {
			t.Fatalf("%v should be rejected", size)
		}
		if _, err := renderer.RenderSceneToImage(&scene, size); err == nil {
			t.Fatalf("%v should be rejected", size)
		}
	}

	img, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 4, 4)
}

func TestDirectXHeadlessRenderer_RenderSceneSmoke(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	if renderer.SpriteAtlas() == nil {
		t.Fatal("expected non-nil sprite atlas")
	}
	var scene gpui.Scene
	scene.InsertPrimitive(headlessSolidQuad(0, 0, 16, 16, gpui.Red()))
	scene.Finish()
	if err := renderer.RenderScene(&scene, headlessDeviceSize(32, 32)); err != nil {
		t.Fatal(err)
	}
	if renderer.stagingTexture != nil {
		t.Fatal("RenderScene should not allocate a staging texture")
	}
}

func TestDirectXHeadlessRenderer_ReusesStagingTextureForSameSize(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	var scene gpui.Scene
	if _, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(16, 16)); err != nil {
		t.Fatal(err)
	}
	first := renderer.stagingTexture
	if first == nil || renderer.stagingWidth != 16 || renderer.stagingHeight != 16 {
		t.Fatal("expected a 16x16 staging texture")
	}
	if _, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(16, 16)); err != nil {
		t.Fatal(err)
	}
	if renderer.stagingTexture != first {
		t.Fatal("staging texture was recreated for the same size")
	}
	if err := renderer.RenderScene(&scene, headlessDeviceSize(20, 16)); err != nil {
		t.Fatal(err)
	}
	if renderer.stagingTexture != nil {
		t.Fatal("staging texture was not released on size change")
	}
	if _, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(20, 16)); err != nil {
		t.Fatal(err)
	}
	if renderer.stagingTexture == nil || renderer.stagingWidth != 20 || renderer.stagingHeight != 16 {
		t.Fatal("staging texture was not recreated for a new size")
	}
}

func TestDirectXHeadlessRenderer_WarpFallback(t *testing.T) {
	devices, featureLevel, err := newWarpDirectXDevices()
	if err != nil {
		t.Skipf("no WARP device: %v", err)
	}
	defer devices.Release()
	if devices.Adapter != nil || devices.DxgiFactory != nil {
		t.Fatal("expected nil Adapter and DxgiFactory for WARP devices")
	}
	renderer, err := newDirectXHeadlessRendererWithDevices(devices, featureLevel)
	if err != nil {
		t.Fatalf("newDirectXHeadlessRendererWithDevices: %v", err)
	}
	var scene gpui.Scene
	scene.InsertPrimitive(headlessSolidQuad(2, 2, 4, 4, gpui.Red()))
	scene.Finish()
	img, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(8, 8))
	if err != nil {
		renderer.Destroy()
		t.Fatal(err)
	}
	assertHeadlessDimensions(t, img, 8, 8)
	assertHeadlessPixel(t, img, 0, 0, headlessBlack)
	assertHeadlessPixel(t, img, 3, 3, headlessRed)
	renderer.Destroy()
	renderer.Destroy()
	if err := renderer.RenderScene(&scene, headlessDeviceSize(8, 8)); err == nil {
		t.Fatal("expected error after Destroy")
	}
	if _, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(8, 8)); err == nil {
		t.Fatal("expected error after Destroy")
	}
}

func TestDirectXHeadlessRenderer_MultiBatchSpritesAndPaths(t *testing.T) {
	renderer := newTestDirectXHeadlessRenderer(t)
	atlas := renderer.SpriteAtlas()
	if atlas == nil {
		t.Fatal("expected non-nil atlas")
	}
	spriteKey := gpui.AtlasKeyFromGlyph(gpui.RenderGlyphParams{
		FontID:          1,
		GlyphID:         1,
		FontSize:        16,
		SubpixelVariant: gpui.PointOf[uint8]{},
		ScaleFactor:     1,
		IsEmoji:         false,
	})
	tileSize := gpui.Size[gpui.DevicePixels]{Width: 4, Height: 4}
	tile, ok, err := atlas.GetOrInsertWith(spriteKey, func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		bytes := make([]byte, 16)
		for i := range bytes {
			bytes[i] = 255
		}
		return tileSize, bytes, true, nil
	})
	if err != nil || !ok {
		t.Fatalf("GetOrInsertWith failed: ok=%v err=%v", ok, err)
	}

	var scene gpui.Scene
	scene.InsertPrimitive(headlessSolidQuad(0, 0, 16, 16, gpui.Red()))
	scene.InsertPrimitive(headlessSolidQuad(16, 0, 16, 16, gpui.Blue()))

	spriteBounds1 := gpui.Bounds[gpui.ScaledPixels]{
		Origin: gpui.Point[gpui.ScaledPixels]{X: 2, Y: 20},
		Size:   gpui.Size[gpui.ScaledPixels]{Width: 4, Height: 4},
	}
	spriteBounds2 := gpui.Bounds[gpui.ScaledPixels]{
		Origin: gpui.Point[gpui.ScaledPixels]{X: 10, Y: 20},
		Size:   gpui.Size[gpui.ScaledPixels]{Width: 4, Height: 4},
	}
	fullMask := gpui.ContentMask[gpui.ScaledPixels]{
		Bounds: gpui.Bounds[gpui.ScaledPixels]{
			Origin: gpui.Point[gpui.ScaledPixels]{X: 0, Y: 0},
			Size:   gpui.Size[gpui.ScaledPixels]{Width: 32, Height: 32},
		},
	}
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Animation:      gpui.SpriteAnimationIDNone,
		Tile:           tile,
		Bounds:         spriteBounds1,
		ContentMask:    fullMask,
		Color:          gpui.Blue(),
		Transformation: gpui.TransformationMatrixUnit(),
	})
	scene.InsertPrimitive(headlessSolidQuad(0, 16, 4, 4, gpui.Blue()))
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Animation:      gpui.SpriteAnimationIDNone,
		Tile:           tile,
		Bounds:         spriteBounds2,
		ContentMask:    fullMask,
		Color:          gpui.Red(),
		Transformation: gpui.TransformationMatrixUnit(),
	})

	pb := gpui.PathBuilderFill()
	pb.MoveTo(gpui.Point[gpui.Pixels]{X: 20, Y: 20})
	pb.LineTo(gpui.Point[gpui.Pixels]{X: 28, Y: 20})
	pb.LineTo(gpui.Point[gpui.Pixels]{X: 28, Y: 28})
	pb.LineTo(gpui.Point[gpui.Pixels]{X: 20, Y: 28})
	pb.Close()
	builtPath, err := pb.Build()
	if err != nil {
		t.Fatalf("build path: %v", err)
	}
	pathMask := gpui.ContentMask[gpui.Pixels]{
		Bounds: gpui.Bounds[gpui.Pixels]{
			Origin: gpui.Point[gpui.Pixels]{X: 0, Y: 0},
			Size:   gpui.Size[gpui.Pixels]{Width: 32, Height: 32},
		},
	}
	scene.InsertPrimitive(gpui.NewPaintedPath(builtPath, 1, pathMask, gpui.SolidBackground(gpui.Red())))
	scene.Finish()

	for frame := range 2 {
		img, err := renderer.RenderSceneToImage(&scene, headlessDeviceSize(32, 32))
		if err != nil {
			t.Fatalf("frame %d RenderSceneToImage: %v", frame, err)
		}
		assertHeadlessDimensions(t, img, 32, 32)
		assertHeadlessPixel(t, img, 8, 8, headlessRed)
		assertHeadlessPixel(t, img, 24, 8, headlessBlue)
		assertHeadlessPixel(t, img, 4, 22, headlessBlue)
		assertHeadlessPixel(t, img, 12, 22, headlessRed)
		assertHeadlessPixel(t, img, 24, 24, headlessRed)
	}
}
