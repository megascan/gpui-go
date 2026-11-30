package textinput

import (
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/scheduler"
)

// BlinkInterval is how long the caret stays on or off while blinking.
const BlinkInterval = 500 * time.Millisecond

// KeyContext is the key context the input's element pushes, for host key bindings.
const KeyContext = "TextInput"

// ChangedEvent is emitted when the text changes through user input, paste, cut, IME or an
// accessibility SetValue request. SetText does not emit it.
type ChangedEvent struct{ Text string }

// SubmittedEvent is emitted when Enter is pressed outside an IME composition.
type SubmittedEvent struct{ Text string }

// CancelledEvent is emitted when Escape is pressed outside an IME composition. Escape keeps
// propagating to ancestors after the event.
type CancelledEvent struct{}

// State is the state passed to Style hooks.
type State struct {
	Focused bool
	Empty   bool
}

// Style controls how the input looks. The font, size and default text colour come from the
// inherited text style, so set them on an ancestor or in Container. Unset colours derive from
// the text colour.
type Style struct {
	TextColor        gpui.Option[gpui.Hsla]
	PlaceholderColor gpui.Option[gpui.Hsla]
	SelectionColor   gpui.Option[gpui.Hsla]
	CaretColor       gpui.Option[gpui.Hsla]
	// CaretWidth defaults to 1.5px.
	CaretWidth gpui.Pixels
	// Container styles the outer element (padding, border, background, focus ring, text style).
	// It runs before Prefix, the text and Suffix are added as children.
	Container func(el *gpui.Stateful[*gpui.Div], state State) *gpui.Stateful[*gpui.Div]
	// Prefix and Suffix, when set, add an element before or after the text (an icon, a clear
	// button). Returning nil adds nothing.
	Prefix func(state State, window *gpui.Window, cx *gpui.App) gpui.IntoElement
	Suffix func(state State, window *gpui.Window, cx *gpui.App) gpui.IntoElement
}

// KeyInterceptor sees every key press before the input handles it; returning true consumes the
// key (propagation stops and the input ignores it). It runs outside the input's update, so it
// may update the input entity.
type KeyInterceptor func(event *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) bool

// Options configure a new TextInput.
type Options struct {
	Text        string
	Placeholder string
	// MaxRunes caps the text length in runes; 0 means no cap.
	MaxRunes int
	Style    Style
	// ID is the element id, which also keys the accessibility node; it defaults to one derived
	// from the focus handle.
	ID gpui.Option[gpui.ElementID]
	// AriaLabel is the accessible name.
	AriaLabel string
	// NoTabStop leaves the input out of Tab navigation.
	NoTabStop bool
	// TabIndex orders the input among tab stops.
	TabIndex int
}

// TextInput is a single-line text input view. Create it with New inside cx.New, render it with
// Child(input.Clone()) and subscribe to ChangedEvent, SubmittedEvent and CancelledEvent.
type TextInput struct {
	gpui.EntityInputHandlerDefaults[TextInput]
	model       Model
	focus       gpui.FocusHandle
	id          gpui.ElementID
	placeholder string
	label       string
	style       Style
	intercept   KeyInterceptor

	line       gpui.ShapedLine
	lineText   string
	hasLayout  bool
	textBounds gpui.Bounds[gpui.Pixels]
	scroll     gpui.Pixels
	selecting  bool

	caretOn    bool
	imeStale   bool
	wasFocused bool
	epoch      uint64
	blinking   bool
	blinkTask  *gpui.Task[struct{}]
}

var _ gpui.EntityInputHandler[TextInput] = (*TextInput)(nil)

// New builds a TextInput; call it from cx.New. Release the entity as usual; Drop releases the
// focus handle and stops the caret blink.
func New(cx *gpui.Context[TextInput], opts Options) *TextInput {
	focus := cx.FocusHandle().WithTabStop(!opts.NoTabStop)
	if opts.TabIndex != 0 {
		focus = focus.WithTabIndex(opts.TabIndex)
	}
	id, ok := opts.ID.Get()
	if !ok {
		id = gpui.NewElementID(&focus)
	}
	t := &TextInput{
		model:       NewModel(opts.Text, opts.MaxRunes),
		focus:       focus,
		id:          id,
		placeholder: opts.Placeholder,
		label:       opts.AriaLabel,
		style:       opts.Style,
		caretOn:     true,
		blinkTask:   scheduler.ReadyTask(struct{}{}),
	}
	gpui.BindEntityInputHandlerDefaults(&t.EntityInputHandlerDefaults, t)
	return t
}

