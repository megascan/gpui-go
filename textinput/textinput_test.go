package textinput

import (
	"testing"

	"github.com/megascan/gpui-go"
)

type host struct {
	input     gpui.Entity[TextInput]
	subs      []gpui.Subscription
	changes   []string
	submits   []string
	cancels   int
	intercept bool
}

func (h *host) Drop(_ *gpui.App) {
	for _, s := range h.subs {
		s.Unsubscribe()
	}
	h.input.Release()
}

func (h *host) Render(_ *gpui.Window, _ *gpui.Context[host]) gpui.IntoElement {
	return gpui.NewDiv().SizeFull().P(gpui.Px(10)).Child(h.input.Clone())
}

type fixture struct {
	view gpui.Entity[host]
	cx   *gpui.VisualTestContext
}

func newFixture(tc *gpui.TestRun, opts Options) fixture {
	view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[host]) *host {
		input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput { return New(cx, opts) })
		h := &host{input: input}
		h.subs = append(h.subs,
			cx.Subscribe(input, func(h *host, _ gpui.Entity[TextInput], ev *ChangedEvent, _ *gpui.Context[host]) {
				h.changes = append(h.changes, ev.Text)
			}),
			cx.Subscribe(input, func(h *host, _ gpui.Entity[TextInput], ev *SubmittedEvent, _ *gpui.Context[host]) {
				h.submits = append(h.submits, ev.Text)
			}),
			cx.Subscribe(input, func(h *host, _ gpui.Entity[TextInput], _ *CancelledEvent, _ *gpui.Context[host]) {
				h.cancels++
			}),
		)
		return h
	})
	f := fixture{view: view, cx: cx}
	f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
		f.input(cx).Focus(window, cx)
	})
	f.cx.RunUntilParked()
	return f
}

func (f fixture) release() { f.view.Release() }

func (f fixture) host(cx *gpui.App) *host { return f.view.Read(cx) }

func (f fixture) input(cx *gpui.App) *TextInput { return f.host(cx).input.Read(cx) }

func (f fixture) text(t *testing.T) string {
	t.Helper()
	var s string
	f.cx.Update(func(_ *gpui.Window, cx *gpui.App) { s = f.input(cx).Text() })
	return s
}

func (f fixture) selection() (int, int) {
	var a, h int
	f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
		m := f.input(cx).Model()
		a, h = m.Anchor(), m.Head()
	})
	return a, h
}

func (f fixture) read(fn func(in *TextInput, h *host)) {
	f.cx.Update(func(_ *gpui.Window, cx *gpui.App) { fn(f.input(cx), f.host(cx)) })
}

func TestTextInput_TypingAndEditingKeys(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Placeholder: "Name"})
		defer f.release()
		f.cx.SimulateInput("hello world")
		check(t, "typed", f.text(t), "hello world")
		f.cx.SimulateKeystrokes("ctrl-backspace")
		check(t, "ctrl-backspace", f.text(t), "hello ")
		f.cx.SimulateKeystrokes("backspace home delete")
		check(t, "home+delete", f.text(t), "ello")
		f.cx.SimulateKeystrokes("end left left x")
		check(t, "insert mid", f.text(t), "elxlo")
		f.cx.SimulateKeystrokes("home ctrl-delete")
		check(t, "ctrl-delete", f.text(t), "")
		f.read(func(_ *TextInput, h *host) {
			if len(h.changes) == 0 || h.changes[len(h.changes)-1] != "" {
				t.Fatalf("changes = %q", h.changes)
			}
		})
	})
}

func TestTextInput_SelectionKeysAndClipboard(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "one two three"})
		defer f.release()
		f.cx.SimulateKeystrokes("shift-left shift-left")
		a, h := f.selection()
		check(t, "anchor", a, 13)
		check(t, "head", h, 11)
		f.cx.SimulateKeystrokes("ctrl-shift-left")
		a, h = f.selection()
		check(t, "word select head", h, 8)
		check(t, "word select anchor", a, 13)
		f.cx.SimulateKeystrokes("ctrl-c")
		item, ok := f.cx.ReadFromClipboard()
		text, _ := item.Text()
		check(t, "copied", ok && text == "three", true)
		f.cx.SimulateKeystrokes("ctrl-x")
		check(t, "cut", f.text(t), "one two ")
		f.cx.WriteToClipboard(gpui.NewClipboardItemString("a\nb\r\nc"))
		f.cx.SimulateKeystrokes("ctrl-v")
		check(t, "paste strips newlines", f.text(t), "one two abc")
		f.cx.SimulateKeystrokes("ctrl-a")
		a, h = f.selection()
		check(t, "select all", h-a, len("one two abc"))
		f.cx.SimulateInput("z")
		check(t, "replace all", f.text(t), "z")
	})
}

