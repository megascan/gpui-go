//go:build linux

package wgpu

import (
	"strings"
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/render/wgpu/internal/gpu"
)

type countingStats struct {
	bindGroupsCreated  []string
	bindGroupsReleased []string
	buffersCreated     []string
	bufferSizes        map[string]uint64
	buffersReleased    []string
	texturesCreated    []string
	texturesReleased   []string
	writeBuffers       []string
}

func (s *countingStats) reset() {
	s.bindGroupsCreated = nil
	s.bindGroupsReleased = nil
	s.buffersCreated = nil
	s.bufferSizes = map[string]uint64{}
	s.buffersReleased = nil
	s.texturesCreated = nil
	s.texturesReleased = nil
	s.writeBuffers = nil
}

type countingDevice struct {
	gpu.Device
	stats *countingStats
}

type countingQueue struct {
	gpu.Queue
	stats *countingStats
}

type countingBindGroup struct {
	gpu.BindGroup
	label string
	stats *countingStats
}

func (g *countingBindGroup) Release() {
	g.stats.bindGroupsReleased = append(g.stats.bindGroupsReleased, g.label)
	g.BindGroup.Release()
}

type countingBuffer struct {
	gpu.Buffer
	label string
	stats *countingStats
}

func (b *countingBuffer) Release() {
	b.stats.buffersReleased = append(b.stats.buffersReleased, b.label)
	b.Buffer.Release()
}

type countingTexture struct {
	gpu.Texture
	label string
	stats *countingStats
}

func (t *countingTexture) CreateView(descriptor *gpu.TextureViewDescriptor) gpu.TextureView {
	return &countingTextureView{
		TextureView: t.Texture.CreateView(descriptor),
		label:       t.label,
	}
}

func (t *countingTexture) Release() {
	t.stats.texturesReleased = append(t.stats.texturesReleased, t.label)
	t.Texture.Release()
}

type countingTextureView struct {
	gpu.TextureView
	label string
}

type countingCommandEncoder struct {
	gpu.CommandEncoder
}

type countingRenderPass struct {
	gpu.RenderPass
}

func unwrapBuffer(b gpu.Buffer) gpu.Buffer {
	if cb, ok := b.(*countingBuffer); ok {
		return cb.Buffer
	}
	return b
}

func unwrapBindGroup(g gpu.BindGroup) gpu.BindGroup {
	if cg, ok := g.(*countingBindGroup); ok {
		return cg.BindGroup
	}
	return g
}

func unwrapTexture(t gpu.Texture) gpu.Texture {
	if ct, ok := t.(*countingTexture); ok {
		return ct.Texture
	}
	return t
}

func unwrapTextureView(v gpu.TextureView) gpu.TextureView {
	if cv, ok := v.(*countingTextureView); ok {
		return cv.TextureView
	}
	return v
}

func (d *countingDevice) CreateBuffer(descriptor *gpu.BufferDescriptor) gpu.Buffer {
	buf := d.Device.CreateBuffer(descriptor)
	d.stats.buffersCreated = append(d.stats.buffersCreated, descriptor.Label)
	if d.stats.bufferSizes == nil {
		d.stats.bufferSizes = map[string]uint64{}
	}
	d.stats.bufferSizes[descriptor.Label] = descriptor.Size
	return &countingBuffer{Buffer: buf, label: descriptor.Label, stats: d.stats}
}

func (d *countingDevice) CreateTexture(descriptor *gpu.TextureDescriptor) gpu.Texture {
	tex := d.Device.CreateTexture(descriptor)
	d.stats.texturesCreated = append(d.stats.texturesCreated, descriptor.Label)
	return &countingTexture{Texture: tex, label: descriptor.Label, stats: d.stats}
}

