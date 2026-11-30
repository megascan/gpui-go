package textinput

import (
	"github.com/megascan/gpui-go"
)

type textElement struct {
	input gpui.WeakEntity[TextInput]
}

type textPrepaint struct {
	ok        bool
	line      gpui.ShapedLine
	lineText  string
	scroll    gpui.Pixels
	selection gpui.Option[gpui.PaintQuad]
	caret     gpui.Option[gpui.PaintQuad]
	focused   bool
	selecting bool
}

func (*textElement) ElementID() (gpui.ElementID, bool) { return gpui.ElementID{}, false }

func (*textElement) SourceLocation() *gpui.SourceLocation { return nil }

func (e *textElement) RequestLayout(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, window *gpui.Window, cx *gpui.App) (gpui.LayoutID, struct{}) {
	style := gpui.DefaultStyle()
	style.FlexGrow = 1
	style.FlexShrink = 1
	style.MinSize.Width = gpui.Px(0).ToLength()
	style.Size.Height = window.LineHeight().ToLength()
	return window.RequestLayout(style, nil, cx), struct{}{}
}

func markedRuns(n, start, end int, run gpui.TextRun) []gpui.TextRun {
	under := run
	under.Underline = gpui.Some(gpui.UnderlineStyle{Color: gpui.Some(run.Color), Thickness: gpui.Px(1)})
	var out []gpui.TextRun
	for _, part := range []struct {
		run gpui.TextRun
		n   int
	}{{run, start}, {under, end - start}, {run, n - end}} {
		if part.n > 0 {
			part.run.Len = part.n
			out = append(out, part.run)
		}
	}
	return out
}

func scrollFor(caret, width, view, scroll gpui.Pixels) gpui.Pixels {
	if view <= 0 {
		return 0
	}
	switch {
	case caret-scroll > view:
		scroll = caret - view
	case caret < scroll:
		scroll = caret
	}
	return max(0, min(scroll, width-view))
}

func (e *textElement) Prepaint(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, bounds gpui.Bounds[gpui.Pixels], _ *struct{}, window *gpui.Window, cx *gpui.App) textPrepaint {
	state, err := e.input.ReadWith(cx, func(t *TextInput, cx *gpui.App) textPrepaint { return t.prepaint(bounds, window, cx) })
	if err != nil {
		return textPrepaint{}
	}
	return state
}

func (t *TextInput) prepaint(bounds gpui.Bounds[gpui.Pixels], window *gpui.Window, cx *gpui.App) textPrepaint {
	style := window.TextStyle()
	textColor := style.Color
	if c, ok := t.style.TextColor.Get(); ok {
		textColor = c
	}
	text, color := t.model.Text(), textColor
	if text == "" {
		text = t.placeholder
		color = t.style.PlaceholderColor.UnwrapOr(textColor.Opacity(0.5))
	}
	run := gpui.TextRun{Len: len(text), Font: style.Font(), Color: color}
	runs := []gpui.TextRun{run}
	if s, end, marked := t.model.Marked(); marked && t.model.Text() != "" {
		runs = markedRuns(len(text), s, end, run)
	}
	if text == "" {
		runs = nil
	}
	fontSize := style.FontSize.ToPixels(window.RemSize())
	line := window.TextSystem().ShapeLine(gpui.SharedString(text), fontSize, runs, gpui.None[gpui.Pixels]())

	focused := t.focus.IsFocused(window)
	caretW := t.style.CaretWidth
	if caretW <= 0 {
		caretW = gpui.Px(1.5)
	}
	scroll := gpui.Px(0)
	caretX := gpui.Px(0)
	if t.model.Text() != "" {
		caretX = line.XForIndex(t.model.Head())
		if focused {
			scroll = scrollFor(caretX, line.Width(), bounds.Size.Width-caretW, t.scroll)
		}
	}
	origin := bounds.Left() - scroll
	state := textPrepaint{ok: true, line: line, lineText: text, scroll: scroll, focused: focused, selecting: t.selecting}
	if !focused {
		return state
	}
	if s, end := t.model.Selection(); s < end {
		selColor := t.style.SelectionColor.UnwrapOr(textColor.Opacity(0.25))
		state.selection = gpui.Some(gpui.NewFill(gpui.BoundsFromCorners(
			gpui.NewPoint(origin+line.XForIndex(s), bounds.Top()),
			gpui.NewPoint(origin+line.XForIndex(end), bounds.Bottom()),
		), selColor.ToBackground()))
	} else if t.caretOn || cx.ReduceMotion() {
		caretColor := t.style.CaretColor.UnwrapOr(textColor)
		x := min(origin+caretX, bounds.Right()-caretW)
		state.caret = gpui.Some(gpui.NewFill(gpui.NewBounds(
			gpui.NewPoint(x, bounds.Top()),
			gpui.NewSize(caretW, bounds.Size.Height),
		), caretColor.ToBackground()))
	}
	return state
}

func (e *textElement) Paint(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, bounds gpui.Bounds[gpui.Pixels], _ *struct{}, state *textPrepaint, window *gpui.Window, cx *gpui.App) {
	if !state.ok {
		return
	}
	input, ok := e.input.Upgrade()
	if !ok {
		return
	}
	defer input.Release()
	if state.focused {
		focus := input.Read(cx).focus.Clone()
		window.HandleInput(focus, gpui.NewElementInputHandler(bounds, input.Clone()), cx)
		focus.Release()
	}
	origin := gpui.NewPoint(bounds.Left()-state.scroll, bounds.Top())
	window.WithContentMask(gpui.Some(gpui.ContentMask[gpui.Pixels]{Bounds: bounds}), func(window *gpui.Window) struct{} {
		if q, ok := state.selection.Get(); ok {
			window.PaintQuad(q)
		}
		_ = state.line.Paint(origin, bounds.Size.Height, gpui.TextAlignLeft, gpui.None[gpui.Pixels](), window, cx)
		if q, ok := state.caret.Get(); ok {
			window.PaintQuad(q)
		}
		return struct{}{}
	})
	if state.selecting {
		registerDrag(e.input, window)
	}
	input.Update(cx, func(t *TextInput, _ *gpui.Context[TextInput]) {
		t.line = state.line
		t.lineText = ""
		if t.model.Text() != "" {
			t.lineText = state.lineText
		}
		t.hasLayout = t.lineText != "" || t.model.Text() == ""
		t.textBounds = bounds
		t.scroll = state.scroll
	})
}

func registerDrag(weak gpui.WeakEntity[TextInput], window *gpui.Window) {
	window.OnMouseEvent(func(ev *gpui.MouseMoveEvent, phase gpui.DispatchPhase, window *gpui.Window, cx *gpui.App) {
		if phase != gpui.DispatchPhaseBubble {
			return
		}
		_ = weak.Update(cx, func(t *TextInput, cx *gpui.Context[TextInput]) {
			if !t.selecting {
				return
			}
			if !ev.Dragging() {
				t.selecting = false
				return
			}
			t.dragTo(ev.Position.X, window, cx)
		})
	})
	window.OnMouseEvent(func(_ *gpui.MouseUpEvent, phase gpui.DispatchPhase, _ *gpui.Window, cx *gpui.App) {
		if phase != gpui.DispatchPhaseBubble {
			return
		}
		_ = weak.Update(cx, func(t *TextInput, _ *gpui.Context[TextInput]) { t.selecting = false })
	})
}

func (e *textElement) IntoAnyElement() gpui.AnyElement {
	return gpui.NewAnyElement[struct{}, textPrepaint](e)
}
