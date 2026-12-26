//go:build darwin

package apple

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/apple/cf"
	"github.com/megascan/gpui-go/internal/apple/mtl"
	"github.com/megascan/gpui-go/internal/apple/objc"
)

func skipWithoutMetal(t *testing.T) {
	t.Helper()
	if err := mtl.Load(); err != nil {
		t.Skipf("Metal unavailable: %v", err)
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		t.Skip("no Metal device")
	}
	mtl.Release(device)
}

func TestMetalRenderer_RenderToImageRejectsZeroSizedLayer(t *testing.T) {
	skipWithoutMetal(t)
	objc.AutoreleasePool(func() {
		renderer, err := NewMetalRenderer(NewInstanceBufferPool(), false, false)
		if err != nil {
			t.Fatal(err)
		}
		defer renderer.Destroy()
		for _, s := range [][2]int32{{0, 0}, {0, 64}, {64, 0}} {
			renderer.UpdateDrawableSize(gpui.Size[gpui.DevicePixels]{Width: gpui.DevicePixels(s[0]), Height: gpui.DevicePixels(s[1])})
			if _, err := renderer.RenderToImage(new(gpui.Scene)); err == nil {
				t.Errorf("RenderToImage with drawable size %v succeeded", s)
			}
		}
	})
}

func TestMetalRenderer_DisplayLinkModeConsumesAndClearsDrawables(t *testing.T) {
	skipWithoutMetal(t)
	objc.AutoreleasePool(func() {
		renderer, err := NewMetalRenderer(NewInstanceBufferPool(), false, false)
		if err != nil {
			t.Fatal(err)
		}
		defer renderer.Destroy()
		renderer.UpdateDrawableSize(gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64})
		layer, ok := renderer.Layer()
		if !ok {
			t.Fatal("window renderer must supply a drawable")
		}
		next, ok := layer.NextDrawable()
		if !ok {
			t.Fatal("window renderer must supply a drawable")
		}
		drawable := mtl.Retain(next)
		defer mtl.Release(drawable)

		renderer.SetDisplayLinkAttached(true)
		if m := renderer.displayLinkMode; !m.attached || m.drawable != 0 {
			t.Fatalf("display link mode = %+v, want attached without drawable", m)
		}
		if old := renderer.SetFrameDrawable(mtl.Retain(drawable)); old != 0 {
			t.Fatal("SetFrameDrawable replaced a drawable")
		}
		if m := renderer.displayLinkMode; !m.attached || m.drawable == 0 {
			t.Fatalf("display link mode = %+v, want attached with drawable", m)
		}
		renderer.Draw(new(gpui.Scene))
		if m := renderer.displayLinkMode; !m.attached || m.drawable != 0 {
			t.Fatalf("display link mode = %+v, want attached without drawable", m)
		}
		if old := renderer.SetFrameDrawable(mtl.Retain(drawable)); old != 0 {
			t.Fatal("a frame that drew must consume its drawable")
		}
		old := renderer.SetFrameDrawable(0)
		if old == 0 {
			t.Fatal("a frame that did not draw must hand its drawable back")
		}
		mtl.Release(old)

		renderer.SetFrameDrawable(mtl.Retain(drawable))
		renderer.SetDisplayLinkAttached(false)
		if m := renderer.displayLinkMode; m.attached || m.drawable != 0 {
			t.Fatalf("display link mode = %+v, want detached", m)
		}
	})
}

var (
	cvPixelBufferCreate                  func(allocator uintptr, width, height uint, pixelFormatType uint32, attributes uintptr, out *uintptr) int32
	cvPixelBufferLockBaseAddress         func(pixelBuffer uintptr, flags uint64) int32
	cvPixelBufferUnlockBaseAddress       func(pixelBuffer uintptr, flags uint64) int32
	cvPixelBufferGetBaseAddressOfPlane   func(pixelBuffer uintptr, plane uint) unsafe.Pointer
	cvPixelBufferGetBytesPerRowOfPlane   func(pixelBuffer uintptr, plane uint) uint
	kCVPixelBufferIOSurfacePropertiesKey cf.TypeRef
)

