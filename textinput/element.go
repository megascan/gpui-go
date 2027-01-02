package textinput

import (
	"sort"
	"strings"

	"github.com/megascan/gpui-go"
)

type multilineLayoutKey struct {
	renderText   string
	fontID       gpui.FontID
	fontSize     gpui.Pixels
	lineHeight   gpui.Pixels
	color        gpui.Hsla
	hasWrapWidth bool
	wrapWidth    gpui.Pixels
	scaleFactor  float32
	hasMarked    bool
	markedStart  int
	markedEnd    int
}

type multilineLayoutCache struct {
	valid              bool
	key                multilineLayoutKey
	wrappedLines       []gpui.WrappedLine
	visLines           []visualLine
	paraY              []gpui.Pixels
	contentW           gpui.Pixels
	contentH           gpui.Pixels
	shapeCount         int
	buildVisCount      int
	lastPaintedFirst   int
	lastPaintedEnd     int
	lastSelectionCount int
}

func (c *multilineLayoutCache) getOrBuild(key multilineLayoutKey, font gpui.Font, window *gpui.Window) ([]gpui.WrappedLine, []visualLine, []gpui.Pixels, gpui.Pixels, gpui.Pixels) {
	if c.valid && c.key == key {
		return c.wrappedLines, c.visLines, c.paraY, c.contentW, c.contentH
	}
	var runs []gpui.TextRun
	if key.renderText != "" {
		run := gpui.TextRun{Len: len(key.renderText), Font: font, Color: key.color}
		if key.hasMarked {
			runs = markedRuns(len(key.renderText), key.markedStart, key.markedEnd, run)
		} else {
			runs = []gpui.TextRun{run}
		}
	}
	wrapWidth := gpui.None[gpui.Pixels]()
	if key.hasWrapWidth {
		wrapWidth = gpui.Some(key.wrapWidth)
	}
	c.shapeCount++
	wrapped, _ := window.TextSystem().ShapeText(gpui.SharedString(key.renderText), key.fontSize, runs, wrapWidth, gpui.None[int]())
	c.buildVisCount++
	visLines, paraY, contentW, contentH := buildVisualLines(wrapped, key.lineHeight)
	c.valid = true
	c.key = key
	c.wrappedLines = wrapped
	c.visLines = visLines
	c.paraY = paraY
	c.contentW = contentW
	c.contentH = contentH
	return wrapped, visLines, paraY, contentW, contentH
}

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
	ok             bool
	multiline      bool
	rawText        string
	displayText    string
	dmap           displayMap
	line           gpui.ShapedLine
	wrappedLines   []gpui.WrappedLine
	visLines       []visualLine
	paraY          []gpui.Pixels
	multilineCache *multilineLayoutCache
	lineHeight     gpui.Pixels
	bounds         gpui.Bounds[gpui.Pixels]
	scroll         gpui.Pixels
	scrollY        gpui.Pixels
	contentW       gpui.Pixels
	contentH       gpui.Pixels
	scaleFactor    float32
	anchor         int
	head           int
	a11yRuns       []a11yRunEntry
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
		multiline        bool
		noSoftWrap       bool
		mask             rune
		rawText          string
		displayText      string
		placeholder      string
		caretW           gpui.Pixels
		textColor        gpui.Option[gpui.Hsla]
		placeholderColor gpui.Option[gpui.Hsla]
		hasMarked        bool
		markedStart      int
		markedEnd        int
		cache            *multilineLayoutCache
	}
	info, err := e.input.ReadWith(cx, func(t *TextInput, _ *gpui.App) layoutInfo {
		raw := t.model.Text()
		disp := ""
		var dmap displayMap
		if t.multiline && raw != "" {
			disp, dmap = t.cachedDisplay(raw)
		}
		hasMarked := false
		markedStart, markedEnd := 0, 0
		if t.multiline && raw != "" {
			if s, end, ok := t.model.Marked(); ok {
				hasMarked = true
				markedStart = dmap.rawToDisplay(s)
				markedEnd = dmap.rawToDisplay(end)
			}
		}
		return layoutInfo{
			multiline:        t.multiline,
			noSoftWrap:       t.noSoftWrap,
			mask:             t.mask,
			rawText:          raw,
			displayText:      disp,
			placeholder:      t.placeholder,
			caretW:           t.caretWidth(),
			textColor:        t.style.TextColor,
			placeholderColor: t.style.PlaceholderColor,
			hasMarked:        hasMarked,
			markedStart:      markedStart,
			markedEnd:        markedEnd,
			cache:            t.multilineCache,
		}
	})
	style := gpui.DefaultStyle()
	style.FlexGrow = 1
	style.FlexShrink = 1
	style.MinSize.Width = gpui.Px(0).ToLength()
	if err != nil || !info.multiline {
		style.Size.Height = window.LineHeight().ToLength()
		return window.RequestLayout(style, nil, cx), struct{}{}
	}
	style.MinSize.Height = gpui.Px(0).ToLength()
	textStyle := window.TextStyle()
	fontSize := textStyle.FontSize.ToPixels(window.RemSize())
	font := textStyle.Font()
	fontID := window.TextSystem().ResolveFont(font)
	lineHeight := window.LineHeight()
	scaleFactor := window.ScaleFactor()
	textColor := textStyle.Color
	if c, ok := info.textColor.Get(); ok {
		textColor = c
	}
	renderText := info.rawText
	color := textColor
	if renderText == "" {
		renderText = info.placeholder
		color = info.placeholderColor.UnwrapOr(textColor.Opacity(0.5))
	} else if info.mask != 0 {
		renderText = info.displayText
	}
	baseKey := multilineLayoutKey{
		renderText:  renderText,
		fontID:      fontID,
		fontSize:    fontSize,
		lineHeight:  lineHeight,
		color:       color,
		scaleFactor: scaleFactor,
		hasMarked:   info.hasMarked,
		markedStart: info.markedStart,
		markedEnd:   info.markedEnd,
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
		if !info.noSoftWrap && hasW && width > info.caretW && renderText != "" && info.cache != nil {
			key := baseKey
			key.hasWrapWidth = true
			key.wrapWidth = width - info.caretW
			wrapped, _, _, _, contentH := info.cache.getOrBuild(key, font, window)
			if len(wrapped) > 0 {
				return gpui.NewSize(width, max(lineHeight, contentH))
			}
		}
		if info.noSoftWrap && info.cache != nil && info.cache.valid && info.cache.key == baseKey {
			return gpui.NewSize(width, max(lineHeight, info.cache.contentH))
		}
		totalLines := strings.Count(renderText, "\n") + 1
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

func buildVisualLines(wrappedLines []gpui.WrappedLine, lineHeight gpui.Pixels) ([]visualLine, []gpui.Pixels, gpui.Pixels, gpui.Pixels) {
	totalVis := 0
	for _, wl := range wrappedLines {
		totalVis += len(wl.WrapBoundaries) + 1
	}
	vis := make([]visualLine, 0, totalVis)
	paraY := make([]gpui.Pixels, len(wrappedLines)+1)
	var maxW gpui.Pixels
	dispOff := 0
	for p, wl := range wrappedLines {
		paraY[p] = lineHeight * gpui.Pixels(float32(len(vis)))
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
	paraY[len(wrappedLines)] = lineHeight * gpui.Pixels(float32(len(vis)))
	totalH := lineHeight * gpui.Pixels(float32(max(1, len(vis))))
	return vis, paraY, maxW, totalH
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
	i := sort.Search(len(visLines), func(i int) bool {
		vl := visLines[i]
		isParaEnd := vl.hasNewline || i == len(visLines)-1 || visLines[i+1].paraIdx != vl.paraIdx
		return dispIdx < vl.dispEnd || (dispIdx == vl.dispEnd && isParaEnd)
	})
	if i < len(visLines) {
		return i, xInVisualLine(visLines[i], wrappedLines, dispIdx)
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
		color = t.style.PlaceholderColor.UnwrapOr(textColor.Opacity(0.5))
	}
	font := style.Font()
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
		hasMarked := false
		markedStart, markedEnd := 0, 0
		if s, end, marked := t.model.Marked(); marked && raw != "" {
			hasMarked = true
			markedStart = dmap.rawToDisplay(s)
			markedEnd = dmap.rawToDisplay(end)
		}
		return t.prepaintMultiline(bounds, renderText, font, fontSize, color, textColor, lineHeight, caretW, hasMarked, markedStart, markedEnd, focused, window, cx, snap)
	}

	run := gpui.TextRun{Len: len(renderText), Font: font, Color: color}
	runs := []gpui.TextRun{run}
	if s, end, marked := t.model.Marked(); marked && raw != "" {
		runs = markedRuns(len(display), dmap.rawToDisplay(s), dmap.rawToDisplay(end), run)
	}
	if renderText == "" {
		runs = nil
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
		selColor := t.style.SelectionColor.UnwrapOr(textColor.Opacity(0.25))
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
	font gpui.Font,
	fontSize gpui.Pixels,
	color gpui.Hsla,
	textColor gpui.Hsla,
	lineHeight gpui.Pixels,
	caretW gpui.Pixels,
	hasMarked bool,
	markedStart int,
	markedEnd int,
	focused bool,
	window *gpui.Window,
	cx *gpui.App,
	snap *frameSnapshot,
) textPrepaint {
	cache := t.multilineCache
	if cache == nil {
		cache = &multilineLayoutCache{}
	}
	key := multilineLayoutKey{
		renderText:  renderText,
		fontID:      window.TextSystem().ResolveFont(font),
		fontSize:    fontSize,
		lineHeight:  lineHeight,
		color:       color,
		scaleFactor: snap.scaleFactor,
		hasMarked:   hasMarked,
		markedStart: markedStart,
		markedEnd:   markedEnd,
	}
	if !t.noSoftWrap && bounds.Size.Width > caretW {
		key.hasWrapWidth = true
		key.wrapWidth = bounds.Size.Width - caretW
	}
	wrapped, visLines, paraY, contentW, contentH := cache.getOrBuild(key, font, window)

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
	snap.paraY = paraY
	snap.multilineCache = cache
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
		cache.lastSelectionCount = 0
		return state
	}
	originX := bounds.Left() - scrollX
	originY := bounds.Top() - scrollY
	if s, end := t.model.Selection(); s < end && snap.rawText != "" && len(visLines) > 0 {
		selColor := t.style.SelectionColor.UnwrapOr(textColor.Opacity(0.25))
		ds, de := snap.dmap.rawToDisplay(s), snap.dmap.rawToDisplay(end)
		clipBounds := bounds.Intersect(window.ContentMask().Bounds)
		if clipBounds.Size.Height > 0 {
			viewTop := clipBounds.Top() - originY
			viewBottom := clipBounds.Bottom() - originY
			firstVis := 0
			if lineHeight > 0 {
				firstVis = sort.Search(len(visLines), func(i int) bool {
					return visLines[i].y+lineHeight > viewTop
				})
			}
			for i := firstVis; i < len(visLines); i++ {
				vl := visLines[i]
				if lineHeight > 0 && vl.y >= viewBottom {
					break
				}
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
		}
	} else if t.caretOn || cx.ReduceMotion() {
		caretColor := t.style.CaretColor.UnwrapOr(textColor)
		x := min(originX+caretX, bounds.Right()-caretW)
		state.caret = gpui.Some(gpui.NewFill(gpui.NewBounds(
			gpui.NewPoint(x, originY+caretY),
			gpui.NewSize(caretW, lineHeight),
		), caretColor.ToBackground()))
	}
	cache.lastSelectionCount = len(state.selections)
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
			clipBounds := window.ContentMask().Bounds
			first, end := 0, 0
			if clipBounds.Size.Height > 0 && len(snap.wrappedLines) > 0 {
				if snap.lineHeight > 0 && len(snap.paraY) == len(snap.wrappedLines)+1 {
					first = sort.Search(len(snap.wrappedLines), func(i int) bool {
						return originY+snap.paraY[i+1] > clipBounds.Top()
					})
					end = first
					for p := first; p < len(snap.wrappedLines); p++ {
						y := originY + snap.paraY[p]
						if y >= clipBounds.Bottom() {
							break
						}
						_ = snap.wrappedLines[p].Paint(gpui.NewPoint(originX, y), snap.lineHeight, gpui.TextAlignLeft, gpui.None[gpui.Bounds[gpui.Pixels]](), window, cx)
						end = p + 1
					}
				} else {
					y := originY
					first = len(snap.wrappedLines)
					for p, wl := range snap.wrappedLines {
						paraH := snap.lineHeight * gpui.Pixels(float32(len(wl.WrapBoundaries)+1))
						if y+paraH > clipBounds.Top() && (snap.lineHeight <= 0 || y < clipBounds.Bottom()) {
							if first == len(snap.wrappedLines) {
								first = p
							}
							_ = wl.Paint(gpui.NewPoint(originX, y), snap.lineHeight, gpui.TextAlignLeft, gpui.None[gpui.Bounds[gpui.Pixels]](), window, cx)
							end = p + 1
						}
						y += paraH
						if snap.lineHeight > 0 && y >= clipBounds.Bottom() {
							break
						}
					}
					if first > end {
						first = end
					}
				}
			}
			if snap.multilineCache != nil {
				snap.multilineCache.lastPaintedFirst = first
				snap.multilineCache.lastPaintedEnd = end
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
