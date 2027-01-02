package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var wikiSpecialFiles = map[string]bool{
	"README.md":   true,
	"Home.md":     true,
	"_Sidebar.md": true,
	"_Footer.md":  true,
	"_Header.md":  true,
}

func checkGuideIndex(root string) ([]problem, error) {
	guideDir := filepath.Join(root, "docs", "guide")
	info, err := os.Stat(guideDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", guideDir, err)
	}
	if !info.IsDir() {
		return nil, nil
	}
	indexPath := filepath.Join(guideDir, "README.md")
	if _, err := os.Stat(indexPath); errors.Is(err, os.ErrNotExist) {
		return []problem{{
			File: relPath(root, indexPath),
			Line: 1,
			Msg:  "missing guide index docs/guide/README.md",
		}}, nil
	}
	pages, err := listMarkdownPages(guideDir, map[string]bool{"README.md": true})
	if err != nil {
		return nil, err
	}
	return validateIndexFile(root, guideDir, indexPath, pages, false, "guide")
}

func checkWikiIndexes(root string) ([]problem, error) {
	var probs []problem
	type wikiSpec struct {
		dir       string
		preferred []string
		fallback  string
	}
	specs := []wikiSpec{
		{
			dir:       filepath.Join(root, "wiki"),
			preferred: []string{"_Sidebar.md", "Home.md"},
			fallback:  "Home.md",
		},
		{
			dir:       filepath.Join(root, "docs", "wiki"),
			preferred: []string{"README.md", "_Sidebar.md", "Home.md"},
			fallback:  "README.md",
		},
	}
	for _, spec := range specs {
		info, err := os.Stat(spec.dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", spec.dir, err)
		}
		if !info.IsDir() {
			continue
		}
		pages, err := listMarkdownPages(spec.dir, wikiSpecialFiles)
		if err != nil {
			return nil, err
		}
		var indexFiles []string
		for _, name := range spec.preferred {
			p := filepath.Join(spec.dir, name)
			if fi, ferr := os.Stat(p); ferr == nil && !fi.IsDir() {
				indexFiles = append(indexFiles, p)
			}
		}
		if len(indexFiles) == 0 {
			if len(pages) > 0 {
				probs = append(probs, problem{
					File: relPath(root, filepath.Join(spec.dir, spec.fallback)),
					Line: 1,
					Msg:  fmt.Sprintf("wiki directory %s has %d page(s) but no index file", relPath(root, spec.dir), len(pages)),
				})
			}
			continue
		}
		for _, idx := range indexFiles {
			p, err := validateIndexFile(root, spec.dir, idx, pages, true, "wiki")
			if err != nil {
				return nil, err
			}
			probs = append(probs, p...)
		}
	}
	return probs, nil
}

func listMarkdownPages(dir string, exclude map[string]bool) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read dir %s: %w", dir, err)
	}
	pages := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if exclude[name] || !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		pages[name] = true
	}
	return pages, nil
}

func validateIndexFile(root, dir, indexPath string, pages map[string]bool, allowBareNames bool, label string) ([]problem, error) {
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", indexPath, err)
	}
	relIdx := relPath(root, indexPath)
	indexBase := filepath.Base(indexPath)
	seen := make(map[string]int)
	var probs []problem

	for _, link := range extractLinks(string(data)) {
		if link.IsImg || isExternalTarget(link.Target) {
			continue
		}
		pathPart, _, _ := strings.Cut(link.Target, "#")
		if pathPart == "" {
			continue
		}
		if decoded, err := url.PathUnescape(pathPart); err == nil {
			pathPart = decoded
		}
		resolved := filepath.Clean(filepath.Join(filepath.Dir(indexPath), filepath.FromSlash(pathPart)))
		if filepath.Dir(resolved) != filepath.Clean(dir) {
			continue
		}
		name := filepath.Base(resolved)
		if allowBareNames && filepath.Ext(name) == "" {
			if pages[name+".md"] {
				name += ".md"
			} else {
				continue
			}
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		if name == indexBase || (allowBareNames && wikiSpecialFiles[name]) {
			continue
		}
		if !pages[name] {
			probs = append(probs, problem{
				File: relIdx,
				Line: link.Line,
				Msg:  fmt.Sprintf("stale %s index link to %q", label, name),
			})
			continue
		}
		seen[name]++
		if seen[name] > 1 {
			probs = append(probs, problem{
				File: relIdx,
				Line: link.Line,
				Msg:  fmt.Sprintf("duplicate %s index link to %q", label, name),
			})
		}
	}

	var missing []string
	for name := range pages {
		if seen[name] == 0 {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	for _, name := range missing {
		probs = append(probs, problem{
			File: relIdx,
			Line: 1,
			Msg:  fmt.Sprintf("%s page %q is missing from index", label, name),
		})
	}
	return probs, nil
}
