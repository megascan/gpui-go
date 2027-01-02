package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	goMethodDeclRE  = regexp.MustCompile(`^func\s+\([^)]*\s+\*?([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?\)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	goFuncDeclRE    = regexp.MustCompile(`^func\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[[^\]]*\])?\s*\(`)
	goTypeDeclRE    = regexp.MustCompile(`^type\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	guideDocRefRE   = regexp.MustCompile(`docs/guide/([A-Za-z0-9_.-]+\.md)`)
	snippetLinkPref = "snippets/"
)

type goFenceBlock struct {
	Line          int
	Code          string
	PrevParagraph string
}

type snippetSource struct {
	RelPath    string
	Normalized string
	Symbols    map[string]bool
	GuideRefs  []string
}

func checkSnippetTests(root string) ([]problem, error) {
	snippetsDir := filepath.Join(root, "docs", "guide", "snippets")
	info, err := os.Stat(snippetsDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", snippetsDir, err)
	}
	if !info.IsDir() {
		return nil, nil
	}

	type pkgInfo struct {
		hasGo   bool
		hasTest bool
	}
	pkgs := make(map[string]*pkgInfo)
	err = filepath.WalkDir(snippetsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		dir := filepath.Dir(path)
		pi := pkgs[dir]
		if pi == nil {
			pi = &pkgInfo{}
			pkgs[dir] = pi
		}
		if strings.HasSuffix(name, "_test.go") {
			pi.hasTest = true
		} else {
			pi.hasGo = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var dirs []string
	for dir := range pkgs {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	var probs []problem
	for _, dir := range dirs {
		pi := pkgs[dir]
		if pi.hasGo && !pi.hasTest {
			probs = append(probs, problem{
				File: relPath(root, dir),
				Line: 1,
				Msg:  "snippet package has no *_test.go file",
			})
		}
	}
	return probs, nil
}

func checkSnippetSync(root string) ([]problem, error) {
	guideDir := filepath.Join(root, "docs", "guide")
	snippetsDir := filepath.Join(guideDir, "snippets")
	if info, err := os.Stat(snippetsDir); errors.Is(err, os.ErrNotExist) || (err == nil && !info.IsDir()) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("stat %s: %w", snippetsDir, err)
	}

	allSnippets, byGuideRel, err := loadSnippetSources(root, guideDir, snippetsDir)
	if err != nil {
		return nil, err
	}
	if len(allSnippets) == 0 {
		return nil, nil
	}

	entries, err := os.ReadDir(guideDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", guideDir, err)
	}
	var probs []problem
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || entry.Name() == "README.md" {
			continue
		}
		mdPath := filepath.Join(guideDir, entry.Name())
		p, err := checkGuideFileSnippets(root, guideDir, mdPath, allSnippets, byGuideRel)
		if err != nil {
			return nil, err
		}
		probs = append(probs, p...)
	}
	return probs, nil
}

func loadSnippetSources(root, guideDir, snippetsDir string) ([]*snippetSource, map[string]*snippetSource, error) {
	var all []*snippetSource
	byGuideRel := make(map[string]*snippetSource)
	err := filepath.WalkDir(snippetsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		text := string(data)
		src := &snippetSource{
			RelPath:    relPath(root, path),
			Normalized: normalizeGoCode(text),
			Symbols:    extractGoSymbols(text),
			GuideRefs:  extractGuideDocRefs(text),
		}
		all = append(all, src)
		grel, err := filepath.Rel(guideDir, path)
		if err == nil {
			byGuideRel[filepath.ToSlash(grel)] = src
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].RelPath < all[j].RelPath })
	return all, byGuideRel, nil
}

