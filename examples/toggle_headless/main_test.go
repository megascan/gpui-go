//go:build !js

package main

import (
	"testing"

	"github.com/megascan/gpui-go"
)

func TestToggleHeadless_LifecycleNoLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		todos := cx.New(func(_ *gpui.Context[Todos]) *Todos {
			return &Todos{
				items:  nil,
				window: gpui.None[gpui.AnyWindowHandle](),
			}
		})
		defer todos.Release()

		weakTodos := todos.Downgrade()
		windowClosedSub := cx.UpdateR(func(cx *gpui.App) gpui.Subscription {
			return cx.OnWindowClosed(func(cx *gpui.App, windowID gpui.WindowID) {
				_ = weakTodos.Update(cx, func(todos *Todos, _ *gpui.Context[Todos]) {
					if window, ok := todos.window.Get(); ok && window.WindowID() == windowID {
						todos.window = gpui.None[gpui.AnyWindowHandle]()
					}
				})
			})
		})
		defer windowClosedSub.Unsubscribe()

		cx.Update(func(cx *gpui.App) {
			if _, err := handleCommand("create buy milk", todos, cx); err != nil {
				t.Fatalf("create command failed: %v", err)
			}
			if err := openWindow(todos, cx); err != nil {
				t.Fatalf("openWindow failed: %v", err)
			}
		})
		cx.RunUntilParked()

		if count := todos.ReadWith(cx, func(todos *Todos, _ *gpui.App) int { return len(todos.items) }); count != 1 {
			t.Fatalf("todo count = %d, want 1", count)
		}

		cx.Update(func(cx *gpui.App) {
			if _, err := handleCommand("create read book", todos, cx); err != nil {
				t.Fatalf("second create command failed: %v", err)
			}
		})
		cx.RunUntilParked()

		cx.Update(func(cx *gpui.App) {
			if _, err := handleCommand("close", todos, cx); err != nil {
				t.Fatalf("close command failed: %v", err)
			}
		})
		cx.RunUntilParked()

		if hasWindow := todos.ReadWith(cx, func(todos *Todos, _ *gpui.App) bool { return todos.window.IsSome() }); hasWindow {
			t.Fatalf("expected window to be cleared after close")
		}
	})
}
