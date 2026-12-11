// Package ui holds the snippets of docs/guide/ui-primitives.md.
package ui

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/ui"
)

var accent = gpui.Rgb(0x5294e2)

// Panel demonstrates the ui primitives from the guide.
type Panel struct {
	autoSave     ui.CheckState
	reduceMotion bool
	bar          ui.ScrollbarHandle
	listState    gpui.ListState
	grid         ui.VirtualGridState
	items        []string
	saved        bool
}

// NewPanel creates a Panel with initialized scrollbar and virtual grid state.
func NewPanel(items []string) *Panel {
	bar := ui.NewScrollbarHandle()
	grid := ui.NewVirtualGridState(len(items), gpui.Px(160), gpui.Px(12)).
		WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(80) })
	return &Panel{
		bar:       bar,
		listState: gpui.NewListState(len(items), gpui.ListAlignmentTop, gpui.Px(120)),
		grid:      grid,
		items:     items,
	}
}

// Drop releases the backing list states.
func (v *Panel) Drop(_ *gpui.App) {
	v.grid.Release()
	v.listState.Release()
}

func saveDocument(_ *gpui.App) {}

func renderCard(item string) gpui.IntoElement {
	return gpui.NewDiv().P2().RoundedMd().Bg(gpui.Rgb(0x2a2f3a)).ChildText(item)
}

// Render renders all UI primitives from the guide.
func (v *Panel) Render(window *gpui.Window, cx *gpui.Context[Panel]) gpui.IntoElement {
	save := ui.Button(ui.ButtonOptions{
		ID:      gpui.ElementIDName("save"),
		Label:   "Save",
		Default: true,
		OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, cx *gpui.App) {
			saveDocument(cx)
		},
		Style: ui.ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], st ui.ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.Px(gpui.Px(12)).H(gpui.Px(30)).Rounded(gpui.Px(6)).Bg(accent)
			},
		},
	}, window, cx.App)

	cb := ui.Checkbox(ui.CheckboxOptions{
		ID:    gpui.ElementIDName("autosave"),
		State: v.autoSave,
		Label: "Auto-save drafts",
		OnChange: func(next ui.CheckState, _ *gpui.Window, cx *gpui.App) {
			v.autoSave = next
		},
	}, window, cx.App)

	sw := ui.Switch(ui.SwitchOptions{
		ID:      gpui.ElementIDName("reduce-motion"),
		Checked: v.reduceMotion,
		Label:   "Reduced motion",
		OnChange: func(checked bool, _ *gpui.Window, cx *gpui.App) {
			cx.SetReduceMotion(checked)
		},
	}, window, cx.App)

	bar := ui.Scrollbar(v.bar, ui.ScrollbarOptions{
		ID:        gpui.ElementIDName("list-bar"),
		Axis:      gpui.AxisVertical,
		Target:    ui.ScrollableList(v.listState),
		AriaLabel: "List scrollbar",
	}, window, cx.App)

	btn := ui.WithTooltip(
		save,
		"Save changes",
		ui.TooltipShortcut("Ctrl+S"),
		ui.TooltipPlacement(gpui.TooltipPlacementBelow),
	)

	grid := ui.VirtualGrid(
		gpui.ElementIDName("items"),
		&v.grid,
		len(v.items),
		func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			return renderCard(v.items[ix])
		},
	)

	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap2().
		SizeFull().
		Child(btn).
		Child(cb).
		Child(sw).
		Child(gpui.NewDiv().Flex().H(gpui.Px(200)).Child(grid.Flex1()).Child(bar))
}
