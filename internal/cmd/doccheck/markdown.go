package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	skipDirs = map[string]bool{
		"_ref":         true,
		"_ext":         true,
		".git":         true,
		"node_modules": true,
	}
	atxHeadingRE  = regexp.MustCompile(`^[ ]{0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+[ \t]*)?$`)
	refDefRE      = regexp.MustCompile(`^[ ]{0,3}\[([^\]]+)\]:[ \t]*(\S+)`)
	mdImageRE     = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLinkRE      = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	htmlTagRE     = regexp.MustCompile(`<[^>]+>`)
	htmlAnchorRE  = regexp.MustCompile(`(?i)<a\b[^>]*\b(?:id|name)\s*=\s*["']([^"']+)["']`)
	externalPrefs = []string{"http://", "https://", "mailto:", "tel:", "data:", "javascript:"}
)

type mdLink struct {
	Line   int
	Target string
	IsImg  bool
}

type fenceState struct {
	active bool
	char   byte
	length int
}

func (f *fenceState) update(line string) bool {
	trimmed := trimUpTo3Spaces(line)
	if !f.active {
		if ch, n, info, ok := parseOpeningFence(trimmed); ok {
			if ch == '`' && strings.ContainsRune(info, '`') {
				return false
			}
			f.active = true
			f.char = ch
			f.length = n
			return true
		}
		return false
	}
	if isClosingFence(trimmed, f.char, f.length) {
		f.active = false
		f.char = 0
		f.length = 0
		return true
	}
	return true
}

func trimUpTo3Spaces(line string) string {
	n := 0
	for n < 3 && n < len(line) && line[n] == ' ' {
		n++
	}
	return line[n:]
}

func parseOpeningFence(s string) (byte, int, string, bool) {
	if len(s) < 3 {
		return 0, 0, "", false
	}
	ch := s[0]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	return ch, n, strings.TrimSpace(s[n:]), true
}

func isClosingFence(s string, ch byte, minLen int) bool {
	if len(s) < minLen || s[0] != ch {
		return false
	}
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < minLen {
		return false
	}
	return strings.Trim(s[n:], " \t\r") == ""
}

func collectMarkdownFiles(root string, scopes scopeSet) ([]string, error) {
	seen := make(map[string]bool)
	var files []string
	addFile := func(p string) {
		clean := filepath.Clean(p)
		if !seen[clean] {
			seen[clean] = true
			files = append(files, clean)
		}
	}
	walkDir := func(dir string) error {
		info, err := os.Stat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stat %s: %w", dir, err)
		}
		if !info.IsDir() {
			return nil
		}
		return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(d.Name()), ".md") {
				addFile(path)
			}
			return nil
		})
	}

	if scopes.includeDocs() {
		readme := filepath.Join(root, "README.md")
		if info, err := os.Stat(readme); err == nil && !info.IsDir() {
			addFile(readme)
		}
		if err := walkDir(filepath.Join(root, "docs")); err != nil {
			return nil, err
		}
	} else if scopes.includeGuide() {
		if err := walkDir(filepath.Join(root, "docs", "guide")); err != nil {
			return nil, err
		}
	}
	if scopes.includeSkills() {
		if err := walkDir(filepath.Join(root, "skills")); err != nil {
			return nil, err
		}
	}
	if scopes.includeWiki() {
		if err := walkDir(filepath.Join(root, "wiki")); err != nil {
			return nil, err
		}
		if err := walkDir(filepath.Join(root, "docs", "wiki")); err != nil {
			return nil, err
		}
	}

	sort.Strings(files)
	return files, nil
}

func extractLinks(content string) []mdLink {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var links []mdLink
	var fence fenceState
	for i, line := range lines {
		if fence.update(line) {
			continue
		}
		lineNo := i + 1
		if m := refDefRE.FindStringSubmatch(line); m != nil {
			target := cleanLinkTarget(m[2])
			if target != "" {
				links = append(links, mdLink{Line: lineNo, Target: target})
			}
			continue
		}
		stripped := stripInlineCode(line)
		links = append(links, scanInlineLinks(stripped, lineNo)...)
	}
	return links
}

func stripInlineCode(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		ticks := 0
		for i+ticks < len(line) && line[i+ticks] == '`' {
			ticks++
		}
		closeIdx := findClosingTicks(line, i+ticks, ticks)
		if closeIdx < 0 {
			b.WriteString(line[i : i+ticks])
			i += ticks
			continue
		}
		for k := i; k < closeIdx+ticks; k++ {
			b.WriteByte(' ')
		}
		i = closeIdx + ticks
	}
	return b.String()
}

func findClosingTicks(s string, start, ticks int) int {
	for i := start; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		n := 0
		for i+n < len(s) && s[i+n] == '`' {
			n++
		}
		if n == ticks {
			return i
		}
		i += n
	}
	return -1
}