func loadCoreVideoTestFuncs(t *testing.T) {
	t.Helper()
	if err := loadCoreVideo(); err != nil {
		t.Skipf("CoreVideo unavailable: %v", err)
	}
	purego.RegisterLibFunc(&cvPixelBufferCreate, coreVideoLib, "CVPixelBufferCreate")
	purego.RegisterLibFunc(&cvPixelBufferLockBaseAddress, coreVideoLib, "CVPixelBufferLockBaseAddress")
	purego.RegisterLibFunc(&cvPixelBufferUnlockBaseAddress, coreVideoLib, "CVPixelBufferUnlockBaseAddress")
	purego.RegisterLibFunc(&cvPixelBufferGetBaseAddressOfPlane, coreVideoLib, "CVPixelBufferGetBaseAddressOfPlane")
	purego.RegisterLibFunc(&cvPixelBufferGetBytesPerRowOfPlane, coreVideoLib, "CVPixelBufferGetBytesPerRowOfPlane")
	key, err := cf.Constant(coreVideoLib, "kCVPixelBufferIOSurfacePropertiesKey")
	if err != nil {
		t.Fatal(err)
	}
	kCVPixelBufferIOSurfacePropertiesKey = key
}

func TestMetalRenderer_RenderCoreVideoSurface(t *testing.T) {
	skipWithoutMetal(t)
	loadCoreVideoTestFuncs(t)
	objc.AutoreleasePool(func() {
		empty := cf.DictionaryCreate(nil, nil)
		attributes := cf.DictionaryCreate([]cf.TypeRef{kCVPixelBufferIOSurfacePropertiesKey}, []cf.TypeRef{empty.TypeRef()})
		empty.Release()
		var imageBuffer uintptr
		status := cvPixelBufferCreate(0, 16, 16, kCVPixelFormatType_420YpCbCr8BiPlanarFullRange, uintptr(attributes.Ref()), &imageBuffer)
		attributes.Release()
		if status != kCVReturnSuccess || imageBuffer == 0 {
			t.Fatalf("CVPixelBufferCreate status %d", status)
		}
		defer cf.Release(cf.TypeRef(imageBuffer))
		if s := cvPixelBufferLockBaseAddress(imageBuffer, 0); s != kCVReturnSuccess {
			t.Fatalf("CVPixelBufferLockBaseAddress status %d", s)
		}
		for plane := uint(0); plane < 2; plane++ {
			base := cvPixelBufferGetBaseAddressOfPlane(imageBuffer, plane)
			length := cvPixelBufferGetBytesPerRowOfPlane(imageBuffer, plane) * cvPixelBufferGetHeightOfPlane(imageBuffer, plane)
			planeBytes := unsafe.Slice((*byte)(base), length)
			for i := range planeBytes {
				planeBytes[i] = 128
			}
		}
		if s := cvPixelBufferUnlockBaseAddress(imageBuffer, 0); s != kCVReturnSuccess {
			t.Fatalf("CVPixelBufferUnlockBaseAddress status %d", s)
		}

		bounds := gpui.Bounds[gpui.ScaledPixels]{
			Size: gpui.Size[gpui.ScaledPixels]{Width: 16, Height: 16},
		}
		scene := new(gpui.Scene)
		scene.InsertPrimitive(gpui.PaintSurface{
			Order:       0,
			Bounds:      bounds,
			ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: bounds},
			ImageBuffer: imageBuffer,
		})
		scene.Finish()

		renderer, err := NewMetalRendererHeadless(NewInstanceBufferPool())
		if err != nil {
			t.Fatal(err)
		}
		size := gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16}
		img, err := renderer.RenderSceneToImage(scene, size)
		if err != nil {
			t.Fatal(err)
		}
		absDiff := func(a, b uint8) uint8 {
			if a > b {
				return a - b
			}
			return b - a
		}
		for i := 0; i < len(img.Pix); i += 4 {
			red, green, blue, alpha := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if absDiff(red, 128) > 2 || absDiff(green, 128) > 2 || absDiff(blue, 128) > 2 || alpha != 255 {
				t.Fatalf("pixel %d = %v, want about (128, 128, 128, 255)", i/4, img.Pix[i:i+4])
			}
		}

		descriptor := mtl.NewTextureDescriptor()
		defer mtl.Release(descriptor)
		descriptor.SetWidth(16)
		descriptor.SetHeight(16)
		descriptor.SetPixelFormat(mtl.PixelFormatBGRA8Unorm)
		descriptor.SetUsage(mtl.TextureUsageRenderTarget)
		usesSharedStorage := runtime.GOOS == "ios" || renderer.isAppleGPU
		if usesSharedStorage {
			descriptor.SetStorageMode(mtl.StorageModeShared)
		} else {
			descriptor.SetStorageMode(mtl.StorageModeManaged)
		}
		targetTexture := renderer.device.NewTextureWithDescriptor(descriptor)
		if targetTexture == 0 {
			t.Fatal("allocating target texture")
		}
		defer mtl.Release(targetTexture)
		commandBuffer, err := renderer.renderFrame(scene, targetTexture, size)
		if err != nil {
			t.Fatal(err)
		}
		defer mtl.Release(commandBuffer)
		if !usesSharedStorage {
			blit := commandBuffer.BlitCommandEncoder()
			blit.SynchronizeResource(targetTexture.ID())
			blit.EndEncoding()
		}
		scene.Clear()
		renderer.Destroy()
		commandBuffer.Commit()
		commandBuffer.WaitUntilCompleted()
		if got := commandBuffer.Status(); got != mtl.CommandBufferStatusCompleted {
			t.Fatalf("command buffer status = %d, want completed", got)
		}
		got, err := readTextureToImage(targetTexture)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Pix, img.Pix) || got.Rect != img.Rect {
			t.Fatal("render_frame output differs from render_scene_to_image")
		}
	})
}

