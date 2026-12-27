package textinput

import (
	"strings"

	"github.com/megascan/gpui-go"
)

type visualLine struct {
	paraIdx    int
	dispStart  int
	dispEnd    int
	localStart int
	localEnd   int
	startX     gpui.Pixels
	width      gpui.Pixels
	y          gpui.Pixels
	hasNewline bool
}

type frameSnapshot struct {
	ok           bool
	multiline    bool
	rawText      string
	displayText  string
	dmap         displayMap
	line         gpui.ShapedLine
	wrappedLines []gpui.WrappedLine
	visLines     []visualLine
	lineHeight   gpui.Pixels
	bounds       gpui.Bounds[gpui.Pixels]
	scroll       gpui.Pixels
	scrollY      gpui.Pixels
	contentW     gpui.Pixels
	contentH     gpui.Pixels
	scaleFactor  float32
	anchor       int
	head         int
	a11yRuns     []a11yRunEntry
}

type textElement struct {
	input gpui.WeakEntity[TextInput]
	snap  *frameSnapshot
}

type textPrepaint struct {
	ok         bool
	snap       *frameSnapshot
	selections []gpui.PaintQuad
	caret      gpui.Option[gpui.PaintQuad]
	focused    bool
	readOnly   bool
	disabled   bool
	selecting  bool
}

func (*textElement) ElementID() (gpui.ElementID, bool) { return gpui.ElementID{}, false }

func (*textElement) SourceLocation() *gpui.SourceLocation { return nil }

