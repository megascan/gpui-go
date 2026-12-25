package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

func findA11yNodeByID(update a11y.TreeUpdate, id a11y.NodeID) (a11y.Node, bool) {
	for _, entry := range update.Nodes {
		if entry.ID == id {
			return entry.Node, true
		}
	}
	return a11y.Node{}, false
}

type tooltipHost struct {
	focusA gpui.FocusHandle
	focusB gpui.FocusHandle
}

func (h *tooltipHost) Drop(_ *gpui.App) {
	h.focusA.Release()
	h.focusB.Release()
}

func (h *tooltipHost) Render(window *gpui.Window, cx *gpui.Context[tooltipHost]) gpui.IntoElement {
	btnA := WithTooltip(
		Button(ButtonOptions{
			ID:          gpui.ElementIDName("tip-a"),
			Label:       "Save",
			FocusHandle: &h.focusA,
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(28))
				},
			},
		}, window, cx.App),
		"Save changes",
		TooltipDelay(100*time.Millisecond),
		TooltipShortcut("Ctrl+S"),
		TooltipPlacement(gpui.TooltipPlacementBelow),
	)

	btnB := Button(ButtonOptions{
		ID:          gpui.ElementIDName("tip-b"),
		Label:       "Custom",
		FocusHandle: &h.focusB,
		Style: ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.W(gpui.Px(80)).H(gpui.Px(28))
			},
		},
	}, window, cx.App).
		Tooltip(TooltipView(gpui.ElementIDName("custom-tip"), func(_ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			return gpui.NewDiv().ChildText("Custom tooltip body")
		})).
		TooltipOptions(gpui.AnchoredTooltipOptions())

	return gpui.NewDiv().
		SizeFull().
		P(gpui.Px(40)).
		Flex().
		FlexRow().
		Gap(gpui.Px(20)).
		Child(btnA).
		Child(btnB)
}

func TestTooltip_WithTooltipHoverFocusAndEscape(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[tooltipHost]) *tooltipHost {
			return &tooltipHost{
				focusA: cx.FocusHandle(),
				focusB: cx.FocusHandle(),
			}
		})
		defer view.Release()
		cx.ActivateA11y()
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing initial a11y update")
		}
		_, saveNode, ok := findA11yNodeByLabel(update, "Save")
		if !ok {
			t.Fatal("missing Save button node")
		}
		if desc, ok := saveNode.Description(); !ok || desc != "Save changes" {
			t.Fatalf("trigger description before hover = %q (%v), want Save changes", desc, ok)
		}
		if got := saveNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("trigger describedBy while tooltip hidden = %v, want empty", got)
		}

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(60), gpui.Px(50)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(120 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, ok = cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		tipID, tipNode, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected RoleTooltip node on hover")
		}
		if label, ok := tipNode.Label(); !ok || label != "Save changes" {
			t.Fatalf("tooltip label = %q (%v), want Save changes", label, ok)
		}
		if ks, ok := tipNode.KeyboardShortcut(); !ok || ks != "Ctrl+S" {
			t.Fatalf("tooltip shortcut = %q (%v), want Ctrl+S", ks, ok)
		}
		_, saveNode, found := findA11yNodeByLabel(update, "Save")
		if !found {
			t.Fatal("missing Save button node while tooltip visible")
		}
		if desc, ok := saveNode.Description(); !ok || desc != "Save changes" {
			t.Fatalf("trigger description = %q (%v), want Save changes", desc, ok)
		}
		if got, want := saveNode.DescribedBy(), []a11y.NodeID{tipID}; !slices.Equal(got, want) {
			t.Fatalf("trigger describedBy = %v, want %v", got, want)
		}
		if ks, ok := saveNode.KeyboardShortcut(); !ok || ks != "Ctrl+S" {
			t.Fatalf("Save KeyboardShortcut = %q (%v), want Ctrl+S", ks, ok)
		}

		tipBounds, ok := tipNode.Bounds()
		if !ok {
			t.Fatal("tooltip node missing bounds")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		tipCenter := gpui.NewPoint(
			gpui.Px(float32((tipBounds.X0+tipBounds.X1)/2)/scale),
			gpui.Px(float32((tipBounds.Y0+tipBounds.Y1)/2)/scale),
		)
		gapPoint := gpui.NewPoint(
			tipCenter.X,
			gpui.Px(float32(tipBounds.Y0)/scale-3),
		)
		cx.SimulateMouseMove(gapPoint, gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(100 * time.Millisecond)
		cx.RunUntilParked()
		cx.SimulateMouseMove(tipCenter, gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.RunUntilParked()
		cx.Executor().AdvanceClock(600 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		hoverTipID, _, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected hoverable RoleTooltip node to stay visible while pointer is over tooltip bounds")
		}
		_, saveNode, _ = findA11yNodeByLabel(update, "Save")
		if got, want := saveNode.DescribedBy(), []a11y.NodeID{hoverTipID}; !slices.Equal(got, want) {
			t.Fatalf("trigger describedBy while hovering tooltip = %v, want %v", got, want)
		}

		cx.SimulateKeystrokes("escape")
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); found {
			t.Fatal("tooltip still in a11y tree after Escape")
		}
		_, saveNode, found = findA11yNodeByLabel(update, "Save")
		if !found {
			t.Fatal("missing Save button node after Escape")
		}
		if len(saveNode.DescribedBy()) != 0 {
			t.Fatalf("Save DescribedBy after Escape = %v, want empty", saveNode.DescribedBy())
		}

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(10), gpui.Px(10)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		tipID, _, found = findA11yNodeByRole(update, a11y.RoleTooltip)
		if !found {
			t.Fatal("expected RoleTooltip node on keyboard focus")
		}
		focusedNode, found := findA11yNodeByID(update, update.Focus)
		if !found {
			t.Fatalf("missing focused node %v", update.Focus)
		}
		if got, want := focusedNode.DescribedBy(), []a11y.NodeID{tipID}; !slices.Equal(got, want) {
			t.Fatalf("focused Save DescribedBy = %v, want %v", got, want)
		}
		if ks, ok := focusedNode.KeyboardShortcut(); !ok || ks != "Ctrl+S" {
			t.Fatalf("focused Save KeyboardShortcut = %q (%v), want Ctrl+S", ks, ok)
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		customTipID, _, found := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !found {
			t.Fatal("expected custom TooltipView RoleTooltip node on keyboard focus")
		}
		focusedNode, found = findA11yNodeByID(update, update.Focus)
		if !found {
			t.Fatalf("missing focused custom button node %v", update.Focus)
		}
		if !slices.Contains(focusedNode.DescribedBy(), customTipID) {
			t.Fatalf("focused Custom DescribedBy = %v, want to contain %v", focusedNode.DescribedBy(), customTipID)
		}
		_, saveNode, found = findA11yNodeByLabel(update, "Save")
		if !found {
			t.Fatal("missing Save button node after blur")
		}
		if len(saveNode.DescribedBy()) != 0 {
			t.Fatalf("Save DescribedBy after blur = %v, want empty", saveNode.DescribedBy())
		}

		cx.SimulateKeystrokes("escape")
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); found {
			t.Fatal("custom tooltip still in a11y tree after Escape")
		}
		focusedNode, found = findA11yNodeByID(update, update.Focus)
		if !found {
			t.Fatalf("missing focused custom button node after Escape")
		}
		if slices.Contains(focusedNode.DescribedBy(), customTipID) {
			t.Fatalf("focused Custom DescribedBy still contains dismissed tooltip %v: %v", customTipID, focusedNode.DescribedBy())
		}
		if len(focusedNode.DescribedBy()) != 0 {
			t.Fatalf("focused Custom DescribedBy after Escape = %v, want empty", focusedNode.DescribedBy())
		}
	})
}

