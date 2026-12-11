package textinput

import (
	"math"
	"strings"
	"testing"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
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

func findInputA11yNode(t *testing.T, update a11y.TreeUpdate) (a11y.NodeID, *a11y.Node, map[a11y.NodeID]*a11y.Node) {
	t.Helper()
	byID := make(map[a11y.NodeID]*a11y.Node, len(update.Nodes))
	var targetID a11y.NodeID
	var target *a11y.Node
	for i := range update.Nodes {
		node := update.Nodes[i].Node
		byID[update.Nodes[i].ID] = &node
		switch node.Role() {
		case a11y.RoleTextInput, a11y.RoleMultilineTextInput, a11y.RolePasswordInput:
			targetID = update.Nodes[i].ID
			target = &node
		}
	}
	if target == nil {
		t.Fatalf("no text input a11y node in update (%d nodes)", len(update.Nodes))
	}
	return targetID, target, byID
}

func TestTextInput_UndoRedoShortcutsAndMethods(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{})
		defer f.release()
		f.cx.SimulateInput("abc")
		check(t, "typed", f.text(t), "abc")
		f.cx.SimulateKeystrokes("ctrl-z")
		check(t, "ctrl-z undoes coalesced", f.text(t), "")
		f.cx.SimulateKeystrokes("ctrl-shift-z")
		check(t, "ctrl-shift-z redoes", f.text(t), "abc")
		f.cx.SimulateKeystrokes("ctrl-z ctrl-y")
		check(t, "ctrl-y redoes", f.text(t), "abc")

		var canUndo, canRedo, undone, redone bool
		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				canUndo = in.CanUndo()
				undone = in.Undo(cx)
				canRedo = in.CanRedo()
				redone = in.Redo(cx)
			})
		})
		f.cx.RunUntilParked()
		check(t, "canUndo", canUndo, true)
		check(t, "undone", undone, true)
		check(t, "canRedo", canRedo, true)
		check(t, "redone", redone, true)
		check(t, "final text", f.text(t), "abc")
	})
}

func TestTextInput_PasswordMasking(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		var sawMasked bool
		f := newFixture(tc, Options{
			Text:     "a👍🏽b",
			Password: true,
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], state State) *gpui.Stateful[*gpui.Div] {
					sawMasked = state.Masked
					return el
				},
			},
		})
		defer f.release()
		check(t, "state masked", sawMasked, true)
		f.read(func(in *TextInput, _ *host) { check(t, "is masked", in.IsMasked(), true) })

		f.cx.WriteToClipboard(gpui.NewClipboardItemString("keep"))
		f.cx.SimulateKeystrokes("ctrl-a ctrl-c ctrl-x")
		check(t, "cut blocked", f.text(t), "a👍🏽b")
		item, ok := f.cx.ReadFromClipboard()
		clip, _ := item.Text()
		check(t, "copy blocked", ok && clip == "keep", true)

		var midX gpui.Pixels
		var midY gpui.Pixels
		var rangeBounds gpui.Bounds[gpui.Pixels]
		var boundsOK bool
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				midX = in.xFor(len("a👍🏽"))
				midY = in.textBounds.Top() + in.textBounds.Size.Height/2
				rangeBounds, boundsOK = in.BoundsForRange(gpui.Range{Start: 1, End: 5}, in.textBounds, window, cx)
			})
		})
		check(t, "bounds for emoji in masked", boundsOK && rangeBounds.Size.Width > 0, true)
		f.cx.SimulateClick(gpui.NewPoint(midX, midY), gpui.Modifiers{})
		_, head := f.selection()
		check(t, "click maps masked to raw grapheme", head, len("a👍🏽"))

		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		check(t, "a11y update", ok, true)
		_, node, byID := findInputA11yNode(t, update)
		check(t, "password role", node.Role(), a11y.RolePasswordInput)
		val, _ := node.Value()
		check(t, "aria value redacted", val, "•••")
		check(t, "run count", len(node.Children()), 1)
		runVal, _ := byID[node.Children()[0]].Value()
		check(t, "run text redacted", runVal, "•••")

		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetMask('*', cx)
			})
		})
		f.cx.RunUntilParked()
		update, _ = f.cx.LastA11yTreeUpdate()
		_, node, _ = findInputA11yNode(t, update)
		val, _ = node.Value()
		check(t, "custom mask", val, "***")

		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetPassword(false, cx)
			})
		})
		f.cx.RunUntilParked()
		f.read(func(in *TextInput, _ *host) { check(t, "unmasked", in.IsMasked(), false) })
		f.cx.SimulateKeystrokes("ctrl-a ctrl-c")
		item, _ = f.cx.ReadFromClipboard()
		clip, _ = item.Text()
		check(t, "copy allowed when unmasked", clip, "a👍🏽b")
	})
}

