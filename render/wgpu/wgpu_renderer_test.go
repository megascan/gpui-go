//go:build linux

package wgpu

import (
	"errors"
	"image"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/shaderparity"
	"github.com/megascan/gpui-go/render/wgpu/internal/gpu"
)

func validateWGSL(t *testing.T, source string, features gpu.Features) {
	t.Helper()
	device, _ := testDeviceAndQueue(t, features)
	device.PushErrorScope(gpu.ErrorFilterValidation)
	module := device.CreateShaderModule(&gpu.ShaderModuleDescriptor{Label: "validate", WGSL: source})
	if err := device.PopErrorScope(); err != nil {
		t.Fatalf("shader should validate: %v", err)
	}
	module.Release()
}

func TestWgpuRenderer_WebglShaderIsValidWgslWithoutStorageBuffers(t *testing.T) {
	if strings.Contains(webglShaders, "var<storage") {
		t.Fatal("WebGL shaders must not use storage buffers")
	}
	validateWGSL(t, webglShaders, 0)
}

func TestWgpuRenderer_StorageBufferShaderIsValidWgsl(t *testing.T) {
	validateWGSL(t, storageBufferShaders, 0)
}

func TestWgpuRenderer_SubpixelStorageBufferShaderIsValidWgsl(t *testing.T) {
	validateWGSL(t, subpixelStorageBufferShaders, gpu.FeaturesDualSourceBlending)
}

func TestWgpuRenderer_SubpixelWebglShaderIsValidWgslWithoutStorageBuffers(t *testing.T) {
	if strings.Contains(subpixelWebglShaders, "var<storage") {
		t.Fatal("WebGL shaders must not use storage buffers")
	}
	validateWGSL(t, subpixelWebglShaders, gpu.FeaturesDualSourceBlending)
}

func TestShaders_MatchUpstream(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	embedded := map[string]string{
		"render/wgpu/shaders/shaders.wgsl":          shadersWGSL,
		"render/wgpu/shaders/shaders_storage.wgsl":  shadersStorageWGSL,
		"render/wgpu/shaders/shaders_webgl.wgsl":    shadersWebglWGSL,
		"render/wgpu/shaders/shaders_subpixel.wgsl": shadersSubpixelWGSL,
	}
	for localPath, source := range embedded {
		if err := shaderparity.VerifyBytes(repoRoot, localPath, []byte(source)); err != nil {
			t.Error(err)
		}
	}
}

func newTestHeadlessRenderer(t *testing.T) *WgpuHeadlessRenderer {
	t.Helper()
	renderer, err := NewWgpuHeadlessRenderer()
	if err != nil {
		if strings.Contains(err.Error(), "No usable headless GPU adapter found") {
			t.Skipf("no GPU adapter: %v", err)
		}
		t.Fatal(err)
	}
	t.Cleanup(renderer.Destroy)
	return renderer
}

func deviceSize(width, height int32) gpui.Size[gpui.DevicePixels] {
	return gpui.Size[gpui.DevicePixels]{Width: gpui.DevicePixels(width), Height: gpui.DevicePixels(height)}
}

