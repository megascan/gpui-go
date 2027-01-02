package ui

import (
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

type switchHost struct {
	focus     gpui.FocusHandle
	checked   bool
	disabled  bool
	changes   int
	lastState SwitchState
}

func (h *switchHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *switchHost) Render(window *gpui.Window, cx *gpui.Context[switchHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	sw := Switch(SwitchOptions{
		ID:          gpui.ElementIDName("sw"),
		Checked:     h.checked,
		Label:       "Dark mode",
		FocusHandle: &h.focus,
		Disabled:    h.disabled,
		OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *switchHost, cx *gpui.Context[switchHost]) {
				h.checked = checked
				h.changes++
				cx.Notify()
			})
		},
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st SwitchState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el.W(gpui.Px(160)).H(gpui.Px(28))
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().Child(sw)
}

func TestSwitch_MouseSpaceEnterA11yAndReduceMotion(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchHost]) *switchHost {
			return &switchHost{focus: cx.FocusHandle()}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		read := func() *switchHost {
			var h *switchHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(18), gpui.Px(14)), gpui.Modifiers{})
		if !read().checked || read().changes != 1 {
			t.Fatalf("after click: checked=%v changes=%d", read().checked, read().changes)
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).focus, app)
		})
		cx.RunUntilParked()

		simulateKeyPress(cx, "space")
		if read().checked || read().changes != 2 {
			t.Errorf("after space: checked=%v changes=%d", read().checked, read().changes)
			return
		}

		simulateKeyPress(cx, "enter")
		if !read().checked || read().changes != 3 {
			t.Errorf("after enter: checked=%v changes=%d", read().checked, read().changes)
			return
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		swID, swNode, ok := findA11yNodeByLabel(update, "Dark mode")
		if !ok {
			t.Fatal("switch missing from a11y tree")
		}
		if swNode.Role() != a11y.RoleSwitch {
			t.Fatalf("role = %v, want Switch", swNode.Role())
		}
		if tog, ok := swNode.Toggled(); !ok || tog != a11y.ToggledTrue {
			t.Fatalf("toggled = %v (%v), want ToggledTrue", tog, ok)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: swID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().checked || read().changes != 4 {
			t.Fatalf("after ActionClick: checked=%v changes=%d", read().checked, read().changes)
		}
	})
}

func TestSwitch_DisabledBlocksAllInput(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchHost]) *switchHost {
			return &switchHost{focus: cx.FocusHandle(), disabled: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *switchHost {
			var h *switchHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(18), gpui.Px(14)), gpui.Modifiers{})
		cx.SimulateKeystrokes("tab space enter")
		if read().checked || read().changes != 0 {
			t.Fatalf("disabled switch toggled: checked=%v changes=%d", read().checked, read().changes)
		}

		cx.ActivateA11y()
		update, _ := cx.LastA11yTreeUpdate()
		swID, swNode, ok := findA11yNodeByLabel(update, "Dark mode")
		if !ok {
			t.Fatal("disabled switch missing from a11y tree")
		}
		if !swNode.IsDisabled() || swNode.SupportsAction(a11y.ActionClick) {
			t.Fatal("disabled switch a11y state wrong")
		}
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: swID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().changes != 0 {
			t.Fatalf("disabled switch fired on ActionClick: %d", read().changes)
		}
	})
}

type scrolledSwitchHost struct {
	scroll          gpui.ScrollHandle
	clippedFocus    gpui.FocusHandle
	clippedChecked  bool
	clippedChanges  int
	occludedChecked bool
	occludedChanges int
	lastState       SwitchState
}

func (h *scrolledSwitchHost) Drop(_ *gpui.App) {
	h.clippedFocus.Release()
}