func TestTextInput_ReadOnlyAndDisabled(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		var sawRO bool
		f := newFixture(tc, Options{
			Text:     "hello world",
			ReadOnly: true,
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], state State) *gpui.Stateful[*gpui.Div] {
					sawRO = state.ReadOnly
					return el
				},
			},
		})
		defer f.release()
		check(t, "state readonly", sawRO, true)
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				check(t, "ReadOnly getter", in.ReadOnly(), true)
				check(t, "focused when readonly", in.IsFocused(window), true)
				check(t, "accepts text input false", in.AcceptsTextInput(window, cx), false)
			})
		})
		f.cx.WriteToClipboard(gpui.NewClipboardItemString("PASTE"))
		f.cx.SimulateInput("XYZ")
		f.cx.SimulateKeystrokes("backspace delete ctrl-v ctrl-x ctrl-z")
		check(t, "readonly blocks edits", f.text(t), "hello world")

		f.cx.SimulateKeystrokes("ctrl-a ctrl-c")
		item, _ := f.cx.ReadFromClipboard()
		clip, _ := item.Text()
		check(t, "readonly allows select+copy", clip, "hello world")

		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		check(t, "a11y update", ok, true)
		nodeID, node, _ := findInputA11yNode(t, update)
		check(t, "aria readonly", node.IsReadOnly(), true)
		check(t, "no setValue action", node.SupportsAction(a11y.ActionSetValue), false)
		check(t, "no replaceSelectedText action", node.SupportsAction(a11y.ActionReplaceSelectedText), false)
		check(t, "allows setTextSelection", node.SupportsAction(a11y.ActionSetTextSelection), true)

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetValue,
			TargetNode: nodeID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataValue("hacked"),
		})
		check(t, "readonly blocks a11y setValue", f.text(t), "hello world")

		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetReadOnly(false, cx)
			})
		})
		f.cx.RunUntilParked()
		f.cx.SimulateInput("!")
		check(t, "editable after SetReadOnly(false)", f.text(t), "!")
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		var sawDisabled bool
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[pair]) *pair {
			mk := func(opts Options) gpui.Entity[TextInput] {
				return cx.New(func(cx *gpui.Context[TextInput]) *TextInput { return New(cx, opts) })
			}
			return &pair{
				a: mk(Options{
					Text:     "locked",
					Disabled: true,
					Style: Style{
						Container: func(el *gpui.Stateful[*gpui.Div], state State) *gpui.Stateful[*gpui.Div] {
							sawDisabled = state.Disabled
							return el
						},
					},
				}),
				b: mk(Options{Text: "enabled"}),
			}
		})
		defer view.Release()
		cx.RunUntilParked()
		check(t, "state disabled", sawDisabled, true)
		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			p := view.Read(cx)
			p.a.Read(cx).Focus(window, cx)
			check(t, "disabled refuses focus", p.a.Read(cx).IsFocused(window), false)
			check(t, "disabled not blinking", p.a.Read(cx).blinking, false)
			window.FocusNext(cx)
		})
		cx.RunUntilParked()
		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			p := view.Read(cx)
			check(t, "tab skips disabled", p.b.Read(cx).IsFocused(window), true)
			check(t, "disabled still unfocused", p.a.Read(cx).IsFocused(window), false)
		})
		var disabledBounds gpui.Bounds[gpui.Pixels]
		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			disabledBounds = view.Read(cx).a.Read(cx).textBounds
		})
		cx.SimulateClick(disabledBounds.Center(), gpui.Modifiers{})
		cx.SimulateInput("nope")
		cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			check(t, "disabled ignores click and typing", view.Read(cx).a.Read(cx).Text(), "locked")
		})
		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		check(t, "a11y update", ok, true)
		foundDisabled := false
		for _, entry := range update.Nodes {
			if entry.Node.Role() == a11y.RoleTextInput && entry.Node.IsDisabled() {
				foundDisabled = true
			}
		}
		check(t, "aria disabled set", foundDisabled, true)
	})
}

