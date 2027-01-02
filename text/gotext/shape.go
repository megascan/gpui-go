package gotext

import (
	"container/list"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/bidi"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/harfbuzz"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/segmenter"
)

const (
	fontMatchesCacheSizeLimit = 256
	maxFontCacheEntries       = 24
	maxFontCacheBytes         = 24 << 20
)

type fontFeature struct {
	tag   [4]byte
	value uint32
}

type attrs struct {
	family   string
	stretch  uint16
	style    faceStyle
	weight   uint16
	features []fontFeature
	metadata int
}

func defaultAttrs() attrs {
	return attrs{family: "Arial", stretch: stretchNormal, style: faceStyleNormal, weight: weightNormal}
}

func (a *attrs) compatible(other *attrs) bool {
	return a.family == other.family && a.stretch == other.stretch && a.style == other.style && a.weight == other.weight && slices.Equal(a.features, other.features)
}

type matchAttrs struct {
	family  string
	stretch uint16
	style   faceStyle
	weight  uint16
}

func (a *attrs) matchKey() matchAttrs {
	return matchAttrs{family: a.family, stretch: a.stretch, style: a.style, weight: a.weight}
}

type attrsSpan struct {
	start, end int
	attrs      attrs
}

type attrsList struct {
	defaults attrs
	spans    []attrsSpan
}

func (l *attrsList) addSpan(start, end int, a attrs) {
	if start >= end {
		return
	}
	kept := l.spans[:0]
	var tail []attrsSpan
	for _, s := range l.spans {
		if s.end <= start || s.start >= end {
			kept = append(kept, s)
			continue
		}
		if s.start < start {
			kept = append(kept, attrsSpan{s.start, start, s.attrs})
		}
		if s.end > end {
			tail = append(tail, attrsSpan{end, s.end, s.attrs})
		}
	}
	kept = append(kept, attrsSpan{start, end, a})
	kept = append(kept, tail...)
	slices.SortFunc(kept, func(x, y attrsSpan) int { return x.start - y.start })
	l.spans = kept
}

func (l *attrsList) getSpan(index int) *attrs {
	for i := range l.spans {
		if l.spans[i].start <= index && index < l.spans[i].end {
			return &l.spans[i].attrs
		}
	}
	return &l.defaults
}

type fontMatchKey struct {
	notEmoji           bool
	fontWeightDiff     uint16
	fontStretchDiff    uint16
	fontStyleDiff      uint8
	fontWeight         uint16
	fontStretch        uint16
	id                 faceID
	variableWeightMatc bool
}

func absDiff(a, b uint16) uint16 {
	if a > b {
		return a - b
	}
	return b - a
}

func newFontMatchKey(a matchAttrs, face *faceInfo) fontMatchKey {
	var styleDiff uint8
	switch {
	case a.style == face.style:
		styleDiff = 0
	case a.style != faceStyleNormal && face.style != faceStyleNormal:
		styleDiff = 1
	default:
		styleDiff = 2
	}
	return fontMatchKey{
		notEmoji:        !strings.Contains(face.postScriptName, "Emoji"),
		fontWeightDiff:  absDiff(a.weight, face.weight),
		fontStretchDiff: absDiff(a.stretch, face.stretch),
		fontStyleDiff:   styleDiff,
		fontWeight:      face.weight,
		fontStretch:     face.stretch,
		id:              face.id,
	}
}

func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	default:
		return 1
	}
}

func (k fontMatchKey) cmp(o fontMatchKey) int {
	if c := boolCmp(k.notEmoji, o.notEmoji); c != 0 {
		return c
	}
	for _, pair := range [][2]int{
		{int(k.fontWeightDiff), int(o.fontWeightDiff)},
		{int(k.fontStretchDiff), int(o.fontStretchDiff)},
		{int(k.fontStyleDiff), int(o.fontStyleDiff)},
		{int(k.fontWeight), int(o.fontWeight)},
		{int(k.fontStretch), int(o.fontStretch)},
		{int(k.id), int(o.id)},
	} {
		if pair[0] != pair[1] {
			if pair[0] < pair[1] {
				return -1
			}
			return 1
		}
	}
	return boolCmp(k.variableWeightMatc, o.variableWeightMatc)
}