func (h *scrolledSwitchHost) Render(window *gpui.Window, cx *gpui.Context[scrolledSwitchHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	clipped := Switch(SwitchOptions{
		ID:          gpui.ElementIDName("sw-clipped"),
		Checked:     h.clippedChecked,
		Label:       "ClippedSwitch",
		FocusHandle: &h.clippedFocus,
		OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *scrolledSwitchHost, cx *gpui.Context[scrolledSwitchHost]) {
				h.clippedChecked = checked
				h.clippedChanges++
				cx.Notify()
			})
		},
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st SwitchState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el.W(gpui.Px(160)).H(gpui.Px(28)).FlexShrink0()
			},
		},
	}, window, cx.App)

	occluded := Switch(SwitchOptions{
		ID:      gpui.ElementIDName("sw-occluded"),
		Checked: h.occludedChecked,
		Label:   "OccludedSwitch",
		OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *scrolledSwitchHost, cx *gpui.Context[scrolledSwitchHost]) {
				h.occludedChecked = checked
				h.occludedChanges++
				cx.Notify()
			})
		},
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ SwitchState) *gpui.Stateful[*gpui.Div] {
				return el.SizeFull()
			},
		},
	}, window, cx.App)

	return gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Child(
			gpui.NewDiv().
				ID(gpui.ElementIDName("sw-scroller")).
				H(gpui.Px(80)).
				W(gpui.Px(200)).
				OverflowYScroll().
				TrackScroll(h.scroll).
				Flex().
				FlexCol().
				Child(gpui.NewDiv().H(gpui.Px(240)).FlexShrink0()).
				Child(clipped),
		).
		Child(
			gpui.NewDiv().
				Relative().
				W(gpui.Px(160)).
				H(gpui.Px(28)).
				Child(occluded).
				Child(gpui.NewDiv().Absolute().Inset0().BlockMouseExceptScroll()),
		)
}

func TestSwitch_A11yFocusModalityScrollAndClippedClick(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[scrolledSwitchHost]) *scrolledSwitchHost {
			return &scrolledSwitchHost{
				scroll:       gpui.NewScrollHandle(),
				clippedFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			w.ActivateWindow()
			app.SetReduceMotion(true)
		})
		cx.RunUntilParked()

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(5), gpui.Px(5)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		clippedID, clippedNode, ok := findA11yNodeByLabel(update, "ClippedSwitch")
		if !ok {
			t.Fatal("ClippedSwitch missing from a11y tree")
		}
		if !clippedNode.SupportsAction(a11y.ActionScrollIntoView) {
			t.Fatal("ClippedSwitch must advertise ActionScrollIntoView")
		}
		occludedID, _, ok := findA11yNodeByLabel(update, "OccludedSwitch")
		if !ok {
			t.Fatal("OccludedSwitch missing from a11y tree")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: clippedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: occludedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			if !h.clippedChecked || h.clippedChanges != 1 {
				t.Fatalf("clipped switch: checked=%v changes=%d, want true/1", h.clippedChecked, h.clippedChanges)
			}
			if !h.occludedChecked || h.occludedChanges != 1 {
				t.Fatalf("occluded switch: checked=%v changes=%d, want true/1", h.occludedChecked, h.occludedChanges)
			}
		})

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(5), gpui.Px(5)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionFocus,
			TargetNode: clippedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			if !w.LastInputWasKeyboard() {
				t.Fatal("expected LastInputWasKeyboard true after ActionFocus")
			}
			if !h.lastState.Focused || !h.lastState.FocusVisible {
				t.Fatalf("SwitchState = %+v, want Focused=true FocusVisible=true", h.lastState)
			}
			if h.scroll.Offset().Y >= 0 {
				t.Fatalf("expected switch scrolled into view, offset Y = %v", h.scroll.Offset().Y)
			}
		})

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: clippedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			if h.clippedChecked || h.clippedChanges != 2 {
				t.Fatalf("after second ActionClick: checked=%v changes=%d, want false/2", h.clippedChecked, h.clippedChanges)
			}
			if !w.LastInputWasKeyboard() || !h.lastState.FocusVisible {
				t.Fatalf("expected keyboard modality and FocusVisible preserved after ActionClick, state=%+v", h.lastState)
			}
		})
	})
}

type switchFocusRingHost struct {
	disabled      bool
	customRing    bool
	disabledFocus gpui.FocusHandle
	hasHandle     bool
}

func (h *switchFocusRingHost) Drop(_ *gpui.App) {
	if h.hasHandle {
		h.disabledFocus.Release()
	}
}