func (d *countingDevice) CreateBindGroup(descriptor *gpu.BindGroupDescriptor) gpu.BindGroup {
	entries := make([]gpu.BindGroupEntry, len(descriptor.Entries))
	for i, e := range descriptor.Entries {
		e.Resource.Buffer = unwrapBuffer(e.Resource.Buffer)
		e.Resource.TextureView = unwrapTextureView(e.Resource.TextureView)
		entries[i] = e
	}
	unwrapped := *descriptor
	unwrapped.Entries = entries
	bg := d.Device.CreateBindGroup(&unwrapped)
	d.stats.bindGroupsCreated = append(d.stats.bindGroupsCreated, descriptor.Label)
	return &countingBindGroup{BindGroup: bg, label: descriptor.Label, stats: d.stats}
}

func (d *countingDevice) CreateCommandEncoder(descriptor *gpu.CommandEncoderDescriptor) gpu.CommandEncoder {
	return &countingCommandEncoder{CommandEncoder: d.Device.CreateCommandEncoder(descriptor)}
}

func (q *countingQueue) WriteBuffer(buffer gpu.Buffer, offset uint64, data []byte) {
	if cb, ok := buffer.(*countingBuffer); ok {
		q.stats.writeBuffers = append(q.stats.writeBuffers, cb.label)
	}
	q.Queue.WriteBuffer(unwrapBuffer(buffer), offset, data)
}

func (q *countingQueue) WriteTexture(texture gpu.TexelCopyTextureInfo, data []byte, layout gpu.TexelCopyBufferLayout, size gpu.Extent3d) {
	texture.Texture = unwrapTexture(texture.Texture)
	q.Queue.WriteTexture(texture, data, layout, size)
}

func (e *countingCommandEncoder) BeginRenderPass(descriptor *gpu.RenderPassDescriptor) gpu.RenderPass {
	unwrapped := *descriptor
	attachments := make([]gpu.RenderPassColorAttachment, len(descriptor.ColorAttachments))
	for i, a := range descriptor.ColorAttachments {
		a.View = unwrapTextureView(a.View)
		a.ResolveTarget = unwrapTextureView(a.ResolveTarget)
		attachments[i] = a
	}
	unwrapped.ColorAttachments = attachments
	if descriptor.DepthStencilAttachment != nil {
		ds := *descriptor.DepthStencilAttachment
		ds.View = unwrapTextureView(ds.View)
		unwrapped.DepthStencilAttachment = &ds
	}
	return &countingRenderPass{RenderPass: e.CommandEncoder.BeginRenderPass(&unwrapped)}
}

func (e *countingCommandEncoder) CopyTextureToBuffer(source gpu.TexelCopyTextureInfo, destination gpu.TexelCopyBufferInfo, size gpu.Extent3d) {
	source.Texture = unwrapTexture(source.Texture)
	destination.Buffer = unwrapBuffer(destination.Buffer)
	e.CommandEncoder.CopyTextureToBuffer(source, destination, size)
}

func (p *countingRenderPass) SetBindGroup(index uint32, group gpu.BindGroup, offsets []uint32) {
	p.RenderPass.SetBindGroup(index, unwrapBindGroup(group), offsets)
}

type textureInstanceAdapter struct {
	gpu.Adapter
}

func (a *textureInstanceAdapter) GetInfo() gpu.AdapterInfo {
	info := a.Adapter.GetInfo()
	info.Backend = gpu.BackendGl
	return info
}

func (a *textureInstanceAdapter) GetDownlevelCapabilities() gpu.DownlevelCapabilities {
	return gpu.DownlevelCapabilities{}
}

func newCountingHeadlessRenderer(t *testing.T, textureMode bool) (*WgpuHeadlessRenderer, *countingStats) {
	t.Helper()
	baseCtx, targetFormat, err := wgpuContextNewHeadless()
	if err != nil {
		if strings.Contains(err.Error(), "No usable headless GPU adapter found") {
			t.Skipf("no GPU adapter: %v", err)
		}
		t.Fatal(err)
	}
	stats := &countingStats{bufferSizes: map[string]uint64{}}
	ctx := *baseCtx
	ctx.Device = &countingDevice{Device: baseCtx.Device, stats: stats}
	ctx.Queue = &countingQueue{Queue: baseCtx.Queue, stats: stats}
	if textureMode {
		ctx.Adapter = &textureInstanceAdapter{Adapter: baseCtx.Adapter}
	}
	atlas := WgpuAtlasFromContext(&ctx)
	core := newWgpuRendererCore(&ctx, atlas, targetFormat, gpu.CompositeAlphaModeOpaque)
	renderer := &WgpuHeadlessRenderer{
		context:                 &ctx,
		core:                    core,
		observedErrorGeneration: ctx.Errors().CurrentGeneration(),
	}
	t.Cleanup(renderer.Destroy)
	return renderer, stats
}