type cachedCosmicFont struct {
	id    faceID
	font  *cosmicFont
	bytes int
}

type fontSystem struct {
	db                fontDatabase
	locale            string
	fontCacheMu       sync.Mutex
	fontCache         map[faceID]*list.Element
	fontCacheLRU      *list.List
	fontCacheBytes    int
	unloadableFaces   map[faceID]struct{}
	fontMatchesCache  map[matchAttrs][]fontMatchKey
	buffer            *harfbuzz.Buffer
	runes             []rune
	offsets           []int
	features          []harfbuzz.Feature
	scriptsScratch    []language.Script
	shapeFallbackHook func(startRun, endRun int)
}

func newFontSystem(locale string) *fontSystem {
	return &fontSystem{
		locale:           locale,
		fontCache:        map[faceID]*list.Element{},
		fontCacheLRU:     list.New(),
		unloadableFaces:  map[faceID]struct{}{},
		fontMatchesCache: map[matchAttrs][]fontMatchKey{},
		buffer:           harfbuzz.NewBuffer(),
	}
}

func systemLocale() string {
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		if i := strings.IndexAny(value, ".@"); i >= 0 {
			value = value[:i]
		}
		if value == "" || value == "C" || value == "POSIX" {
			continue
		}
		return strings.ReplaceAll(value, "_", "-")
	}
	return "en-US"
}

func (fs *fontSystem) dbMut() *fontDatabase {
	clear(fs.fontMatchesCache)
	return &fs.db
}

func (fs *fontSystem) ensureFontCacheLocked() {
	if fs.fontCache == nil {
		fs.fontCache = map[faceID]*list.Element{}
	}
	if fs.fontCacheLRU == nil {
		fs.fontCacheLRU = list.New()
	}
	if fs.unloadableFaces == nil {
		fs.unloadableFaces = map[faceID]struct{}{}
	}
}

func (fs *fontSystem) getFont(id faceID) (*cosmicFont, bool) {
	fs.fontCacheMu.Lock()
	fs.ensureFontCacheLocked()
	if _, bad := fs.unloadableFaces[id]; bad {
		fs.fontCacheMu.Unlock()
		return nil, false
	}
	if elem, ok := fs.fontCache[id]; ok {
		fs.fontCacheLRU.MoveToFront(elem)
		f := elem.Value.(*cachedCosmicFont).font
		fs.fontCacheMu.Unlock()
		return f, true
	}
	fs.fontCacheMu.Unlock()

	f, estBytes, ok := newCosmicFontWithSize(&fs.db, id)

	fs.fontCacheMu.Lock()
	defer fs.fontCacheMu.Unlock()
	fs.ensureFontCacheLocked()
	if _, bad := fs.unloadableFaces[id]; bad {
		return nil, false
	}
	if elem, exists := fs.fontCache[id]; exists {
		fs.fontCacheLRU.MoveToFront(elem)
		return elem.Value.(*cachedCosmicFont).font, true
	}
	if !ok {
		fs.unloadableFaces[id] = struct{}{}
		return nil, false
	}
	elem := fs.fontCacheLRU.PushFront(&cachedCosmicFont{id: id, font: f, bytes: estBytes})
	fs.fontCache[id] = elem
	fs.fontCacheBytes += estBytes
	for fs.fontCacheLRU.Len() > maxFontCacheEntries || (fs.fontCacheBytes > maxFontCacheBytes && fs.fontCacheLRU.Len() > 1) {
		back := fs.fontCacheLRU.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*cachedCosmicFont)
		fs.fontCacheBytes -= evicted.bytes
		delete(fs.fontCache, evicted.id)
		fs.fontCacheLRU.Remove(back)
	}
	return f, true
}

