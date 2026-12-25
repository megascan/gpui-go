package textinput

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

func refSnapGrapheme(s string, i int) int {
	i = max(0, min(i, len(s)))
	if i == len(s) {
		return i
	}
	return refPrevGrapheme(s, i+1)
}

func refPrevGrapheme(s string, i int) int {
	prev := 0
	for _, b := range graphemes(s) {
		if b >= i {
			break
		}
		prev = b
	}
	return prev
}

func refNextGrapheme(s string, i int) int {
	for _, b := range graphemes(s) {
		if b > i {
			return b
		}
	}
	return len(s)
}

func refPrevWordStart(s string, i int) int {
	prev := 0
	for _, w := range words(s) {
		if w.start >= i {
			break
		}
		prev = w.start
	}
	return prev
}

func refNextWordEnd(s string, i int) int {
	for _, w := range words(s) {
		if w.end > i {
			return w.end
		}
	}
	return len(s)
}

func refWordRangeAt(s string, i int) (int, int) {
	i = snapRune(s, i)
	if s == "" {
		return 0, 0
	}
	ws := words(s)
	for _, w := range ws {
		if i >= w.start && i < w.end {
			return w.start, w.end
		}
	}
	for _, w := range ws {
		if i == w.end {
			return w.start, w.end
		}
	}
	start, end := 0, len(s)
	for _, w := range ws {
		if w.end <= i {
			start = w.end
		}
		if w.start > i {
			end = w.start
			break
		}
	}
	return start, end
}

func buildTestDocument(targetBytes int, multiline bool) string {
	var b strings.Builder
	b.Grow(targetBytes + 128)
	chunks := []string{
		"The quick brown fox jumps over the lazy dog 42.5 times, don't stop! ",
		"foo_bar_baz123 café résumé naïve a👍🏽e\u0301 ",
		"👨‍👩‍👧‍👦 🇺🇸🇬🇧🇯🇵 漢字かなカナ ",
		"hello:world;3,141.59 (test) [abc] {xyz} ",
	}
	sep := " "
	if multiline {
		sep = "\n"
	}
	idx := 0
	for b.Len() < targetBytes {
		b.WriteString(chunks[idx%len(chunks)])
		if idx%3 == 2 {
			b.WriteString(sep)
		}
		idx++
	}
	return b.String()[:snapRune(b.String(), targetBytes)]
}

