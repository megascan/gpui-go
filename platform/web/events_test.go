//go:build js && wasm

package web

import (
	"syscall/js"
	"testing"

	"github.com/megascan/gpui-go"
)

func TestEvents_BrowserPointerIDReuseGetsANewTouchID(t *testing.T) {
	var touchIDs touchIDs
	first, ok := touchIDs.start(7)
	if !ok {
		t.Fatal("first touch id")
	}
	concurrent, ok := touchIDs.start(8)
	if !ok {
		t.Fatal("concurrent touch id")
	}

	if first == concurrent {
		t.Fatalf("first %v == concurrent %v", first, concurrent)
	}
	if id, ok := touchIDs.activeID(7); !ok || id != first {
		t.Fatalf("active(7) = %v, %v", id, ok)
	}
	if id, ok := touchIDs.end(7); !ok || id != first {
		t.Fatalf("end(7) = %v, %v", id, ok)
	}
	if _, ok := touchIDs.activeID(7); ok {
		t.Fatal("active(7) after end")
	}

	reused, ok := touchIDs.start(7)
	if !ok {
		t.Fatal("reused pointer touch id")
	}
	if reused == first || reused == concurrent {
		t.Fatalf("reused %v collides", reused)
	}
}

func TestEvents_ShiftIsDroppedOnlyFromSymbolKeys(t *testing.T) {
	shift := gpui.ModifiersShift()
	for _, c := range []struct {
		key       string
		modifiers gpui.Modifiers
		want      gpui.Modifiers
	}{
		{"!", shift, gpui.ModifiersNone()},
		{"?", shift, gpui.ModifiersNone()},
		{"a", shift, shift},
		{"tab", shift, shift},
		{"!", gpui.ModifiersControlShift(), gpui.ModifiersControl()},
	} {
		if got := keystrokeModifiers(c.key, c.modifiers); got != c.want {
			t.Errorf("keystrokeModifiers(%q, %+v) = %+v, want %+v", c.key, c.modifiers, got, c.want)
		}
	}
}

func TestEvents_DiffImeEditAnchorsSuffixAtCaret(t *testing.T) {
	edit := diffImeEdit("pact", "pactor pact", gpui.Some[uint32](7), [2]uint32{0, 0})
	if edit.insertedText != "pactor " || edit.removedBeforeSelection != 0 || edit.removedAfterSelection != 0 {
		t.Fatalf("anchored: %+v", edit)
	}
	edit = diffImeEdit("helo wrld", "helo world", gpui.None[uint32](), [2]uint32{9, 9})
	if edit.insertedText != "o" || edit.removedBeforeSelection != 3 || edit.removedAfterSelection != 0 {
		t.Fatalf("greedy: %+v", edit)
	}
	edit = diffImeEdit("abc", "a", gpui.Some[uint32](1), [2]uint32{3, 3})
	if edit.insertedText != "" || edit.removedBeforeSelection != 2 {
		t.Fatalf("delete: %+v", edit)
	}
}

