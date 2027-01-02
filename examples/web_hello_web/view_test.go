package main

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func simulateKeyPress(cx *gpui.VisualTestContext, key string) {
	ks := gpui.Keystroke{Key: key}
	cx.SimulateEvent(gpui.KeyDownEvent{Keystroke: ks})
	cx.SimulateEvent(gpui.KeyUpEvent{Keystroke: ks})
}

func findA11yNodeByLabel(update a11y.TreeUpdate, label string) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if l, ok := entry.Node.Label(); ok && l == label {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func findA11yNodeByRole(update a11y.TreeUpdate, role a11y.Role) (a11y.NodeID, a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.Node.Role() == role {
			return entry.ID, entry.Node, true
		}
	}
	return 0, a11y.Node{}, false
}

func TestHelloWeb_KeyboardFocusAndA11y(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[HelloWeb]) *HelloWeb {
			return NewHelloWeb(cx)
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *HelloWeb {
			var h *HelloWeb
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}
		isFocused := func(fn func(*HelloWeb) gpui.FocusHandle) bool {
			var focused bool
			cx.Update(func(w *gpui.Window, app *gpui.App) {
				focused = fn(view.Read(app)).IsFocused(w)
			})
			return focused
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing initial a11y tree update")
		}

		_, statusNode, ok := findA11yNodeByRole(update, a11y.RoleStatus)
		if !ok {
			t.Fatal("RoleStatus node missing before run starts")
		}
		if live, ok := statusNode.Live(); !ok || live != a11y.LivePolite {
			t.Fatalf("status live = %v (%v), want LivePolite", live, ok)
		}

		for i, p := range allPresets {
			_, node, ok := findA11yNodeByLabel(update, p.Label())
			if !ok {
				t.Fatalf("preset %q missing from a11y tree", p.Label())
			}
			if node.Role() != a11y.RoleButton {
				t.Fatalf("preset %q role = %v, want RoleButton", p.Label(), node.Role())
			}
			wantToggled := a11y.ToggledFalse
			if i == 0 {
				wantToggled = a11y.ToggledTrue
			}
			if toggled, ok := node.Toggled(); !ok || toggled != wantToggled {
				t.Fatalf("preset %q toggled = %v (%v), want %v", p.Label(), toggled, ok, wantToggled)
			}
			if node.IsDisabled() {
				t.Fatalf("preset %q unexpectedly disabled", p.Label())
			}
		}

		_, goNode, ok := findA11yNodeByLabel(update, "Count Primes")
		if !ok {
			t.Fatal("Count Primes button missing from a11y tree")
		}
		if goNode.Role() != a11y.RoleDefaultButton {
			t.Fatalf("Count Primes role = %v, want RoleDefaultButton", goNode.Role())
		}
		if goNode.IsDisabled() {
			t.Fatal("Count Primes unexpectedly disabled")
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !isFocused(func(h *HelloWeb) gpui.FocusHandle { return h.presetFocus[0] }) {
			t.Fatal("first Tab did not focus preset 0")
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !isFocused(func(h *HelloWeb) gpui.FocusHandle { return h.presetFocus[1] }) {
			t.Fatal("second Tab did not focus preset 1")
		}
		simulateKeyPress(cx, "enter")
		cx.RunUntilParked()
		if read().selectedPreset != PresetFiftyMillion {
			t.Fatalf("selectedPreset after Enter = %v, want PresetFiftyMillion", read().selectedPreset)
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !isFocused(func(h *HelloWeb) gpui.FocusHandle { return h.presetFocus[2] }) {
			t.Fatal("third Tab did not focus preset 2")
		}
		simulateKeyPress(cx, "space")
		cx.RunUntilParked()
		if read().selectedPreset != PresetHundredMillion {
			t.Fatalf("selectedPreset after Space = %v, want PresetHundredMillion", read().selectedPreset)
		}

		update, ok = cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update after preset selection")
		}
		for _, p := range allPresets {
			_, node, ok := findA11yNodeByLabel(update, p.Label())
			if !ok {
				t.Fatalf("preset %q missing after selection", p.Label())
			}
			wantToggled := a11y.ToggledFalse
			if p == PresetHundredMillion {
				wantToggled = a11y.ToggledTrue
			}
			if toggled, ok := node.Toggled(); !ok || toggled != wantToggled {
				t.Fatalf("preset %q toggled = %v (%v), want %v", p.Label(), toggled, ok, wantToggled)
			}
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !isFocused(func(h *HelloWeb) gpui.FocusHandle { return h.goFocus }) {
			t.Fatal("fourth Tab did not focus Count Primes")
		}
	})
}

func TestHelloWeb_RunningDisabledProgressAndRecovery(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[HelloWeb]) *HelloWeb {
			return NewHelloWeb(cx)
		})
		defer view.Release()
		cx.RunUntilParked()
		cx.ActivateA11y()

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *HelloWeb, cx *gpui.Context[HelloWeb]) {
				h.currentRun = &Run{
					limit:      PresetTenMillion.Value(),
					chunksDone: 5,
					done:       false,
				}
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update while running")
		}

		_, statusNode, ok := findA11yNodeByRole(update, a11y.RoleStatus)
		if !ok {
			t.Fatal("RoleStatus missing while running")
		}
		if live, ok := statusNode.Live(); !ok || live != a11y.LivePolite {
			t.Fatalf("status live while running = %v (%v), want LivePolite", live, ok)
		}

		_, progNode, ok := findA11yNodeByRole(update, a11y.RoleProgressIndicator)
		if !ok {
			t.Fatal("RoleProgressIndicator missing while running")
		}
		if label, ok := progNode.Label(); !ok || label != "Prime search progress" {
			t.Fatalf("progress label = %q (%v), want Prime search progress", label, ok)
		}
		if minVal, ok := progNode.MinNumericValue(); !ok || minVal != 0 {
			t.Fatalf("progress min = %v (%v), want 0", minVal, ok)
		}
		if maxVal, ok := progNode.MaxNumericValue(); !ok || maxVal != float64(NumChunks) {
			t.Fatalf("progress max = %v (%v), want %v", maxVal, ok, float64(NumChunks))
		}
		if val, ok := progNode.NumericValue(); !ok || val != 5 {
			t.Fatalf("progress value = %v (%v), want 5", val, ok)
		}

		for _, p := range allPresets {
			_, node, ok := findA11yNodeByLabel(update, p.Label())
			if !ok {
				t.Fatalf("preset %q missing while running", p.Label())
			}
			if !node.IsDisabled() {
				t.Fatalf("preset %q not disabled while running", p.Label())
			}
			if node.SupportsAction(a11y.ActionClick) || node.SupportsAction(a11y.ActionFocus) {
				t.Fatalf("disabled preset %q should not advertise click/focus", p.Label())
			}
		}

		_, runNode, ok := findA11yNodeByLabel(update, "Running…")
		if !ok {
			t.Fatal("Running… button missing while running")
		}
		if runNode.Role() != a11y.RoleDefaultButton {
			t.Fatalf("Running… role = %v, want RoleDefaultButton", runNode.Role())
		}
		if !runNode.IsDisabled() {
			t.Fatal("Running… button not disabled while running")
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			for i := range h.presetFocus {
				if h.presetFocus[i].IsFocused(w) {
					t.Errorf("disabled preset %d received focus on Tab", i)
				}
			}
			if h.goFocus.IsFocused(w) {
				t.Errorf("disabled Running… button received focus on Tab")
			}
		})

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *HelloWeb, cx *gpui.Context[HelloWeb]) {
				h.currentRun.chunksDone = NumChunks
				h.currentRun.done = true
				h.currentRun.total = 664579
				h.currentRun.elapsedMS = 42
				cx.Notify()
			})
		})
		cx.RunUntilParked()

		update, ok = cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update after completion")
		}
		_, progNode, ok = findA11yNodeByRole(update, a11y.RoleProgressIndicator)
		if !ok {
			t.Fatal("RoleProgressIndicator missing after completion")
		}
		if val, ok := progNode.NumericValue(); !ok || val != float64(NumChunks) {
			t.Fatalf("progress value after completion = %v (%v), want %v", val, ok, float64(NumChunks))
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		var focused bool
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			focused = view.Read(app).presetFocus[0].IsFocused(w)
		})
		if !focused {
			t.Fatal("preset 0 did not return to tab order after run completion")
		}
	})
}

func TestHelloWeb_KeyboardStartSearch(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[HelloWeb]) *HelloWeb {
			return NewHelloWeb(cx)
		})
		defer view.Release()
		cx.RunUntilParked()

		for range len(allPresets) + 1 {
			cx.SimulateKeystrokes("tab")
			cx.RunUntilParked()
		}
		simulateKeyPress(cx, "enter")
		cx.RunUntilParked()

		var started bool
		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *HelloWeb, cx *gpui.Context[HelloWeb]) {
				started = h.currentRun != nil && h.currentRun.limit == PresetTenMillion.Value()
				for _, task := range h.tasks {
					task.Cancel()
				}
				h.tasks = nil
				cx.Notify()
			})
		})
		if !started {
			t.Fatal("pressing Enter on Count Primes did not start search")
		}
	})
}
