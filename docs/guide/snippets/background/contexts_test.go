package background

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/scheduler"
)

type counterGlobal struct {
	hits int
}

type counterView struct {
	count int
}

func (v *counterView) Render(_ *gpui.Window, _ *gpui.Context[counterView]) gpui.IntoElement {
	return gpui.NewDiv().ChildText("counter")
}

func TestContexts_AsyncWindowHelpers(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		cx.SetGlobal(counterGlobal{hits: 1})

		handle := cx.AddWindow(func(_ *gpui.Window, _ *gpui.Context[counterView]) *counterView {
			return &counterView{count: 10}
		})

		rootID, err := cx.ReadWindow(handle, func(root gpui.Entity[counterView], _ *gpui.App) gpui.EntityID {
			return root.EntityID()
		})
		if err != nil {
			t.Fatalf("ReadWindow: %v", err)
		}

		tc.BlockTest(func(s *scheduler.Scope) {
			task := cx.UpdateR(func(cx *gpui.App) *gpui.Task[int] {
				return cx.Spawn(func(acx *gpui.AsyncApp) (int, error) {
					var awcx *gpui.AsyncWindowContext
					if _, err := gpui.AppContextUpdateWindow(acx, handle.AnyWindowHandle, func(root gpui.AnyView, window *gpui.Window, cx *gpui.App) struct{} {
						awcx = window.ToAsync(cx)
						if view, ok := root.Downcast[counterView](); ok {
							view.Update(cx, func(v *counterView, _ *gpui.Context[counterView]) {
								v.count++
							})
						}
						return struct{}{}
					}); err != nil {
						return 0, err
					}

					if _, ok := gpui.AppContextWithWindow(acx, rootID, func(_ *gpui.Window, _ *gpui.App) bool {
						return true
					}); !ok {
						t.Error("AppContextWithWindow returned false for open window")
					}

					if err := awcx.Update(func(_ *gpui.Window, _ *gpui.App) {}); err != nil {
						return 0, err
					}
					if err := awcx.UpdateRoot(func(_ gpui.AnyView, _ *gpui.Window, _ *gpui.App) {}); err != nil {
						return 0, err
					}
					if err := awcx.UpdateGlobal(func(g *counterGlobal, _ *gpui.Window, _ *gpui.App) {
						g.hits++
					}); err != nil {
						return 0, err
					}
					hits, err := awcx.ReadGlobal(func(g *counterGlobal, _ *gpui.Window, _ *gpui.App) int {
						return g.hits
					})
					if err != nil {
						return 0, err
					}
					if hits != 2 {
						t.Errorf("global hits = %d, want 2", hits)
					}

					return acx.ReadWindow(handle, func(root gpui.Entity[counterView], cx *gpui.App) int {
						return root.Read(cx).count
					})
				})
			})
			got, err := task.Await(s)
			if err != nil {
				t.Fatalf("async window task: %v", err)
			}
			if got != 11 {
				t.Fatalf("count = %d, want 11", got)
			}
		})
	})
}

func TestContexts_TestAppContextClosedWindowReturnsError(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		other := tc.NewContext()
		if cx == other {
			t.Fatal("tc.NewContext() returned the same TestAppContext as tc.Cx()")
		}

		handle := cx.AddWindow(func(_ *gpui.Window, _ *gpui.Context[counterView]) *counterView {
			return &counterView{count: 5}
		})

		rootID, err := cx.ReadWindow(handle, func(root gpui.Entity[counterView], _ *gpui.App) gpui.EntityID {
			return root.EntityID()
		})
		if err != nil {
			t.Fatalf("ReadWindow before close: %v", err)
		}

		if _, err := gpui.AppContextUpdateWindow(cx, handle.AnyWindowHandle, func(_ gpui.AnyView, window *gpui.Window, _ *gpui.App) struct{} {
			window.RemoveWindow()
			return struct{}{}
		}); err != nil {
			t.Fatalf("RemoveWindow: %v", err)
		}
		cx.RunUntilParked()

		if _, err := cx.ReadWindow(handle, func(root gpui.Entity[counterView], cx *gpui.App) int {
			return root.Read(cx).count
		}); err == nil {
			t.Fatal("ReadWindow on closed window returned nil error, want error")
		}

		if _, err := gpui.AppContextUpdateWindow(cx, handle.AnyWindowHandle, func(_ gpui.AnyView, _ *gpui.Window, _ *gpui.App) struct{} {
			return struct{}{}
		}); err == nil {
			t.Fatal("AppContextUpdateWindow on closed window returned nil error, want error")
		}

		if _, ok := gpui.AppContextWithWindow(cx, rootID, func(_ *gpui.Window, _ *gpui.App) bool {
			return true
		}); ok {
			t.Fatal("AppContextWithWindow on closed window returned true, want false")
		}
	})
}
