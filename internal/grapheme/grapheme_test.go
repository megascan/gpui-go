package grapheme

import (
	"slices"
	"testing"
)

func TestSpansAdjacentEmojiBeforeZWJ(t *testing.T) {
	text := "A界😀👨‍👩‍👧‍👦が"
	wantTexts := []string{"A", "界", "😀", "👨‍👩‍👧‍👦", "が"}
	spans := Spans(text)
	var gotTexts []string
	var gotIndices []int
	for _, sp := range spans {
		gotTexts = append(gotTexts, sp.Text)
		gotIndices = append(gotIndices, sp.Start)
		if text[sp.Start:sp.Start+len(sp.Text)] != sp.Text {
			t.Fatalf("span %+v does not match slice of %q", sp, text)
		}
	}
	if !slices.Equal(gotTexts, wantTexts) {
		t.Fatalf("Spans(%q) = %q, want %q", text, gotTexts, wantTexts)
	}
	if !slices.Equal(Indices(text), gotIndices) {
		t.Fatalf("Indices(%q) = %v, want %v", text, Indices(text), gotIndices)
	}
	var iterSpans []Span
	for sp := range All(text) {
		iterSpans = append(iterSpans, sp)
	}
	if !slices.Equal(iterSpans, spans) {
		t.Fatalf("All(%q) = %+v, want %+v", text, iterSpans, spans)
	}
}

func TestSpansEdgeCases(t *testing.T) {
	if spans := Spans(""); spans != nil {
		t.Fatalf("Spans(\"\") = %+v, want nil", spans)
	}
	if indices := Indices(""); indices != nil {
		t.Fatalf("Indices(\"\") = %v, want nil", indices)
	}
	if n, ok := FirstLen(""); ok || n != 0 {
		t.Fatalf("FirstLen(\"\") = (%d, %v), want (0, false)", n, ok)
	}
	zwj := "👨‍👩‍👧‍👦"
	if n, ok := FirstLen(zwj); !ok || n != len(zwj) {
		t.Fatalf("FirstLen(%q) = (%d, %v), want (%d, true)", zwj, n, ok, len(zwj))
	}
	pair := "😀" + zwj
	if n, ok := FirstLen(pair); !ok || n != len("😀") {
		t.Fatalf("FirstLen(%q) = (%d, %v), want (%d, true)", pair, n, ok, len("😀"))
	}
	clusters := []string{"1️⃣", "👍🏽", "🇯🇵", "👩‍💻", "👨‍👩‍👧‍👦", "が", "\r\n"}
	joined := ""
	for _, c := range clusters {
		joined += c
	}
	var got []string
	for sp := range All(joined) {
		got = append(got, sp.Text)
	}
	if !slices.Equal(got, clusters) {
		t.Fatalf("All(%q) = %q, want %q", joined, got, clusters)
	}
}
