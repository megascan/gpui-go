//go:build js && wasm

package gpui

import (
	"testing"
	"time"
)

type nonBlockingTestPlatform struct {
	*TestPlatform
}

func (p *nonBlockingTestPlatform) Run(onFinishLaunching func()) {
	go onFinishLaunching()
}

func newNonBlockingTestPlatform() *nonBlockingTestPlatform {
	dispatcher := NewTestDispatcher(0)
	return &nonBlockingTestPlatform{
		TestPlatform: NewTestPlatform(NewBackgroundExecutor(dispatcher), NewForegroundExecutor(dispatcher)),
	}
}

func TestApplicationRunBlocksOnJS(t *testing.T) {
	app := ApplicationWithPlatform(newNonBlockingTestPlatform())
	launched := make(chan struct{})
	returned := make(chan struct{})

	go func() {
		app.Run(func(cx *App) {
			if cx == nil {
				t.Error("expected non-nil App in onFinishLaunching")
			}
			close(launched)
		})
		close(returned)
	}()

	select {
	case <-launched:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for onFinishLaunching")
	}

	select {
	case <-returned:
		t.Fatal("Application.Run returned on js/wasm; expected it to block")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestApplicationRunEmbeddedReturnsHandleOnJS(t *testing.T) {
	app := ApplicationWithPlatform(newNonBlockingTestPlatform())
	launched := make(chan struct{})

	handle := app.RunEmbedded(func(cx *App) {
		if cx == nil {
			t.Error("expected non-nil App in onFinishLaunching")
		}
		close(launched)
	})
	if handle == nil {
		t.Fatal("expected non-nil ApplicationHandle from RunEmbedded")
	}

	select {
	case <-launched:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for RunEmbedded onFinishLaunching")
	}

	updated := false
	handle.Update(func(cx *App) {
		updated = cx != nil
	})
	if !updated {
		t.Fatal("expected ApplicationHandle.Update to invoke callback with non-nil App")
	}
}
