package gpui

import (
	"testing"
	"time"
)

type dropTestValueState struct {
	drops *int
}

func (s dropTestValueState) DropElementState() {
	*s.drops++
}

type dropTestPtrReceiverState struct {
	drops *int
}

func (s *dropTestPtrReceiverState) DropElementState() {
	*s.drops++
}

type dropTestPointerState struct {
	drops *int
}

func (s *dropTestPointerState) DropElementState() {
	*s.drops++
}

type dropTestTypedNilState struct {
	marker int
}

func (s *dropTestTypedNilState) DropElementState() {
	_ = s.marker
}

type dropTestTrackedEntity struct{}

type dropTestTrackedView struct{}

func (*dropTestTrackedView) Render(*Window, *Context[dropTestTrackedView]) IntoElement {
	return Empty{}
}

type elementStateDropTestView struct {
	mounted        bool
	valueDrops     int
	ptrRecvDrops   int
	pointerDrops   int
	entityDrops    int
	anyEntityDrops int
	anyViewDrops   int
	subDrops       int
	manualDrops    int
	weakFocus      WeakFocusHandle
}

func (v *elementStateDropTestView) Render(_ *Window, cx *Context[elementStateDropTestView]) IntoElement {
	if !v.mounted {
		return NewDiv().SizeFull()
	}
	return NewDiv().SizeFull().Child(NewCanvas(
		func(Bounds[Pixels], *Window, *App) struct{} { return struct{}{} },
		func(_ Bounds[Pixels], _ struct{}, window *Window, cx *App) {
			window.WithGlobalID(NewElementID("drop-value"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[dropTestValueState], _ *Window) (struct{}, dropTestValueState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, dropTestValueState{drops: &v.valueDrops}
				})
			})
			window.WithGlobalID(NewElementID("drop-ptr-recv"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[dropTestPtrReceiverState], _ *Window) (struct{}, dropTestPtrReceiverState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, dropTestPtrReceiverState{drops: &v.ptrRecvDrops}
				})
			})
			window.WithGlobalID(NewElementID("drop-pointer"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[*dropTestPointerState], _ *Window) (struct{}, *dropTestPointerState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, &dropTestPointerState{drops: &v.pointerDrops}
				})
			})
			window.WithGlobalID(NewElementID("drop-typed-nil"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[*dropTestTypedNilState], _ *Window) (struct{}, *dropTestTypedNilState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, (*dropTestTypedNilState)(nil)
				})
			})
			window.WithGlobalID(NewElementID("drop-entity"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[Entity[dropTestTrackedEntity]], _ *Window) (struct{}, Entity[dropTestTrackedEntity]) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					e := cx.New(func(cx *Context[dropTestTrackedEntity]) *dropTestTrackedEntity {
						cx.OnRelease(func(*dropTestTrackedEntity, *App) { v.entityDrops++ }).Detach()
						return &dropTestTrackedEntity{}
					})
					return struct{}{}, e
				})
			})
			window.WithGlobalID(NewElementID("drop-any-entity"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[AnyEntity], _ *Window) (struct{}, AnyEntity) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					e := cx.New(func(cx *Context[dropTestTrackedEntity]) *dropTestTrackedEntity {
						cx.OnRelease(func(*dropTestTrackedEntity, *App) { v.anyEntityDrops++ }).Detach()
						return &dropTestTrackedEntity{}
					})
					return struct{}{}, e.IntoAny()
				})
			})
			window.WithGlobalID(NewElementID("drop-any-view"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[AnyView], _ *Window) (struct{}, AnyView) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					e := cx.New(func(cx *Context[dropTestTrackedView]) *dropTestTrackedView {
						cx.OnRelease(func(*dropTestTrackedView, *App) { v.anyViewDrops++ }).Detach()
						return &dropTestTrackedView{}
					})
					return struct{}{}, AnyViewFromEntity(e)
				})
			})
			window.WithGlobalID(NewElementID("drop-focus"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[FocusHandle], _ *Window) (struct{}, FocusHandle) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					fh := cx.FocusHandle()
					v.weakFocus = fh.Downgrade()
					return struct{}{}, fh
				})
			})
			window.WithGlobalID(NewElementID("drop-sub"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[Subscription], _ *Window) (struct{}, Subscription) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, NewSubscription(func() { v.subDrops++ })
				})
			})
			window.WithGlobalID(NewElementID("drop-manual"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[Entity[dropTestTrackedEntity]], _ *Window) (struct{}, Entity[dropTestTrackedEntity]) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					e := cx.New(func(cx *Context[dropTestTrackedEntity]) *dropTestTrackedEntity {
						cx.OnRelease(func(*dropTestTrackedEntity, *App) { v.manualDrops++ }).Detach()
						return &dropTestTrackedEntity{}
					})
					e.Release()
					return struct{}{}, e
				})
			})
			window.WithGlobalID(NewElementID("drop-native-view"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[NativeView], _ *Window) (struct{}, NativeView) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					nv, err := NewNativeView(1, window, cx)
					if err != nil {
						panic(err)
					}
					return struct{}{}, nv
				})
			})
		},
	).SizeFull())
}

