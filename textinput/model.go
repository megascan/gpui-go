package textinput

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

const defaultMaxHistory = 200

type editKind uint8

const (
	editNone editKind = iota
	editInsert
	editDeleteBackward
	editDeleteForward
)

type historyEntry struct {
	text   string
	anchor int
	head   int
}

// Model is the editing state of a single-line or multi-line text field: the text, a selection
// made of an anchor and a head (the caret), an optional marked (IME preedit) range, an optional
// rune cap and bounded undo/redo history. All offsets are UTF-8 byte offsets into Text. Model
// has no gpui dependency; TextInput wraps it.
type Model struct {
	text          string
	anchor        int
	head          int
	markStart     int
	markEnd       int
	marked        bool
	maxRunes      int
	multiline     bool
	undo          []historyEntry
	redo          []historyEntry
	maxHistory    int
	lastEdit      editKind
	lastHead      int
	preCompose    historyEntry
	hasPreCompose bool
	goalCol       int
	hasGoalCol    bool
}

// NewModel returns a single-line model holding text (sanitized and capped) with the caret at
// the end. A maxRunes of 0 means no cap.
func NewModel(text string, maxRunes int) Model {
	m := Model{maxRunes: max(0, maxRunes), maxHistory: defaultMaxHistory}
	m.SetText(text)
	m.ClearHistory()
	return m
}

// NewMultilineModel returns a multi-line model holding text (newlines normalized to \n and
// capped) with the caret at the end. A maxRunes of 0 means no cap.
func NewMultilineModel(text string, maxRunes int) Model {
	m := Model{maxRunes: max(0, maxRunes), multiline: true, maxHistory: defaultMaxHistory}
	m.SetText(text)
	m.ClearHistory()
	return m
}

// Text returns the current text, including any marked preedit text.
func (m *Model) Text() string { return m.text }

// Multiline reports whether the model preserves line breaks.
func (m *Model) Multiline() bool { return m.multiline }

// SetMultiline enables or disables multi-line mode. Disabling multi-line mode removes existing
// line breaks.
func (m *Model) SetMultiline(multiline bool) {
	if m.multiline == multiline {
		return
	}
	m.multiline = multiline
	m.hasGoalCol = false
	if !multiline && strings.ContainsRune(m.text, '\n') {
		m.SetText(m.text)
		return
	}
	m.Checkpoint()
}

// MaxRunes returns the rune cap, or 0 when there is none.
func (m *Model) MaxRunes() int { return m.maxRunes }

// SetMaxRunes sets the rune cap (0 for none) and truncates the text to it.
func (m *Model) SetMaxRunes(n int) {
	m.maxRunes = max(0, n)
	if m.maxRunes > 0 && utf8.RuneCountInString(m.text) > m.maxRunes {
		m.SetText(m.text)
	}
}

// SetText replaces the whole text, as pasted text is sanitized, truncates it to the cap, clears
// the marked range, breaks edit coalescing and puts the caret at the end. It reports whether
// the text changed.
func (m *Model) SetText(text string) bool {
	m.clamp()
	clean := capGraphemes(sanitizePaste(text, m.multiline), m.maxRunes)
	changed := clean != m.text
	if changed {
		if m.hasPreCompose {
			if clean != m.preCompose.text {
				m.pushUndo(m.preCompose)
			}
			m.hasPreCompose = false
		} else {
			m.pushUndo(historyEntry{text: m.text, anchor: m.anchor, head: m.head})
		}
		m.redo = nil
	} else {
		m.hasPreCompose = false
	}
	m.text = clean
	m.anchor, m.head = len(clean), len(clean)
	m.marked = false
	m.lastEdit = editNone
	m.hasGoalCol = false
	return changed
}

// Undo reverts the last edit group and reports whether the state changed.
func (m *Model) Undo() bool {
	if len(m.undo) == 0 {
		return false
	}
	m.clamp()
	m.pushRedo(historyEntry{text: m.text, anchor: m.anchor, head: m.head})
	e := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	m.text = e.text
	m.anchor = e.anchor
	m.head = e.head
	m.marked = false
	m.hasPreCompose = false
	m.lastEdit = editNone
	m.hasGoalCol = false
	m.clamp()
	return true
}

