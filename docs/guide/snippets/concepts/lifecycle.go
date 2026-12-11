package concepts

import (
	"time"

	"github.com/megascan/gpui-go"
)

// CachedResource is custom element state that releases its resources on eviction.
type CachedResource struct {
	drops *int
}

// DropElementState satisfies gpui.ElementStateDropper.
func (r *CachedResource) DropElementState() {
	*r.drops++
}

var _ gpui.ElementStateDropper = (*CachedResource)(nil)

// LifecycleView demonstrates InactiveFrameInterval, DeferFrameDrop, ElementStateDropper, and ListState.Release.
type LifecycleView struct {
	mounted        bool
	stateDrops     int
	frameDropCount int
	listState      gpui.ListState
}

// NewLifecycleView creates a view that owns a focusable ListState.
func NewLifecycleView(cx *gpui.Context[LifecycleView]) *LifecycleView {
	state := gpui.NewListState(0, gpui.ListAlignmentTop, gpui.Px(0))
	handle := cx.FocusHandle()
	state.SpliceFocusable(gpui.Range{Start: 0, End: 0}, gpui.Some(handle))
	return &LifecycleView{mounted: true, listState: state}
}

// Drop releases focus handles owned by the ListState.
func (v *LifecycleView) Drop(_ *gpui.App) {
	v.listState.Release()
}

// ConfigureInactivePacing sets a slower frame interval while the window is inactive.
func ConfigureInactivePacing(window *gpui.Window, interval time.Duration) gpui.Option[time.Duration] {
	window.SetInactiveFrameInterval(gpui.Some(interval))
	return window.InactiveFrameInterval()
}

// Render exercises DeferFrameDrop and WithElementState with ElementStateDropper.
func (v *LifecycleView) Render(window *gpui.Window, _ *gpui.Context[LifecycleView]) gpui.IntoElement {
	window.DeferFrameDrop(func() {
		v.frameDropCount++
	})
	if !v.mounted {
		return gpui.NewDiv().SizeFull()
	}
	return gpui.NewDiv().
		SizeFull().
		Child(gpui.NewCanvas(
			func(_ gpui.Bounds[gpui.Pixels], _ *gpui.Window, _ *gpui.App) struct{} { return struct{}{} },
			func(_ gpui.Bounds[gpui.Pixels], _ struct{}, window *gpui.Window, _ *gpui.App) {
				window.WithGlobalID(gpui.ElementIDName("cached-resource"), func(id *gpui.GlobalElementID, window *gpui.Window) struct{} {
					return window.WithElementState(id, func(state gpui.Option[*CachedResource], _ *gpui.Window) (struct{}, *CachedResource) {
						if existing, ok := state.Get(); ok {
							return struct{}{}, existing
						}
						return struct{}{}, &CachedResource{drops: &v.stateDrops}
					})
				})
			},
		).SizeFull())
}
