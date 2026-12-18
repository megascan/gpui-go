// Package grapheme segments strings into Unicode UAX #29 extended grapheme clusters.
package grapheme

import (
	"iter"

	"github.com/rivo/uniseg"
)

// Span is one extended grapheme cluster and its byte offset in the source string.
type Span struct {
	// Start is the starting byte offset of Text in the source string.
	Start int
	// Text is the substring for this extended grapheme cluster.
	Text string
}

// All yields each extended grapheme cluster in s in order.
func All(s string) iter.Seq[Span] {
	return func(yield func(Span) bool) {
		if s == "" {
			return
		}
		gr := uniseg.NewGraphemes(s)
		for gr.Next() {
			start, end := gr.Positions()
			if !yield(Span{Start: start, Text: s[start:end]}) {
				return
			}
		}
	}
}

// Spans returns all extended grapheme clusters in s.
func Spans(s string) []Span {
	if s == "" {
		return nil
	}
	var spans []Span
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		start, end := gr.Positions()
		spans = append(spans, Span{Start: start, Text: s[start:end]})
	}
	return spans
}

// Indices returns the starting byte offset of each extended grapheme cluster in s.
func Indices(s string) []int {
	if s == "" {
		return nil
	}
	var indices []int
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		start, _ := gr.Positions()
		indices = append(indices, start)
	}
	return indices
}

// FirstLen reports the byte length of the first extended grapheme cluster in s.
func FirstLen(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	gr := uniseg.NewGraphemes(s)
	if !gr.Next() {
		return 0, false
	}
	start, end := gr.Positions()
	return end - start, true
}