func (fs *fontSystem) faceSupportsAnyRune(id faceID, runes []rune) bool {
	if len(runes) == 0 {
		return true
	}
	fs.fontCacheMu.Lock()
	fs.ensureFontCacheLocked()
	if _, bad := fs.unloadableFaces[id]; bad {
		fs.fontCacheMu.Unlock()
		return false
	}
	if elem, ok := fs.fontCache[id]; ok {
		f := elem.Value.(*cachedCosmicFont).font
		fs.fontCacheMu.Unlock()
		for _, ch := range runes {
			if f.charmap(ch) != 0 {
				return true
			}
		}
		return false
	}
	fs.fontCacheMu.Unlock()

	covered, ok := fs.db.faceCmapCoversAny(id, runes)
	if !ok {
		fs.fontCacheMu.Lock()
		fs.ensureFontCacheLocked()
		fs.unloadableFaces[id] = struct{}{}
		fs.fontCacheMu.Unlock()
		return false
	}
	return covered
}

func (fs *fontSystem) getFontMatches(a *attrs) []fontMatchKey {
	if len(fs.fontMatchesCache) >= fontMatchesCacheSizeLimit {
		clear(fs.fontMatchesCache)
	}
	key := a.matchKey()
	if keys, ok := fs.fontMatchesCache[key]; ok {
		return keys
	}
	keys := make([]fontMatchKey, 0, len(fs.db.faces))
	for i := range fs.db.faces {
		keys = append(keys, newFontMatchKey(key, &fs.db.faces[i]))
	}
	slices.SortStableFunc(keys, fontMatchKey.cmp)
	if id, ok := fs.db.query(a.family, a.weight, a.stretch, a.style); ok {
		if i := slices.IndexFunc(keys, func(k fontMatchKey) bool { return k.id == id }); i >= 0 {
			k := keys[i]
			keys = slices.Delete(keys, i, i+1)
			keys = slices.Insert(keys, 0, k)
		} else if face, ok := fs.db.face(id); ok {
			keys = slices.Insert(keys, 0, newFontMatchKey(key, face))
		}
	}
	fs.fontMatchesCache[key] = keys
	return keys
}

type fontFallbackIter struct {
	fs            *fontSystem
	keys          []fontMatchKey
	defaultFamily string
	defaultI      int
	scripts       []language.Script
	scriptI       [2]int
	commonI       int
	otherI        int
	end           bool
}

func newFontFallbackIter(fs *fontSystem, keys []fontMatchKey, defaultFamily string, scripts []language.Script) *fontFallbackIter {
	return &fontFallbackIter{fs: fs, keys: keys, defaultFamily: defaultFamily, scripts: scripts}
}

func (it *fontFallbackIter) faceContainsFamily(id faceID, family string) bool {
	face, ok := it.fs.db.face(id)
	return ok && face.hasFamily(family)
}

func (it *fontFallbackIter) next() (*cosmicFont, bool) {
	return it.nextWhere(nil)
}

func (it *fontFallbackIter) nextForRunes(runes []rune) (*cosmicFont, bool) {
	return it.nextWhere(runes)
}