type explicitTooltipMetadataHost struct {
	focus gpui.FocusHandle
}

func (h *explicitTooltipMetadataHost) Drop(_ *gpui.App) {
	h.focus.Release()
}

func (h *explicitTooltipMetadataHost) Render(window *gpui.Window, cx *gpui.Context[explicitTooltipMetadataHost]) gpui.IntoElement {
	btn := WithTooltip(
		Button(ButtonOptions{
			ID:          gpui.ElementIDName("explicit-btn"),
			Label:       "Export",
			FocusHandle: &h.focus,
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(28))
				},
			},
		}, window, cx.App).
			AriaKeyshortcuts("Alt+E").
			AriaDescription("Explicit description").
			AriaDescribedBy("extra-hint"),
		"Export report",
		TooltipShortcut("Ctrl+E"),
	)

	hint := gpui.NewDiv().
		ID("extra-hint-div").
		Role(a11y.RoleLabel).
		AccessibilityID("extra-hint").
		AriaLabel("Exports CSV")

	return gpui.NewDiv().
		SizeFull().
		P(gpui.Px(20)).
		Child(btn).
		Child(hint)
}

func TestTooltip_PreservesExplicitTriggerMetadata(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[explicitTooltipMetadataHost]) *explicitTooltipMetadataHost {
			return &explicitTooltipMetadataHost{focus: cx.FocusHandle()}
		})
		defer view.Release()
		cx.ActivateA11y()
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		tipID, _, found := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !found {
			t.Fatal("expected RoleTooltip node on focus")
		}
		hintID, _, found := findA11yNodeByLabel(update, "Exports CSV")
		if !found {
			t.Fatal("missing extra-hint node")
		}
		focusedNode, found := findA11yNodeByID(update, update.Focus)
		if !found {
			t.Fatalf("missing focused node %v", update.Focus)
		}
		if ks, ok := focusedNode.KeyboardShortcut(); !ok || ks != "Alt+E" {
			t.Fatalf("KeyboardShortcut = %q (%v), want Alt+E", ks, ok)
		}
		if desc, ok := focusedNode.Description(); !ok || desc != "Explicit description" {
			t.Fatalf("Description = %q (%v), want Explicit description", desc, ok)
		}
		wantDescribedBy := []a11y.NodeID{hintID, tipID}
		if !slices.Equal(focusedNode.DescribedBy(), wantDescribedBy) {
			t.Fatalf("DescribedBy = %v, want %v", focusedNode.DescribedBy(), wantDescribedBy)
		}

		cx.SimulateKeystrokes("escape")
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		focusedNode, found = findA11yNodeByID(update, update.Focus)
		if !found {
			t.Fatalf("missing focused node after Escape")
		}
		if !slices.Equal(focusedNode.DescribedBy(), []a11y.NodeID{hintID}) {
			t.Fatalf("DescribedBy after Escape = %v, want [%v]", focusedNode.DescribedBy(), hintID)
		}
	})
}