// Drop releases the focus handle and cancels the caret blink.
func (t *TextInput) Drop(_ *gpui.App) {
	t.blinkTask.Cancel()
	t.focus.Release()
}

// FocusHandle returns a clone of the input's focus handle; the caller releases it.
func (t *TextInput) FocusHandle(_ *gpui.App) gpui.FocusHandle { return t.focus.Clone() }

// Focus focuses the input.
func (t *TextInput) Focus(window *gpui.Window, cx *gpui.App) { window.Focus(t.focus, cx) }

// IsFocused reports whether the input has focus.
func (t *TextInput) IsFocused(window *gpui.Window) bool { return t.focus.IsFocused(window) }

// Text returns the text, including any IME preedit text.
func (t *TextInput) Text() string { return t.model.Text() }

// Model returns the editing model for reading; change it through TextInput methods.
func (t *TextInput) Model() Model { return t.model }

// SetText replaces the text and puts the caret at the end. It does not emit ChangedEvent; the
// platform IME is told about the change on the next render.
func (t *TextInput) SetText(text string, cx *gpui.Context[TextInput]) {
	t.model.SetText(text)
	t.imeStale = true
	t.touch()
	cx.Notify()
}

// SetPlaceholder sets the text shown while the input is empty.
func (t *TextInput) SetPlaceholder(text string, cx *gpui.Context[TextInput]) {
	t.placeholder = text
	cx.Notify()
}

// SetMaxRunes sets the rune cap (0 for none), truncating the text if needed.
func (t *TextInput) SetMaxRunes(n int, cx *gpui.Context[TextInput]) {
	t.model.SetMaxRunes(n)
	cx.Notify()
}

// SetStyle replaces the style.
func (t *TextInput) SetStyle(style Style, cx *gpui.Context[TextInput]) {
	t.style = style
	cx.Notify()
}

// SetAriaLabel sets the accessible name.
func (t *TextInput) SetAriaLabel(label string, cx *gpui.Context[TextInput]) {
	t.label = label
	cx.Notify()
}

// SetKeyInterceptor installs f to see key presses first; nil removes it.
func (t *TextInput) SetKeyInterceptor(f KeyInterceptor) { t.intercept = f }

// SelectAll selects the whole text.
func (t *TextInput) SelectAll(window *gpui.Window, cx *gpui.Context[TextInput]) {
	t.model.SelectAll()
	t.edited(t.model.Text(), window, cx)
}

// SetSelection sets the selection in byte offsets.
func (t *TextInput) SetSelection(anchor, head int, window *gpui.Window, cx *gpui.Context[TextInput]) {
	t.model.SetSelection(anchor, head)
	t.edited(t.model.Text(), window, cx)
}

func (t *TextInput) touch() {
	t.caretOn = true
	t.epoch++
}

func (t *TextInput) edited(before string, window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.model.Text() != before {
		window.NotifyTextInputChanged(t.focus)
		cx.Emit(ChangedEvent{Text: t.model.Text()})
	} else {
		window.NotifyTextSelectionChanged(t.focus)
	}
	t.touch()
	cx.Notify()
}

func (t *TextInput) state(window *gpui.Window) State {
	return State{Focused: t.focus.IsFocused(window), Empty: t.model.Text() == ""}
}