func (it *fontFallbackIter) nextWhere(runes []rune) (*cosmicFont, bool) {
	accept := func(id faceID) (*cosmicFont, bool) {
		if len(runes) > 0 && !it.fs.faceSupportsAnyRune(id, runes) {
			return nil, false
		}
		return it.fs.getFont(id)
	}
	if it.defaultI < 1 {
		it.defaultI++
		for _, k := range it.keys {
			if (k.fontWeightDiff == 0 || k.variableWeightMatc) && it.faceContainsFamily(k.id, it.defaultFamily) {
				if f, ok := accept(k.id); ok {
					return f, true
				}
				break
			}
		}
	}
	fromFamilies := func(family string) (*cosmicFont, bool) {
		for _, k := range it.keys {
			if (k.fontWeightDiff == 0 || k.variableWeightMatc) && it.faceContainsFamily(k.id, family) {
				if f, ok := accept(k.id); ok {
					return f, true
				}
			}
		}
		return nil, false
	}
	for it.scriptI[0] < len(it.scripts) {
		families := scriptFallback(it.scripts[it.scriptI[0]], it.fs.locale)
		for it.scriptI[1] < len(families) {
			family := families[it.scriptI[1]]
			it.scriptI[1]++
			if f, ok := fromFamilies(family); ok {
				return f, true
			}
		}
		it.scriptI[0]++
		it.scriptI[1] = 0
	}
	common := commonFallback()
	for it.commonI < len(common) {
		family := common[it.commonI]
		it.commonI++
		if f, ok := fromFamilies(family); ok {
			return f, true
		}
	}
	forbidden := forbiddenFallback()
	for it.otherI < len(it.keys) {
		id := it.keys[it.otherI].id
		it.otherI++
		allowed := true
		for _, family := range forbidden {
			if it.faceContainsFamily(id, family) {
				allowed = false
			}
		}
		if allowed {
			if f, ok := accept(id); ok {
				return f, true
			}
		}
	}
	it.end = true
	return nil, false
}

type shapeGlyph struct {
	start, end int
	xAdvance   float32
	yAdvance   float32
	xOffset    float32
	yOffset    float32
	ascent     float32
	descent    float32
	fontID     faceID
	glyphID    uint16
	metadata   int
}

func (g *shapeGlyph) width(fontSize float32) float32 {
	return float32(fontSize * g.xAdvance)
}

func (fs *fontSystem) markUnloadable(id faceID) {
	fs.fontCacheMu.Lock()
	fs.ensureFontCacheLocked()
	if elem, ok := fs.fontCache[id]; ok {
		entry := elem.Value.(*cachedCosmicFont)
		fs.fontCacheBytes -= entry.bytes
		fs.fontCacheLRU.Remove(elem)
		delete(fs.fontCache, id)
	}
	fs.unloadableFaces[id] = struct{}{}
	fs.fontCacheMu.Unlock()
	fs.buffer = harfbuzz.NewBuffer()
}

func shapeBuffer(buffer *harfbuzz.Buffer, font *harfbuzz.Font, features []harfbuzz.Feature) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			ok = false
		}
	}()
	buffer.Shape(font, features)
	return true
}