func TestTextInput_DoubleClickWordDragAndTripleClickLineDrag(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "alpha beta gamma"})
		defer f.release()
		b := f.textBounds()
		mid := b.Top() + b.Size.Height/2
		var alphaX, betaX, gammaX gpui.Pixels
		f.read(func(in *TextInput, _ *host) {
			alphaX = in.xFor(len("al"))
			betaX = in.xFor(len("alpha be"))
			gammaX = in.xFor(len("alpha beta ga"))
		})
		f.cx.SimulateEvent(gpui.MouseDownEvent{Position: gpui.NewPoint(betaX, mid), Button: gpui.MouseButtonLeft, ClickCount: 2})
		a, h := f.selection()
		check(t, "dblclick anchor", a, len("alpha "))
		check(t, "dblclick head", h, len("alpha beta"))

		f.cx.SimulateMouseMove(gpui.NewPoint(gammaX, mid), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		a, h = f.selection()
		check(t, "word drag forward anchor", a, len("alpha "))
		check(t, "word drag forward head", h, len("alpha beta gamma"))

		f.cx.SimulateMouseMove(gpui.NewPoint(alphaX, mid), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		a, h = f.selection()
		check(t, "word drag backward anchor", a, len("alpha beta"))
		check(t, "word drag backward head", h, 0)

		f.cx.SimulateMouseMove(gpui.NewPoint(betaX, mid), gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		a, h = f.selection()
		check(t, "word drag back to anchor", a, len("alpha "))
		check(t, "word drag back to anchor end", h, len("alpha beta"))
		f.cx.SimulateMouseUp(gpui.NewPoint(betaX, mid), gpui.MouseButtonLeft, gpui.Modifiers{})
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		text := "first line\nsecond line\nthird line"
		f := newFixture(tc, Options{Text: text, Multiline: true})
		defer f.release()
		var p1, p2, p3 gpui.Point[gpui.Pixels]
		f.read(func(in *TextInput, _ *host) {
			half := in.lineHeight / 2
			p1 = in.pointFor(len("fir"))
			p1.Y += half
			p2 = in.pointFor(len("first line\nsec"))
			p2.Y += half
			p3 = in.pointFor(len("first line\nsecond line\nthi"))
			p3.Y += half
		})
		f.cx.SimulateEvent(gpui.MouseDownEvent{Position: p2, Button: gpui.MouseButtonLeft, ClickCount: 3})
		a, h := f.selection()
		check(t, "triple click line2 start", a, len("first line\n"))
		check(t, "triple click line2 end", h, len("first line\nsecond line"))

		f.cx.SimulateMouseMove(p3, gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		a, h = f.selection()
		check(t, "line drag down start", a, len("first line\n"))
		check(t, "line drag down end", h, len(text))

		f.cx.SimulateMouseMove(p1, gpui.Some(gpui.MouseButtonLeft), gpui.Modifiers{})
		a, h = f.selection()
		check(t, "line drag up anchor", a, len("first line\nsecond line"))
		check(t, "line drag up head", h, 0)
		f.cx.SimulateMouseUp(p1, gpui.MouseButtonLeft, gpui.Modifiers{})
	})
}

func TestTextInput_MultilineEditingWrappingAndScrolling(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{
			Multiline: true,
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(120)).H(gpui.Px(44))
				},
			},
		})
		defer f.release()

		f.cx.SimulateInput("line1")
		f.cx.SimulateKeystrokes("enter")
		f.cx.SimulateInput("x")
		f.cx.SimulateKeystrokes("enter")
		f.cx.SimulateInput("line3")
		check(t, "multiline enter inserts newline", f.text(t), "line1\nx\nline3")
		f.read(func(_ *TextInput, h *host) { check(t, "no submit on enter", len(h.submits), 0) })

		f.cx.SimulateKeystrokes("ctrl-enter")
		f.read(func(_ *TextInput, h *host) {
			check(t, "ctrl-enter submits", len(h.submits), 1)
			check(t, "submit text", h.submits[0], "line1\nx\nline3")
		})

		f.cx.SimulateKeystrokes("up")
		_, head := f.selection()
		check(t, "up moves to short line end", head, len("line1\nx"))
		f.cx.SimulateKeystrokes("up")
		_, head = f.selection()
		check(t, "up restores sticky x on line1", head, len("line1"))

		for range 8 {
			f.cx.SimulateKeystrokes("ctrl-end enter")
			f.cx.SimulateInput("more text")
		}
		var scrolledY gpui.Pixels
		var bounds gpui.Bounds[gpui.Pixels]
		f.read(func(in *TextInput, _ *host) {
			scrolledY = in.scrollY
			bounds = in.textBounds
		})
		if scrolledY <= 0 {
			t.Fatalf("scrollY = %v, want > 0", scrolledY)
		}

		f.cx.SimulateEvent(gpui.ScrollEvent{
			Position: bounds.Center(),
			Delta:    gpui.ScrollDeltaPixels(gpui.NewPoint(gpui.Px(0), gpui.Px(200))),
		})
		var afterWheel gpui.Pixels
		f.read(func(in *TextInput, _ *host) { afterWheel = in.scrollY })
		if afterWheel >= scrolledY {
			t.Fatalf("wheel scroll up did not decrease scrollY: before=%v after=%v", scrolledY, afterWheel)
		}

		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		check(t, "a11y update", ok, true)
		_, node, _ := findInputA11yNode(t, update)
		check(t, "multiline role", node.Role(), a11y.RoleMultilineTextInput)
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{
			Multiline: true,
			Text:      "one two three four five six seven eight",
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(70))
				},
			},
		})
		defer f.release()
		var numVis int
		f.read(func(in *TextInput, _ *host) { numVis = len(in.visLines) })
		if numVis < 2 {
			t.Fatalf("expected soft wrapping into >= 2 visual lines, got %d", numVis)
		}
		f.cx.SimulateKeystrokes("ctrl-home down")
		_, head := f.selection()
		var secondLineStart int
		f.read(func(in *TextInput, _ *host) { secondLineStart = in.visLines[1].dispStart })
		check(t, "down moves across soft-wrapped line", head, secondLineStart)
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{
			Multiline:  true,
			NoSoftWrap: true,
			Text:       "a very long unwrapped line that extends well past the narrow container width",
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
					return el.W(gpui.Px(80)).H(gpui.Px(44))
				},
			},
		})
		defer f.release()
		var numVis int
		var scrollX gpui.Pixels
		f.read(func(in *TextInput, _ *host) {
			numVis = len(in.visLines)
			scrollX = in.scroll
		})
		check(t, "noSoftWrap keeps 1 visual line", numVis, 1)
		if scrollX <= 0 {
			t.Fatalf("noSoftWrap scrollX = %v, want > 0", scrollX)
		}
	})
}

