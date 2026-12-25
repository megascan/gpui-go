package textinput

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

const maxA11yRunChars = 255

type displayMap struct {
	masked      bool
	rawLen      int
	dispLen     int
	rawOffsets  []int
	dispOffsets []int
}

func buildDisplay(raw string, mask rune) (string, displayMap) {
	if mask == 0 {
		return raw, displayMap{rawLen: len(raw), dispLen: len(raw)}
	}
	if raw == "" {
		return "", displayMap{masked: true}
	}
	gs := append(graphemes(raw), len(raw))
	maskStr := string(mask)
	var b strings.Builder
	b.Grow(len(gs) * len(maskStr))
	rawOffsets := make([]int, len(gs))
	dispOffsets := make([]int, len(gs))
	for i := 0; i < len(gs)-1; i++ {
		rawOffsets[i] = gs[i]
		dispOffsets[i] = b.Len()
		if raw[gs[i]:gs[i+1]] == "\n" {
			b.WriteByte('\n')
		} else {
			b.WriteString(maskStr)
		}
	}
	rawOffsets[len(gs)-1] = len(raw)
	dispOffsets[len(gs)-1] = b.Len()
	return b.String(), displayMap{
		masked:      true,
		rawLen:      len(raw),
		dispLen:     b.Len(),
		rawOffsets:  rawOffsets,
		dispOffsets: dispOffsets,
	}
}

func (d displayMap) rawToDisplay(rawIdx int) int {
	if !d.masked {
		return max(0, min(rawIdx, d.rawLen))
	}
	if len(d.rawOffsets) == 0 {
		return 0
	}
	rawIdx = max(0, min(rawIdx, d.rawLen))
	idx := sort.SearchInts(d.rawOffsets, rawIdx)
	if idx < len(d.rawOffsets) && d.rawOffsets[idx] == rawIdx {
		return d.dispOffsets[idx]
	}
	if idx == 0 {
		return d.dispOffsets[0]
	}
	return d.dispOffsets[idx-1]
}

func (d displayMap) displayToRaw(dispIdx int) int {
	if !d.masked {
		return max(0, min(dispIdx, d.dispLen))
	}
	if len(d.dispOffsets) == 0 {
		return 0
	}
	dispIdx = max(0, min(dispIdx, d.dispLen))
	idx := sort.SearchInts(d.dispOffsets, dispIdx)
	if idx < len(d.dispOffsets) && d.dispOffsets[idx] == dispIdx {
		return d.rawOffsets[idx]
	}
	if idx == 0 {
		return d.rawOffsets[0]
	}
	return d.rawOffsets[idx-1]
}

type a11yRunKey struct {
	line  int
	chunk int
}

type a11yRunEntry struct {
	id             a11y.NodeID
	charRawOffsets []int
}

type a11yCharInfo struct {
	dispStart int
	dispEnd   int
	rawStart  int
	byteLen   int
	x0        gpui.Pixels
	x1        gpui.Pixels
}

type lineXCursor struct {
	layout    *gpui.LineLayout
	runIdx    int
	glyphIdx  int
	lastIndex int
	unordered bool
}

func newLineXCursor(layout *gpui.LineLayout) lineXCursor {
	if layout == nil {
		return lineXCursor{}
	}
	unordered := false
	prev := 0
	first := true
outer:
	for _, run := range layout.Runs {
		for _, glyph := range run.Glyphs {
			if !first && glyph.Index < prev {
				unordered = true
				break outer
			}
			prev = glyph.Index
			first = false
		}
	}
	return lineXCursor{
		layout:    layout,
		unordered: unordered,
	}
}

func (c *lineXCursor) xForIndex(index int) gpui.Pixels {
	if c.layout == nil {
		return 0
	}
	if c.unordered || index < c.lastIndex {
		return c.layout.XForIndex(index)
	}
	c.lastIndex = index
	for c.runIdx < len(c.layout.Runs) {
		glyphs := c.layout.Runs[c.runIdx].Glyphs
		for c.glyphIdx < len(glyphs) {
			if glyphs[c.glyphIdx].Index >= index {
				return glyphs[c.glyphIdx].Position.X
			}
			c.glyphIdx++
		}
		c.runIdx++
		c.glyphIdx = 0
	}
	return c.layout.Width
}

type a11yRunCacheKey struct {
	firstID      a11y.NodeID
	multiline    bool
	rawText      string
	displayText  string
	masked       bool
	lineLayout   *gpui.LineLayout
	visLineCount int
	bounds       gpui.Bounds[gpui.Pixels]
	scroll       gpui.Pixels
	scrollY      gpui.Pixels
	lineHeight   gpui.Pixels
	scaleFactor  float32
}