func shapeFallback(fs *fontSystem, glyphs []shapeGlyph, f *cosmicFont, line string, list *attrsList, startRun, endRun int, spanRTL bool) ([]shapeGlyph, []int, bool) {
	if fs.shapeFallbackHook != nil {
		fs.shapeFallbackHook(startRun, endRun)
	}
	run := line[startRun:endRun]
	fontScale := f.metrics.unitsPerEm
	ascent := float32(f.metrics.ascent / fontScale)
	descent := float32(-f.metrics.descent / fontScale)

	runes := fs.runes[:0]
	offsets := fs.offsets[:0]
	for i, r := range run {
		if r == '\t' {
			r = ' '
		}
		runes = append(runes, r)
		offsets = append(offsets, i)
	}
	fs.runes = runes
	fs.offsets = offsets

	buffer := fs.buffer
	buffer.Clear()
	buffer.ClusterLevel = harfbuzz.MonotoneGraphemes
	if spanRTL {
		buffer.Props.Direction = harfbuzz.RightToLeft
	} else {
		buffer.Props.Direction = harfbuzz.LeftToRight
	}
	buffer.AddRunes(runes, 0, len(runes))
	buffer.GuessSegmentProperties()
	buffer.Props.Language = ""

	spanAttrs := list.getSpan(startRun)
	features := fs.features[:0]
	for _, feature := range spanAttrs.features {
		features = append(features, harfbuzz.Feature{
			Tag:   harfbuzzTag(feature.tag),
			Value: feature.value,
			Start: harfbuzz.FeatureGlobalStart,
			End:   harfbuzz.FeatureGlobalEnd,
		})
	}
	fs.features = features
	if !shapeBuffer(buffer, f.shaper, features) {
		return glyphs, nil, false
	}

	var missing []int
	glyphStart := len(glyphs)
	glyphs = slices.Grow(glyphs, len(buffer.Info))
	for i, info := range buffer.Info {
		pos := buffer.Pos[i]
		startGlyph := startRun + offsets[info.Cluster]
		if info.Glyph == 0 {
			missing = append(missing, startGlyph)
		}
		a := list.getSpan(startGlyph)
		glyphs = append(glyphs, shapeGlyph{
			start:    startGlyph,
			end:      endRun,
			xAdvance: float32(float32(pos.XAdvance) / fontScale),
			yAdvance: float32(float32(pos.YAdvance) / fontScale),
			xOffset:  float32(float32(pos.XOffset) / fontScale),
			yOffset:  float32(float32(pos.YOffset) / fontScale),
			ascent:   ascent,
			descent:  descent,
			fontID:   f.id,
			glyphID:  uint16(info.Glyph),
			metadata: a.metadata,
		})
	}
	if spanRTL {
		for i := glyphStart + 1; i < len(glyphs); i++ {
			nextStart, nextEnd := glyphs[i-1].start, glyphs[i-1].end
			if glyphs[i].start == nextStart {
				glyphs[i].end = nextEnd
			} else {
				glyphs[i].end = nextStart
			}
		}
	} else {
		for i := len(glyphs) - 1; i > glyphStart; i-- {
			nextStart, nextEnd := glyphs[i].start, glyphs[i].end
			if glyphs[i-1].start == nextStart {
				glyphs[i-1].end = nextEnd
			} else {
				glyphs[i-1].end = nextStart
			}
		}
	}
	return glyphs, missing, true
}

func harfbuzzTag(tag [4]byte) ot.Tag {
	return ot.Tag(uint32(tag[0])<<24 | uint32(tag[1])<<16 | uint32(tag[2])<<8 | uint32(tag[3]))
}

type byteRange struct {
	start, end int
}

func missingRanges(glyphs []shapeGlyph) []byteRange {
	var ranges []byteRange
	for i := range glyphs {
		if glyphs[i].glyphID == 0 {
			ranges = append(ranges, byteRange{start: glyphs[i].start, end: glyphs[i].end})
		}
	}
	if len(ranges) <= 1 {
		return ranges
	}
	slices.SortFunc(ranges, func(a, b byteRange) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end
	})
	merged := ranges[:1]
	for _, r := range ranges[1:] {
		last := &merged[len(merged)-1]
		if r.start <= last.end {
			if r.end > last.end {
				last.end = r.end
			}
		} else {
			merged = append(merged, r)
		}
	}
	return merged
}

func isClusterContinuationRune(r rune) bool {
	return unicode.IsMark(r) ||
		r == '\u200d' ||
		(r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0xE0100 && r <= 0xE01EF) ||
		(r >= 0x1F3FB && r <= 0x1F3FF)
}

func collectMissingRunes(line string, endRun int, missing []int) []rune {
	if len(missing) == 0 || endRun > len(line) {
		return nil
	}
	var runes []rune
	for _, idx := range missing {
		if idx < 0 || idx >= endRun {
			continue
		}
		r, size := utf8.DecodeRuneInString(line[idx:endRun])
		if size <= 0 {
			continue
		}
		if !slices.Contains(runes, r) {
			runes = append(runes, r)
		}
		pos := idx + size
		for pos < endRun {
			nextR, nextSize := utf8.DecodeRuneInString(line[pos:endRun])
			if nextSize <= 0 || !isClusterContinuationRune(nextR) {
				break
			}
			if !slices.Contains(runes, nextR) {
				runes = append(runes, nextR)
			}
			pos += nextSize
		}
	}
	return runes
}