// Redo reapplies the last undone edit group and reports whether the state changed.
func (m *Model) Redo() bool {
	if len(m.redo) == 0 {
		return false
	}
	m.clamp()
	m.pushUndo(historyEntry{text: m.text, anchor: m.anchor, head: m.head})
	e := m.redo[len(m.redo)-1]
	m.redo = m.redo[:len(m.redo)-1]
	m.text = e.text
	m.anchor = e.anchor
	m.head = e.head
	m.marked = false
	m.hasPreCompose = false
	m.lastEdit = editNone
	m.hasGoalCol = false
	m.clamp()
	return true
}

// CanUndo reports whether there is an undo entry available.
func (m *Model) CanUndo() bool { return len(m.undo) > 0 }

// CanRedo reports whether there is a redo entry available.
func (m *Model) CanRedo() bool { return len(m.redo) > 0 }

// Checkpoint ends the current edit coalescing group so the next edit starts a new undo entry.
func (m *Model) Checkpoint() { m.lastEdit = editNone }

// ClearHistory discards all undo and redo entries.
func (m *Model) ClearHistory() {
	m.undo = nil
	m.redo = nil
	m.lastEdit = editNone
	m.hasPreCompose = false
}

// Anchor returns the fixed end of the selection.
func (m *Model) Anchor() int { m.clamp(); return m.anchor }

// Head returns the caret, the moving end of the selection.
func (m *Model) Head() int { m.clamp(); return m.head }

// Selection returns the selected range as start <= end; start == end means no selection.
func (m *Model) Selection() (start, end int) {
	m.clamp()
	return min(m.anchor, m.head), max(m.anchor, m.head)
}

// HasSelection reports whether the selection is non-empty.
func (m *Model) HasSelection() bool {
	s, e := m.Selection()
	return s < e
}

// Reversed reports whether the caret is before the anchor.
func (m *Model) Reversed() bool { m.clamp(); return m.head < m.anchor }

// SelectedText returns the selected text.
func (m *Model) SelectedText() string {
	s, e := m.Selection()
	return m.text[s:e]
}

// Marked returns the marked (IME preedit) range, if any.
func (m *Model) Marked() (start, end int, ok bool) {
	m.clamp()
	return m.markStart, m.markEnd, m.marked
}

// Unmark clears the marked range, keeping its text.
func (m *Model) Unmark() {
	if m.hasPreCompose {
		if m.text != m.preCompose.text {
			m.pushUndo(m.preCompose)
			m.redo = nil
		}
		m.hasPreCompose = false
		m.lastEdit = editNone
	}
	m.marked = false
}

// SetSelection sets the anchor and head, snapped to rune boundaries.
func (m *Model) SetSelection(anchor, head int) {
	m.anchor, m.head = anchor, head
	m.clamp()
	m.Checkpoint()
	m.hasGoalCol = false
}

// MoveTo moves the caret to i; extend keeps the anchor so the selection grows.
func (m *Model) MoveTo(i int, extend bool) {
	m.head = snapRune(m.text, i)
	if !extend {
		m.anchor = m.head
	}
	m.clamp()
	m.Checkpoint()
	m.hasGoalCol = false
}

// MoveLeft moves the caret one grapheme (or one word) left. Without extend, a selection
// collapses to its start instead.
func (m *Model) MoveLeft(word, extend bool) {
	m.clamp()
	switch {
	case !extend && !word && m.HasSelection():
		s, _ := m.Selection()
		m.MoveTo(s, false)
	case word:
		m.MoveTo(m.PrevWordStart(m.head), extend)
	default:
		m.MoveTo(m.PrevGrapheme(m.head), extend)
	}
}

// MoveRight moves the caret one grapheme (or one word) right. Without extend, a selection
// collapses to its end instead.
func (m *Model) MoveRight(word, extend bool) {
	m.clamp()
	switch {
	case !extend && !word && m.HasSelection():
		_, e := m.Selection()
		m.MoveTo(e, false)
	case word:
		m.MoveTo(m.NextWordEnd(m.head), extend)
	default:
		m.MoveTo(m.NextGrapheme(m.head), extend)
	}
}

