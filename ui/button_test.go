package ui

import (
	"math"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relativeLuminance(c gpui.Rgba) float64 {
	return 0.2126*srgbToLinear(float64(c.R)) +
		0.7152*srgbToLinear(float64(c.G)) +
		0.0722*srgbToLinear(float64(c.B))
}

func wcagContrast(fg, bg gpui.Rgba) float64 {
	if fg.A < 1 {
		fg = bg.Blend(fg)
	}
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func divSolidBg(t *testing.T, el gpui.IntoElement) gpui.Rgba {
	t.Helper()
	div, ok := el.(*gpui.Div)
	if !ok {
		t.Fatalf("expected *gpui.Div, got %T", el)
	}
	fill, ok := div.Style().Background.Get()
	if !ok {
		t.Fatal("div has no background fill")
	}
	bg, ok := fill.Color()
	if !ok {
		t.Fatal("background fill has no color")
	}
	hsla, ok := bg.AsSolid()
	if !ok {
		t.Fatal("background is not a solid color")
	}
	return hsla.ToRgb()
}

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

type buttonHost struct {
	focus         gpui.FocusHandle
	disabledFocus gpui.FocusHandle
	clicks        int
	disabledClick int
	autoClicks    int
	lastState     ButtonState
	isDefault     bool
	pressed       gpui.Option[bool]
	expanded      gpui.Option[bool]
	hasPopup      gpui.Option[a11y.HasPopup]
}

func (h *buttonHost) Drop(_ *gpui.App) {
	h.focus.Release()
	h.disabledFocus.Release()
}

func (h *buttonHost) Render(window *gpui.Window, cx *gpui.Context[buttonHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	primary := Button(ButtonOptions{
		ID:          gpui.ElementIDName("btn-primary"),
		Label:       "Save",
		FocusHandle: &h.focus,
		Default:     h.isDefault,
		Pressed:     h.pressed,
		Expanded:    h.expanded,
		HasPopup:    h.hasPopup,
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *buttonHost, cx *gpui.Context[buttonHost]) {
				h.clicks++
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st ButtonState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el.W(gpui.Px(100)).H(gpui.Px(32))
			},
		},
	}, window, cx.App)

	disabled := Button(ButtonOptions{
		ID:          gpui.ElementIDName("btn-disabled"),
		Label:       "Disabled",
		FocusHandle: &h.disabledFocus,
		Disabled:    true,
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *buttonHost, cx *gpui.Context[buttonHost]) {
				h.disabledClick++
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(100)).H(gpui.Px(32))
			},
		},
	}, window, cx.App)

	autoFocus := Button(ButtonOptions{
		ID:    gpui.ElementIDName("btn-auto"),
		Label: "Auto",
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *buttonHost, cx *gpui.Context[buttonHost]) {
				h.autoClicks++
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(100)).H(gpui.Px(32))
			},
		},
	}, window, cx.App)

	return gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(gpui.Px(8)).
		Child(primary).
		Child(disabled).
		Child(autoFocus)
}

