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

type osProfile struct {
	name     string
	os       gpui.OperatingSystem
	wordMod  string
	docHome  string
	docEnd   string
	hasCtrlY bool
}

var osProfiles = []osProfile{
	{
		name:     "linux",
		os:       gpui.OperatingSystemLinux,
		wordMod:  "ctrl",
		docHome:  "ctrl-home",
		docEnd:   "ctrl-end",
		hasCtrlY: true,
	},
	{
		name:    "mac",
		os:      gpui.OperatingSystemMac,
		wordMod: "alt",
		docHome: "cmd-up",
		docEnd:  "cmd-down",
	},
}

func runForOSProfiles(t *testing.T, fn func(t *testing.T, tc *gpui.TestRun, p osProfile)) {
	t.Helper()
	for _, p := range osProfiles {
		t.Run(p.name, func(t *testing.T) {
			gpui.RunTest(t, func(tc *gpui.TestRun) {
				tc.Cx().SetPlatformInfo(gpui.PlatformInfo{
					Os:     p.os,
					Target: gpui.PlatformTargetNative,
				})
				fn(t, tc, p)
			})
		})
	}
}

func TestTextInput_TypingAndEditingKeys(t *testing.T) {
	runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, p osProfile) {
		f := newFixture(tc, Options{Placeholder: "Name"})
		defer f.release()
		f.cx.SimulateInput("hello world")
		check(t, "typed", f.text(t), "hello world")
		f.cx.SimulateKeystrokes(p.wordMod + "-backspace")
		check(t, p.wordMod+"-backspace", f.text(t), "hello ")
		f.cx.SimulateKeystrokes("backspace home delete")
		check(t, "home+delete", f.text(t), "ello")
		f.cx.SimulateKeystrokes("end left left x")
		check(t, "insert mid", f.text(t), "elxlo")
		f.cx.SimulateKeystrokes("home " + p.wordMod + "-delete")
		check(t, p.wordMod+"-delete", f.text(t), "")
		f.read(func(_ *TextInput, h *host) {
			if len(h.changes) == 0 || h.changes[len(h.changes)-1] != "" {
				t.Fatalf("changes = %q", h.changes)
			}
		})
	})
}

func TestTextInput_SelectionKeysAndClipboard(t *testing.T) {
	runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, p osProfile) {
		f := newFixture(tc, Options{Text: "one two three"})
		defer f.release()
		f.cx.SimulateKeystrokes("shift-left shift-left")
		a, h := f.selection()
		check(t, "anchor", a, 13)
		check(t, "head", h, 11)
		f.cx.SimulateKeystrokes(p.wordMod + "-shift-left")
		a, h = f.selection()
		check(t, "word select head", h, 8)
		check(t, "word select anchor", a, 13)
		f.cx.SimulateKeystrokes("secondary-c")
		item, ok := f.cx.ReadFromClipboard()
		text, _ := item.Text()
		check(t, "copied", ok && text == "three", true)
		f.cx.SimulateKeystrokes("secondary-x")
		check(t, "cut", f.text(t), "one two ")
		f.cx.WriteToClipboard(gpui.NewClipboardItemString("a\nb\r\nc"))
		f.cx.SimulateKeystrokes("secondary-v")
		check(t, "paste strips newlines", f.text(t), "one two abc")
		f.cx.SimulateKeystrokes("secondary-a")
		a, h = f.selection()
		check(t, "select all", h-a, len("one two abc"))
		f.cx.SimulateInput("z")
		check(t, "replace all", f.text(t), "z")
	})
}

