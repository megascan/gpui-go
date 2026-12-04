//go:build windows

package windows

import (
	"errors"
	"fmt"
	"image"
	"log/slog"
	"math"
	"math/bits"
	"unsafe"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/win/d3d"
)

const (
	d3d11MaxTextureDimension = 16384
	d3d10MaxTextureDimension = 8192
)

var headlessClearColor = [4]float32{0, 0, 0, 1}

// DirectXHeadlessRenderer renders scenes offscreen with Direct3D 11 without a window or swap chain.
type DirectXHeadlessRenderer struct {
	renderer       *DirectXRenderer
	maxTextureDim  uint32
	stagingTexture *d3d.ID3D11Texture2D
	stagingWidth   uint32
	stagingHeight  uint32
}

var _ gpui.PlatformHeadlessRenderer = (*DirectXHeadlessRenderer)(nil)

// NewDirectXHeadlessRenderer creates an offscreen Direct3D 11 renderer, falling back to WARP when
// hardware DXGI device creation fails.
func NewDirectXHeadlessRenderer() (*DirectXHeadlessRenderer, error) {
	directxDevices, featureLevel, err := newHeadlessDirectXDevices()
	if err != nil {
		return nil, err
	}
	defer directxDevices.Release()
	return newDirectXHeadlessRendererWithDevices(directxDevices, featureLevel)
}

func newDirectXHeadlessRendererWithDevices(directxDevices *DirectXDevices, featureLevel uint32) (*DirectXHeadlessRenderer, error) {
	devices, err := NewDirectXRendererDevices(directxDevices, true)
	if err != nil {
		return nil, fmt.Errorf("creating DirectX headless renderer devices: %w", err)
	}
	atlas := NewDirectXAtlas(devices.Device, devices.DeviceContext)
	fail := func(err error) (*DirectXHeadlessRenderer, error) {
		atlas.Release()
		devices.Release()
		return nil, err
	}
	globals, err := newDirectXGlobalElements(devices.Device)
	if err != nil {
		return fail(fmt.Errorf("creating DirectX headless global elements: %w", err))
	}
	pipelines, err := newDirectXRenderPipelines(devices.Device)
	if err != nil {
		globals.release()
		return fail(fmt.Errorf("creating DirectX headless render pipelines: %w", err))
	}
	if err := setRasterizerState(devices.Device, devices.DeviceContext); err != nil {
		pipelines.release()
		globals.release()
		return fail(fmt.Errorf("setting DirectX headless rasterizer state: %w", err))
	}
	renderer := &DirectXRenderer{
		atlas:      atlas,
		devices:    devices,
		globals:    globals,
		pipelines:  pipelines,
		fontInfo:   directXRendererGetFontInfo(),
		background: gpui.WindowBackgroundAppearanceOpaque,
	}
	return &DirectXHeadlessRenderer{
		renderer:      renderer,
		maxTextureDim: maxTextureDimensionForFeatureLevel(featureLevel),
	}, nil
}

func newHeadlessDirectXDevices() (*DirectXDevices, uint32, error) {
	devices, err := NewDirectXDevices()
	if err == nil {
		return devices, devices.Device.GetFeatureLevel(), nil
	}
	slog.Info("Hardware DirectX device unavailable for headless rendering; falling back to WARP", "err", err)
	warpDevices, featureLevel, warpErr := newWarpDirectXDevices()
	if warpErr != nil {
		return nil, 0, fmt.Errorf("creating DirectX headless device (hardware: %v; WARP: %w)", err, warpErr)
	}
	return warpDevices, featureLevel, nil
}

func newWarpDirectXDevices() (*DirectXDevices, uint32, error) {
	debugLayerAvailable := checkDebugLayerAvailable()
	deviceFlags := d3d.D3D11_CREATE_DEVICE_BGRA_SUPPORT
	if debugLayerAvailable {
		deviceFlags |= d3d.D3D11_CREATE_DEVICE_DEBUG
	}
	featureLevels := []uint32{
		d3d.D3D_FEATURE_LEVEL_11_1,
		d3d.D3D_FEATURE_LEVEL_11_0,
		d3d.D3D_FEATURE_LEVEL_10_1,
	}
	device, featureLevel, context, err := createWarpDevice(deviceFlags, featureLevels)
	if err != nil && debugLayerAvailable {
		device, featureLevel, context, err = createWarpDevice(d3d.D3D11_CREATE_DEVICE_BGRA_SUPPORT, featureLevels)
	}
	if err != nil {
		return nil, 0, err
	}
	var data d3d.D3D11_FEATURE_DATA_D3D10_X_HARDWARE_OPTIONS
	if err := device.CheckFeatureSupport(d3d.D3D11_FEATURE_D3D10_X_HARDWARE_OPTIONS, unsafe.Pointer(&data), uint32(unsafe.Sizeof(data))); err != nil {
		context.Release()
		device.Release()
		return nil, 0, fmt.Errorf("checking WARP device feature support: %w", err)
	}
	if !data.ComputeShaders_Plus_RawAndStructuredBuffers_Via_Shader_4_x.AsBool() {
		context.Release()
		device.Release()
		return nil, 0, errors.New("required feature StructuredBuffer is not supported by WARP driver")
	}
	return &DirectXDevices{
		Device:        device,
		DeviceContext: context,
	}, featureLevel, nil
}