// MoveHome moves the caret to the start of the text.
func (m *Model) MoveHome(extend bool) { m.MoveTo(0, extend) }

// MoveEnd moves the caret to the end of the text.
func (m *Model) MoveEnd(extend bool) { m.MoveTo(len(m.text), extend) }

// LineStart returns the start byte offset of the logical line containing offset.
func (m *Model) LineStart(offset int) int {
	offset = snapRune(m.text, offset)
	if idx := strings.LastIndexByte(m.text[:offset], '\n'); idx >= 0 {
		return idx + 1
	}
	return 0
}

// LineEnd returns the end byte offset (before any newline) of the logical line containing offset.
func (m *Model) LineEnd(offset int) int {
	offset = snapRune(m.text, offset)
	if rel := strings.IndexByte(m.text[offset:], '\n'); rel >= 0 {
		return offset + rel
	}
	return len(m.text)
}

// MoveLineStart moves the caret to the start of the current logical line.
func (m *Model) MoveLineStart(extend bool) { m.MoveTo(m.LineStart(m.head), extend) }

// MoveLineEnd moves the caret to the end of the current logical line.
func (m *Model) MoveLineEnd(extend bool) { m.MoveTo(m.LineEnd(m.head), extend) }

// LineCol returns the 0-based logical line index and grapheme column for byte offset.
func (m *Model) LineCol(offset int) (line, col int) {
	offset = snapRune(m.text, offset)
	line = strings.Count(m.text[:offset], "\n")
	start := m.LineStart(offset)
	col = len(graphemes(m.text[start:offset]))
	return line, col
}

// OffsetAtLineCol returns the byte offset for the 0-based logical line and grapheme column.
func (m *Model) OffsetAtLineCol(line, col int) int {
	if line <= 0 {
		line = 0
	}
	curLine := 0
	start := 0
	for curLine < line {
		rel := strings.IndexByte(m.text[start:], '\n')
		if rel < 0 {
			break
		}
		start += rel + 1
		curLine++
	}
	end := m.LineEnd(start)
	if col <= 0 {
		return start
	}
	gs := graphemes(m.text[start:end])
	if col >= len(gs) {
		return end
	}
	return start + gs[col]
}

// MoveLine moves the caret vertically by delta logical lines, preserving a sticky column across
// consecutive vertical moves.
func (m *Model) MoveLine(delta int, extend bool) {
	m.clamp()
	m.Checkpoint()
	if delta == 0 {
		return
	}
	base := m.head
	if !extend && m.HasSelection() {
		s, e := m.Selection()
		if delta < 0 {
			base = s
		} else {
			base = e
		}
		m.hasGoalCol = false
	}
	line, col := m.LineCol(base)
	if !m.hasGoalCol {
		m.goalCol = col
		m.hasGoalCol = true
	}
	totalLines := strings.Count(m.text, "\n") + 1
	target := line + delta
	var dst int
	switch {
	case target < 0:
		dst = 0
	case target >= totalLines:
		dst = len(m.text)
	default:
		dst = m.OffsetAtLineCol(target, m.goalCol)
	}
	m.head = dst
	if !extend {
		m.anchor = dst
	}
}

// SelectAll selects the whole text with the caret at the end.
func (m *Model) SelectAll() {
	m.anchor, m.head = 0, len(m.text)
	m.Checkpoint()
	m.hasGoalCol = false
}

// SelectLineAt selects the logical line containing byte offset i.
func (m *Model) SelectLineAt(i int) {
	m.anchor, m.head = m.LineStart(i), m.LineEnd(i)
	m.Checkpoint()
	m.hasGoalCol = false
}

// SelectWordAt selects the word around byte offset i. Off a word it selects the run of
// non-word characters (spaces or punctuation) around i instead.
func (m *Model) SelectWordAt(i int) {
	m.anchor, m.head = m.wordRangeAt(i)
	m.Checkpoint()
	m.hasGoalCol = false
}