func TestElementStateDropper_ValuePointerAndHandlesOnUnmountAndWindowClose(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[elementStateDropTestView]) *elementStateDropTestView {
			return &elementStateDropTestView{mounted: true}
		})
		platformWindow := cx.testWindow(window.AnyWindowHandle)
		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		var viewPtr *elementStateDropTestView
		windowTestMust(window.Update(cx, func(v *elementStateDropTestView, _ *Window, _ *Context[elementStateDropTestView]) {
			viewPtr = v
			if v.valueDrops != 0 || v.ptrRecvDrops != 0 || v.pointerDrops != 0 || v.entityDrops != 0 || v.anyEntityDrops != 0 || v.anyViewDrops != 0 || v.subDrops != 0 {
				t.Fatalf("dropped while mounted: value=%d ptrRecv=%d ptr=%d entity=%d anyEntity=%d anyView=%d sub=%d",
					v.valueDrops, v.ptrRecvDrops, v.pointerDrops, v.entityDrops, v.anyEntityDrops, v.anyViewDrops, v.subDrops)
			}
			if v.manualDrops != 1 {
				t.Fatalf("manually released entity drops = %d, want 1", v.manualDrops)
			}
			if fh, ok := v.weakFocus.Upgrade(); !ok {
				t.Fatal("focus handle not live while mounted")
			} else {
				fh.Release()
			}
			if got := platformWindow.AttachedNativeViewCount(); got != 1 {
				t.Fatalf("attached native views while mounted = %d, want 1", got)
			}
			v.mounted = false
		}))

		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		if viewPtr.valueDrops != 1 || viewPtr.ptrRecvDrops != 1 || viewPtr.pointerDrops != 1 || viewPtr.entityDrops != 1 || viewPtr.anyEntityDrops != 1 || viewPtr.anyViewDrops != 1 || viewPtr.subDrops != 1 || viewPtr.manualDrops != 1 {
			t.Fatalf("drops after unmount: value=%d ptrRecv=%d ptr=%d entity=%d anyEntity=%d anyView=%d sub=%d manual=%d",
				viewPtr.valueDrops, viewPtr.ptrRecvDrops, viewPtr.pointerDrops, viewPtr.entityDrops, viewPtr.anyEntityDrops, viewPtr.anyViewDrops, viewPtr.subDrops, viewPtr.manualDrops)
		}
		if fh, ok := viewPtr.weakFocus.Upgrade(); ok {
			fh.Release()
			t.Fatal("focus handle still live after unmount")
		}
		if got := platformWindow.AttachedNativeViewCount(); got != 0 {
			t.Fatalf("attached native views after unmount = %d, want 0", got)
		}

		window2 := cx.AddWindow(func(_ *Window, _ *Context[elementStateDropTestView]) *elementStateDropTestView {
			return &elementStateDropTestView{mounted: true}
		})
		platformWindow2 := cx.testWindow(window2.AnyWindowHandle)
		divTestDraw(cx, window2.AnyWindowHandle)
		var view2 *elementStateDropTestView
		windowTestMust(window2.Update(cx, func(v *elementStateDropTestView, w *Window, _ *Context[elementStateDropTestView]) {
			view2 = v
			w.RemoveWindow()
		}))
		cx.Update(func(*App) {})

		if view2.valueDrops != 1 || view2.ptrRecvDrops != 1 || view2.pointerDrops != 1 || view2.entityDrops != 1 || view2.anyEntityDrops != 1 || view2.anyViewDrops != 1 || view2.subDrops != 1 || view2.manualDrops != 1 {
			t.Fatalf("drops after window close: value=%d ptrRecv=%d ptr=%d entity=%d anyEntity=%d anyView=%d sub=%d manual=%d",
				view2.valueDrops, view2.ptrRecvDrops, view2.pointerDrops, view2.entityDrops, view2.anyEntityDrops, view2.anyViewDrops, view2.subDrops, view2.manualDrops)
		}
		if fh, ok := view2.weakFocus.Upgrade(); ok {
			fh.Release()
			t.Fatal("focus handle still live after window close")
		}
		if got := platformWindow2.AttachedNativeViewCount(); got != 0 {
			t.Fatalf("attached native views after window close = %d, want 0", got)
		}
	})
}

