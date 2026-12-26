//go:build linux || js

package wgpu

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/render/wgpu/internal/gpu"
)

type recordedTextureWrite struct {
	target gpu.TexelCopyTextureInfo
	layout gpu.TexelCopyBufferLayout
	size   gpu.Extent3d
	data   []byte
}

type recordingTextureView struct {
	gpu.TextureView
	released bool
}

func (v *recordingTextureView) Release() { v.released = true }

type recordingBindGroup struct {
	gpu.BindGroup
	released bool
}

func (b *recordingBindGroup) Release() { b.released = true }

type recordingBindGroupLayout struct {
	gpu.BindGroupLayout
}

func (l *recordingBindGroupLayout) Release() {}

type recordingBuffer struct {
	gpu.Buffer
}

func (b *recordingBuffer) Release() {}

type recordingSampler struct {
	gpu.Sampler
}

func (s *recordingSampler) Release() {}

type recordingTexture struct {
	gpu.Texture
	width     uint32
	height    uint32
	format    gpu.TextureFormat
	pixels    []byte
	destroyed bool
	released  bool
}

func (t *recordingTexture) CreateView(*gpu.TextureViewDescriptor) gpu.TextureView {
	return &recordingTextureView{}
}

func (t *recordingTexture) Width() uint32 { return t.width }

func (t *recordingTexture) Height() uint32 { return t.height }

func (t *recordingTexture) Format() gpu.TextureFormat { return t.format }

func (t *recordingTexture) Destroy() { t.destroyed = true }

func (t *recordingTexture) Release() { t.released = true }

type recordingDevice struct {
	gpu.Device
	limits        gpu.Limits
	allocatePixel bool
}

func (d *recordingDevice) Limits() gpu.Limits { return d.limits }

func (d *recordingDevice) CreateTexture(desc *gpu.TextureDescriptor) gpu.Texture {
	tex := &recordingTexture{
		width:  desc.Size.Width,
		height: desc.Size.Height,
		format: desc.Format,
	}
	if d.allocatePixel {
		tex.pixels = make([]byte, uint64(desc.Size.Width)*uint64(desc.Size.Height)*instanceTextureTexelSize)
	}
	return tex
}

func (d *recordingDevice) CreateBindGroup(*gpu.BindGroupDescriptor) gpu.BindGroup {
	return &recordingBindGroup{}
}

type recordingQueue struct {
	gpu.Queue
	writes         []recordedTextureWrite
	writeCount     int
	recordWrites   bool
	applyToTexture bool
	bufferWrites   int
	t              testing.TB
}

func (q *recordingQueue) WriteBuffer(_ gpu.Buffer, _ uint64, _ []byte) {
	q.bufferWrites++
}

func (q *recordingQueue) WriteTexture(target gpu.TexelCopyTextureInfo, data []byte, layout gpu.TexelCopyBufferLayout, size gpu.Extent3d) {
	q.writeCount++
	if q.recordWrites {
		copied := make([]byte, len(data))
		copy(copied, data)
		q.writes = append(q.writes, recordedTextureWrite{
			target: target,
			layout: layout,
			size:   size,
			data:   copied,
		})
	}
	if !q.applyToTexture {
		return
	}
	tex, ok := target.Texture.(*recordingTexture)
	if !ok {
		return
	}
	rowBytes := uint64(size.Width) * instanceTextureTexelSize
	stride := uint64(layout.BytesPerRow)
	if stride == 0 {
		stride = rowBytes
	}
	if size.Width == 0 || size.Height == 0 {
		return
	}
	needed := stride*uint64(size.Height-1) + rowBytes
	if layout.Offset+needed > uint64(len(data)) || target.Origin.X+size.Width > tex.width || target.Origin.Y+size.Height > tex.height {
		if q.t != nil {
			q.t.Fatalf("WriteTexture overrun: origin=(%d,%d) size=(%d,%d) tex=(%d,%d) data=%d needed=%d",
				target.Origin.X, target.Origin.Y, size.Width, size.Height, tex.width, tex.height, len(data), needed)
		}
		return
	}
	texRowBytes := uint64(tex.width) * instanceTextureTexelSize
	for row := range uint64(size.Height) {
		srcStart := layout.Offset + row*stride
		dstStart := (uint64(target.Origin.Y)+row)*texRowBytes + uint64(target.Origin.X)*instanceTextureTexelSize
		copy(tex.pixels[dstStart:dstStart+rowBytes], data[srcStart:srcStart+rowBytes])
	}
}