func TestButton_ClickKeyboardA11yAndDisabled(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[buttonHost]) *buttonHost {
			return &buttonHost{
				focus:         cx.FocusHandle(),
				disabledFocus: cx.FocusHandle(),
				isDefault:     true,
				pressed:       gpui.Some(true),
				expanded:      gpui.Some(false),
				hasPopup:      gpui.Some(a11y.HasPopupMenu),
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *buttonHost {
			var h *buttonHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(20), gpui.Px(16)), gpui.Modifiers{})
		if read().clicks != 1 {
			t.Errorf("mouse clicks = %d, want 1", read().clicks)
			return
		}
		if !read().lastState.Focused || read().lastState.FocusVisible {
			t.Errorf("expected mouse focus with FocusVisible=false, got %+v", read().lastState)
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(20), gpui.Px(56)), gpui.Modifiers{})
		if read().disabledClick != 0 {
			t.Errorf("disabled clicks = %d, want 0", read().disabledClick)
			return
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		simulateKeyPress(cx, "enter")
		if read().disabledClick != 0 {
			t.Errorf("disabled button received focus on tab: %d", read().disabledClick)
			return
		}
		if read().autoClicks != 1 {
			t.Errorf("auto-focus button skipped on tab: autoClicks = %d, want 1", read().autoClicks)
			return
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !read().lastState.Focused || !read().lastState.FocusVisible {
			t.Errorf("expected ButtonState focused & focusVisible after tab, got %+v", read().lastState)
			return
		}

		simulateKeyPress(cx, "enter")
		if read().clicks != 2 {
			t.Errorf("clicks after enter = %d, want 2", read().clicks)
			return
		}
		simulateKeyPress(cx, "space")
		if read().clicks != 3 {
			t.Errorf("clicks after space = %d, want 3", read().clicks)
			return
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		saveID, saveNode, ok := findA11yNodeByLabel(update, "Save")
		if !ok {
			t.Fatal("Save button missing from a11y tree")
		}
		if saveNode.Role() != a11y.RoleDefaultButton {
			t.Fatalf("Save role = %v, want DefaultButton", saveNode.Role())
		}
		if toggled, ok := saveNode.Toggled(); !ok || toggled != a11y.ToggledTrue {
			t.Fatalf("Save toggled = %v (%v), want ToggledTrue", toggled, ok)
		}
		if exp, ok := saveNode.IsExpanded(); !ok || exp {
			t.Fatalf("Save expanded = %v (%v), want false", exp, ok)
		}
		if pop, ok := saveNode.HasPopup(); !ok || pop != a11y.HasPopupMenu {
			t.Fatalf("Save hasPopup = %v (%v), want HasPopupMenu", pop, ok)
		}
		if !saveNode.SupportsAction(a11y.ActionClick) {
			t.Fatal("Save missing ActionClick")
		}

		disID, disNode, ok := findA11yNodeByLabel(update, "Disabled")
		if !ok {
			t.Fatal("Disabled button missing from a11y tree")
		}
		if disNode.Role() != a11y.RoleButton {
			t.Fatalf("Disabled role = %v, want Button", disNode.Role())
		}
		if !disNode.IsDisabled() {
			t.Fatal("Disabled button missing IsDisabled")
		}
		if disNode.SupportsAction(a11y.ActionClick) || disNode.SupportsAction(a11y.ActionFocus) {
			t.Fatal("Disabled button should not advertise ActionClick or ActionFocus")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: saveID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().clicks != 4 {
			t.Fatalf("clicks after a11y ActionClick = %d, want 4", read().clicks)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: disID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().disabledClick != 0 {
			t.Fatalf("disabled button fired on a11y ActionClick: %d", read().disabledClick)
		}
	})
}

type scrolledButtonHost struct {
	scroll         gpui.ScrollHandle
	clippedFocus   gpui.FocusHandle
	clippedClicks  int
	occludedClicks int
	lastState      ButtonState
}

func (h *scrolledButtonHost) Drop(_ *gpui.App) {
	h.clippedFocus.Release()
}

func (h *scrolledButtonHost) Render(window *gpui.Window, cx *gpui.Context[scrolledButtonHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	clipped := Button(ButtonOptions{
		ID:          gpui.ElementIDName("btn-clipped"),
		Label:       "ClippedSave",
		FocusHandle: &h.clippedFocus,
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *scrolledButtonHost, cx *gpui.Context[scrolledButtonHost]) {
				h.clippedClicks++
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st ButtonState) *gpui.Stateful[*gpui.Div] {
				h.lastState = st
				return el.W(gpui.Px(100)).H(gpui.Px(32)).FlexShrink0()
			},
		},
	}, window, cx.App)

	occluded := Button(ButtonOptions{
		ID:    gpui.ElementIDName("btn-occluded"),
		Label: "OccludedSave",
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *scrolledButtonHost, cx *gpui.Context[scrolledButtonHost]) {
				h.occludedClicks++
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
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
				ID(gpui.ElementIDName("btn-scroller")).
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
				W(gpui.Px(120)).
				H(gpui.Px(32)).
				Child(occluded).
				Child(gpui.NewDiv().Absolute().Inset0().BlockMouseExceptScroll()),
		)
}

func TestButton_A11yFocusModalityScrollAndClippedClick(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[scrolledButtonHost]) *scrolledButtonHost {
			return &scrolledButtonHost{
				scroll:       gpui.NewScrollHandle(),
				clippedFocus: cx.FocusHandle(),
			}
		})
		defer view.Release()
		cx.Update(func(w *gpui.Window, _ *gpui.App) { w.ActivateWindow() })
		cx.RunUntilParked()

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(5), gpui.Px(5)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		clippedID, clippedNode, ok := findA11yNodeByLabel(update, "ClippedSave")
		if !ok {
			t.Fatal("ClippedSave missing from a11y tree")
		}
		if !clippedNode.SupportsAction(a11y.ActionScrollIntoView) {
			t.Fatal("ClippedSave must advertise ActionScrollIntoView")
		}
		occludedID, _, ok := findA11yNodeByLabel(update, "OccludedSave")
		if !ok {
			t.Fatal("OccludedSave missing from a11y tree")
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
			if h.clippedClicks != 1 || h.occludedClicks != 1 {
				t.Fatalf("clicks: clipped=%d occluded=%d, want 1/1", h.clippedClicks, h.occludedClicks)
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
				t.Fatalf("ButtonState = %+v, want Focused=true FocusVisible=true", h.lastState)
			}
			if h.scroll.Offset().Y >= 0 {
				t.Fatalf("expected button scrolled into view, offset Y = %v", h.scroll.Offset().Y)
			}
		})

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: clippedID,
			TargetTree: a11y.TreeIDRoot(),
		})
		cx.Update(func(w *gpui.Window, app *gpui.App) {
			h := view.Read(app)
			if h.clippedClicks != 2 {
				t.Fatalf("clippedClicks = %d, want 2", h.clippedClicks)
			}
			if !w.LastInputWasKeyboard() || !h.lastState.FocusVisible {
				t.Fatalf("expected keyboard modality and FocusVisible preserved after ActionClick, state=%+v", h.lastState)
			}
		})
	})
}