func TestTextInput_MaxRunes(t *testing.T) {
	runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, _ osProfile) {
		f := newFixture(tc, Options{MaxRunes: 3})
		defer f.release()
		f.cx.SimulateInput("abcdef")
		check(t, "capped", f.text(t), "abc")
		f.cx.WriteToClipboard(gpui.NewClipboardItemString("XYZ"))
		f.cx.SimulateKeystrokes("backspace secondary-v")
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
		f.cx.Update(func(window *gpui.Window, _ *gpui.App) { window.ActivateWindow() })
		f.cx.RunUntilParked()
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
	runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, p osProfile) {
		f := newFixture(tc, Options{})
		defer f.release()
		f.cx.SimulateInput("abc")
		check(t, "typed", f.text(t), "abc")
		f.cx.SimulateKeystrokes("secondary-z")
		check(t, "secondary-z undoes coalesced", f.text(t), "")
		f.cx.SimulateKeystrokes("secondary-shift-z")
		check(t, "secondary-shift-z redoes", f.text(t), "abc")
		if p.hasCtrlY {
			f.cx.SimulateKeystrokes("secondary-z ctrl-y")
			check(t, "ctrl-y redoes", f.text(t), "abc")
		}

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
	runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, _ osProfile) {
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
		f.cx.SimulateKeystrokes("secondary-a secondary-c secondary-x")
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
		f.cx.SimulateKeystrokes("secondary-a secondary-c")
		item, _ = f.cx.ReadFromClipboard()
		clip, _ = item.Text()
		check(t, "copy allowed when unmasked", clip, "a👍🏽b")
	})
}