func (m *Model) wordRangeAt(i int) (int, int) {
	s := m.text
	i = snapRune(s, i)
	if s == "" {
		return 0, 0
	}
	seg := getSegmenter()
	maxWin := 0
	radius := initialWordWindowRadius
	left := findSafeWordLeft(s, max(0, i-radius))
	right := findSafeWordRight(s, min(len(s), i+radius))
	maxWin = max(maxWin, right-left)
	if err := seg.InitWithString(s[left:right]); err != nil {
		putSegmenter(seg, maxWin)
		return 0, len(s)
	}
	var (
		hasEndAtI   bool
		endAtIStart int
		hasGapStart bool
		gapStart    int
		hasGapEnd   bool
		gapEnd      int
	)
	it := seg.WordIterator()
	for it.Next() {
		w := it.Word()
		ws := left + w.OffsetInBytes
		we := ws + w.LengthInBytes
		if i >= ws && i < we {
			putSegmenter(seg, maxWin)
			return ws, we
		}
		if i == we {
			hasEndAtI = true
			endAtIStart = ws
		}
		if we <= i {
			hasGapStart = true
			gapStart = we
		}
		if ws > i && !hasGapEnd {
			hasGapEnd = true
			gapEnd = ws
		}
	}
	if hasEndAtI {
		putSegmenter(seg, maxWin)
		return endAtIStart, i
	}
	if !hasGapStart {
		curRight := left
		r := radius * 2
		for curRight > 0 && !hasGapStart {
			curLeft := findSafeWordLeft(s, max(0, curRight-r))
			maxWin = max(maxWin, curRight-curLeft)
			if err := seg.InitWithString(s[curLeft:curRight]); err != nil {
				putSegmenter(seg, maxWin)
				return 0, len(s)
			}
			wit := seg.WordIterator()
			for wit.Next() {
				w := wit.Word()
				hasGapStart = true
				gapStart = curLeft + w.OffsetInBytes + w.LengthInBytes
			}
			curRight = curLeft
			r *= 2
		}
		if !hasGapStart {
			gapStart = 0
		}
	}
	if !hasGapEnd {
		curLeft := right
		r := radius * 2
		for curLeft < len(s) && !hasGapEnd {
			curRight := findSafeWordRight(s, min(len(s), curLeft+r))
			maxWin = max(maxWin, curRight-curLeft)
			if err := seg.InitWithString(s[curLeft:curRight]); err != nil {
				putSegmenter(seg, maxWin)
				return 0, len(s)
			}
			wit := seg.WordIterator()
			if wit.Next() {
				w := wit.Word()
				hasGapEnd = true
				gapEnd = curLeft + w.OffsetInBytes
			}
			curLeft = curRight
			r *= 2
		}
		if !hasGapEnd {
			gapEnd = len(s)
		}
	}
	putSegmenter(seg, maxWin)
	return gapStart, gapEnd
}

// Insert replaces the marked range, or else the selection, with typed or committed text. Control
// characters (and line breaks in single-line mode) are dropped and the result is cut to the rune
// cap. It reports whether the text changed.
func (m *Model) Insert(text string) bool {
	clean := sanitizeTyped(text, m.multiline)
	s, e := m.target()
	kind := editNone
	if !m.marked && s == e && isSingleGraphemeInsert(clean) {
		kind = editInsert
	}
	return m.replaceWith(s, e, clean, kind)
}

// Paste is Insert for clipboard text: tabs become spaces, and line breaks are removed in
// single-line mode or normalized to \n in multi-line mode. Paste never coalesces into the
// preceding undo entry.
func (m *Model) Paste(text string) bool {
	s, e := m.target()
	return m.replaceWith(s, e, sanitizePaste(text, m.multiline), editNone)
}

// Replace replaces the byte range [start, end) with text as Insert does.
func (m *Model) Replace(start, end int, text string) bool {
	clean := sanitizeTyped(text, m.multiline)
	kind := editNone
	if !m.marked && start == end && isSingleGraphemeInsert(clean) {
		kind = editInsert
	}
	return m.replaceWith(start, end, clean, kind)
}

