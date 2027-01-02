//go:build windows

package windows

import (
	"errors"
	"testing"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/d3d"
)

type fakeDirectXBindContext struct {
	viewportCalls int
	lastViewport  d3d.D3D11_VIEWPORT

	vsSRVCalls    int
	psSRVCalls    int
	lastVSSRVSlot uint32
	lastPSSRVSlot uint32
	lastVSSRV     *d3d.ID3D11ShaderResourceView
	lastPSSRV     *d3d.ID3D11ShaderResourceView

	vsCalls    int
	lastVS     *d3d.ID3D11VertexShader
	psCalls    int
	lastPS     *d3d.ID3D11PixelShader
	blendCalls int
	lastBlend  *d3d.ID3D11BlendState
	depthCalls int
	lastDepth  *d3d.ID3D11DepthStencilState
}

func (f *fakeDirectXBindContext) RSSetViewports(viewports []d3d.D3D11_VIEWPORT) {
	f.viewportCalls++
	if len(viewports) > 0 {
		f.lastViewport = viewports[0]
	}
}

func (f *fakeDirectXBindContext) VSSetShaderResources(startSlot uint32, views []*d3d.ID3D11ShaderResourceView) {
	f.vsSRVCalls++
	f.lastVSSRVSlot = startSlot
	if len(views) > 0 {
		f.lastVSSRV = views[0]
	}
}

func (f *fakeDirectXBindContext) PSSetShaderResources(startSlot uint32, views []*d3d.ID3D11ShaderResourceView) {
	f.psSRVCalls++
	f.lastPSSRVSlot = startSlot
	if len(views) > 0 {
		f.lastPSSRV = views[0]
	}
}

func (f *fakeDirectXBindContext) VSSetShader(shader *d3d.ID3D11VertexShader) {
	f.vsCalls++
	f.lastVS = shader
}

func (f *fakeDirectXBindContext) PSSetShader(shader *d3d.ID3D11PixelShader) {
	f.psCalls++
	f.lastPS = shader
}

func (f *fakeDirectXBindContext) OMSetBlendState(state *d3d.ID3D11BlendState, _ *[4]float32, _ uint32) {
	f.blendCalls++
	f.lastBlend = state
}

func (f *fakeDirectXBindContext) OMSetDepthStencilState(state *d3d.ID3D11DepthStencilState, _ uint32) {
	f.depthCalls++
	f.lastDepth = state
}

type fakeDirectXAtlasSource struct {
	views   map[gpui.AtlasTextureID]*d3d.ID3D11ShaderResourceView
	lookups map[gpui.AtlasTextureID]int
}

func (f *fakeDirectXAtlasSource) GetTextureView(id gpui.AtlasTextureID) ([1]*d3d.ID3D11ShaderResourceView, bool) {
	if f.lookups != nil {
		f.lookups[id]++
	}
	v, ok := f.views[id]
	if !ok {
		return [1]*d3d.ID3D11ShaderResourceView{}, false
	}
	return [1]*d3d.ID3D11ShaderResourceView{v}, true
}

func buildTestPaintedPaths(t testing.TB, count int) []gpui.PaintedPath {
	t.Helper()
	paths := make([]gpui.PaintedPath, 0, count)
	mask := gpui.ContentMask[gpui.Pixels]{
		Bounds: gpui.Bounds[gpui.Pixels]{
			Origin: gpui.Point[gpui.Pixels]{X: 0, Y: 0},
			Size:   gpui.Size[gpui.Pixels]{Width: 128, Height: 128},
		},
	}
	for i := range count {
		x := gpui.Pixels(i * 4)
		b := gpui.PathBuilderFill()
		b.MoveTo(gpui.Point[gpui.Pixels]{X: x, Y: 2})
		b.LineTo(gpui.Point[gpui.Pixels]{X: x + 10, Y: 2})
		b.LineTo(gpui.Point[gpui.Pixels]{X: x + 10, Y: 12})
		b.LineTo(gpui.Point[gpui.Pixels]{X: x, Y: 12})
		b.Close()
		path, err := b.Build()
		if err != nil {
			t.Fatalf("build path %d: %v", i, err)
		}
		paths = append(paths, gpui.NewPaintedPath(path, 1, mask, gpui.SolidBackground(gpui.Red())))
	}
	return paths
}

