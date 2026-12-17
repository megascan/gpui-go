package main

import (
	"fmt"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
	"github.com/megascan/gpui-go/textinput"
	"github.com/megascan/gpui-go/ui"
)

var (
	colorBg           = gpui.Rgb(0x1b1e24)
	colorSurface      = gpui.Rgb(0x232730)
	colorCard         = gpui.Rgb(0x2a2f3a)
	colorField        = gpui.Rgb(0x181b20)
	colorBorder       = gpui.Rgb(0x363d4a)
	colorAccent       = gpui.Rgb(0x5294e2)
	colorAccentHover  = gpui.Rgb(0x63a2ec)
	colorFocusRing    = gpui.Rgb(0x7ab4f5)
	colorText         = gpui.Rgb(0xe4e7ec)
	colorMuted        = gpui.Rgb(0x8e95a3)
	colorSelection    = gpui.NewRgba(0x5294e255)
	colorControlHover = gpui.Rgb(0x323846)
	colorTrackOff     = gpui.Rgb(0x39404e)
	colorDisabledText = gpui.Rgb(0x636a78)
)

var listEntries = []struct {
	name   string
	detail string
}{
	{"Render pipeline", "wgpu · 60 Hz"},
	{"Focus traversal", "Tab / Shift+Tab"},
	{"Tooltip anchor", "Below · 6px gap"},
	{"Checkbox state", "Tri-state ARIA"},
	{"Switch spring", "ReduceMotion aware"},
	{"Scrollbar drag", "Capture phase"},
	{"Virtual grid", "Responsive columns"},
	{"Password input", "Masked · copy blocked"},
	{"Multiline input", "Soft wrap enabled"},
	{"Hit testing", "Layered masks"},
}

func styled(style *gpui.StyleRefinement) *gpui.Styled[*gpui.StyleRefinement] {
	var s gpui.Styled[*gpui.StyleRefinement]
	gpui.BindStyled(&s, style)
	return &s
}

func buttonStyle(primary bool, active bool) ui.ButtonStyle {
	return ui.ButtonStyle{
		Container: func(el *gpui.Stateful[*gpui.Div], st ui.ButtonState) *gpui.Stateful[*gpui.Div] {
			bg := colorCard
			hoverBg := colorControlHover
			fg := colorText
			border := colorBorder
			if primary {
				bg = colorAccent
				hoverBg = colorAccentHover
				fg = gpui.Rgb(0xffffff)
				border = colorAccent
			} else if active {
				bg = gpui.Rgb(0x2a3b52)
				hoverBg = gpui.Rgb(0x324763)
				border = colorAccent
			}
			if st.Disabled {
				bg = colorSurface
				fg = colorDisabledText
				border = gpui.Rgb(0x2d323d)
			}
			el = el.
				H(gpui.Px(30)).
				Px(gpui.Px(12)).
				Rounded(gpui.Px(6)).
				Border1().
				BorderColor(border).
				Bg(bg).
				TextColor(fg).
				TextSize(gpui.Px(13))
			if !st.Disabled {
				el = el.Hover(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
					return styled(s).Bg(hoverBg)
				})
			}
			return el.FocusVisible(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
				return styled(s).BorderColor(colorFocusRing)
			})
		},
	}
}

func checkboxStyle() ui.CheckboxStyle {
	return ui.CheckboxStyle{
		Box: func(st ui.CheckboxState) gpui.IntoElement {
			bg := colorField
			border := colorBorder
			if st.CheckState != ui.Unchecked {
				bg = colorAccent
				border = colorAccent
			}
			if st.FocusVisible {
				border = colorFocusRing
			}
			box := gpui.NewDiv().
				FlexNone().
				Size(gpui.Px(16)).
				Rounded(gpui.Px(4)).
				Border1().
				BorderColor(border).
				Bg(bg).
				Flex().
				ItemsCenter().
				JustifyCenter()
			switch st.CheckState {
			case ui.Checked:
				box = box.Child(gpui.NewDiv().Size(gpui.Px(8)).Rounded(gpui.Px(2)).Bg(gpui.Rgb(0xffffff)))
			case ui.Indeterminate:
				box = box.Child(gpui.NewDiv().W(gpui.Px(8)).H(gpui.Px(2)).Rounded(gpui.Px(1)).Bg(gpui.Rgb(0xffffff)))
			}
			return box
		},
		Container: func(el *gpui.Stateful[*gpui.Div], st ui.CheckboxState) *gpui.Stateful[*gpui.Div] {
			fg := colorText
			if st.Disabled {
				fg = colorDisabledText
			}
			return el.TextSize(gpui.Px(13)).TextColor(fg)
		},
	}
}