// Render renders the input.
func (t *TextInput) Render(window *gpui.Window, cx *gpui.Context[TextInput]) gpui.IntoElement {
	state := t.state(window)
	if t.imeStale {
		t.imeStale = false
		window.NotifyTextInputChanged(t.focus)
	}
	if state.Focused && !t.wasFocused {
		t.touch()
	}
	t.wasFocused = state.Focused
	if state.Focused {
		t.ensureBlink(window, cx)
	}
	weak := cx.WeakEntity()
	el := gpui.NewDiv().
		ID(t.id).
		Role(a11y.RoleTextInput).
		AriaValue(gpui.SharedString(t.model.Text())).
		KeyContext(KeyContext).
		TrackFocus(t.focus).
		Cursor(gpui.CursorStyleIBeam).
		Flex().
		FlexRow().
		ItemsCenter().
		OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) { onKeyDown(weak, ev, window, cx) }).
		OnMouseDown(gpui.MouseButtonLeft, cx.Listener((*TextInput).onMouseDown)).
		OnA11yAction(a11y.ActionSetValue, func(data a11y.ActionData, window *gpui.Window, cx *gpui.App) {
			value, ok := data.(a11y.ActionDataValue)
			if !ok {
				return
			}
			_ = weak.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
				before := t.model.Text()
				t.model.SetText(string(value))
				t.edited(before, window, cx)
			})
		})
	if t.placeholder != "" {
		el = el.AriaPlaceholder(gpui.SharedString(t.placeholder))
	}
	if t.label != "" {
		el = el.AriaLabel(gpui.SharedString(t.label))
	}
	if t.style.Container != nil {
		el = t.style.Container(el, state)
	}
	if t.style.Prefix != nil {
		if child := t.style.Prefix(state, window, cx.App); child != nil {
			el = el.Child(child)
		}
	}
	el = el.Child(&textElement{input: weak})
	if t.style.Suffix != nil {
		if child := t.style.Suffix(state, window, cx.App); child != nil {
			el = el.Child(child)
		}
	}
	return el
}

func (t *TextInput) ensureBlink(window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.blinking || cx.ReduceMotion() {
		if cx.ReduceMotion() {
			t.caretOn = true
		}
		return
	}
	t.blinking = true
	t.blinkTask.Cancel()
	t.blinkTask = cx.SpawnIn(window, func(this gpui.WeakEntity[TextInput], cx *gpui.AsyncWindowContext) (struct{}, error) {
		for {
			epoch, err := this.UpdateR(cx, func(t *TextInput, _ *gpui.Context[TextInput]) uint64 { return t.epoch })
			if err != nil {
				return struct{}{}, err
			}
			if _, err := cx.BackgroundExecutor().Timer(BlinkInterval).Await(cx); err != nil {
				return struct{}{}, err
			}
			keep, err := cx.UpdateR(func(window *gpui.Window, cx *gpui.App) bool {
				keep, err := this.UpdateR(cx, func(t *TextInput, cx *gpui.Context[TextInput]) bool {
					if !t.focus.IsFocused(window) || cx.ReduceMotion() {
						t.blinking = false
						t.caretOn = true
						return false
					}
					if t.epoch == epoch {
						t.caretOn = !t.caretOn
						cx.Notify()
					}
					return true
				})
				return err == nil && keep
			})
			if err != nil || !keep {
				return struct{}{}, err
			}
		}
	})
}

func onKeyDown(weak gpui.WeakEntity[TextInput], ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) {
	var intercept KeyInterceptor
	if input, ok := weak.Upgrade(); ok {
		intercept = input.Read(cx).intercept
		input.Release()
	}
	if intercept != nil && intercept(ev, window, cx) {
		cx.StopPropagation()
		return
	}
	handled, _ := weak.UpdateR(cx, func(t *TextInput, cx *gpui.Context[TextInput]) bool { return t.handleKey(ev, window, cx) })
	if handled {
		cx.StopPropagation()
	}
}