func newTextureInstanceCore(t testing.TB, width, height, maxDim uint32, recordWrites, applyToTexture bool) (*wgpuRendererCore, *recordingQueue, *recordingTexture) {
	limits := gpu.DownlevelWebGL2Defaults()
	limits.MaxTextureDimension2D = maxDim
	dev := &recordingDevice{limits: limits, allocatePixel: applyToTexture}
	q := &recordingQueue{
		recordWrites:   recordWrites,
		applyToTexture: applyToTexture,
		t:              t,
	}
	tex := &recordingTexture{
		width:  width,
		height: height,
		format: gpu.TextureFormatRgba32Uint,
	}
	if applyToTexture {
		tex.pixels = make([]byte, uint64(width)*uint64(height)*instanceTextureTexelSize)
	}
	capacity := uint64(width) * uint64(height) * instanceTextureTexelSize
	maxSize := min(uint64(maxDim)*uint64(maxDim)*instanceTextureTexelSize, maxInstanceBufferSize)
	core := &wgpuRendererCore{
		resources: wgpuResources{
			device:           dev,
			queue:            q,
			globalsBuffer:    &recordingBuffer{},
			globalsBindGroup: &recordingBindGroup{},
			atlasSampler:     &recordingSampler{},
			bindGroupLayouts: wgpuBindGroupLayouts{
				globals:   &recordingBindGroupLayout{},
				instances: &recordingBindGroupLayout{},
				pathTiles: &recordingBindGroupLayout{},
				texture:   &recordingBindGroupLayout{},
				surfaces:  &recordingBindGroupLayout{},
			},
			instanceData: instanceData{
				texture: tex,
				view:    &recordingTextureView{},
				width:   width,
				height:  height,
			},
		},
		instanceDataCapacity:    capacity,
		maxInstanceDataSize:     maxSize,
		instanceDataAlignment:   instanceTextureTexelSize,
		usesTextureInstanceData: true,
	}
	return core, q, tex
}

func patternBytes(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte((i*31 + 17) & 0xff)
	}
	return out
}

