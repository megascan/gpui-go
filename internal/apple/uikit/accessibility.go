//go:build darwin

package uikit

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/megascan/gpui-go/internal/apple/objc"
)

// UIAccessibilityNotifications identifies a UIKit accessibility notification posted via
// UIAccessibilityPostNotification.
type UIAccessibilityNotifications uint32

// UIAccessibilityTraits is a bitmask of UIKit accessibility traits.
type UIAccessibilityTraits uint64

// UIAccessibilityScrollDirection identifies a scroll direction passed to accessibilityScroll:.
type UIAccessibilityScrollDirection objc.NSInteger

const (
	// UIAccessibilityScrollDirectionRight scrolls right.
	UIAccessibilityScrollDirectionRight UIAccessibilityScrollDirection = 1
	// UIAccessibilityScrollDirectionLeft scrolls left.
	UIAccessibilityScrollDirectionLeft UIAccessibilityScrollDirection = 2
	// UIAccessibilityScrollDirectionUp scrolls up.
	UIAccessibilityScrollDirectionUp UIAccessibilityScrollDirection = 3
	// UIAccessibilityScrollDirectionDown scrolls down.
	UIAccessibilityScrollDirectionDown UIAccessibilityScrollDirection = 4
	// UIAccessibilityScrollDirectionNext scrolls to the next page.
	UIAccessibilityScrollDirectionNext UIAccessibilityScrollDirection = 5
	// UIAccessibilityScrollDirectionPrevious scrolls to the previous page.
	UIAccessibilityScrollDirectionPrevious UIAccessibilityScrollDirection = 6
)

var (
	a11yLoadOnce sync.Once
	a11yLoadErr  error

	uiAccessibilityIsVoiceOverRunning              func() bool
	uiAccessibilityIsSwitchControlRunning          func() bool
	uiAccessibilityPostNotification                func(notification uint32, argument objc.ID)
	uiAccessibilityConvertFrameToScreenCoordinates func(rect objc.CGRect, view objc.ID) objc.CGRect
)

func loadAccessibility() error {
	a11yLoadOnce.Do(func() {
		if err := Load(); err != nil {
			a11yLoadErr = err
			return
		}
		lib := Handle()
		for _, fn := range []struct {
			fptr any
			name string
		}{
			{&uiAccessibilityIsVoiceOverRunning, "UIAccessibilityIsVoiceOverRunning"},
			{&uiAccessibilityIsSwitchControlRunning, "UIAccessibilityIsSwitchControlRunning"},
			{&uiAccessibilityPostNotification, "UIAccessibilityPostNotification"},
			{&uiAccessibilityConvertFrameToScreenCoordinates, "UIAccessibilityConvertFrameToScreenCoordinates"},
		} {
			addr, err := purego.Dlsym(lib, fn.name)
			if err != nil {
				a11yLoadErr = fmt.Errorf("uikit: %w", err)
				return
			}
			purego.RegisterFunc(fn.fptr, addr)
		}
	})
	return a11yLoadErr
}

func mustLoadAccessibility() {
	if err := loadAccessibility(); err != nil {
		panic(err)
	}
}