func (h *switchFocusRingHost) Render(window *gpui.Window, cx *gpui.Context[switchFocusRingHost]) gpui.IntoElement {
	var handle *gpui.FocusHandle
	if h.hasHandle {
		handle = &h.disabledFocus
	}
	sw := Switch(SwitchOptions{
		ID:          gpui.ElementIDName("sw-ring"),
		Label:       "Notifications",
		FocusHandle: handle,
		Disabled:    h.disabled,
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ SwitchState) *gpui.Stateful[*gpui.Div] {
				el = el.W(gpui.Px(160)).H(gpui.Px(28)).Rounded(gpui.Px(4))
				if h.customRing {
					el = el.FocusVisible(customFocusRing)
				}
				return el
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().P(gpui.Px(16)).Child(sw)
}

func TestSwitch_DefaultFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[switchFocusRingHost]) *switchFocusRingHost {
			return &switchFocusRingHost{}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring before focus, got %d shadows", len(shadows))
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(40), gpui.Px(30)), gpui.Modifiers{})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring after pointer click, got %d shadows", len(shadows))
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Blur(app)
		})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		assertDefaultFocusRing(t, renderedShadows(cx))
	})
}

func TestSwitch_DisabledOmitsFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchFocusRingHost]) *switchFocusRingHost {
			return &switchFocusRingHost{
				disabled:      true,
				disabledFocus: cx.FocusHandle(),
				hasHandle:     true,
			}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled switch after tab, got %d shadows", len(shadows))
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).disabledFocus, app)
		})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled switch, got %d shadows", len(shadows))
		}
	})
}

func TestSwitch_CustomFocusVisibleOverridesDefault(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[switchFocusRingHost]) *switchFocusRingHost {
			return &switchFocusRingHost{customRing: true}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		shadows := renderedShadows(cx)
		if len(shadows) != 1 || shadows[0].Color != customFocusRingColor {
			t.Fatalf("expected 1 custom focus shadow (%+v), got %d shadows (%+v)", customFocusRingColor, len(shadows), shadows)
		}
	})
}

type standaloneSwitchHost struct {
	trackHeight gpui.Pixels
}

func (h *standaloneSwitchHost) Render(window *gpui.Window, cx *gpui.Context[standaloneSwitchHost]) gpui.IntoElement {
	sw := Switch(SwitchOptions{
		ID:        gpui.ElementIDName("standalone-sw"),
		Checked:   true,
		AriaLabel: "Standalone switch",
		Style: SwitchStyle{
			TrackHeight: h.trackHeight,
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().Flex().FlexRow().ItemsStart().Child(sw)
}

func TestSwitch_DefaultTargetSizeAndContrast(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[standaloneSwitchHost]) *standaloneSwitchHost {
			return &standaloneSwitchHost{}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, swNode, ok := findA11yNodeByLabel(update, "Standalone switch")
		if !ok {
			t.Fatal("standalone switch missing from a11y tree")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		bounds, ok := swNode.Bounds()
		if !ok {
			t.Fatal("standalone switch missing a11y bounds")
		}
		w := (bounds.X1 - bounds.X0) / float64(scale)
		h := (bounds.Y1 - bounds.Y0) / float64(scale)
		if w < 44 || h < 24 {
			t.Fatalf("default standalone switch a11y bounds = %.1fx%.1f logical px, want >= 44x24", w, h)
		}

		cx.Update(func(_ *gpui.Window, app *gpui.App) {
			view.Update(app, func(h *standaloneSwitchHost, cx *gpui.Context[standaloneSwitchHost]) {
				h.trackHeight = gpui.Px(16)
				cx.Notify()
			})
		})
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		_, swNode, ok = findA11yNodeByLabel(update, "Standalone switch")
		if !ok {
			t.Fatal("custom switch missing from a11y tree")
		}
		bounds, ok = swNode.Bounds()
		if !ok {
			t.Fatal("custom switch missing a11y bounds")
		}
		if (bounds.Y1-bounds.Y0)/float64(scale) < 24 {
			t.Fatalf("custom short switch root height = %.1f logical px, want >= 24", (bounds.Y1-bounds.Y0)/float64(scale))
		}
	})

	trackBg := divSolidBg(t, defaultSwitchTrack(SwitchState{Checked: true}, defaultSwitchTrackHeight))
	thumbBg := divSolidBg(t, defaultSwitchThumb(SwitchState{Checked: true}, gpui.Px(20)))
	ratio := wcagContrast(thumbBg, trackBg)
	if ratio < 3.0 {
		t.Fatalf("defaultSwitchTrack checked vs defaultSwitchThumb contrast = %.2f:1, want >= 3.0:1", ratio)
	}
}

type switchFocusHost struct {
	focus        gpui.FocusHandle
	disabled     bool
	tabIndex     gpui.Option[int]
	autoMounted  bool
	autoDisabled bool
	autoState    SwitchState
	autoChecked  bool
}

func (h *switchFocusHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *switchFocusHost) Render(window *gpui.Window, cx *gpui.Context[switchFocusHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	explicit := Switch(SwitchOptions{
		ID:          gpui.ElementIDName("sw-explicit"),
		Label:       "Explicit",
		FocusHandle: &h.focus,
		TabIndex:    h.tabIndex,
		Disabled:    h.disabled,
		Style: SwitchStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ SwitchState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(160)).H(gpui.Px(28))
			},
		},
	}, window, cx.App)

	root := gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(gpui.Px(8)).
		Child(explicit)

	if h.autoMounted {
		auto := Switch(SwitchOptions{
			ID:       gpui.ElementIDName("sw-auto"),
			Checked:  h.autoChecked,
			Label:    "Auto",
			Disabled: h.autoDisabled,
			OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
				_ = weak.Update(cx, func(h *switchFocusHost, cx *gpui.Context[switchFocusHost]) {
					h.autoChecked = checked
					cx.Notify()
				})
			},
			Style: SwitchStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], st SwitchState) *gpui.Stateful[*gpui.Div] {
					h.autoState = st
					return el.W(gpui.Px(160)).H(gpui.Px(28))
				},
			},
		}, window, cx.App)
		root = root.Child(auto)
	}
	return root
}