type expandableButtonHost struct {
	expanded    bool
	toggleCount int
	popupCount  int
}

func (h *expandableButtonHost) Render(window *gpui.Window, cx *gpui.Context[expandableButtonHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	disclosure := Button(ButtonOptions{
		ID:       gpui.ElementIDName("btn-disclosure"),
		Label:    "Details",
		Expanded: gpui.Some(h.expanded),
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *expandableButtonHost, cx *gpui.Context[expandableButtonHost]) {
				h.toggleCount++
				h.expanded = !h.expanded
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(100)).H(gpui.Px(32))
			},
		},
	}, window, cx.App)

	popupOnly := Button(ButtonOptions{
		ID:       gpui.ElementIDName("btn-popup-only"),
		Label:    "Actions",
		HasPopup: gpui.Some(a11y.HasPopupMenu),
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(h *expandableButtonHost, cx *gpui.Context[expandableButtonHost]) {
				h.popupCount++
				cx.Notify()
			})
		},
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(100)).H(gpui.Px(32))
			},
		},
	}, window, cx.App)

	return gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(gpui.Px(8)).
		Child(disclosure).
		Child(popupOnly)
}

func TestButton_A11yExpandCollapseAndPopupOnly(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[expandableButtonHost]) *expandableButtonHost {
			return &expandableButtonHost{}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *expandableButtonHost {
			var h *expandableButtonHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y tree update")
		}
		detailsID, detailsNode, ok := findA11yNodeByLabel(update, "Details")
		if !ok {
			t.Fatal("Details button missing from a11y tree")
		}
		if !detailsNode.SupportsAction(a11y.ActionExpand) || !detailsNode.SupportsAction(a11y.ActionCollapse) {
			t.Fatal("Details button missing ActionExpand or ActionCollapse")
		}

		actionsID, actionsNode, ok := findA11yNodeByLabel(update, "Actions")
		if !ok {
			t.Fatal("Actions button missing from a11y tree")
		}
		if _, hasExp := actionsNode.IsExpanded(); hasExp {
			t.Fatal("Actions button should not have IsExpanded")
		}
		if popup, ok := actionsNode.HasPopup(); !ok || popup != a11y.HasPopupMenu {
			t.Fatalf("Actions hasPopup = %v (%v), want HasPopupMenu", popup, ok)
		}
		if !actionsNode.SupportsAction(a11y.ActionClick) {
			t.Fatal("Actions button missing ActionClick")
		}
		if actionsNode.SupportsAction(a11y.ActionExpand) || actionsNode.SupportsAction(a11y.ActionCollapse) {
			t.Fatal("Actions popup-only button should not advertise ActionExpand or ActionCollapse")
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionExpand,
			TargetNode: detailsID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().toggleCount != 1 || !read().expanded {
			t.Fatalf("after ActionExpand: toggleCount=%d expanded=%v", read().toggleCount, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionExpand,
			TargetNode: detailsID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().toggleCount != 1 || !read().expanded {
			t.Fatalf("duplicate ActionExpand changed state: toggleCount=%d expanded=%v", read().toggleCount, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionCollapse,
			TargetNode: detailsID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().toggleCount != 2 || read().expanded {
			t.Fatalf("after ActionCollapse: toggleCount=%d expanded=%v", read().toggleCount, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionCollapse,
			TargetNode: detailsID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().toggleCount != 2 || read().expanded {
			t.Fatalf("duplicate ActionCollapse changed state: toggleCount=%d expanded=%v", read().toggleCount, read().expanded)
		}

		cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionClick,
			TargetNode: actionsID,
			TargetTree: a11y.TreeIDRoot(),
		})
		if read().popupCount != 1 {
			t.Fatalf("Actions popupCount = %d, want 1", read().popupCount)
		}
	})
}

var customFocusRingColor = gpui.Rgb(0xe11d48).ToHsla()

func customFocusRing(style *gpui.StyleRefinement) *gpui.StyleRefinement {
	var s gpui.Styled[*gpui.StyleRefinement]
	gpui.BindStyled(&s, style)
	return s.Shadow([]gpui.BoxShadow{
		gpui.NewBoxShadow(gpui.Px(0), gpui.Px(0), customFocusRingColor).
			SpreadRadius(gpui.Px(3)).
			ClipOutside(),
	})
}

func renderedShadows(cx *gpui.VisualTestContext) []gpui.Shadow {
	var out []gpui.Shadow
	cx.Update(func(window *gpui.Window, _ *gpui.App) {
		shadows := window.RenderedScene().Shadows
		out = append(out, shadows...)
	})
	return out
}

func assertDefaultFocusRing(t *testing.T, shadows []gpui.Shadow) {
	t.Helper()
	if len(shadows) != 2 {
		t.Fatalf("expected 2 focus-ring shadows, got %d", len(shadows))
	}
	if shadows[0].Color != defaultFocusRingOuter {
		t.Fatalf("outer shadow color = %+v, want %+v", shadows[0].Color, defaultFocusRingOuter)
	}
	if shadows[1].Color != defaultFocusRingInner {
		t.Fatalf("inner shadow color = %+v, want %+v", shadows[1].Color, defaultFocusRingInner)
	}
	if shadows[0].ShapeBounds.Size.Width <= shadows[1].ShapeBounds.Size.Width ||
		shadows[0].ShapeBounds.Size.Height <= shadows[1].ShapeBounds.Size.Height {
		t.Fatalf("outer ring bounds (%+v) must enclose inner ring bounds (%+v)", shadows[0].ShapeBounds, shadows[1].ShapeBounds)
	}
}

type buttonFocusRingHost struct {
	disabled      bool
	customRing    bool
	disabledFocus gpui.FocusHandle
	hasHandle     bool
}

func (h *buttonFocusRingHost) Drop(_ *gpui.App) {
	if h.hasHandle {
		h.disabledFocus.Release()
	}
}

func (h *buttonFocusRingHost) Render(window *gpui.Window, cx *gpui.Context[buttonFocusRingHost]) gpui.IntoElement {
	var handle *gpui.FocusHandle
	if h.hasHandle {
		handle = &h.disabledFocus
	}
	btn := Button(ButtonOptions{
		ID:          gpui.ElementIDName("btn-ring"),
		Label:       "Action",
		FocusHandle: handle,
		Disabled:    h.disabled,
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
				el = el.W(gpui.Px(100)).H(gpui.Px(32)).Rounded(gpui.Px(4))
				if h.customRing {
					el = el.FocusVisible(customFocusRing)
				}
				return el
			},
		},
	}, window, cx.App)
	return gpui.NewDiv().SizeFull().P(gpui.Px(16)).Child(btn)
}

func TestButton_DefaultFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[buttonFocusRingHost]) *buttonFocusRingHost {
			return &buttonFocusRingHost{}
		})
		defer view.Release()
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

