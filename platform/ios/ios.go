//go:build ios

package ios

import gpui "github.com/megascan/gpui-go"

// CurrentPlatform returns the native platform implementation for iOS.
func CurrentPlatform(headless bool) gpui.Platform {
	return NewIosPlatform()
}
