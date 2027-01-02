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
			t.Fatalf("trigger description = %q (%v), want Save changes", desc, ok)
		}
		if got := saveNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("trigger DescribedBy while tooltip hidden = %v, want empty", got)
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
		if authorID, ok := tipNode.AuthorID(); !ok || authorID != "ui-tooltip-tip-a" {
			t.Fatalf("tooltip authorID = %q (%v), want ui-tooltip-tip-a", authorID, ok)
		}
		_, saveNode, found := findA11yNodeByLabel(update, "Save")
		if !found {
			t.Fatal("missing Save button node on hover")
		}
		if desc, ok := saveNode.Description(); !ok || desc != "Save changes" {
			t.Fatalf("trigger description while visible = %q (%v), want Save changes", desc, ok)
		}
		if got := saveNode.DescribedBy(); !slices.Equal(got, []a11y.NodeID{tipID}) {
			t.Fatalf("trigger DescribedBy = %v, want [%v]", got, tipID)
		}
		if ks, ok := saveNode.KeyboardShortcut(); !ok || ks != "Ctrl+S" {
			t.Fatalf("Save KeyboardShortcut = %q (%v), want Ctrl+S", ks, ok)
		}

		tipBounds, ok := tipNode.Bounds()
		if !ok {
			t.Fatal("expected tooltip bounds")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		tipCenter := gpui.NewPoint(
			gpui.Px(float32((tipBounds.X0+tipBounds.X1)/2)/scale),
			gpui.Px(float32((tipBounds.Y0+tipBounds.Y1)/2)/scale),
		)
		cx.SimulateMouseMove(gpui.NewPoint(tipCenter.X, gpui.Px(70)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.RunUntilParked()
		cx.SimulateMouseMove(tipCenter, gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(600 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		tipIDAfterHover, _, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected hoverable RoleTooltip node to stay visible when pointer moves onto tooltip")
		}
		_, saveNode, _ = findA11yNodeByLabel(update, "Save")
		if got := saveNode.DescribedBy(); !slices.Equal(got, []a11y.NodeID{tipIDAfterHover}) {
			t.Fatalf("trigger DescribedBy while hovering tooltip = %v, want [%v]", got, tipIDAfterHover)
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
		if got := saveNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("trigger DescribedBy after Escape = %v, want empty (no dangling IDs)", got)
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
		if !slices.Contains(focusedNode.DescribedBy(), tipID) {
			t.Fatalf("focused Save DescribedBy = %v, want to contain %v", focusedNode.DescribedBy(), tipID)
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
			ID:          gpui.ElementIDName("tip-nonhover"),
			Label:       "Instant",
			FocusHandle: &h.focusA,
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(28))
				},
			},
		}, window, cx.App),
		"Instant dismiss",
		TooltipDelay(50*time.Millisecond),
		TooltipHoverable(false),
	)

	withCustomDesc := WithTooltip(
		Button(ButtonOptions{
			ID:          gpui.ElementIDName("tip-custom-desc"),
			Label:       "Details",
			FocusHandle: &h.focusB,
			Style: ButtonStyle{
				Container: func(el *gpui.Stateful[*gpui.Div], _ ButtonState) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(28))
				},
			},
		}, window, cx.App).AriaDescription("Caller description"),
		"Tooltip text",
		TooltipDelay(50*time.Millisecond),
	)

	return gpui.NewDiv().
		SizeFull().
		P(gpui.Px(40)).
		Flex().
		FlexRow().
		Gap(gpui.Px(20)).
		Child(nonHoverable).
		Child(withCustomDesc)
}

func TestTooltip_NonHoverableOptOutAndPreservedDescription(t *testing.T) {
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
		cx.Executor().AdvanceClock(80 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ := cx.LastA11yTreeUpdate()
		tipID, tipNode, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected non-hoverable tooltip on hover")
		}
		if authorID, ok := tipNode.AuthorID(); !ok || authorID != "ui-tooltip-tip-nonhover" {
			t.Fatalf("non-hoverable tooltip authorID = %q (%v), want ui-tooltip-tip-nonhover", authorID, ok)
		}
		_, instantNode, _ := findA11yNodeByLabel(update, "Instant")
		if got := instantNode.DescribedBy(); !slices.Equal(got, []a11y.NodeID{tipID}) {
			t.Fatalf("Instant DescribedBy = %v, want [%v]", got, tipID)
		}

		tipBounds, ok := tipNode.Bounds()
		if !ok {
			t.Fatal("missing non-hoverable tooltip bounds")
		}
		var scale float32
		cx.Update(func(window *gpui.Window, _ *gpui.App) { scale = window.ScaleFactor() })
		cx.SimulateMouseMove(gpui.NewPoint(
			gpui.Px(float32((tipBounds.X0+tipBounds.X1)/2)/scale),
			gpui.Px(float32((tipBounds.Y0+tipBounds.Y1)/2)/scale),
		), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); found {
			t.Fatal("non-hoverable tooltip remained visible after pointer left trigger")
		}
		_, instantNode, _ = findA11yNodeByLabel(update, "Instant")
		if got := instantNode.DescribedBy(); len(got) != 0 {
			t.Fatalf("Instant DescribedBy after dismiss = %v, want empty", got)
		}

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(160), gpui.Px(50)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(80 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		tipID2, tipNode2, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected second trigger tooltip on hover")
		}
		if authorID, ok := tipNode2.AuthorID(); !ok || authorID != "ui-tooltip-tip-custom-desc" {
			t.Fatalf("second tooltip authorID = %q (%v), want ui-tooltip-tip-custom-desc", authorID, ok)
		}
		_, detailsNode, ok := findA11yNodeByLabel(update, "Details")
		if !ok {
			t.Fatal("missing Details button node")
		}
		if desc, ok := detailsNode.Description(); !ok || desc != "Caller description" {
			t.Fatalf("Details description = %q (%v), want Caller description", desc, ok)
		}
		if got := detailsNode.DescribedBy(); !slices.Equal(got, []a11y.NodeID{tipID2}) {
			t.Fatalf("Details DescribedBy = %v, want [%v]", got, tipID2)
		}
	})
}
