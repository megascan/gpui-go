// Command doccheck verifies that docs/guide Go code blocks match compiled snippets or examples and that every guide is indexed in docs/guide/README.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const usage = `usage: doccheck [-root dir]

Verifies that every fenced go block in docs/guide/*.md matches normalized lines
in docs/guide/snippets/ or examples/, and that docs/guide/README.md links every
topic guide.`

type report struct {
	guides   int
	blocks   int
	ignored  int
	problems []string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doccheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	rep, err := check(absRoot)
	if err != nil {
		fmt.Fprintln(stderr, "doccheck:", err)
		return 2
	}
	for _, p := range rep.problems {
		fmt.Fprintln(stderr, p)
	}
	if len(rep.problems) > 0 {
		return 1
	}
	fmt.Fprintf(stdout, "doccheck: %d guides, %d go blocks verified (%d ignored)\n", rep.guides, rep.blocks, rep.ignored)
	return 0
}

func check(root string) (report, error) {
	var rep report
	guideDir := filepath.Join(root, "docs", "guide")
	entries, err := os.ReadDir(guideDir)
	if err != nil {
		return rep, fmt.Errorf("read %s: %w", guideDir, err)
	}
	var mdFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			mdFiles = append(mdFiles, e.Name())
		}
	}
	sort.Strings(mdFiles)

	readmePath := filepath.Join(guideDir, "README.md")
	readmeBytes, err := os.ReadFile(readmePath)
	if err != nil {
		return rep, fmt.Errorf("read %s: %w", readmePath, err)
	}
	readmeText := string(readmeBytes)

	for _, name := range mdFiles {
		if name == "README.md" {
			continue
		}
		rep.guides++
		if !strings.Contains(readmeText, "("+name+")") && !strings.Contains(readmeText, "("+name+"#") {
			rep.problems = append(rep.problems, fmt.Sprintf("docs/guide/README.md: missing link to %s", name))
		}
	}

	corpus, err := loadCorpus(root)
	if err != nil {
		return rep, err
	}

	for _, name := range mdFiles {
		path := filepath.Join(guideDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return rep, fmt.Errorf("read %s: %w", path, err)
		}
		rel := filepath.ToSlash(filepath.Join("docs", "guide", name))
		blocks, problems := parseGoBlocks(rel, string(data))
		rep.problems = append(rep.problems, problems...)
		for _, b := range blocks {
			rep.blocks++
			if b.ignored {
				rep.ignored++
				continue
			}
			if len(b.lines) == 0 {
				continue
			}
			if !matchCorpus(b.lines, corpus) {
				rep.problems = append(rep.problems, fmt.Sprintf("%s:%d: go block has no matching code in docs/guide/snippets/ or examples/: %s", rel, b.startLine, b.lines[0]))
			}
		}
	}

	return rep, nil
}

func loadCorpus(root string) ([][]string, error) {
	var corpus [][]string
	dirs := []string{
		filepath.Join(root, "docs", "guide", "snippets"),
		filepath.Join(root, "examples"),
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s: %w", path, err)
			}
			corpus = append(corpus, normalizeLines(string(data)))
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", dir, err)
		}
	}
	return corpus, nil
}

type goBlock struct {
	startLine int
	ignored   bool
	lines     []string
}

func parseGoBlocks(rel, text string) ([]goBlock, []string) {
	rawLines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var blocks []goBlock
	var problems []string

	inBlock := false
	isGo := false
	ignored := false
	startLine := 0
	prevNonBlank := ""
	var buf []string

	for i, line := range rawLines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if !inBlock {
			if strings.HasPrefix(trimmed, "```") {
				info := strings.TrimSpace(trimmed[3:])
				lang := ""
				if fields := strings.Fields(info); len(fields) > 0 {
					lang = fields[0]
				}
				inBlock = true
				isGo = lang == "go"
				ignored = isIgnoreMarker(prevNonBlank)
				startLine = lineNum
				buf = buf[:0]
			} else if trimmed != "" {
				prevNonBlank = trimmed
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			inBlock = false
			if isGo {
				blocks = append(blocks, goBlock{
					startLine: startLine,
					ignored:   ignored,
					lines:     normalizeLines(strings.Join(buf, "\n")),
				})
			}
			prevNonBlank = ""
			continue
		}
		buf = append(buf, line)
	}
	if inBlock {
		problems = append(problems, fmt.Sprintf("%s:%d: unclosed fenced code block", rel, startLine))
	}
	return blocks, problems
}

func isIgnoreMarker(line string) bool {
	return strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->") && strings.Contains(line, "doccheck:ignore")
}

func normalizeLines(text string) []string {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func matchCorpus(block []string, corpus [][]string) bool {
	for _, src := range corpus {
		if matchLines(block, src) {
			return true
		}
	}
	return false
}

func matchLines(block, src []string) bool {
	n := len(block)
	if n == 0 || n > len(src) {
		return false
	}
	for i := 0; i <= len(src)-n; i++ {
		if matchWindow(block, src[i:i+n]) {
			return true
		}
	}
	return false
}

func matchWindow(block, win []string) bool {
	last := len(block) - 1
	for j, want := range block {
		got := win[j]
		if got == want {
			continue
		}
		if j == 0 && j == last {
			g := got
			if !strings.HasPrefix(want, "return ") {
				g = strings.TrimPrefix(g, "return ")
			}
			if !strings.HasSuffix(want, ",") {
				g = strings.TrimSuffix(g, ",")
			}
			if g == want {
				continue
			}
			return false
		}
		if j == 0 && !strings.HasPrefix(want, "return ") && strings.TrimPrefix(got, "return ") == want {
			continue
		}
		if j == last && !strings.HasSuffix(want, ",") && strings.TrimSuffix(got, ",") == want {
			continue
		}
		return false
	}
	return true
}