func switchStyle() ui.SwitchStyle {
	return ui.SwitchStyle{
		TrackWidth:  gpui.Px(36),
		TrackHeight: gpui.Px(20),
		ThumbInset:  gpui.Px(3),
		Track: func(st ui.SwitchState) gpui.IntoElement {
			bg := colorTrackOff
			if st.Checked {
				bg = colorAccent
			}
			border := colorBorder
			if st.Checked {
				border = colorAccent
			}
			if st.FocusVisible {
				border = colorFocusRing
			}
			return gpui.NewDiv().SizeFull().Rounded(gpui.Px(10)).Bg(bg).Border1().BorderColor(border)
		},
		Thumb: func(_ ui.SwitchState) gpui.IntoElement {
			return gpui.NewDiv().Size(gpui.Px(14)).Rounded(gpui.Px(7)).Bg(gpui.Rgb(0xffffff))
		},
		Container: func(el *gpui.Stateful[*gpui.Div], st ui.SwitchState) *gpui.Stateful[*gpui.Div] {
			fg := colorText
			if st.Disabled {
				fg = colorDisabledText
			}
			return el.TextSize(gpui.Px(13)).TextColor(fg)
		},
	}
}

func scrollbarStyle() ui.ScrollbarStyle {
	return ui.ScrollbarStyle{
		Thickness: gpui.Px(8),
		Track: func(_ ui.ScrollbarState) gpui.IntoElement {
			return gpui.NewDiv().SizeFull().Rounded(gpui.Px(4)).Bg(gpui.NewRgba(0xffffff0c))
		},
		Thumb: func(st ui.ScrollbarState) gpui.IntoElement {
			bg := gpui.Rgb(0x4b5466)
			if st.Dragging {
				bg = colorAccent
			}
			return gpui.NewDiv().SizeFull().Rounded(gpui.Px(4)).Bg(bg)
		},
	}
}

func inputStyle(height gpui.Pixels, suffix func(textinput.State, *gpui.Window, *gpui.App) gpui.IntoElement) textinput.Style {
	return textinput.Style{
		PlaceholderColor: gpui.Some(colorMuted.ToHsla()),
		SelectionColor:   gpui.Some(colorSelection.ToHsla()),
		CaretColor:       gpui.Some(colorFocusRing.ToHsla()),
		CaretWidth:       gpui.Px(1.5),
		Container: func(el *gpui.Stateful[*gpui.Div], st textinput.State) *gpui.Stateful[*gpui.Div] {
			border := colorBorder
			if st.Focused {
				border = colorAccent
			}
			return el.
				WFull().
				H(height).
				Px(gpui.Px(8)).
				Py(gpui.Px(6)).
				Gap(gpui.Px(6)).
				Rounded(gpui.Px(6)).
				Border1().
				BorderColor(border).
				Bg(colorField).
				TextColor(colorText).
				TextSize(gpui.Px(13))
		},
		Suffix: suffix,
	}
}

// Example is the ui_primitives showcase view.
type Example struct {
	pinned    bool
	saveCount int
	checks    [3]ui.CheckState
	hwAccel   bool
	reduceMot bool
	listState gpui.ListState
	listBar   ui.ScrollbarHandle
	grid      ui.VirtualGridState
	gridBar   ui.ScrollbarHandle
	password  gpui.Entity[textinput.TextInput]
	notes     gpui.Entity[textinput.TextInput]
	status    string
}

// Drop releases child entities and virtualized list states.
func (e *Example) Drop(_ *gpui.App) {
	e.listState.Release()
	e.grid.Release()
	e.password.Release()
	e.notes.Release()
}