type a11yRunCache struct {
	valid            bool
	key              a11yRunCacheKey
	wrappedLayouts   []*gpui.WrappedLineLayout
	unwrappedLayouts []*gpui.LineLayout
	nodes            []a11y.NodeEntry
	runs             []a11yRunEntry
}

func (c *a11yRunCache) invalidate() {
	if c == nil {
		return
	}
	c.valid = false
	c.key = a11yRunCacheKey{}
	c.wrappedLayouts = nil
	c.unwrappedLayouts = nil
	c.nodes = nil
	c.runs = nil
}

func (c *a11yRunCache) matches(key a11yRunCacheKey, wrappedLines []gpui.WrappedLine) bool {
	if !c.valid || c.key != key {
		return false
	}
	if key.multiline {
		if len(c.wrappedLayouts) != len(wrappedLines) || len(c.unwrappedLayouts) != len(wrappedLines) {
			return false
		}
		for i, wl := range wrappedLines {
			if wl.WrappedLineLayout != c.wrappedLayouts[i] || wl.UnwrappedLayout != c.unwrappedLayouts[i] {
				return false
			}
		}
	}
	return true
}

func (c *a11yRunCache) store(key a11yRunCacheKey, wrappedLines []gpui.WrappedLine, nodes []a11y.NodeEntry, runs []a11yRunEntry) {
	c.valid = true
	c.key = key
	if key.multiline {
		c.wrappedLayouts = make([]*gpui.WrappedLineLayout, len(wrappedLines))
		c.unwrappedLayouts = make([]*gpui.LineLayout, len(wrappedLines))
		for i, wl := range wrappedLines {
			c.wrappedLayouts[i] = wl.WrappedLineLayout
			c.unwrappedLayouts[i] = wl.UnwrappedLayout
		}
	} else {
		c.wrappedLayouts = nil
		c.unwrappedLayouts = nil
	}
	c.nodes = nodes
	c.runs = runs
}

func scaleA11yRect(left, top, right, bottom gpui.Pixels, scale float32) a11y.Rect {
	return a11y.Rect{
		X0: float64(float32(left) * scale),
		Y0: float64(float32(top) * scale),
		X1: float64(float32(right) * scale),
		Y1: float64(float32(bottom) * scale),
	}
}

func splitA11yChars(s string) []int {
	if s == "" {
		return nil
	}
	gs := append(graphemes(s), len(s))
	out := make([]int, 0, len(gs)-1)
	for i := 0; i < len(gs)-1; i++ {
		start, end := gs[i], gs[i+1]
		if end-start <= maxA11yRunChars {
			out = append(out, start)
			continue
		}
		for pos := start; pos < end; {
			out = append(out, pos)
			_, size := utf8.DecodeRuneInString(s[pos:end])
			if size <= 0 {
				size = 1
			}
			pos += size
		}
	}
	return out
}

func wordStartCharIndices(lineStr string, charByteStarts []int) []int {
	if lineStr == "" || len(charByteStarts) == 0 {
		return nil
	}
	ws := words(lineStr)
	if len(ws) == 0 {
		return nil
	}
	out := make([]int, 0, len(ws))
	for _, w := range ws {
		idx := sort.SearchInts(charByteStarts, w.start)
		if idx < len(charByteStarts) && charByteStarts[idx] == w.start {
			if len(out) == 0 || out[len(out)-1] != idx {
				out = append(out, idx)
			}
		}
	}
	return out
}

