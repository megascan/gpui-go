package main

import (
	"fmt"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/examples/internal/support"
	"github.com/megascan/gpui-go/platform"
	"github.com/megascan/gpui-go/textinput"
)

var (
	colorBg          = gpui.Rgb(0x1e2127)
	colorField       = gpui.Rgb(0x282c34)
	colorBorder      = gpui.Rgb(0x3e4451)
	colorFocus       = gpui.Rgb(0x61afef)
	colorText        = gpui.Rgb(0xdcdfe4)
	colorMuted       = gpui.Rgb(0x7f848e)
	colorSelection   = gpui.NewRgba(0x61afef55)
	colorButtonHover = gpui.Rgb(0x3e4451)
)

func styled(style *gpui.StyleRefinement) *gpui.Styled[*gpui.StyleRefinement] {
	var s gpui.Styled[*gpui.StyleRefinement]
	gpui.BindStyled(&s, style)
	return &s
}

func fieldStyle(suffix func(state textinput.State, window *gpui.Window, cx *gpui.App) gpui.IntoElement) textinput.Style {
	return textinput.Style{
		PlaceholderColor: gpui.Some(colorMuted.ToHsla()),
		SelectionColor:   gpui.Some(colorSelection.ToHsla()),
		CaretColor:       gpui.Some(colorFocus.ToHsla()),
		CaretWidth:       gpui.Px(2),
		Container: func(el *gpui.Stateful[*gpui.Div], state textinput.State) *gpui.Stateful[*gpui.Div] {
			border := colorBorder
			if state.Focused {
				border = colorFocus
			}
			return el.
				WFull().
				H(gpui.Px(36)).
				Px(gpui.Px(10)).
				Gap(gpui.Px(8)).
				Rounded(gpui.Px(6)).
				Border1().
				BorderColor(border).
				Bg(colorField).
				TextColor(colorText).
				TextSize(gpui.Px(15))
		},
		Suffix: suffix,
	}
}

// Example is the text_input example view.
type Example struct {
	name   gpui.Entity[textinput.TextInput]
	search gpui.Entity[textinput.TextInput]
	notes  gpui.Entity[textinput.TextInput]
	subs   []gpui.Subscription
	status string
}

// Drop releases the inputs and subscriptions.
func (e *Example) Drop(_ *gpui.App) {
	for _, s := range e.subs {
		s.Unsubscribe()
	}
	e.name.Release()
	e.search.Release()
	e.notes.Release()
}

func newExample(window *gpui.Window, cx *gpui.Context[Example]) *Example {
	newInput := func(opts textinput.Options) gpui.Entity[textinput.TextInput] {
		return cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput { return textinput.New(cx, opts) })
	}
	e := &Example{
		name: newInput(textinput.Options{
			Text: "Ada Lovelace", Placeholder: "Your name", MaxRunes: 24, AriaLabel: "Display name",
			Style: fieldStyle(nil),
		}),
		search: newInput(textinput.Options{Placeholder: "Search presets", MaxRunes: 40, AriaLabel: "Search"}),
		notes: newInput(textinput.Options{
			Text:      "A long line that scrolls sideways to keep the caret in view, with emoji 🙂 and 漢字 mixed in.",
			AriaLabel: "Notes",
			Style:     fieldStyle(nil),
		}),
		status: "Type, select with the mouse or keyboard, press Enter or Escape.",
	}
	weakSearch := e.search.Downgrade()
	e.search.Update(cx, func(t *textinput.TextInput, cx *gpui.Context[textinput.TextInput]) {
		t.SetStyle(fieldStyle(func(state textinput.State, _ *gpui.Window, _ *gpui.App) gpui.IntoElement {
			if state.Empty {
				return nil
			}
			return gpui.NewDiv().
				ID("clear-search").
				Px(gpui.Px(6)).
				Rounded(gpui.Px(4)).
				TextSize(gpui.Px(12)).
				TextColor(colorMuted).
				CursorPointer().
				Hover(func(s *gpui.StyleRefinement) *gpui.StyleRefinement { return styled(s).Bg(colorButtonHover) }).
				ChildText("Clear").
				OnClick(func(_ *gpui.ClickEvent, window *gpui.Window, cx *gpui.App) {
					_ = weakSearch.Update(cx, func(t *textinput.TextInput, cx *gpui.Context[textinput.TextInput]) {
						t.SetText("", cx)
						t.Focus(window, cx.App)
					})
				})
		}), cx)
		t.SetKeyInterceptor(func(ev *gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.App) bool {
			return ev.Keystroke.Key == "down"
		})
	})
	for _, input := range []struct {
		name  string
		input gpui.Entity[textinput.TextInput]
	}{{"Name", e.name}, {"Search", e.search}, {"Notes", e.notes}} {
		label := input.name
		e.subs = append(e.subs,
			cx.Subscribe(input.input, func(e *Example, _ gpui.Entity[textinput.TextInput], ev *textinput.ChangedEvent, cx *gpui.Context[Example]) {
				e.status = fmt.Sprintf("%s changed: %q", label, ev.Text)
				cx.Notify()
			}),
			cx.Subscribe(input.input, func(e *Example, _ gpui.Entity[textinput.TextInput], ev *textinput.SubmittedEvent, cx *gpui.Context[Example]) {
				e.status = fmt.Sprintf("%s submitted: %q", label, ev.Text)
				cx.Notify()
			}),
			cx.Subscribe(input.input, func(e *Example, _ gpui.Entity[textinput.TextInput], _ *textinput.CancelledEvent, cx *gpui.Context[Example]) {
				e.status = label + " cancelled"
				cx.Notify()
			}),
		)
	}
	e.name.Update(cx, func(t *textinput.TextInput, cx *gpui.Context[textinput.TextInput]) {
		t.Focus(window, cx.App)
		t.SetSelection(len("Ada "), len("Ada Lovelace"), window, cx)
	})
	return e
}

func field(label string, input gpui.Entity[textinput.TextInput]) *gpui.Div {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap(gpui.Px(6)).
		Child(gpui.NewDiv().TextSize(gpui.Px(13)).TextColor(colorMuted).ChildText(label)).
		Child(input.Clone())
}

// Render renders the view.
func (e *Example) Render(_ *gpui.Window, _ *gpui.Context[Example]) gpui.IntoElement {
	return gpui.NewDiv().
		Flex().
		FlexCol().
		Gap(gpui.Px(18)).
		SizeFull().
		P(gpui.Px(28)).
		Bg(colorBg).
		TextColor(colorText).
		OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
			if ev.Keystroke.Key != "tab" {
				return
			}
			if ev.Keystroke.Modifiers.Shift {
				window.FocusPrev(cx)
			} else {
				window.FocusNext(cx)
			}
			cx.StopPropagation()
		}).
		Child(field("Display name (24 characters max)", e.name)).
		Child(field("Search (Down is intercepted by the host)", e.search)).
		Child(field("Notes", e.notes)).
		Child(gpui.NewDiv().TextSize(gpui.Px(13)).TextColor(colorMuted).ChildText(e.status))
}

func runExample() {
	platform.Application().Run(func(cx *gpui.App) {
		if !support.LoadFonts(cx) {
			return
		}
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(520), gpui.Px(360)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		if _, err := cx.OpenWindow(options, func(window *gpui.Window, cx *gpui.App) gpui.Entity[Example] {
			return cx.New(func(cx *gpui.Context[Example]) *Example { return newExample(window, cx) })
		}); err != nil {
			panic(err)
		}
		cx.Activate(true)
	})
}

func main() {
	runExample()
}
