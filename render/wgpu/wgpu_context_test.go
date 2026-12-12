//go:build linux || js

package wgpu

import (
	"fmt"
	"slices"
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/render/wgpu/internal/gpu"
)

func observe(errors *DeviceErrorState, generation *uint64) gpuiutil.Option[string] {
	return gpuiutil.OptionFrom(errors.ObserveError(generation))
}

func assertObserved(t *testing.T, got gpuiutil.Option[string], want gpuiutil.Option[string]) {
	t.Helper()
	if got != want {
		t.Fatalf("observe_error = %v, want %v", got, want)
	}
}

func TestWgpuContext_DeviceErrorsAreObservedIndependently(t *testing.T) {
	errors := &DeviceErrorState{}
	var first, second uint64
	assertObserved(t, observe(errors, &first), gpuiutil.None[string]())
	errors.record("first")
	assertObserved(t, observe(errors, &first), gpuiutil.Some("first"))
	assertObserved(t, observe(errors, &first), gpuiutil.None[string]())
	assertObserved(t, observe(errors, &second), gpuiutil.Some("first"))
	assertObserved(t, observe(errors, &second), gpuiutil.None[string]())

	errors.record("second")
	assertObserved(t, observe(errors, &second), gpuiutil.Some("second"))
	assertObserved(t, observe(errors, &first), gpuiutil.Some("second"))
	assertObserved(t, observe(errors, &first), gpuiutil.None[string]())
	assertObserved(t, observe(errors, &second), gpuiutil.None[string]())
}

func TestWgpuContext_DeviceErrorsCoalesceAndNewObserversSeeLatest(t *testing.T) {
	errors := &DeviceErrorState{}
	errors.record("older")
	errors.record("latest")
	var generation uint64
	assertObserved(t, observe(errors, &generation), gpuiutil.Some("latest"))
	assertObserved(t, observe(errors, &generation), gpuiutil.None[string]())

	replacement := &DeviceErrorState{}
	replacement.record("replacement")
	generation = 0
	assertObserved(t, observe(replacement, &generation), gpuiutil.Some("replacement"))
	assertObserved(t, observe(replacement, &generation), gpuiutil.None[string]())
}

func TestWgpuContext_ParseDeviceID(t *testing.T) {
	ok := func(s string) uint32 {
		t.Helper()
		v, err := parsePCIID(s)
		if err != nil {
			t.Fatalf("parsePCIID(%q): %v", s, err)
		}
		return v
	}
	ok("0xABCD")
	ok("ABCD")
	ok("abcd")
	ok("1234")
	if _, err := parsePCIID("123"); err == nil {
		t.Fatal("parsePCIID(\"123\") should fail")
	}
	if ok(fmt.Sprintf("%x", 0x1234)) != ok(fmt.Sprintf("%X", 0x1234)) {
		t.Fatal("lower and upper hex differ")
	}
	if ok(fmt.Sprintf("%#x", 0x1234)) != ok(fmt.Sprintf("%#X", 0x1234)) {
		t.Fatal("prefixed lower and upper hex differ")
	}
}

type fakeAdapter struct {
	gpu.Adapter
	name string
	info gpu.AdapterInfo
}

func (a *fakeAdapter) GetInfo() gpu.AdapterInfo {
	info := a.info
	info.Name = a.name
	return info
}

func names(adapters []gpu.Adapter) []string {
	out := make([]string, len(adapters))
	for i, a := range adapters {
		out[i] = a.GetInfo().Name
	}
	return out
}

