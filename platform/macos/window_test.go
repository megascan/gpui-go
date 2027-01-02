//go:build darwin && !ios

package macos

import (
	"sync"
	"sync/atomic"
	"testing"

	gpui "github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/internal/apple/mtl"
	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/platform/apple"
)

var testScreenDeviceDescription objc.ID

func testScreenDeviceDescriptionMethod(_ objc.ID, _ objc.SEL) objc.ID {
	return testScreenDeviceDescription
}

func TestWindow_DisplayIDForScreenHandlesMissingMetadata(t *testing.T) {
	if _, ok := displayIDForScreen(objc.Nil); ok {
		t.Fatal("expected no display id for a nil screen")
	}
	objc.AutoreleasePool(func() {
		class, err := objc.RegisterClass("GPUIDisplayIdTestScreen", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objc.Sel("deviceDescription"), Fn: testScreenDeviceDescriptionMethod},
		})
		if err != nil {
			t.Fatalf("test screen class: %v", err)
		}
		screen := objc.SendClass[objc.ID](class, objc.Sel("new"))
		defer objc.Release(screen)

		testScreenDeviceDescription = objc.Nil
		if _, ok := displayIDForScreen(screen); ok {
			t.Fatal("expected no display id without a device description")
		}

		dictionary := objc.SendClass[objc.ID](objc.GetClass("NSMutableDictionary"), objc.Sel("new"))
		defer objc.Release(dictionary)
		testScreenDeviceDescription = dictionary
		if _, ok := displayIDForScreen(screen); ok {
			t.Fatal("expected no display id without NSScreenNumber")
		}

		for _, displayID := range []uint32{0, 42} {
			number := objc.SendClass[objc.ID](objc.GetClass("NSNumber"), objc.Sel("numberWithUnsignedInt:"), displayID)
			objc.SendVoid(dictionary, objc.Sel("setObject:forKey:"), number, nsString("NSScreenNumber"))
			got, ok := displayIDForScreen(screen)
			if !ok || got != displayID {
				t.Fatalf("displayIDForScreen = (%d, %v), want (%d, true)", got, ok, displayID)
			}
		}
	})
}

var (
	testTrackedObjMu      sync.Mutex
	testTrackedObjDealloc = map[objc.ID]int{}
	testUpdateDrawable    objc.ID
)

func testTrackedObjectDealloc(this objc.ID, _ objc.SEL) {
	testTrackedObjMu.Lock()
	testTrackedObjDealloc[this]++
	testTrackedObjMu.Unlock()
	objc.SendSuper[objc.ID](this, objc.Sel("dealloc"))
}

func testTrackedDeallocCount(id objc.ID) int {
	testTrackedObjMu.Lock()
	defer testTrackedObjMu.Unlock()
	return testTrackedObjDealloc[id]
}

func testTrackedObjectClass(t *testing.T) objc.Class {
	t.Helper()
	class, err := objc.RegisterClass("GPUITestTrackedObject", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objc.Sel("dealloc"), Fn: testTrackedObjectDealloc},
	})
	if err != nil {
		t.Fatalf("register tracked object class: %v", err)
	}
	return class
}

func newTrackedObject(class objc.Class) objc.ID {
	obj := objc.SendClass[objc.ID](class, objc.Sel("new"))
	testTrackedObjMu.Lock()
	delete(testTrackedObjDealloc, obj)
	testTrackedObjMu.Unlock()
	return obj
}

func testUpdateDrawableMethod(_ objc.ID, _ objc.SEL) objc.ID {
	return testUpdateDrawable
}

