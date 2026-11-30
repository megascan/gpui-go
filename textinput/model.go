package textinput

import (
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// Model is the editing state of a single-line text field: the text, a selection made of an
// anchor and a head (the caret), an optional marked (IME preedit) range and an optional rune cap.
// All offsets are UTF-8 byte offsets into Text. Model has no gpui dependency; TextInput wraps it.
type Model struct {
	text      string
	anchor    int
	head      int
	markStart int
	markEnd   int
	marked    bool
	maxRunes  int
}

// NewModel returns a model holding text (sanitized and capped) with the caret at the end. A
// maxRunes of 0 means no cap.
func NewModel(text string, maxRunes int) Model {
	m := Model{maxRunes: max(0, maxRunes)}
	m.SetText(text)
	return m
}

// Text returns the current text, including any marked preedit text.
func (m *Model) Text() string { return m.text }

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
// the marked range and puts the caret at the end. It reports whether the text changed.
func (m *Model) SetText(text string) bool {
	clean := capGraphemes(sanitizePaste(text), m.maxRunes)
	changed := clean != m.text
	m.text = clean
	m.anchor, m.head = len(clean), len(clean)
	m.marked = false
	return changed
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
func (m *Model) Unmark() { m.marked = false }

// SetSelection sets the anchor and head, snapped to rune boundaries.
func (m *Model) SetSelection(anchor, head int) {
	m.anchor, m.head = anchor, head
	m.clamp()
}

// MoveTo moves the caret to i; extend keeps the anchor so the selection grows.
func (m *Model) MoveTo(i int, extend bool) {
	m.head = snapRune(m.text, i)
	if !extend {
		m.anchor = m.head
	}
	m.clamp()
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

// SelectAll selects the whole text with the caret at the end.
func (m *Model) SelectAll() { m.anchor, m.head = 0, len(m.text) }

// SelectWordAt selects the word around byte offset i. Off a word it selects the run of
// non-word characters (spaces or punctuation) around i instead.
func (m *Model) SelectWordAt(i int) {
	i = snapRune(m.text, i)
	if m.text == "" {
		m.anchor, m.head = 0, 0
		return
	}
	ws := words(m.text)
	for _, w := range ws {
		if i >= w.start && i < w.end {
			m.anchor, m.head = w.start, w.end
			return
		}
	}
	for _, w := range ws {
		if i == w.end {
			m.anchor, m.head = w.start, w.end
			return
		}
	}
	start, end := 0, len(m.text)
	for _, w := range ws {
		if w.end <= i {
			start = w.end
		}
		if w.start > i {
			end = w.start
			break
		}
	}
	m.anchor, m.head = start, end
}

// Insert replaces the marked range, or else the selection, with typed or committed text. Line
// breaks and control characters are dropped and the result is cut to the rune cap. It reports
// whether the text changed.
func (m *Model) Insert(text string) bool {
	s, e := m.target()
	return m.replace(s, e, sanitizeTyped(text))
}

// Paste is Insert for clipboard text: tabs become spaces and line breaks are removed.
func (m *Model) Paste(text string) bool {
	s, e := m.target()
	return m.replace(s, e, sanitizePaste(text))
}

// Replace replaces the byte range [start, end) with text as Insert does.
func (m *Model) Replace(start, end int, text string) bool {
	return m.replace(start, end, sanitizeTyped(text))
}

// DeleteBackward deletes the selection, or else the grapheme (or word) before the caret.
func (m *Model) DeleteBackward(word bool) bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replace(s, e, "")
	}
	if m.head == 0 {
		return false
	}
	from := m.PrevGrapheme(m.head)
	if word {
		from = m.PrevWordStart(m.head)
	}
	return m.replace(from, m.head, "")
}

// DeleteForward deletes the selection, or else the grapheme (or word) after the caret.
func (m *Model) DeleteForward(word bool) bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replace(s, e, "")
	}
	if m.head == len(m.text) {
		return false
	}
	to := m.NextGrapheme(m.head)
	if word {
		to = m.NextWordEnd(m.head)
	}
	return m.replace(m.head, to, "")
}

// DeleteToStart deletes from the start of the text to the caret, or the selection if any.
func (m *Model) DeleteToStart() bool {
	if m.HasSelection() {
		s, e := m.Selection()
		return m.replace(s, e, "")
	}
	return m.replace(0, m.head, "")
}

// Compose replaces [start, end) with preedit text and marks it. The rune cap is not applied to
// preedit text; it applies when the composition is committed through Insert. When hasSel is set,
// selStart and selEnd are UTF-16 offsets relative to the inserted text and become the selection;
// otherwise the caret goes to the end of the preedit. An empty text removes the marked range.
func (m *Model) Compose(start, end int, text string, selStart, selEnd int, hasSel bool) {
	m.clamp()
	start, end = snapRune(m.text, min(start, end)), snapRune(m.text, max(start, end))
	clean := sanitizeTyped(text)
	m.text = m.text[:start] + clean + m.text[end:]
	m.marked = clean != ""
	m.markStart, m.markEnd = start, start+len(clean)
	m.anchor, m.head = start+len(clean), start+len(clean)
	if hasSel {
		m.anchor = start + OffsetFromUTF16(clean, selStart)
		m.head = start + OffsetFromUTF16(clean, selEnd)
	}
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
	prev := 0
	for _, b := range graphemes(m.text) {
		if b >= i {
			break
		}
		prev = b
	}
	return prev
}

// NextGrapheme returns the end of the grapheme cluster that starts at or contains i.
func (m *Model) NextGrapheme(i int) int {
	for _, b := range graphemes(m.text) {
		if b > i {
			return b
		}
	}
	return len(m.text)
}

// PrevWordStart returns the start of the nearest word (UAX #29) that starts before i, or 0.
func (m *Model) PrevWordStart(i int) int {
	prev := 0
	for _, w := range words(m.text) {
		if w.start >= i {
			break
		}
		prev = w.start
	}
	return prev
}

// NextWordEnd returns the end of the nearest word (UAX #29) that ends after i, or len(Text).
func (m *Model) NextWordEnd(i int) int {
	for _, w := range words(m.text) {
		if w.end > i {
			return w.end
		}
	}
	return len(m.text)
}

// ToUTF16 converts a byte offset in Text to a UTF-16 offset.
func (m *Model) ToUTF16(i int) int { return OffsetToUTF16(m.text, i) }

// FromUTF16 converts a UTF-16 offset to a byte offset in Text.
func (m *Model) FromUTF16(u int) int { return OffsetFromUTF16(m.text, u) }

// LenUTF16 returns the length of Text in UTF-16 code units.
func (m *Model) LenUTF16() int { return utf16Len(m.text) }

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

func (m *Model) replace(start, end int, clean string) bool {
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
	m.marked = false
	if clean == "" && start == end {
		return false
	}
	before := m.text
	m.text = m.text[:start] + clean + m.text[end:]
	m.anchor = start + len(clean)
	m.head = m.anchor
	return m.text != before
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

func sanitizeTyped(s string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) || r == ' ' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

func sanitizePaste(s string) string {
	return sanitizeTyped(strings.ReplaceAll(s, "\t", " "))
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