func TestModel_SegmentationDifferential(t *testing.T) {
	flag := "🇺🇸"
	ri := "🇺"
	zwjFamily := "👨‍👩‍👧‍👦"
	combiningRun := "e" + strings.Repeat("\u0301", 320)
	longWord := strings.Repeat("a", 320)
	longSpaces := "alpha" + strings.Repeat(" ", 320) + "beta"
	longBlankLines := "alpha" + strings.Repeat("\n", 180) + "beta"
	longPunct := "alpha" + strings.Repeat(".,;:", 90) + "beta"

	cases := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"single-ascii", "a"},
		{"ascii-prose", "hello, world! don't stop at 3.14 or foo_bar."},
		{"crlf-direct", "first\r\nsecond\r\n\r\nthird\rend"},
		{"lf-multiline", "first\n\n   \n\t\nsecond line\nthird"},
		{"cross-line-gaps", "one   \n  \n\n  two\n...   \nthree"},
		{"ri-odd-1", "x" + ri + "y"},
		{"ri-even-2", "x" + flag + "y"},
		{"ri-odd-3", "x" + flag + ri + "y"},
		{"ri-odd-199", "a " + strings.Repeat(ri, 199) + " b"},
		{"ri-even-200", "a " + strings.Repeat(ri, 200) + " b"},
		{"ri-with-extend", "a " + ri + "\u0301" + ri + "\u0301" + ri + " b"},
		{"zwj-emoji-chains", "hi " + strings.Repeat(zwjFamily, 25) + " 👋🏽 1\uFE0F\u20E3 #️⃣ end"},
		{"long-combining-run", "start " + combiningRun + " end"},
		{"hangul-jamo", "한글 \u1100\u1161\u11A8 \u1100\u1100\u1161\u1161\u11A8\u11A8 \uAC00\u11A8 \uAC01\u11A8 end"},
		{"indic-conjuncts", "नमस्ते क्ष त्र ज्ञ क\u094Dष क\u094D\u200Dष क\u094D\u093Cष \u093E end"},
		{"space-before-indic-vowel", "foo \u093Ebar\n\u093Ebaz"},
		{"cjk-latin-mixed", "漢字helloかなカタカナworld日本語123漢字漢字漢字"},
		{"contractions-decimals-hebrew", "don't can't 3.14 1,000.50 foo_bar א'ב א\"ב \"quoted\" 'single'"},
		{"long-word-exceeding-window", "pre " + longWord + " post"},
		{"long-spaces-exceeding-window", longSpaces},
		{"long-blank-lines-exceeding-window", longBlankLines},
		{"long-punct-exceeding-window", longPunct},
		{"only-spaces", strings.Repeat(" ", 300)},
		{"only-newlines", strings.Repeat("\n", 300)},
		{"prepend-and-spacingmark", "a\u0600b\u0903c"},
		{"katakana-run", "a " + strings.Repeat("カ", 150) + " b"},
		{"pure-cjk-long", strings.Repeat("漢字日本語", 80)},
		{"pure-hiragana-long", strings.Repeat("あいうえお", 80)},
		{"window-edge-contractions", strings.Repeat("x ", 31) + "don't 3.14 foo_bar א\"ב א'ב " + strings.Repeat("y ", 35)},
		{"window-edge-flags", strings.Repeat("a ", 30) + strings.Repeat(ri, 17) + " " + strings.Repeat("b ", 30)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := Model{text: tc.text, multiline: true}
			offsets := make([]int, 0, len(tc.text)+3)
			offsets = append(offsets, -1)
			for i := 0; i <= len(tc.text); i++ {
				offsets = append(offsets, i)
			}
			offsets = append(offsets, len(tc.text)+1)

			for _, i := range offsets {
				if got, want := m.SnapGrapheme(i), refSnapGrapheme(tc.text, i); got != want {
					t.Fatalf("SnapGrapheme(%d) = %d, want %d", i, got, want)
				}
				if got, want := m.PrevGrapheme(i), refPrevGrapheme(tc.text, i); got != want {
					t.Fatalf("PrevGrapheme(%d) = %d, want %d", i, got, want)
				}
				if got, want := m.NextGrapheme(i), refNextGrapheme(tc.text, i); got != want {
					t.Fatalf("NextGrapheme(%d) = %d, want %d", i, got, want)
				}
				if got, want := m.PrevWordStart(i), refPrevWordStart(tc.text, i); got != want {
					t.Fatalf("PrevWordStart(%d) = %d, want %d", i, got, want)
				}
				if got, want := m.NextWordEnd(i), refNextWordEnd(tc.text, i); got != want {
					t.Fatalf("NextWordEnd(%d) = %d, want %d", i, got, want)
				}
				gotS, gotE := m.wordRangeAt(i)
				wantS, wantE := refWordRangeAt(tc.text, i)
				if gotS != wantS || gotE != wantE {
					t.Fatalf("wordRangeAt(%d) = (%d, %d), want (%d, %d)", i, gotS, gotE, wantS, wantE)
				}
			}
		})
	}
}

func TestModel_SegmentationInvalidUTF8Fallback(t *testing.T) {
	m := Model{text: "a\xffb\xfe\x80c"}
	for i := -1; i <= len(m.text)+1; i++ {
		if got, want := m.PrevGrapheme(i), refPrevGrapheme(m.text, i); got != want {
			t.Fatalf("PrevGrapheme(%d) = %d, want %d", i, got, want)
		}
		if got, want := m.NextGrapheme(i), refNextGrapheme(m.text, i); got != want {
			t.Fatalf("NextGrapheme(%d) = %d, want %d", i, got, want)
		}
		if got, want := m.SnapGrapheme(i), refSnapGrapheme(m.text, i); got != want {
			t.Fatalf("SnapGrapheme(%d) = %d, want %d", i, got, want)
		}
		if got, want := m.PrevWordStart(i), refPrevWordStart(m.text, i); got != want {
			t.Fatalf("PrevWordStart(%d) = %d, want %d", i, got, want)
		}
		if got, want := m.NextWordEnd(i), refNextWordEnd(m.text, i); got != want {
			t.Fatalf("NextWordEnd(%d) = %d, want %d", i, got, want)
		}
	}
}

func TestModel_SegmentationValueCopySafety(t *testing.T) {
	doc := buildTestDocument(8192, true)
	m1 := NewMultilineModel(doc, 0)
	m2 := m1

	var wg sync.WaitGroup
	wg.Add(2)
	run := func(m *Model, start int) {
		defer wg.Done()
		m.MoveTo(start, false)
		for range 200 {
			m.MoveLeft(false, false)
			m.MoveRight(false, false)
			m.MoveLeft(true, false)
			m.MoveRight(true, false)
			m.SelectWordAt(m.Head())
		}
	}
	go run(&m1, len(doc)/3)
	go run(&m2, 2*len(doc)/3)
	wg.Wait()
}

