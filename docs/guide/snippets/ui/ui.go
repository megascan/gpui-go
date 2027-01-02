// Package ui holds the snippets of docs/guide/ui-primitives.md.
package ui

import (
	"fmt"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/ui"
)

// Panel demonstrates Button, Checkbox, Switch, Scrollbar, Tooltip, and VirtualGrid.
type Panel struct {
	autoSave     ui.CheckState
	reduceMotion bool
	saves        int
	bar          ui.ScrollbarHandle
	grid         ui.VirtualGridState
	items        []string
	rendered     map[int]bool
}

// NewPanel creates a Panel with count grid items.
func NewPanel(count int) *Panel {
	items := make([]string, count)
	for ix := range items {
		items[ix] = fmt.Sprintf("Item %d", ix)
	}
	grid := ui.NewVirtualGridState(count, gpui.Px(100), gpui.Px(8)).
		WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(40) })
	return &Panel{
		bar:      ui.NewScrollbarHandle(),
		grid:     grid,
		items:    items,
		rendered: map[int]bool{},
	}
}

// Drop releases the VirtualGridState.
func (v *Panel) Drop(_ *gpui.App) {
	v.grid.Release()
}

func renderCard(label string) gpui.IntoElement {
	return gpui.NewDiv().WFull().H(gpui.Px(40)).P(gpui.Px(8)).ChildText(label)
}

// Render renders the panel.
func (v *Panel) Render(window *gpui.Window, cx *gpui.Context[Panel]) gpui.IntoElement {
	weak := cx.WeakEntity()
	accent := gpui.Rgb(0x3584e4)

	save := ui.Button(ui.ButtonOptions{
		ID:      gpui.ElementIDName("save"),
		Label:   "Save",
		Default: true,
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(v *Panel, cx *gpui.Context[Panel]) {
				v.saves++
				cx.Notify()
			})
		},
		Style: ui.ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ui.ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.Px(gpui.Px(12)).H(gpui.Px(30)).Rounded(gpui.Px(6)).Bg(accent)
			},
		},
	}, window, cx.App)

	btn := ui.WithTooltip(
		save,
		"Save changes",
		ui.TooltipShortcut("Ctrl+S"),
		ui.TooltipPlacement(gpui.TooltipPlacementBelow),
	)

	cb := ui.Checkbox(ui.CheckboxOptions{
		ID:    gpui.ElementIDName("autosave"),
		State: v.autoSave,
		Label: "Auto-save drafts",
		OnChange: func(next ui.CheckState, _ *gpui.Window, cx *gpui.App) {
			_ = weak.Update(cx, func(v *Panel, cx *gpui.Context[Panel]) {
				v.autoSave = next
				cx.Notify()
			})
		},
	}, window, cx.App)

	sw := ui.Switch(ui.SwitchOptions{
		ID:      gpui.ElementIDName("reduce-motion"),
		Checked: v.reduceMotion,
		Label:   "Reduced motion",
		OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
			cx.SetReduceMotion(checked)
			_ = weak.Update(cx, func(v *Panel, cx *gpui.Context[Panel]) {
				v.reduceMotion = checked
				cx.Notify()
			})
		},
	}, window, cx.App)

	v.rendered = map[int]bool{}
	grid := ui.VirtualGrid(
		gpui.ElementIDName("items"),
		&v.grid,
		len(v.items),
		func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			v.rendered[ix] = true
			return renderCard(v.items[ix])
		},
	)

	bar := ui.Scrollbar(v.bar, ui.ScrollbarOptions{
		ID:        gpui.ElementIDName("list-bar"),
		Axis:      gpui.AxisVertical,
		Target:    ui.ScrollableList(v.grid.ListState()),
		AriaLabel: "List scrollbar",
	}, window, cx.App)

	return gpui.NewDiv().
		W(gpui.Px(440)).
		H(gpui.Px(360)).
		Flex().
		FlexCol().
		Gap2().
		Child(gpui.NewDiv().Flex().Gap2().Child(btn).Child(cb).Child(sw)).
		Child(gpui.NewDiv().Flex().Flex1().WFull().Child(grid).Child(bar))
}
