package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

type linkRewrite struct {
	Source    string
	Output    string
	Line      int
	Original  string
	Rewritten string
}

type anchorCache struct {
	root  string
	cache map[string]map[string]bool
}

func newAnchorCache(root string) *anchorCache {
	return &anchorCache{
		root:  root,
		cache: map[string]map[string]bool{},
	}
}

func (ac *anchorCache) hasAnchor(relPath, anchor string) (bool, error) {
	anchors, ok := ac.cache[relPath]
	if !ok {
		data, err := os.ReadFile(filepath.Join(ac.root, filepath.FromSlash(relPath)))
		if err != nil {
			return false, err
		}
		anchors = extractAnchors(string(data))
		ac.cache[relPath] = anchors
	}
	return anchors[anchor], nil
}

func extractAnchors(markdown string) map[string]bool {
	anchors := map[string]bool{}
	counts := map[string]int{}
	inFence := false
	var fenceChar byte
	fenceLen := 0

	for _, line := range strings.Split(markdown, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if nextIn, nextCh, nextLen, toggled := updateFence(line, inFence, fenceChar, fenceLen); toggled {
			inFence, fenceChar, fenceLen = nextIn, nextCh, nextLen
			continue
		}
		if inFence {
			continue
		}
		heading, ok := parseATXHeading(line)
		if !ok {
			continue
		}
		base := gfmSlug(heading)
		n := counts[base]
		counts[base] = n + 1
		if n == 0 {
			anchors[base] = true
		} else {
			anchors[fmt.Sprintf("%s-%d", base, n)] = true
		}
	}
	return anchors
}

func updateFence(line string, inFence bool, fenceChar byte, fenceLen int) (bool, byte, int, bool) {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' && spaces < 4 {
		spaces++
	}
	if spaces == 4 || spaces >= len(line) {
		return inFence, fenceChar, fenceLen, false
	}
	ch := line[spaces]
	if ch != '`' && ch != '~' {
		return inFence, fenceChar, fenceLen, false
	}
	n := 0
	for spaces+n < len(line) && line[spaces+n] == ch {
		n++
	}
	if n < 3 {
		return inFence, fenceChar, fenceLen, false
	}
	rest := line[spaces+n:]
	if !inFence {
		if ch == '`' && strings.ContainsRune(rest, '`') {
			return inFence, fenceChar, fenceLen, false
		}
		return true, ch, n, true
	}
	if ch == fenceChar && n >= fenceLen && strings.TrimSpace(rest) == "" {
		return false, 0, 0, true
	}
	return inFence, fenceChar, fenceLen, false
}

func parseATXHeading(line string) (string, bool) {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' && spaces < 4 {
		spaces++
	}
	if spaces == 4 || spaces >= len(line) || line[spaces] != '#' {
		return "", false
	}
	hashes := 0
	for spaces+hashes < len(line) && line[spaces+hashes] == '#' {
		hashes++
	}
	if hashes < 1 || hashes > 6 {
		return "", false
	}
	rest := line[spaces+hashes:]
	if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	trimmed := strings.TrimRight(rest, "#")
	if len(trimmed) < len(rest) && (trimmed == "" || strings.HasSuffix(trimmed, " ") || strings.HasSuffix(trimmed, "\t")) {
		rest = strings.TrimSpace(trimmed)
	}
	if rest == "" {
		return "", false
	}
	return rest, true
}

