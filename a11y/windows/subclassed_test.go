//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/megascan/gpui-go/internal/win/com"
	"github.com/megascan/gpui-go/internal/win/win32"
)

const subclassedWindowTitle = "Simple test"

var (
	subclassWindowClassOnce sync.Once
	subclassWindowClassAtom win32.ATOM
)

func subclassTestWndProc(window HWND, message uint32, wparam WPARAM, lparam LPARAM) LRESULT {
	return win32.DefWindowProcW(window, message, wparam, lparam)
}

func createSubclassWindow(title string) HWND {
	subclassWindowClassOnce.Do(func() {
		subclassWindowClassAtom = registerWindowClass("AccessKitSubclassTest", windows.NewCallback(subclassTestWndProc))
	})
	module, err := win32.GetModuleHandleW(nil)
	if err != nil {
		panic("called `Result::unwrap()` on an `Err` value: " + err.Error())
	}
	window, err := win32.CreateWindowExW(
		0,
		(*uint16)(com.PtrFromUintptr(uintptr(subclassWindowClassAtom))),
		windows.StringToUTF16Ptr(title),
		testWsOverlappedWindow,
		win32.CW_USEDEFAULT, win32.CW_USEDEFAULT, win32.CW_USEDEFAULT, win32.CW_USEDEFAULT,
		0, 0, win32.HINSTANCE(module), 0,
	)
	if err != nil {
		panic("called `Result::unwrap()` on an `Err` value: " + err.Error())
	}
	return window
}

func TestSubclassed_HasNativeUia(t *testing.T) {
	testMutex.Lock()
	defer testMutex.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	window := createSubclassWindow(subclassedWindowTitle)
	adapter := NewSubclassingAdapter(window, simpleActivationHandler{initial: simpleInitialState}, nullActionHandler{})
	if !uiaHasServerSideProvider(window) {
		t.Fatal("assertion failed: UiaHasServerSideProvider(hwnd).as_bool()")
	}
	adapter.Release()
	if err := win32.DestroyWindow(window); err != nil {
		t.Fatal(err)
	}
}

func TestSubclassed_DoubleInstantiate(t *testing.T) {
	testMutex.Lock()
	defer testMutex.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	window := createSubclassWindow(subclassedWindowTitle)
	defer func() {
		if err := win32.DestroyWindow(window); err != nil {
			t.Error(err)
		}
	}()
	adapter1 := NewSubclassingAdapter(window, simpleActivationHandler{initial: simpleInitialState}, nullActionHandler{})
	defer adapter1.Release()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("test did not panic as expected")
		}
		if msg := fmt.Sprint(r); !strings.Contains(msg, "already instantiated") {
			t.Fatalf("panic did not contain expected string\n      panic message: %q\n expected substring: %q", msg, "already instantiated")
		}
	}()
	adapter2 := NewSubclassingAdapter(window, simpleActivationHandler{initial: simpleInitialState}, nullActionHandler{})
	adapter2.Release()
}

func subclassRegistryHasKey(key uintptr) bool {
	subclassRegistryMu.Lock()
	defer subclassRegistryMu.Unlock()
	_, ok := subclassRegistry[key]
	return ok
}

func subclassRegistryCount() int {
	subclassRegistryMu.Lock()
	defer subclassRegistryMu.Unlock()
	return len(subclassRegistry)
}