func solidQuad(x, y, width, height float32, color gpui.Hsla) gpui.Quad {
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

func assertPixel(t *testing.T, img *image.RGBA, x, y int, expected [4]uint8) {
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

var (
	red   = [4]uint8{255, 0, 0, 255}
	blue  = [4]uint8{0, 0, 255, 255}
	black = [4]uint8{0, 0, 0, 255}
)

func assertDimensions(t *testing.T, img *image.RGBA, width, height int) {
	t.Helper()
	if got := img.Bounds().Size(); got.X != width || got.Y != height {
		t.Fatalf("image dimensions were (%d, %d), expected (%d, %d)", got.X, got.Y, width, height)
	}
}

func TestWgpuRenderer_HeadlessRendererDrawsQuadsWithDistinctColors(t *testing.T) {
	renderer := newTestHeadlessRenderer(t)
	var scene gpui.Scene
	scene.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	scene.InsertPrimitive(solidQuad(32, 0, 32, 32, gpui.Blue()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, deviceSize(64, 32))
	if err != nil {
		t.Fatal(err)
	}
	assertDimensions(t, img, 64, 32)
	assertPixel(t, img, 8, 16, red)
	assertPixel(t, img, 24, 16, red)
	assertPixel(t, img, 40, 16, blue)
	assertPixel(t, img, 56, 16, blue)
}

func TestWgpuRenderer_HeadlessRendererCapturesEachRequestedSize(t *testing.T) {
	renderer := newTestHeadlessRenderer(t)
	var scene gpui.Scene
	scene.InsertPrimitive(solidQuad(2, 2, 4, 3, gpui.Red()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, deviceSize(13, 7))
	if err != nil {
		t.Fatal(err)
	}
	assertDimensions(t, img, 13, 7)
	assertPixel(t, img, 0, 0, black)
	assertPixel(t, img, 3, 3, red)
	assertPixel(t, img, 12, 6, black)

	img, err = renderer.RenderSceneToImage(&scene, deviceSize(17, 9))
	if err != nil {
		t.Fatal(err)
	}
	assertDimensions(t, img, 17, 9)
	assertPixel(t, img, 3, 3, red)
	assertPixel(t, img, 16, 8, black)

	var empty gpui.Scene
	img, err = renderer.RenderSceneToImage(&empty, deviceSize(13, 7))
	if err != nil {
		t.Fatal(err)
	}
	assertDimensions(t, img, 13, 7)
	for i := 0; i < len(img.Pix); i += 4 {
		if [4]uint8(img.Pix[i:i+4]) != black {
			t.Fatalf("pixel %d was %v, expected %v", i/4, img.Pix[i:i+4], black)
		}
	}
}

func TestWgpuRenderer_HeadlessRendererReusesTargetForSameSize(t *testing.T) {
	renderer := newTestHeadlessRenderer(t)
	targetTexture := func() gpu.Texture {
		if renderer.renderTarget == nil {
			return nil
		}
		return renderer.renderTarget.texture
	}

	var scene gpui.Scene
	if err := renderer.RenderScene(&scene, deviceSize(16, 16)); err != nil {
		t.Fatal(err)
	}
	first := targetTexture()
	if first == nil {
		t.Fatal("expected a render target")
	}

	if err := renderer.RenderScene(&scene, deviceSize(16, 16)); err != nil {
		t.Fatal(err)
	}
	if targetTexture() != first {
		t.Fatal("render target was recreated for the same size")
	}

	if err := renderer.RenderScene(&scene, deviceSize(16, 17)); err != nil {
		t.Fatal(err)
	}
	if targetTexture() == first {
		t.Fatal("render target was not recreated for a new size")
	}
}

func TestWgpuRenderer_HeadlessRendererRejectsInvalidSizes(t *testing.T) {
	renderer := newTestHeadlessRenderer(t)
	tooLarge := int32(renderer.core.maxTextureSize) + 1

	var scene gpui.Scene
	for _, size := range []gpui.Size[gpui.DevicePixels]{
		deviceSize(0, 8),
		deviceSize(8, 0),
		deviceSize(-1, 8),
		deviceSize(tooLarge, 8),
	} {
		if err := renderer.RenderScene(&scene, size); err == nil {
			t.Fatalf("%v should be rejected", size)
		}
		if _, err := renderer.RenderSceneToImage(&scene, size); err == nil {
			t.Fatalf("%v should be rejected", size)
		}
	}

	img, err := renderer.RenderSceneToImage(&scene, deviceSize(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	assertDimensions(t, img, 4, 4)
}

func TestWgpuRenderer_HeadlessRendererDrawsOneSolidQuad(t *testing.T) {
	renderer := newTestHeadlessRenderer(t)
	var scene gpui.Scene
	scene.InsertPrimitive(solidQuad(4, 4, 8, 8, gpui.Blue()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, deviceSize(16, 16))
	if err != nil {
		t.Fatal(err)
	}
	assertDimensions(t, img, 16, 16)
	for y := range 16 {
		for x := range 16 {
			expected := black
			if x >= 4 && x < 12 && y >= 4 && y < 12 {
				expected = blue
			}
			assertPixel(t, img, x, y, expected)
		}
	}
}

func TestWgpuRenderer_WebglRecordSizesMatchShaderWordStrides(t *testing.T) {
	for _, c := range []struct {
		name  string
		size  uintptr
		words uintptr
	}{
		{"Quad", unsafe.Sizeof(gpui.Quad{}), 40},
		{"Shadow", unsafe.Sizeof(gpui.Shadow{}), 28},
		{"PathTile", unsafe.Sizeof(gpui.PathTile{}), 14},
		{"PathCurve", unsafe.Sizeof(gpui.PathCurve{}), 10},
		{"PathPaint", unsafe.Sizeof(gpui.PathPaint{}), 28},
		{"Underline", unsafe.Sizeof(gpui.Underline{}), 16},
		{"MonochromeSprite", unsafe.Sizeof(gpui.MonochromeSprite{}), 28},
		{"SubpixelSprite", unsafe.Sizeof(gpui.SubpixelSprite{}), 28},
		{"PolychromeSprite", unsafe.Sizeof(gpui.PolychromeSprite{}), 24},
	} {
		if c.size != c.words*4 {
			t.Errorf("size of %s is %d, expected %d", c.name, c.size, c.words*4)
		}
	}
}

func TestWgpuRenderer_WebglQuadLayoutMatchesFixedDecoder(t *testing.T) {
	quad := gpui.Quad{
		Order:       41,
		BorderStyle: gpui.BorderStyleDashed,
		Bounds: gpui.Bounds[gpui.ScaledPixels]{
			Origin: gpui.Point[gpui.ScaledPixels]{X: 1, Y: 2},
			Size:   gpui.Size[gpui.ScaledPixels]{Width: 3, Height: 4},
		},
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: gpui.Bounds[gpui.ScaledPixels]{
			Origin: gpui.Point[gpui.ScaledPixels]{X: 5, Y: 6},
			Size:   gpui.Size[gpui.ScaledPixels]{Width: 7, Height: 8},
		}},
		Background: gpui.LinearGradient(
			11,
			gpui.NewLinearColorStop(gpui.Hsla{H: 12, S: 13, L: 14, A: 15}, 16),
			gpui.NewLinearColorStop(gpui.Hsla{H: 17, S: 18, L: 19, A: 20}, 21),
		).ColorSpace(gpui.ColorSpaceOklab),
		BorderColor:  gpui.Hsla{H: 22, S: 23, L: 24, A: 25},
		CornerRadii:  gpui.Corners[gpui.ScaledPixels]{TopLeft: 26, TopRight: 27, BottomRight: 28, BottomLeft: 29},
		BorderWidths: gpui.Edges[gpui.ScaledPixels]{Top: 30, Right: 31, Bottom: 32, Left: 33},
	}

	bytes := instanceBytes([]gpui.Quad{quad}).data
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&bytes[0])), len(bytes)/4)
	f := math.Float32bits
	expected := []uint32{
		41, 1,
		f(1), f(2), f(3), f(4),
		f(5), f(6), f(7), f(8),
		1, 1, 0, 0, 0, 0,
		f(11),
		f(12), f(13), f(14), f(15), f(16),
		f(17), f(18), f(19), f(20), f(21),
		0,
		f(22), f(23), f(24), f(25),
		f(26), f(27), f(28), f(29),
		f(30), f(31), f(32), f(33),
	}
	if !slices.Equal(words, expected) {
		t.Fatalf("quad words were %v, expected %v", words, expected)
	}
}

type fakeAtlasTextureView struct {
	gpu.TextureView
	releases  int
	onRelease func()
}

func (v *fakeAtlasTextureView) Release() {
	v.releases++
	if v.onRelease != nil {
		v.onRelease()
	}
}

type fakeAtlasTexture struct {
	gpu.Texture
	view      *fakeAtlasTextureView
	releases  int
	onRelease func()
}

func (t *fakeAtlasTexture) CreateView(*gpu.TextureViewDescriptor) gpu.TextureView {
	return t.view
}

func (t *fakeAtlasTexture) Release() {
	t.releases++
	if t.onRelease != nil {
		t.onRelease()
	}
}

type fakeAtlasDevice struct {
	fakeDevice
	createdTextures []*fakeAtlasTexture
	onTextureRel    func()
	onViewRel       func()
}

func (d *fakeAtlasDevice) CreateTexture(*gpu.TextureDescriptor) gpu.Texture {
	view := &fakeAtlasTextureView{onRelease: d.onViewRel}
	tex := &fakeAtlasTexture{view: view, onRelease: d.onTextureRel}
	d.createdTextures = append(d.createdTextures, tex)
	return tex
}

type fakeAtlasQueue struct {
	fakeQueue
}

func (q *fakeAtlasQueue) WriteTexture(gpu.TexelCopyTextureInfo, []byte, gpu.TexelCopyBufferLayout, gpu.Extent3d) {
}

type fakeBindGroup struct {
	gpu.BindGroup
	releases  int
	onRelease func()
}

func (b *fakeBindGroup) Release() {
	b.releases++
	if b.onRelease != nil {
		b.onRelease()
	}
}

type fakeBuffer struct {
	gpu.Buffer
	releases int
}

func (b *fakeBuffer) Release() { b.releases++ }

type fakeSampler struct {
	gpu.Sampler
	releases int
}

func (s *fakeSampler) Release() { s.releases++ }

type fakeBindGroupLayout struct {
	gpu.BindGroupLayout
	releases int
}

func (l *fakeBindGroupLayout) Release() { l.releases++ }

func newFakeCoreWithAtlasTile(t *testing.T, order *[]string) (*wgpuRendererCore, *fakeBindGroup, *fakeAtlasTexture, gpui.AtlasKey) {
	t.Helper()
	dev := &fakeAtlasDevice{
		onViewRel:    func() { *order = append(*order, "atlas_view") },
		onTextureRel: func() { *order = append(*order, "atlas_texture") },
	}
	queue := &fakeAtlasQueue{}
	atlas := NewWgpuAtlas(dev, queue, gpu.TextureFormatBgra8Unorm)
	key := imageKey(42)
	tile := insertTile(t, atlas, key, gpui.Size[gpui.DevicePixels]{Width: 8, Height: 8})
	if len(dev.createdTextures) != 1 {
		t.Fatalf("expected 1 atlas texture, got %d", len(dev.createdTextures))
	}

	atlasBG := &fakeBindGroup{onRelease: func() { *order = append(*order, "atlas_bind_group") }}
	core := &wgpuRendererCore{
		atlas: atlas,
		resources: wgpuResources{
			atlasTextureBindGroups: map[gpui.AtlasTextureID]cachedTextureBindGroup{
				tile.TextureID: {textureGeneration: 1, bindGroup: atlasBG},
			},
			globalsBindGroup: &fakeBindGroup{},
			globalsBuffer:    &fakeBuffer{},
			instanceData:     instanceData{storage: &storageInstanceBuffers{quads: instanceBuffer{buffer: &fakeBuffer{}}}},
			atlasSampler:     &fakeSampler{},
			bindGroupLayouts: wgpuBindGroupLayouts{
				globals:   &fakeBindGroupLayout{},
				instances: &fakeBindGroupLayout{},
				pathTiles: &fakeBindGroupLayout{},
				texture:   &fakeBindGroupLayout{},
				surfaces:  &fakeBindGroupLayout{},
			},
		},
	}
	return core, atlasBG, dev.createdTextures[0], key
}

func TestWgpuRendererCore_ReleaseClearsAtlasAfterResources(t *testing.T) {
	t.Run("WgpuRenderer.Destroy", func(t *testing.T) {
		var order []string
		core, atlasBG, atlasTex, key := newFakeCoreWithAtlasTile(t, &order)
		surface := &fakeSurface{onRelease: func() { order = append(order, "surface") }}
		r := &WgpuRenderer{
			state: rendererState{kind: rendererStateReady, surface: surface, core: core},
			atlas: core.atlas,
		}

		r.Destroy()
		wantOrder := []string{"surface", "atlas_bind_group", "atlas_view", "atlas_texture"}
		if !slices.Equal(order, wantOrder) {
			t.Fatalf("release order = %v, want %v", order, wantOrder)
		}
		if _, ok := core.atlas.GetTile(key); ok {
			t.Fatal("atlas tile should be cleared on Destroy")
		}

		r.Destroy()
		if surface.releases != 1 || atlasBG.releases != 1 || atlasTex.view.releases != 1 || atlasTex.releases != 1 {
			t.Fatalf("expected 1 release each, got surface=%d bg=%d view=%d tex=%d",
				surface.releases, atlasBG.releases, atlasTex.view.releases, atlasTex.releases)
		}
	})

	t.Run("WgpuHeadlessRenderer.Destroy", func(t *testing.T) {
		var order []string
		core, atlasBG, atlasTex, key := newFakeCoreWithAtlasTile(t, &order)
		h := &WgpuHeadlessRenderer{core: core}

		h.Destroy()
		wantOrder := []string{"atlas_bind_group", "atlas_view", "atlas_texture"}
		if !slices.Equal(order, wantOrder) {
			t.Fatalf("release order = %v, want %v", order, wantOrder)
		}
		if _, ok := core.atlas.GetTile(key); ok {
			t.Fatal("atlas tile should be cleared on headless Destroy")
		}

		h.Destroy()
		if atlasBG.releases != 1 || atlasTex.view.releases != 1 || atlasTex.releases != 1 {
			t.Fatalf("expected 1 release each, got bg=%d view=%d tex=%d",
				atlasBG.releases, atlasTex.view.releases, atlasTex.releases)
		}
	})
}

func TestNewWgpuRenderer_ReleasesHandlesOnInitErrors(t *testing.T) {
	prevCreate := wgpuCreateInstance
	t.Cleanup(func() { wgpuCreateInstance = prevCreate })

	window := gpui.RawWindowHandle{Kind: gpui.RawWindowHandleWayland}
	config := WgpuSurfaceConfig{Size: deviceSize(64, 64)}

	t.Run("createSurface fails with newly created instance", func(t *testing.T) {
		inst := &fakeInstance{createSurfaceErr: errors.New("surface boom")}
		wgpuCreateInstance = func(gpu.InstanceDescriptor) gpu.Instance { return inst }

		gpuCtx := &GPUContext{}
		if _, err := NewWgpuRenderer(gpuCtx, window, config, gpuiutil.None[CompositorGPUHint]()); err == nil {
			t.Fatal("expected NewWgpuRenderer to fail")
		}
		if inst.releases != 1 {
			t.Fatalf("instance released %d times, want 1", inst.releases)
		}
	})

	t.Run("NewWgpuContext fails releases surface before instance", func(t *testing.T) {
		var order []string
		surf := &fakeSurface{onRelease: func() { order = append(order, "surface") }}
		inst := &fakeInstance{
			surface:   surf,
			onRelease: func() { order = append(order, "instance") },
		}
		wgpuCreateInstance = func(gpu.InstanceDescriptor) gpu.Instance { return inst }

		gpuCtx := &GPUContext{}
		if _, err := NewWgpuRenderer(gpuCtx, window, config, gpuiutil.None[CompositorGPUHint]()); err == nil {
			t.Fatal("expected NewWgpuRenderer to fail")
		}
		wantOrder := []string{"surface", "instance"}
		if !slices.Equal(order, wantOrder) {
			t.Fatalf("release order = %v, want %v", order, wantOrder)
		}
		if surf.releases != 1 || inst.releases != 1 {
			t.Fatalf("expected 1 release each, got surface=%d instance=%d", surf.releases, inst.releases)
		}
	})

	t.Run("reused shared context keeps instance alive on errors", func(t *testing.T) {
		sharedInst := &fakeInstance{createSurfaceErr: errors.New("surface boom")}
		incompatibleAdapter := newReleaseCountingAdapter("incompat", false, false)
		gpuCtx := &GPUContext{
			Context: &WgpuContext{
				Instance: sharedInst,
				Adapter:  incompatibleAdapter,
			},
		}

		if _, err := NewWgpuRenderer(gpuCtx, window, config, gpuiutil.None[CompositorGPUHint]()); err == nil {
			t.Fatal("expected createSurface error")
		}
		if sharedInst.releases != 0 {
			t.Fatalf("shared instance released %d times, want 0", sharedInst.releases)
		}

		surf := &fakeSurface{}
		sharedInst.createSurfaceErr = nil
		sharedInst.surface = surf
		if _, err := NewWgpuRenderer(gpuCtx, window, config, gpuiutil.None[CompositorGPUHint]()); err == nil {
			t.Fatal("expected CheckCompatibleWithSurface error")
		}
		if surf.releases != 1 {
			t.Fatalf("surface released %d times, want 1", surf.releases)
		}
		if sharedInst.releases != 0 {
			t.Fatalf("shared instance released %d times, want 0", sharedInst.releases)
		}
	})
}

func TestWgpuRenderer_RecoverReleasesOldContextAndFailedInstance(t *testing.T) {
	prevCreate := wgpuCreateInstance
	t.Cleanup(func() { wgpuCreateInstance = prevCreate })

	var order []string
	oldSurface := &fakeSurface{onRelease: func() { order = append(order, "old_surface") }}
	oldCore, _, oldAtlasTex, _ := newFakeCoreWithAtlasTile(t, &order)

	oldQueue := &fakeQueue{onRelease: func() { order = append(order, "old_queue") }}
	oldDevice := &fakeDevice{onRelease: func() { order = append(order, "old_device") }}
	oldAdapter := &releaseCountingAdapter{onRelease: func() { order = append(order, "old_adapter") }}
	oldInstance := &fakeInstance{onRelease: func() { order = append(order, "old_instance") }}
	oldErrors := &DeviceErrorState{}
	oldErrors.lost.Store(true)

	oldCtx := &WgpuContext{
		Instance: oldInstance,
		Adapter:  oldAdapter,
		Device:   oldDevice,
		Queue:    oldQueue,
		errors:   oldErrors,
	}
	gpuCtx := &GPUContext{Context: oldCtx}

	renderer := &WgpuRenderer{
		context: gpuCtx,
		state:   rendererState{kind: rendererStateReady, surface: oldSurface, core: oldCore},
		surfaceConfig: gpu.SurfaceConfiguration{
			Width:       64,
			Height:      64,
			AlphaMode:   gpu.CompositeAlphaModeOpaque,
			PresentMode: gpu.PresentModeFifo,
		},
		atlas:        oldCore.atlas,
		deviceErrors: oldErrors,
	}
	sibling := &WgpuRenderer{
		context:      gpuCtx,
		deviceErrors: oldErrors,
	}

	var failedOrder []string
	newSurf := &fakeSurface{onRelease: func() { failedOrder = append(failedOrder, "new_surface") }}
	newInst := &fakeInstance{
		surface:   newSurf,
		onRelease: func() { failedOrder = append(failedOrder, "new_instance") },
	}
	wgpuCreateInstance = func(gpu.InstanceDescriptor) gpu.Instance { return newInst }

	window := gpui.RawWindowHandle{Kind: gpui.RawWindowHandleWayland}
	if err := renderer.Recover(window); err == nil {
		t.Fatal("expected Recover to fail when no adapters are available")
	}

	wantOldOrder := []string{
		"old_surface",
		"atlas_bind_group",
		"atlas_view",
		"atlas_texture",
		"old_queue",
		"old_device",
		"old_adapter",
		"old_instance",
	}
	if !slices.Equal(order, wantOldOrder) {
		t.Fatalf("old resource release order = %v, want %v", order, wantOldOrder)
	}
	wantFailedOrder := []string{"new_surface", "new_instance"}
	if !slices.Equal(failedOrder, wantFailedOrder) {
		t.Fatalf("failed recovery release order = %v, want %v", failedOrder, wantFailedOrder)
	}
	if gpuCtx.Context != nil {
		t.Fatal("gpuCtx.Context should be nil after failed recovery")
	}
	if oldAtlasTex.releases != 1 || oldAtlasTex.view.releases != 1 {
		t.Fatal("old atlas texture should have been released once")
	}
	if !sibling.DeviceLost() {
		t.Fatal("sibling window must still observe DeviceLost after old context release")
	}

	retrySurf := &fakeSurface{}
	retryInst := &fakeInstance{surface: retrySurf}
	wgpuCreateInstance = func(gpu.InstanceDescriptor) gpu.Instance { return retryInst }

	if err := renderer.Recover(window); err == nil {
		t.Fatal("expected retry Recover to fail")
	}
	if oldQueue.releases != 1 || oldDevice.releases != 1 || oldAdapter.releases != 1 || oldInstance.releases != 1 {
		t.Fatal("old context was double-released on retry")
	}
	if retrySurf.releases != 1 || retryInst.releases != 1 {
		t.Fatalf("retry handles released surface=%d instance=%d, want 1 each", retrySurf.releases, retryInst.releases)
	}
}

func BenchmarkWgpuHeadlessRenderer_RenderScene(b *testing.B) {
	renderer, err := NewWgpuHeadlessRenderer()
	if err != nil {
		if strings.Contains(err.Error(), "No usable headless GPU adapter found") {
			b.Skipf("no GPU adapter: %v", err)
		}
		b.Fatal(err)
	}
	b.Cleanup(renderer.Destroy)

	var scene gpui.Scene
	for i := range 32 {
		x := float32((i % 8) * 16)
		y := float32((i / 8) * 16)
		scene.InsertPrimitive(solidQuad(x, y, 14, 14, gpui.Blue()))
	}
	scene.Finish()
	size := deviceSize(128, 64)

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

func TestWgpuHeadlessRenderer_InstanceBufferShrinkAfterSpike(t *testing.T) {
	renderer := newTestHeadlessRenderer(t)
	if renderer.core.usesTextureInstanceData {
		t.Skip("shrink only applies to storage instance buffers")
	}

	initialTotalCap := renderer.core.instanceDataCapacity
	initialQuadCap := renderer.core.resources.instanceData.storage.quads.initialCapacity

	var spike gpui.Scene
	quadCount := int(initialQuadCap/uint64(unsafe.Sizeof(gpui.Quad{}))) + 1024
	for range quadCount {
		spike.InsertPrimitive(solidQuad(0, 0, 8, 8, gpui.Blue()))
	}
	spike.Finish()
	if _, err := renderer.RenderSceneToImage(&spike, deviceSize(8, 8)); err != nil {
		t.Fatalf("spike frame failed: %v", err)
	}
	grownCap := renderer.core.instanceDataCapacity
	if grownCap <= initialTotalCap {
		t.Fatalf("instanceDataCapacity did not grow after spike: got %d, want > %d", grownCap, initialTotalCap)
	}

	var small gpui.Scene
	small.InsertPrimitive(solidQuad(0, 0, 8, 8, gpui.Red()))
	small.Finish()
	var img *image.RGBA
	var err error
	for i := range int(instanceShrinkFrameThreshold) + 1 {
		img, err = renderer.RenderSceneToImage(&small, deviceSize(8, 8))
		if err != nil {
			t.Fatalf("low-usage frame %d failed: %v", i, err)
		}
		assertPixel(t, img, 4, 4, red)
	}
	if renderer.core.instanceDataCapacity != initialTotalCap {
		t.Fatalf("instanceDataCapacity did not shrink: got %d, want %d", renderer.core.instanceDataCapacity, initialTotalCap)
	}
}

type textureWriteCountingQueue struct {
	gpu.Queue
	writes int
}

func (q *textureWriteCountingQueue) WriteTexture(target gpu.TexelCopyTextureInfo, data []byte, layout gpu.TexelCopyBufferLayout, size gpu.Extent3d) {
	q.writes++
	q.Queue.WriteTexture(target, data, layout, size)
}

func BenchmarkWgpuRenderer_TextureInstanceUpload1MiBRealQueue(b *testing.B) {
	instance := createInstance(gpu.InstanceDescriptor{Backends: gpu.BackendsAll})
	defer instance.Release()
	adapter, err := instance.RequestAdapter(&gpu.RequestAdapterOptions{
		PowerPreference: gpu.PowerPreferenceLowPower,
	})
	if err != nil || adapter == nil {
		b.Skipf("no GPU adapter: %v", err)
	}
	defer adapter.Release()
	device, queue, err := adapter.RequestDevice(&gpu.DeviceDescriptor{
		Label:          "texture_instance_bench_device",
		RequiredLimits: gpu.DownlevelDefaults().UsingResolution(adapter.Limits()).UsingAlignment(adapter.Limits()),
	})
	if err != nil {
		b.Fatalf("RequestDevice failed: %v", err)
	}
	defer queue.Release()
	defer device.Release()

	cq := &textureWriteCountingQueue{Queue: queue}
	maxDim := min(device.Limits().MaxTextureDimension2D, uint32(2048))
	instData, capBytes := wgpuRendererCoreCreateInstanceTexture(device, initialTextureInstanceCapacity, maxDim)
	defer instData.release()
	layouts := wgpuRendererCoreCreateBindGroupLayouts(device, true)
	defer layouts.release()

	core := &wgpuRendererCore{
		resources: wgpuResources{
			device:           device,
			queue:            cq,
			bindGroupLayouts: layouts,
			instanceData:     instData,
		},
		instanceDataCapacity:    capBytes,
		maxInstanceDataSize:     min(uint64(maxDim)*uint64(maxDim)*instanceTextureTexelSize, maxInstanceBufferSize),
		instanceDataAlignment:   instanceTextureTexelSize,
		usesTextureInstanceData: true,
	}

	quadCount := (1024 * 1024) / int(unsafe.Sizeof(gpui.Quad{}))
	scene := buildAllPrimitivesScene(quadCount)

	var offset uint64
	if _, err := core.writeInstances(&scene, &offset); err != nil {
		b.Fatalf("warmup writeInstances failed: %v", err)
	}

	cq.writes = 0
	b.ResetTimer()
	for range b.N {
		offset = 0
		if _, err := core.writeInstances(&scene, &offset); err != nil {
			b.Fatalf("writeInstances failed: %v", err)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(cq.writes)/float64(b.N), "writes/op")
}