func TestTextInput_ReadOnlyAndDisabled(t *testing.T) {
	runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, _ osProfile) {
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
		f.cx.SimulateKeystrokes("backspace delete secondary-v secondary-x secondary-z")
		check(t, "readonly blocks edits", f.text(t), "hello world")

		f.cx.SimulateKeystrokes("secondary-a secondary-c")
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
	t.Run("editing", func(t *testing.T) {
		runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, p osProfile) {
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

			f.cx.SimulateKeystrokes("secondary-enter")
			f.read(func(_ *TextInput, h *host) {
				check(t, "secondary-enter submits", len(h.submits), 1)
				check(t, "submit text", h.submits[0], "line1\nx\nline3")
			})

			f.cx.SimulateKeystrokes("up")
			_, head := f.selection()
			check(t, "up moves to short line end", head, len("line1\nx"))
			f.cx.SimulateKeystrokes("up")
			_, head = f.selection()
			check(t, "up restores sticky x on line1", head, len("line1"))

			for range 8 {
				f.cx.SimulateKeystrokes(p.docEnd + " enter")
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
	})

	t.Run("soft_wrap", func(t *testing.T) {
		runForOSProfiles(t, func(t *testing.T, tc *gpui.TestRun, p osProfile) {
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
			f.cx.SimulateKeystrokes(p.docHome + " down")
			_, head := f.selection()
			var secondLineStart int
			f.read(func(in *TextInput, _ *host) { secondLineStart = in.visLines[1].dispStart })
			check(t, "down moves across soft-wrapped line", head, secondLineStart)
		})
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

func assertA11yRunTreesEqual(t *testing.T, label string, got, want a11y.TreeUpdate) {
	t.Helper()
	_, gotInput, gotByID := findInputA11yNode(t, got)
	_, wantInput, wantByID := findInputA11yNode(t, want)

	gotDir, gotHasDir := gotInput.TextDirection()
	wantDir, wantHasDir := wantInput.TextDirection()
	if gotHasDir != wantHasDir || gotDir != wantDir {
		t.Fatalf("%s: TextDirection got=(%v,%v) want=(%v,%v)", label, gotDir, gotHasDir, wantDir, wantHasDir)
	}
	gotSel, gotHasSel := gotInput.TextSelection()
	wantSel, wantHasSel := wantInput.TextSelection()
	if gotHasSel != wantHasSel || gotSel != wantSel {
		t.Fatalf("%s: TextSelection got=(%+v,%v) want=(%+v,%v)", label, gotSel, gotHasSel, wantSel, wantHasSel)
	}

	gotChildren := gotInput.Children()
	wantChildren := wantInput.Children()
	if len(gotChildren) != len(wantChildren) {
		t.Fatalf("%s: children count got=%d want=%d", label, len(gotChildren), len(wantChildren))
	}
	for i := range gotChildren {
		if gotChildren[i] != wantChildren[i] {
			t.Fatalf("%s: child[%d] id got=%v want=%v", label, i, gotChildren[i], wantChildren[i])
		}
		gn := gotByID[gotChildren[i]]
		wn := wantByID[wantChildren[i]]
		if gn == nil || wn == nil {
			t.Fatalf("%s: child[%d] missing node", label, i)
		}
		if gn.Role() != wn.Role() {
			t.Fatalf("%s: child[%d] role got=%v want=%v", label, i, gn.Role(), wn.Role())
		}
		gv, gok := gn.Value()
		wv, wok := wn.Value()
		if gok != wok || gv != wv {
			t.Fatalf("%s: child[%d] value got=(%q,%v) want=(%q,%v)", label, i, gv, gok, wv, wok)
		}
		gb, gbok := gn.Bounds()
		wb, wbok := wn.Bounds()
		if gbok != wbok || gb != wb {
			t.Fatalf("%s: child[%d] bounds got=(%+v,%v) want=(%+v,%v)", label, i, gb, gbok, wb, wbok)
		}
		if !slicesEqual(gn.CharacterLengths(), wn.CharacterLengths()) {
			t.Fatalf("%s: child[%d] CharacterLengths mismatch", label, i)
		}
		gp, gpok := gn.CharacterPositions()
		wp, wpok := wn.CharacterPositions()
		if gpok != wpok || !slicesEqual(gp, wp) {
			t.Fatalf("%s: child[%d] CharacterPositions mismatch", label, i)
		}
		gw, gwok := gn.CharacterWidths()
		ww, wwok := wn.CharacterWidths()
		if gwok != wwok || !slicesEqual(gw, ww) {
			t.Fatalf("%s: child[%d] CharacterWidths mismatch", label, i)
		}
		if !slicesEqual(gn.WordStarts(), wn.WordStarts()) {
			t.Fatalf("%s: child[%d] WordStarts got=%v want=%v", label, i, gn.WordStarts(), wn.WordStarts())
		}
		gPrev, gPrevOK := gn.PreviousOnLine()
		wPrev, wPrevOK := wn.PreviousOnLine()
		if gPrevOK != wPrevOK || gPrev != wPrev {
			t.Fatalf("%s: child[%d] PreviousOnLine got=(%v,%v) want=(%v,%v)", label, i, gPrev, gPrevOK, wPrev, wPrevOK)
		}
		gNext, gNextOK := gn.NextOnLine()
		wNext, wNextOK := wn.NextOnLine()
		if gNextOK != wNextOK || gNext != wNext {
			t.Fatalf("%s: child[%d] NextOnLine got=(%v,%v) want=(%v,%v)", label, i, gNext, gNextOK, wNext, wNextOK)
		}
	}
}

func slicesEqual[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestLineXCursor_MatchesXForIndex(t *testing.T) {
	mono := &gpui.LineLayout{
		Width: gpui.Px(100),
		Len:   10,
		Runs: []gpui.ShapedRun{
			{
				Glyphs: []gpui.ShapedGlyph{
					{Index: 0, Position: gpui.NewPoint(gpui.Px(0), 0)},
					{Index: 2, Position: gpui.NewPoint(gpui.Px(15), 0)},
					{Index: 4, Position: gpui.NewPoint(gpui.Px(32), 0)},
				},
			},
			{
				Glyphs: []gpui.ShapedGlyph{
					{Index: 4, Position: gpui.NewPoint(gpui.Px(35), 0)},
					{Index: 7, Position: gpui.NewPoint(gpui.Px(60), 0)},
					{Index: 9, Position: gpui.NewPoint(gpui.Px(85), 0)},
				},
			},
		},
	}
	cur := newLineXCursor(mono)
	check(t, "monotonic detected", cur.unordered, false)
	for idx := 0; idx <= 12; idx++ {
		check(t, "mono forward", cur.xForIndex(idx), mono.XForIndex(idx))
	}
	check(t, "mono backward", cur.xForIndex(3), mono.XForIndex(3))

	bidi := &gpui.LineLayout{
		Width: gpui.Px(90),
		Len:   8,
		Runs: []gpui.ShapedRun{
			{
				Glyphs: []gpui.ShapedGlyph{
					{Index: 0, Position: gpui.NewPoint(gpui.Px(0), 0)},
					{Index: 6, Position: gpui.NewPoint(gpui.Px(20), 0)},
					{Index: 4, Position: gpui.NewPoint(gpui.Px(40), 0)},
					{Index: 2, Position: gpui.NewPoint(gpui.Px(60), 0)},
				},
			},
		},
	}
	bidiCur := newLineXCursor(bidi)
	check(t, "bidi detected unordered", bidiCur.unordered, true)
	for idx := 0; idx <= 10; idx++ {
		check(t, "bidi exact", bidiCur.xForIndex(idx), bidi.XForIndex(idx))
	}

	nilCur := newLineXCursor(nil)
	check(t, "nil layout", nilCur.xForIndex(5), gpui.Pixels(0))
}

func TestTextInput_A11yEquivalenceAndCache(t *testing.T) {
	runCases := []struct {
		name string
		opts Options
	}{
		{
			name: "single-line",
			opts: Options{Text: "hello world gpui textinput"},
		},
		{
			name: "soft-wrapped-multiline",
			opts: Options{
				Multiline: true,
				Text:      "one two three four five six seven eight nine ten\nsecond paragraph with more wrapping words here\n",
				Style: Style{
					Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
						return el.W(gpui.Px(90)).H(gpui.Px(120))
					},
				},
			},
		},
		{
			name: "masked",
			opts: Options{Text: "a👍🏽b secret", Password: true},
		},
		{
			name: "empty",
			opts: Options{Text: ""},
		},
		{
			name: "multi-chunk",
			opts: Options{Text: strings.Repeat("word ", 140)},
		},
		{
			name: "rtl-bidi",
			opts: Options{Text: "hello שלום مرحبا world"},
		},
	}

	for _, tcCase := range runCases {
		t.Run(tcCase.name, func(t *testing.T) {
			gpui.RunTest(t, func(tc *gpui.TestRun) {
				f := newFixture(tc, tcCase.opts)
				defer f.release()
				f.cx.ActivateA11y()
				firstUpdate, ok := f.cx.LastA11yTreeUpdate()
				check(t, "first a11y update", ok, true)

				var cachedBefore []a11y.NodeEntry
				f.read(func(in *TextInput, _ *host) {
					if tcCase.opts.Text == "" {
						if in.a11yCache != nil && in.a11yCache.valid {
							t.Fatalf("empty text should not populate cache")
						}
					} else {
						if in.a11yCache == nil || !in.a11yCache.valid {
							t.Fatalf("expected valid a11yCache after first frame")
						}
						cachedBefore = in.a11yCache.nodes
					}
				})

				f.cx.Executor().AdvanceClock(BlinkInterval)
				f.cx.RunUntilParked()
				blinkUpdate, ok := f.cx.LastA11yTreeUpdate()
				check(t, "blink a11y update", ok, true)
				assertA11yRunTreesEqual(t, tcCase.name+"/blink", blinkUpdate, firstUpdate)

				if tcCase.opts.Text != "" {
					f.read(func(in *TextInput, _ *host) {
						if len(in.a11yCache.nodes) == 0 || &in.a11yCache.nodes[0] != &cachedBefore[0] {
							t.Fatalf("expected cache hit on blink frame to preserve cached node slice")
						}
					})
				}

				var snap frameSnapshot
				f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
					in := f.input(cx)
					display, dmap := buildDisplay(in.model.Text(), in.mask)
					snap = frameSnapshot{
						ok:           true,
						multiline:    in.multiline,
						rawText:      in.model.Text(),
						displayText:  display,
						dmap:         dmap,
						line:         in.line,
						wrappedLines: in.wrappedLines,
						visLines:     in.visLines,
						lineHeight:   in.lineHeight,
						bounds:       in.textBounds,
						scroll:       in.scroll,
						scrollY:      in.scrollY,
						scaleFactor:  window.ScaleFactor(),
						anchor:       in.model.Anchor(),
						head:         in.model.Head(),
					}
				})

				_, inputNode, byID := findInputA11yNode(t, blinkUpdate)
				if tcCase.opts.Text != "" && !tcCase.opts.Multiline && snap.line.LineLayout != nil {
					scale := snap.scaleFactor
					if scale <= 0 {
						scale = 1
					}
					starts := splitA11yChars(snap.displayText)
					charIdx := 0
					for _, childID := range inputNode.Children() {
						rn := byID[childID]
						pos, _ := rn.CharacterPositions()
						widths, _ := rn.CharacterWidths()
						baseX := snap.line.XForIndex(starts[charIdx])
						for i := range pos {
							ds := starts[charIdx]
							de := len(snap.displayText)
							if charIdx+1 < len(starts) {
								de = starts[charIdx+1]
							}
							x0 := snap.line.XForIndex(ds)
							x1 := snap.line.XForIndex(de)
							if x1 < x0 {
								x1 = x0
							}
							wantPos := float32(x0-baseX) * scale
							wantW := float32(x1-x0) * scale
							if pos[i] != wantPos || widths[i] != wantW {
								t.Fatalf("%s: char %d metric mismatch got=(%v,%v) want=(%v,%v)", tcCase.name, charIdx, pos[i], widths[i], wantPos, wantW)
							}
							charIdx++
						}
					}
				}
			})
		})
	}
}

func TestTextInput_A11yCacheSelectionOnlyAndEdgeCases(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "alpha beta gamma"})
		defer f.release()
		f.cx.ActivateA11y()
		firstUpdate, ok := f.cx.LastA11yTreeUpdate()
		check(t, "initial update", ok, true)
		inputID, firstNode, _ := findInputA11yNode(t, firstUpdate)
		runID := firstNode.Children()[0]

		var cachedNodes []a11y.NodeEntry
		f.read(func(in *TextInput, _ *host) {
			check(t, "cache populated", in.a11yCache != nil && in.a11yCache.valid, true)
			cachedNodes = in.a11yCache.nodes
		})

		f.cx.SimulateKeystrokes("shift-left shift-left shift-left")
		selUpdate, ok := f.cx.LastA11yTreeUpdate()
		check(t, "selection update", ok, true)
		_, selNode, _ := findInputA11yNode(t, selUpdate)
		sel, hasSel := selNode.TextSelection()
		check(t, "selection updated on cache hit", hasSel && sel.Anchor.Node == runID && sel.Anchor.CharacterIndex == 16 && sel.Focus.CharacterIndex == 13, true)
		f.read(func(in *TextInput, _ *host) {
			if len(in.a11yCache.nodes) == 0 || &in.a11yCache.nodes[0] != &cachedNodes[0] {
				t.Fatalf("expected cache hit on selection-only frame")
			}
		})

		f.cx.SimulateA11yAction(a11y.ActionRequest{
			Action:     a11y.ActionSetTextSelection,
			TargetNode: inputID,
			TargetTree: a11y.TreeIDRoot(),
			Data: a11y.ActionDataSetTextSelection(a11y.TextSelection{
				Anchor: a11y.TextPosition{Node: runID, CharacterIndex: 6},
				Focus:  a11y.TextPosition{Node: runID, CharacterIndex: 10},
			}),
		})
		a, h := f.selection()
		check(t, "a11y selection after cache hit anchor", a, 6)
		check(t, "a11y selection after cache hit head", h, 10)
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "a👍🏽b", Password: true})
		defer f.release()
		f.cx.ActivateA11y()
		f.read(func(in *TextInput, _ *host) {
			check(t, "emoji masked raw offsets", slicesEqual(in.a11yRuns[0].charRawOffsets, []int{0, 1, len("a👍🏽"), len("a👍🏽b")}), true)
		})
		f.cx.Update(func(_ *gpui.Window, cx *gpui.App) {
			f.host(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.SetText("abc", cx)
			})
		})
		f.cx.RunUntilParked()
		f.read(func(in *TextInput, _ *host) {
			check(t, "ascii masked raw offsets updated", slicesEqual(in.a11yRuns[0].charRawOffsets, []int{0, 1, 2, 3}), true)
		})
	})

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		cache := &a11yRunCache{}
		hostID := "host-a"
		var snap *frameSnapshot
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[a11yBenchHost]) *a11yBenchHost {
			return &a11yBenchHost{
				id: func() string { return hostID },
				run: func(builder *gpui.A11ySubtreeBuilder) {
					if snap != nil {
						buildA11yTextRuns(snap, builder, cache)
					}
				},
			}
		})
		defer view.Release()
		vcx.RunUntilParked()
		vcx.ActivateA11y()

		monoLayout := &gpui.LineLayout{
			Width: gpui.Px(30),
			Len:   3,
			Runs: []gpui.ShapedRun{{
				Glyphs: []gpui.ShapedGlyph{
					{Index: 0, Position: gpui.NewPoint(gpui.Px(0), 0)},
					{Index: 1, Position: gpui.NewPoint(gpui.Px(10), 0)},
					{Index: 2, Position: gpui.NewPoint(gpui.Px(20), 0)},
				},
			}},
		}
		snap = &frameSnapshot{
			ok:          true,
			rawText:     "abc",
			displayText: "abc",
			dmap:        displayMap{rawLen: 3, dispLen: 3},
			line:        gpui.ShapedLine{LineLayout: monoLayout, Text: "abc"},
			lineHeight:  gpui.Px(16),
			bounds:      gpui.NewBounds(gpui.NewPoint(gpui.Px(0), gpui.Px(0)), gpui.NewSize(gpui.Px(100), gpui.Px(20))),
			scaleFactor: 1,
		}
		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Refresh()
			cx.RefreshWindows()
		})
		check(t, "cache valid on host-a", cache.valid, true)
		firstID := cache.key.firstID

		hostID = "host-b"
		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Refresh()
			cx.RefreshWindows()
		})
		check(t, "cache valid on host-b", cache.valid, true)
		if cache.key.firstID == firstID {
			t.Fatalf("expected firstID to change when parent ID changed")
		}

		snap = &frameSnapshot{
			ok:           true,
			multiline:    true,
			rawText:      "abc",
			displayText:  "abc",
			dmap:         displayMap{rawLen: 3, dispLen: 3},
			wrappedLines: []gpui.WrappedLine{{WrappedLineLayout: &gpui.WrappedLineLayout{UnwrappedLayout: nil}}},
			visLines:     []visualLine{{paraIdx: 0, dispStart: 0, dispEnd: 3, localStart: 0, localEnd: 3}},
			lineHeight:   gpui.Px(16),
			bounds:       gpui.NewBounds(gpui.NewPoint(gpui.Px(0), gpui.Px(0)), gpui.NewSize(gpui.Px(100), gpui.Px(20))),
			scaleFactor:  1,
		}
		vcx.Update(func(window *gpui.Window, cx *gpui.App) {
			window.Refresh()
			cx.RefreshWindows()
		})
		check(t, "nil UnwrappedLayout invalidates cache", cache.valid, false)
	})
}