func TestSubclassed_InstallSetWindowLongFailureCleansUp(t *testing.T) {
	testMutex.Lock()
	defer testMutex.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	window := createSubclassWindow(subclassedWindowTitle)
	defer func() {
		if err := win32.DestroyWindow(window); err != nil {
			t.Error(err)
		}
	}()

	origSetWindowLongPtrW := subclassSetWindowLongPtrW
	defer func() { subclassSetWindowLongPtrW = origSetWindowLongPtrW }()
	subclassSetWindowLongPtrW = func(windows.HWND, int32, uintptr) (uintptr, error) {
		return 0, syscall.ERROR_ACCESS_DENIED
	}

	beforeCount := subclassRegistryCount()
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = NewSubclassingAdapter(window, simpleActivationHandler{initial: simpleInitialState}, nullActionHandler{})
	}()
	if !panicked {
		t.Fatal("NewSubclassingAdapter did not panic when setWindowLongPtrW failed")
	}
	if prop := win32.GetPropW(window, propName); prop != 0 {
		_, _ = win32.RemovePropW(window, propName)
		t.Fatalf("AccessKitAdapter HWND property leaked: %#x", uintptr(prop))
	}
	if got := subclassRegistryCount(); got != beforeCount {
		t.Fatalf("subclassRegistry leaked entries: got %d, want %d", got, beforeCount)
	}
}

func TestSubclassed_ReleaseUninstallFailuresCleanUp(t *testing.T) {
	cases := []struct {
		name              string
		failSetWindowLong bool
		failRemovePropW   bool
	}{
		{name: "setWindowLongPtrW_failure", failSetWindowLong: true},
		{name: "RemovePropW_failure", failRemovePropW: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testMutex.Lock()
			defer testMutex.Unlock()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			window := createSubclassWindow(subclassedWindowTitle)
			adapter := NewSubclassingAdapter(window, simpleActivationHandler{initial: simpleInitialState}, nullActionHandler{})

			if !uiaHasServerSideProvider(window) {
				adapter.Release()
				_ = win32.DestroyWindow(window)
				t.Fatal("assertion failed: UiaHasServerSideProvider(hwnd).as_bool()")
			}

			impl := adapter.impl
			key := impl.key
			prevWndProc := impl.prevWndProc
			ctx := impl.state.adapter.state.context
			if ctx == nil {
				adapter.Release()
				_ = win32.DestroyWindow(window)
				t.Fatal("expected active context after UIA query")
			}

			button1IDVal := nodeByLocalID(t, ctx, button1ID).ID()
			node := ctx.getOrCreatePlatformNode(button1IDVal)
			nodeIface := node.Interface(platformNodeSimple)
			node.Release()

			origSetWindowLongPtrW := subclassSetWindowLongPtrW
			origRemovePropW := subclassRemovePropW
			defer func() {
				subclassSetWindowLongPtrW = origSetWindowLongPtrW
				subclassRemovePropW = origRemovePropW
			}()

			if tc.failSetWindowLong {
				subclassSetWindowLongPtrW = func(windows.HWND, int32, uintptr) (uintptr, error) {
					return 0, syscall.ERROR_ACCESS_DENIED
				}
			}
			if tc.failRemovePropW {
				subclassRemovePropW = func(win32.HWND, *uint16) (win32.HANDLE, error) {
					return 0, syscall.ERROR_ACCESS_DENIED
				}
			}

			panicked := false
			func() {
				defer func() {
					if recover() != nil {
						panicked = true
					}
				}()
				adapter.Release()
			}()

			if tc.failSetWindowLong {
				_, _ = setWindowLongPtrW(window, gwlpWndProc, prevWndProc)
			}
			_, _ = win32.RemovePropW(window, propName)

			if err := win32.DestroyWindow(window); err != nil {
				t.Fatalf("DestroyWindow: %v", err)
			}
			if !panicked {
				t.Fatal("Release did not panic on simulated Win32 uninstall failure")
			}
			if subclassRegistryHasKey(key) {
				t.Fatalf("subclassRegistry still contains key %d after Release panic", key)
			}
			if !ctx.released.Load() {
				t.Fatal("adapter context was not released after Release panic")
			}
			ctx.platformNodesLock.Lock()
			nodesNil := ctx.platformNodes == nil
			ctx.platformNodesLock.Unlock()
			if !nodesNil {
				t.Fatal("context.platformNodes was not cleared after Release panic")
			}
			if com.ObjectOf(nodeIface) != nil {
				t.Fatal("cached COM platform node leaked after Release panic")
			}
		})
	}
}
