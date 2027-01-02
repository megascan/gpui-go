package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type fencedBlock struct {
	lang    string
	line    int
	content string
}

func checkSnippets(root string) ([]Diagnostic, error) {
	compiled, err := loadCompiledSnippets(root)
	if err != nil {
		return nil, err
	}

	guideDir := filepath.Join(root, "docs", "guide")
	entries, err := os.ReadDir(guideDir)
	if err != nil {
		return nil, err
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

	var diags []Diagnostic
	for _, name := range guideFiles {
		rel := filepath.ToSlash(filepath.Join("docs", "guide", name))
		lines, _, err := readLines(filepath.Join(guideDir, name))
		if err != nil {
			return nil, err
		}
		blocks := extractFencedBlocks(lines)
		for _, b := range blocks {
			if b.lang != "go" {
				continue
			}
			norm := normalizeCodeBlock(b.content)
			if norm == "" {
				continue
			}
			if !matchesAnySnippet(norm, compiled) {
				diags = append(diags, Diagnostic{
					File:    rel,
					Line:    b.line,
					Check:   "snippets",
					Message: "fenced go block does not match any compiled file under docs/guide/snippets/ or examples/counter/main.go",
					Hint:    "sync the code block with its compiled snippet under docs/guide/snippets/ or examples/counter/main.go",
				})
			}
		}
	}
	return diags, nil
}

func loadCompiledSnippets(root string) ([]string, error) {
	var sources []string
	snippetsDir := filepath.Join(root, "docs", "guide", "snippets")
	if info, err := os.Stat(snippetsDir); err == nil && info.IsDir() {
		err = filepath.WalkDir(snippetsDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			_, text, err := readLines(path)
			if err != nil {
				return err
			}
			sources = append(sources, normalizeCodeBlock(text))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	counterPath := filepath.Join(root, "examples", "counter", "main.go")
	if _, err := os.Stat(counterPath); err == nil {
		_, text, err := readLines(counterPath)
		if err != nil {
			return nil, err
		}
		sources = append(sources, normalizeCodeBlock(text))
	}
	return sources, nil
}

func matchesAnySnippet(normBlock string, compiled []string) bool {
	for _, src := range compiled {
		if strings.Contains(src, normBlock) {
			return true
		}
	}
	return false
}

func normalizeCodeBlock(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}

func extractFencedBlocks(lines []string) []fencedBlock {
	var blocks []fencedBlock
	inFence := false
	fenceLen := 0
	var cur fencedBlock
	var buf []string

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		n := backtickPrefixLen(trimmed)
		if !inFence {
			if n >= 3 {
				inFence = true
				fenceLen = n
				info := strings.TrimSpace(trimmed[n:])
				fields := strings.Fields(info)
				lang := ""
				if len(fields) > 0 {
					lang = fields[0]
				}
				cur = fencedBlock{lang: lang, line: i + 1}
				buf = nil
			}
			continue
		}
		if n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
			cur.content = strings.Join(buf, "\n")
			blocks = append(blocks, cur)
			inFence = false
			fenceLen = 0
			buf = nil
			continue
		}
		buf = append(buf, line)
	}
	if inFence {
		cur.content = strings.Join(buf, "\n")
		blocks = append(blocks, cur)
	}
	return blocks
}

func firstDiffLine(a, b string) (int, string, string) {
	al := strings.Split(strings.TrimRight(a, "\n"), "\n")
	bl := strings.Split(strings.TrimRight(b, "\n"), "\n")
	maxLen := len(al)
	if len(bl) > maxLen {
		maxLen = len(bl)
	}
	for i := 0; i < maxLen; i++ {
		var la, lb string
		if i < len(al) {
			la = al[i]
		}
		if i < len(bl) {
			lb = bl[i]
		}
		if la != lb {
			return i + 1, la, lb
		}
	}
	return 0, "", ""
}

func formatFirstDiff(line int, got, want string) string {
	return fmt.Sprintf("first difference at block line %d (got %q, want %q)", line, got, want)
}