func buildA11yTextRuns(snap *frameSnapshot, builder *gpui.A11ySubtreeBuilder, cache *a11yRunCache) {
	if !snap.ok {
		return
	}
	parent := builder.ParentNode()
	parent.SetTextDirection(a11y.TextDirectionLeftToRight)
	scale := snap.scaleFactor
	if scale <= 0 {
		scale = 1
	}
	lineHeight := snap.lineHeight
	if lineHeight <= 0 {
		lineHeight = snap.bounds.Size.Height
	}
	if snap.rawText == "" {
		cache.invalidate()
		id := builder.SyntheticNodeID(a11yRunKey{line: 0, chunk: 0})
		node := a11y.NewNode(a11y.RoleTextRun)
		node.SetValue("")
		node.SetBounds(scaleA11yRect(snap.bounds.Left(), snap.bounds.Top(), snap.bounds.Left(), snap.bounds.Top()+lineHeight, scale))
		node.SetCharacterLengths([]uint8{})
		node.SetCharacterPositions([]float32{})
		node.SetCharacterWidths([]float32{})
		builder.PushChild(id, node)
		snap.a11yRuns = []a11yRunEntry{{id: id, charRawOffsets: []int{0}}}
		pos := a11y.TextPosition{Node: id, CharacterIndex: 0}
		parent.SetTextSelection(a11y.TextSelection{Anchor: pos, Focus: pos})
		return
	}

	useMultiline := snap.multiline && len(snap.visLines) > 0
	cacheable := false
	if cache != nil {
		if useMultiline {
			cacheable = len(snap.wrappedLines) > 0
			for _, wl := range snap.wrappedLines {
				if wl.WrappedLineLayout == nil || wl.UnwrappedLayout == nil {
					cacheable = false
					break
				}
			}
		} else {
			cacheable = snap.line.LineLayout != nil
		}
	}

	var cacheKey a11yRunCacheKey
	if cacheable {
		cacheKey = a11yRunCacheKey{
			firstID:      builder.SyntheticNodeID(a11yRunKey{line: 0, chunk: 0}),
			multiline:    useMultiline,
			rawText:      snap.rawText,
			displayText:  snap.displayText,
			masked:       snap.dmap.masked,
			visLineCount: len(snap.visLines),
			bounds:       snap.bounds,
			scroll:       snap.scroll,
			scrollY:      snap.scrollY,
			lineHeight:   lineHeight,
			scaleFactor:  scale,
		}
		if !useMultiline {
			cacheKey.lineLayout = snap.line.LineLayout
		}
		if cache.matches(cacheKey, snap.wrappedLines) {
			for _, entry := range cache.nodes {
				builder.PushChild(entry.ID, entry.Node)
			}
			snap.a11yRuns = cache.runs
			if len(cache.runs) > 0 {
				anchorPos := a11yPosForRawOffset(cache.runs, snap.anchor)
				focusPos := a11yPosForRawOffset(cache.runs, snap.head)
				parent.SetTextSelection(a11y.TextSelection{Anchor: anchorPos, Focus: focusPos})
			}
			return
		}
	} else if cache != nil {
		cache.invalidate()
	}

	var runs []a11yRunEntry
	var cachedNodes []a11y.NodeEntry
	pushChild := func(id a11y.NodeID, node a11y.Node) {
		builder.PushChild(id, node)
		if cacheable {
			cachedNodes = append(cachedNodes, a11y.NodeEntry{ID: id, Node: node})
		}
	}

	originX := snap.bounds.Left() - snap.scroll
	originY := snap.bounds.Top() - snap.scrollY

	emitLine := func(lineIdx int, dispStart, dispEnd int, hasNewline bool, lineY, lineWidth gpui.Pixels, xAt func(dispIdx int) gpui.Pixels) {
		lineStr := snap.displayText[dispStart:dispEnd]
		starts := splitA11yChars(lineStr)
		chars := make([]a11yCharInfo, 0, len(starts)+1)
		var x0 gpui.Pixels
		if len(starts) > 0 {
			x0 = xAt(dispStart + starts[0])
		}
		for i, relStart := range starts {
			relEnd := len(lineStr)
			if i+1 < len(starts) {
				relEnd = starts[i+1]
			}
			ds := dispStart + relStart
			de := dispStart + relEnd
			x1 := xAt(de)
			clampedX1 := x1
			if clampedX1 < x0 {
				clampedX1 = x0
			}
			chars = append(chars, a11yCharInfo{
				dispStart: ds,
				dispEnd:   de,
				rawStart:  snap.dmap.displayToRaw(ds),
				byteLen:   de - ds,
				x0:        x0,
				x1:        clampedX1,
			})
			x0 = x1
		}
		lineEndDisp := dispEnd
		if hasNewline {
			chars = append(chars, a11yCharInfo{
				dispStart: dispEnd,
				dispEnd:   dispEnd + 1,
				rawStart:  snap.dmap.displayToRaw(dispEnd),
				byteLen:   1,
				x0:        lineWidth,
				x1:        lineWidth,
			})
			lineEndDisp = dispEnd + 1
		}
		lineEndRaw := snap.dmap.displayToRaw(lineEndDisp)

		if len(chars) == 0 {
			id := builder.SyntheticNodeID(a11yRunKey{line: lineIdx, chunk: 0})
			node := a11y.NewNode(a11y.RoleTextRun)
			node.SetValue("")
			node.SetBounds(scaleA11yRect(originX, originY+lineY, originX, originY+lineY+lineHeight, scale))
			node.SetCharacterLengths([]uint8{})
			node.SetCharacterPositions([]float32{})
			node.SetCharacterWidths([]float32{})
			pushChild(id, node)
			runs = append(runs, a11yRunEntry{
				id:             id,
				charRawOffsets: []int{snap.dmap.displayToRaw(dispStart)},
			})
			return
		}

		wsIdx := wordStartCharIndices(lineStr, starts)
		numChunks := (len(chars) + maxA11yRunChars - 1) / maxA11yRunChars
		chunkIDs := make([]a11y.NodeID, numChunks)
		for c := range numChunks {
			chunkIDs[c] = builder.SyntheticNodeID(a11yRunKey{line: lineIdx, chunk: c})
		}

		wsCursor := 0
		for c := range numChunks {
			cStart := c * maxA11yRunChars
			cEnd := min(cStart+maxA11yRunChars, len(chars))
			n := cEnd - cStart
			baseX := chars[cStart].x0
			maxX := baseX
			lengths := make([]uint8, n)
			positions := make([]float32, n)
			widths := make([]float32, n)
			rawOffs := make([]int, n+1)
			for i := range n {
				ch := chars[cStart+i]
				if ch.x1 > maxX {
					maxX = ch.x1
				}
				lengths[i] = uint8(ch.byteLen)
				positions[i] = float32(ch.x0-baseX) * scale
				widths[i] = float32(ch.x1-ch.x0) * scale
				rawOffs[i] = ch.rawStart
			}
			if cEnd < len(chars) {
				rawOffs[n] = chars[cEnd].rawStart
			} else {
				rawOffs[n] = lineEndRaw
			}

			for wsCursor < len(wsIdx) && wsIdx[wsCursor] < cStart {
				wsCursor++
			}
			var chunkWords []uint8
			for wsCursor < len(wsIdx) && wsIdx[wsCursor] < cEnd {
				chunkWords = append(chunkWords, uint8(wsIdx[wsCursor]-cStart))
				wsCursor++
			}

			node := a11y.NewNode(a11y.RoleTextRun)
			node.SetValue(snap.displayText[chars[cStart].dispStart:chars[cEnd-1].dispEnd])
			node.SetBounds(scaleA11yRect(originX+baseX, originY+lineY, originX+maxX, originY+lineY+lineHeight, scale))
			node.SetCharacterLengths(lengths)
			node.SetCharacterPositions(positions)
			node.SetCharacterWidths(widths)
			if len(chunkWords) > 0 {
				node.SetWordStarts(chunkWords)
			}
			if c > 0 {
				node.SetPreviousOnLine(chunkIDs[c-1])
			}
			if c+1 < numChunks {
				node.SetNextOnLine(chunkIDs[c+1])
			}
			pushChild(chunkIDs[c], node)
			runs = append(runs, a11yRunEntry{
				id:             chunkIDs[c],
				charRawOffsets: rawOffs,
			})
		}
	}

	if useMultiline {
		curPara := -1
		var cursor lineXCursor
		for idx, vl := range snap.visLines {
			if vl.paraIdx != curPara {
				curPara = vl.paraIdx
				cursor = newLineXCursor(snap.wrappedLines[vl.paraIdx].UnwrappedLayout)
			}
			paraStart := vl.dispStart - vl.localStart
			startX := vl.startX
			emitLine(idx, vl.dispStart, vl.dispEnd, vl.hasNewline, vl.y, vl.width, func(dispIdx int) gpui.Pixels {
				if cursor.layout == nil {
					return 0
				}
				return cursor.xForIndex(dispIdx-paraStart) - startX
			})
		}
	} else {
		line := snap.line
		cursor := newLineXCursor(line.LineLayout)
		emitLine(0, 0, len(snap.displayText), false, 0, line.Width(), func(dispIdx int) gpui.Pixels {
			return cursor.xForIndex(dispIdx)
		})
	}

	if cacheable {
		cache.store(cacheKey, snap.wrappedLines, cachedNodes, runs)
	}
	snap.a11yRuns = runs
	if len(runs) > 0 {
		anchorPos := a11yPosForRawOffset(runs, snap.anchor)
		focusPos := a11yPosForRawOffset(runs, snap.head)
		parent.SetTextSelection(a11y.TextSelection{Anchor: anchorPos, Focus: focusPos})
	}
}

func a11yPosForRawOffset(runs []a11yRunEntry, rawOff int) a11y.TextPosition {
	for i, run := range runs {
		lastIdx := len(run.charRawOffsets) - 1
		if rawOff < run.charRawOffsets[0] {
			return a11y.TextPosition{Node: run.id, CharacterIndex: 0}
		}
		if rawOff < run.charRawOffsets[lastIdx] || i == len(runs)-1 {
			idx := sort.SearchInts(run.charRawOffsets, rawOff)
			if idx > lastIdx {
				idx = lastIdx
			}
			if idx > 0 && run.charRawOffsets[idx] > rawOff {
				idx--
			}
			return a11y.TextPosition{Node: run.id, CharacterIndex: idx}
		}
	}
	return a11y.TextPosition{}
}

func rawOffsetForA11yPos(runs []a11yRunEntry, pos a11y.TextPosition) (int, bool) {
	for _, run := range runs {
		if run.id == pos.Node {
			if len(run.charRawOffsets) == 0 {
				return 0, true
			}
			idx := max(0, min(pos.CharacterIndex, len(run.charRawOffsets)-1))
			return run.charRawOffsets[idx], true
		}
	}
	return 0, false
}