type a11yBenchHost struct {
	id  func() string
	run func(builder *gpui.A11ySubtreeBuilder)
}

func (h *a11yBenchHost) Render(_ *gpui.Window, _ *gpui.Context[a11yBenchHost]) gpui.IntoElement {
	elemID := "bench-a11y-host"
	if h.id != nil {
		elemID = h.id()
	}
	return gpui.NewDiv().
		ID(gpui.NewElementID(elemID)).
		Role(a11y.RoleTextInput).
		SizeFull().
		A11ySyntheticChildren(func(builder *gpui.A11ySubtreeBuilder) {
			if h.run != nil {
				h.run(builder)
			}
		})
}

func makeBenchText(n int) string {
	const word = "alpha beta gamma delta epsilon zeta eta theta "
	var b strings.Builder
	b.Grow(n)
	for b.Len() < n {
		rem := n - b.Len()
		if rem >= len(word) {
			b.WriteString(word)
		} else {
			b.WriteString(word[:rem])
		}
	}
	return b.String()
}

func captureFrameSnapshot(b *testing.B, opts Options) (*gpui.TestAppContext, *gpui.VisualTestContext, gpui.Entity[host], *frameSnapshot) {
	b.Helper()
	dispatcher := gpui.NewTestDispatcher(0)
	tcx := gpui.TestAppContextBuild(dispatcher, gpui.None[string]())
	view, vcx := tcx.AddWindowView(func(_ *gpui.Window, cx *gpui.Context[host]) *host {
		input := cx.New(func(cx *gpui.Context[TextInput]) *TextInput { return New(cx, opts) })
		return &host{input: input}
	})
	vcx.Update(func(window *gpui.Window, cx *gpui.App) {
		view.Read(cx).input.Read(cx).Focus(window, cx)
	})
	vcx.RunUntilParked()
	vcx.ActivateA11y()

	var snap frameSnapshot
	vcx.Update(func(window *gpui.Window, cx *gpui.App) {
		in := view.Read(cx).input.Read(cx)
		display, dmap := buildDisplay(in.model.Text(), in.mask)
		snap = frameSnapshot{
			ok:           true,
			multiline:    in.multiline,
			rawText:      in.model.Text(),
			displayText:  display,
			dmap:         dmap,
			line:         in.line,
			wrappedLines: in.wrappedLines,
			visLines:     in.visLines,
			lineHeight:   in.lineHeight,
			bounds:       in.textBounds,
			scroll:       in.scroll,
			scrollY:      in.scrollY,
			contentW:     in.contentW,
			contentH:     in.contentH,
			scaleFactor:  window.ScaleFactor(),
			anchor:       in.model.Anchor(),
			head:         in.model.Head(),
		}
	})
	return tcx, vcx, view, &snap
}