func checkGuideFileSnippets(root, guideDir, mdPath string, allSnippets []*snippetSource, byGuideRel map[string]*snippetSource) ([]problem, error) {
	data, err := os.ReadFile(mdPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", mdPath, err)
	}
	content := string(data)
	guideName := filepath.Base(mdPath)
	relMD := relPath(root, mdPath)

	pageSnippets := collectReferencedSnippets(content, guideName, allSnippets, byGuideRel)
	linkedGo := loadLinkedGoFiles(root, mdPath, content)
	blocks := extractGoFenceBlocks(content)
	if len(blocks) == 0 {
		return nil, nil
	}

	var probs []problem
	for _, blk := range blocks {
		normBlock := normalizeGoCode(blk.Code)
		if normBlock == "" {
			continue
		}

		explicit := resolveSnippetLinks(blk.PrevParagraph, allSnippets, byGuideRel)
		if len(explicit) > 0 {
			if !matchesAnySnippet(normBlock, explicit) {
				probs = append(probs, problem{
					File: relMD,
					Line: blk.Line,
					Msg:  fmt.Sprintf("fenced go code block drifted from referenced snippet %s", formatSnippetNames(explicit)),
				})
			}
			continue
		}

		if referencesExample(blk.PrevParagraph) {
			continue
		}
		if len(pageSnippets) == 0 {
			continue
		}

		if isPackageBlock(blk.Code) {
			if !matchesAnySnippet(normBlock, pageSnippets) && !matchesAnySnippet(normBlock, linkedGo) {
				probs = append(probs, problem{
					File: relMD,
					Line: blk.Line,
					Msg:  fmt.Sprintf("fenced go code block drifted from referenced snippet %s", formatSnippetNames(pageSnippets)),
				})
			}
			continue
		}

		blockSyms := extractGoSymbols(blk.Code)
		if len(blockSyms) == 0 {
			continue
		}
		cands := snippetsDefiningAny(pageSnippets, blockSyms)
		if len(cands) == 0 {
			continue
		}
		if !matchesAnySnippet(normBlock, cands) && !matchesAnySnippet(normBlock, linkedGo) {
			probs = append(probs, problem{
				File: relMD,
				Line: blk.Line,
				Msg:  fmt.Sprintf("fenced go code block drifted from snippet %s", formatSnippetNames(cands)),
			})
		}
	}
	return probs, nil
}

func loadLinkedGoFiles(root, mdPath, content string) []*snippetSource {
	seen := make(map[string]bool)
	var out []*snippetSource
	for _, link := range extractLinks(content) {
		if link.IsImg || isExternalTarget(link.Target) {
			continue
		}
		target, _, _ := strings.Cut(link.Target, "#")
		if !strings.HasSuffix(target, ".go") {
			continue
		}
		abs := filepath.Clean(filepath.Join(filepath.Dir(mdPath), filepath.FromSlash(target)))
		if seen[abs] {
			continue
		}
		seen[abs] = true
		data, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		text := string(data)
		out = append(out, &snippetSource{
			RelPath:    relPath(root, abs),
			Normalized: normalizeGoCode(text),
			Symbols:    extractGoSymbols(text),
		})
	}
	return out
}

func collectReferencedSnippets(content, guideName string, all []*snippetSource, byGuideRel map[string]*snippetSource) []*snippetSource {
	seen := make(map[string]bool)
	var out []*snippetSource
	add := func(src *snippetSource) {
		if !seen[src.RelPath] {
			seen[src.RelPath] = true
			out = append(out, src)
		}
	}
	for _, src := range resolveSnippetLinks(content, all, byGuideRel) {
		add(src)
	}
	for _, src := range all {
		for _, g := range src.GuideRefs {
			if g == guideName {
				add(src)
			}
		}
	}
	return out
}