func solidShadow(x, y, width, height float32, color gpui.Hsla) gpui.Shadow {
	bounds := gpui.Bounds[gpui.ScaledPixels]{
		Origin: gpui.Point[gpui.ScaledPixels]{X: gpui.ScaledPixels(x), Y: gpui.ScaledPixels(y)},
		Size:   gpui.Size[gpui.ScaledPixels]{Width: gpui.ScaledPixels(width), Height: gpui.ScaledPixels(height)},
	}
	return gpui.Shadow{
		Order:       1,
		BlurRadius:  2,
		Bounds:      bounds,
		ContentMask: gpui.ContentMask[gpui.ScaledPixels]{Bounds: bounds},
		Color:       color,
	}
}

func TestWgpuRenderer_StorageSteadyStateZeroBindGroupFFI(t *testing.T) {
	renderer, stats := newCountingHeadlessRenderer(t, false)
	if renderer.core.usesTextureInstanceData {
		t.Fatal("expected storage-buffer mode")
	}

	storage := renderer.core.resources.instanceData.storage
	if storage == nil {
		t.Fatal("expected storage instance buffers")
	}
	if storage.totalCapacity > 2*1024*1024 {
		t.Fatalf("initial storage capacity %d exceeds 2 MiB", storage.totalCapacity)
	}
	for _, b := range []instanceBuffer{
		storage.quads, storage.shadows, storage.pathTiles, storage.pathCurves, storage.pathPaints,
		storage.underlines, storage.monochromeSprites, storage.subpixelSprites, storage.polychromeSprites,
	} {
		if b.capacity < 4*1024 || b.capacity > 64*1024 {
			t.Fatalf("buffer %s initial capacity %d outside [4 KiB, 64 KiB]", b.label, b.capacity)
		}
	}

	var scene gpui.Scene
	scene.InsertPrimitive(solidQuad(0, 0, 16, 16, gpui.Red()))
	scene.Finish()

	if err := renderer.RenderScene(&scene, deviceSize(32, 32)); err != nil {
		t.Fatal(err)
	}

	stats.reset()
	renderer.core.resources.device.PushErrorScope(gpu.ErrorFilterValidation)
	for i := range 3 {
		var frameScene gpui.Scene
		for j := range i + 1 {
			frameScene.InsertPrimitive(solidQuad(float32(j*8), 0, 8, 16, gpui.Blue()))
		}
		frameScene.Finish()
		if err := renderer.RenderScene(&frameScene, deviceSize(32, 32)); err != nil {
			t.Fatal(err)
		}
	}
	if err := renderer.core.resources.device.PopErrorScope(); err != nil {
		t.Fatalf("unexpected WebGPU validation error: %v", err)
	}

	if len(stats.bindGroupsCreated) != 0 {
		t.Fatalf("steady-state storage frames created bind groups: %v", stats.bindGroupsCreated)
	}
	if len(stats.bindGroupsReleased) != 0 {
		t.Fatalf("steady-state storage frames released bind groups: %v", stats.bindGroupsReleased)
	}
	for _, label := range stats.writeBuffers {
		if label != "globals_buffer" && label != "quads_instance_buffer" {
			t.Fatalf("unexpected WriteBuffer for empty primitive stream: %s", label)
		}
	}
}

