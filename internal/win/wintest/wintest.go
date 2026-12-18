//go:build windows

// Package wintest provides Windows test-environment helpers for detecting Wine
// and identifying unimplemented Wine COM/WinRT stubs (E_NOTIMPL).
package wintest

import (
	"errors"
	"sync"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/megascan/gpui-go/internal/win/com"
)

var (
	ntdll              = windows.NewLazySystemDLL("ntdll.dll")
	procWineGetVersion = ntdll.NewProc("wine_get_version")

	wineOnce sync.Once
	isWine   bool
)

// IsWine reports whether the current process is running under Wine by checking
// for the Wine-specific ntdll.dll!wine_get_version export.
func IsWine() bool {
	wineOnce.Do(func() {
		isWine = procWineGetVersion.Find() == nil
	})
	return isWine
}

// IsNotImpl reports whether err is or wraps com.E_NOTIMPL.
func IsNotImpl(err error) bool {
	return errors.Is(err, com.E_NOTIMPL)
}

// SkipIfWineNotImpl skips t with an explicit message only when running under
// Wine and err is com.E_NOTIMPL. On native Windows, or for any other error, it
// does nothing so real regressions continue to fail strictly.
func SkipIfWineNotImpl(t testing.TB, err error, feature string) {
	t.Helper()
	if err != nil && IsWine() && IsNotImpl(err) {
		t.Skipf("skipping under Wine: %s returned E_NOTIMPL (%v)", feature, err)
	}
}