func createWarpDevice(deviceFlags uint32, featureLevels []uint32) (*d3d.ID3D11Device, uint32, *d3d.ID3D11DeviceContext, error) {
	device, featureLevel, context, err := d3d.D3D11CreateDevice(
		nil,
		d3d.D3D_DRIVER_TYPE_WARP,
		0,
		deviceFlags,
		featureLevels,
		d3d.D3D11_SDK_VERSION,
	)
	if err != nil && len(featureLevels) > 1 && featureLevels[0] == d3d.D3D_FEATURE_LEVEL_11_1 {
		device, featureLevel, context, err = d3d.D3D11CreateDevice(
			nil,
			d3d.D3D_DRIVER_TYPE_WARP,
			0,
			deviceFlags,
			featureLevels[1:],
			d3d.D3D11_SDK_VERSION,
		)
	}
	return device, featureLevel, context, err
}

func maxTextureDimensionForFeatureLevel(featureLevel uint32) uint32 {
	if featureLevel >= d3d.D3D_FEATURE_LEVEL_11_0 {
		return d3d11MaxTextureDimension
	}
	return d3d10MaxTextureDimension
}

// Destroy releases every GPU object owned by the headless renderer. It is idempotent.
func (h *DirectXHeadlessRenderer) Destroy() {
	if h == nil || h.renderer == nil {
		return
	}
	if h.renderer.devices != nil && h.renderer.devices.DeviceContext != nil {
		h.renderer.devices.DeviceContext.OMSetRenderTargets(nil, nil)
		h.renderer.devices.DeviceContext.ClearState()
		h.renderer.devices.DeviceContext.Flush()
	}
	releaseCOM(h.stagingTexture)
	h.stagingTexture = nil
	h.stagingWidth = 0
	h.stagingHeight = 0
	h.renderer.Destroy()
	h.renderer = nil
}

func (h *DirectXHeadlessRenderer) ensureRenderTarget(size gpui.Size[gpui.DevicePixels]) error {
	if h == nil || h.renderer == nil || h.renderer.devices == nil {
		return errors.New("DirectXHeadlessRenderer has been destroyed")
	}
	if !(size.Width > 0 && size.Height > 0) {
		return fmt.Errorf("invalid headless render target size: %v", size)
	}
	if !(uint32(size.Width) <= h.maxTextureDim && uint32(size.Height) <= h.maxTextureDim) {
		return fmt.Errorf("headless render target size %v exceeds maximum texture dimension %d", size, h.maxTextureDim)
	}
	width := uint32(size.Width)
	height := uint32(size.Height)
	if h.renderer.resources != nil && h.renderer.width == width && h.renderer.height == height {
		return nil
	}

	device := h.renderer.devices.Device
	context := h.renderer.devices.DeviceContext
	rtDesc := d3d.D3D11_TEXTURE2D_DESC{
		Width:          width,
		Height:         height,
		MipLevels:      1,
		ArraySize:      1,
		Format:         renderTargetFormat,
		SampleDesc:     d3d.DXGI_SAMPLE_DESC{Count: 1, Quality: 0},
		Usage:          d3d.D3D11_USAGE_DEFAULT,
		BindFlags:      d3d.D3D11_BIND_RENDER_TARGET,
		CPUAccessFlags: 0,
		MiscFlags:      0,
	}
	renderTarget, err := device.CreateTexture2D(&rtDesc, nil)
	if err != nil {
		return fmt.Errorf("creating headless render target: %w", err)
	}
	if renderTarget == nil {
		return errors.New("creating headless render target")
	}
	renderTargetView, err := device.CreateRenderTargetView(renderTarget.Resource())
	if err != nil {
		renderTarget.Release()
		return fmt.Errorf("creating headless render target view: %w", err)
	}
	depthStencilTexture, depthStencilView, err := createDepthStencilTextureAndView(device, width, height)
	if err != nil {
		renderTargetView.Release()
		renderTarget.Release()
		return fmt.Errorf("creating headless depth stencil: %w", err)
	}
	if err := setRasterizerState(device, context); err != nil {
		depthStencilView.Release()
		depthStencilTexture.Release()
		renderTargetView.Release()
		renderTarget.Release()
		return fmt.Errorf("setting headless rasterizer state: %w", err)
	}

	context.OMSetRenderTargets(nil, nil)
	if h.renderer.resources != nil {
		h.renderer.resources.release()
	}
	releaseCOM(h.stagingTexture)
	h.stagingTexture = nil
	h.stagingWidth = 0
	h.stagingHeight = 0

	viewport := setViewport(context, float32(width), float32(height))
	h.renderer.resources = &directXResources{
		renderTarget:        renderTarget,
		renderTargetView:    renderTargetView,
		depthStencilTexture: depthStencilTexture,
		depthStencilView:    depthStencilView,
		viewport:            viewport,
	}
	h.renderer.width = width
	h.renderer.height = height
	context.OMSetRenderTargets([]*d3d.ID3D11RenderTargetView{renderTargetView}, depthStencilView)
	return nil
}