func TestWgpuRenderer_TextureSteadyStateZeroBindGroupFFI(t *testing.T) {
	renderer, stats := newCountingHeadlessRenderer(t, true)
	if !renderer.core.usesTextureInstanceData {
		t.Fatal("expected texture-instance mode")
	}

	var scene gpui.Scene
	scene.InsertPrimitive(solidQuad(0, 0, 16, 16, gpui.Red()))
	scene.InsertPrimitive(solidQuad(16, 0, 16, 16, gpui.Blue()))
	scene.Finish()

	img, err := renderer.RenderSceneToImage(&scene, deviceSize(32, 16))
	if err != nil {
		t.Fatal(err)
	}
	assertPixel(t, img, 8, 8, red)
	assertPixel(t, img, 24, 8, blue)

	stats.reset()
	renderer.core.resources.device.PushErrorScope(gpu.ErrorFilterValidation)
	for i := range 3 {
		var frameScene gpui.Scene
		for j := range i + 1 {
			frameScene.InsertPrimitive(solidQuad(float32(j*8), 0, 8, 16, gpui.Red()))
		}
		frameScene.Finish()
		if err := renderer.RenderScene(&frameScene, deviceSize(32, 16)); err != nil {
			t.Fatal(err)
		}
	}
	if err := renderer.core.resources.device.PopErrorScope(); err != nil {
		t.Fatalf("unexpected WebGPU validation error: %v", err)
	}

	if len(stats.bindGroupsCreated) != 0 {
		t.Fatalf("steady-state texture frames created bind groups: %v", stats.bindGroupsCreated)
	}
	if len(stats.bindGroupsReleased) != 0 {
		t.Fatalf("steady-state texture frames released bind groups: %v", stats.bindGroupsReleased)
	}
}

func TestWgpuRenderer_StorageMidFrameGrowthRecreatesOnlyAffectedBindGroup(t *testing.T) {
	renderer, stats := newCountingHeadlessRenderer(t, false)
	size := deviceSize(64, 32)

	var warmup gpui.Scene
	warmup.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	warmup.InsertPrimitive(solidShadow(36, 4, 20, 20, gpui.Blue()))
	warmup.Finish()
	if err := renderer.RenderScene(&warmup, size); err != nil {
		t.Fatal(err)
	}

	origQuadsBG := renderer.core.resources.instanceBindGroups.quads
	origQuadsBuf := renderer.core.resources.instanceData.storage.quads.buffer
	origShadowsBG := renderer.core.resources.instanceBindGroups.shadows

	stats.reset()
	var growScene gpui.Scene
	growScene.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	for range 200 {
		growScene.InsertPrimitive(solidShadow(36, 4, 20, 20, gpui.Blue()))
	}
	growScene.Finish()

	renderer.core.resources.device.PushErrorScope(gpu.ErrorFilterValidation)
	img, err := renderer.RenderSceneToImage(&growScene, size)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.core.resources.device.PopErrorScope(); err != nil {
		t.Fatalf("unexpected WebGPU validation error after growth: %v", err)
	}

	if renderer.core.resources.instanceBindGroups.quads != origQuadsBG {
		t.Fatal("quads bind group should not be recreated when shadows grows")
	}
	if renderer.core.resources.instanceData.storage.quads.buffer != origQuadsBuf {
		t.Fatal("quads buffer should not be recreated when shadows grows")
	}
	if renderer.core.resources.instanceBindGroups.shadows == origShadowsBG {
		t.Fatal("shadows bind group should be recreated when shadows grows")
	}
	if len(stats.bindGroupsCreated) != 1 || stats.bindGroupsCreated[0] != "shadows_bind_group" {
		t.Fatalf("expected only shadows_bind_group created, got %v", stats.bindGroupsCreated)
	}
	if len(stats.bindGroupsReleased) != 1 || stats.bindGroupsReleased[0] != "shadows_bind_group" {
		t.Fatalf("expected only shadows_bind_group released, got %v", stats.bindGroupsReleased)
	}

	var instanceBuffersCreated, instanceBuffersReleased []string
	for _, label := range stats.buffersCreated {
		if strings.HasSuffix(label, "_instance_buffer") {
			instanceBuffersCreated = append(instanceBuffersCreated, label)
		}
	}
	for _, label := range stats.buffersReleased {
		if strings.HasSuffix(label, "_instance_buffer") {
			instanceBuffersReleased = append(instanceBuffersReleased, label)
		}
	}
	if len(instanceBuffersCreated) != 1 || instanceBuffersCreated[0] != "shadows_instance_buffer" {
		t.Fatalf("expected only shadows_instance_buffer created, got %v", instanceBuffersCreated)
	}
	if len(instanceBuffersReleased) != 1 || instanceBuffersReleased[0] != "shadows_instance_buffer" {
		t.Fatalf("expected only shadows_instance_buffer released, got %v", instanceBuffersReleased)
	}

	assertPixel(t, img, 16, 16, red)

	stats.reset()
	if err := renderer.RenderScene(&growScene, size); err != nil {
		t.Fatal(err)
	}
	if len(stats.bindGroupsCreated) != 0 || len(stats.bindGroupsReleased) != 0 {
		t.Fatalf("expected 0 bind group FFI calls after growth, created=%v released=%v", stats.bindGroupsCreated, stats.bindGroupsReleased)
	}
}