func resolveSnippetLinks(markdown string, all []*snippetSource, byGuideRel map[string]*snippetSource) []*snippetSource {
	seen := make(map[string]bool)
	var out []*snippetSource
	add := func(src *snippetSource) {
		if !seen[src.RelPath] {
			seen[src.RelPath] = true
			out = append(out, src)
		}
	}
	for _, link := range extractLinks(markdown) {
		if link.IsImg || isExternalTarget(link.Target) {
			continue
		}
		target, _, _ := strings.Cut(link.Target, "#")
		target = strings.TrimPrefix(target, "./")
		if !strings.HasPrefix(target, snippetLinkPref) {
			continue
		}
		if src, ok := byGuideRel[target]; ok {
			dir := filepath.ToSlash(filepath.Dir(target)) + "/"
			for grel, cand := range byGuideRel {
				if strings.HasPrefix(grel, dir) && filepath.ToSlash(filepath.Dir(grel))+"/" == dir {
					add(cand)
				}
			}
			add(src)
			continue
		}
		dir := strings.TrimSuffix(target, "/") + "/"
		for _, src := range all {
			idx := strings.Index(src.RelPath, snippetLinkPref)
			if idx >= 0 && strings.HasPrefix(src.RelPath[idx:], dir) {
				add(src)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out
}

func referencesExample(paragraph string) bool {
	for _, link := range extractLinks(paragraph) {
		if strings.Contains(link.Target, "examples/") {
			return true
		}
	}
	return false
}

func extractGoFenceBlocks(content string) []goFenceBlock {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var blocks []goFenceBlock
	var fence fenceState
	inGo := false
	startLine := 0
	var codeLines []string
	var prevPara []string
	var activePrev string

	for i, line := range lines {
		lineNo := i + 1
		if !fence.active {
			trimmed := trimUpTo3Spaces(line)
			if ch, n, info, ok := parseOpeningFence(trimmed); ok && !(ch == '`' && strings.ContainsRune(info, '`')) {
				fence.active = true
				fence.char = ch
				fence.length = n
				lang := ""
				if fields := strings.Fields(info); len(fields) > 0 {
					lang = strings.ToLower(fields[0])
				}
				inGo = lang == "go"
				startLine = lineNo
				codeLines = nil
				activePrev = strings.Join(prevPara, "\n")
				prevPara = nil
				continue
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			if atxHeadingRE.MatchString(line) {
				prevPara = nil
				continue
			}
			prevPara = append(prevPara, line)
			continue
		}

		trimmed := trimUpTo3Spaces(line)
		if isClosingFence(trimmed, fence.char, fence.length) {
			if inGo {
				blocks = append(blocks, goFenceBlock{
					Line:          startLine,
					Code:          strings.Join(codeLines, "\n"),
					PrevParagraph: activePrev,
				})
			}
			fence.active = false
			fence.char = 0
			fence.length = 0
			inGo = false
			codeLines = nil
			continue
		}
		if inGo {
			codeLines = append(codeLines, line)
		}
	}
	return blocks
}

func normalizeGoCode(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		out = append(out, strings.Join(fields, " "))
	}
	return strings.Join(out, "\n")
}

func extractGoSymbols(s string) map[string]bool {
	syms := make(map[string]bool)
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if m := goMethodDeclRE.FindStringSubmatch(trimmed); m != nil {
			syms[m[1]+"."+m[2]] = true
		} else if m := goFuncDeclRE.FindStringSubmatch(trimmed); m != nil {
			syms[m[1]] = true
		} else if m := goTypeDeclRE.FindStringSubmatch(trimmed); m != nil {
			syms[m[1]] = true
		}
	}
	return syms
}

func extractGuideDocRefs(s string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			break
		}
		for _, m := range guideDocRefRE.FindAllStringSubmatch(trimmed, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

func isPackageBlock(code string) bool {
	for _, line := range strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		return strings.HasPrefix(trimmed, "package ")
	}
	return false
}

func snippetsDefiningAny(srcs []*snippetSource, syms map[string]bool) []*snippetSource {
	var out []*snippetSource
	for _, src := range srcs {
		for sym := range syms {
			if src.Symbols[sym] {
				out = append(out, src)
				break
			}
		}
	}
	return out
}

func matchesAnySnippet(normBlock string, srcs []*snippetSource) bool {
	for _, src := range srcs {
		if strings.Contains(src.Normalized, normBlock) {
			return true
		}
	}
	return false
}

func formatSnippetNames(srcs []*snippetSource) string {
	names := make([]string, 0, len(srcs))
	for _, src := range srcs {
		names = append(names, src.RelPath)
	}
	return strings.Join(names, ", ")
}