func TestTextInput_MaxRunes(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{MaxRunes: 3})
		defer f.release()
		f.cx.SimulateInput("abcdef")
		check(t, "capped", f.text(t), "abc")
		f.cx.WriteToClipboard(gpui.NewClipboardItemString("XYZ"))
		f.cx.SimulateKeystrokes("backspace ctrl-v")
		check(t, "paste capped", f.text(t), "abX")
	})
}

func TestTextInput_SubmitCancelAndInterceptor(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{})
		defer f.release()
		f.cx.SimulateInput("go")
		f.cx.SimulateKeystrokes("enter escape")
		f.read(func(_ *TextInput, h *host) {
			check(t, "submits", len(h.submits), 1)
			check(t, "submit text", h.submits[0], "go")
			check(t, "cancels", h.cancels, 1)
		})
		check(t, "enter inserts nothing", f.text(t), "go")
		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, _ *gpui.Context[TextInput]) {
				in.SetKeyInterceptor(func(ev *gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.App) bool {
					if ev.Keystroke.Key != "backspace" {
						return false
					}
					f.view.Update(cx, func(h *host, _ *gpui.Context[host]) { h.intercept = true })
					return true
				})
			})
		})
		f.cx.SimulateKeystrokes("backspace")
		check(t, "intercepted", f.text(t), "go")
		f.read(func(_ *TextInput, h *host) { check(t, "interceptor ran", h.intercept, true) })
		f.cx.SimulateKeystrokes("left")
		_, h := f.selection()
		check(t, "other keys still handled", h, 1)
	})
}

func TestTextInput_TabIsNotConsumed(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "x"})
		defer f.release()
		f.cx.SimulateKeystrokes("tab")
		check(t, "tab ignored", f.text(t), "x")
	})
}

func (f fixture) textBounds() gpui.Bounds[gpui.Pixels] {
	var b gpui.Bounds[gpui.Pixels]
	f.read(func(in *TextInput, _ *host) { b = in.textBounds })
	return b
}

func TestTextInput_MouseClickDragAndMultiClick(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "alpha beta gamma"})
		defer f.release()
		b := f.textBounds()
		if b.Size.Width <= 0 {
			t.Fatalf("text bounds not painted: %v", b)
		}
		mid := b.Top() + b.Size.Height/2
		f.cx.SimulateClick(gpui.NewPoint(b.Left()+gpui.Px(1), mid), gpui.Modifiers{})
		a, h := f.selection()
		check(t, "click at text start", h, 0)
		check(t, "collapsed", a, 0)

		var endX gpui.Pixels
		f.read(func(in *TextInput, _ *host) { endX = in.xFor(len("alpha beta gamma")) })
		f.cx.SimulateMouseDown(gpui.NewPoint(b.Left()+gpui.Px(1), mid), gpui.MouseButtonLeft, gpui.Modifiers{})
		f.cx.SimulateMouseMove(gpui.NewPoint(endX+gpui.Px(40), mid+gpui.Px(30)), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		f.cx.SimulateMouseUp(gpui.NewPoint(endX+gpui.Px(40), mid+gpui.Px(30)), gpui.MouseButtonLeft, gpui.Modifiers{})
		a, h = f.selection()
		check(t, "drag anchor", a, 0)
		check(t, "drag head", h, len("alpha beta gamma"))
		f.cx.SimulateMouseMove(gpui.NewPoint(b.Left()+gpui.Px(1), mid), gpui.None[gpui.MouseButton](), gpui.Modifiers{})
		_, h = f.selection()
		check(t, "no drag after mouse up", h, len("alpha beta gamma"))

		var betaX gpui.Pixels
		f.read(func(in *TextInput, _ *host) { betaX = in.xFor(len("alpha be")) })
		at := gpui.NewPoint(betaX, mid)
		f.cx.SimulateEvent(gpui.MouseDownEvent{Position: at, Button: gpui.MouseButtonLeft, ClickCount: 2})
		f.cx.SimulateEvent(gpui.MouseUpEvent{Position: at, Button: gpui.MouseButtonLeft, ClickCount: 2})
		a, h = f.selection()
		check(t, "double-click word start", a, len("alpha "))
		check(t, "double-click word end", h, len("alpha beta"))
		f.cx.SimulateEvent(gpui.MouseDownEvent{Position: at, Button: gpui.MouseButtonLeft, ClickCount: 3})
		f.cx.SimulateEvent(gpui.MouseUpEvent{Position: at, Button: gpui.MouseButtonLeft, ClickCount: 3})
		a, h = f.selection()
		check(t, "triple-click all", h-a, len("alpha beta gamma"))
	})
}