// DeleteBackward deletes the selection, or else the grapheme (or word) before the caret.
func (m *Model) DeleteBackward(word bool) bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replaceWith(s, e, "", editNone)
	}
	if m.head == 0 {
		return false
	}
	var from int
	if word {
		from = m.PrevWordStart(m.head)
	} else {
		from = m.PrevGrapheme(m.head)
	}
	return m.replaceWith(from, m.head, "", editDeleteBackward)
}

// DeleteForward deletes the selection, or else the grapheme (or word) after the caret.
func (m *Model) DeleteForward(word bool) bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replaceWith(s, e, "", editNone)
	}
	if m.head == len(m.text) {
		return false
	}
	var to int
	if word {
		to = m.NextWordEnd(m.head)
	} else {
		to = m.NextGrapheme(m.head)
	}
	return m.replaceWith(m.head, to, "", editDeleteForward)
}

// DeleteToStart deletes from the start of the text to the caret, or the selection if any.
func (m *Model) DeleteToStart() bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replaceWith(s, e, "", editNone)
	}
	return m.replaceWith(0, m.head, "", editNone)
}

// DeleteToLineStart deletes from the start of the current logical line to the caret, or the
// selection if any.
func (m *Model) DeleteToLineStart() bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replaceWith(s, e, "", editNone)
	}
	return m.replaceWith(m.LineStart(m.head), m.head, "", editNone)
}

// Compose replaces [start, end) with preedit text and marks it. The rune cap is not applied to
// preedit text; it applies when the composition is committed through Insert. When hasSel is set,
// selStart and selEnd are UTF-16 offsets relative to the inserted text and become the selection;
// otherwise the caret goes to the end of the preedit. An empty text removes the marked range.
func (m *Model) Compose(start, end int, text string, selStart, selEnd int, hasSel bool) {
	m.clamp()
	if !m.marked && !m.hasPreCompose {
		m.preCompose = historyEntry{text: m.text, anchor: m.anchor, head: m.head}
		m.hasPreCompose = true
	}
	start, end = snapRune(m.text, min(start, end)), snapRune(m.text, max(start, end))
	clean := sanitizeTyped(text, m.multiline)
	m.text = m.text[:start] + clean + m.text[end:]
	m.marked = clean != ""
	m.markStart, m.markEnd = start, start+len(clean)
	m.anchor, m.head = start+len(clean), start+len(clean)
	if hasSel {
		m.anchor = start + OffsetFromUTF16(clean, selStart)
		m.head = start + OffsetFromUTF16(clean, selEnd)
	}
	if !m.marked && m.hasPreCompose && m.text == m.preCompose.text {
		m.hasPreCompose = false
	}
	m.hasGoalCol = false
}

// MarkedOrSelection returns the marked range if there is one, else the selection.
func (m *Model) MarkedOrSelection() (start, end int) { return m.target() }

// SnapGrapheme returns the grapheme cluster boundary at or before i.
func (m *Model) SnapGrapheme(i int) int {
	i = max(0, min(i, len(m.text)))
	if i == len(m.text) {
		return i
	}
	return m.PrevGrapheme(i + 1)
}

// PrevGrapheme returns the start of the grapheme cluster before i.
func (m *Model) PrevGrapheme(i int) int {
	s := m.text
	if s == "" || i <= 0 {
		return 0
	}
	q := min(i, len(s))
	left := findSafeGraphemeLeft(s, snapRune(s, q-1))
	right := findSafeGraphemeRight(s, snapRuneForward(s, q))
	seg := getSegmenter()
	if err := seg.InitWithString(s[left:right]); err != nil {
		putSegmenter(seg, right-left)
		prev := left
		for _, b := range runeStarts(s[left:right]) {
			if left+b >= i {
				break
			}
			prev = left + b
		}
		return prev
	}
	prev := left
	it := seg.GraphemeIterator()
	for it.Next() {
		b := left + it.Grapheme().OffsetInBytes
		if b >= i {
			break
		}
		prev = b
	}
	putSegmenter(seg, right-left)
	return prev
}