func TestWgpuRenderer_TextureGrowthRecreatesPersistentBindGroups(t *testing.T) {
	renderer, stats := newCountingHeadlessRenderer(t, true)
	size := deviceSize(64, 32)

	var warmup gpui.Scene
	warmup.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	warmup.Finish()
	if err := renderer.RenderScene(&warmup, size); err != nil {
		t.Fatal(err)
	}

	renderer.core.instanceDataCapacity = 512

	stats.reset()
	var growScene gpui.Scene
	growScene.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	for range 10 {
		growScene.InsertPrimitive(solidQuad(32, 0, 32, 32, gpui.Blue()))
	}
	growScene.Finish()

	renderer.core.resources.device.PushErrorScope(gpu.ErrorFilterValidation)
	img, err := renderer.RenderSceneToImage(&growScene, size)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.core.resources.device.PopErrorScope(); err != nil {
		t.Fatalf("unexpected WebGPU validation error after texture growth: %v", err)
	}

	assertPixel(t, img, 16, 16, red)
	assertPixel(t, img, 48, 16, blue)

	if len(stats.bindGroupsCreated) != 2 {
		t.Fatalf("expected 2 texture bind groups recreated on growth, got %v", stats.bindGroupsCreated)
	}
	if len(stats.bindGroupsReleased) != 2 {
		t.Fatalf("expected 2 texture bind groups released on growth, got %v", stats.bindGroupsReleased)
	}

	stats.reset()
	if err := renderer.RenderScene(&growScene, size); err != nil {
		t.Fatal(err)
	}
	if len(stats.bindGroupsCreated) != 0 || len(stats.bindGroupsReleased) != 0 {
		t.Fatalf("expected 0 bind group FFI calls after texture growth, created=%v released=%v", stats.bindGroupsCreated, stats.bindGroupsReleased)
	}
}

func TestWgpuRenderer_StorageGrowthEnforcesMemoryLimits(t *testing.T) {
	renderer, _ := newCountingHeadlessRenderer(t, false)
	size := deviceSize(32, 32)

	renderer.core.maxInstanceDataSize = renderer.core.resources.instanceData.storage.totalCapacity + 1024

	var tooLarge gpui.Scene
	for range 500 {
		tooLarge.InsertPrimitive(solidQuad(0, 0, 8, 8, gpui.Red()))
	}
	tooLarge.Finish()

	err := renderer.RenderScene(&tooLarge, size)
	if err == nil {
		t.Fatal("expected error when storage buffer growth exceeds maxInstanceDataSize")
	}
	if !strings.Contains(err.Error(), "scene too large:") {
		t.Fatalf("unexpected error format: %v", err)
	}

	var valid gpui.Scene
	valid.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Blue()))
	valid.Finish()
	renderer.core.resources.device.PushErrorScope(gpu.ErrorFilterValidation)
	img, err := renderer.RenderSceneToImage(&valid, size)
	if err != nil {
		t.Fatalf("renderer should remain usable after rejected growth: %v", err)
	}
	if err := renderer.core.resources.device.PopErrorScope(); err != nil {
		t.Fatalf("unexpected WebGPU validation error after rejected growth: %v", err)
	}
	assertPixel(t, img, 16, 16, blue)
}

