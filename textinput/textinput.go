package textinput

import (
	"math"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/scheduler"
)

// BlinkInterval is how long the caret stays on or off while blinking.
const BlinkInterval = 500 * time.Millisecond

// KeyContext is the key context the input's element pushes, for host key bindings.
const KeyContext = "TextInput"

const defaultMask = '•'

type selectMode uint8

const (
	selectChar selectMode = iota
	selectWord
	selectLine
)

// ChangedEvent is emitted when the text changes through user input, paste, cut, undo/redo,
// IME or an accessibility mutation request. SetText does not emit it.
type ChangedEvent struct{ Text string }

// SubmittedEvent is emitted when Enter is pressed (or Cmd/Ctrl+Enter in multiline mode)
// outside an IME composition.
type SubmittedEvent struct{ Text string }

// CancelledEvent is emitted when Escape is pressed outside an IME composition. Escape keeps
// propagating to ancestors after the event.
type CancelledEvent struct{}

// State is the state passed to Style hooks.
type State struct {
	Focused bool
	// FocusVisible is true when Focused follows keyboard input.
	FocusVisible bool
	Empty        bool
	ReadOnly     bool
	Disabled     bool
	Masked       bool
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
	// Multiline enables multi-line editing (Enter inserts \n, Cmd/Ctrl+Enter submits).
	Multiline bool
	// NoSoftWrap disables soft wrapping in multiline mode so long lines scroll horizontally.
	NoSoftWrap bool
	// Password masks rendered text with Mask (defaulting to '•') and blocks copy/cut.
	Password bool
	// Mask overrides the mask rune; setting a non-zero rune enables masking.
	Mask rune
	// ReadOnly allows focus, selection and copy while blocking edits, IME and undo/redo.
	ReadOnly bool
	// Disabled removes the input from tab stops, ignores interaction and hides the caret.
	Disabled bool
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

// TextInput is a single-line or multi-line text input view. Create it with New inside cx.New,
// render it with Child(input.Clone()) and subscribe to ChangedEvent, SubmittedEvent and
// CancelledEvent.
type TextInput struct {
	gpui.EntityInputHandlerDefaults[TextInput]
	model         Model
	focus         gpui.FocusHandle
	id            gpui.ElementID
	placeholder   string
	label         string
	style         Style
	intercept     KeyInterceptor
	noTabStop     bool
	multiline     bool
	noSoftWrap    bool
	mask          rune
	preferredMask rune
	readOnly      bool
	disabled      bool

	line          gpui.ShapedLine
	wrappedLines  []gpui.WrappedLine
	visLines      []visualLine
	dmap          displayMap
	displayText   string
	displayMask   rune
	lineText      string
	hasLayout     bool
	textBounds    gpui.Bounds[gpui.Pixels]
	lineHeight    gpui.Pixels
	scroll        gpui.Pixels
	scrollY       gpui.Pixels
	contentW      gpui.Pixels
	contentH      gpui.Pixels
	scrollToCaret bool
	targetX       gpui.Option[gpui.Pixels]
	a11yRuns      []a11yRunEntry
	a11yCache     *a11yRunCache

	selecting   bool
	selectMode  selectMode
	anchorStart int
	anchorEnd   int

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
	focus := cx.FocusHandle().WithTabStop(!opts.NoTabStop && !opts.Disabled)
	if opts.TabIndex != 0 {
		focus = focus.WithTabIndex(opts.TabIndex)
	}
	id, ok := opts.ID.Get()
	if !ok {
		id = gpui.NewElementID(&focus)
	}
	var model Model
	if opts.Multiline {
		model = NewMultilineModel(opts.Text, opts.MaxRunes)
	} else {
		model = NewModel(opts.Text, opts.MaxRunes)
	}
	mask := opts.Mask
	if opts.Password && mask == 0 {
		mask = defaultMask
	}
	t := &TextInput{
		model:         model,
		focus:         focus,
		id:            id,
		placeholder:   opts.Placeholder,
		label:         opts.AriaLabel,
		style:         opts.Style,
		noTabStop:     opts.NoTabStop,
		multiline:     opts.Multiline,
		noSoftWrap:    opts.NoSoftWrap,
		mask:          mask,
		preferredMask: mask,
		readOnly:      opts.ReadOnly,
		disabled:      opts.Disabled,
		scrollToCaret: true,
		caretOn:       true,
		blinkTask:     scheduler.ReadyTask(struct{}{}),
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

// Focus focuses the input unless it is disabled.
func (t *TextInput) Focus(window *gpui.Window, cx *gpui.App) {
	if t.disabled {
		return
	}
	window.Focus(t.focus, cx)
}

// IsFocused reports whether the input has focus.
func (t *TextInput) IsFocused(window *gpui.Window) bool {
	return !t.disabled && t.focus.IsFocused(window)
}

// Text returns the raw text, including any IME preedit text.
func (t *TextInput) Text() string { return t.model.Text() }

// Model returns the editing model for reading; change it through TextInput methods.
func (t *TextInput) Model() Model { return t.model }

// SetText replaces the text and puts the caret at the end. It does not emit ChangedEvent; the
// platform IME is told about the change on the next render.
func (t *TextInput) SetText(text string, cx *gpui.Context[TextInput]) {
	t.model.SetText(text)
	t.imeStale = true
	t.scrollToCaret = true
	t.targetX = gpui.None[gpui.Pixels]()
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

// SetMask sets the masking rune; 0 disables masking.
func (t *TextInput) SetMask(mask rune, cx *gpui.Context[TextInput]) {
	t.mask = mask
	if mask != 0 {
		t.preferredMask = mask
	}
	cx.Notify()
}

// SetPassword enables or disables password masking.
func (t *TextInput) SetPassword(password bool, cx *gpui.Context[TextInput]) {
	if password {
		if t.mask == 0 {
			if t.preferredMask != 0 {
				t.mask = t.preferredMask
			} else {
				t.mask = defaultMask
			}
		}
	} else {
		t.mask = 0
	}
	cx.Notify()
}

// IsMasked reports whether rendered text is masked.
func (t *TextInput) IsMasked() bool { return t.mask != 0 }

// SetReadOnly toggles read-only mode.
func (t *TextInput) SetReadOnly(readOnly bool, cx *gpui.Context[TextInput]) {
	t.readOnly = readOnly
	if readOnly {
		t.model.Unmark()
	}
	cx.Notify()
}

// ReadOnly reports whether the input is read-only.
func (t *TextInput) ReadOnly() bool { return t.readOnly }

// SetDisabled toggles disabled mode.
func (t *TextInput) SetDisabled(disabled bool, cx *gpui.Context[TextInput]) {
	t.disabled = disabled
	t.focus = t.focus.WithTabStop(!t.noTabStop && !disabled)
	if disabled {
		t.selecting = false
		t.model.Unmark()
		t.blinkTask.Cancel()
		t.blinking = false
	}
	cx.Notify()
}

// Disabled reports whether the input is disabled.
func (t *TextInput) Disabled() bool { return t.disabled }

// Undo reverts the last edit group when editable and reports whether the state changed.
func (t *TextInput) Undo(cx *gpui.Context[TextInput]) bool {
	if t.readOnly || t.disabled {
		return false
	}
	before := t.model.Text()
	if !t.model.Undo() {
		return false
	}
	t.imeStale = true
	t.scrollToCaret = true
	t.targetX = gpui.None[gpui.Pixels]()
	if t.model.Text() != before {
		cx.Emit(ChangedEvent{Text: t.model.Text()})
	}
	t.touch()
	cx.Notify()
	return true
}

// Redo reapplies the last undone edit group when editable and reports whether the state changed.
func (t *TextInput) Redo(cx *gpui.Context[TextInput]) bool {
	if t.readOnly || t.disabled {
		return false
	}
	before := t.model.Text()
	if !t.model.Redo() {
		return false
	}
	t.imeStale = true
	t.scrollToCaret = true
	t.targetX = gpui.None[gpui.Pixels]()
	if t.model.Text() != before {
		cx.Emit(ChangedEvent{Text: t.model.Text()})
	}
	t.touch()
	cx.Notify()
	return true
}

// CanUndo reports whether an edit can be undone.
func (t *TextInput) CanUndo() bool { return !t.readOnly && !t.disabled && t.model.CanUndo() }

// CanRedo reports whether an undone edit can be redone.
func (t *TextInput) CanRedo() bool { return !t.readOnly && !t.disabled && t.model.CanRedo() }

// SetKeyInterceptor installs f to see key presses first; nil removes it.
func (t *TextInput) SetKeyInterceptor(f KeyInterceptor) { t.intercept = f }

// SelectAll selects the whole text.
func (t *TextInput) SelectAll(window *gpui.Window, cx *gpui.Context[TextInput]) {
	t.model.SelectAll()
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
	t.edited(t.model.Text(), window, cx)
}

// SetSelection sets the selection in byte offsets.
func (t *TextInput) SetSelection(anchor, head int, window *gpui.Window, cx *gpui.Context[TextInput]) {
	t.model.SetSelection(anchor, head)
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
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
	focused := !t.disabled && t.focus.IsFocused(window)
	return State{
		Focused:      focused,
		FocusVisible: focused && window != nil && window.LastInputWasKeyboard(),
		Empty:        t.model.Text() == "",
		ReadOnly:     t.readOnly,
		Disabled:     t.disabled,
		Masked:       t.IsMasked(),
	}
}

// Render renders the input.
func (t *TextInput) Render(window *gpui.Window, cx *gpui.Context[TextInput]) gpui.IntoElement {
	state := t.state(window)
	if t.imeStale {
		t.imeStale = false
		if !t.disabled && !t.readOnly {
			window.NotifyTextInputChanged(t.focus)
		}
	}
	if state.Focused && !t.wasFocused {
		t.touch()
	}
	t.wasFocused = state.Focused
	if state.Focused {
		t.ensureBlink(window, cx)
	}
	weak := cx.WeakEntity()
	snap := &frameSnapshot{}
	role := a11y.RoleTextInput
	switch {
	case t.IsMasked():
		role = a11y.RolePasswordInput
	case t.multiline:
		role = a11y.RoleMultilineTextInput
	}
	ariaVal := t.model.Text()
	if t.IsMasked() {
		ariaVal, _ = t.cachedDisplay(ariaVal)
	}
	el := gpui.NewDiv().
		ID(t.id).
		Role(role).
		AriaValue(gpui.SharedString(ariaVal)).
		KeyContext(KeyContext).
		Flex().
		FlexRow()
	if t.multiline {
		el = el.ItemsStretch()
	} else {
		el = el.ItemsCenter().MinH(gpui.Px(24))
	}
	if t.readOnly {
		el = el.AriaReadOnly(true)
	}
	if t.disabled {
		el = el.AriaDisabled(true)
	} else {
		ring := gpui.Rgb(0x7ab4f5)
		if window != nil && (window.Appearance() == gpui.WindowAppearanceLight || window.Appearance() == gpui.WindowAppearanceVibrantLight) {
			ring = gpui.Rgb(0x1b6ec2)
		}
		el = el.
			TrackFocus(t.focus).
			FocusVisible(func(s *gpui.StyleRefinement) *gpui.StyleRefinement {
				s.BoxShadow = gpui.Some([]gpui.BoxShadow{
					gpui.NewBoxShadow(0, 0, ring.ToHsla()).SpreadRadius(gpui.Px(2)).ClipOutside(),
				})
				return s
			}).
			Cursor(gpui.CursorStyleIBeam).
			OnKeyDown(func(ev *gpui.KeyDownEvent, window *gpui.Window, cx *gpui.App) { onKeyDown(weak, ev, window, cx) }).
			OnMouseDown(gpui.MouseButtonLeft, cx.Listener((*TextInput).onMouseDown)).
			OnA11yAction(a11y.ActionSetTextSelection, func(data a11y.ActionData, window *gpui.Window, cx *gpui.App) {
				sel, ok := data.(a11y.ActionDataSetTextSelection)
				if !ok {
					return
				}
				_ = weak.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
					t.applyA11ySelection(a11y.TextSelection(sel), window, cx)
				})
			})
		if t.multiline {
			el = el.OnScroll(cx.Listener((*TextInput).onScroll))
		}
		if !t.readOnly {
			el = el.
				OnA11yAction(a11y.ActionSetValue, func(data a11y.ActionData, window *gpui.Window, cx *gpui.App) {
					value, ok := data.(a11y.ActionDataValue)
					if !ok {
						return
					}
					_ = weak.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
						if t.readOnly || t.disabled {
							return
						}
						before := t.model.Text()
						t.model.SetText(string(value))
						t.scrollToCaret = true
						t.targetX = gpui.None[gpui.Pixels]()
						t.edited(before, window, cx)
					})
				}).
				OnA11yAction(a11y.ActionReplaceSelectedText, func(data a11y.ActionData, window *gpui.Window, cx *gpui.App) {
					value, ok := data.(a11y.ActionDataValue)
					if !ok {
						return
					}
					_ = weak.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
						if t.readOnly || t.disabled {
							return
						}
						before := t.model.Text()
						t.model.Insert(string(value))
						t.scrollToCaret = true
						t.targetX = gpui.None[gpui.Pixels]()
						t.edited(before, window, cx)
					})
				})
		}
	}
	if t.a11yCache == nil {
		t.a11yCache = &a11yRunCache{}
	}
	a11yCache := t.a11yCache
	el = el.A11ySyntheticChildren(func(builder *gpui.A11ySubtreeBuilder) {
		buildA11yTextRuns(snap, builder, a11yCache)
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
	el = el.Child(&textElement{input: weak, snap: snap})
	if t.style.Suffix != nil {
		if child := t.style.Suffix(state, window, cx.App); child != nil {
			el = el.Child(child)
		}
	}
	return el
}

func (t *TextInput) applyA11ySelection(sel a11y.TextSelection, window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.disabled || len(t.a11yRuns) == 0 {
		return
	}
	anchorOff, okA := rawOffsetForA11yPos(t.a11yRuns, sel.Anchor)
	focusOff, okF := rawOffsetForA11yPos(t.a11yRuns, sel.Focus)
	if !okA || !okF {
		return
	}
	t.model.SetSelection(anchorOff, focusOff)
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
	t.edited(t.model.Text(), window, cx)
}

func (t *TextInput) ensureBlink(window *gpui.Window, cx *gpui.Context[TextInput]) {
	if cx.ReduceMotion() || t.disabled || !window.IsWindowActive() || !window.IsVisible() {
		if t.blinking {
			t.blinkTask.Cancel()
			t.blinking = false
		}
		if cx.ReduceMotion() || !window.IsWindowActive() || !window.IsVisible() {
			t.caretOn = true
		}
		return
	}
	if t.blinking {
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
					if t.disabled || !t.focus.IsFocused(window) || !window.IsWindowActive() || !window.IsVisible() || cx.ReduceMotion() {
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
	var disabled bool
	if input, ok := weak.Upgrade(); ok {
		r := input.Read(cx)
		intercept = r.intercept
		disabled = r.disabled
		input.Release()
	}
	if disabled {
		return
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
	if t.disabled {
		return false
	}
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
	keepTargetX := false
	switch k.Key {
	case "left", "right":
		if !plain && !word && !line {
			return false
		}
		switch {
		case line && t.multiline:
			t.moveLineEdge(k.Key == "left", m.Shift)
		case line && k.Key == "left":
			t.model.MoveHome(m.Shift)
		case line:
			t.model.MoveEnd(m.Shift)
		case k.Key == "left":
			t.model.MoveLeft(word, m.Shift)
		default:
			t.model.MoveRight(word, m.Shift)
		}
	case "up", "down":
		if !t.multiline {
			return false
		}
		switch {
		case mac && line && k.Key == "up":
			t.model.MoveHome(m.Shift)
		case mac && line:
			t.model.MoveEnd(m.Shift)
		case plain:
			delta := -1
			if k.Key == "down" {
				delta = 1
			}
			t.moveVertical(delta, m.Shift)
			keepTargetX = true
		default:
			return false
		}
	case "pageup", "pagedown":
		if !t.multiline || !plain {
			return false
		}
		delta := -t.pageLines()
		if k.Key == "pagedown" {
			delta = t.pageLines()
		}
		t.moveVertical(delta, m.Shift)
		keepTargetX = true
	case "home", "end":
		docEdge := !mac && m.Control && !m.Alt && !m.Platform
		if !plain && !docEdge {
			return false
		}
		switch {
		case t.multiline && !docEdge:
			t.moveLineEdge(k.Key == "home", m.Shift)
		case k.Key == "home":
			t.model.MoveHome(m.Shift)
		default:
			t.model.MoveEnd(m.Shift)
		}
	case "backspace":
		switch {
		case line:
			if t.readOnly {
				return true
			}
			if t.multiline {
				t.model.DeleteToLineStart()
			} else {
				t.model.DeleteToStart()
			}
		case plain || word:
			if t.readOnly {
				return true
			}
			t.model.DeleteBackward(word)
		default:
			return false
		}
	case "delete":
		switch {
		case !mac && plain && m.Shift:
			if t.readOnly {
				return true
			}
			t.cut(cx)
		case plain || word:
			if t.readOnly {
				return true
			}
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
			if t.readOnly {
				return true
			}
			if !t.paste(cx) {
				return false
			}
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
			if t.readOnly {
				return true
			}
			t.cut(cx)
		default:
			if t.readOnly {
				return true
			}
			if !t.paste(cx) {
				return false
			}
		}
	case "z":
		if !secondary || m.Alt {
			return false
		}
		if t.readOnly {
			return true
		}
		if m.Shift {
			t.model.Redo()
		} else {
			t.model.Undo()
		}
	case "y":
		if mac || !m.Control || m.Alt || m.Shift || m.Platform {
			return false
		}
		if t.readOnly {
			return true
		}
		t.model.Redo()
	case "space":
		if !mac || !m.Control || !m.Platform {
			return false
		}
		if !t.readOnly {
			window.ShowCharacterPalette()
		}
		return true
	case "enter":
		if t.multiline {
			if secondary && !m.Alt && !m.Shift {
				cx.Emit(SubmittedEvent{Text: t.model.Text()})
				return true
			}
			if !plain {
				return false
			}
			if t.readOnly {
				return true
			}
			t.model.Insert("\n")
		} else {
			if !plain || m.Shift {
				return false
			}
			cx.Emit(SubmittedEvent{Text: t.model.Text()})
			return true
		}
	case "escape":
		if plain && !m.Shift {
			cx.Emit(CancelledEvent{})
		}
		return false
	default:
		return false
	}
	if !keepTargetX {
		t.targetX = gpui.None[gpui.Pixels]()
	}
	t.scrollToCaret = true
	t.edited(before, window, cx)
	return true
}

func (t *TextInput) pageLines() int {
	if t.hasLayout && t.lineHeight > 0 && t.textBounds.Size.Height > 0 {
		return max(1, int(t.textBounds.Size.Height/t.lineHeight))
	}
	return 10
}

func (t *TextInput) moveLineEdge(toStart, extend bool) {
	if t.hasLayout && t.multiline && len(t.visLines) > 0 && t.lineText == t.model.Text() {
		v, _ := posForDispIndex(t.visLines, t.wrappedLines, t.dmap.rawToDisplay(t.model.Head()))
		vl := t.visLines[v]
		if toStart {
			t.model.MoveTo(t.dmap.displayToRaw(vl.dispStart), extend)
			return
		}
		isParaEnd := vl.hasNewline || v == len(t.visLines)-1 || t.visLines[v+1].paraIdx != vl.paraIdx
		rawEnd := t.dmap.displayToRaw(vl.dispEnd)
		if !isParaEnd && rawEnd > t.dmap.displayToRaw(vl.dispStart) {
			rawEnd = t.model.PrevGrapheme(rawEnd)
		}
		t.model.MoveTo(rawEnd, extend)
		return
	}
	if toStart {
		t.model.MoveLineStart(extend)
	} else {
		t.model.MoveLineEnd(extend)
	}
}

func (t *TextInput) moveVertical(delta int, extend bool) {
	if !t.hasLayout || len(t.visLines) == 0 || t.lineText != t.model.Text() {
		t.model.MoveLine(delta, extend)
		return
	}
	base := t.model.Head()
	if !extend && t.model.HasSelection() {
		s, e := t.model.Selection()
		if delta < 0 {
			base = s
		} else {
			base = e
		}
		t.targetX = gpui.None[gpui.Pixels]()
	}
	v, curX := posForDispIndex(t.visLines, t.wrappedLines, t.dmap.rawToDisplay(base))
	x, ok := t.targetX.Get()
	if !ok {
		x = curX
		t.targetX = gpui.Some(curX)
	}
	targetV := v + delta
	switch {
	case targetV < 0:
		t.model.MoveTo(0, extend)
	case targetV >= len(t.visLines):
		t.model.MoveTo(len(t.model.Text()), extend)
	default:
		t.model.MoveTo(t.rawIndexInVisualLine(targetV, x), extend)
	}
}

func (t *TextInput) rawIndexInVisualLine(v int, localX gpui.Pixels) int {
	vl := t.visLines[v]
	isParaEnd := vl.hasNewline || v == len(t.visLines)-1 || t.visLines[v+1].paraIdx != vl.paraIdx
	if localX <= 0 {
		return t.dmap.displayToRaw(vl.dispStart)
	}
	var dispIdx int
	unwrapped := t.wrappedLines[vl.paraIdx].UnwrappedLayout
	if localX >= vl.width || unwrapped == nil {
		dispIdx = vl.dispEnd
	} else {
		localIdx := unwrapped.ClosestIndexForX(vl.startX + localX)
		localIdx = max(vl.localStart, min(localIdx, vl.localEnd))
		dispIdx = vl.dispStart - vl.localStart + localIdx
	}
	rawIdx := t.model.SnapGrapheme(t.dmap.displayToRaw(dispIdx))
	if !isParaEnd {
		rawEnd := t.dmap.displayToRaw(vl.dispEnd)
		rawStart := t.dmap.displayToRaw(vl.dispStart)
		if rawIdx >= rawEnd && rawEnd > rawStart {
			rawIdx = t.model.PrevGrapheme(rawEnd)
		}
	}
	return rawIdx
}

func (t *TextInput) copy(cx *gpui.Context[TextInput]) {
	if t.IsMasked() || t.disabled {
		return
	}
	if t.model.HasSelection() {
		cx.WriteToClipboard(gpui.NewClipboardItemString(t.model.SelectedText()))
	}
}

func (t *TextInput) cut(cx *gpui.Context[TextInput]) {
	if t.IsMasked() || t.readOnly || t.disabled {
		return
	}
	if t.model.HasSelection() {
		cx.WriteToClipboard(gpui.NewClipboardItemString(t.model.SelectedText()))
		t.model.DeleteBackward(false)
	}
}

func (t *TextInput) paste(cx *gpui.Context[TextInput]) bool {
	if t.readOnly || t.disabled {
		return true
	}
	if item, ok := cx.ReadFromClipboard(); ok {
		if text, ok := item.Text(); ok {
			t.model.Paste(text)
			return true
		}
	}
	return false
}

func (t *TextInput) indexForX(x gpui.Pixels) int {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return len(t.model.Text())
	}
	local := x - t.textBounds.Left() + t.scroll
	if local <= 0 {
		return 0
	}
	dispIdx := t.line.ClosestIndexForX(local)
	return t.model.SnapGrapheme(t.dmap.displayToRaw(dispIdx))
}

func (t *TextInput) indexForPoint(pos gpui.Point[gpui.Pixels]) int {
	if !t.multiline {
		return t.indexForX(pos.X)
	}
	if !t.hasLayout || t.lineText != t.model.Text() || len(t.visLines) == 0 {
		return len(t.model.Text())
	}
	lh := t.lineHeight
	if lh <= 0 {
		lh = gpui.Px(1)
	}
	localY := pos.Y - t.textBounds.Top() + t.scrollY
	localX := pos.X - t.textBounds.Left() + t.scroll
	v := int(math.Floor(float64(localY / lh)))
	v = max(0, min(v, len(t.visLines)-1))
	return t.rawIndexInVisualLine(v, localX)
}

func (t *TextInput) onMouseDown(ev *gpui.MouseDownEvent, window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.disabled {
		return
	}
	window.Focus(t.focus, cx.App)
	if !t.readOnly {
		window.RequestVirtualKeyboard()
	}
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
	i := t.indexForPoint(ev.Position)
	switch {
	case ev.ClickCount >= 3:
		if t.multiline {
			t.model.SelectLineAt(i)
			t.selecting = true
			t.selectMode = selectLine
			t.anchorStart, t.anchorEnd = t.model.Selection()
		} else {
			t.model.SelectAll()
			t.selecting = false
		}
	case ev.ClickCount == 2:
		t.model.SelectWordAt(i)
		t.selecting = true
		t.selectMode = selectWord
		t.anchorStart, t.anchorEnd = t.model.Selection()
	default:
		t.model.MoveTo(i, ev.Modifiers.Shift)
		t.selecting = true
		t.selectMode = selectChar
	}
	t.edited(t.model.Text(), window, cx)
}

func (t *TextInput) dragTo(pos gpui.Point[gpui.Pixels], window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.disabled {
		return
	}
	i := t.indexForPoint(pos)
	prevA, prevH := t.model.Anchor(), t.model.Head()
	switch t.selectMode {
	case selectWord:
		ws, we := t.model.wordRangeAt(i)
		t.extendAnchorSpan(i, ws, we)
	case selectLine:
		ls, le := t.model.LineStart(i), t.model.LineEnd(i)
		t.extendAnchorSpan(i, ls, le)
	default:
		if i != prevH {
			t.model.MoveTo(i, true)
		}
	}
	if t.model.Anchor() != prevA || t.model.Head() != prevH {
		t.targetX = gpui.None[gpui.Pixels]()
		t.scrollToCaret = true
		t.edited(t.model.Text(), window, cx)
	}
}

func (t *TextInput) extendAnchorSpan(i, spanStart, spanEnd int) {
	if i < t.anchorStart {
		t.model.SetSelection(max(t.anchorEnd, spanEnd), min(t.anchorStart, spanStart))
	} else {
		t.model.SetSelection(min(t.anchorStart, spanStart), max(t.anchorEnd, spanEnd))
	}
}

func (t *TextInput) onScroll(ev *gpui.ScrollEvent, _ *gpui.Window, cx *gpui.Context[TextInput]) {
	if !t.multiline || t.disabled || !t.hasLayout {
		return
	}
	lh := t.lineHeight
	if lh <= 0 {
		lh = gpui.Px(20)
	}
	delta := ev.Delta.PixelDelta(lh)
	maxY := max(0, t.contentH-t.textBounds.Size.Height)
	nextY := max(0, min(t.scrollY-delta.Y, maxY))
	nextX := t.scroll
	if t.noSoftWrap {
		maxX := max(0, t.contentW-(t.textBounds.Size.Width-t.caretWidth()))
		nextX = max(0, min(t.scroll-delta.X, maxX))
	}
	if nextY != t.scrollY || nextX != t.scroll {
		t.scrollY = nextY
		t.scroll = nextX
		t.scrollToCaret = false
		cx.Notify()
		cx.StopPropagation()
	}
}

func (t *TextInput) rangeFromUTF16(r gpui.Range) (int, int) {
	s, e := t.model.FromUTF16(r.Start), t.model.FromUTF16(r.End)
	return min(s, e), max(s, e)
}

// AcceptsTextInput implements gpui.EntityInputHandler.
func (t *TextInput) AcceptsTextInput(_ *gpui.Window, _ *gpui.Context[TextInput]) bool {
	return !t.readOnly && !t.disabled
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
	if t.disabled {
		return
	}
	t.model.SetSelection(t.model.FromUTF16(rangeUTF16.Start), t.model.FromUTF16(rangeUTF16.End))
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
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
	if t.readOnly || t.disabled {
		return
	}
	t.model.Unmark()
	t.edited(t.model.Text(), window, cx)
}

// Paste implements gpui.EntityInputHandler.
func (t *TextInput) Paste(item gpui.ClipboardItem, window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.readOnly || t.disabled {
		return
	}
	if text, ok := item.Text(); ok {
		before := t.model.Text()
		t.model.Paste(text)
		t.targetX = gpui.None[gpui.Pixels]()
		t.scrollToCaret = true
		t.edited(before, window, cx)
	}
}

// ReplaceTextInRange implements gpui.EntityInputHandler.
func (t *TextInput) ReplaceTextInRange(rangeUTF16 gpui.Option[gpui.Range], text string, window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.readOnly || t.disabled {
		return
	}
	before := t.model.Text()
	s, e := t.model.MarkedOrSelection()
	if r, ok := rangeUTF16.Get(); ok {
		s, e = t.rangeFromUTF16(r)
	}
	t.model.Replace(s, e, text)
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
	t.edited(before, window, cx)
}

// ReplaceAndMarkTextInRange implements gpui.EntityInputHandler.
func (t *TextInput) ReplaceAndMarkTextInRange(rangeUTF16 gpui.Option[gpui.Range], text string, selected gpui.Option[gpui.Range], window *gpui.Window, cx *gpui.Context[TextInput]) {
	if t.readOnly || t.disabled {
		return
	}
	before := t.model.Text()
	s, e := t.model.MarkedOrSelection()
	if r, ok := rangeUTF16.Get(); ok {
		s, e = t.rangeFromUTF16(r)
	}
	sel, hasSel := selected.Get()
	t.model.Compose(s, e, text, sel.Start, sel.End, hasSel)
	t.targetX = gpui.None[gpui.Pixels]()
	t.scrollToCaret = true
	t.edited(before, window, cx)
}

func (t *TextInput) xFor(i int) gpui.Pixels {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return 0
	}
	di := t.dmap.rawToDisplay(i)
	if t.multiline && len(t.visLines) > 0 {
		_, x := posForDispIndex(t.visLines, t.wrappedLines, di)
		return t.textBounds.Left() - t.scroll + x
	}
	return t.textBounds.Left() - t.scroll + t.line.XForIndex(di)
}

func (t *TextInput) pointFor(i int) gpui.Point[gpui.Pixels] {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return t.textBounds.Origin
	}
	di := t.dmap.rawToDisplay(i)
	if t.multiline && len(t.visLines) > 0 {
		vi, x := posForDispIndex(t.visLines, t.wrappedLines, di)
		return gpui.NewPoint(
			t.textBounds.Left()-t.scroll+x,
			t.textBounds.Top()-t.scrollY+t.visLines[vi].y,
		)
	}
	return gpui.NewPoint(t.textBounds.Left()-t.scroll+t.line.XForIndex(di), t.textBounds.Top())
}

// BoundsForRange implements gpui.EntityInputHandler.
func (t *TextInput) BoundsForRange(rangeUTF16 gpui.Range, bounds gpui.Bounds[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[TextInput]) (gpui.Bounds[gpui.Pixels], bool) {
	if !t.hasLayout || t.lineText != t.model.Text() {
		return gpui.Bounds[gpui.Pixels]{}, false
	}
	s, e := t.rangeFromUTF16(rangeUTF16)
	if t.multiline && len(t.visLines) > 0 {
		p0 := t.pointFor(s)
		p1 := t.pointFor(e)
		if p0.Y == p1.Y {
			return gpui.BoundsFromCorners(p0, gpui.NewPoint(p1.X, p1.Y+t.lineHeight)), true
		}
		return gpui.BoundsFromCorners(
			gpui.NewPoint(t.textBounds.Left(), p0.Y),
			gpui.NewPoint(t.textBounds.Right(), p1.Y+t.lineHeight),
		), true
	}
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
	return t.model.ToUTF16(t.indexForPoint(point)), true
}