// NextGrapheme returns the end of the grapheme cluster that starts at or contains i.
func (m *Model) NextGrapheme(i int) int {
	s := m.text
	if s == "" || i < 0 {
		return 0
	}
	if i >= len(s) {
		return len(s)
	}
	left := findSafeGraphemeLeft(s, snapRune(s, i))
	right := findSafeGraphemeRight(s, nextRuneStart(s, i))
	seg := getSegmenter()
	if err := seg.InitWithString(s[left:right]); err != nil {
		putSegmenter(seg, right-left)
		for _, b := range runeStarts(s[left:right]) {
			if left+b > i {
				return left + b
			}
		}
		return right
	}
	it := seg.GraphemeIterator()
	for it.Next() {
		b := left + it.Grapheme().OffsetInBytes
		if b > i {
			putSegmenter(seg, right-left)
			return b
		}
	}
	putSegmenter(seg, right-left)
	return right
}

// PrevWordStart returns the start of the nearest word (UAX #29) that starts before i, or 0.
func (m *Model) PrevWordStart(i int) int {
	s := m.text
	if s == "" || i <= 0 {
		return 0
	}
	q := min(i, len(s))
	seg := getSegmenter()
	maxWin := 0
	radius := initialWordWindowRadius
	left := findSafeWordLeft(s, max(0, q-radius))
	right := findSafeWordRight(s, min(len(s), q+radius))
	for {
		maxWin = max(maxWin, right-left)
		if err := seg.InitWithString(s[left:right]); err != nil {
			putSegmenter(seg, maxWin)
			return 0
		}
		found := false
		prev := 0
		it := seg.WordIterator()
		for it.Next() {
			start := left + it.Word().OffsetInBytes
			if start >= i {
				break
			}
			prev = start
			found = true
		}
		if found {
			putSegmenter(seg, maxWin)
			return prev
		}
		if left == 0 {
			putSegmenter(seg, maxWin)
			return 0
		}
		right = left
		radius *= 2
		left = findSafeWordLeft(s, max(0, right-radius))
	}
}

// NextWordEnd returns the end of the nearest word (UAX #29) that ends after i, or len(Text).
func (m *Model) NextWordEnd(i int) int {
	s := m.text
	if s == "" || i >= len(s) {
		return len(s)
	}
	q := max(0, i)
	seg := getSegmenter()
	maxWin := 0
	radius := initialWordWindowRadius
	left := findSafeWordLeft(s, max(0, q-radius))
	right := findSafeWordRight(s, min(len(s), q+radius))
	for {
		maxWin = max(maxWin, right-left)
		if err := seg.InitWithString(s[left:right]); err != nil {
			putSegmenter(seg, maxWin)
			return len(s)
		}
		it := seg.WordIterator()
		for it.Next() {
			w := it.Word()
			end := left + w.OffsetInBytes + w.LengthInBytes
			if end > i {
				putSegmenter(seg, maxWin)
				return end
			}
		}
		if right == len(s) {
			putSegmenter(seg, maxWin)
			return len(s)
		}
		left = right
		radius *= 2
		right = findSafeWordRight(s, min(len(s), left+radius))
	}
}

// ToUTF16 converts a byte offset in Text to a UTF-16 offset.
func (m *Model) ToUTF16(i int) int { return OffsetToUTF16(m.text, i) }

// FromUTF16 converts a UTF-16 offset to a byte offset in Text.
func (m *Model) FromUTF16(u int) int { return OffsetFromUTF16(m.text, u) }

// LenUTF16 returns the length of Text in UTF-16 code units.
func (m *Model) LenUTF16() int { return utf16Len(m.text) }

func (m *Model) historyLimit() int {
	if m.maxHistory > 0 {
		return m.maxHistory
	}
	return defaultMaxHistory
}

func (m *Model) pushUndo(e historyEntry) {
	limit := m.historyLimit()
	if len(m.undo) >= limit {
		copy(m.undo, m.undo[1:])
		m.undo[len(m.undo)-1] = e
		return
	}
	m.undo = append(m.undo, e)
}

func (m *Model) pushRedo(e historyEntry) {
	limit := m.historyLimit()
	if len(m.redo) >= limit {
		copy(m.redo, m.redo[1:])
		m.redo[len(m.redo)-1] = e
		return
	}
	m.redo = append(m.redo, e)
}