func TestWindow_MetalFrameRetainsAndReleasesDrawable(t *testing.T) {
	objc.AutoreleasePool(func() {
		trackedClass := testTrackedObjectClass(t)
		updateClass, err := objc.RegisterClass("GPUITestMetalDisplayLinkUpdate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objc.Sel("drawable"), Fn: testUpdateDrawableMethod},
		})
		if err != nil {
			t.Fatalf("register display link update class: %v", err)
		}
		update := objc.SendClass[objc.ID](updateClass, objc.Sel("new"))
		defer objc.Release(update)

		renderer := &apple.MetalRenderer{}
		renderer.SetDisplayLinkAttached(true)

		drawnDrawable := newTrackedObject(trackedClass)
		testUpdateDrawable = drawnDrawable
		state := &lockedWindowState{
			macWindowState: macWindowState{
				frameSource: frameSource{metal: &MetalFrames{}},
				renderer:    renderer,
				requestFrameCallback: func(gpui.RequestFrameOptions) {
					consumed := renderer.SetFrameDrawable(0)
					if consumed == 0 {
						t.Error("expected metalFrame to set a drawable before callback")
						return
					}
					mtl.Release(consumed)
				},
			},
		}
		metalFrame(state, update)
		if got := testTrackedDeallocCount(drawnDrawable); got != 0 {
			t.Fatalf("drawn drawable deallocated early: count = %d", got)
		}
		objc.Release(drawnDrawable)
		if got := testTrackedDeallocCount(drawnDrawable); got != 1 {
			t.Fatalf("drawn drawable dealloc count = %d, want 1", got)
		}

		skippedDrawable := newTrackedObject(trackedClass)
		testUpdateDrawable = skippedDrawable
		state.requestFrameCallback = func(gpui.RequestFrameOptions) {}
		metalFrame(state, update)
		if pending := renderer.SetFrameDrawable(0); pending != 0 {
			mtl.Release(pending)
			t.Fatal("expected metalFrame to clear unused drawable")
		}
		if got := testTrackedDeallocCount(skippedDrawable); got != 0 {
			t.Fatalf("skipped drawable deallocated early: count = %d", got)
		}
		objc.Release(skippedDrawable)
		if got := testTrackedDeallocCount(skippedDrawable); got != 1 {
			t.Fatalf("skipped drawable dealloc count = %d, want 1", got)
		}

		staleDrawable := newTrackedObject(trackedClass)
		replacementDrawable := newTrackedObject(trackedClass)
		renderer.SetFrameDrawable(mtl.Drawable(staleDrawable))
		testUpdateDrawable = replacementDrawable
		metalFrame(state, update)
		if got := testTrackedDeallocCount(staleDrawable); got != 1 {
			t.Fatalf("replaced drawable dealloc count = %d, want 1", got)
		}
		objc.Release(replacementDrawable)
		if got := testTrackedDeallocCount(replacementDrawable); got != 1 {
			t.Fatalf("replacement drawable dealloc count = %d, want 1", got)
		}
	})
}

func TestWindow_CloseMarksClosedAndReleasesRetainedHandlesIdempotently(t *testing.T) {
	objc.AutoreleasePool(func() {
		trackedClass := testTrackedObjectClass(t)
		mouseEvent := newTrackedObject(trackedClass)
		keyEvent := newTrackedObject(trackedClass)
		viewObj := newTrackedObject(trackedClass)
		containerObj := newTrackedObject(trackedClass)

		closed := &atomic.Bool{}
		state := &lockedWindowState{
			macWindowState: macWindowState{
				closed:                 closed,
				lastLeftMouseDownEvent: objc.Own(mouseEvent),
				nativeViews: nativeViews{
					passedUpKeyEquivalent: objc.Own(keyEvent),
					views: []attachedView{
						{
							id:        gpui.NativeViewID(1),
							view:      objc.Own(viewObj),
							container: objc.Own(containerObj),
						},
					},
				},
			},
		}
		window := &MacWindow{state: state}
		window.Close()

		if !closed.Load() {
			t.Fatal("MacWindow.Close must set closed synchronously")
		}
		ifWindowNotClosed(closed, func() {
			t.Fatal("ifWindowNotClosed ran after MacWindow.Close")
		})
		if state.lastLeftMouseDownEvent != nil {
			t.Fatal("lastLeftMouseDownEvent was not cleared")
		}
		if state.nativeViews.passedUpKeyEquivalent != nil {
			t.Fatal("passedUpKeyEquivalent was not cleared")
		}
		if len(state.nativeViews.views) != 0 {
			t.Fatalf("nativeViews.views len = %d, want 0", len(state.nativeViews.views))
		}
		for name, id := range map[string]objc.ID{
			"lastLeftMouseDownEvent": mouseEvent,
			"passedUpKeyEquivalent":  keyEvent,
			"attachedView.view":      viewObj,
			"attachedView.container": containerObj,
		} {
			if got := testTrackedDeallocCount(id); got != 1 {
				t.Fatalf("%s dealloc count = %d, want 1", name, got)
			}
		}

		window.Close()
		for name, id := range map[string]objc.ID{
			"lastLeftMouseDownEvent": mouseEvent,
			"passedUpKeyEquivalent":  keyEvent,
			"attachedView.view":      viewObj,
			"attachedView.container": containerObj,
		} {
			if got := testTrackedDeallocCount(id); got != 1 {
				t.Fatalf("%s dealloc count after second Close = %d, want 1", name, got)
			}
		}
	})
}