func TestDirectxRenderer_ConstantBufferLayout(t *testing.T) {
	if got := unsafe.Sizeof(globalParams{}); got != 48 {
		t.Fatalf("globalParams size = %d, want 48", got)
	}
	if got := unsafe.Sizeof(batchParams{}); got != 16 {
		t.Fatalf("batchParams size = %d, want 16", got)
	}
	if got := nextPowerOfTwo(65); got != 128 {
		t.Fatalf("nextPowerOfTwo(65) = %d, want 128", got)
	}
}

func TestDirectxPassState_SkipsRedundantBindsAndTracksTransitions(t *testing.T) {
	ctx := &fakeDirectXBindContext{}
	pass := newDirectXPassState()
	baseVP := d3d.D3D11_VIEWPORT{Width: 800, Height: 600, MinDepth: 0, MaxDepth: 1}
	var vpScratch [1]d3d.D3D11_VIEWPORT
	var srvScratch [1]*d3d.ID3D11ShaderResourceView

	pass.setViewportDepthRange(ctx, baseVP, 0.0, 1.0, &vpScratch)
	if ctx.viewportCalls != 0 {
		t.Fatalf("initial 0..1 viewport should be skipped, got %d calls", ctx.viewportCalls)
	}

	pass.setViewportDepthRange(ctx, baseVP, 0.25, 0.25, &vpScratch)
	if ctx.viewportCalls != 1 || ctx.lastViewport.MinDepth != 0.25 || ctx.lastViewport.MaxDepth != 0.25 {
		t.Fatalf("viewport transition failed: calls=%d vp=%+v", ctx.viewportCalls, ctx.lastViewport)
	}

	pass.setViewportDepthRange(ctx, baseVP, 0.25, 0.25, &vpScratch)
	if ctx.viewportCalls != 1 {
		t.Fatalf("unchanged viewport should be skipped, got %d calls", ctx.viewportCalls)
	}

	pass.setViewportDepthRange(ctx, baseVP, 0.0, 1.0, &vpScratch)
	if ctx.viewportCalls != 2 || ctx.lastViewport.MinDepth != 0.0 || ctx.lastViewport.MaxDepth != 1.0 {
		t.Fatalf("viewport reset to 0..1 failed: calls=%d vp=%+v", ctx.viewportCalls, ctx.lastViewport)
	}

	quadSRV := new(d3d.ID3D11ShaderResourceView)
	shadowSRV := new(d3d.ID3D11ShaderResourceView)
	opaqueVS := new(d3d.ID3D11VertexShader)
	opaquePS := new(d3d.ID3D11PixelShader)
	quadVS := new(d3d.ID3D11VertexShader)
	quadPS := new(d3d.ID3D11PixelShader)
	shadowVS := new(d3d.ID3D11VertexShader)
	shadowPS := new(d3d.ID3D11PixelShader)
	opaqueBlend := new(d3d.ID3D11BlendState)
	alphaBlend := new(d3d.ID3D11BlendState)
	depthWrite := new(d3d.ID3D11DepthStencilState)
	depthRead := new(d3d.ID3D11DepthStencilState)

	pass.setPipelineState(ctx, quadSRV, opaqueVS, opaquePS, opaqueBlend, depthWrite, srvScratch[:])
	if ctx.vsSRVCalls != 1 || ctx.psSRVCalls != 1 || ctx.vsCalls != 1 || ctx.psCalls != 1 || ctx.blendCalls != 1 || ctx.depthCalls != 1 {
		t.Fatalf("initial pipeline bind counts = %+v, want all 1", ctx)
	}
	if ctx.lastVSSRVSlot != 1 || ctx.lastPSSRVSlot != 1 || ctx.lastVSSRV != quadSRV || ctx.lastPSSRV != quadSRV {
		t.Fatalf("instance SRV slot/value mismatch: %+v", ctx)
	}

	pass.setPipelineState(ctx, quadSRV, opaqueVS, opaquePS, opaqueBlend, depthWrite, srvScratch[:])
	if ctx.vsSRVCalls != 1 || ctx.psSRVCalls != 1 || ctx.vsCalls != 1 || ctx.psCalls != 1 || ctx.blendCalls != 1 || ctx.depthCalls != 1 {
		t.Fatalf("identical pipeline should skip all binds, got %+v", ctx)
	}

	pass.setPipelineState(ctx, quadSRV, quadVS, quadPS, alphaBlend, depthRead, srvScratch[:])
	if ctx.vsSRVCalls != 1 || ctx.psSRVCalls != 1 {
		t.Fatalf("shared quad instance SRV should not rebind, got vs=%d ps=%d", ctx.vsSRVCalls, ctx.psSRVCalls)
	}
	if ctx.vsCalls != 2 || ctx.psCalls != 2 || ctx.blendCalls != 2 || ctx.depthCalls != 2 {
		t.Fatalf("quad pipeline state change counts = %+v", ctx)
	}

	pass.setPipelineState(ctx, shadowSRV, shadowVS, shadowPS, alphaBlend, depthRead, srvScratch[:])
	if ctx.vsSRVCalls != 2 || ctx.psSRVCalls != 2 || ctx.vsCalls != 3 || ctx.psCalls != 3 {
		t.Fatalf("shadow pipeline shader/SRV counts = %+v", ctx)
	}
	if ctx.blendCalls != 2 || ctx.depthCalls != 2 {
		t.Fatalf("shared blend and depth states should not rebind, got blend=%d depth=%d", ctx.blendCalls, ctx.depthCalls)
	}

	texA := new(d3d.ID3D11ShaderResourceView)
	texB := new(d3d.ID3D11ShaderResourceView)

	pass.setSpriteSRV(ctx, texA, srvScratch[:])
	if ctx.vsSRVCalls != 3 || ctx.psSRVCalls != 3 || ctx.lastVSSRVSlot != 0 || ctx.lastPSSRVSlot != 0 || ctx.lastVSSRV != texA || ctx.lastPSSRV != texA {
		t.Fatalf("initial sprite SRV bind mismatch: %+v", ctx)
	}

	pass.setSpriteSRV(ctx, texA, srvScratch[:])
	if ctx.vsSRVCalls != 3 || ctx.psSRVCalls != 3 {
		t.Fatalf("unchanged sprite SRV should be skipped, got vs=%d ps=%d", ctx.vsSRVCalls, ctx.psSRVCalls)
	}

	pass.setSpriteSRV(ctx, texB, srvScratch[:])
	if ctx.vsSRVCalls != 4 || ctx.psSRVCalls != 4 || ctx.lastVSSRV != texB || ctx.lastPSSRV != texB {
		t.Fatalf("changed sprite SRV should rebind: %+v", ctx)
	}
}

