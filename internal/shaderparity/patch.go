// Package shaderparity verifies embedded shaders against pinned upstream hashes and registered patches.
package shaderparity

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

type lineSlice struct {
	content string
	ending  string
}

type hunkHeader struct {
	oldStart int
	oldCount int
	newStart int
	newCount int
	raw      string
}

// ApplyUnifiedDiff applies a unified diff patch to src in memory and returns the patched bytes.
func ApplyUnifiedDiff(src, patch []byte) ([]byte, error) {
	srcLines := splitLinesKeepEnding(string(src))
	patchLines := splitPatchLines(string(patch))

	hunkIdx := 0
	srcPos := 0
	var out []lineSlice

	i := 0
	for i < len(patchLines) {
		line := patchLines[i]
		if !strings.HasPrefix(line, "@@ ") {
			i++
			continue
		}
		hdr, err := parseHunkHeader(line)
		if err != nil {
			return nil, fmt.Errorf("hunk %d: %w", hunkIdx+1, err)
		}
		hunkIdx++
		i++

		targetPos := hdr.oldStart - 1
		if hdr.oldCount == 0 {
			targetPos = hdr.oldStart
		}
		if targetPos < srcPos {
			return nil, fmt.Errorf("hunk %d (%s): starts at line %d before current position %d", hunkIdx, hdr.raw, targetPos+1, srcPos+1)
		}
		if targetPos > len(srcLines) {
			return nil, fmt.Errorf("hunk %d (%s): starts at line %d past end of file (%d lines)", hunkIdx, hdr.raw, targetPos+1, len(srcLines))
		}
		out = append(out, srcLines[srcPos:targetPos]...)
		srcPos = targetPos

		oldRem := hdr.oldCount
		newRem := hdr.newCount
		lastOp := byte(0)

		for oldRem > 0 || newRem > 0 {
			if i >= len(patchLines) {
				return nil, fmt.Errorf("hunk %d (%s): unexpected EOF with %d old and %d new lines remaining", hunkIdx, hdr.raw, oldRem, newRem)
			}
			pline := patchLines[i]
			i++

			if strings.HasPrefix(pline, `\ No newline at end of file`) {
				switch lastOp {
				case '+', ' ':
					if len(out) > 0 {
						out[len(out)-1].ending = ""
					}
				case '-':
					if srcPos > 0 && srcLines[srcPos-1].ending != "" {
						return nil, fmt.Errorf("hunk %d (%s): expected no trailing newline on removed line %d", hunkIdx, hdr.raw, srcPos)
					}
				}
				continue
			}

			var op byte
			var body string
			if pline == "" {
				op = ' '
				body = ""
			} else {
				op = pline[0]
				body = pline[1:]
			}

			switch op {
			case ' ':
				if oldRem <= 0 || newRem <= 0 {
					return nil, fmt.Errorf("hunk %d (%s): unexpected context line %q", hunkIdx, hdr.raw, body)
				}
				if srcPos >= len(srcLines) {
					return nil, fmt.Errorf("hunk %d (%s): context line %d past end of source", hunkIdx, hdr.raw, srcPos+1)
				}
				if srcLines[srcPos].content != body {
					return nil, fmt.Errorf("hunk %d (%s): context mismatch at line %d: got %q, want %q", hunkIdx, hdr.raw, srcPos+1, srcLines[srcPos].content, body)
				}
				out = append(out, srcLines[srcPos])
				srcPos++
				oldRem--
				newRem--
				lastOp = ' '
			case '-':
				if oldRem <= 0 {
					return nil, fmt.Errorf("hunk %d (%s): unexpected removal line %q", hunkIdx, hdr.raw, body)
				}
				if srcPos >= len(srcLines) {
					return nil, fmt.Errorf("hunk %d (%s): removal at line %d past end of source", hunkIdx, hdr.raw, srcPos+1)
				}
				if srcLines[srcPos].content != body {
					return nil, fmt.Errorf("hunk %d (%s): removal mismatch at line %d: got %q, want %q", hunkIdx, hdr.raw, srcPos+1, srcLines[srcPos].content, body)
				}
				srcPos++
				oldRem--
				lastOp = '-'
			case '+':
				if newRem <= 0 {
					return nil, fmt.Errorf("hunk %d (%s): unexpected addition line %q", hunkIdx, hdr.raw, body)
				}
				ending := detectLineEnding(srcLines, srcPos)
				out = append(out, lineSlice{content: body, ending: ending})
				newRem--
				lastOp = '+'
			default:
				return nil, fmt.Errorf("hunk %d (%s): invalid diff prefix %q", hunkIdx, hdr.raw, string(op))
			}
		}

		if i < len(patchLines) && strings.HasPrefix(patchLines[i], `\ No newline at end of file`) {
			i++
			switch lastOp {
			case '+', ' ':
				if len(out) > 0 {
					out[len(out)-1].ending = ""
				}
			case '-':
				if srcPos > 0 && srcLines[srcPos-1].ending != "" {
					return nil, fmt.Errorf("hunk %d (%s): expected no trailing newline on removed line %d", hunkIdx, hdr.raw, srcPos)
				}
			}
		}
	}

	if hunkIdx == 0 {
		return nil, fmt.Errorf("patch contains no hunks")
	}

	out = append(out, srcLines[srcPos:]...)

	var buf bytes.Buffer
	buf.Grow(len(src))
	for _, l := range out {
		buf.WriteString(l.content)
		buf.WriteString(l.ending)
	}
	return buf.Bytes(), nil
}