type keyedStateDropTestView struct {
	mounted          bool
	keyedInits       int
	keyedReleases    int
	useStateInits    int
	useStateReleases int
	retainAllWeak    AnyWeakEntity
}

func (v *keyedStateDropTestView) Render(window *Window, cx *Context[keyedStateDropTestView]) IntoElement {
	if !v.mounted {
		return NewDiv().SizeFull()
	}
	return NewDiv().SizeFull().Child(NewCanvas(
		func(Bounds[Pixels], *Window, *App) struct{} { return struct{}{} },
		func(_ Bounds[Pixels], _ struct{}, window *Window, cx *App) {
			keyed := window.UseKeyedState(NewElementID("keyed-drop-test"), cx, func(_ *Window, cx *Context[dropTestTrackedEntity]) *dropTestTrackedEntity {
				v.keyedInits++
				cx.OnRelease(func(*dropTestTrackedEntity, *App) { v.keyedReleases++ }).Detach()
				return &dropTestTrackedEntity{}
			})
			window.DeferFrameDrop(keyed.Release)

			used := window.UseState(cx, func(_ *Window, cx *Context[dropTestTrackedEntity]) *dropTestTrackedEntity {
				v.useStateInits++
				cx.OnRelease(func(*dropTestTrackedEntity, *App) { v.useStateReleases++ }).Detach()
				return &dropTestTrackedEntity{}
			})
			window.DeferFrameDrop(used.Release)

			cache := RetainAll("retain-all-drop-test").Provide(window, cx)
			v.retainAllWeak = cache.imageCache
		},
	).SizeFull())
}

func TestElementStateDropper_UseKeyedStateUseStateAndRetainAllDropOnUnmount(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[keyedStateDropTestView]) *keyedStateDropTestView {
			return &keyedStateDropTestView{mounted: true}
		})
		divTestDraw(cx, window.AnyWindowHandle)
		divTestDraw(cx, window.AnyWindowHandle)

		var viewPtr *keyedStateDropTestView
		windowTestMust(window.Update(cx, func(v *keyedStateDropTestView, _ *Window, _ *Context[keyedStateDropTestView]) {
			viewPtr = v
			if v.keyedInits != 1 || v.useStateInits != 1 {
				t.Fatalf("inits = (%d, %d), want (1, 1)", v.keyedInits, v.useStateInits)
			}
			if v.keyedReleases != 0 || v.useStateReleases != 0 {
				t.Fatalf("released while mounted: keyed=%d useState=%d", v.keyedReleases, v.useStateReleases)
			}
			if entity, ok := v.retainAllWeak.Upgrade(); !ok {
				t.Fatal("RetainAll cache not live while mounted")
			} else {
				entity.Release()
			}
			v.mounted = false
		}))

		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		if viewPtr.keyedReleases != 1 || viewPtr.useStateReleases != 1 {
			t.Fatalf("releases after unmount: keyed=%d useState=%d, want (1, 1)", viewPtr.keyedReleases, viewPtr.useStateReleases)
		}
		if entity, ok := viewPtr.retainAllWeak.Upgrade(); ok {
			entity.Release()
			t.Fatal("RetainAll cache still live after unmount")
		}
	})
}

type interactiveTextTooltipDropView struct {
	mounted        bool
	tooltipBuilt   int
	tooltipDropped int
}