type recoverFakeSurface struct {
	gpu.Surface
	format gpu.TextureFormat
}

func (s *recoverFakeSurface) GetCapabilities(gpu.Adapter) gpu.SurfaceCapabilities {
	return gpu.SurfaceCapabilities{
		Formats:      []gpu.TextureFormat{s.format},
		PresentModes: []gpu.PresentMode{gpu.PresentModeFifo},
		AlphaModes:   []gpu.CompositeAlphaMode{gpu.CompositeAlphaModeOpaque},
		Usages:       gpu.TextureUsagesRenderAttachment,
	}
}

func (s *recoverFakeSurface) Configure(gpu.Device, *gpu.SurfaceConfiguration) {}

func (s *recoverFakeSurface) Release() {}

type recoverFakeInstance struct {
	gpu.Instance
	format gpu.TextureFormat
}

func (i *recoverFakeInstance) CreateSurface(gpu.SurfaceTarget) (gpu.Surface, error) {
	return &recoverFakeSurface{format: i.format}, nil
}

func TestWgpuRenderer_RecoverReleasesPersistentBuffersAndBindGroups(t *testing.T) {
	baseCtx, targetFormat, err := wgpuContextNewHeadless()
	if err != nil {
		if strings.Contains(err.Error(), "No usable headless GPU adapter found") {
			t.Skipf("no GPU adapter: %v", err)
		}
		t.Fatal(err)
	}

	stats := &countingStats{bufferSizes: map[string]uint64{}}
	ctx := *baseCtx
	ctx.Instance = &recoverFakeInstance{Instance: baseCtx.Instance, format: targetFormat}
	ctx.Device = &countingDevice{Device: baseCtx.Device, stats: stats}
	ctx.Queue = &countingQueue{Queue: baseCtx.Queue, stats: stats}
	gpuCtx := &GPUContext{Context: &ctx}

	config := WgpuSurfaceConfig{Size: deviceSize(32, 32)}
	atlas := WgpuAtlasFromContext(&ctx)
	renderer, err := newWgpuRendererInternal(gpuCtx, &ctx, &recoverFakeSurface{format: targetFormat}, config, true, gpuiutil.None[CompositorGPUHint](), atlas)
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.Destroy()

	initialBindGroups := len(stats.bindGroupsCreated)
	initialBuffers := len(stats.buffersCreated)
	if initialBindGroups != 8 {
		t.Fatalf("expected 8 initial bind groups (1 globals + 7 instance), got %d: %v", initialBindGroups, stats.bindGroupsCreated)
	}
	if initialBuffers != 10 {
		t.Fatalf("expected 10 initial buffers (1 globals + 9 storage), got %d: %v", initialBuffers, stats.buffersCreated)
	}

	stats.reset()
	if err := renderer.Recover(gpui.RawWindowHandle{Kind: gpui.RawWindowHandleWayland}); err != nil {
		t.Fatalf("Recover failed: %v", err)
	}

	if len(stats.bindGroupsReleased) != initialBindGroups {
		t.Fatalf("expected %d bind groups released on Recover, got %d: %v", initialBindGroups, len(stats.bindGroupsReleased), stats.bindGroupsReleased)
	}
	if len(stats.buffersReleased) != initialBuffers {
		t.Fatalf("expected %d buffers released on Recover, got %d: %v", initialBuffers, len(stats.buffersReleased), stats.buffersReleased)
	}
	if len(stats.bindGroupsCreated) != initialBindGroups {
		t.Fatalf("expected %d fresh bind groups created on Recover, got %d", initialBindGroups, len(stats.bindGroupsCreated))
	}
	if len(stats.buffersCreated) != initialBuffers {
		t.Fatalf("expected %d fresh buffers created on Recover, got %d", initialBuffers, len(stats.buffersCreated))
	}

	target := ctx.Device.CreateTexture(&gpu.TextureDescriptor{
		Label:         "recover_render_target",
		Size:          gpu.Extent3d{Width: 32, Height: 32, DepthOrArrayLayers: 1},
		MipLevelCount: 1,
		SampleCount:   1,
		Dimension:     gpu.TextureDimensionD2,
		Format:        targetFormat,
		Usage:         gpu.TextureUsagesRenderAttachment,
	})
	defer target.Release()
	targetView := target.CreateView(nil)
	defer targetView.Release()

	var scene gpui.Scene
	scene.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	scene.Finish()

	stats.reset()
	ctx.Device.PushErrorScope(gpu.ErrorFilterValidation)
	if _, err := renderer.core().renderFrame(&scene, targetView, deviceSize(32, 32), gpu.ColorBlack); err != nil {
		t.Fatalf("renderFrame after Recover failed: %v", err)
	}
	if err := ctx.Device.PopErrorScope(); err != nil {
		t.Fatalf("WebGPU validation error after Recover: %v", err)
	}
	if len(stats.bindGroupsCreated) != 0 || len(stats.bindGroupsReleased) != 0 {
		t.Fatalf("expected 0 bind group FFI calls after Recover, created=%v released=%v", stats.bindGroupsCreated, stats.bindGroupsReleased)
	}
}