func TestWgpuContext_SortAdapters(t *testing.T) {
	newAdapters := func() []gpu.Adapter {
		return []gpu.Adapter{
			&fakeAdapter{name: "cpu", info: gpu.AdapterInfo{Vendor: 0x10005, Device: 0, DeviceType: gpu.DeviceTypeCpu, Backend: gpu.BackendVulkan}},
			&fakeAdapter{name: "gl-intel", info: gpu.AdapterInfo{Vendor: 0x8086, Device: 0, DeviceType: gpu.DeviceTypeOther, Backend: gpu.BackendGl}},
			&fakeAdapter{name: "intel", info: gpu.AdapterInfo{Vendor: 0x8086, Device: 0x46a6, DeviceType: gpu.DeviceTypeIntegratedGpu, Backend: gpu.BackendVulkan}},
			&fakeAdapter{name: "virtual", info: gpu.AdapterInfo{Vendor: 0x1af4, Device: 0x1050, DeviceType: gpu.DeviceTypeVirtualGpu, Backend: gpu.BackendVulkan}},
			&fakeAdapter{name: "nvidia-gl", info: gpu.AdapterInfo{Vendor: 0x10de, Device: 0x2520, DeviceType: gpu.DeviceTypeDiscreteGpu, Backend: gpu.BackendGl}},
			&fakeAdapter{name: "nvidia", info: gpu.AdapterInfo{Vendor: 0x10de, Device: 0x2520, DeviceType: gpu.DeviceTypeDiscreteGpu, Backend: gpu.BackendVulkan}},
		}
	}
	check := func(got, want []string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}

	adapters := newAdapters()
	wgpuContextSortAdapters(adapters, gpuiutil.None[uint32](), gpuiutil.None[CompositorGPUHint]())
	check(names(adapters), []string{"nvidia", "nvidia-gl", "intel", "gl-intel", "virtual", "cpu"})

	adapters = newAdapters()
	wgpuContextSortAdapters(adapters, gpuiutil.None[uint32](), gpuiutil.Some(CompositorGPUHint{VendorID: 0x8086, DeviceID: 0x46a6}))
	check(names(adapters), []string{"intel", "nvidia", "nvidia-gl", "gl-intel", "virtual", "cpu"})

	adapters = newAdapters()
	wgpuContextSortAdapters(adapters, gpuiutil.Some[uint32](0x1050), gpuiutil.Some(CompositorGPUHint{VendorID: 0x8086, DeviceID: 0x46a6}))
	check(names(adapters), []string{"virtual", "intel", "nvidia", "nvidia-gl", "gl-intel", "cpu"})

	adapters = newAdapters()
	wgpuContextSortAdapters(adapters, gpuiutil.Some[uint32](0), gpuiutil.Some(CompositorGPUHint{VendorID: 0x8086, DeviceID: 0}))
	check(names(adapters), []string{"nvidia", "nvidia-gl", "intel", "gl-intel", "virtual", "cpu"})
}

type releaseCountingAdapter struct {
	fakeAdapter
	releases          int
	onRelease         func()
	failConfigure     bool
	device            *fakeDevice
	queue             *fakeQueue
	surfaceFormats    []gpu.TextureFormat
	surfaceAlphaModes []gpu.CompositeAlphaMode
}

func (a *releaseCountingAdapter) Release() {
	a.releases++
	if a.onRelease != nil {
		a.onRelease()
	}
}

func (a *releaseCountingAdapter) Features() gpu.Features { return 0 }

func (a *releaseCountingAdapter) Limits() gpu.Limits { return gpu.DownlevelDefaults() }

func (a *releaseCountingAdapter) GetTextureFormatFeatures(gpu.TextureFormat) gpu.TextureFormatFeatures {
	return gpu.TextureFormatFeatures{
		AllowedUsages: gpu.TextureUsagesTextureBinding | gpu.TextureUsagesCopyDst | gpu.TextureUsagesRenderAttachment | gpu.TextureUsagesCopySrc,
	}
}

func (a *releaseCountingAdapter) GetDownlevelCapabilities() gpu.DownlevelCapabilities {
	return gpu.DownlevelCapabilities{Flags: gpu.DownlevelFlagsVertexStorage | gpu.DownlevelFlagsFragmentStorage}
}

func (a *releaseCountingAdapter) RequestDevice(*gpu.DeviceDescriptor) (gpu.Device, gpu.Queue, error) {
	a.device = &fakeDevice{failConfigure: a.failConfigure}
	a.queue = &fakeQueue{}
	return a.device, a.queue, nil
}

type fakeDevice struct {
	gpu.Device
	failConfigure bool
	scopes        []*gpu.Error
	releases      int
	onRelease     func()
}

func (d *fakeDevice) Limits() gpu.Limits { return gpu.DownlevelDefaults() }

func (d *fakeDevice) PushErrorScope(gpu.ErrorFilter) { d.scopes = append(d.scopes, nil) }

func (d *fakeDevice) PopErrorScope() *gpu.Error {
	err := d.scopes[len(d.scopes)-1]
	d.scopes = d.scopes[:len(d.scopes)-1]
	return err
}

func (d *fakeDevice) SetDeviceLostCallback(func(gpu.DeviceLostReason, string)) {}

func (d *fakeDevice) OnUncapturedError(func(*gpu.Error)) {}

func (d *fakeDevice) Release() {
	d.releases++
	if d.onRelease != nil {
		d.onRelease()
	}
}

type fakeQueue struct {
	gpu.Queue
	releases  int
	onRelease func()
}

func (q *fakeQueue) Release() {
	q.releases++
	if q.onRelease != nil {
		q.onRelease()
	}
}

type fakeSurface struct {
	gpu.Surface
	releases  int
	onRelease func()
}

func (s *fakeSurface) Release() {
	s.releases++
	if s.onRelease != nil {
		s.onRelease()
	}
}