func TestSwitch_FocusHandleWritebackAndAutoFocusLifecycle(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[switchFocusHost]) *switchFocusHost {
			return &switchFocusHost{
				focus:       cx.FocusHandle(),
				tabIndex:    gpui.Some(1),
				autoMounted: true,
			}
		})
		defer view.Release()
		cx.Update(func(_ *gpui.Window, app *gpui.App) { app.SetReduceMotion(true) })
		cx.RunUntilParked()

		read := func() *switchFocusHost {
			var h *switchFocusHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}
		update := func(fn func(*switchFocusHost)) {
			cx.Update(func(_ *gpui.Window, app *gpui.App) {
				view.Update(app, func(h *switchFocusHost, cx *gpui.Context[switchFocusHost]) {
					fn(h)
					cx.Notify()
				})
			})
			cx.RunUntilParked()
		}

		if !read().focus.TabStop || read().focus.TabIndex != 1 {
			t.Errorf("initial handle = (TabStop=%v, TabIndex=%d), want (true, 1)", read().focus.TabStop, read().focus.TabIndex)
			return
		}
		update(func(h *switchFocusHost) { h.disabled = true })
		if read().focus.TabStop {
			t.Errorf("disabled handle TabStop = true, want false")
			return
		}
		update(func(h *switchFocusHost) {
			h.disabled = false
			h.tabIndex = gpui.Some(6)
		})
		if !read().focus.TabStop || read().focus.TabIndex != 6 {
			t.Errorf("re-enabled handle = (TabStop=%v, TabIndex=%d), want (true, 6)", read().focus.TabStop, read().focus.TabIndex)
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(18), gpui.Px(48)), gpui.Modifiers{})
		cx.RunUntilParked()
		if !read().autoState.Focused || read().autoState.FocusVisible {
			t.Errorf("auto switch after click = %+v, want Focused=true FocusVisible=false", read().autoState)
			return
		}
		if !read().autoChecked {
			t.Errorf("autoChecked after click = false, want true")
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(18), gpui.Px(14)), gpui.Modifiers{})
		cx.RunUntilParked()
		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !read().autoState.Focused || !read().autoState.FocusVisible {
			t.Errorf("auto switch after Tab = %+v, want Focused=true FocusVisible=true", read().autoState)
			return
		}

		update(func(h *switchFocusHost) { h.autoDisabled = true })
		if read().autoState.Focused || read().autoState.FocusVisible {
			t.Errorf("disabled auto switch = %+v, want Focused=false FocusVisible=false", read().autoState)
			return
		}
		update(func(h *switchFocusHost) { h.autoDisabled = false })
		update(func(h *switchFocusHost) { h.autoMounted = false })
	})
}