func newFakeWebEventEnv() js.Value {
	return js.Global().Get("Function").New(`
		function makeTarget(name) {
			const listeners = [];
			return {
				name,
				listeners,
				addEventListener(type, fn, capture) {
					listeners.push({ type, fn, capture: !!capture });
				},
				removeEventListener(type, fn, capture) {
					for (let i = listeners.length - 1; i >= 0; i--) {
						if (listeners[i].type === type && listeners[i].fn === fn && listeners[i].capture === !!capture) {
							listeners.splice(i, 1);
						}
					}
				},
				dispatch(type, event) {
					for (const l of [...listeners]) {
						if (l.type === type) l.fn(event);
					}
				},
			};
		}
		const body = makeTarget("body");
		const docEl = makeTarget("html");
		const backLink = makeTarget("back");
		const afterLink = makeTarget("after");
		const canvas = makeTarget("canvas");
		canvas.setPointerCapture = () => {};
		const mirrorEl = makeTarget("imeMirror");
		mirrorEl.attrs = { inputmode: "none" };
		mirrorEl.focusCalls = 0;
		mirrorEl.blurCalls = 0;
		mirrorEl.getAttribute = k => mirrorEl.attrs[k] ?? null;
		mirrorEl.setAttribute = (k, v) => { mirrorEl.attrs[k] = v; };
		mirrorEl.compareDocumentPosition = other => {
			if (other === backLink) return 2;
			if (other === afterLink) return 4;
			return 0;
		};
		const doc = makeTarget("document");
		doc.body = body;
		doc.documentElement = docEl;
		doc.activeElement = body;
		mirrorEl.focus = () => {
			mirrorEl.focusCalls++;
			doc.activeElement = mirrorEl;
			mirrorEl.dispatch("focus", { relatedTarget: null });
		};
		mirrorEl.blur = () => {
			mirrorEl.blurCalls++;
			if (doc.activeElement === mirrorEl) {
				doc.activeElement = body;
			}
		};
		const timers = [];
		const win = makeTarget("window");
		win.document = doc;
		win.setTimeout = fn => { timers.push(fn); return timers.length; };
		return { win, doc, body, docEl, backLink, afterLink, canvas, mirrorEl, timers };
	`).Invoke()
}

func TestEvents_TabKeyDownPropagationAndMirrorFocusEntry(t *testing.T) {
	env := newFakeWebEventEnv()
	inner := &webWindowInner{
		browserWindow:         env.Get("win"),
		canvas:                env.Get("canvas"),
		imeMirror:             &imeMirror{element: env.Get("mirrorEl"), area: &fakeTextArea{}},
		mirrorNeedsEntryFocus: true,
	}

	var propagateNext bool
	var dispatched []gpui.KeyDownEvent
	inner.callbacks.input = gpui.Some(func(input gpui.PlatformInput) gpui.DispatchEventResult {
		if kd, ok := input.(gpui.KeyDownEvent); ok {
			dispatched = append(dispatched, kd)
			return gpui.DispatchEventResult{Propagate: propagateNext}
		}
		return gpui.DispatchEventResult{Propagate: true}
	})

	handles := []*EventListenerHandle{
		inner.registerKeyDown(),
		inner.registerPointerDown(),
		inner.registerMirrorFocus(),
		inner.registerMirrorBlur(),
		inner.registerDocumentKeyDown(),
		inner.registerDocumentKeyUp(),
		inner.registerDocumentPointerDown(),
	}
	defer func() {
		for _, h := range handles {
			h.Close()
		}
	}()

	makeKeyEvent := js.Global().Get("Function").New("key", "shiftKey", "target", `
		return {
			key,
			shiftKey,
			ctrlKey: false,
			altKey: false,
			metaKey: false,
			repeat: false,
			isComposing: false,
			target,
			defaultPrevented: false,
			preventDefault() { this.defaultPrevented = true; },
			getModifierState() { return false; },
		};
	`)

	propagateNext = false
	internalTab := makeKeyEvent.Invoke("Tab", false, env.Get("mirrorEl"))
	env.Get("mirrorEl").Call("dispatch", "keydown", internalTab)
	if !internalTab.Get("defaultPrevented").Bool() {
		t.Fatal("internal Tab should call preventDefault")
	}

	propagateNext = true
	boundaryTab := makeKeyEvent.Invoke("Tab", false, env.Get("mirrorEl"))
	env.Get("mirrorEl").Call("dispatch", "keydown", boundaryTab)
	if boundaryTab.Get("defaultPrevented").Bool() {
		t.Fatal("boundary Tab should not call preventDefault")
	}
	if !inner.mirrorNeedsEntryFocus {
		t.Fatal("boundary Tab should mark mirrorNeedsEntryFocus")
	}

	boundaryShiftTab := makeKeyEvent.Invoke("Tab", true, env.Get("mirrorEl"))
	env.Get("mirrorEl").Call("dispatch", "keydown", boundaryShiftTab)
	if boundaryShiftTab.Get("defaultPrevented").Bool() {
		t.Fatal("boundary Shift+Tab should not call preventDefault")
	}

	dispatched = nil
	propagateNext = false
	env.Get("doc").Call("dispatch", "keydown", makeKeyEvent.Invoke("Tab", false, env.Get("backLink")))
	focusFromBack := js.Global().Get("Object").New()
	focusFromBack.Set("relatedTarget", env.Get("backLink"))
	env.Get("mirrorEl").Call("dispatch", "focus", focusFromBack)
	if len(dispatched) != 1 || dispatched[0].Keystroke.Key != "tab" || dispatched[0].Keystroke.Modifiers.Shift {
		t.Fatalf("forward re-entry dispatched = %+v, want single unshifted tab", dispatched)
	}

	dispatched = nil
	env.Get("doc").Call("dispatch", "keydown", makeKeyEvent.Invoke("Tab", true, env.Get("afterLink")))
	focusFromAfter := js.Global().Get("Object").New()
	focusFromAfter.Set("relatedTarget", env.Get("afterLink"))
	env.Get("mirrorEl").Call("dispatch", "focus", focusFromAfter)
	if len(dispatched) != 1 || dispatched[0].Keystroke.Key != "tab" || !dispatched[0].Keystroke.Modifiers.Shift {
		t.Fatalf("backward re-entry dispatched = %+v, want single shift-tab", dispatched)
	}

	dispatched = nil
	focusWithoutKey := js.Global().Get("Object").New()
	focusWithoutKey.Set("relatedTarget", js.Null())
	env.Get("mirrorEl").Call("dispatch", "focus", focusWithoutKey)
	if len(dispatched) != 0 {
		t.Fatalf("window reactivation focus dispatched = %+v, want none", dispatched)
	}

	dispatched = nil
	pointerEvent := js.Global().Get("Function").New(`
		return {
			pointerType: "mouse",
			pointerId: 1,
			button: 0,
			offsetX: 10,
			offsetY: 10,
			ctrlKey: false,
			altKey: false,
			shiftKey: false,
			metaKey: false,
			preventDefault() {},
		};
	`).Invoke()
	env.Get("canvas").Call("dispatch", "pointerdown", pointerEvent)
	if len(dispatched) != 0 {
		t.Fatalf("pointerdown programmatic focus dispatched = %+v, want none", dispatched)
	}
	if env.Get("mirrorEl").Get("focusCalls").Int() == 0 {
		t.Fatal("pointerdown should still focus imeMirror")
	}
}