func (s *fakeSurface) GetCapabilities(adapter gpu.Adapter) gpu.SurfaceCapabilities {
	a := adapter.(*releaseCountingAdapter)
	return gpu.SurfaceCapabilities{
		Formats:      a.surfaceFormats,
		PresentModes: []gpu.PresentMode{gpu.PresentModeFifo},
		AlphaModes:   a.surfaceAlphaModes,
		Usages:       gpu.TextureUsagesRenderAttachment,
	}
}

func (s *fakeSurface) Configure(device gpu.Device, _ *gpu.SurfaceConfiguration) {
	d := device.(*fakeDevice)
	if d.failConfigure && len(d.scopes) > 0 {
		d.scopes[len(d.scopes)-1] = &gpu.Error{Filter: gpu.ErrorFilterValidation, Message: "configure failed"}
	}
}

type fakeInstance struct {
	gpu.Instance
	adapters         []gpu.Adapter
	releases         int
	onRelease        func()
	surface          gpu.Surface
	createSurfaceErr error
}

func (i *fakeInstance) EnumerateAdapters(gpu.Backends) []gpu.Adapter { return i.adapters }

func (i *fakeInstance) CreateSurface(gpu.SurfaceTarget) (gpu.Surface, error) {
	if i.createSurfaceErr != nil {
		return nil, i.createSurfaceErr
	}
	if i.surface != nil {
		return i.surface, nil
	}
	return &fakeSurface{}, nil
}

func (i *fakeInstance) Release() {
	i.releases++
	if i.onRelease != nil {
		i.onRelease()
	}
}

func newReleaseCountingAdapter(name string, formats bool, failConfigure bool) *releaseCountingAdapter {
	a := &releaseCountingAdapter{
		fakeAdapter:   fakeAdapter{name: name, info: gpu.AdapterInfo{Vendor: 0x10de, Device: 0x2520, DeviceType: gpu.DeviceTypeDiscreteGpu, Backend: gpu.BackendVulkan}},
		failConfigure: failConfigure,
	}
	if formats {
		a.surfaceFormats = []gpu.TextureFormat{gpu.TextureFormatBgra8Unorm}
		a.surfaceAlphaModes = []gpu.CompositeAlphaMode{gpu.CompositeAlphaModeOpaque}
	}
	return a
}

func TestWgpuContext_SelectAdapterReleasesRejectedAdaptersAndDevices(t *testing.T) {
	noFormats := newReleaseCountingAdapter("no-formats", false, false)
	badConfigure := newReleaseCountingAdapter("bad-configure", true, true)
	good := newReleaseCountingAdapter("good", true, false)
	unused := newReleaseCountingAdapter("unused", true, false)
	instance := &fakeInstance{adapters: []gpu.Adapter{noFormats, badConfigure, good, unused}}
	config := &WgpuSurfaceConfig{Size: gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64}}

	selected, err := wgpuContextSelectAdapterAndDevice(instance, gpuiutil.None[uint32](), &fakeSurface{}, config, gpuiutil.None[CompositorGPUHint](), false)
	if err != nil {
		t.Fatalf("selection failed: %v", err)
	}
	if selected.adapter != gpu.Adapter(good) {
		t.Fatalf("selected %q, want good", selected.adapter.GetInfo().Name)
	}
	for _, a := range []*releaseCountingAdapter{noFormats, badConfigure, unused} {
		if a.releases != 1 {
			t.Fatalf("adapter %q released %d times, want 1", a.name, a.releases)
		}
	}
	if good.releases != 0 {
		t.Fatalf("selected adapter released %d times", good.releases)
	}
	if badConfigure.device.releases != 1 || badConfigure.queue.releases != 1 {
		t.Fatalf("rejected device released %d, queue %d, want 1 each", badConfigure.device.releases, badConfigure.queue.releases)
	}
	if good.device.releases != 0 || good.queue.releases != 0 {
		t.Fatal("selected device must not be released")
	}
}

func TestWgpuContext_SelectAdapterReleasesEveryAdapterOnFailure(t *testing.T) {
	a := newReleaseCountingAdapter("a", false, false)
	b := newReleaseCountingAdapter("b", true, true)
	instance := &fakeInstance{adapters: []gpu.Adapter{a, b}}
	config := &WgpuSurfaceConfig{Size: gpui.Size[gpui.DevicePixels]{Width: 64, Height: 64}}

	if _, err := wgpuContextSelectAdapterAndDevice(instance, gpuiutil.None[uint32](), &fakeSurface{}, config, gpuiutil.None[CompositorGPUHint](), false); err == nil {
		t.Fatal("selection should fail")
	}
	if a.releases != 1 || b.releases != 1 {
		t.Fatalf("adapters released %d and %d times, want 1 each", a.releases, b.releases)
	}
	if b.device.releases != 1 || b.queue.releases != 1 {
		t.Fatal("rejected device and queue should be released")
	}
}