func (v *interactiveTextTooltipDropView) Render(_ *Window, _ *Context[interactiveTextTooltipDropView]) IntoElement {
	if !v.mounted {
		return NewDiv().SizeFull()
	}
	return NewDiv().SizeFull().Child(
		NewInteractiveText(NewElementID("drop-interactive-text"), NewStyledText("hello world")).
			Tooltip(func(_ int, _ *Window, cx *App) (AnyView, bool) {
				v.tooltipBuilt++
				tip := cx.New(func(cx *Context[dropTestTrackedView]) *dropTestTrackedView {
					cx.OnRelease(func(*dropTestTrackedView, *App) { v.tooltipDropped++ }).Detach()
					return &dropTestTrackedView{}
				})
				return AnyViewFromEntity(tip), true
			}),
	)
}

func TestElementStateDropper_InteractiveTextStateDropsActiveTooltip(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[interactiveTextTooltipDropView]) *interactiveTextTooltipDropView {
			return &interactiveTextTooltipDropView{mounted: true}
		})
		divTestDraw(cx, window.AnyWindowHandle)

		divTestUpdateWindow(cx, window.AnyWindowHandle, func(w *Window, cx *App) {
			w.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(5.), Px(5.))}.ToPlatformInput(), cx)
		})
		cx.Executor().AdvanceClock(defaultTooltipShowDelay + time.Millisecond)
		cx.RunUntilParked()
		divTestDraw(cx, window.AnyWindowHandle)

		var viewPtr *interactiveTextTooltipDropView
		windowTestMust(window.Update(cx, func(v *interactiveTextTooltipDropView, _ *Window, _ *Context[interactiveTextTooltipDropView]) {
			viewPtr = v
			if v.tooltipBuilt != 1 {
				t.Fatalf("tooltipBuilt = %d, want 1", v.tooltipBuilt)
			}
			if v.tooltipDropped != 0 {
				t.Fatalf("tooltipDropped while visible = %d, want 0", v.tooltipDropped)
			}
			v.mounted = false
		}))

		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		if viewPtr.tooltipDropped != 1 {
			t.Fatalf("tooltipDropped after unmount = %d, want 1", viewPtr.tooltipDropped)
		}

		window2 := cx.AddWindow(func(_ *Window, _ *Context[interactiveTextTooltipDropView]) *interactiveTextTooltipDropView {
			return &interactiveTextTooltipDropView{mounted: true}
		})
		divTestDraw(cx, window2.AnyWindowHandle)
		divTestUpdateWindow(cx, window2.AnyWindowHandle, func(w *Window, cx *App) {
			w.DispatchEvent(MouseMoveEvent{Position: NewPoint(Px(5.), Px(5.))}.ToPlatformInput(), cx)
		})
		windowTestMust(window2.Update(cx, func(v *interactiveTextTooltipDropView, _ *Window, _ *Context[interactiveTextTooltipDropView]) {
			v.mounted = false
		}))
		divTestDraw(cx, window2.AnyWindowHandle)
		cx.Executor().AdvanceClock(defaultTooltipShowDelay + time.Millisecond)
		cx.RunUntilParked()

		windowTestMust(window2.Update(cx, func(v *interactiveTextTooltipDropView, _ *Window, _ *Context[interactiveTextTooltipDropView]) {
			if v.tooltipBuilt != 0 {
				t.Fatalf("cancelled tooltip timer still built tooltip: %d", v.tooltipBuilt)
			}
		}))
	})
}

type animationStepWakeDropView struct {
	mounted bool
	renders int
}

func (v *animationStepWakeDropView) Render(_ *Window, _ *Context[animationStepWakeDropView]) IntoElement {
	v.renders++
	if !v.mounted {
		return NewDiv().SizeFull()
	}
	return NewDiv().SizeFull().Child(
		WithAnimation(
			NewDiv().SizeFull(),
			"step-wake-drop-anim",
			NewAnimation(time.Second).WithSteps(4).Repeat(),
			func(el *Div, _ float32) *Div { return el },
		),
	)
}

