// Package textinput holds the snippets of docs/guide/text-input.md.
package textinput

import (
	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/textinput"
)

// Form is a view with one name field.
type Form struct {
	name   gpui.Entity[textinput.TextInput]
	subs   []gpui.Subscription
	saved  string
	closed bool
	jumped bool
}

// NewForm builds the form and focuses the field.
func NewForm(window *gpui.Window, cx *gpui.Context[Form]) *Form {
	name := cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput {
		return textinput.New(cx, textinput.Options{
			Placeholder: "Preset name",
			MaxRunes:    24,
			AriaLabel:   "Preset name",
			Style: textinput.Style{
				PlaceholderColor: gpui.Some(gpui.Rgb(0x888888).ToHsla()),
				SelectionColor:   gpui.Some(gpui.NewRgba(0x3584e455).ToHsla()),
				Container: func(el *gpui.Stateful[*gpui.Div], state textinput.State) *gpui.Stateful[*gpui.Div] {
					border := gpui.Rgb(0x444444)
					if state.Focused {
						border = gpui.Rgb(0x3584e4)
					}
					return el.H(gpui.Px(32)).Px(gpui.Px(8)).Border1().BorderColor(border).Rounded(gpui.Px(4))
				},
			},
		})
	})
	f := &Form{name: name}
	f.subs = append(f.subs,
		cx.Subscribe(name, func(f *Form, _ gpui.Entity[textinput.TextInput], ev *textinput.SubmittedEvent, cx *gpui.Context[Form]) {
			f.saved = ev.Text
			cx.Notify()
		}),
		cx.Subscribe(name, func(f *Form, _ gpui.Entity[textinput.TextInput], _ *textinput.CancelledEvent, cx *gpui.Context[Form]) {
			f.closed = true
			cx.Notify()
		}),
	)
	weak := cx.WeakEntity()
	name.Update(cx, func(t *textinput.TextInput, _ *gpui.Context[textinput.TextInput]) {
		t.SetKeyInterceptor(func(ev *gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.App) bool {
			if ev.Keystroke.Key != "down" {
				return false
			}
			_ = weak.Update(cx, func(f *Form, cx *gpui.Context[Form]) {
				f.jumped = true
				cx.Notify()
			})
			return true
		})
	})
	name.Read(cx.App).Focus(window, cx.App)
	return f
}

// Drop releases the field and the subscriptions.
func (f *Form) Drop(_ *gpui.App) {
	for _, s := range f.subs {
		s.Unsubscribe()
	}
	f.name.Release()
}

// Render renders the form.
func (f *Form) Render(_ *gpui.Window, _ *gpui.Context[Form]) gpui.IntoElement {
	return gpui.NewDiv().P(gpui.Px(16)).TextSize(gpui.Px(14)).Child(f.name.Clone())
}

func newPlainName(cx *gpui.Context[Form]) gpui.Entity[textinput.TextInput] {
	name := cx.New(func(cx *gpui.Context[textinput.TextInput]) *textinput.TextInput {
		return textinput.New(cx, textinput.Options{
			Placeholder: "Preset name",
			MaxRunes:    24,
			AriaLabel:   "Preset name",
		})
	})
	return name
}