func TestWgpuRenderer_WriteInstanceTextureMultiRowBatching(t *testing.T) {
	t.Run("offset_zero_multi_row_plus_trailing_partial", func(t *testing.T) {
		core, q, tex := newTextureInstanceCore(t, 4, 8, 64, true, true)
		data := patternBytes(int(14 * instanceTextureTexelSize))
		core.writeInstanceTexture(0, data)

		if len(q.writes) != 2 {
			t.Fatalf("WriteTexture calls = %d, want 2", len(q.writes))
		}
		first := q.writes[0]
		if first.target.Origin != (gpu.Origin3d{X: 0, Y: 0}) {
			t.Fatalf("first origin = %+v, want (0,0)", first.target.Origin)
		}
		if first.size != (gpu.Extent3d{Width: 4, Height: 3, DepthOrArrayLayers: 1}) {
			t.Fatalf("first size = %+v, want (4,3,1)", first.size)
		}
		if first.layout.BytesPerRow != uint32(4*instanceTextureTexelSize) {
			t.Fatalf("first BytesPerRow = %d, want %d", first.layout.BytesPerRow, 4*instanceTextureTexelSize)
		}

		second := q.writes[1]
		if second.target.Origin != (gpu.Origin3d{X: 0, Y: 3}) {
			t.Fatalf("second origin = %+v, want (0,3)", second.target.Origin)
		}
		if second.size != (gpu.Extent3d{Width: 2, Height: 1, DepthOrArrayLayers: 1}) {
			t.Fatalf("second size = %+v, want (2,1,1)", second.size)
		}
		if second.layout.BytesPerRow != uint32(2*instanceTextureTexelSize) {
			t.Fatalf("second BytesPerRow = %d, want %d", second.layout.BytesPerRow, 2*instanceTextureTexelSize)
		}

		if !bytes.Equal(tex.pixels[:len(data)], data) {
			t.Fatalf("uploaded texture contents mismatch")
		}
	})

	t.Run("offset_zero_exact_row_multiple", func(t *testing.T) {
		core, q, tex := newTextureInstanceCore(t, 4, 8, 64, true, true)
		data := patternBytes(int(16 * instanceTextureTexelSize))
		core.writeInstanceTexture(0, data)

		if len(q.writes) != 1 {
			t.Fatalf("WriteTexture calls = %d, want 1", len(q.writes))
		}
		w := q.writes[0]
		if w.target.Origin != (gpu.Origin3d{X: 0, Y: 0}) {
			t.Fatalf("origin = %+v, want (0,0)", w.target.Origin)
		}
		if w.size != (gpu.Extent3d{Width: 4, Height: 4, DepthOrArrayLayers: 1}) {
			t.Fatalf("size = %+v, want (4,4,1)", w.size)
		}
		if w.layout.BytesPerRow != uint32(4*instanceTextureTexelSize) {
			t.Fatalf("BytesPerRow = %d, want %d", w.layout.BytesPerRow, 4*instanceTextureTexelSize)
		}
		if !bytes.Equal(tex.pixels[:len(data)], data) {
			t.Fatalf("uploaded texture contents mismatch")
		}
	})

	t.Run("non_zero_offset_leading_full_and_trailing_rows", func(t *testing.T) {
		core, q, tex := newTextureInstanceCore(t, 4, 8, 64, true, true)
		offset := 2 * instanceTextureTexelSize
		data := patternBytes(int(11 * instanceTextureTexelSize))
		core.writeInstanceTexture(offset, data)

		if len(q.writes) != 3 {
			t.Fatalf("WriteTexture calls = %d, want 3", len(q.writes))
		}
		if q.writes[0].target.Origin != (gpu.Origin3d{X: 2, Y: 0}) || q.writes[0].size != (gpu.Extent3d{Width: 2, Height: 1, DepthOrArrayLayers: 1}) {
			t.Fatalf("leading write = origin %+v size %+v, want (2,0) (2,1,1)", q.writes[0].target.Origin, q.writes[0].size)
		}
		if q.writes[1].target.Origin != (gpu.Origin3d{X: 0, Y: 1}) || q.writes[1].size != (gpu.Extent3d{Width: 4, Height: 2, DepthOrArrayLayers: 1}) {
			t.Fatalf("middle write = origin %+v size %+v, want (0,1) (4,2,1)", q.writes[1].target.Origin, q.writes[1].size)
		}
		if q.writes[1].layout.BytesPerRow != uint32(4*instanceTextureTexelSize) {
			t.Fatalf("middle BytesPerRow = %d, want %d", q.writes[1].layout.BytesPerRow, 4*instanceTextureTexelSize)
		}
		if q.writes[2].target.Origin != (gpu.Origin3d{X: 0, Y: 3}) || q.writes[2].size != (gpu.Extent3d{Width: 1, Height: 1, DepthOrArrayLayers: 1}) {
			t.Fatalf("trailing write = origin %+v size %+v, want (0,3) (1,1,1)", q.writes[2].target.Origin, q.writes[2].size)
		}
		if !bytes.Equal(tex.pixels[offset:offset+uint64(len(data))], data) {
			t.Fatalf("uploaded texture contents mismatch")
		}
	})

	t.Run("sub_texel_tail_zero_padded", func(t *testing.T) {
		core, q, tex := newTextureInstanceCore(t, 4, 4, 64, true, true)
		for i := range tex.pixels {
			tex.pixels[i] = 0xaa
		}
		data := patternBytes(int(4*instanceTextureTexelSize) + 7)
		core.writeInstanceTexture(0, data)

		if len(q.writes) != 2 {
			t.Fatalf("WriteTexture calls = %d, want 2", len(q.writes))
		}
		if !bytes.Equal(tex.pixels[:len(data)], data) {
			t.Fatalf("uploaded bytes mismatch")
		}
		var zeros [9]byte
		if !bytes.Equal(tex.pixels[len(data):len(data)+9], zeros[:]) {
			t.Fatalf("trailing sub-texel pad = %x, want zeros", tex.pixels[len(data):len(data)+9])
		}
	})

	t.Run("out_of_bounds_guard", func(t *testing.T) {
		core, q, _ := newTextureInstanceCore(t, 4, 2, 64, true, true)
		data := patternBytes(int(12 * instanceTextureTexelSize))
		if gpuiutil.DebugAssertions {
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("expected panic on out-of-bounds write with DebugAssertions enabled")
				}
			}()
			core.writeInstanceTexture(0, data)
		} else {
			core.writeInstanceTexture(0, data)
			if len(q.writes) != 1 || q.writes[0].size.Height != 2 {
				t.Fatalf("expected clamped in-bounds write before dropping tail, got %+v", q.writes)
			}
		}
	})
}