func TestMetalRenderer_InputIndicesMatchSceneHeader(t *testing.T) {
	for name, value := range map[string]int{
		"GlobalInputIndex_ViewportSize":     globalInputIndexViewportSize,
		"GlobalInputIndex_DepthScale":       globalInputIndexDepthScale,
		"ShadowInputIndex_Shadows":          shadowInputIndexShadows,
		"QuadInputIndex_Quads":              quadInputIndexQuads,
		"QuadInputIndex_QuadCount":          quadInputIndexQuadCount,
		"UnderlineInputIndex_Underlines":    underlineInputIndexUnderlines,
		"SpriteInputIndex_Sprites":          spriteInputIndexSprites,
		"SpriteInputIndex_AtlasTextureSize": spriteInputIndexAtlasTextureSize,
		"SpriteInputIndex_AtlasTexture":     spriteInputIndexAtlasTexture,
		"SurfaceInputIndex_Surfaces":        surfaceInputIndexSurfaces,
		"SurfaceInputIndex_TextureSize":     surfaceInputIndexTextureSize,
		"SurfaceInputIndex_YTexture":        surfaceInputIndexYTexture,
		"SurfaceInputIndex_CbCrTexture":     surfaceInputIndexCbCrTexture,
		"PathTileInputIndex_Tiles":          pathTileInputIndexTiles,
		"PathTileInputIndex_Curves":         pathTileInputIndexCurves,
		"PathTileInputIndex_Paints":         pathTileInputIndexPaints,
	} {
		if want := fmt.Sprintf("  %s = %d,\n", name, value); !strings.Contains(sceneHeader, want) {
			t.Errorf("scene.h does not declare %q", strings.TrimSpace(want))
		}
	}
	var b SurfaceBounds
	if got := unsafe.Sizeof(b); got != 32 {
		t.Errorf("sizeof(SurfaceBounds) = %d, want 32", got)
	}
	if got := unsafe.Offsetof(b.ContentMask); got != 16 {
		t.Errorf("offsetof(SurfaceBounds.content_mask) = %d, want 16", got)
	}
	if !strings.Contains(sceneHeader, "typedef struct SurfaceBounds {\n  struct Bounds_ScaledPixels bounds;\n  struct ContentMask_ScaledPixels content_mask;\n} SurfaceBounds;") {
		t.Error("scene.h SurfaceBounds differs from the Go struct")
	}
}

