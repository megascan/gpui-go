//go:build ios

package ios

import (
	"sync"

	"github.com/ebitengine/purego"

	"github.com/megascan/gpui-go/internal/apple/objc"
	"github.com/megascan/gpui-go/internal/apple/uikit"
)

const libobjcPath = "/usr/lib/libobjc.A.dylib"

var (
	objcInitWeak    func(location *objc.ID, value objc.ID) objc.ID
	objcLoadWeakRet func(location *objc.ID) objc.ID
	objcDestroyWeak func(location *objc.ID)
)

var loadRuntime = sync.OnceValue(func() error {
	if err := uikit.Load(); err != nil {
		return err
	}
	lib, err := purego.Dlopen(libobjcPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&objcInitWeak, lib, "objc_initWeak")
	purego.RegisterLibFunc(&objcLoadWeakRet, lib, "objc_loadWeakRetained")
	purego.RegisterLibFunc(&objcDestroyWeak, lib, "objc_destroyWeak")
	return nil
})

func mustLoadRuntime() {
	if err := loadRuntime(); err != nil {
		panic(err)
	}
}

func nsStringAutoreleased(s string) objc.ID {
	if s == "" {
		return objc.Nil
	}
	return objc.Autorelease(objc.NSStringFromGo(s))
}

func nsArrayAutoreleased(items []objc.ID) objc.ID {
	return objc.Autorelease(objc.NSArrayFromIDs(items))
}

func autoreleaseReturn(id objc.ID) objc.ID {
	if id == objc.Nil {
		return objc.Nil
	}
	return objc.Autorelease(objc.Retain(id))
}

func toUIKitTraits(t Trait) uikit.UIAccessibilityTraits {
	out := uikit.UIAccessibilityTraitNone()
	if t.Contains(TraitButton) {
		out |= uikit.UIAccessibilityTraitButton()
	}
	if t.Contains(TraitLink) {
		out |= uikit.UIAccessibilityTraitLink()
	}
	if t.Contains(TraitImage) {
		out |= uikit.UIAccessibilityTraitImage()
	}
	if t.Contains(TraitSelected) {
		out |= uikit.UIAccessibilityTraitSelected()
	}
	if t.Contains(TraitStaticText) {
		out |= uikit.UIAccessibilityTraitStaticText()
	}
	if t.Contains(TraitNotEnabled) {
		out |= uikit.UIAccessibilityTraitNotEnabled()
	}
	if t.Contains(TraitUpdatesFrequently) {
		out |= uikit.UIAccessibilityTraitUpdatesFrequently()
	}
	if t.Contains(TraitSearchField) {
		out |= uikit.UIAccessibilityTraitSearchField()
	}
	if t.Contains(TraitAdjustable) {
		out |= uikit.UIAccessibilityTraitAdjustable()
	}
	if t.Contains(TraitTabBar) {
		out |= uikit.UIAccessibilityTraitTabBar()
	}
	if t.Contains(TraitHeader) {
		out |= uikit.UIAccessibilityTraitHeader()
	}
	return out
}

type weakID struct {
	mu        sync.Mutex
	slot      *objc.ID
	destroyed bool
}

func newWeakID(id objc.ID) *weakID {
	mustLoadRuntime()
	w := &weakID{slot: new(objc.ID)}
	objcInitWeak(w.slot, id)
	return w
}

func (w *weakID) load() objc.ID {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.destroyed {
		return objc.Nil
	}
	return objcLoadWeakRet(w.slot)
}

func (w *weakID) destroy() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.destroyed {
		return
	}
	w.destroyed = true
	objcDestroyWeak(w.slot)
}
