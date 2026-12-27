package ui

import (
	"testing"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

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

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(60), gpui.Px(50)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.Executor().AdvanceClock(120 * time.Millisecond)
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, ok := cx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("missing a11y update")
		}
		_, tipNode, ok := findA11yNodeByRole(update, a11y.RoleTooltip)
		if !ok {
			t.Fatal("expected RoleTooltip node on hover")
		}
		if label, hasLabel := tipNode.Label(); hasLabel && label != "" {
			t.Fatalf("RoleTooltip should not set AriaLabel, got %q", label)
		}
		foundText := false
		for _, entry := range update.Nodes {
			if entry.Node.Role() == a11y.RoleLabel {
				if val, ok := entry.Node.Value(); ok && val == "Save changes" {
					foundText = true
					break
				}
			}
		}
		if !foundText {
			t.Fatal("expected tooltip text child node 'Save changes' in a11y tree")
		}
		if _, btnNode, ok := findA11yNodeByLabel(update, "Save"); !ok {
			t.Fatal("expected Save trigger button in a11y tree")
		} else if tip, ok := btnNode.Tooltip(); !ok || tip != "Save changes" {
			t.Fatalf("trigger tooltip = %q (%v), want Save changes", tip, ok)
		}
		if ks, ok := tipNode.KeyboardShortcut(); !ok || ks != "Ctrl+S" {
			t.Fatalf("tooltip shortcut = %q (%v), want Ctrl+S", ks, ok)
		}

		cx.SimulateKeystrokes("escape")
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); found {
			t.Fatal("tooltip still in a11y tree after Escape")
		}

		cx.SimulateMouseMove(gpui.NewPoint(gpui.Px(10), gpui.Px(10)), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		cx.RunUntilParked()

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); !found {
			t.Fatal("expected RoleTooltip node on keyboard focus")
		}

		cx.SimulateKeystrokes("tab")
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, _ *gpui.App) { window.Refresh() })
		cx.RunUntilParked()

		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); !found {
			t.Fatal("expected custom TooltipView RoleTooltip node on keyboard focus")
		}

		cx.SimulateKeystrokes("escape")
		cx.RunUntilParked()
		update, _ = cx.LastA11yTreeUpdate()
		if _, _, found := findA11yNodeByRole(update, a11y.RoleTooltip); found {
			t.Fatal("custom tooltip still in a11y tree after Escape")
		}
	})
}