var testTrackedBufferDeallocs atomic.Int32

func testTrackedBufferDealloc(this objc.ID, _ objc.SEL) {
	testTrackedBufferDeallocs.Add(1)
	objc.SendSuper[objc.ID](this, objc.Sel("dealloc"))
}

func TestInstanceBufferPool_DrainReleasesBuffersAndIsIdempotent(t *testing.T) {
	var nilPool *InstanceBufferPool
	nilPool.Drain()

	objc.AutoreleasePool(func() {
		class, err := objc.RegisterClass("GPUITestTrackedBuffer", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objc.Sel("dealloc"), Fn: testTrackedBufferDealloc},
		})
		if err != nil {
			t.Fatalf("register tracked buffer class: %v", err)
		}
		before := testTrackedBufferDeallocs.Load()
		pool := NewInstanceBufferPool()
		first := objc.SendClass[objc.ID](class, objc.Sel("new"))
		second := objc.SendClass[objc.ID](class, objc.Sel("new"))

		pool.mu.Lock()
		pool.release(instanceBuffer{metalBuffer: mtl.Buffer(first), size: pool.bufferSize})
		pool.release(instanceBuffer{metalBuffer: mtl.Buffer(second), size: pool.bufferSize})
		pool.mu.Unlock()

		pool.Drain()
		pool.mu.Lock()
		remaining := len(pool.buffers)
		pool.mu.Unlock()
		if remaining != 0 {
			t.Fatalf("pooled buffers after Drain = %d, want 0", remaining)
		}
		if got := testTrackedBufferDeallocs.Load() - before; got != 2 {
			t.Fatalf("deallocated buffers after Drain = %d, want 2", got)
		}

		pool.Drain()
		if got := testTrackedBufferDeallocs.Load() - before; got != 2 {
			t.Fatalf("deallocated buffers after second Drain = %d, want 2", got)
		}
	})
}

func TestMetalHeadlessRenderer_DestroyDrainsPrivateBufferPool(t *testing.T) {
	skipWithoutMetal(t)
	objc.AutoreleasePool(func() {
		headless, err := NewMetalHeadlessRenderer()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := headless.RenderSceneToImage(new(gpui.Scene), gpui.NewSize(gpui.DevicePixels(16), gpui.DevicePixels(16))); err != nil {
			headless.Destroy()
			t.Fatal(err)
		}
		headless.Destroy()
		pool := headless.renderer.instanceBufferPool
		pool.mu.Lock()
		remaining := len(pool.buffers)
		pool.mu.Unlock()
		if remaining != 0 {
			t.Fatalf("headless pool buffers after Destroy = %d, want 0", remaining)
		}
		headless.Destroy()
	})
}

type recordingRenderEncoder struct {
	setPipelineCalls       int
	setDepthStencilCalls   int
	setViewportCalls       int
	setVertexBufferCalls   int
	setVertexBytesCalls    int
	setFragmentBufferCalls int
	setFragmentTexCalls    int
	drawCalls              int

	viewports  []mtl.Viewport
	pipelines  []mtl.RenderPipelineState
	vertexSize gpui.Size[gpui.DevicePixels]
}

func (e *recordingRenderEncoder) SetRenderPipelineState(state mtl.RenderPipelineState) {
	e.setPipelineCalls++
	e.pipelines = append(e.pipelines, state)
}

func (e *recordingRenderEncoder) SetDepthStencilState(mtl.DepthStencilState) {
	e.setDepthStencilCalls++
}

func (e *recordingRenderEncoder) SetViewport(viewport mtl.Viewport) {
	e.setViewportCalls++
	e.viewports = append(e.viewports, viewport)
}

func (e *recordingRenderEncoder) SetVertexBuffer(mtl.Buffer, uint, uint) {
	e.setVertexBufferCalls++
}

func (e *recordingRenderEncoder) SetVertexBytes(bytes unsafe.Pointer, length, _ uint) {
	e.setVertexBytesCalls++
	if length == uint(unsafe.Sizeof(e.vertexSize)) && bytes != nil {
		e.vertexSize = *(*gpui.Size[gpui.DevicePixels])(bytes)
	}
}