func (t *TextInput) handleKey(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.Context[TextInput]) bool {
	k := ev.Keystroke
	m := k.Modifiers
	if _, _, ok := t.model.Marked(); ok {
		return false
	}
	mac := cx.PlatformInfo().IsMac()
	secondary := m.Secondary(cx.App)
	word := m.Control && !m.Alt && !m.Platform
	line := false
	if mac {
		word = m.Alt && !m.Control && !m.Platform
		line = m.Platform && !m.Alt && !m.Control
	}
	plain := !m.Control && !m.Alt && !m.Platform
	before := t.model.Text()
	switch k.Key {
	case "left", "right":
		if !plain && !word && !line {
			return false
		}
		switch {
		case line && k.Key == "left":
			t.model.MoveHome(m.Shift)
		case line:
			t.model.MoveEnd(m.Shift)
		case k.Key == "left":
			t.model.MoveLeft(word, m.Shift)
		default:
			t.model.MoveRight(word, m.Shift)
		}
	case "home", "end":
		if !plain {
			return false
		}
		if k.Key == "home" {
			t.model.MoveHome(m.Shift)
		} else {
			t.model.MoveEnd(m.Shift)
		}
	case "backspace":
		switch {
		case line:
			t.model.DeleteToStart()
		case plain || word:
			t.model.DeleteBackward(word)
		default:
			return false
		}
	case "delete":
		switch {
		case !mac && plain && m.Shift:
			t.cut(cx)
		case plain || word:
			t.model.DeleteForward(word)
		default:
			return false
		}
	case "insert":
		switch {
		case mac:
			return false
		case m.Control && !m.Shift && !m.Alt:
			t.copy(cx)
		case plain && m.Shift:
			t.paste(cx)
		default:
			return false
		}
	case "a", "c", "x", "v":
		if !secondary || m.Alt || m.Shift {
			return false
		}
		switch k.Key {
		case "a":
			t.model.SelectAll()
		case "c":
			t.copy(cx)
		case "x":
			t.cut(cx)
		default:
			t.paste(cx)
		}
	case "space":
		if !mac || !m.Control || !m.Platform {
			return false
		}
		window.ShowCharacterPalette()
		return true
	case "enter":
		if !plain || m.Shift {
			return false
		}
		cx.Emit(SubmittedEvent{Text: t.model.Text()})
		return true
	case "escape":
		if plain && !m.Shift {
			cx.Emit(CancelledEvent{})
		}
		return false
	default:
		return false
	}
	t.edited(before, window, cx)
	return true
}

func (t *TextInput) copy(cx *gpui.Context[TextInput]) {
	if t.model.HasSelection() {
		cx.WriteToClipboard(gpui.NewClipboardItemString(t.model.SelectedText()))
	}
}

func (t *TextInput) cut(cx *gpui.Context[TextInput]) {
	if t.model.HasSelection() {
		cx.WriteToClipboard(gpui.NewClipboardItemString(t.model.SelectedText()))
		t.model.DeleteBackward(false)
	}
}

func (t *TextInput) paste(cx *gpui.Context[TextInput]) {
	if item, ok := cx.ReadFromClipboard(); ok {
		if text, ok := item.Text(); ok {
			t.model.Paste(text)
		}
	}
}

func (t *TextInput) indexForX(x gpui.Pixels) int {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return len(t.model.Text())
	}
	local := x - t.textBounds.Left() + t.scroll
	if local <= 0 {
		return 0
	}
	return t.model.SnapGrapheme(t.line.ClosestIndexForX(local))
}

func (t *TextInput) onMouseDown(ev *gpui.MouseDownEvent, window *gpui.Window, cx *gpui.Context[TextInput]) {
	window.Focus(t.focus, cx.App)
	window.RequestVirtualKeyboard()
	i := t.indexForX(ev.Position.X)
	switch {
	case ev.ClickCount >= 3:
		t.model.SelectAll()
	case ev.ClickCount == 2:
		t.model.SelectWordAt(i)
	default:
		t.model.MoveTo(i, ev.Modifiers.Shift)
		t.selecting = true
	}
	t.edited(t.model.Text(), window, cx)
}

func (t *TextInput) dragTo(x gpui.Pixels, window *gpui.Window, cx *gpui.Context[TextInput]) {
	if i := t.indexForX(x); i != t.model.Head() {
		t.model.MoveTo(i, true)
		t.edited(t.model.Text(), window, cx)
	}
}

func (t *TextInput) rangeFromUTF16(r gpui.Range) (int, int) {
	s, e := t.model.FromUTF16(r.Start), t.model.FromUTF16(r.End)
	return min(s, e), max(s, e)
}

// TextForRange implements gpui.EntityInputHandler.
func (t *TextInput) TextForRange(rangeUTF16 gpui.Range, adjusted *gpui.Option[gpui.Range], _ *gpui.Window, _ *gpui.Context[TextInput]) (string, bool) {
	s, e := t.rangeFromUTF16(rangeUTF16)
	*adjusted = gpui.Some(gpui.Range{Start: t.model.ToUTF16(s), End: t.model.ToUTF16(e)})
	return t.model.Text()[s:e], true
}