func gfmSlug(heading string) string {
	plain := stripInlineMarkdown(heading)
	plain = strings.ToLower(strings.TrimSpace(plain))
	var b strings.Builder
	for _, r := range plain {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

func stripInlineMarkdown(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '`' {
			ticks := countRun(s, i, '`')
			if end := findClosingTicks(s, i+ticks, ticks); end >= 0 {
				b.WriteString(s[i+ticks : end])
				i = end + ticks
				continue
			}
		}
		if s[i] == '[' {
			if closeBr, closePar, ok := parseLinkSpan(s, i); ok {
				b.WriteString(stripInlineMarkdown(s[i+1 : closeBr]))
				i = closePar + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func countRun(s string, start int, ch byte) int {
	n := 0
	for start+n < len(s) && s[start+n] == ch {
		n++
	}
	return n
}

func findClosingTicks(s string, start, count int) int {
	for i := start; i < len(s); {
		if s[i] == '`' {
			run := countRun(s, i, '`')
			if run == count {
				return i
			}
			i += run
			continue
		}
		i++
	}
	return -1
}

func parseLinkSpan(s string, openBracket int) (closeBracket, closeParen int, ok bool) {
	depth := 0
	i := openBracket
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == '`' {
			ticks := countRun(s, i, '`')
			if end := findClosingTicks(s, i+ticks, ticks); end >= 0 {
				i = end + ticks
				continue
			}
		}
		if s[i] == '[' {
			depth++
		} else if s[i] == ']' {
			depth--
			if depth == 0 {
				closeBracket = i
				break
			}
		}
		i++
	}
	if depth != 0 || closeBracket+1 >= len(s) || s[closeBracket+1] != '(' {
		return 0, 0, false
	}
	parenDepth := 0
	j := closeBracket + 1
	for j < len(s) {
		if s[j] == '\\' && j+1 < len(s) {
			j += 2
			continue
		}
		if s[j] == '(' {
			parenDepth++
		} else if s[j] == ')' {
			parenDepth--
			if parenDepth == 0 {
				return closeBracket, j, true
			}
		}
		j++
	}
	return 0, 0, false
}

func rewriteMarkdown(root string, m *manifest, page pageSpec, content string, slugBySource map[string]string, homeAliases map[string]bool, anchors *anchorCache) (string, []linkRewrite, []problem) {
	lines := strings.Split(content, "\n")
	var outLines []string
	var rewrites []linkRewrite
	var probs []problem

	inFence := false
	var fenceChar byte
	fenceLen := 0
	outputName := page.Slug + ".md"

	for idx, rawLine := range lines {
		lineNum := idx + 1
		hasCR := strings.HasSuffix(rawLine, "\r")
		line := strings.TrimSuffix(rawLine, "\r")

		if nextIn, nextCh, nextLen, toggled := updateFence(line, inFence, fenceChar, fenceLen); toggled {
			inFence, fenceChar, fenceLen = nextIn, nextCh, nextLen
			outLines = append(outLines, rawLine)
			continue
		}
		if inFence {
			outLines = append(outLines, rawLine)
			continue
		}

		rewritten, lineRewrites, lineProbs := rewriteLine(root, m, page.Source, outputName, lineNum, line, slugBySource, homeAliases, anchors)
		rewrites = append(rewrites, lineRewrites...)
		probs = append(probs, lineProbs...)
		if hasCR {
			rewritten += "\r"
		}
		outLines = append(outLines, rewritten)
	}

	return strings.Join(outLines, "\n"), rewrites, probs
}

func rewriteLine(root string, m *manifest, sourceRel, outputName string, lineNum int, line string, slugBySource map[string]string, homeAliases map[string]bool, anchors *anchorCache) (string, []linkRewrite, []problem) {
	var b strings.Builder
	var rewrites []linkRewrite
	var probs []problem

	for i := 0; i < len(line); {
		if line[i] == '\\' && i+1 < len(line) {
			b.WriteString(line[i : i+2])
			i += 2
			continue
		}
		if line[i] == '`' {
			ticks := countRun(line, i, '`')
			if end := findClosingTicks(line, i+ticks, ticks); end >= 0 {
				b.WriteString(line[i : end+ticks])
				i = end + ticks
				continue
			}
			b.WriteString(line[i : i+ticks])
			i += ticks
			continue
		}
		if line[i] == '[' {
			closeBr, closePar, ok := parseLinkSpan(line, i)
			if ok {
				rawDest := line[closeBr+2 : closePar]
				urlPart, suffix, wrapped := splitLinkDest(rawDest)
				newURL, changed, prob := resolveAndRewriteTarget(root, m, sourceRel, lineNum, urlPart, slugBySource, homeAliases, anchors)
				if prob != nil {
					probs = append(probs, *prob)
				}
				if changed {
					rewrites = append(rewrites, linkRewrite{
						Source:    sourceRel,
						Output:    outputName,
						Line:      lineNum,
						Original:  urlPart,
						Rewritten: newURL,
					})
				}
				b.WriteString(line[i : closeBr+2])
				if wrapped {
					b.WriteByte('<')
					b.WriteString(newURL)
					b.WriteByte('>')
				} else {
					b.WriteString(newURL)
				}
				b.WriteString(suffix)
				b.WriteByte(')')
				i = closePar + 1
				continue
			}
		}
		b.WriteByte(line[i])
		i++
	}

	return b.String(), rewrites, probs
}

func splitLinkDest(raw string) (urlPart, suffix string, wrapped bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw, "", false
	}
	if strings.HasPrefix(trimmed, "<") {
		if end := strings.IndexByte(trimmed, '>'); end > 0 {
			return trimmed[1:end], trimmed[end+1:], true
		}
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] == ' ' || trimmed[i] == '\t' {
			return trimmed[:i], trimmed[i:], false
		}
	}
	return trimmed, "", false
}

func isExternalURL(target string) bool {
	lower := strings.ToLower(target)
	for _, prefix := range []string{"http://", "https://", "mailto:", "tel:", "data:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func resolveAndRewriteTarget(root string, m *manifest, sourceRel string, lineNum int, target string, slugBySource map[string]string, homeAliases map[string]bool, anchors *anchorCache) (string, bool, *problem) {
	if target == "" || isExternalURL(target) {
		return target, false, nil
	}

	targetPath, frag, hasFrag := strings.Cut(target, "#")
	if targetPath == "" {
		if hasFrag {
			ok, err := anchors.hasAnchor(sourceRel, frag)
			if err != nil {
				return target, false, &problem{File: sourceRel, Line: lineNum, Msg: fmt.Sprintf("read %s for anchor #%s: %v", sourceRel, frag, err)}
			}
			if !ok {
				return target, false, &problem{File: sourceRel, Line: lineNum, Msg: fmt.Sprintf("broken same-page anchor #%s", frag)}
			}
		}
		return target, false, nil
	}

	srcDir := path.Dir(sourceRel)
	resolved := path.Clean(path.Join(srcDir, targetPath))
	if resolved == ".." || strings.HasPrefix(resolved, "../") || strings.HasPrefix(resolved, "/") {
		return target, false, &problem{File: sourceRel, Line: lineNum, Msg: fmt.Sprintf("relative link %q escapes repository root", target)}
	}

	absTarget := filepath.Join(root, filepath.FromSlash(resolved))
	info, err := os.Stat(absTarget)
	if err != nil {
		return target, false, &problem{File: sourceRel, Line: lineNum, Msg: fmt.Sprintf("broken relative link %q (resolved to %s)", target, resolved)}
	}

	if hasFrag && !info.IsDir() && strings.HasSuffix(strings.ToLower(resolved), ".md") {
		ok, err := anchors.hasAnchor(resolved, frag)
		if err != nil {
			return target, false, &problem{File: sourceRel, Line: lineNum, Msg: fmt.Sprintf("read %s for anchor #%s: %v", resolved, frag, err)}
		}
		if !ok {
			return target, false, &problem{File: sourceRel, Line: lineNum, Msg: fmt.Sprintf("broken anchor #%s in %s (from link %q)", frag, resolved, target)}
		}
	}

	fragSuffix := ""
	if hasFrag {
		fragSuffix = "#" + frag
	}

	if slug, ok := slugBySource[resolved]; ok {
		return slug + fragSuffix, true, nil
	}
	if homeAliases[resolved] {
		return "Home" + fragSuffix, true, nil
	}

	rewritten := m.RepoBlobBase + "/" + resolved + fragSuffix
	return rewritten, true, nil
}