func newExample(cx *gpui.Context[Example]) *Example {
	pass := cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput {
		return textinput.New(cx, textinput.Options{
			Text:        "correct-horse-staple",
			Placeholder: "Access token",
			Password:    true,
			AriaLabel:   "Access token",
		})
	})
	weakPass := pass.Downgrade()
	pass.Update(cx, func(t *textinput.TextInput, cx *gpui.Context[textinput.TextInput]) {
		t.SetStyle(inputStyle(gpui.Px(32), func(st textinput.State, window *gpui.Window, app *gpui.App) gpui.IntoElement {
			lbl := "Hide"
			if st.Masked {
				lbl = "Show"
			}
			return ui.Button(ui.ButtonOptions{
				ID:    gpui.ElementIDName("toggle-mask"),
				Label: lbl,
				OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, app *gpui.App) {
					_ = weakPass.Update(app, func(t *textinput.TextInput, cx *gpui.Context[textinput.TextInput]) {
						t.SetPassword(!st.Masked, cx)
					})
				},
				Style: ui.ButtonStyle{
					Container: func(el *gpui.Stateful[*gpui.Div], _ ui.ButtonState) *gpui.Stateful[*gpui.Div] {
						return el.
							Px(gpui.Px(6)).
							Py(gpui.Px(2)).
							Rounded(gpui.Px(4)).
							TextSize(gpui.Px(11)).
							TextColor(colorMuted).
							Hover(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
								styled(s).Bg(colorControlHover)
								return styled(s).TextColor(colorText)
							})
					},
				},
			}, window, app)
		}), cx)
	})

	notes := cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput {
		return textinput.New(cx, textinput.Options{
			Text:        "Notes wrap across multiple lines.\nPress Ctrl+Enter to submit.",
			Placeholder: "Notes",
			Multiline:   true,
			AriaLabel:   "Notes",
			Style:       inputStyle(gpui.Px(104), nil),
		})
	})

	listState := gpui.NewListState(40, gpui.ListAlignmentTop, gpui.Px(80)).
		WithEstimatedHeight(func(int) gpui.Pixels { return gpui.Px(34) })
	grid := ui.NewVirtualGridState(1000, gpui.Px(96), gpui.Px(8)).
		WithEstimatedRowHeight(func(int) gpui.Pixels { return gpui.Px(54) })

	return &Example{
		checks:    [3]ui.CheckState{ui.Checked, ui.Indeterminate, ui.Unchecked},
		hwAccel:   true,
		listState: listState,
		listBar:   ui.NewScrollbarHandle(),
		grid:      grid,
		gridBar:   ui.NewScrollbarHandle(),
		password:  pass,
		notes:     notes,
		status:    "Tab navigates controls; Space/Enter activates.",
	}
}

func card(title string, right gpui.IntoElement) *gpui.Div {
	header := gpui.NewDiv().
		Flex().
		FlexRow().
		ItemsCenter().
		JustifyBetween().
		Child(gpui.NewDiv().TextSize(gpui.Px(12)).TextColor(colorMuted).ChildText(title))
	if right != nil {
		header = header.Child(right)
	}
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap(gpui.Px(10)).
		P(gpui.Px(12)).
		Rounded(gpui.Px(8)).
		Border1().
		BorderColor(colorBorder).
		Bg(colorSurface).
		Child(header)
}