func (m *Model) target() (int, int) {
	if s, e, ok := m.Marked(); ok {
		return s, e
	}
	return m.Selection()
}

func (m *Model) clamp() {
	m.anchor = snapRune(m.text, m.anchor)
	m.head = snapRune(m.text, m.head)
	if m.marked {
		m.markStart = snapRune(m.text, m.markStart)
		m.markEnd = snapRune(m.text, m.markEnd)
		if m.markStart >= m.markEnd {
			m.marked = false
		}
	}
}

func (m *Model) replaceWith(start, end int, clean string, kind editKind) bool {
	m.clamp()
	start, end = snapRune(m.text, min(start, end)), snapRune(m.text, max(start, end))
	if m.maxRunes > 0 {
		room := m.maxRunes - utf8.RuneCountInString(m.text) + utf8.RuneCountInString(m.text[start:end])
		if room <= 0 {
			clean = ""
		} else {
			clean = capGraphemes(clean, room)
		}
	}
	wasMarked := m.marked
	m.marked = false
	m.hasGoalCol = false
	if clean == "" && start == end {
		m.hasPreCompose = false
		return false
	}
	before := m.text
	nextText := m.text[:start] + clean + m.text[end:]
	if nextText == before {
		m.anchor = start + len(clean)
		m.head = m.anchor
		m.hasPreCompose = false
		return false
	}
	if m.hasPreCompose {
		if nextText != m.preCompose.text {
			m.pushUndo(m.preCompose)
		}
		m.hasPreCompose = false
		m.lastEdit = editNone
	} else {
		coalesce := false
		if !wasMarked && kind != editNone && kind == m.lastEdit {
			switch kind {
			case editInsert:
				coalesce = start == end && start == m.lastHead
			case editDeleteBackward:
				coalesce = end == m.lastHead
			case editDeleteForward:
				coalesce = start == m.lastHead
			}
		}
		if !coalesce {
			m.pushUndo(historyEntry{text: m.text, anchor: m.anchor, head: m.head})
		}
		m.lastEdit = kind
	}
	m.redo = nil
	m.text = nextText
	m.anchor = start + len(clean)
	m.head = m.anchor
	m.lastHead = m.head
	return true
}

func isSingleGraphemeInsert(s string) bool {
	if s == "" || strings.ContainsRune(s, '\n') {
		return false
	}
	return len(graphemes(s)) == 1
}

const (
	initialWordWindowRadius = 64
	maxPooledWindowBytes    = 4096
)

var segmenterPool = sync.Pool{
	New: func() any { return new(segmenter.Segmenter) },
}

func getSegmenter() *segmenter.Segmenter {
	return segmenterPool.Get().(*segmenter.Segmenter)
}

func putSegmenter(seg *segmenter.Segmenter, windowBytes int) {
	if windowBytes <= maxPooledWindowBytes {
		segmenterPool.Put(seg)
	}
}

func isSafeGraphemeRune(r rune) bool {
	return (r >= 0x20 && r <= 0x7E) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3041 && r <= 0x3096) ||
		(r >= 0x30A1 && r <= 0x30FA)
}

func isSafeGraphemeBoundary(s string, pos int) bool {
	if pos <= 0 || pos >= len(s) {
		return true
	}
	if s[pos-1] == '\n' {
		return true
	}
	prevR, prevSize := utf8.DecodeLastRuneInString(s[:pos])
	if prevR == utf8.RuneError && prevSize == 1 {
		return false
	}
	currR, currSize := utf8.DecodeRuneInString(s[pos:])
	if currR == utf8.RuneError && currSize == 1 {
		return false
	}
	return isSafeGraphemeRune(prevR) && isSafeGraphemeRune(currR)
}

func findSafeGraphemeLeft(s string, pos int) int {
	pos = snapRune(s, pos)
	for pos > 0 && !isSafeGraphemeBoundary(s, pos) {
		_, size := utf8.DecodeLastRuneInString(s[:pos])
		if size <= 0 {
			break
		}
		pos -= size
	}
	return pos
}