func TestTextInput_A11yTextRunsSelectionAndActions(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: ""})
		defer f.release()
		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		check(t, "empty a11y update", ok, true)
		_, node, byID := findInputA11yNode(t, update)
		dir, hasDir := node.TextDirection()
		check(t, "text direction", hasDir && dir == a11y.TextDirectionLeftToRight, true)
		check(t, "empty has 1 run", len(node.Children()), 1)
		run0 := byID[node.Children()[0]]
		check(t, "run0 role", run0.Role(), a11y.RoleTextRun)
		v0, _ := run0.Value()
		check(t, "run0 empty value", v0, "")
		sel, hasSel := node.TextSelection()
		check(t, "empty selection", hasSel && sel.Anchor.Node == node.Children()[0] && sel.Anchor.CharacterIndex == 0, true)

		f.cx.SimulateInput("hello world")
		update, _ = f.cx.LastA11yTreeUpdate()
		inputID, node, byID := findInputA11yNode(t, update)
		check(t, "hello run count", len(node.Children()), 1)
		runID := node.Children()[0]
		run := byID[runID]
		rv, _ := run.Value()
		check(t, "run value", rv, "hello world")
		check(t, "char lengths", len(run.CharacterLengths()), len("hello world"))
		positions, hasPos := run.CharacterPositions()
		widths, hasW := run.CharacterWidths()
		check(t, "positions len", hasPos && len(positions) == len("hello world"), true)
		check(t, "widths len", hasW && len(widths) == len("hello world"), true)
		runBounds, hasRunBounds := run.Bounds()
		var logicalBounds gpui.Bounds[gpui.Pixels]
		f.read(func(in *TextInput, _ *host) { logicalBounds = in.textBounds })
		check(t, "run bounds scaled", hasRunBounds && runBounds.X0 == float64(float32(logicalBounds.Left())*2.0) && runBounds.X1 > runBounds.X0, true)
		ws := run.WordStarts()
		check(t, "word starts", len(ws) == 2 && ws[0] == 0 && ws[1] == 6, true)
		sel, hasSel = node.TextSelection()
		check(t, "caret at end", hasSel && sel.Focus.Node == runID && sel.Focus.CharacterIndex == len("hello world"), true)

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetTextSelection,
			TargetNode: inputID,
			TargetTree: a11y.TreeIDRoot(),
			Data: a11y.ActionDataSetTextSelection(a11y.TextSelection{
				Anchor: a11y.TextPosition{Node: runID, CharacterIndex: 6},
				Focus:  a11y.TextPosition{Node: runID, CharacterIndex: 11},
			}),
		})
		a, h := f.selection()
		check(t, "a11y select anchor", a, 6)
		check(t, "a11y select focus", h, 11)

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionReplaceSelectedText,
			TargetNode: inputID,
			TargetTree: a11y.TreeIDRoot(),
			Data:       a11y.ActionDataValue("gpui"),
		})
		check(t, "a11y replace selected text", f.text(t), "hello gpui")
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		longText := strings.Repeat("a", 300)
		f := newFixture(tc, Options{Text: longText})
		defer f.release()
		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		check(t, "long a11y update", ok, true)
		inputID, node, byID := findInputA11yNode(t, update)
		children := node.Children()
		check(t, "chunked into 2 runs", len(children), 2)
		r0, r1 := byID[children[0]], byID[children[1]]
		check(t, "chunk0 len", len(r0.CharacterLengths()), maxA11yRunChars)
		check(t, "chunk1 len", len(r1.CharacterLengths()), 300-maxA11yRunChars)
		nextID, hasNext := r0.NextOnLine()
		prevID, hasPrev := r1.PreviousOnLine()
		check(t, "chunk0 nextOnLine", hasNext && nextID == children[1], true)
		check(t, "chunk1 prevOnLine", hasPrev && prevID == children[0], true)

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetTextSelection,
			TargetNode: inputID,
			TargetTree: a11y.TreeIDRoot(),
			Data: a11y.ActionDataSetTextSelection(a11y.TextSelection{
				Anchor: a11y.TextPosition{Node: children[0], CharacterIndex: 10},
				Focus:  a11y.TextPosition{Node: children[1], CharacterIndex: 5},
			}),
		})
		a, h := f.selection()
		check(t, "cross-chunk anchor", a, 10)
		check(t, "cross-chunk focus", h, maxA11yRunChars+5)
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "one\n\ntwo\n", Multiline: true})
		defer f.release()
		f.cx.ActivateA11y()
		update, ok := f.cx.LastA11yTreeUpdate()
		check(t, "multiline a11y update", ok, true)
		_, node, byID := findInputA11yNode(t, update)
		children := node.Children()
		check(t, "4 visual runs", len(children), 4)
		wants := []string{"one\n", "\n", "two\n", ""}
		for i, want := range wants {
			got, _ := byID[children[i]].Value()
			check(t, "line run value", got, want)
		}
		sel, hasSel := node.TextSelection()
		check(t, "caret on trailing empty line", hasSel && sel.Focus.Node == children[3] && sel.Focus.CharacterIndex == 0, true)
	})
}

