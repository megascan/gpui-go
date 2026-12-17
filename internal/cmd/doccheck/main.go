// Command doccheck validates markdown links, heading anchors, guide and wiki indexes, and guide snippet sync.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const usage = `usage: doccheck [-root dir] [-scope all|docs|guide|skills|wiki] [-checks all|links|index|snippets|snippet-tests|snippet-sync]

Validates relative markdown links, GitHub-style heading anchors, guide and wiki indexes,
snippet package test coverage, and guide code-block synchronization.`

type problem struct {
	File string
	Line int
	Msg  string
}

func (p problem) String() string {
	line := p.Line
	if line <= 0 {
		line = 1
	}
	return fmt.Sprintf("%s:%d: %s", filepath.ToSlash(p.File), line, p.Msg)
}

type scopeSet struct {
	all    bool
	docs   bool
	guide  bool
	skills bool
	wiki   bool
}

func parseScopes(raw string) (scopeSet, error) {
	var s scopeSet
	parts := splitCSV(raw)
	if len(parts) == 0 {
		s.all = true
		return s, nil
	}
	for _, p := range parts {
		switch p {
		case "all":
			s.all = true
		case "docs":
			s.docs = true
		case "guide":
			s.guide = true
		case "skills":
			s.skills = true
		case "wiki":
			s.wiki = true
		default:
			return scopeSet{}, fmt.Errorf("unknown scope %q (want all, docs, guide, skills, or wiki)", p)
		}
	}
	return s, nil
}

func (s scopeSet) includeDocs() bool   { return s.all || s.docs }
func (s scopeSet) includeGuide() bool  { return s.all || s.docs || s.guide }
func (s scopeSet) includeSkills() bool { return s.all || s.skills }
func (s scopeSet) includeWiki() bool   { return s.all || s.wiki }

type checkSet struct {
	links        bool
	index        bool
	snippetTests bool
	snippetSync  bool
}

func parseChecks(raw string) (checkSet, error) {
	var c checkSet
	parts := splitCSV(raw)
	if len(parts) == 0 {
		return checkSet{links: true, index: true, snippetTests: true, snippetSync: true}, nil
	}
	for _, p := range parts {
		switch p {
		case "all":
			c.links = true
			c.index = true
			c.snippetTests = true
			c.snippetSync = true
		case "links":
			c.links = true
		case "index":
			c.index = true
		case "snippets":
			c.snippetTests = true
			c.snippetSync = true
		case "snippet-tests":
			c.snippetTests = true
		case "snippet-sync":
			c.snippetSync = true
		default:
			return checkSet{}, fmt.Errorf("unknown check %q (want all, links, index, snippets, snippet-tests, or snippet-sync)", p)
		}
	}
	return c, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doccheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", ".", "repository root")
	scopeFlag := fs.String("scope", "all", "comma-separated scopes: all, docs, guide, skills, wiki")
	checksFlag := fs.String("checks", "all", "comma-separated checks: all, links, index, snippets, snippet-tests, snippet-sync")
	fs.Usage = func() {
		fmt.Fprintln(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	scopes, err := parseScopes(*scopeFlag)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	checks, err := parseChecks(*checksFlag)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	absRoot, err := filepath.Abs(*rootFlag)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}

	probs, checked, err := runChecks(absRoot, scopes, checks)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	sort.Slice(probs, func(i, j int) bool {
		if probs[i].File != probs[j].File {
			return probs[i].File < probs[j].File
		}
		if probs[i].Line != probs[j].Line {
			return probs[i].Line < probs[j].Line
		}
		return probs[i].Msg < probs[j].Msg
	})
	for _, p := range probs {
		fmt.Fprintln(stderr, p.String())
	}
	if len(probs) > 0 {
		return 1
	}
	fmt.Fprintf(stdout, "doccheck: ok (%d files checked)\n", checked)
	return 0
}

func runChecks(root string, scopes scopeSet, checks checkSet) ([]problem, int, error) {
	var probs []problem
	files, err := collectMarkdownFiles(root, scopes)
	if err != nil {
		return nil, 0, err
	}
	anchors := newAnchorCache()

	if checks.links {
		for _, f := range files {
			p, err := checkLinksInFile(root, f, anchors)
			if err != nil {
				return nil, 0, err
			}
			probs = append(probs, p...)
		}
	}
	if checks.index {
		if scopes.includeGuide() {
			p, err := checkGuideIndex(root)
			if err != nil {
				return nil, 0, err
			}
			probs = append(probs, p...)
		}
		if scopes.includeWiki() {
			p, err := checkWikiIndexes(root)
			if err != nil {
				return nil, 0, err
			}
			probs = append(probs, p...)
		}
	}
	if scopes.includeGuide() {
		if checks.snippetTests {
			p, err := checkSnippetTests(root)
			if err != nil {
				return nil, 0, err
			}
			probs = append(probs, p...)
		}
		if checks.snippetSync {
			p, err := checkSnippetSync(root)
			if err != nil {
				return nil, 0, err
			}
			probs = append(probs, p...)
		}
	}
	return probs, len(files), nil
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