func findSafeGraphemeRight(s string, pos int) int {
	pos = snapRuneForward(s, pos)
	for pos < len(s) && !isSafeGraphemeBoundary(s, pos) {
		_, size := utf8.DecodeRuneInString(s[pos:])
		if size <= 0 {
			break
		}
		pos += size
	}
	return pos
}

func isSafeWordSepByte(b byte) bool {
	switch b {
	case ' ', '\t',
		'!', '#', '$', '%', '&', '(', ')', '*', '+', '-', '/',
		'<', '=', '>', '?', '@', '[', '\\', ']', '^', '`', '{', '|', '}', '~':
		return true
	}
	return false
}

func isSafeWordBoundary(s string, pos int) bool {
	if pos <= 0 || pos >= len(s) {
		return true
	}
	if s[pos-1] == '\n' {
		return true
	}
	return isSafeWordSepByte(s[pos-1]) && s[pos] < utf8.RuneSelf
}

func findSafeWordLeft(s string, pos int) int {
	pos = snapRune(s, pos)
	for pos > 0 && !isSafeWordBoundary(s, pos) {
		_, size := utf8.DecodeLastRuneInString(s[:pos])
		if size <= 0 {
			break
		}
		pos -= size
	}
	return pos
}

func findSafeWordRight(s string, pos int) int {
	pos = snapRuneForward(s, pos)
	for pos < len(s) && !isSafeWordBoundary(s, pos) {
		_, size := utf8.DecodeRuneInString(s[pos:])
		if size <= 0 {
			break
		}
		pos += size
	}
	return pos
}

func snapRuneForward(s string, i int) int {
	i = max(0, min(i, len(s)))
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return i
}

func nextRuneStart(s string, i int) int {
	i = max(0, min(i, len(s)))
	if i >= len(s) {
		return len(s)
	}
	i++
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return i
}

type span struct{ start, end int }

func graphemes(s string) []int {
	if s == "" {
		return nil
	}
	var seg segmenter.Segmenter
	if err := seg.InitWithString(s); err != nil {
		return runeStarts(s)
	}
	it := seg.GraphemeIterator()
	var out []int
	for it.Next() {
		out = append(out, it.Grapheme().OffsetInBytes)
	}
	return out
}

func runeStarts(s string) []int {
	out := make([]int, 0, len(s))
	for i := range s {
		out = append(out, i)
	}
	return out
}

func words(s string) []span {
	if s == "" {
		return nil
	}
	var seg segmenter.Segmenter
	if err := seg.InitWithString(s); err != nil {
		return nil
	}
	it := seg.WordIterator()
	var out []span
	for it.Next() {
		w := it.Word()
		out = append(out, span{w.OffsetInBytes, w.OffsetInBytes + w.LengthInBytes})
	}
	return out
}

func capGraphemes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	bounds := append(graphemes(s), len(s))
	cut, n := 0, 0
	for i := 1; i < len(bounds); i++ {
		n += utf8.RuneCountInString(s[bounds[i-1]:bounds[i]])
		if n > maxRunes {
			break
		}
		cut = bounds[i]
	}
	return s[:cut]
}

var crReplacer = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func sanitizeTyped(s string, multiline bool) string {
	s = strings.ToValidUTF8(s, "")
	if multiline {
		s = crReplacer.Replace(s)
	}
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError {
			return -1
		}
		if multiline {
			if r == '\n' {
				return '\n'
			}
			if r == '\u2028' || r == '\u2029' {
				return '\n'
			}
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
}

func sanitizePaste(s string, multiline bool) string {
	return sanitizeTyped(strings.ReplaceAll(s, "\t", " "), multiline)
}

func snapRune(s string, i int) int {
	i = max(0, min(i, len(s)))
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// OffsetToUTF16 converts a byte offset in s to a UTF-16 offset.
func OffsetToUTF16(s string, i int) int { return utf16Len(s[:snapRune(s, i)]) }

// OffsetFromUTF16 converts a UTF-16 offset in s to a byte offset, clamped to len(s).
func OffsetFromUTF16(s string, u int) int {
	n := 0
	for i, r := range s {
		if n >= u {
			return i
		}
		n += utf16.RuneLen(r)
	}
	return len(s)
}