func scanInlineLinks(line string, lineNo int) []mdLink {
	var out []mdLink
	i := 0
	for i < len(line) {
		if line[i] == '\\' && i+1 < len(line) {
			i += 2
			continue
		}
		isImg := false
		start := i
		if line[i] == '!' && i+1 < len(line) && line[i+1] == '[' {
			isImg = true
			i++
		}
		if line[i] != '[' {
			i++
			continue
		}
		closeBracket := findMatchingBracket(line, i)
		if closeBracket < 0 {
			i = start + 1
			continue
		}
		if closeBracket+1 >= len(line) || line[closeBracket+1] != '(' {
			i = start + 1
			continue
		}
		closeParen := findMatchingParen(line, closeBracket+1)
		if closeParen < 0 {
			i = closeBracket + 1
			continue
		}
		rawDest := strings.TrimSpace(line[closeBracket+2 : closeParen])
		target := parseLinkDestination(rawDest)
		if target != "" {
			out = append(out, mdLink{Line: lineNo, Target: target, IsImg: isImg})
		}
		inner := line[i+1 : closeBracket]
		if strings.Contains(inner, "](") {
			out = append(out, scanInlineLinks(inner, lineNo)...)
		}
		i = closeParen + 1
	}
	return out
}

func findMatchingBracket(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findMatchingParen(s string, open int) int {
	depth := 0
	inAngle := false
	var quote byte
	for i := open; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if quote != 0 {
			if s[i] == quote {
				quote = 0
			}
			continue
		}
		if inAngle {
			if s[i] == '>' {
				inAngle = false
			}
			continue
		}
		switch s[i] {
		case '<':
			inAngle = true
		case '"', '\'':
			quote = s[i]
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseLinkDestination(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw[0] == '<' {
		if end := strings.IndexByte(raw, '>'); end > 0 {
			return strings.TrimSpace(raw[1:end])
		}
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] == ' ' || raw[i] == '\t' {
			return raw[:i]
		}
	}
	return raw
}

func cleanLinkTarget(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '<' && raw[len(raw)-1] == '>' {
		raw = raw[1 : len(raw)-1]
	}
	return strings.TrimSpace(raw)
}

func isExternalTarget(target string) bool {
	lower := strings.ToLower(target)
	for _, pref := range externalPrefs {
		if strings.HasPrefix(lower, pref) {
			return true
		}
	}
	return false
}

type anchorCache struct {
	anchors map[string]map[string]bool
}

func newAnchorCache() *anchorCache {
	return &anchorCache{anchors: make(map[string]map[string]bool)}
}

func (c *anchorCache) get(path string) (map[string]bool, error) {
	clean := filepath.Clean(path)
	if a, ok := c.anchors[clean]; ok {
		return a, nil
	}
	data, err := os.ReadFile(clean)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", clean, err)
	}
	a := extractHeadingAnchors(string(data))
	c.anchors[clean] = a
	return a, nil
}

func extractHeadingAnchors(content string) map[string]bool {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	anchors := make(map[string]bool)
	counts := make(map[string]int)
	var fence fenceState
	for _, line := range lines {
		if fence.update(line) {
			continue
		}
		for _, m := range htmlAnchorRE.FindAllStringSubmatch(line, -1) {
			id := strings.ToLower(strings.TrimSpace(m[1]))
			if id != "" {
				anchors[id] = true
			}
		}
		m := atxHeadingRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		base := githubHeadingSlug(m[2])
		if base == "" {
			continue
		}
		n := counts[base]
		counts[base] = n + 1
		slug := base
		if n > 0 {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		anchors[slug] = true
	}
	return anchors
}

func githubHeadingSlug(heading string) string {
	s := strings.TrimSpace(heading)
	s = mdImageRE.ReplaceAllString(s, "$1")
	s = mdLinkRE.ReplaceAllString(s, "$1")
	s = htmlTagRE.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "`", "")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

func checkLinksInFile(root, mdPath string, cache *anchorCache) ([]problem, error) {
	data, err := os.ReadFile(mdPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", mdPath, err)
	}
	rel := relPath(root, mdPath)
	var probs []problem
	for _, link := range extractLinks(string(data)) {
		if isExternalTarget(link.Target) {
			continue
		}
		pathPart, fragment, hasFrag := strings.Cut(link.Target, "#")
		if decoded, err := url.PathUnescape(pathPart); err == nil {
			pathPart = decoded
		}
		if decoded, err := url.PathUnescape(fragment); err == nil {
			fragment = decoded
		}
		var targetPath string
		if pathPart == "" {
			targetPath = mdPath
		} else if strings.HasPrefix(pathPart, "/") {
			targetPath = filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pathPart, "/")))
		} else {
			targetPath = filepath.Join(filepath.Dir(mdPath), filepath.FromSlash(pathPart))
		}
		info, err := os.Stat(targetPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				probs = append(probs, problem{
					File: rel,
					Line: link.Line,
					Msg:  fmt.Sprintf("broken relative link target %q", link.Target),
				})
				continue
			}
			return nil, fmt.Errorf("stat %s: %w", targetPath, err)
		}
		if !hasFrag || fragment == "" || link.IsImg {
			continue
		}
		anchorFile := targetPath
		if info.IsDir() {
			readme := filepath.Join(targetPath, "README.md")
			if ri, rerr := os.Stat(readme); rerr == nil && !ri.IsDir() {
				anchorFile = readme
			} else {
				continue
			}
		}
		if !strings.EqualFold(filepath.Ext(anchorFile), ".md") {
			continue
		}
		anchors, err := cache.get(anchorFile)
		if err != nil {
			return nil, err
		}
		want := strings.ToLower(fragment)
		if !anchors[want] {
			probs = append(probs, problem{
				File: rel,
				Line: link.Line,
				Msg:  fmt.Sprintf("missing heading anchor #%s in %s", fragment, relPath(root, anchorFile)),
			})
		}
	}
	return probs, nil
}