func BenchmarkBuildA11yTextRuns(b *testing.B) {
	cases := []struct {
		name      string
		chars     int
		multiline bool
	}{
		{name: "SingleLine_4000", chars: 4000, multiline: false},
		{name: "SingleLine_16000", chars: 16000, multiline: false},
		{name: "MultilineWrapped_4000", chars: 4000, multiline: true},
		{name: "MultilineWrapped_16000", chars: 16000, multiline: true},
	}

	for _, tc := range cases {
		for _, cached := range []bool{false, true} {
			mode := "Cold"
			if cached {
				mode = "Cached"
			}
			b.Run(tc.name+"/"+mode, func(b *testing.B) {
				opts := Options{
					Text:      makeBenchText(tc.chars),
					Multiline: tc.multiline,
				}
				if tc.multiline {
					opts.Style = Style{
						Container: func(el *gpui.Stateful[*gpui.Div], _ State) *gpui.Stateful[*gpui.Div] {
							return el.W(gpui.Px(320)).H(gpui.Px(200))
						},
					}
				}
				tcx, _, view, snap := captureFrameSnapshot(b, opts)
				benchView, benchVCX := tcx.AddWindowView(func(_ *gpui.Window, _ *gpui.Context[a11yBenchHost]) *a11yBenchHost {
					return &a11yBenchHost{}
				})
				benchVCX.RunUntilParked()
				benchVCX.ActivateA11y()
				defer func() {
					benchView.Release()
					view.Release()
					tcx.Update(func(cx *gpui.App) { cx.Quit() })
					tcx.RunUntilParked()
				}()

				var cache *a11yRunCache
				if cached {
					cache = &a11yRunCache{}
				}
				benchVCX.Update(func(_ *gpui.Window, cx *gpui.App) {
					benchView.Update(cx, func(h *a11yBenchHost, _ *gpui.Context[a11yBenchHost]) {
						h.run = func(builder *gpui.A11ySubtreeBuilder) {
							buildA11yTextRuns(snap, builder, cache)
						}
					})
				})
				if cached {
					benchVCX.Update(func(window *gpui.Window, cx *gpui.App) {
						window.Refresh()
						cx.RefreshWindows()
					})
				}
				b.ResetTimer()
				for range b.N {
					benchVCX.Update(func(window *gpui.Window, cx *gpui.App) {
						window.Refresh()
						cx.RefreshWindows()
					})
				}
				b.StopTimer()
			})
		}
	}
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

func TestTextInput_BlinkStopsWhenWindowInactive(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		f := newFixture(tc, Options{Text: "hello"})
		defer f.release()
		f.cx.Update(func(window *gpui.Window, _ *gpui.App) { window.ActivateWindow() })
		f.cx.RunUntilParked()
		caret := func() bool {
			var on bool
			f.read(func(in *TextInput, _ *host) { on = in.caretOn })
			return on
		}
		blinking := func() bool {
			var b bool
			f.read(func(in *TextInput, _ *host) { b = in.blinking })
			return b
		}
		check(t, "starts blinking", blinking(), true)
		f.cx.DeactivateWindow()
		f.cx.Executor().AdvanceClock(BlinkInterval)
		f.cx.RunUntilParked()
		check(t, "stops blinking when inactive", blinking(), false)
		check(t, "caret stays on when inactive", caret(), true)
		f.cx.Executor().AdvanceClock(3 * BlinkInterval)
		f.cx.RunUntilParked()
		check(t, "remains stopped when inactive", blinking(), false)
		check(t, "caret remains on when inactive", caret(), true)
	})
}