func (e *recordingRenderEncoder) SetFragmentBuffer(mtl.Buffer, uint, uint) {
	e.setFragmentBufferCalls++
}

func (e *recordingRenderEncoder) SetFragmentTexture(mtl.Texture, uint) {
	e.setFragmentTexCalls++
}

func (e *recordingRenderEncoder) DrawPrimitives(mtl.PrimitiveType, uint, uint, uint, uint) {
	e.drawCalls++
}

func TestRenderEncoderState_DeduplicatesStateUpdates(t *testing.T) {
	rec := &recordingRenderEncoder{}
	viewportSize := gpui.Size[gpui.DevicePixels]{Width: 800, Height: 600}
	state := newRenderEncoderState(0, viewportSize)
	state.sink = rec

	state.setViewportDepth(0.0, 1.0)
	if rec.setViewportCalls != 0 {
		t.Fatalf("initial (0,1) SetViewport calls = %d, want 0", rec.setViewportCalls)
	}
	state.setViewportDepth(0.5, 0.5)
	state.setViewportDepth(0.5, 0.5)
	if rec.setViewportCalls != 1 {
		t.Fatalf("deduplicated SetViewport calls = %d, want 1", rec.setViewportCalls)
	}

	state.setRenderPipelineState(mtl.RenderPipelineState(10))
	state.setRenderPipelineState(mtl.RenderPipelineState(10))
	state.setRenderPipelineState(mtl.RenderPipelineState(11))
	if rec.setPipelineCalls != 2 {
		t.Fatalf("SetRenderPipelineState calls = %d, want 2", rec.setPipelineCalls)
	}
	state.setDepthStencilState(mtl.DepthStencilState(20))
	state.setDepthStencilState(mtl.DepthStencilState(20))
	if rec.setDepthStencilCalls != 1 {
		t.Fatalf("SetDepthStencilState calls = %d, want 1", rec.setDepthStencilCalls)
	}

	state.setVertexBuffer(mtl.Buffer(1), 0, 2)
	state.setVertexBuffer(mtl.Buffer(1), 0, 2)
	state.setVertexBuffer(mtl.Buffer(1), 256, 2)
	if rec.setVertexBufferCalls != 2 {
		t.Fatalf("SetVertexBuffer calls = %d, want 2", rec.setVertexBufferCalls)
	}
	state.setFragmentBuffer(mtl.Buffer(2), 512, 2)
	state.setFragmentBuffer(mtl.Buffer(2), 512, 2)
	if rec.setFragmentBufferCalls != 1 {
		t.Fatalf("SetFragmentBuffer calls = %d, want 1", rec.setFragmentBufferCalls)
	}

	sz := gpui.Size[gpui.DevicePixels]{Width: 1024, Height: 1024}
	state.setVertexTextureSize(sz, spriteInputIndexAtlasTextureSize)
	state.setVertexTextureSize(sz, spriteInputIndexAtlasTextureSize)
	if rec.setVertexBytesCalls != 1 {
		t.Fatalf("SetVertexBytes calls = %d, want 1", rec.setVertexBytesCalls)
	}
	var quadCount uint32 = 4
	state.setVertexBytes(unsafe.Pointer(&quadCount), uint(unsafe.Sizeof(quadCount)), quadInputIndexQuadCount)
	state.setVertexTextureSize(sz, spriteInputIndexAtlasTextureSize)
	if rec.setVertexBytesCalls != 3 {
		t.Fatalf("SetVertexBytes calls after slot-3 invalidation = %d, want 3", rec.setVertexBytesCalls)
	}

	state.setFragmentTexture(mtl.Texture(42), spriteInputIndexAtlasTexture)
	state.setFragmentTexture(mtl.Texture(42), spriteInputIndexAtlasTexture)
	state.setFragmentTexture(mtl.Texture(43), spriteInputIndexAtlasTexture)
	if rec.setFragmentTexCalls != 2 {
		t.Fatalf("SetFragmentTexture calls = %d, want 2", rec.setFragmentTexCalls)
	}
}

