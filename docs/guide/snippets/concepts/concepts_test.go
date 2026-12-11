package concepts

import (
	"testing"
	"time"

	"github.com/megascan/gpui-go"
)

func TestConcepts_RunWithoutLeaks(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		cx.Update(handles)
		cx.Update(globals)

		document := cx.New(func(_ *gpui.Context[Document]) *Document { return &Document{} })
		defer document.Release()
		editor := cx.New(func(cx *gpui.Context[Editor]) *Editor { return NewEditor(document, cx) })
		defer editor.Release()

		cx.Update(func(cx *gpui.App) { reentrant(document, cx) })
		cx.RunUntilParked()

		renames := editor.ReadWith(cx, func(e *Editor, _ *gpui.App) int { return e.renames })
		title := document.ReadWith(cx, func(d *Document, _ *gpui.App) string { return d.title })
		if renames != 1 || title != "final" {
			t.Fatalf("renames = %d, title = %q", renames, title)
		}
	})
}

func TestConcepts_WorkspaceOwnsEditor(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cx := tc.Cx()
		document := cx.New(func(_ *gpui.Context[Document]) *Document { return &Document{} })
		defer document.Release()

		workspace, vcx := cx.AddWindowView(func(_ *gpui.Window, cx *gpui.Context[Workspace]) *Workspace {
			return &Workspace{editor: cx.New(func(cx *gpui.Context[Editor]) *Editor { return NewEditor(document, cx) })}
		})
		defer workspace.Release()
		vcx.RunUntilParked()
	})
}

func TestConcepts_LifecycleAndPacing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[LifecycleView]) *LifecycleView {
			return NewLifecycleView(cx)
		})
		defer view.Release()
		vcx.RunUntilParked()

		vcx.Update(func(window *gpui.Window, _ *gpui.App) {
			if got := window.InactiveFrameInterval(); got.IsSome() {
				t.Fatalf("default InactiveFrameInterval = %v, want None", got)
			}
			want := 100 * time.Millisecond
			if got := ConfigureInactivePacing(window, want); got != gpui.Some(want) {
				t.Fatalf("InactiveFrameInterval = %v, want %v", got, want)
			}
			window.SetInactiveFrameInterval(gpui.None[time.Duration]())
			if got := window.InactiveFrameInterval(); got.IsSome() {
				t.Fatalf("cleared InactiveFrameInterval = %v, want None", got)
			}
		})

		frameDrops := view.ReadWith(vcx, func(v *LifecycleView, _ *gpui.App) int { return v.frameDropCount })
		if frameDrops == 0 {
			t.Fatal("DeferFrameDrop callback did not run at end of draw")
		}

		view.Update(vcx, func(v *LifecycleView, cx *gpui.Context[LifecycleView]) {
			v.mounted = false
			cx.Notify()
		})
		vcx.RunUntilParked()

		stateDrops := view.ReadWith(vcx, func(v *LifecycleView, _ *gpui.App) int { return v.stateDrops })
		if stateDrops != 1 {
			t.Fatalf("ElementStateDropper DropElementState calls = %d, want 1", stateDrops)
		}
	})
}