func TestElementStateDropper_AnimationStateCancelsStepWakeOnUnmount(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[animationStepWakeDropView]) *animationStepWakeDropView {
			return &animationStepWakeDropView{mounted: true}
		})
		divTestDraw(cx, window.AnyWindowHandle)

		var rendersAfterUnmount int
		windowTestMust(window.Update(cx, func(v *animationStepWakeDropView, _ *Window, _ *Context[animationStepWakeDropView]) {
			v.mounted = false
		}))
		divTestDraw(cx, window.AnyWindowHandle)
		windowTestMust(window.Update(cx, func(v *animationStepWakeDropView, _ *Window, _ *Context[animationStepWakeDropView]) {
			rendersAfterUnmount = v.renders
		}))

		cx.Executor().AdvanceClock(2 * time.Second)
		cx.RunUntilParked()

		windowTestMust(window.Update(cx, func(v *animationStepWakeDropView, _ *Window, _ *Context[animationStepWakeDropView]) {
			if v.renders != rendersAfterUnmount {
				t.Fatalf("cancelled stepWake triggered render: %d != %d", v.renders, rendersAfterUnmount)
			}
		}))
	})
}

type imgLoadingDropView struct {
	mounted bool
	renders int
}

func (v *imgLoadingDropView) Render(_ *Window, _ *Context[imgLoadingDropView]) IntoElement {
	v.renders++
	if !v.mounted {
		return NewDiv().SizeFull()
	}
	return NewDiv().SizeFull().Child(
		NewImg(ImageSourceCustom{
			Load: func(*Window, *App) (*RenderImage, bool, error) { return nil, false, nil },
		}).ID("loading-img-drop-test"),
	)
}

func TestElementStateDropper_ImgStateCancelsStartedLoadingOnUnmount(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[imgLoadingDropView]) *imgLoadingDropView {
			return &imgLoadingDropView{mounted: true}
		})
		divTestDraw(cx, window.AnyWindowHandle)

		windowTestMust(window.Update(cx, func(v *imgLoadingDropView, _ *Window, _ *Context[imgLoadingDropView]) {
			v.mounted = false
		}))
		divTestDraw(cx, window.AnyWindowHandle)
		var rendersAfterUnmount int
		windowTestMust(window.Update(cx, func(v *imgLoadingDropView, _ *Window, _ *Context[imgLoadingDropView]) {
			rendersAfterUnmount = v.renders
		}))

		cx.Executor().AdvanceClock(2 * LoadingDelay)
		cx.RunUntilParked()

		windowTestMust(window.Update(cx, func(v *imgLoadingDropView, _ *Window, _ *Context[imgLoadingDropView]) {
			if v.renders != rendersAfterUnmount {
				t.Fatalf("cancelled img startedLoading timer triggered render: %d != %d", v.renders, rendersAfterUnmount)
			}
		}))
	})
}

type deferFrameDropTestView struct {
	dropRan       bool
	nativeViewOpt Option[NativeView]
}

func (v *deferFrameDropTestView) Render(window *Window, _ *Context[deferFrameDropTestView]) IntoElement {
	window.DeferFrameDrop(nil)
	window.DeferFrameDrop(func() { v.dropRan = true })
	div := NewDiv().SizeFull()
	if nv, ok := v.nativeViewOpt.Take().Get(); ok {
		div = div.Child(nv)
	}
	return div
}

func TestWindow_DeferFrameDropAndNativeViewElementReleaseAtArenaClear(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(*Window, *Context[deferFrameDropTestView]) *deferFrameDropTestView {
			return &deferFrameDropTestView{}
		})
		platformWindow := cx.testWindow(window.AnyWindowHandle)

		var dropBeforeClear bool
		var attachedBeforeClear int
		divTestUpdateWindow(cx, window.AnyWindowHandle, func(w *Window, cx *App) {
			root, ok := w.Root[deferFrameDropTestView]()
			if !ok {
				t.Fatal("missing root view")
			}
			entity := root.Expect("root view type")
			defer entity.Release()
			nv, err := NewNativeView(1, w, cx)
			if err != nil {
				t.Fatalf("NewNativeView: %v", err)
			}
			entity.Update(cx, func(v *deferFrameDropTestView, _ *Context[deferFrameDropTestView]) {
				v.dropRan = false
				v.nativeViewOpt = Some(nv)
			})
			clearNeeded := w.Draw(cx)
			attachedBeforeClear = platformWindow.AttachedNativeViewCount()
			dropBeforeClear = entity.Read(cx).dropRan
			clearNeeded.Clear(cx)
		})

		if dropBeforeClear {
			t.Fatal("DeferFrameDrop ran before ArenaClearNeeded.Clear")
		}
		if attachedBeforeClear != 1 {
			t.Fatalf("attached before clear = %d, want 1", attachedBeforeClear)
		}
		windowTestMust(window.Update(cx, func(v *deferFrameDropTestView, _ *Window, _ *Context[deferFrameDropTestView]) {
			if !v.dropRan {
				t.Fatal("DeferFrameDrop did not run on ArenaClearNeeded.Clear")
			}
		}))
		if got := platformWindow.AttachedNativeViewCount(); got != 0 {
			t.Fatalf("attached after clear = %d, want 0", got)
		}
	})
}