func TestModel_SafeBoundaryTablesMatchSegmenter(t *testing.T) {
	var seg segmenter.Segmenter
	for r := rune(0x20); r <= 0x7E; r++ {
		s := string([]rune{'a', r, 'b'})
		if err := seg.InitWithString(s); err != nil {
			t.Fatalf("InitWithString(%q): %v", s, err)
		}
		it := seg.GraphemeIterator()
		count := 0
		for it.Next() {
			count++
		}
		if count != 3 {
			t.Fatalf("ASCII rune %U broke grapheme count = %d, want 3", r, count)
		}
	}
	for _, rng := range [][2]rune{{0x4E00, 0x9FFF}, {0x3041, 0x3096}, {0x30A1, 0x30FA}} {
		for r := rng[0]; r <= rng[1]; r++ {
			if !utf8.ValidRune(r) {
				continue
			}
			s := string([]rune{'a', r, 'b'})
			if err := seg.InitWithString(s); err != nil {
				t.Fatalf("InitWithString(%U): %v", r, err)
			}
			it := seg.GraphemeIterator()
			count := 0
			for it.Next() {
				count++
			}
			if count != 3 {
				t.Fatalf("rune %U broke grapheme count = %d, want 3", r, count)
			}
		}
	}
}

func TestModel_SegmentationBoundedAllocs100KB(t *testing.T) {
	const maxBytesPerOp = 16 * 1024
	for _, multiline := range []bool{false, true} {
		mode := "single"
		if multiline {
			mode = "multi"
		}
		doc := buildTestDocument(100*1024, multiline)
		mid := snapRune(doc, len(doc)/2)

		queries := []struct {
			name string
			fn   func(m *Model)
		}{
			{"MoveLeftRightChar", func(m *Model) { m.MoveLeft(false, false); m.MoveRight(false, false) }},
			{"SnapGrapheme", func(m *Model) { _ = m.SnapGrapheme(mid) }},
			{"PrevGrapheme", func(m *Model) { _ = m.PrevGrapheme(mid) }},
			{"NextGrapheme", func(m *Model) { _ = m.NextGrapheme(mid) }},
			{"PrevWordStart", func(m *Model) { _ = m.PrevWordStart(mid) }},
			{"NextWordEnd", func(m *Model) { _ = m.NextWordEnd(mid) }},
			{"SelectWordAt", func(m *Model) { m.SelectWordAt(mid) }},
		}

		const iters = 200
		for _, q := range queries {
			m := Model{text: doc, multiline: multiline, anchor: mid, head: mid}
			q.fn(&m)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			for range iters {
				q.fn(&m)
			}
			runtime.ReadMemStats(&after)
			bytesPerOp := (after.TotalAlloc - before.TotalAlloc) / iters
			if bytesPerOp > maxBytesPerOp {
				t.Fatalf("%s/%s allocated %d B/op on 100KB doc, want <= %d B/op", q.name, mode, bytesPerOp, maxBytesPerOp)
			}
		}
	}
}

func BenchmarkModel_Segmentation(b *testing.B) {
	sizes := []struct {
		name  string
		bytes int
	}{
		{"1KB", 1024},
		{"10KB", 10 * 1024},
		{"100KB", 100 * 1024},
	}
	modes := []struct {
		name      string
		multiline bool
	}{
		{"single", false},
		{"multi", true},
	}

	for _, mode := range modes {
		for _, sz := range sizes {
			doc := buildTestDocument(sz.bytes, mode.multiline)
			mid := snapRune(doc, len(doc)/2)
			prefix := fmt.Sprintf("%s_%s", mode.name, sz.name)

			b.Run("MoveLeftRightChar/"+prefix, func(b *testing.B) {
				m := NewModel(doc, 0)
				if mode.multiline {
					m = NewMultilineModel(doc, 0)
				}
				m.MoveTo(mid, false)
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					m.MoveLeft(false, false)
					m.MoveRight(false, false)
				}
			})

			b.Run("SnapGrapheme/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					_ = m.SnapGrapheme(mid)
				}
			})

			b.Run("NextGrapheme/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					_ = m.NextGrapheme(mid)
				}
			})

			b.Run("PrevWordStart/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					_ = m.PrevWordStart(mid)
				}
			})

			b.Run("NextWordEnd/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					_ = m.NextWordEnd(mid)
				}
			})

			b.Run("SelectWordAt/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					m.SelectWordAt(mid)
				}
			})

			b.Run("DeleteBackwardWord/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					m.text = doc
					m.anchor = mid
					m.head = mid
					m.undo = m.undo[:0]
					m.DeleteBackward(true)
				}
			})

			b.Run("DeleteForwardWord/"+prefix, func(b *testing.B) {
				m := Model{text: doc, multiline: mode.multiline}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					m.text = doc
					m.anchor = mid
					m.head = mid
					m.undo = m.undo[:0]
					m.DeleteForward(true)
				}
			})
		}
	}
}