func TestTextInput_FocusVisibleAndPasteFallback(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		var lastState State
		f := newFixture(tc, Options{
			Text: "hi",
			Style: Style{
				Container: func(el *gpui.Stateful[*gpui.Div], st State) *gpui.Stateful[*gpui.Div] {
					lastState = st
					return el
				},
			},
		})
		defer f.release()

		f.cx.SimulateClick(gpui.NewPoint(gpui.Px(20), gpui.Px(12)), gpui.Modifiers{})
		f.cx.RunUntilParked()
		check(t, "mouse focus sets Focused", lastState.Focused, true)
		check(t, "mouse focus keeps FocusVisible false", lastState.FocusVisible, false)

		f.cx.SimulateKeystrokes("left")
		f.cx.RunUntilParked()
		check(t, "keyboard input sets FocusVisible true", lastState.FocusVisible, true)

		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			f.view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				in.Paste(gpui.NewClipboardItemString(" world"), window, cx)
			})
		})
		f.cx.RunUntilParked()
		check(t, "EntityInputHandler.Paste inserts text", f.text(t), "h worldi")

		var handled bool
		f.cx.Update(func(window *gpui.Window, cx *gpui.App) {
			f.view.Read(cx).input.Update(cx, func(in *TextInput, cx *gpui.Context[TextInput]) {
				handled = in.handleKey(&gpui.KeyDownEvent{
					Keystroke: gpui.Keystroke{
						Key:       "v",
						Modifiers: gpui.Modifiers{Control: true},
					},
				}, window, cx)
			})
		})
		check(t, "empty clipboard Ctrl+V does not consume key", handled, false)
	})
}