func TestListState_ReleaseDropsFocusHandlesAndIsIdempotent(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		var zero ListState
		zero.Release()

		cx := tc.Cx()
		state := NewListState(0, ListAlignmentTop, Px(0.))
		var weaks []WeakFocusHandle
		cx.Update(func(cx *App) {
			f1 := cx.FocusHandle()
			f2 := cx.FocusHandle()
			f3 := cx.FocusHandle()
			weaks = []WeakFocusHandle{f1.Downgrade(), f2.Downgrade(), f3.Downgrade()}
			state.SpliceFocusable(Range{}, Some(f1), Some(f2), None[FocusHandle](), Some(f3))
		})
		cx.Update(func(*App) {})
		if got := state.ItemCount(); got != 4 {
			t.Fatalf("item count = %d, want 4", got)
		}
		for i, w := range weaks {
			fh, ok := w.Upgrade()
			if !ok {
				t.Fatalf("focus handle %d not live before Release", i)
			}
			fh.Release()
		}

		state.Release()
		if got := state.ItemCount(); got != 0 {
			t.Fatalf("item count after Release = %d, want 0", got)
		}
		state.Release()
		cx.Update(func(*App) {})

		for i, w := range weaks {
			if fh, ok := w.Upgrade(); ok {
				fh.Release()
				t.Fatalf("focus handle %d still live after Release", i)
			}
		}
	})
}

type discardedBuildersView struct {
	viewDrops    int
	anyViewDrops int
	weakFocus    WeakFocusHandle
}

func (v *discardedBuildersView) Render(window *Window, cx *Context[discardedBuildersView]) IntoElement {
	childEntity := cx.App.New(func(cx *Context[dropTestTrackedView]) *dropTestTrackedView {
		cx.OnRelease(func(*dropTestTrackedView, *App) { v.viewDrops++ }).Detach()
		return &dropTestTrackedView{}
	})
	_ = childEntity.IntoAnyElement()

	anyChild := cx.App.New(func(cx *Context[dropTestTrackedView]) *dropTestTrackedView {
		cx.OnRelease(func(*dropTestTrackedView, *App) { v.anyViewDrops++ }).Detach()
		return &dropTestTrackedView{}
	})
	_ = AnyViewFromEntity(anyChild).IntoAnyElement()

	fh := cx.FocusHandle()
	v.weakFocus = fh.Downgrade()
	_ = NewDiv().TrackFocus(fh)
	fh.Release()

	nv, err := NewNativeView(1, window, cx.App)
	if err != nil {
		panic(err)
	}
	_ = nv.IntoElement()

	return NewDiv().SizeFull()
}