func TestEvents_HideSoftKeyboardPreservesHostElementFocus(t *testing.T) {
	env := newFakeWebEventEnv()
	inner := &webWindowInner{
		browserWindow: env.Get("win"),
		canvas:        env.Get("canvas"),
		imeMirror:     &imeMirror{element: env.Get("mirrorEl"), area: &fakeTextArea{}},
		viewport:      &WebViewport{},
		touchInput:    true,
		state:         webWindowMutableState{isActive: true},
	}
	w := &WebWindow{inner: inner}

	env.Get("doc").Set("activeElement", env.Get("backLink"))
	w.HideSoftKeyboard()
	timers := env.Get("timers")
	if timers.Length() != 1 {
		t.Fatalf("scheduled timers = %d, want 1", timers.Length())
	}
	timers.Index(0).Invoke()
	if !env.Get("doc").Get("activeElement").Equal(env.Get("backLink")) {
		t.Fatal("HideSoftKeyboard stole focus from #back")
	}
	if env.Get("mirrorEl").Get("focusCalls").Int() != 0 {
		t.Fatalf("focusCalls with host activeElement = %d, want 0", env.Get("mirrorEl").Get("focusCalls").Int())
	}

	env.Get("doc").Set("activeElement", env.Get("body"))
	w.HideSoftKeyboard()
	timers.Index(1).Invoke()
	if !env.Get("doc").Get("activeElement").Equal(env.Get("mirrorEl")) {
		t.Fatal("HideSoftKeyboard did not restore imeMirror focus when activeElement was body")
	}
}