func TestButton_DisabledOmitsFocusVisibleRing(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[buttonFocusRingHost]) *buttonFocusRingHost {
			return &buttonFocusRingHost{
				disabled:      true,
				disabledFocus: cx.FocusHandle(),
				hasHandle:     true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled button after tab, got %d shadows", len(shadows))
		}

		cx.Update(func(window *gpui.Window, app *gpui.App) {
			window.Focus(view.Read(app).disabledFocus, app)
		})
		cx.RunUntilParked()
		if shadows := renderedShadows(cx); len(shadows) != 0 {
			t.Fatalf("expected no focus ring on disabled button, got %d shadows", len(shadows))
		}
	})
}

func TestButton_CustomFocusVisibleOverridesDefault(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[buttonFocusRingHost]) *buttonFocusRingHost {
			return &buttonFocusRingHost{customRing: true}
		})
		defer view.Release()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		shadows := renderedShadows(cx)
		if len(shadows) != 1 || shadows[0].Color != customFocusRingColor {
			t.Fatalf("expected 1 custom focus shadow (%+v), got %d shadows (%+v)", customFocusRingColor, len(shadows), shadows)
		}
	})
}

type buttonFocusHost struct {
	focus         gpui.FocusHandle
	disabled      bool
	tabIndex      gpui.Option[int]
	autoDisabled  bool
	autoMounted   bool
	autoTabIndex  gpui.Option[int]
	autoState     ButtonState
	autoClicks    int
	explicitState ButtonState
}