func buildAllPrimitivesScene(quadCount int) gpui.Scene {
	var scene gpui.Scene
	bounds := gpui.Bounds[gpui.ScaledPixels]{
		Origin: gpui.Point[gpui.ScaledPixels]{X: 1, Y: 2},
		Size:   gpui.Size[gpui.ScaledPixels]{Width: 20, Height: 20},
	}
	mask := gpui.ContentMask[gpui.ScaledPixels]{Bounds: bounds}
	for i := range quadCount {
		q := gpui.Quad{
			Order:       gpui.DrawOrder(i),
			BorderStyle: gpui.BorderStyleSolid,
			Bounds:      bounds,
			ContentMask: mask,
			Background:  gpui.SolidBackground(gpui.Red()),
			BorderColor: gpui.Blue(),
		}
		scene.InsertPrimitive(q)
	}
	scene.InsertPrimitive(gpui.Shadow{
		Order:       gpui.DrawOrder(quadCount + 1),
		BlurRadius:  4,
		Bounds:      bounds,
		ContentMask: mask,
		Color:       gpui.Black(),
	})

	pb := gpui.PathBuilderFill()
	pb.MoveTo(gpui.NewPoint(gpui.Px(0), gpui.Px(0)))
	pb.LineTo(gpui.NewPoint(gpui.Px(30), gpui.Px(7)))
	pb.LineTo(gpui.NewPoint(gpui.Px(9), gpui.Px(29)))
	pb.Close()
	if p, err := pb.Build(); err == nil {
		pxBounds := gpui.Bounds[gpui.Pixels]{
			Origin: gpui.Point[gpui.Pixels]{X: 0, Y: 0},
			Size:   gpui.Size[gpui.Pixels]{Width: 64, Height: 64},
		}
		scene.InsertPrimitive(gpui.NewPaintedPath(p, 1.0, gpui.ContentMask[gpui.Pixels]{Bounds: pxBounds}, gpui.White().ToBackground()))
	}

	scene.InsertPrimitive(gpui.Underline{
		Order:       gpui.DrawOrder(quadCount + 3),
		Bounds:      bounds,
		ContentMask: mask,
		Color:       gpui.Green(),
		Thickness:   2,
	})
	tile := gpui.AtlasTile{
		TextureID: gpui.AtlasTextureID{Index: 0, Kind: gpui.AtlasTextureKindMonochrome},
		TileID:    gpui.TileID(1),
		Bounds: gpui.Bounds[gpui.DevicePixels]{
			Origin: gpui.Point[gpui.DevicePixels]{X: 0, Y: 0},
			Size:   gpui.Size[gpui.DevicePixels]{Width: 16, Height: 16},
		},
	}
	scene.InsertPrimitive(gpui.MonochromeSprite{
		Order:          gpui.DrawOrder(quadCount + 4),
		Tile:           tile,
		Bounds:         bounds,
		ContentMask:    mask,
		Color:          gpui.White(),
		Transformation: gpui.TransformationMatrixUnit(),
	})
	scene.InsertPrimitive(gpui.SubpixelSprite{
		Order:          gpui.DrawOrder(quadCount + 5),
		Tile:           tile,
		Bounds:         bounds,
		ContentMask:    mask,
		Color:          gpui.Yellow(),
		Transformation: gpui.TransformationMatrixUnit(),
	})
	scene.InsertPrimitive(gpui.PolychromeSprite{
		Order:       gpui.DrawOrder(quadCount + 6),
		Tile:        tile,
		Bounds:      bounds,
		ContentMask: mask,
		Opacity:     1,
	})
	scene.Finish()
	return scene
}