// Render builds the showcase interface.
func (e *Example) Render(window *gpui.Window, cx *gpui.Context[Example]) gpui.IntoElement {
	weak := cx.WeakEntity()
	update := func(app *gpui.App, fn func(*Example)) {
		_ = weak.Update(app, func(e *Example, cx *gpui.Context[Example]) {
			fn(e)
			cx.Notify()
		})
	}

	saveBtn := ui.WithTooltip(
		ui.Button(ui.ButtonOptions{
			ID:      gpui.ElementIDName("btn-save"),
			Label:   "Save",
			Default: true,
			OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, app *gpui.App) {
				update(app, func(e *Example) {
					e.saveCount++
					e.status = fmt.Sprintf("Saved (%d)", e.saveCount)
				})
			},
			Style: buttonStyle(true, false),
		}, window, cx.App),
		"Save changes",
		ui.TooltipShortcut("Ctrl+S"),
	)

	pinLabel := "Pin"
	if e.pinned {
		pinLabel = "Pinned"
	}
	pinBtn := ui.WithTooltip(
		ui.Button(ui.ButtonOptions{
			ID:      gpui.ElementIDName("btn-pin"),
			Label:   pinLabel,
			Pressed: gpui.Some(e.pinned),
			OnClick: func(_ *gpui.ClickEvent, _ *gpui.Window, app *gpui.App) {
				update(app, func(e *Example) {
					e.pinned = !e.pinned
					e.status = fmt.Sprintf("Pinned: %v", e.pinned)
				})
			},
			Style: buttonStyle(false, e.pinned),
		}, window, cx.App),
		"Toggle pin",
		ui.TooltipShortcut("P"),
	)

	disabledBtn := ui.Button(ui.ButtonOptions{
		ID:       gpui.ElementIDName("btn-disabled"),
		Label:    "Archive",
		Disabled: true,
		Style:    buttonStyle(false, false),
	}, window, cx.App)

	buttonsCard := card("Buttons & Tooltips", nil).
		Child(gpui.NewDiv().Flex().FlexRow().ItemsCenter().Gap(gpui.Px(8)).
			Child(saveBtn).
			Child(pinBtn).
			Child(disabledBtn))

	checkLabels := [3]string{
		"Auto-save drafts",
		"Sync workspaces (partial)",
		"Confirm before exit",
	}
	selectionCard := card("Checkboxes & Switches", nil)
	for i := range e.checks {
		idx := i
		selectionCard = selectionCard.Child(ui.Checkbox(ui.CheckboxOptions{
			ID:    gpui.ElementIDNamedInteger("cb", uint64(idx)),
			State: e.checks[idx],
			Label: checkLabels[idx],
			OnChange: func(next ui.CheckState, _ *gpui.Window, app *gpui.App) {
				update(app, func(e *Example) {
					e.checks[idx] = next
					e.status = fmt.Sprintf("%s: %s", checkLabels[idx], next)
				})
			},
			Style: checkboxStyle(),
		}, window, cx.App))
	}
	selectionCard = selectionCard.
		Child(gpui.NewDiv().WFull().H(gpui.Px(1)).Bg(colorBorder)).
		Child(ui.Switch(ui.SwitchOptions{
			ID:      gpui.ElementIDName("sw-hw"),
			Checked: e.hwAccel,
			Label:   "Hardware acceleration",
			OnChange: func(checked bool, _ *gpui.Window, app *gpui.App) {
				update(app, func(e *Example) {
					e.hwAccel = checked
					e.status = fmt.Sprintf("Hardware acceleration: %v", checked)
				})
			},
			Style: switchStyle(),
		}, window, cx.App)).
		Child(ui.Switch(ui.SwitchOptions{
			ID:      gpui.ElementIDName("sw-motion"),
			Checked: e.reduceMot,
			Label:   "Reduced motion",
			OnChange: func(checked bool, _ *gpui.Window, app *gpui.App) {
				app.SetReduceMotion(checked)
				update(app, func(e *Example) {
					e.reduceMot = checked
					e.status = fmt.Sprintf("Reduced motion: %v", checked)
				})
			},
			Style: switchStyle(),
		}, window, cx.App))

	inputsCard := card("Inputs", nil).
		Flex1().
		Child(e.password.Clone()).
		Child(e.notes.Clone())

	leftCol := gpui.NewDiv().
		W(gpui.Px(336)).
		FlexNone().
		Flex().
		FlexCol().
		Gap(gpui.Px(12)).
		Child(buttonsCard).
		Child(selectionCard).
		Child(inputsCard)

	listEl := gpui.NewList(e.listState, func(ix int, _ *gpui.Window, _ *gpui.App) gpui.AnyElement {
		entry := listEntries[ix%len(listEntries)]
		return gpui.NewDiv().
			WFull().
			H(gpui.Px(32)).
			Px(gpui.Px(10)).
			Rounded(gpui.Px(5)).
			Bg(colorField).
			Flex().
			FlexRow().
			ItemsCenter().
			JustifyBetween().
			Child(gpui.NewDiv().TextSize(gpui.Px(12)).TextColor(colorText).ChildText(fmt.Sprintf("%02d  %s", ix+1, entry.name))).
			Child(gpui.NewDiv().TextSize(gpui.Px(11)).TextColor(colorMuted).ChildText(entry.detail)).
			IntoAnyElement()
	}).Flex1().HFull().Gap(gpui.Px(4))

	listBar := ui.Scrollbar(e.listBar, ui.ScrollbarOptions{
		ID:        gpui.ElementIDName("list-scrollbar"),
		Axis:      gpui.AxisVertical,
		Target:    ui.ScrollableList(e.listState),
		AriaLabel: "List scrollbar",
		Style:     scrollbarStyle(),
	}, window, cx.App)

	listCard := card(
		"Scrollable List + Scrollbar",
		gpui.NewDiv().TextSize(gpui.Px(11)).TextColor(colorMuted).ChildText("40 rows"),
	).
		H(gpui.Px(216)).
		FlexNone().
		Child(gpui.NewDiv().Flex1().MinH(gpui.Px(0)).Flex().FlexRow().Gap(gpui.Px(8)).
			Child(listEl).
			Child(listBar))

	jumpBtn := ui.Button(ui.ButtonOptions{
		ID:    gpui.ElementIDName("btn-jump"),
		Label: "Jump #420",
		OnClick: func(_ *gpui.ClickEvent, window *gpui.Window, app *gpui.App) {
			update(app, func(e *Example) {
				e.grid.ScrollToItem(420, gpui.ScrollStrategyTop)
				e.status = "Scrolled grid to item #420"
			})
			window.Refresh()
		},
		Style: ui.ButtonStyle{
			Container: func(el *gpui.Stateful[*gpui.Div], _ ui.ButtonState) *gpui.Stateful[*gpui.Div] {
				return el.
					Px(gpui.Px(8)).
					Py(gpui.Px(2)).
					Rounded(gpui.Px(4)).
					Border1().
					BorderColor(colorBorder).
					Bg(colorCard).
					TextSize(gpui.Px(11)).
					TextColor(colorText).
					Hover(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
						return styled(s).Bg(colorControlHover)
					})
			},
		},
	}, window, cx.App)

	gridEl := ui.VirtualGrid(
		gpui.ElementIDName("showcase-grid"),
		&e.grid,
		1000,
		func(ix int, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			accent := colorBorder
			if ix%5 == 0 {
				accent = colorAccent
			}
			return gpui.NewDiv().
				WFull().
				H(gpui.Px(54)).
				P(gpui.Px(8)).
				Rounded(gpui.Px(6)).
				Border1().
				BorderColor(colorBorder).
				Bg(colorField).
				Flex().
				FlexCol().
				JustifyBetween().
				Child(gpui.NewDiv().Flex().FlexRow().ItemsCenter().JustifyBetween().
					Child(gpui.NewDiv().TextSize(gpui.Px(12)).TextColor(colorText).ChildText(fmt.Sprintf("#%04d", ix))).
					Child(gpui.NewDiv().Size(gpui.Px(6)).Rounded(gpui.Px(3)).Bg(accent))).
				Child(gpui.NewDiv().TextSize(gpui.Px(11)).TextColor(colorMuted).ChildText(fmt.Sprintf("Cell %d", ix+1)))
		},
	).Flex1().HFull()

	gridBar := ui.Scrollbar(e.gridBar, ui.ScrollbarOptions{
		ID:        gpui.ElementIDName("grid-scrollbar"),
		Axis:      gpui.AxisVertical,
		Target:    ui.ScrollableList(e.grid.ListState()),
		AriaLabel: "Grid scrollbar",
		Style:     scrollbarStyle(),
	}, window, cx.App)

	gridHeaderRight := gpui.NewDiv().
		Flex().
		FlexRow().
		ItemsCenter().
		Gap(gpui.Px(8)).
		Child(gpui.NewDiv().TextSize(gpui.Px(11)).TextColor(colorMuted).ChildText(fmt.Sprintf("1,000 items · %d cols", e.grid.Columns()))).
		Child(jumpBtn)

	gridCard := card("Virtual Grid", gridHeaderRight).
		Flex1().
		MinH(gpui.Px(0)).
		Child(gpui.NewDiv().Flex1().MinH(gpui.Px(0)).Flex().FlexRow().Gap(gpui.Px(8)).
			Child(gridEl).
			Child(gridBar))

	rightCol := gpui.NewDiv().
		Flex1().
		MinW(gpui.Px(0)).
		Flex().
		FlexCol().
		Gap(gpui.Px(12)).
		Child(listCard).
		Child(gridCard)

	header := gpui.NewDiv().
		Flex().
		FlexRow().
		ItemsCenter().
		JustifyBetween().
		Child(gpui.NewDiv().TextSize(gpui.Px(16)).TextColor(colorText).ChildText("UI Primitives")).
		Child(gpui.NewDiv().ID("status-bar").Role(a11y.RoleStatus).TextSize(gpui.Px(12)).TextColor(colorMuted).ChildText(e.status))

	return gpui.NewDiv().
		SizeFull().
		Flex().
		FlexCol().
		Gap(gpui.Px(14)).
		P(gpui.Px(18)).
		Bg(colorBg).
		TextColor(colorText).
		Child(header).
		Child(gpui.NewDiv().
			Flex1().
			MinH(gpui.Px(0)).
			Flex().
			FlexRow().
			Gap(gpui.Px(14)).
			Child(leftCol).
			Child(rightCol))
}

func runExample() {
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(800), gpui.Px(600)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		if _, err := cx.OpenWindow(options, func(_ *gpui.Window, cx *gpui.App) gpui.Entity[Example] {
			return cx.New(func(cx *gpui.Context[Example]) *Example { return newExample(cx) })
		}); err != nil {
			panic(err)
		}
		cx.Activate(true)
	})
}

func main() {
	runExample()
}
