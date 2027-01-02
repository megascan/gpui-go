package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var markdownLinkRe = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)

type markdownLink struct {
	line   int
	target string
}

func checkGuides(root string) ([]Diagnostic, error) {
	guideDir := filepath.Join(root, "docs", "guide")
	readmePath := filepath.Join(guideDir, "README.md")
	readmeRel := "docs/guide/README.md"

	entries, err := os.ReadDir(guideDir)
	if err != nil {
		return nil, err
	}
	lines, _, err := readLines(readmePath)
	if err != nil {
		return nil, err
	}

	links := extractMarkdownLinks(lines)
	linkedGuides := make(map[string]bool)
	var diags []Diagnostic

	for _, lnk := range links {
		target := strings.TrimSpace(lnk.target)
		if i := strings.IndexAny(target, " \t"); i >= 0 {
			target = target[:i]
		}
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
			continue
		}
		cleanTarget := target
		if i := strings.IndexByte(cleanTarget, '#'); i >= 0 {
			cleanTarget = cleanTarget[:i]
		}
		if cleanTarget == "" {
			continue
		}
		resolved := filepath.Clean(filepath.Join(guideDir, filepath.FromSlash(cleanTarget)))
		if _, err := os.Stat(resolved); err != nil {
			diags = append(diags, Diagnostic{
				File:    readmeRel,
				Line:    lnk.line,
				Check:   "guides",
				Message: fmt.Sprintf("broken link target %q", target),
				Hint:    fmt.Sprintf("fix or remove the link to %q in %s", target, readmeRel),
			})
			continue
		}
		relToGuide, err := filepath.Rel(guideDir, resolved)
		if err == nil {
			relToGuide = filepath.ToSlash(relToGuide)
			if !strings.Contains(relToGuide, "/") {
				linkedGuides[relToGuide] = true
			}
		}
	}

	var guideFiles []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		guideFiles = append(guideFiles, name)
	}
	sort.Strings(guideFiles)

	for _, name := range guideFiles {
		if !linkedGuides[name] {
			diags = append(diags, Diagnostic{
				File:    readmeRel,
				Line:    1,
				Check:   "guides",
				Message: fmt.Sprintf("guide docs/guide/%s is not linked from %s", name, readmeRel),
				Hint:    fmt.Sprintf("add a markdown link to %s in %s", name, readmeRel),
			})
		}
	}
	return diags, nil
}

func extractMarkdownLinks(lines []string) []markdownLink {
	var out []markdownLink
	inFence := false
	fenceLen := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if n := backtickPrefixLen(trimmed); n >= 3 {
			if !inFence {
				inFence = true
				fenceLen = n
			} else if n >= fenceLen {
				inFence = false
				fenceLen = 0
			}
			continue
		}
		if inFence {
			continue
		}
		matches := markdownLinkRe.FindAllStringSubmatch(line, -1)
		for _, m := range matches {
			out = append(out, markdownLink{line: i + 1, target: m[1]})
		}
	}
	return out
}

func backtickPrefixLen(s string) int {
	n := 0
	for n < len(s) && s[n] == '`' {
		n++
	}
	return n
}