func TestWgpuRenderer_TextureInstanceCoalescingAllPrimitives(t *testing.T) {
	core, q, tex := newTextureInstanceCore(t, 32, 64, 256, true, true)
	scene := buildAllPrimitivesScene(5)

	var offset uint64
	bindings, err := core.writeInstances(&scene, &offset)
	if err != nil {
		t.Fatalf("writeInstances failed: %v", err)
	}
	defer bindings.release()

	if q.writeCount == 0 || q.writeCount > 2 {
		t.Fatalf("WriteTexture calls = %d, want 1 or 2", q.writeCount)
	}
	if q.bufferWrites != 0 {
		t.Fatalf("unexpected WriteBuffer calls = %d", q.bufferWrites)
	}

	checkSlice := func(name string, firstInstance uint32, slice instanceSlice) {
		t.Helper()
		if len(slice.data) == 0 {
			t.Fatalf("%s slice is unexpectedly empty", name)
		}
		byteOffset := uint64(firstInstance) * slice.stride
		got := tex.pixels[byteOffset : byteOffset+uint64(len(slice.data))]
		if !bytes.Equal(got, slice.data) {
			t.Fatalf("%s bytes at offset %d (firstInstance=%d, stride=%d) mismatch", name, byteOffset, firstInstance, slice.stride)
		}
	}

	paintBytes, curveBytes, tileBytes := core.preparePathTileData(&scene)
	checkSlice("quads", bindings.quads.firstInstance, instanceBytes(scene.Quads))
	checkSlice("shadows", bindings.shadows.firstInstance, instanceBytes(scene.Shadows))
	checkSlice("pathPaints", bindings.pathTiles.paintBase, paintBytes)
	checkSlice("pathCurves", bindings.pathTiles.curveBase, curveBytes)
	checkSlice("pathTiles", bindings.pathTiles.tiles.firstInstance, tileBytes)
	checkSlice("underlines", bindings.underlines.firstInstance, instanceBytes(scene.Underlines))
	checkSlice("monochromeSprites", bindings.monochromeSprites.firstInstance, instanceBytes(scene.MonochromeSprites))
	checkSlice("subpixelSprites", bindings.subpixelSprites.firstInstance, instanceBytes(scene.SubpixelSprites))
	checkSlice("polychromeSprites", bindings.polychromeSprites.firstInstance, instanceBytes(scene.PolychromeSprites))

	if bindings.quads.firstInstance != 0 {
		t.Fatalf("quads firstInstance = %d, want 0", bindings.quads.firstInstance)
	}

	var pathOnlyScene gpui.Scene
	pb := gpui.PathBuilderFill()
	pb.MoveTo(gpui.NewPoint(gpui.Px(0), gpui.Px(0)))
	pb.LineTo(gpui.NewPoint(gpui.Px(40), gpui.Px(7)))
	pb.LineTo(gpui.NewPoint(gpui.Px(9), gpui.Px(39)))
	pb.Close()
	if p, err := pb.Build(); err == nil {
		pxBounds := gpui.Bounds[gpui.Pixels]{
			Origin: gpui.Point[gpui.Pixels]{X: 0, Y: 0},
			Size:   gpui.Size[gpui.Pixels]{Width: 64, Height: 64},
		}
		pathOnlyScene.InsertPrimitive(gpui.NewPaintedPath(p, 1.0, gpui.ContentMask[gpui.Pixels]{Bounds: pxBounds}, gpui.White().ToBackground()))
	}
	pathOnlyScene.Finish()

	narrowCore, narrowQ, narrowTex := newTextureInstanceCore(t, 8, 64, 256, true, true)
	var pathOffset uint64
	pathBindings, err := narrowCore.writeInstances(&pathOnlyScene, &pathOffset)
	if err != nil {
		t.Fatalf("path-only writeInstances failed: %v", err)
	}
	defer pathBindings.release()
	if narrowQ.writeCount == 0 || narrowQ.writeCount > 2 {
		t.Fatalf("path-only WriteTexture calls = %d, want 1 or 2", narrowQ.writeCount)
	}
	_, _, pathTileSlice := narrowCore.preparePathTileData(&pathOnlyScene)
	tileByteOffset := uint64(pathBindings.pathTiles.tiles.firstInstance) * pathTileSlice.stride
	if !bytes.Equal(narrowTex.pixels[tileByteOffset:tileByteOffset+uint64(len(pathTileSlice.data))], pathTileSlice.data) {
		t.Fatalf("path-only tile bytes mismatch")
	}
}