func TestDirectxPassState_AtlasViewCacheLookupAndRelease(t *testing.T) {
	totalTextures := inlineAtlasViewCap + 4
	atlas := &fakeDirectXAtlasSource{
		views:   make(map[gpui.AtlasTextureID]*d3d.ID3D11ShaderResourceView, totalTextures),
		lookups: make(map[gpui.AtlasTextureID]int),
	}
	ids := make([]gpui.AtlasTextureID, totalTextures)
	for i := range totalTextures {
		id := gpui.AtlasTextureID{Index: uint32(i), Kind: gpui.AtlasTextureKindMonochrome}
		ids[i] = id
		atlas.views[id] = new(d3d.ID3D11ShaderResourceView)
	}
	missingID := gpui.AtlasTextureID{Index: 999, Kind: gpui.AtlasTextureKindPolychrome}

	released := make(map[*d3d.ID3D11ShaderResourceView]int)
	runFrame := func(failMidFrame bool) error {
		pass := newDirectXPassState()
		pass.releaseView = func(v *d3d.ID3D11ShaderResourceView) {
			released[v]++
		}
		defer pass.release()

		for range 3 {
			for _, id := range ids {
				v, ok := pass.getAtlasTextureView(atlas, id)
				if !ok || v != atlas.views[id] {
					t.Fatalf("getAtlasTextureView(%+v) = (%p, %v), want (%p, true)", id, v, ok, atlas.views[id])
				}
			}
			v, ok := pass.getAtlasTextureView(atlas, missingID)
			if ok || v != nil {
				t.Fatalf("missing texture lookup = (%p, %v), want (nil, false)", v, ok)
			}
			if failMidFrame {
				return errors.New("simulated draw failure")
			}
		}
		return nil
	}

	if err := runFrame(false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, id := range ids {
		if got := atlas.lookups[id]; got != 1 {
			t.Fatalf("atlas lookups for %+v = %d, want 1", id, got)
		}
		if got := released[atlas.views[id]]; got != 1 {
			t.Fatalf("release count for %+v = %d, want 1", id, got)
		}
	}
	if got := atlas.lookups[missingID]; got != 1 {
		t.Fatalf("missing texture lookups = %d, want 1", got)
	}
	if len(released) != totalTextures {
		t.Fatalf("released view count = %d, want %d", len(released), totalTextures)
	}

	if err := runFrame(true); err == nil {
		t.Fatal("expected simulated error")
	}
	for _, id := range ids {
		if got := atlas.lookups[id]; got != 2 {
			t.Fatalf("second frame atlas lookups for %+v = %d, want 2", id, got)
		}
		if got := released[atlas.views[id]]; got != 2 {
			t.Fatalf("second frame release count for %+v = %d, want 2", id, got)
		}
	}
}

func TestDirectxRenderer_PreparePathTileDataReusesScratch(t *testing.T) {
	paths := buildTestPaintedPaths(t, 8)
	var renderer DirectXRenderer

	paints1, curves1, tiles1 := renderer.preparePathTileData(paths)
	if len(paints1) != len(paths) || len(curves1) == 0 || len(tiles1) == 0 {
		t.Fatalf("unexpected initial path data lengths: paints=%d curves=%d tiles=%d", len(paints1), len(curves1), len(tiles1))
	}
	paintPtr := unsafe.SliceData(paints1)
	curvePtr := unsafe.SliceData(curves1)
	tilePtr := unsafe.SliceData(tiles1)

	allocs := testing.AllocsPerRun(50, func() {
		paints2, curves2, tiles2 := renderer.preparePathTileData(paths)
		if len(paints2) != len(paints1) || len(curves2) != len(curves1) || len(tiles2) != len(tiles1) {
			t.Fatalf("mismatched path data lengths on reuse")
		}
		if unsafe.SliceData(paints2) != paintPtr || unsafe.SliceData(curves2) != curvePtr || unsafe.SliceData(tiles2) != tilePtr {
			t.Fatalf("path scratch backing arrays were reallocated")
		}
	})
	if allocs != 0 {
		t.Fatalf("preparePathTileData allocs = %.1f, want 0", allocs)
	}
}

func TestDirectxPassState_ZeroAllocsPerBatch(t *testing.T) {
	ctx := &fakeDirectXBindContext{}
	baseVP := d3d.D3D11_VIEWPORT{Width: 1920, Height: 1080, MinDepth: 0, MaxDepth: 1}
	var vpScratch [1]d3d.D3D11_VIEWPORT
	var srvScratch [1]*d3d.ID3D11ShaderResourceView

	quadSRV := new(d3d.ID3D11ShaderResourceView)
	spriteSRV := new(d3d.ID3D11ShaderResourceView)
	quadVS := new(d3d.ID3D11VertexShader)
	quadPS := new(d3d.ID3D11PixelShader)
	spriteVS := new(d3d.ID3D11VertexShader)
	spritePS := new(d3d.ID3D11PixelShader)
	alphaBlend := new(d3d.ID3D11BlendState)
	depthRead := new(d3d.ID3D11DepthStencilState)

	texID := gpui.AtlasTextureID{Index: 0, Kind: gpui.AtlasTextureKindMonochrome}
	atlas := &fakeDirectXAtlasSource{
		views: map[gpui.AtlasTextureID]*d3d.ID3D11ShaderResourceView{
			texID: new(d3d.ID3D11ShaderResourceView),
		},
	}
	noopRelease := func(*d3d.ID3D11ShaderResourceView) {}

	allocs := testing.AllocsPerRun(50, func() {
		pass := newDirectXPassState()
		pass.releaseView = noopRelease
		for range 8 {
			pass.setViewportDepthRange(ctx, baseVP, 0.0, 1.0, &vpScratch)
			pass.setPipelineState(ctx, quadSRV, quadVS, quadPS, alphaBlend, depthRead, srvScratch[:])
		}
		for range 16 {
			pass.setViewportDepthRange(ctx, baseVP, 0.5, 0.5, &vpScratch)
			view, _ := pass.getAtlasTextureView(atlas, texID)
			pass.setPipelineState(ctx, spriteSRV, spriteVS, spritePS, alphaBlend, depthRead, srvScratch[:])
			pass.setSpriteSRV(ctx, view, srvScratch[:])
		}
		pass.release()
	})
	if allocs != 0 {
		t.Fatalf("multi-batch pass dispatch allocs = %.1f, want 0", allocs)
	}
}

func BenchmarkDirectxPassState_MultiBatchDispatch(b *testing.B) {
	ctx := &fakeDirectXBindContext{}
	baseVP := d3d.D3D11_VIEWPORT{Width: 1920, Height: 1080, MinDepth: 0, MaxDepth: 1}
	var vpScratch [1]d3d.D3D11_VIEWPORT
	var srvScratch [1]*d3d.ID3D11ShaderResourceView

	quadSRV := new(d3d.ID3D11ShaderResourceView)
	spriteSRV := new(d3d.ID3D11ShaderResourceView)
	quadVS := new(d3d.ID3D11VertexShader)
	quadPS := new(d3d.ID3D11PixelShader)
	spriteVS := new(d3d.ID3D11VertexShader)
	spritePS := new(d3d.ID3D11PixelShader)
	alphaBlend := new(d3d.ID3D11BlendState)
	depthRead := new(d3d.ID3D11DepthStencilState)

	texID := gpui.AtlasTextureID{Index: 0, Kind: gpui.AtlasTextureKindMonochrome}
	atlas := &fakeDirectXAtlasSource{
		views: map[gpui.AtlasTextureID]*d3d.ID3D11ShaderResourceView{
			texID: new(d3d.ID3D11ShaderResourceView),
		},
	}
	noopRelease := func(*d3d.ID3D11ShaderResourceView) {}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		pass := newDirectXPassState()
		pass.releaseView = noopRelease
		for range 16 {
			pass.setViewportDepthRange(ctx, baseVP, 0.0, 1.0, &vpScratch)
			pass.setPipelineState(ctx, quadSRV, quadVS, quadPS, alphaBlend, depthRead, srvScratch[:])
		}
		for range 32 {
			pass.setViewportDepthRange(ctx, baseVP, 0.5, 0.5, &vpScratch)
			view, _ := pass.getAtlasTextureView(atlas, texID)
			pass.setPipelineState(ctx, spriteSRV, spriteVS, spritePS, alphaBlend, depthRead, srvScratch[:])
			pass.setSpriteSRV(ctx, view, srvScratch[:])
		}
		pass.release()
	}
}

func BenchmarkDirectxRenderer_PreparePathTileData(b *testing.B) {
	paths := buildTestPaintedPaths(b, 16)
	var renderer DirectXRenderer
	renderer.preparePathTileData(paths)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		renderer.preparePathTileData(paths)
	}
}