func TestWgpuRenderer_StoragePathGrowthRecreatesOnlyPathTilesBindGroup(t *testing.T) {
	renderer, stats := newCountingHeadlessRenderer(t, false)
	size := deviceSize(64, 32)

	builder := gpui.PathBuilderFill()
	builder.MoveTo(gpui.NewPoint(gpui.Px(34), gpui.Px(4)))
	builder.LineTo(gpui.NewPoint(gpui.Px(60), gpui.Px(4)))
	builder.LineTo(gpui.NewPoint(gpui.Px(60), gpui.Px(28)))
	builder.LineTo(gpui.NewPoint(gpui.Px(34), gpui.Px(28)))
	builder.Close()
	builtPath, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	mask := gpui.ContentMask[gpui.Pixels]{
		Bounds: gpui.Bounds[gpui.Pixels]{
			Origin: gpui.NewPoint(gpui.Px(0), gpui.Px(0)),
			Size:   gpui.NewSize(gpui.Px(64), gpui.Px(32)),
		},
	}
	painted := gpui.NewPaintedPath(builtPath, 1, mask, gpui.SolidBackground(gpui.Blue()))

	var warmup gpui.Scene
	warmup.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	warmup.InsertPrimitive(painted)
	warmup.Finish()
	if err := renderer.RenderScene(&warmup, size); err != nil {
		t.Fatal(err)
	}

	origQuadsBG := renderer.core.resources.instanceBindGroups.quads
	origPathTilesBG := renderer.core.resources.instanceBindGroups.pathTiles

	stats.reset()
	var growScene gpui.Scene
	growScene.InsertPrimitive(solidQuad(0, 0, 32, 32, gpui.Red()))
	for range 400 {
		growScene.InsertPrimitive(painted)
	}
	growScene.Finish()

	renderer.core.resources.device.PushErrorScope(gpu.ErrorFilterValidation)
	img, err := renderer.RenderSceneToImage(&growScene, size)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.core.resources.device.PopErrorScope(); err != nil {
		t.Fatalf("unexpected WebGPU validation error after path growth: %v", err)
	}

	if renderer.core.resources.instanceBindGroups.quads != origQuadsBG {
		t.Fatal("quads bind group should not be recreated when path buffers grow")
	}
	if renderer.core.resources.instanceBindGroups.pathTiles == origPathTilesBG {
		t.Fatal("path_tiles bind group should be recreated when path buffers grow")
	}
	if len(stats.bindGroupsCreated) != 1 || stats.bindGroupsCreated[0] != "path_tiles_bind_group" {
		t.Fatalf("expected only path_tiles_bind_group created once, got %v", stats.bindGroupsCreated)
	}
	if len(stats.bindGroupsReleased) != 1 || stats.bindGroupsReleased[0] != "path_tiles_bind_group" {
		t.Fatalf("expected only path_tiles_bind_group released once, got %v", stats.bindGroupsReleased)
	}
	assertPixel(t, img, 16, 16, red)
	assertPixel(t, img, 48, 16, blue)
}