func TestMetalRenderer_EncodePrimitivesDeduplicatesAndCachesAtlas(t *testing.T) {
	renderer := &MetalRenderer{
		pathTilesPipelineState:         mtl.RenderPipelineState(1),
		shadowsPipelineState:           mtl.RenderPipelineState(2),
		quadsPipelineState:             mtl.RenderPipelineState(3),
		opaqueQuadsPipelineState:       mtl.RenderPipelineState(4),
		underlinesPipelineState:        mtl.RenderPipelineState(5),
		monochromeSpritesPipelineState: mtl.RenderPipelineState(6),
		polychromeSpritesPipelineState: mtl.RenderPipelineState(7),
		surfacesPipelineState:          mtl.RenderPipelineState(8),
		nativeViewsPipelineState:       mtl.RenderPipelineState(9),
		depthWriteState:                mtl.DepthStencilState(10),
		depthTestState:                 mtl.DepthStencilState(11),
	}

	rect := func(x float32) gpui.Bounds[gpui.ScaledPixels] {
		return gpui.Bounds[gpui.ScaledPixels]{
			Origin: gpui.NewPoint(gpui.ScaledPixels(x), gpui.ScaledPixels(0)),
			Size:   gpui.NewSize(gpui.ScaledPixels(16), gpui.ScaledPixels(16)),
		}
	}
	monoID := gpui.AtlasTextureID{Index: 0, Kind: gpui.AtlasTextureKindMonochrome}
	missingID := gpui.AtlasTextureID{Index: 9, Kind: gpui.AtlasTextureKindMonochrome}
	polyID := gpui.AtlasTextureID{Index: 0, Kind: gpui.AtlasTextureKindPolychrome}

	var scene gpui.Scene
	scene.PushLayer()
	scene.InsertPrimitive(gpui.Quad{Bounds: rect(0), ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)}})
	scene.PopLayer()

	scene.PushLayer()
	scene.InsertPrimitive(gpui.Shadow{Bounds: rect(0), ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)}})
	scene.InsertPrimitive(gpui.Underline{Bounds: rect(0), ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)}, Thickness: 1})
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Tile:        gpui.AtlasTile{TextureID: monoID},
		Bounds:      rect(0),
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)},
	})
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Tile:        gpui.AtlasTile{TextureID: missingID},
		Bounds:      rect(0),
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)},
	})
	scene.InsertPrimitive(gpui.PolychromeSprite{
		Tile:        gpui.AtlasTile{TextureID: polyID},
		Bounds:      rect(0),
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)},
		Opacity:     1,
	})
	scene.PopLayer()

	scene.PushLayer()
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Tile:        gpui.AtlasTile{TextureID: monoID},
		Bounds:      rect(0),
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)},
	})
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Tile:        gpui.AtlasTile{TextureID: missingID},
		Bounds:      rect(0),
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)},
	})
	scene.PopLayer()

	scene.PushLayer()
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Tile:        gpui.AtlasTile{TextureID: monoID},
		Bounds:      rect(0),
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: rect(0)},
	})
	scene.PopLayer()
	scene.Finish()

	bindings := instanceBindings{
		quads:             instanceBinding{buffer: mtl.Buffer(100), offset: 0},
		shadows:           instanceBinding{buffer: mtl.Buffer(100), offset: 256},
		underlines:        instanceBinding{buffer: mtl.Buffer(100), offset: 512},
		monochromeSprites: instanceBinding{buffer: mtl.Buffer(100), offset: 768},
		polychromeSprites: instanceBinding{buffer: mtl.Buffer(100), offset: 1024},
	}

	lookups := map[gpui.AtlasTextureID]int{}
	releases := map[mtl.Texture]int{}
	atlasCache := passAtlasCache{
		lookup: func(id gpui.AtlasTextureID) (mtl.Texture, gpui.Size[gpui.DevicePixels], bool) {
			lookups[id]++
			switch id {
			case monoID:
				return mtl.Texture(201), gpui.Size[gpui.DevicePixels]{Width: 1024, Height: 1024}, true
			case polyID:
				return mtl.Texture(202), gpui.Size[gpui.DevicePixels]{Width: 1024, Height: 1024}, true
			default:
				return 0, gpui.Size[gpui.DevicePixels]{}, false
			}
		},
		release: func(tex mtl.Texture) {
			releases[tex]++
		},
	}

	rec := &recordingRenderEncoder{}
	viewportSize := gpui.Size[gpui.DevicePixels]{Width: 640, Height: 480}
	encoderState := newRenderEncoderState(0, viewportSize)
	encoderState.sink = rec

	if err := renderer.encodePrimitives(&scene, &bindings, viewportSize, &encoderState, &atlasCache, nil); err != nil {
		t.Fatalf("encodePrimitives error: %v", err)
	}
	atlasCache.releaseAll()

	for _, id := range []gpui.AtlasTextureID{monoID, polyID, missingID} {
		if lookups[id] != 1 {
			t.Fatalf("atlas lookups for %+v = %d, want 1", id, lookups[id])
		}
	}
	if releases[mtl.Texture(201)] != 1 || releases[mtl.Texture(202)] != 1 || len(releases) != 2 {
		t.Fatalf("atlas releases = %v, want {201:1, 202:1}", releases)
	}

	if rec.setViewportCalls != 1 {
		t.Fatalf("SetViewport calls = %d, want 1", rec.setViewportCalls)
	}
	if rec.setPipelineCalls != 7 {
		t.Fatalf("SetRenderPipelineState calls = %d, want 7", rec.setPipelineCalls)
	}
	if rec.setVertexBufferCalls != 6 {
		t.Fatalf("SetVertexBuffer calls = %d, want 6", rec.setVertexBufferCalls)
	}
	if rec.setFragmentBufferCalls != 6 {
		t.Fatalf("SetFragmentBuffer calls = %d, want 6", rec.setFragmentBufferCalls)
	}
	if rec.setFragmentTexCalls != 3 {
		t.Fatalf("SetFragmentTexture calls = %d, want 3", rec.setFragmentTexCalls)
	}
	if rec.setVertexBytesCalls != 4 {
		t.Fatalf("SetVertexBytes calls = %d, want 4", rec.setVertexBytesCalls)
	}
	if rec.drawCalls != 8 {
		t.Fatalf("DrawPrimitives calls = %d, want 8", rec.drawCalls)
	}
}