type tooltipOptionsHost struct {
	focusA gpui.FocusHandle
	focusB gpui.FocusHandle
}

func (h *tooltipOptionsHost) Drop(_ *gpui.App) {
	h.focusA.Release()
	h.focusB.Release()
}

func (h *tooltipOptionsHost) Render(window *gpui.Window, cx *gpui.Context[tooltipOptionsHost]) gpui.IntoElement {
	nonHoverable := WithTooltip(
		Button(ButtonOptions{
			ID:          gpui.ElementIDName("tip-non-hoverable"),
			Label:       "Immediate",
			FocusHandle: &h.focusA,
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(28))
				},
			},
		}, window, cx.App),
		"Dismisses immediately",
		TooltipDelay(100*time.Millisecond),
		TooltipHoverable(false),
		TooltipPlacement(gpui.TooltipPlacementBelow),
	)

	withCallerDesc := WithTooltip(
		Button(ButtonOptions{
			ID:          gpui.ElementIDName("tip-custom-desc"),
			Label:       "Described",
			FocusHandle: &h.focusB,
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(28))
				},
			},
		}, window, cx.App).AriaDescription("Caller description"),
		"Secondary tooltip",
		TooltipDelay(100*time.Millisecond),
		TooltipPlacement(gpui.TooltipPlacementBelow),
	)

	return gpui.NewDiv().
		SizeFull().
		P(gpui.Px(40)).
		Flex().
		FlexRow().
		Gap(gpui.Px(20)).
		Child(nonHoverable).
		Child(withCallerDesc)
}

func TestTooltip_HoverableFalseAndCustomDescription(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[tooltipOptionsHost]) *tooltipOptionsHost {
			return &tooltipOptionsHost{
				focusA: cx.FocusHandle(),
				focusB: cx.FocusHandle(),
			}
		})
		defer view.Release()
		cx.ActivateA11y()
		cx.RunUntilParked()

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(60), gpui.Px(50)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(120 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		firstTipID, firstTipNode, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected RoleTooltip node for non-hoverable tooltip")
		}
		firstAuthorID, ok := firstTipNode.AuthorID()
		if !ok || firstAuthorID == "" {
			t.Fatal("expected non-empty AuthorID on first tooltip")
		}
		_, immNode, _ := findA11yNodeByLabel(update, "Immediate")
		if got, want := immNode.DescribedBy(), []a11y.NodeID{firstTipID}; !slices.Equal(got, want) {
			t.Fatalf("Immediate describedBy = %v, want %v", got, want)
		}

		tipBounds, ok := firstTipNode.Bounds()
		if !ok {
			t.Fatal("non-hoverable tooltip missing bounds")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		tipCenter := gpui.NewPoint(
			gpui.Px(float32((tipBounds.X0+tipBounds.X1)/2)/scale),
			gpui.Px(float32((tipBounds.Y0+tipBounds.Y1)/2)/scale),
		)
		cx.SimulateMouseMove(tipCenter, gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); found {
			t.Fatal("expected TooltipHoverable(false) to hide immediately when pointer leaves trigger")
		}
		_, immNode, _ = findA11yNodeByLabel(update, "Immediate")
		if got := immNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("Immediate describedBy after hide = %v, want empty", got)
		}

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(160), gpui.Px(50)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(120 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		secondTipID, secondTipNode, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected RoleTooltip node for second trigger")
		}
		secondAuthorID, ok := secondTipNode.AuthorID()
		if !ok || secondAuthorID == "" {
			t.Fatal("expected non-empty AuthorID on second tooltip")
		}
		if secondAuthorID == firstAuthorID {
			t.Fatalf("expected distinct tooltip AuthorIDs for distinct triggers, both were %q", firstAuthorID)
		}
		_, descNode, ok := findA11yNodeByLabel(update, "Described")
		if !ok {
			t.Fatal("missing Described button node")
		}
		if desc, ok := descNode.Description(); !ok || desc != "Caller description" {
			t.Fatalf("Described description = %q (%v), want Caller description", desc, ok)
		}
		if got, want := descNode.DescribedBy(), []a11y.NodeID{secondTipID}; !slices.Equal(got, want) {
			t.Fatalf("Described describedBy = %v, want %v", got, want)
		}
	})
}