func (h *buttonFocusHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *buttonFocusHost) Render(window *gpui.Window, cx *gpui.Context[buttonFocusHost]) gpui.IntoElement {
	weak := cx.WeakEntity()
	explicit := Button(ButtonOptions{
		ID:          gpui.ElementIDName("btn-explicit"),
		Label:       "Explicit",
		FocusHandle: &h.focus,
		TabIndex:    h.tabIndex,
		Disabled:    h.disabled,
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st ButtonState) *gpui.Stateful[*gpui.Div] {
				h.explicitState = st
				return el.W(gpui.Px(100)).H(gpui.Px(32))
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
		auto := Button(ButtonOptions{
			ID:       gpui.ElementIDName("btn-auto-focus"),
			Label:    "AutoFocus",
			TabIndex: h.autoTabIndex,
			Disabled: h.autoDisabled,
			OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
				_ = weak.Update(cx, func(h *buttonFocusHost, cx *gpui.Context[buttonFocusHost]) {
					h.autoClicks++
					cx.Notify()
				})
			},
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], st ButtonState) *gpui.Stateful[*gpui.Div] {
					h.autoState = st
					return el.W(gpui.Px(100)).H(gpui.Px(32))
				},
			},
		}, window, cx.App)
		root = root.Child(auto)
	}
	return root
}