func TestInstanceWriteScratch_ReusesAndTrimsBuffers(t *testing.T) {
	bounds := gpui.Bounds[gpui.ScaledPixels]{
		Origin: gpui.NewPoint(gpui.ScaledPixels(0), gpui.ScaledPixels(0)),
		Size:   gpui.NewSize(gpui.ScaledPixels(32), gpui.ScaledPixels(32)),
	}
	mask := gpui.ContentMask[gpui.ScaledPixels]{Bounds: bounds}

	builder := gpui.PathBuilderFill()
	builder.MoveTo(gpui.NewPoint(gpui.Pixels(0), gpui.Pixels(0)))
	builder.LineTo(gpui.NewPoint(gpui.Pixels(20), gpui.Pixels(0)))
	builder.LineTo(gpui.NewPoint(gpui.Pixels(20), gpui.Pixels(20)))
	builder.Close()
	builtPath, err := builder.Build()
	if err != nil {
		t.Fatalf("building test path: %v", err)
	}

	var scene gpui.Scene
	for i := range 4 {
		scene.InsertPrimitive(gpui.NewPaintedPath(builtPath, 1.0, gpui.ContentMask[gpui.Pixels]{
			Bounds: gpui.Bounds[gpui.Pixels]{Size: gpui.NewSize(gpui.Pixels(32), gpui.Pixels(32))},
		}, gpui.Hsla{A: 1}.ToBackground()))
		scene.InsertPrimitive(gpui.PaintSurface{Order: gpui.DrawOrder(i), Bounds: bounds, ContentMask: mask})
		scene.InsertPrimitive(gpui.PaintNativeView{Order: gpui.DrawOrder(i), ID: gpui.NativeViewID(i + 1), Bounds: bounds, ContentMask: mask})
	}
	scene.Finish()

	var scratch instanceWriteScratch
	scratch.populate(&scene)
	wantPaints := len(scratch.pathPaints)
	wantCurves := len(scratch.pathCurves)
	wantTiles := len(scratch.pathTiles)
	wantSurfaces := len(scratch.surfaces)
	wantNativeViews := len(scratch.nativeViews)
	if wantPaints == 0 || wantCurves == 0 || wantTiles == 0 || wantSurfaces != 4 || wantNativeViews != 4 {
		t.Fatalf("unexpected warmup counts: paints=%d curves=%d tiles=%d surfaces=%d nativeViews=%d",
			wantPaints, wantCurves, wantTiles, wantSurfaces, wantNativeViews)
	}
	scratch.trim()

	allocs := testing.AllocsPerRun(50, func() {
		scratch.populate(&scene)
		scratch.trim()
	})
	if allocs != 0 {
		t.Fatalf("steady-state scratch populate+trim allocs = %v, want 0", allocs)
	}

	oversizedCount := maxScratchSliceBytes/int(unsafe.Sizeof(SurfaceBounds{})) + 1
	scratch.surfaces = make([]SurfaceBounds, 0, oversizedCount)
	scratch.trim()
	if scratch.surfaces != nil {
		t.Fatalf("oversized surfaces scratch cap = %d after trim, want nil", cap(scratch.surfaces))
	}

	r := &MetalRenderer{scratch: scratch}
	r.scratch.populate(&scene)
	r.Destroy()
	if r.scratch.pathPaints != nil || r.scratch.pathCurves != nil || r.scratch.pathTiles != nil || r.scratch.surfaces != nil || r.scratch.nativeViews != nil {
		t.Fatal("Destroy did not clear MetalRenderer scratch slices")
	}
}