func (h *DirectXHeadlessRenderer) ensureStagingTexture(width, height uint32) (*d3d.ID3D11Texture2D, error) {
	if h.stagingTexture != nil && h.stagingWidth == width && h.stagingHeight == height {
		return h.stagingTexture, nil
	}
	desc := d3d.D3D11_TEXTURE2D_DESC{
		Width:          width,
		Height:         height,
		MipLevels:      1,
		ArraySize:      1,
		Format:         renderTargetFormat,
		SampleDesc:     d3d.DXGI_SAMPLE_DESC{Count: 1, Quality: 0},
		Usage:          d3d.D3D11_USAGE_STAGING,
		BindFlags:      0,
		CPUAccessFlags: d3d.D3D11_CPU_ACCESS_READ,
		MiscFlags:      0,
	}
	staging, err := h.renderer.devices.Device.CreateTexture2D(&desc, nil)
	if err != nil {
		return nil, fmt.Errorf("creating headless staging texture: %w", err)
	}
	if staging == nil {
		return nil, errors.New("creating headless staging texture")
	}
	releaseCOM(h.stagingTexture)
	h.stagingTexture = staging
	h.stagingWidth = width
	h.stagingHeight = height
	return staging, nil
}

func (h *DirectXHeadlessRenderer) readImage() (*image.RGBA, error) {
	if h.renderer == nil || h.renderer.resources == nil || h.renderer.resources.renderTarget == nil {
		return nil, errors.New("headless render target was not created")
	}
	width := h.renderer.width
	height := h.renderer.height
	staging, err := h.ensureStagingTexture(width, height)
	if err != nil {
		return nil, err
	}
	context := h.renderer.devices.DeviceContext
	context.CopyResource(staging.Resource(), h.renderer.resources.renderTarget.Resource())
	mapped, err := context.Map(staging.Resource(), 0, d3d.D3D11_MAP_READ, 0)
	if err != nil {
		return nil, fmt.Errorf("mapping headless staging texture: %w", err)
	}
	rowBytes := int(width) * 4
	if uint64(mapped.RowPitch) < uint64(rowBytes) {
		context.Unmap(staging.Resource(), 0)
		return nil, fmt.Errorf("staging texture row pitch %d smaller than row width %d", mapped.RowPitch, rowBytes)
	}
	if mapped.PData == nil {
		context.Unmap(staging.Resource(), 0)
		return nil, errors.New("mapped headless staging texture has nil data")
	}
	hi, prefixBytes := bits.Mul64(uint64(height-1), uint64(mapped.RowPitch))
	totalSrcBytes, carry := bits.Add64(prefixBytes, uint64(rowBytes), 0)
	if hi != 0 || carry != 0 || totalSrcBytes > uint64(math.MaxInt) {
		context.Unmap(staging.Resource(), 0)
		return nil, errors.New("mapped headless staging texture size overflowed")
	}
	pixels := make([]byte, rowBytes*int(height))
	src := unsafe.Slice((*byte)(mapped.PData), int(totalSrcBytes))
	for row := range int(height) {
		s := row * int(mapped.RowPitch)
		copy(pixels[row*rowBytes:(row+1)*rowBytes], src[s:s+rowBytes])
	}
	context.Unmap(staging.Resource(), 0)
	for i := 0; i+3 < len(pixels); i += 4 {
		pixels[i], pixels[i+2] = pixels[i+2], pixels[i]
	}
	return &image.RGBA{
		Pix:    pixels,
		Stride: rowBytes,
		Rect:   image.Rect(0, 0, int(width), int(height)),
	}, nil
}

// RenderSceneToImage renders scene into an offscreen target of size and reads it back as RGBA.
func (h *DirectXHeadlessRenderer) RenderSceneToImage(scene *gpui.Scene, size gpui.Size[gpui.DevicePixels]) (*image.RGBA, error) {
	if scene == nil {
		return nil, errors.New("scene is nil")
	}
	if err := h.ensureRenderTarget(size); err != nil {
		return nil, err
	}
	if err := h.renderer.renderWithClearColor(scene, headlessClearColor); err != nil {
		return nil, err
	}
	return h.readImage()
}

// RenderScene renders scene into an offscreen target of size without reading pixels back.
func (h *DirectXHeadlessRenderer) RenderScene(scene *gpui.Scene, size gpui.Size[gpui.DevicePixels]) error {
	if scene == nil {
		return errors.New("scene is nil")
	}
	if err := h.ensureRenderTarget(size); err != nil {
		return err
	}
	if err := h.renderer.renderWithClearColor(scene, headlessClearColor); err != nil {
		return err
	}
	h.renderer.devices.DeviceContext.Flush()
	return nil
}

// SpriteAtlas returns the atlas the renderer samples sprites from.
func (h *DirectXHeadlessRenderer) SpriteAtlas() gpui.PlatformAtlas {
	if h == nil || h.renderer == nil {
		return nil
	}
	return h.renderer.SpriteAtlas()
}