func TestBuilderDrops_DiscardedInRenderReleaseAtArenaClear(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(*Window, *Context[discardedBuildersView]) *discardedBuildersView {
			return &discardedBuildersView{}
		})
		platformWindow := cx.testWindow(window.AnyWindowHandle)

		var viewDropsBeforeClear, anyViewDropsBeforeClear, attachedBeforeClear int
		var focusLiveBeforeClear bool
		divTestUpdateWindow(cx, window.AnyWindowHandle, func(w *Window, cx *App) {
			root, ok := w.Root[discardedBuildersView]()
			if !ok {
				t.Fatal("missing root view")
			}
			entity := root.Expect("root view type")
			defer entity.Release()
			entity.Update(cx, func(v *discardedBuildersView, _ *Context[discardedBuildersView]) {
				v.viewDrops = 0
				v.anyViewDrops = 0
			})

			clearNeeded := w.Draw(cx)
			v := entity.Read(cx)
			viewDropsBeforeClear = v.viewDrops
			anyViewDropsBeforeClear = v.anyViewDrops
			attachedBeforeClear = platformWindow.AttachedNativeViewCount()
			if fh, ok := v.weakFocus.Upgrade(); ok {
				focusLiveBeforeClear = true
				fh.Release()
			}
			clearNeeded.Clear(cx)
		})
		cx.Update(func(*App) {})

		if viewDropsBeforeClear != 0 || anyViewDropsBeforeClear != 0 {
			t.Fatalf("view drops before clear = (%d, %d), want (0, 0)", viewDropsBeforeClear, anyViewDropsBeforeClear)
		}
		if attachedBeforeClear != 1 {
			t.Fatalf("attached native views before clear = %d, want 1", attachedBeforeClear)
		}
		if !focusLiveBeforeClear {
			t.Fatal("tracked focus handle released before ArenaClearNeeded.Clear")
		}

		windowTestMust(window.Update(cx, func(v *discardedBuildersView, _ *Window, _ *Context[discardedBuildersView]) {
			if v.viewDrops != 1 || v.anyViewDrops != 1 {
				t.Fatalf("view drops after clear = (%d, %d), want (1, 1)", v.viewDrops, v.anyViewDrops)
			}
			if fh, ok := v.weakFocus.Upgrade(); ok {
				fh.Release()
				t.Fatal("tracked focus handle still live after ArenaClearNeeded.Clear")
			}
		}))
		if got := platformWindow.AttachedNativeViewCount(); got != 0 {
			t.Fatalf("attached native views after clear = %d, want 0", got)
		}
	})
}

type trackFocusOverwriteView struct {
	h1                   FocusHandle
	h2                   FocusHandle
	firstReleasedInPlace bool
}

func (v *trackFocusOverwriteView) Drop(*App) {
	v.h1.Release()
	v.h2.Release()
}

func (v *trackFocusOverwriteView) Render(_ *Window, cx *Context[trackFocusOverwriteView]) IntoElement {
	temp1 := cx.FocusHandle()
	weak1 := temp1.Downgrade()
	div := NewDiv().TrackFocus(temp1)
	temp1.Release()

	div = div.TrackFocus(v.h2)
	if fh, ok := weak1.Upgrade(); ok {
		fh.Release()
	} else {
		v.firstReleasedInPlace = true
	}

	_ = NewDiv().TrackFocus(v.h1).TrackFocus(v.h2)

	return div.SizeFull()
}

func TestTrackFocus_OverwriteReleasesPreviousHandle(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, cx *Context[trackFocusOverwriteView]) *trackFocusOverwriteView {
			return &trackFocusOverwriteView{
				h1: cx.FocusHandle(),
				h2: cx.FocusHandle(),
			}
		})
		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		windowTestMust(window.Update(cx, func(v *trackFocusOverwriteView, _ *Window, _ *Context[trackFocusOverwriteView]) {
			if !v.firstReleasedInPlace {
				t.Fatal("previous TrackFocus handle was not released immediately on overwrite")
			}
		}))

		cx.Update(func(cx *App) {
			h1 := cx.FocusHandle()
			h2 := cx.FocusHandle()
			weak1 := h1.Downgrade()
			div := NewDiv().TrackFocus(h1)
			h1.Release()
			div = div.TrackFocus(h2)
			h2.Release()
			if fh, ok := weak1.Upgrade(); ok {
				fh.Release()
				t.Fatal("pre-draw TrackFocus overwrite did not release previous handle")
			}
			if ex := div.Interactivity().extra; ex != nil {
				if fh, ok := ex.trackedFocusHandle.Take().Get(); ok {
					fh.Release()
				}
			}
		})
	})
}

type processorTestView struct {
	value int
}

func (v *processorTestView) Render(_ *Window, cx *Context[processorTestView]) IntoElement {
	_ = cx.Processor(func(this *processorTestView, delta int, _ *Window, _ *Context[processorTestView]) int {
		return this.value + delta
	})
	return NewDiv().SizeFull()
}