func ptrAt(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func uint32Constant(name string) uint32 {
	addr, err := purego.Dlsym(Handle(), name)
	if err != nil {
		panic(fmt.Errorf("uikit: %w", err))
	}
	return *(*uint32)(ptrAt(addr))
}

func uint64Constant(name string) uint64 {
	addr, err := purego.Dlsym(Handle(), name)
	if err != nil {
		panic(fmt.Errorf("uikit: %w", err))
	}
	return *(*uint64)(ptrAt(addr))
}

func optionalUint64Constant(name string) uint64 {
	addr, err := purego.Dlsym(Handle(), name)
	if err != nil {
		return 0
	}
	return *(*uint64)(ptrAt(addr))
}

// UIAccessibilityIsVoiceOverRunning reports whether VoiceOver is currently running.
func UIAccessibilityIsVoiceOverRunning() bool {
	mustLoadAccessibility()
	return uiAccessibilityIsVoiceOverRunning()
}

// UIAccessibilityIsSwitchControlRunning reports whether Switch Control is currently running.
func UIAccessibilityIsSwitchControlRunning() bool {
	mustLoadAccessibility()
	return uiAccessibilityIsSwitchControlRunning()
}

// UIAccessibilityPostNotification posts a UIKit accessibility notification with argument.
func UIAccessibilityPostNotification(notification UIAccessibilityNotifications, argument objc.ID) {
	mustLoadAccessibility()
	uiAccessibilityPostNotification(uint32(notification), argument)
}

// UIAccessibilityConvertFrameToScreenCoordinates converts rect from view's coordinate space to
// screen coordinates.
func UIAccessibilityConvertFrameToScreenCoordinates(rect objc.CGRect, view objc.ID) objc.CGRect {
	mustLoadAccessibility()
	return uiAccessibilityConvertFrameToScreenCoordinates(rect, view)
}

// UIAccessibilityVoiceOverStatusDidChangeNotification returns UIKit's VoiceOver status notification name.
func UIAccessibilityVoiceOverStatusDidChangeNotification() objc.ID {
	return Constant("UIAccessibilityVoiceOverStatusDidChangeNotification")
}

// UIAccessibilitySwitchControlStatusDidChangeNotification returns UIKit's Switch Control status notification name.
func UIAccessibilitySwitchControlStatusDidChangeNotification() objc.ID {
	return Constant("UIAccessibilitySwitchControlStatusDidChangeNotification")
}

// UIAccessibilityScreenChangedNotification returns UIKit's screen-changed notification code.
func UIAccessibilityScreenChangedNotification() UIAccessibilityNotifications {
	return UIAccessibilityNotifications(uint32Constant("UIAccessibilityScreenChangedNotification"))
}

// UIAccessibilityLayoutChangedNotification returns UIKit's layout-changed notification code.
func UIAccessibilityLayoutChangedNotification() UIAccessibilityNotifications {
	return UIAccessibilityNotifications(uint32Constant("UIAccessibilityLayoutChangedNotification"))
}

// UIAccessibilityAnnouncementNotification returns UIKit's announcement notification code.
func UIAccessibilityAnnouncementNotification() UIAccessibilityNotifications {
	return UIAccessibilityNotifications(uint32Constant("UIAccessibilityAnnouncementNotification"))
}

// UIAccessibilityPageScrolledNotification returns UIKit's page-scrolled notification code.
func UIAccessibilityPageScrolledNotification() UIAccessibilityNotifications {
	return UIAccessibilityNotifications(uint32Constant("UIAccessibilityPageScrolledNotification"))
}

// UIAccessibilityTraitNone returns UIKit's none trait.
func UIAccessibilityTraitNone() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitNone"))
}

// UIAccessibilityTraitButton returns UIKit's button trait.
func UIAccessibilityTraitButton() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitButton"))
}

// UIAccessibilityTraitLink returns UIKit's link trait.
func UIAccessibilityTraitLink() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitLink"))
}

// UIAccessibilityTraitImage returns UIKit's image trait.
func UIAccessibilityTraitImage() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitImage"))
}

// UIAccessibilityTraitSelected returns UIKit's selected trait.
func UIAccessibilityTraitSelected() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitSelected"))
}

// UIAccessibilityTraitStaticText returns UIKit's static text trait.
func UIAccessibilityTraitStaticText() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitStaticText"))
}

// UIAccessibilityTraitNotEnabled returns UIKit's not-enabled trait.
func UIAccessibilityTraitNotEnabled() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitNotEnabled"))
}

// UIAccessibilityTraitUpdatesFrequently returns UIKit's updates-frequently trait.
func UIAccessibilityTraitUpdatesFrequently() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitUpdatesFrequently"))
}

// UIAccessibilityTraitSearchField returns UIKit's search-field trait.
func UIAccessibilityTraitSearchField() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitSearchField"))
}

// UIAccessibilityTraitAdjustable returns UIKit's adjustable trait.
func UIAccessibilityTraitAdjustable() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitAdjustable"))
}

// UIAccessibilityTraitHeader returns UIKit's header trait.
func UIAccessibilityTraitHeader() UIAccessibilityTraits {
	return UIAccessibilityTraits(uint64Constant("UIAccessibilityTraitHeader"))
}

// UIAccessibilityTraitTabBar returns UIKit's tab-bar trait.
func UIAccessibilityTraitTabBar() UIAccessibilityTraits {
	return UIAccessibilityTraits(optionalUint64Constant("UIAccessibilityTraitTabBar"))
}