func TestWgpuContext_ReleaseOrderAndIdempotency(t *testing.T) {
	var nilCtx *WgpuContext
	nilCtx.Release()

	var order []string
	queue := &fakeQueue{onRelease: func() { order = append(order, "queue") }}
	device := &fakeDevice{onRelease: func() { order = append(order, "device") }}
	adapter := &releaseCountingAdapter{onRelease: func() { order = append(order, "adapter") }}
	instance := &fakeInstance{onRelease: func() { order = append(order, "instance") }}

	ctx := &WgpuContext{
		Instance: instance,
		Adapter:  adapter,
		Device:   device,
		Queue:    queue,
	}

	ctx.Release()
	wantOrder := []string{"queue", "device", "adapter", "instance"}
	if !slices.Equal(order, wantOrder) {
		t.Fatalf("release order = %v, want %v", order, wantOrder)
	}
	if ctx.Queue != nil || ctx.Device != nil || ctx.Adapter != nil || ctx.Instance != nil {
		t.Fatal("Release must clear all handle fields")
	}

	ctx.Release()
	if queue.releases != 1 || device.releases != 1 || adapter.releases != 1 || instance.releases != 1 {
		t.Fatalf("expected 1 release each, got queue=%d device=%d adapter=%d instance=%d",
			queue.releases, device.releases, adapter.releases, instance.releases)
	}
}

func TestWgpuContext_NewHeadlessReleasesLostCachedContext(t *testing.T) {
	prevCreate := wgpuCreateInstance
	headless.mu.Lock()
	prevCreated := headless.created
	headless.mu.Unlock()
	t.Cleanup(func() {
		wgpuCreateInstance = prevCreate
		headless.mu.Lock()
		headless.created = prevCreated
		headless.mu.Unlock()
	})

	var order []string
	lostQueue := &fakeQueue{onRelease: func() { order = append(order, "queue") }}
	lostDevice := &fakeDevice{onRelease: func() { order = append(order, "device") }}
	lostAdapter := &releaseCountingAdapter{onRelease: func() { order = append(order, "adapter") }}
	lostInstance := &fakeInstance{onRelease: func() { order = append(order, "instance") }}
	lostErrors := &DeviceErrorState{}
	lostErrors.lost.Store(true)

	lostCtx := &WgpuContext{
		Instance: lostInstance,
		Adapter:  lostAdapter,
		Device:   lostDevice,
		Queue:    lostQueue,
		errors:   lostErrors,
	}

	headless.mu.Lock()
	headless.created = gpuiutil.Some(headlessContext{context: lostCtx, targetFormat: gpu.TextureFormatRgba8Unorm})
	headless.mu.Unlock()

	failedInstance := &fakeInstance{}
	wgpuCreateInstance = func(gpu.InstanceDescriptor) gpu.Instance {
		return failedInstance
	}

	if _, _, err := wgpuContextNewHeadless(); err == nil {
		t.Fatal("expected error when no headless adapter is available")
	}
	wantOrder := []string{"queue", "device", "adapter", "instance"}
	if !slices.Equal(order, wantOrder) {
		t.Fatalf("lost context release order = %v, want %v", order, wantOrder)
	}
	if failedInstance.releases != 1 {
		t.Fatalf("failed instance released %d times, want 1", failedInstance.releases)
	}
	headless.mu.Lock()
	_, stillCached := headless.created.Get()
	headless.mu.Unlock()
	if stillCached {
		t.Fatal("headless.created should be cleared after releasing lost context")
	}

	goodAdapter := newReleaseCountingAdapter("headless-good", true, false)
	goodInstance := &fakeInstance{adapters: []gpu.Adapter{goodAdapter}}
	createCalls := 0
	wgpuCreateInstance = func(gpu.InstanceDescriptor) gpu.Instance {
		createCalls++
		return goodInstance
	}

	ctx1, format1, err := wgpuContextNewHeadless()
	if err != nil {
		t.Fatalf("wgpuContextNewHeadless failed: %v", err)
	}
	if format1 != gpu.TextureFormatRgba8Unorm {
		t.Fatalf("format = %v, want Rgba8Unorm", format1)
	}
	if ctx1.Instance != gpu.Instance(goodInstance) {
		t.Fatal("expected new headless context to use goodInstance")
	}
	if lostQueue.releases != 1 || lostDevice.releases != 1 || lostAdapter.releases != 1 || lostInstance.releases != 1 {
		t.Fatal("lost context was double-released")
	}

	ctx2, _, err := wgpuContextNewHeadless()
	if err != nil {
		t.Fatalf("second wgpuContextNewHeadless failed: %v", err)
	}
	if ctx2.Instance != gpu.Instance(goodInstance) {
		t.Fatal("expected cached headless context to be reused")
	}
	if createCalls != 1 {
		t.Fatalf("wgpuCreateInstance called %d times, want 1", createCalls)
	}
}