func TestContext_Processor_WeakCaptureAndZeroAfterRelease(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[processorTestView]) *processorTestView {
			return &processorTestView{value: 10}
		})
		divTestDraw(cx, window.AnyWindowHandle)
		divTestDraw(cx, window.AnyWindowHandle)

		var proc func(int, *Window, *App) int
		var entity Entity[processorTestView]
		cx.Update(func(cx *App) {
			entity = cx.New(func(cx *Context[processorTestView]) *processorTestView {
				_ = cx.Processor(func(this *processorTestView, delta int, _ *Window, _ *Context[processorTestView]) int {
					return this.value + delta
				})
				proc = cx.Processor(func(this *processorTestView, delta int, _ *Window, _ *Context[processorTestView]) int {
					return this.value + delta
				})
				return &processorTestView{value: 40}
			})
		})

		divTestUpdateWindow(cx, window.AnyWindowHandle, func(w *Window, cx *App) {
			if got := proc(2, w, cx); got != 42 {
				t.Fatalf("live Processor returned %d, want 42", got)
			}
		})

		entity.Release()
		cx.Update(func(*App) {})

		divTestUpdateWindow(cx, window.AnyWindowHandle, func(w *Window, cx *App) {
			if got := proc(2, w, cx); got != 0 {
				t.Fatalf("released Processor returned %d, want 0", got)
			}
		})
	})
}

type listStateElementDropView struct {
	mounted bool
	weaks   []WeakFocusHandle
}

func (v *listStateElementDropView) Render(_ *Window, _ *Context[listStateElementDropView]) IntoElement {
	if !v.mounted {
		return NewDiv().SizeFull()
	}
	return NewDiv().SizeFull().Child(NewCanvas(
		func(Bounds[Pixels], *Window, *App) struct{} { return struct{}{} },
		func(_ Bounds[Pixels], _ struct{}, window *Window, cx *App) {
			window.WithGlobalID(NewElementID("drop-list-state"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[ListState], _ *Window) (struct{}, ListState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					ls := NewListState(0, ListAlignmentTop, Px(0.))
					f1 := cx.FocusHandle()
					f2 := cx.FocusHandle()
					v.weaks = []WeakFocusHandle{f1.Downgrade(), f2.Downgrade()}
					ls.SpliceFocusable(Range{}, Some(f1), Some(f2))
					return struct{}{}, ls
				})
			})
			window.WithGlobalID(NewElementID("drop-list-state-zero"), func(id *GlobalElementID, window *Window) struct{} {
				return window.WithElementState(id, func(state Option[ListState], _ *Window) (struct{}, ListState) {
					if s, ok := state.Get(); ok {
						return struct{}{}, s
					}
					return struct{}{}, ListState{}
				})
			})
		},
	).SizeFull())
}

func TestListState_DropElementStateOnUnmountAndWindowClose(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		window := cx.AddWindow(func(_ *Window, _ *Context[listStateElementDropView]) *listStateElementDropView {
			return &listStateElementDropView{mounted: true}
		})
		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		var viewPtr *listStateElementDropView
		windowTestMust(window.Update(cx, func(v *listStateElementDropView, _ *Window, _ *Context[listStateElementDropView]) {
			viewPtr = v
			for i, w := range v.weaks {
				fh, ok := w.Upgrade()
				if !ok {
					t.Fatalf("list focus handle %d not live while mounted", i)
				}
				fh.Release()
			}
			v.mounted = false
		}))

		divTestDraw(cx, window.AnyWindowHandle)
		cx.Update(func(*App) {})

		for i, w := range viewPtr.weaks {
			if fh, ok := w.Upgrade(); ok {
				fh.Release()
				t.Fatalf("list focus handle %d still live after unmount", i)
			}
		}

		window2 := cx.AddWindow(func(_ *Window, _ *Context[listStateElementDropView]) *listStateElementDropView {
			return &listStateElementDropView{mounted: true}
		})
		divTestDraw(cx, window2.AnyWindowHandle)
		var view2 *listStateElementDropView
		windowTestMust(window2.Update(cx, func(v *listStateElementDropView, w *Window, _ *Context[listStateElementDropView]) {
			view2 = v
			w.RemoveWindow()
		}))
		cx.Update(func(*App) {})

		for i, w := range view2.weaks {
			if fh, ok := w.Upgrade(); ok {
				fh.Release()
				t.Fatalf("list focus handle %d still live after window close", i)
			}
		}
	})
}