func TestButton_FocusHandleWritebackAndAutoFocusLifecycle(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[buttonFocusHost]) *buttonFocusHost {
			return &buttonFocusHost{
				focus:       cx.FocusHandle(),
				tabIndex:    gpui.Some(3),
				autoMounted: true,
			}
		})
		defer view.Release()
		cx.RunUntilParked()

		read := func() *buttonFocusHost {
			var h *buttonFocusHost
			cx.Update(func(_ *gpui.Window, app *gpui.App) { h = view.Read(app) })
			return h
		}
		update := func(fn func(*buttonFocusHost)) {
			cx.Update(func(_ *gpui.Window, app *gpui.App) {
				view.Update(app, func(h *buttonFocusHost, cx *gpui.Context[buttonFocusHost]) {
					fn(h)
					cx.Notify()
				})
			})
			cx.RunUntilParked()
		}

		if !read().focus.TabStop || read().focus.TabIndex != 3 {
			t.Errorf("initial handle = (TabStop=%v, TabIndex=%d), want (true, 3)", read().focus.TabStop, read().focus.TabIndex)
			return
		}

		update(func(h *buttonFocusHost) {
			h.disabled = true
		})
		if read().focus.TabStop {
			t.Errorf("disabled handle TabStop = true, want false")
			return
		}

		update(func(h *buttonFocusHost) {
			h.disabled = false
			h.tabIndex = gpui.Some(5)
		})
		if !read().focus.TabStop || read().focus.TabIndex != 5 {
			t.Errorf("re-enabled handle = (TabStop=%v, TabIndex=%d), want (true, 5)", read().focus.TabStop, read().focus.TabIndex)
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(20), gpui.Px(56)), gpui.Modifiers{})
		cx.RunUntilParked()
		if !read().autoState.Focused || read().autoState.FocusVisible {
			t.Errorf("auto button after mouse click = %+v, want Focused=true FocusVisible=false", read().autoState)
			return
		}
		if read().autoClicks != 1 {
			t.Errorf("autoClicks after click = %d, want 1", read().autoClicks)
			return
		}

		cx.SimulateClick(gpui.NewPoint(gpui.Px(20), gpui.Px(16)), gpui.Modifiers{})
		cx.RunUntilParked()
		if read().autoState.Focused {
			t.Errorf("auto button should blur when clicking explicit button, got %+v", read().autoState)
			return
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		if !read().autoState.Focused || !read().autoState.FocusVisible {
			t.Errorf("auto button after Tab = %+v, want Focused=true FocusVisible=true", read().autoState)
			return
		}

		update(func(h *buttonFocusHost) {
			h.autoDisabled = true
		})
		if read().autoState.Focused || read().autoState.FocusVisible || !read().autoState.Disabled {
			t.Errorf("auto button when disabled = %+v, want Disabled=true Focused=false FocusVisible=false", read().autoState)
			return
		}

		update(func(h *buttonFocusHost) {
			h.autoDisabled = false
			h.autoTabIndex = gpui.Some(2)
		})
		cx.SimulateClick(gpui.NewPoint(gpui.Px(20), gpui.Px(56)), gpui.Modifiers{})
		cx.RunUntilParked()
		if !read().autoState.Focused {
			t.Errorf("re-enabled auto button after click = %+v, want Focused=true", read().autoState)
			return
		}

		update(func(h *buttonFocusHost) {
			h.autoTabIndex = gpui.None[int]()
		})

		update(func(h *buttonFocusHost) {
			h.autoMounted = false
		})
	})

	var fallbackState ButtonState
	_ = Button(ButtonOptions{
		ID:       gpui.ElementIDName("btn-nil-window"),
		Label:    "NilWindow",
		TabIndex: gpui.Some(2),
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st ButtonState) *gpui.Stateful[*gpui.Div] {
				fallbackState = st
				return el
			},
		},
	}, nil, nil)
	if fallbackState.Focused || fallbackState.FocusVisible {
		t.Fatalf("nil window/cx fallback = %+v, want Focused=false FocusVisible=false", fallbackState)
	}
}