func TestTextInput_ScrollsToKeepCaretVisible(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Style: Style{Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
			return el.W(gpui.Px(80))
		}}})
		defer f.release()
		for range 4 {
			f.cx.SimulateInput("wide text ")
		}
		var scroll, caret gpui.Pixels
		var b gpui.Bounds[gpui.Pixels]
		f.read(func(in *TextInput, _ *host) {
			scroll, b = in.scroll, in.textBounds
			caret = in.xFor(in.model.Head())
		})
		if scroll <= 0 {
			t.Fatalf("scroll = %v, want > 0", scroll)
		}
		if caret < b.Left() || caret > b.Right() {
			t.Fatalf("caret x %v outside %v", caret, b)
		}
		f.cx.SimulateKeystrokes("home")
		f.read(func(in *TextInput, _ *host) { scroll = in.scroll })
		check(t, "scroll at home", scroll, gpui.Px(0))
	})
}

func TestTextInput_IMEPreeditAndCommit(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "A", MaxRunes: 3})
		defer f.release()
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.ReplaceAndMarkTextInRange(gpui.None[gpui.Range](), "にほん", gpui.Some(gpui.Range{Start: 3, End: 3}), window, cx)
				r, ok := in.MarkedTextRange(window, cx)
				check(t, "marked", ok, true)
				check(t, "marked range", r, gpui.Range{Start: 1, End: 4})
				_, ok = in.BoundsForRange(r, in.textBounds, window, cx)
				check(t, "bounds before paint", ok, false)
			})
		})
		check(t, "preedit uncapped", f.text(t), "Aにほん")
		f.cx.SimulateKeystrokes("left")
		check(t, "arrows go to IME while composing", f.text(t), "Aにほん")
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				r, _ := in.MarkedTextRange(window, cx)
				b, ok := in.BoundsForRange(r, in.textBounds, window, cx)
				check(t, "bounds after paint", ok && b.Size.Width > 0, true)
				in.ReplaceTextInRange(gpui.None[gpui.Range](), "日本語", window, cx)
			})
		})
		check(t, "commit capped", f.text(t), "A日本")
	})
}

func TestTextInput_BlinkAndReduceMotion(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "x"})
		defer f.release()
		caret := func() bool {
			var on bool
			f.read(func(in *TextInput, _ *host) { on = in.caretOn })
			return on
		}
		check(t, "caret starts on", caret(), true)
		f.cx.Executor().AdvanceClock(BlinkInterval)
		f.cx.RunUntilParked()
		check(t, "caret blinks off", caret(), false)
		f.cx.SimulateKeystrokes("left")
		check(t, "input resets blink", caret(), true)
		f.cx.Executor().AdvanceClock(BlinkInterval)
		f.cx.RunUntilParked()
		check(t, "stays on after input", caret(), true)
		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) { cx.SetReduceMotion(true) })
		f.cx.Executor().AdvanceClock(3 * BlinkInterval)
		f.cx.RunUntilParked()
		check(t, "reduce motion solid", caret(), true)
		f.read(func(in *TextInput, _ *host) { check(t, "blink stopped", in.blinking, false) })
	})
}

type pair struct {
	a, b gpui.Entity[TextInput]
}

func (p *pair) Drop(_ *gpui.App) {
	p.a.Release()
	p.b.Release()
}

func (p *pair) Render(_ *gpui.Window, _ *gpui.Context[pair]) gpui.IntoElement {
	return gpui.NewDiv().Flex().FlexCol().Child(p.a.Clone()).Child(p.b.Clone())
}

func TestTextInput_TabStops(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[pair]) *pair {
			mk := func(opts Options) gpui.Entity[TextInput] {
				return cx.New(func(cx *gpui.Context[TextInput]) *TextInput { return New(cx, opts) })
			}
			return &pair{a: mk(Options{TabIndex: 2}), b: mk(Options{TabIndex: 1})}
		})
		defer view.Release()
		cx.RunUntilParked()
		focused := func() string {
			var s string
			cx.Update(func(window *gpui.Window, cx *gpui.App) {
				p := view.Read(cx)
				switch {
				case p.a.Read(cx).IsFocused(window):
					s = "a"
				case p.b.Read(cx).IsFocused(window):
					s = "b"
				}
			})
			return s
		}
		cx.Update(func(window *gpui.Window, cx *gpui.App) { window.FocusNext(cx) })
		cx.RunUntilParked()
		check(t, "first tab stop", focused(), "b")
		cx.Update(func(window *gpui.Window, cx *gpui.App) { window.FocusNext(cx) })
		cx.RunUntilParked()
		check(t, "second tab stop", focused(), "a")
		cx.SimulateKeystrokes("shift-tab")
		check(t, "shift-tab moves back", focused(), "b")
		cx.SimulateKeystrokes("tab")
		check(t, "tab moves forward", focused(), "a")
		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			check(t, "tab inserts nothing", view.Read(cx).a.Read(cx).Text(), "")
		})
	})
}