func splitLinesKeepEnding(s string) []lineSlice {
	if s == "" {
		return nil
	}
	var lines []lineSlice
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if i > start && s[i-1] == '\r' {
				lines = append(lines, lineSlice{content: s[start : i-1], ending: "\r\n"})
			} else {
				lines = append(lines, lineSlice{content: s[start:i], ending: "\n"})
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, lineSlice{content: s[start:], ending: ""})
	}
	return lines
}

func splitPatchLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func detectLineEnding(srcLines []lineSlice, pos int) string {
	if pos < len(srcLines) && srcLines[pos].ending != "" {
		return srcLines[pos].ending
	}
	if pos > 0 && srcLines[pos-1].ending != "" {
		return srcLines[pos-1].ending
	}
	for _, l := range srcLines {
		if l.ending != "" {
			return l.ending
		}
	}
	return "\n"
}

func parseHunkHeader(line string) (hunkHeader, error) {
	rest, ok := strings.CutPrefix(line, "@@ ")
	if !ok {
		return hunkHeader{}, fmt.Errorf("invalid hunk header %q", line)
	}
	end := strings.Index(rest, " @@")
	if end < 0 {
		return hunkHeader{}, fmt.Errorf("invalid hunk header %q", line)
	}
	fields := strings.Fields(rest[:end])
	if len(fields) != 2 {
		return hunkHeader{}, fmt.Errorf("invalid hunk header %q", line)
	}
	oldStart, oldCount, err := parseRange(fields[0], '-')
	if err != nil {
		return hunkHeader{}, fmt.Errorf("invalid hunk header %q: %w", line, err)
	}
	newStart, newCount, err := parseRange(fields[1], '+')
	if err != nil {
		return hunkHeader{}, fmt.Errorf("invalid hunk header %q: %w", line, err)
	}
	return hunkHeader{
		oldStart: oldStart,
		oldCount: oldCount,
		newStart: newStart,
		newCount: newCount,
		raw:      strings.TrimSpace(line[:end+6]),
	}, nil
}

func parseRange(tok string, prefix byte) (int, int, error) {
	if len(tok) < 2 || tok[0] != prefix {
		return 0, 0, fmt.Errorf("bad range %q", tok)
	}
	body := tok[1:]
	if before, after, hasComma := strings.Cut(body, ","); hasComma {
		start, err := strconv.Atoi(before)
		if err != nil || start < 0 {
			return 0, 0, fmt.Errorf("bad range start %q", tok)
		}
		count, err := strconv.Atoi(after)
		if err != nil || count < 0 {
			return 0, 0, fmt.Errorf("bad range count %q", tok)
		}
		return start, count, nil
	}
	start, err := strconv.Atoi(body)
	if err != nil || start < 0 {
		return 0, 0, fmt.Errorf("bad range start %q", tok)
	}
	return start, 1, nil
}