func shapeRun(glyphs []shapeGlyph, fs *fontSystem, line string, list *attrsList, startRun, endRun int, spanRTL bool) []shapeGlyph {
	scripts := fs.scriptsScratch[:0]
	run := line[startRun:endRun]
	if !isASCIIString(run) {
		for _, c := range run {
			switch script := language.LookupScript(c); script {
			case language.Common, language.Inherited, language.Latin, language.Unknown:
			default:
				if !slices.Contains(scripts, script) {
					scripts = append(scripts, script)
				}
			}
		}
	}
	fs.scriptsScratch = scripts
	a := list.getSpan(startRun)
	keys := fs.getFontMatches(a)
	iter := newFontFallbackIter(fs, keys, a.family, scripts)
	f, ok := iter.next()
	if !ok {
		panic("no default font found")
	}
	glyphStart := len(glyphs)
	var missing []int
	for {
		var shaped bool
		glyphs, missing, shaped = shapeFallback(fs, glyphs, f, line, list, startRun, endRun, spanRTL)
		if shaped {
			break
		}
		fs.markUnloadable(f.id)
		if f, ok = iter.next(); !ok {
			return glyphs
		}
	}
	var fbGlyphs []shapeGlyph
	for len(missing) > 0 {
		missingRunes := collectMissingRunes(line, endRun, missing)
		var f *cosmicFont
		var ok bool
		if len(missingRunes) > 0 {
			f, ok = iter.nextForRunes(missingRunes)
		} else {
			f, ok = iter.next()
		}
		if !ok {
			break
		}
		ranges := missingRanges(glyphs[glyphStart:])
		if len(ranges) == 0 {
			break
		}
		for _, r := range ranges {
			var fbMissing []int
			var shaped bool
			fbGlyphs, fbMissing, shaped = shapeFallback(fs, fbGlyphs[:0], f, line, list, r.start, r.end, spanRTL)
			if !shaped {
				fs.markUnloadable(f.id)
				break
			}
			fbI := 0
			for fbI < len(fbGlyphs) {
				start, end := fbGlyphs[fbI].start, fbGlyphs[fbI].end
				if !slices.Contains(missing, start) || slices.Contains(fbMissing, start) {
					fbI++
					continue
				}
				missingI := 0
				for missingI < len(missing) {
					if missing[missingI] >= start && missing[missingI] < end {
						missing = slices.Delete(missing, missingI, missingI+1)
					} else {
						missingI++
					}
				}
				i := glyphStart
				for i < len(glyphs) {
					if glyphs[i].start >= start && glyphs[i].end <= end {
						break
					}
					i++
				}
				for i < len(glyphs) {
					if glyphs[i].start >= start && glyphs[i].end <= end {
						glyphs = slices.Delete(glyphs, i, i+1)
					} else {
						break
					}
				}
				for fbI < len(fbGlyphs) {
					if fbGlyphs[fbI].start >= start && fbGlyphs[fbI].end <= end {
						glyphs = slices.Insert(glyphs, i, fbGlyphs[fbI])
						fbI++
						i++
					} else {
						break
					}
				}
			}
		}
	}
	return glyphs
}

func graphemeOffsets(s string) []int {
	var seg segmenter.Segmenter
	if err := seg.InitWithString(s); err != nil {
		return nil
	}
	var offsets []int
	it := seg.GraphemeIterator()
	for it.Next() {
		offsets = append(offsets, it.Grapheme().OffsetInBytes)
	}
	return offsets
}

type shapeSpan struct {
	level bidi.Level
	runs  [][]shapeGlyph
}

func runWidth(glyphs []shapeGlyph, fontSize float32) float32 {
	var emWidth float64
	for i := range glyphs {
		emWidth += float64(glyphs[i].xAdvance)
	}
	return float32(float64(fontSize) * emWidth)
}