type transformedHost struct {
	input gpui.Entity[TextInput]
}

func (h *transformedHost) Drop(_ *gpui.App) {
	h.input.Release()
}

func (h *transformedHost) Render(_ *gpui.Window, _ *gpui.Context[transformedHost]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Child(
			gpui.NewDiv().
				Absolute().
				Left(gpui.Px(20)).
				Top(gpui.Px(30)).
				W(gpui.Px(200)).
				H(gpui.Px(40)).
				TransformOrigin(0, 0).
				ScaleXY(2, 1.5).
				Translate(gpui.Px(40), gpui.Px(25)).
				Child(h.input.Clone()),
		)
}

func TestTextInput_A11yTransformedContainerTextRuns(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, cx := tc.Cx().AddWindowView(func(_ *gpui.Window, cx *gpui.Context[transformedHost]) *transformedHost {
			input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput {
				return New(cx, Options{Text: "hello world"})
			})
			return &transformedHost{input: input}
		})
		defer view.Release()

		cx.ActivateA11y()
		update, ok := cx.LastA11yTreeUpdate()
		check(t, "transformed a11y update", ok, true)
		_, inputNode, byID := findInputA11yNode(t, update)
		check(t, "transformed run count", len(inputNode.Children()), 1)
		run := byID[inputNode.Children()[0]]

		var logicalBounds gpui.Bounds[gpui.Pixels]
		var line gpui.ShapedLine
		var lineHeight gpui.Pixels
		var scale float32
		cx.Update(func(window *gpui.Window, cx *gpui.App) {
			in := view.Read(cx).input.Read(cx)
			logicalBounds = in.textBounds
			line = in.line
			lineHeight = in.lineHeight
			scale = window.ScaleFactor()
		})

		mapX := func(x gpui.Pixels) float64 { return float64((float32(x)*2 + 20) * scale) }
		mapY := func(y gpui.Pixels) float64 { return float64((float32(y)*1.5 + 10) * scale) }

		runBounds, hasBounds := run.Bounds()
		check(t, "run has bounds", hasBounds, true)
		wantX0 := mapX(logicalBounds.Left())
		wantY0 := mapY(logicalBounds.Top())
		wantX1 := mapX(logicalBounds.Left() + line.Width())
		wantY1 := mapY(logicalBounds.Top() + lineHeight)
		near := func(a, b float64) bool { return math.Abs(a-b) < 0.05 }
		if !near(runBounds.X0, wantX0) || !near(runBounds.Y0, wantY0) || !near(runBounds.X1, wantX1) || !near(runBounds.Y1, wantY1) {
			t.Fatalf("transformed run bounds = %+v, want {%v %v %v %v}", runBounds, wantX0, wantY0, wantX1, wantY1)
		}

		positions, hasPos := run.CharacterPositions()
		widths, hasW := run.CharacterWidths()
		check(t, "has positions and widths", hasPos && hasW && len(positions) == len("hello world") && len(widths) == len("hello world"), true)
		for i := range len("hello world") {
			wantPos := float32(line.XForIndex(i)) * scale * 2
			wantWidth := float32(line.XForIndex(i+1)-line.XForIndex(i)) * scale * 2
			if math.Abs(float64(positions[i]-wantPos)) > 0.05 {
				t.Fatalf("char %d position = %v, want %v", i, positions[i], wantPos)
			}
			if math.Abs(float64(widths[i]-wantWidth)) > 0.05 {
				t.Fatalf("char %d width = %v, want %v", i, widths[i], wantWidth)
			}
		}
	})
}