func (e *textElement) RequestLayout(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, window *gpui.Window, cx *gpui.App) (gpui.LayoutID, struct{}) {
	type layoutInfo struct {
		multiline   bool
		noSoftWrap  bool
		mask        rune
		rawText     string
		displayText string
		placeholder string
		caretW      gpui.Pixels
	}
	info, err := e.input.ReadWith(cx, func(t *TextInput, _ *gpui.App) layoutInfo {
		raw := t.model.Text()
		disp := ""
		if t.multiline && raw != "" && t.mask != 0 {
			disp, _ = t.cachedDisplay(raw)
		}
		return layoutInfo{
			multiline:   t.multiline,
			noSoftWrap:  t.noSoftWrap,
			mask:        t.mask,
			rawText:     raw,
			displayText: disp,
			placeholder: t.placeholder,
			caretW:      t.caretWidth(),
		}
	})
	style := gpui.DefaultStyle()
	style.FlexGrow = 1
	style.FlexShrink = 1
	style.MinSize.Width = gpui.Px(0).ToLength()
	if err != nil || !info.multiline {
		style.Size.Height = max(window.LineHeight(), gpui.Px(24)).ToLength()
		return window.RequestLayout(style, nil, cx), struct{}{}
	}
	style.MinSize.Height = gpui.Px(0).ToLength()
	textStyle := window.TextStyle()
	fontSize := textStyle.FontSize.ToPixels(window.RemSize())
	font := textStyle.Font()
	lineHeight := window.LineHeight()
	renderText := info.rawText
	if renderText == "" {
		renderText = info.placeholder
	} else if info.mask != 0 {
		renderText = info.displayText
	}
	return window.RequestMeasuredLayout(style, func(knownDimensions gpui.SizeOf[gpui.Option[gpui.Pixels]], availableSpace gpui.SizeOf[gpui.AvailableSpace], window *gpui.Window, _ *gpui.App) gpui.Size[gpui.Pixels] {
		width, hasW := knownDimensions.Width.Get()
		if !hasW {
			if w, ok := availableSpace.Width.AsDefinite(); ok {
				width = w
				hasW = true
			}
		}
		if h, ok := knownDimensions.Height.Get(); ok {
			return gpui.NewSize(width, h)
		}
		totalLines := strings.Count(renderText, "\n") + 1
		if !info.noSoftWrap && hasW && width > info.caretW && renderText != "" {
			runs := []gpui.TextRun{{Len: len(renderText), Font: font, Color: textStyle.Color}}
			if wrapped, shapeErr := window.TextSystem().ShapeText(gpui.SharedString(renderText), fontSize, runs, gpui.Some(width-info.caretW), gpui.None[int]()); shapeErr == nil && len(wrapped) > 0 {
				totalLines = 0
				for _, wl := range wrapped {
					totalLines += len(wl.WrapBoundaries) + 1
				}
			}
		}
		height := max(lineHeight, lineHeight*gpui.Pixels(float32(max(1, totalLines))))
		return gpui.NewSize(width, height)
	}), struct{}{}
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

func scrollYFor(caretY, lineHeight, contentH, viewH, scrollY gpui.Pixels, follow bool) gpui.Pixels {
	if viewH <= 0 || contentH <= viewH {
		return 0
	}
	if follow {
		switch {
		case caretY+lineHeight-scrollY > viewH:
			scrollY = caretY + lineHeight - viewH
		case caretY < scrollY:
			scrollY = caretY
		}
	}
	return max(0, min(scrollY, contentH-viewH))
}

func buildVisualLines(wrappedLines []gpui.WrappedLine, lineHeight gpui.Pixels) ([]visualLine, gpui.Pixels, gpui.Pixels) {
	var vis []visualLine
	var maxW gpui.Pixels
	dispOff := 0
	for p, wl := range wrappedLines {
		unwrapped := wl.UnwrappedLayout
		numVis := len(wl.WrapBoundaries) + 1
		for v := range numVis {
			localStart := 0
			startX := gpui.PixelsZero
			if v > 0 && unwrapped != nil {
				b := wl.WrapBoundaries[v-1]
				g := unwrapped.Runs[b.RunIx].Glyphs[b.GlyphIx]
				localStart = g.Index
				startX = g.Position.X
			}
			localEnd := wl.Len()
			endX := gpui.PixelsZero
			if unwrapped != nil {
				endX = unwrapped.Width
			}
			if v < len(wl.WrapBoundaries) && unwrapped != nil {
				b := wl.WrapBoundaries[v]
				g := unwrapped.Runs[b.RunIx].Glyphs[b.GlyphIx]
				localEnd = g.Index
				endX = g.Position.X
			}
			w := max(0, endX-startX)
			if w > maxW {
				maxW = w
			}
			vis = append(vis, visualLine{
				paraIdx:    p,
				dispStart:  dispOff + localStart,
				dispEnd:    dispOff + localEnd,
				localStart: localStart,
				localEnd:   localEnd,
				startX:     startX,
				width:      w,
				y:          lineHeight * gpui.Pixels(float32(len(vis))),
				hasNewline: v == numVis-1 && p < len(wrappedLines)-1,
			})
		}
		dispOff += wl.Len()
		if p < len(wrappedLines)-1 {
			dispOff++
		}
	}
	totalH := lineHeight * gpui.Pixels(float32(max(1, len(vis))))
	return vis, maxW, totalH
}

func xInVisualLine(vl visualLine, wrappedLines []gpui.WrappedLine, dispIdx int) gpui.Pixels {
	unwrapped := wrappedLines[vl.paraIdx].UnwrappedLayout
	if unwrapped == nil {
		return 0
	}
	localIdx := max(vl.localStart, min(dispIdx-(vl.dispStart-vl.localStart), vl.localEnd))
	return max(0, unwrapped.XForIndex(localIdx)-vl.startX)
}

func posForDispIndex(visLines []visualLine, wrappedLines []gpui.WrappedLine, dispIdx int) (int, gpui.Pixels) {
	if len(visLines) == 0 {
		return 0, 0
	}
	for i, vl := range visLines {
		isParaEnd := vl.hasNewline || i == len(visLines)-1 || visLines[i+1].paraIdx != vl.paraIdx
		if dispIdx < vl.dispEnd || (dispIdx == vl.dispEnd && isParaEnd) {
			return i, xInVisualLine(vl, wrappedLines, dispIdx)
		}
	}
	last := len(visLines) - 1
	return last, visLines[last].width
}

func (e *textElement) Prepaint(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, bounds gpui.Bounds[gpui.Pixels], _ *struct{}, window *gpui.Window, cx *gpui.App) textPrepaint {
	state, err := e.input.ReadWith(cx, func(t *TextInput, cx *gpui.App) textPrepaint { return t.prepaint(bounds, window, cx, e.snap) })
	if err != nil {
		return textPrepaint{}
	}
	return state
}

func (t *TextInput) caretWidth() gpui.Pixels {
	if t.style.CaretWidth > 0 {
		return t.style.CaretWidth
	}
	return gpui.Px(1.5)
}

func (t *TextInput) cachedDisplay(raw string) (string, displayMap) {
	if t.mask == 0 {
		return raw, displayMap{rawLen: len(raw), dispLen: len(raw)}
	}
	if t.hasLayout && t.displayMask == t.mask && t.lineText == raw {
		return t.displayText, t.dmap
	}
	return buildDisplay(raw, t.mask)
}

func (t *TextInput) prepaint(bounds gpui.Bounds[gpui.Pixels], window *gpui.Window, cx *gpui.App, snap *frameSnapshot) textPrepaint {
	style := window.TextStyle()
	textColor := style.Color
	if c, ok := t.style.TextColor.Get(); ok {
		textColor = c
	}
	raw := t.model.Text()
	display, dmap := t.cachedDisplay(raw)
	renderText, color := display, textColor
	if raw == "" {
		renderText = t.placeholder
		color = t.style.PlaceholderColor.UnwrapOr(textColor.Opacity(0.56))
	}
	run := gpui.TextRun{Len: len(renderText), Font: style.Font(), Color: color}
	runs := []gpui.TextRun{run}
	if s, end, marked := t.model.Marked(); marked && raw != "" {
		runs = markedRuns(len(display), dmap.rawToDisplay(s), dmap.rawToDisplay(end), run)
	}
	if renderText == "" {
		runs = nil
	}
	fontSize := style.FontSize.ToPixels(window.RemSize())
	lineHeight := window.LineHeight()
	focused := !t.disabled && t.focus.IsFocused(window)
	caretW := t.caretWidth()
	if snap == nil {
		snap = &frameSnapshot{}
	}
	*snap = frameSnapshot{
		ok:          true,
		multiline:   t.multiline,
		rawText:     raw,
		displayText: display,
		dmap:        dmap,
		lineHeight:  lineHeight,
		bounds:      bounds,
		scaleFactor: window.ScaleFactor(),
		anchor:      t.model.Anchor(),
		head:        t.model.Head(),
	}

	if t.multiline {
		return t.prepaintMultiline(bounds, renderText, fontSize, runs, textColor, lineHeight, caretW, focused, window, cx, snap)
	}

	line := window.TextSystem().ShapeLine(gpui.SharedString(renderText), fontSize, runs, gpui.None[gpui.Pixels]())
	scroll := gpui.Px(0)
	caretX := gpui.Px(0)
	if raw != "" {
		caretX = line.XForIndex(dmap.rawToDisplay(t.model.Head()))
		if focused {
			scroll = scrollFor(caretX, line.Width(), bounds.Size.Width-caretW, t.scroll)
		}
	}
	snap.line = line
	snap.scroll = scroll
	snap.contentW = line.Width()
	snap.contentH = bounds.Size.Height

	origin := bounds.Left() - scroll
	state := textPrepaint{
		ok:        true,
		snap:      snap,
		focused:   focused,
		readOnly:  t.readOnly,
		disabled:  t.disabled,
		selecting: t.selecting,
	}
	if !focused {
		return state
	}
	if s, end := t.model.Selection(); s < end {
		selColor := t.style.SelectionColor.UnwrapOr(textColor.Opacity(0.42))
		ds, de := dmap.rawToDisplay(s), dmap.rawToDisplay(end)
		state.selections = []gpui.PaintQuad{gpui.NewFill(gpui.BoundsFromCorners(
			gpui.NewPoint(origin+line.XForIndex(ds), bounds.Top()),
			gpui.NewPoint(origin+line.XForIndex(de), bounds.Bottom()),
		), selColor.ToBackground())}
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

func (t *TextInput) prepaintMultiline(
	bounds gpui.Bounds[gpui.Pixels],
	renderText string,
	fontSize gpui.Pixels,
	runs []gpui.TextRun,
	textColor gpui.Hsla,
	lineHeight gpui.Pixels,
	caretW gpui.Pixels,
	focused bool,
	window *gpui.Window,
	cx *gpui.App,
	snap *frameSnapshot,
) textPrepaint {
	wrapWidth := gpui.None[gpui.Pixels]()
	if !t.noSoftWrap && bounds.Size.Width > caretW {
		wrapWidth = gpui.Some(bounds.Size.Width - caretW)
	}
	wrapped, _ := window.TextSystem().ShapeText(gpui.SharedString(renderText), fontSize, runs, wrapWidth, gpui.None[int]())
	visLines, contentW, contentH := buildVisualLines(wrapped, lineHeight)

	caretX := gpui.PixelsZero
	caretY := gpui.PixelsZero
	if snap.rawText != "" && len(visLines) > 0 {
		vi, cxPos := posForDispIndex(visLines, wrapped, snap.dmap.rawToDisplay(t.model.Head()))
		caretX = cxPos
		caretY = visLines[vi].y
	}
	scrollX := gpui.PixelsZero
	if t.noSoftWrap && snap.rawText != "" {
		if focused && t.scrollToCaret {
			scrollX = scrollFor(caretX, contentW, bounds.Size.Width-caretW, t.scroll)
		} else {
			scrollX = max(0, min(t.scroll, contentW-(bounds.Size.Width-caretW)))
		}
	}
	scrollY := scrollYFor(caretY, lineHeight, contentH, bounds.Size.Height, t.scrollY, focused && t.scrollToCaret)

	snap.wrappedLines = wrapped
	snap.visLines = visLines
	snap.scroll = scrollX
	snap.scrollY = scrollY
	snap.contentW = contentW
	snap.contentH = contentH

	state := textPrepaint{
		ok:        true,
		snap:      snap,
		focused:   focused,
		readOnly:  t.readOnly,
		disabled:  t.disabled,
		selecting: t.selecting,
	}
	if !focused {
		return state
	}
	originX := bounds.Left() - scrollX
	originY := bounds.Top() - scrollY
	if s, end := t.model.Selection(); s < end && snap.rawText != "" {
		selColor := t.style.SelectionColor.UnwrapOr(textColor.Opacity(0.42))
		ds, de := snap.dmap.rawToDisplay(s), snap.dmap.rawToDisplay(end)
		for _, vl := range visLines {
			if de <= vl.dispStart {
				break
			}
			if ds > vl.dispEnd || (ds == vl.dispEnd && !(vl.hasNewline && de > vl.dispEnd)) {
				continue
			}
			ls := max(ds, vl.dispStart)
			le := min(de, vl.dispEnd)
			x0 := xInVisualLine(vl, wrapped, ls)
			x1 := xInVisualLine(vl, wrapped, le)
			if vl.hasNewline && de > vl.dispEnd {
				x1 += gpui.Px(6)
			}
			if x1 > x0 {
				state.selections = append(state.selections, gpui.NewFill(gpui.BoundsFromCorners(
					gpui.NewPoint(originX+x0, originY+vl.y),
					gpui.NewPoint(originX+x1, originY+vl.y+lineHeight),
				), selColor.ToBackground()))
			}
		}
	} else if t.caretOn || cx.ReduceMotion() {
		caretColor := t.style.CaretColor.UnwrapOr(textColor)
		x := min(originX+caretX, bounds.Right()-caretW)
		state.caret = gpui.Some(gpui.NewFill(gpui.NewBounds(
			gpui.NewPoint(x, originY+caretY),
			gpui.NewSize(caretW, lineHeight),
		), caretColor.ToBackground()))
	}
	return state
}

func (e *textElement) Paint(_ *gpui.GlobalElementID, _ *gpui.InspectorElementID, bounds gpui.Bounds[gpui.Pixels], _ *struct{}, state *textPrepaint, window *gpui.Window, cx *gpui.App) {
	if !state.ok || state.snap == nil {
		return
	}
	input, ok := e.input.Upgrade()
	if !ok {
		return
	}
	defer input.Release()
	if state.focused && !state.readOnly && !state.disabled {
		focus := input.Read(cx).focus.Clone()
		window.HandleInput(focus, gpui.NewElementInputHandler(bounds, input.Clone()), cx)
		focus.Release()
	}
	snap := state.snap
	originX := bounds.Left() - snap.scroll
	originY := bounds.Top() - snap.scrollY
	window.WithContentMask(gpui.Some(gpui.ContentMask[gpui.Pixels]{Bounds: bounds}), func(window *gpui.Window) struct{} {
		for _, q := range state.selections {
			window.PaintQuad(q)
		}
		if snap.multiline {
			y := originY
			for _, wl := range snap.wrappedLines {
				_ = wl.Paint(gpui.NewPoint(originX, y), snap.lineHeight, gpui.TextAlignLeft, gpui.None[gpui.Bounds[gpui.Pixels]](), window, cx)
				y += snap.lineHeight * gpui.Pixels(float32(len(wl.WrapBoundaries)+1))
			}
		} else {
			_ = snap.line.Paint(gpui.NewPoint(originX, bounds.Top()), bounds.Size.Height, gpui.TextAlignLeft, gpui.None[gpui.Pixels](), window, cx)
		}
		if q, ok := state.caret.Get(); ok {
			window.PaintQuad(q)
		}
		return struct{}{}
	})
	if state.selecting {
		registerDrag(e.input, window)
	}
	input.Update(cx, func(t *TextInput, _ *gpui.Context[TextInput]) {
		t.line = snap.line
		t.wrappedLines = snap.wrappedLines
		t.visLines = snap.visLines
		t.dmap = snap.dmap
		t.displayText = snap.displayText
		t.displayMask = t.mask
		t.lineText = snap.rawText
		t.hasLayout = true
		t.textBounds = bounds
		t.lineHeight = snap.lineHeight
		t.scroll = snap.scroll
		t.scrollY = snap.scrollY
		t.contentW = snap.contentW
		t.contentH = snap.contentH
		if len(snap.a11yRuns) > 0 {
			t.a11yRuns = snap.a11yRuns
		}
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
			t.dragTo(ev.Position, window, cx)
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