func newShapeSpan(fs *fontSystem, line string, list *attrsList, spanStart, spanEnd int, lineRTL bool, level bidi.Level) shapeSpan {
	if spanStart >= spanEnd {
		return shapeSpan{level: level}
	}
	spanRTL := level%2 == 1
	var runs [][]shapeGlyph
	pos := spanStart
	runStart := spanStart
	var runAttrs *attrs

	flush := func(end int) {
		if runStart < end {
			runs = append(runs, shapeRun(nil, fs, line, list, runStart, end, spanRTL))
		}
	}
	advance := func(end int, a *attrs) {
		if runAttrs == nil {
			runStart = pos
			runAttrs = a
		} else if !runAttrs.compatible(a) {
			flush(pos)
			runStart = pos
			runAttrs = a
		}
		pos = end
	}

	for i := range list.spans {
		s := &list.spans[i]
		if s.end <= pos {
			continue
		}
		if s.start >= spanEnd {
			break
		}
		if s.start > pos {
			advance(min(s.start, spanEnd), &list.defaults)
		}
		if pieceEnd := min(s.end, spanEnd); pos < pieceEnd {
			advance(pieceEnd, &s.attrs)
		}
		if pos >= spanEnd {
			break
		}
	}
	if pos < spanEnd {
		advance(spanEnd, &list.defaults)
	}
	flush(spanEnd)

	if lineRTL {
		for i := range runs {
			slices.Reverse(runs[i])
		}
	}
	if lineRTL != spanRTL {
		slices.Reverse(runs)
	}
	return shapeSpan{level: level, runs: runs}
}

type shapeLine struct {
	rtl   bool
	spans []shapeSpan
}