// SelectedTextRange implements gpui.EntityInputHandler.
func (t *TextInput) SelectedTextRange(_ bool, _ *gpui.Window, _ *gpui.Context[TextInput]) (gpui.UTF16Selection, bool) {
	s, e := t.model.Selection()
	return gpui.UTF16Selection{
		Range:    gpui.Range{Start: t.model.ToUTF16(s), End: t.model.ToUTF16(e)},
		Reversed: t.model.Reversed(),
	}, true
}

// SetSelectedTextRange implements gpui.EntityInputHandler.
func (t *TextInput) SetSelectedTextRange(rangeUTF16 gpui.Range, window *gpui.Window, cx *gpui.Context[TextInput]) {
	t.model.SetSelection(t.model.FromUTF16(rangeUTF16.Start), t.model.FromUTF16(rangeUTF16.End))
	t.edited(t.model.Text(), window, cx)
}

// TextLengthUTF16 implements gpui.EntityInputHandler.
func (t *TextInput) TextLengthUTF16(_ *gpui.Window, _ *gpui.Context[TextInput]) (int, bool) {
	return t.model.LenUTF16(), true
}

// MarkedTextRange implements gpui.EntityInputHandler.
func (t *TextInput) MarkedTextRange(_ *gpui.Window, _ *gpui.Context[TextInput]) (gpui.Range, bool) {
	s, e, ok := t.model.Marked()
	if !ok {
		return gpui.Range{}, false
	}
	return gpui.Range{Start: t.model.ToUTF16(s), End: t.model.ToUTF16(e)}, true
}

// UnmarkText implements gpui.EntityInputHandler.
func (t *TextInput) UnmarkText(window *gpui.Window, cx *gpui.Context[TextInput]) {
	t.model.Unmark()
	t.edited(t.model.Text(), window, cx)
}

// ReplaceTextInRange implements gpui.EntityInputHandler.
func (t *TextInput) ReplaceTextInRange(rangeUTF16 gpui.Option[gpui.Range], text string, window *gpui.Window, cx *gpui.Context[TextInput]) {
	before := t.model.Text()
	s, e := t.model.MarkedOrSelection()
	if r, ok := rangeUTF16.Get(); ok {
		s, e = t.rangeFromUTF16(r)
	}
	t.model.Replace(s, e, text)
	t.edited(before, window, cx)
}

// ReplaceAndMarkTextInRange implements gpui.EntityInputHandler.
func (t *TextInput) ReplaceAndMarkTextInRange(rangeUTF16 gpui.Option[gpui.Range], text string, selected gpui.Option[gpui.Range], window *gpui.Window, cx *gpui.Context[TextInput]) {
	before := t.model.Text()
	s, e := t.model.MarkedOrSelection()
	if r, ok := rangeUTF16.Get(); ok {
		s, e = t.rangeFromUTF16(r)
	}
	sel, hasSel := selected.Get()
	t.model.Compose(s, e, text, sel.Start, sel.End, hasSel)
	t.edited(before, window, cx)
}

func (t *TextInput) xFor(i int) gpui.Pixels {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return 0
	}
	return t.textBounds.Left() - t.scroll + t.line.XForIndex(i)
}

// BoundsForRange implements gpui.EntityInputHandler.
func (t *TextInput) BoundsForRange(rangeUTF16 gpui.Range, bounds gpui.Bounds[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[TextInput]) (gpui.Bounds[gpui.Pixels], bool) {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return gpui.Bounds[gpui.Pixels]{}, false
	}
	s, e := t.rangeFromUTF16(rangeUTF16)
	return gpui.BoundsFromCorners(
		gpui.NewPoint(t.xFor(s), bounds.Top()),
		gpui.NewPoint(t.xFor(e), bounds.Bottom()),
	), true
}

// CharacterIndexForPoint implements gpui.EntityInputHandler.
func (t *TextInput) CharacterIndexForPoint(point gpui.Point[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[TextInput]) (int, bool) {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return 0, false
	}
	if _, ok := t.textBounds.Localize(point); !ok {
		return 0, false
	}
	return t.model.ToUTF16(t.indexForX(point.X)), true
}