func TestWgpuRenderer_TextureInstanceGrowAndStagingShrink(t *testing.T) {
	core, q, _ := newTextureInstanceCore(t, 16, 4, 1024, true, true)
	largeScene := buildAllPrimitivesScene(200)

	var offset uint64
	bindings, err := core.writeInstances(&largeScene, &offset)
	if err != nil {
		t.Fatalf("writeInstances after grow failed: %v", err)
	}
	bindings.release()

	if q.writeCount == 0 || q.writeCount > 2 {
		t.Fatalf("WriteTexture calls after grow = %d, want 1 or 2", q.writeCount)
	}
	grownTex := core.resources.instanceData.texture.(*recordingTexture)
	quadBytes := instanceBytes(largeScene.Quads)
	if !bytes.Equal(grownTex.pixels[:len(quadBytes.data)], quadBytes.data) {
		t.Fatalf("quads bytes mismatch after instance texture growth")
	}

	core.frameStaging = make([]byte, 0, initialInstanceDataCapacity*4)
	for range instanceShrinkFrameThreshold {
		core.maybeShrinkInstanceData(1024)
	}
	if cap(core.frameStaging) != 0 {
		t.Fatalf("frameStaging cap = %d after low-usage frames, want 0", cap(core.frameStaging))
	}

	core.frameStaging = make([]byte, 128, 4096)
	core.release()
	if core.frameStaging != nil {
		t.Fatalf("frameStaging not cleared on release")
	}
}

func BenchmarkWgpuRenderer_TextureInstanceUpload1MiB(b *testing.B) {
	quadCount := (1024 * 1024) / int(unsafe.Sizeof(gpui.Quad{}))
	scene := buildAllPrimitivesScene(quadCount)
	for i := range scene.Quads {
		binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(unsafe.Pointer(&scene.Quads[i].Order)), 4), uint32(i))
	}
	core, q, _ := newTextureInstanceCore(b, 2048, 64, 2048, false, false)

	var offset uint64
	bindings, err := core.writeInstances(&scene, &offset)
	if err != nil {
		b.Fatalf("warmup writeInstances failed: %v", err)
	}
	bindings.release()

	q.writeCount = 0
	b.ResetTimer()
	for range b.N {
		offset = 0
		bindings, err = core.writeInstances(&scene, &offset)
		if err != nil {
			b.Fatalf("writeInstances failed: %v", err)
		}
		bindings.release()
	}
	b.StopTimer()
	b.ReportMetric(float64(q.writeCount)/float64(b.N), "writes/op")
}