func BenchmarkMetalRenderer_RenderScene(b *testing.B) {
	if err := mtl.Load(); err != nil {
		b.Skipf("Metal unavailable: %v", err)
	}
	device, ok := mtl.CreateSystemDefaultDevice()
	if !ok {
		b.Skip("no Metal device")
	}
	mtl.Release(device)

	renderer, err := NewMetalHeadlessRenderer()
	if err != nil {
		b.Fatal(err)
	}
	defer renderer.Destroy()

	atlas := renderer.SpriteAtlas()
	monoKey := gpui.AtlasKeyFromImage(gpui.RenderImageParams{ImageID: 1, FrameIndex: 0})
	tile, ok, err := atlas.GetOrInsertWith(monoKey, func() (gpui.Size[gpui.DevicePixels], []byte, bool, error) {
		sz := gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16}
		return sz, make([]byte, 16*16*4), true, nil
	})
	if err != nil || !ok {
		b.Fatalf("inserting benchmark atlas tile: ok=%v err=%v", ok, err)
	}

	size := gpui.Size[gpui.DevicePixels]{Width: 1280, Height: 720}
	var scene gpui.Scene
	for i := range 64 {
		x := gpui.ScaledPixels(float32((i % 16) * 64))
		y := gpui.ScaledPixels(float32((i / 16) * 64))
		bounds := gpui.Bounds[gpui.ScaledPixels]{
			Origin: gpui.NewPoint(x, y),
			Size:   gpui.NewSize(gpui.ScaledPixels(48), gpui.ScaledPixels(48)),
		}
		mask := gpui.ContentMask[gpui.ScaledPixels]{Bounds: bounds}
		scene.InsertPrimitive(gpui.Quad{Bounds: bounds, ContentMask: mask, Background: gpui.Hsla{H: 0.5, S: 0.5, L: 0.5, A: 1}.ToBackground()})
		scene.InsertPrimitive(gpui.Shadow{Bounds: bounds, ContentMask: mask, Color: gpui.Hsla{A: 0.3}})
		scene.InsertPrimitive(gpui.Underline{Bounds: bounds, ContentMask: mask, Thickness: 1, Color: gpui.Hsla{A: 1}})
		scene.InsertPrimitive(gpui.PolychromeSprite{Tile: tile, Bounds: bounds, ContentMask: mask, Opacity: 1})
	}
	scene.Finish()

	if err := renderer.RenderScene(&scene, size); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := renderer.RenderScene(&scene, size); err != nil {
			b.Fatal(err)
		}
	}
}