func bidiLevels(text string) ([]bidi.Level, bidi.Level) {
	n := utf8.RuneCountInString(text)
	levels := make([]bidi.Level, n)
	if n == 0 {
		return levels, 0
	}
	if strings.ContainsFunc(text, isParagraphSeparator) {
		return levels, 0
	}
	var paragraph bidi.Paragraph
	runs := paragraph.SegmentString(text+" ", bidi.Neutral)
	var all []bidi.Level
	for i := range runs.NumRuns() {
		run := runs.Run(i)
		for range run.End - run.Start {
			all = append(all, run.Level)
		}
	}
	if len(all) != n+1 {
		return levels, 0
	}
	copy(levels, all[:n])
	return levels, all[n]
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func newShapeLine(fs *fontSystem, line string, list *attrsList, tabWidth uint16) shapeLine {
	var rtl bool
	var spans []shapeSpan
	if line != "" {
		if isASCIIString(line) {
			spans = []shapeSpan{newShapeSpan(fs, line, list, 0, len(line), false, 0)}
		} else {
			runeLevels, paragraphLevel := bidiLevels(line)
			rtl = paragraphLevel%2 == 1
			byteLevels := make([]bidi.Level, 0, len(runeLevels))
			starts := make([]int, 0, len(runeLevels))
			ri := 0
			for i := range line {
				starts = append(starts, i)
				byteLevels = append(byteLevels, runeLevels[ri])
				ri++
			}
			start := 0
			runLevel := byteLevels[0]
			for k := 1; k < len(starts); k++ {
				if byteLevels[k] != runLevel {
					spans = append(spans, newShapeSpan(fs, line, list, start, starts[k], rtl, runLevel))
					start = starts[k]
					runLevel = byteLevels[k]
				}
			}
			spans = append(spans, newShapeSpan(fs, line, list, start, len(line), rtl, runLevel))
		}
	}
	var x float32
	for s := range spans {
		for r := range spans[s].runs {
			glyphs := spans[s].runs[r]
			for g := range glyphs {
				glyph := &glyphs[g]
				if glyph.start < glyph.end && glyph.end <= len(line) && line[glyph.start:glyph.end] == "\t" {
					tabXAdvance := float32(float32(tabWidth) * glyph.xAdvance)
					tabStop := float32((float32(math.Floor(float64(x/tabXAdvance))) + 1) * tabXAdvance)
					glyph.xAdvance = tabStop - x
				}
				x += glyph.xAdvance
			}
		}
	}
	return shapeLine{rtl: rtl, spans: spans}
}

type vlRange struct {
	span  int
	level bidi.Level
}

func reorder(ranges []vlRange) [][2]int {
	count := len(ranges)
	if count == 0 {
		return nil
	}
	elements := make([][2]int, count)
	for i := range elements {
		elements[i] = [2]int{i, i + 1}
	}
	minLevel, maxLevel := ranges[0].level, ranges[0].level
	for _, r := range ranges[1:] {
		minLevel = min(minLevel, r.level)
		maxLevel = max(maxLevel, r.level)
	}
	if minLevel%2 == 0 {
		minLevel++
	}
	for maxLevel >= minLevel {
		seqStart := 0
		for seqStart < count {
			if ranges[elements[seqStart][0]].level < maxLevel {
				seqStart++
				continue
			}
			seqEnd := seqStart + 1
			for seqEnd < count {
				if ranges[elements[seqEnd][0]].level < maxLevel {
					break
				}
				seqEnd++
			}
			slices.Reverse(elements[seqStart:seqEnd])
			seqStart = seqEnd
		}
		maxLevel--
	}
	return elements
}

type layoutGlyph struct {
	start, end int
	fontID     faceID
	glyphID    uint16
	x, y, w    float32
	xOffset    float32
	yOffset    float32
	metadata   int
}

type layoutLine struct {
	w          float32
	maxAscent  float32
	maxDescent float32
}

func (l *shapeLine) glyphCount() int {
	total := 0
	for i := range l.spans {
		for j := range l.spans[i].runs {
			total += len(l.spans[i].runs[j])
		}
	}
	return total
}

func (l *shapeLine) layout(fontSize float32, emit func(layoutGlyph)) layoutLine {
	ranges := make([]vlRange, 0, len(l.spans))
	var w float32
	for spanIndex := range l.spans {
		span := &l.spans[spanIndex]
		congruent := l.rtl == (span.level%2 == 1)
		var runRangeWidth float32
		if congruent {
			for i := range span.runs {
				runRangeWidth += runWidth(span.runs[i], fontSize)
			}
		} else {
			for i := len(span.runs) - 1; i >= 0; i-- {
				runRangeWidth += runWidth(span.runs[i], fontSize)
			}
		}
		if len(span.runs) == 0 {
			continue
		}
		ranges = append(ranges, vlRange{span: spanIndex, level: span.level})
		w += runRangeWidth
	}
	if len(ranges) == 0 {
		return layoutLine{}
	}
	lineWidth := max(float32(0), w)
	var x float32
	if l.rtl {
		x = lineWidth
	}
	var y, maxAscent, maxDescent float32
	order := reorder(ranges)
	if l.rtl {
		slices.Reverse(order)
	}
	for _, element := range order {
		for _, r := range ranges[element[0]:element[1]] {
			for _, run := range l.spans[r.span].runs {
				for _, glyph := range run {
					xAdvance := float32(fontSize * glyph.xAdvance)
					if l.rtl {
						x -= xAdvance
					}
					yAdvance := float32(fontSize * glyph.yAdvance)
					emit(layoutGlyph{
						start:    glyph.start,
						end:      glyph.end,
						fontID:   glyph.fontID,
						glyphID:  glyph.glyphID,
						x:        x,
						y:        y,
						w:        xAdvance,
						xOffset:  glyph.xOffset,
						yOffset:  glyph.yOffset,
						metadata: glyph.metadata,
					})
					if !l.rtl {
						x += xAdvance
					}
					y += yAdvance
					maxAscent = max(maxAscent, float32(fontSize*glyph.ascent))
					maxDescent = max(maxDescent, float32(fontSize*glyph.descent))
				}
			}
		}
	}
	return layoutLine{w: w, maxAscent: maxAscent, maxDescent: maxDescent}
}

func commonFallback() []string {
	return platformCommonFallback
}

func forbiddenFallback() []string {
	return platformForbiddenFallback
}
