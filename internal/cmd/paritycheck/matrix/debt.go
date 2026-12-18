package matrix

import (
	"errors"
	"fmt"
	"go/build/constraint"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func lintDebtLedger(root string) ([]Problem, error) {
	completed, err := completedDebtStages(root)
	if err != nil {
		return nil, err
	}
	debtPath := filepath.Join(root, "TECH_DEBT.md")
	data, err := os.ReadFile(debtPath)
	if errors.Is(err, os.ErrNotExist) {
		if len(completed) == 0 {
			return nil, nil
		}
		return []Problem{{File: "TECH_DEBT.md", Msg: "missing TECH_DEBT.md while completed stage debt files exist"}}, nil
	}
	if err != nil {
		return nil, err
	}

	var probs []Problem
	lines := strings.Split(string(data), "\n")
	stageDebtLine := 0
	foldedLine := 0
	folded := map[string]int{}
	headings := map[string]int{}
	inStageDebt := false

	for i, raw := range lines {
		lineNum := i + 1
		line := strings.TrimRight(raw, "\r")
		if strings.HasPrefix(line, "## ") {
			if line == "## STAGE-DEBT" {
				inStageDebt = true
				stageDebtLine = lineNum
				continue
			}
			if inStageDebt {
				break
			}
		}
		if !inStageDebt {
			continue
		}
		if foldedLine == 0 && strings.HasPrefix(line, "Folded ") {
			if idx := strings.LastIndex(line, ":"); idx >= 0 {
				foldedLine = lineNum
				for _, part := range strings.Split(line[idx+1:], ",") {
					stage := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(part), "."))
					if stage == "" {
						continue
					}
					if _, dup := folded[stage]; dup {
						probs = append(probs, Problem{File: "TECH_DEBT.md", Line: lineNum, Msg: fmt.Sprintf("duplicate stage %s in folded list", stage)})
						continue
					}
					folded[stage] = lineNum
				}
			}
			continue
		}
		if strings.HasPrefix(line, "### ") {
			stage := strings.TrimSpace(strings.TrimPrefix(line, "### "))
			if stage == "" {
				continue
			}
			if _, dup := headings[stage]; dup {
				probs = append(probs, Problem{File: "TECH_DEBT.md", Line: lineNum, Msg: fmt.Sprintf("duplicate ### %s heading in ## STAGE-DEBT", stage)})
				continue
			}
			headings[stage] = lineNum
		}
	}

	if stageDebtLine == 0 {
		return []Problem{{File: "TECH_DEBT.md", Msg: "missing ## STAGE-DEBT section"}}, nil
	}
	if foldedLine == 0 {
		probs = append(probs, Problem{File: "TECH_DEBT.md", Line: stageDebtLine, Msg: "missing folded stage list in ## STAGE-DEBT"})
	}

	for _, stage := range completed {
		if foldedLine > 0 {
			if _, ok := folded[stage]; !ok {
				probs = append(probs, Problem{
					File: "TECH_DEBT.md",
					Line: foldedLine,
					Msg:  fmt.Sprintf("completed stage %s has docs/port/debt/%s.md and docs/port/status/%s.done but is missing from the folded list", stage, stage, stage),
				})
			}
		}
		if _, ok := headings[stage]; !ok {
			probs = append(probs, Problem{
				File: "TECH_DEBT.md",
				Line: stageDebtLine,
				Msg:  fmt.Sprintf("completed stage %s has docs/port/debt/%s.md and docs/port/status/%s.done but is missing a ### %s heading", stage, stage, stage, stage),
			})
		}
	}

	foldedStages := sortedKeys(folded)
	for _, stage := range foldedStages {
		if _, ok := headings[stage]; !ok {
			probs = append(probs, Problem{
				File: "TECH_DEBT.md",
				Line: folded[stage],
				Msg:  fmt.Sprintf("folded stage %s has no ### %s heading in ## STAGE-DEBT", stage, stage),
			})
		}
	}

	headingStages := sortedKeys(headings)
	for _, stage := range headingStages {
		if foldedLine > 0 {
			if _, ok := folded[stage]; !ok {
				probs = append(probs, Problem{
					File: "TECH_DEBT.md",
					Line: headings[stage],
					Msg:  fmt.Sprintf("### %s heading in ## STAGE-DEBT is missing from the folded list", stage),
				})
			}
		}
	}

	return probs, nil
}

func completedDebtStages(root string) ([]string, error) {
	debtSet, err := stemSet(filepath.Join(root, "docs", "port", "debt"), ".md")
	if err != nil {
		return nil, err
	}
	doneSet, err := stemSet(filepath.Join(root, "docs", "port", "status"), ".done")
	if err != nil {
		return nil, err
	}
	var completed []string
	for stage := range debtSet {
		if doneSet[stage] {
			completed = append(completed, stage)
		}
	}
	sort.Strings(completed)
	return completed, nil
}

func stemSet(dir, suffix string) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), suffix) {
			continue
		}
		out[strings.TrimSuffix(e.Name(), suffix)] = true
	}
	return out, nil
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

var docReferenceTargets = []string{
	"docs/api-contracts.md",
	"AGENT.md",
	"docs/port/api-facts.md",
}

var absentPathChecks = []struct {
	relPath string
	needle  string
}{
	{relPath: "stubs.go", needle: "stubs.go"},
	{relPath: "internal/jsonschema", needle: "internal/jsonschema"},
}

var standardBuildTags = map[string]bool{
	"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true,
	"hurd": true, "illumos": true, "ios": true, "js": true, "linux": true,
	"nacl": true, "netbsd": true, "openbsd": true, "plan9": true, "solaris": true,
	"tamago": true, "unix": true, "wasip1": true, "windows": true, "zos": true,

	"386": true, "amd64": true, "amd64p32": true, "arm": true, "armbe": true,
	"arm64": true, "arm64be": true, "loong64": true, "mips": true, "mipsle": true,
	"mips64": true, "mips64le": true, "mips64p32": true, "mips64p32le": true,
	"ppc": true, "ppc64": true, "ppc64le": true, "riscv": true, "riscv64": true,
	"s390": true, "s390x": true, "sparc": true, "sparc64": true, "wasm": true,

	"asan": true, "boringcrypto": true, "cgo": true, "cmd_go_bootstrap": true,
	"compiler_bootstrap": true, "fuzz": true, "gc": true, "gccgo": true,
	"ignore": true, "msan": true, "netgo": true, "osusergo": true, "purego": true,
	"race": true, "timetzdata": true,
}

func isStandardBuildTag(tag string) bool {
	if standardBuildTags[tag] {
		return true
	}
	return strings.HasPrefix(tag, "go1.") || strings.HasPrefix(tag, "goexperiment.")
}

func lintDocs(root string, byDir map[string][]*goFile) ([]Problem, error) {
	var probs []Problem
	for _, chk := range absentPathChecks {
		absent, err := pathAbsent(filepath.Join(root, filepath.FromSlash(chk.relPath)))
		if err != nil {
			return nil, err
		}
		if !absent {
			continue
		}
		for _, doc := range docReferenceTargets {
			docProbs, err := scanDocForNeedle(root, doc, chk.needle)
			if err != nil {
				return nil, err
			}
			probs = append(probs, docProbs...)
		}
	}

	apiFactsRel := "docs/port/api-facts.md"
	apiFactsData, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(apiFactsRel)))
	if errors.Is(err, os.ErrNotExist) {
		return probs, nil
	}
	if err != nil {
		return nil, err
	}
	apiFactsLines := splitLines(string(apiFactsData))

	probs = append(probs, lintCustomBuildTags(apiFactsRel, apiFactsLines, byDir)...)

	exProbs, err := lintExamplesCatalog(root, apiFactsRel, apiFactsLines)
	if err != nil {
		return nil, err
	}
	probs = append(probs, exProbs...)

	pkgProbs, err := lintGoOnlyPackages(root, apiFactsRel, apiFactsLines)
	if err != nil {
		return nil, err
	}
	probs = append(probs, pkgProbs...)

	return probs, nil
}

func pathAbsent(path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if errors.Is(err, os.ErrNotExist) {
		return true, nil
	} else {
		return false, err
	}
}

func scanDocForNeedle(root, docRel, needle string) ([]Problem, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(docRel)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var probs []Problem
	for i, raw := range splitLines(string(data)) {
		if strings.Contains(raw, needle) {
			probs = append(probs, Problem{
				File: docRel,
				Line: i + 1,
				Msg:  fmt.Sprintf("references %s, which does not exist", needle),
			})
		}
	}
	return probs, nil
}

func splitLines(s string) []string {
	raw := strings.Split(s, "\n")
	for i := range raw {
		raw[i] = strings.TrimRight(raw[i], "\r")
	}
	return raw
}

func lintCustomBuildTags(apiFactsRel string, apiFactsLines []string, byDir map[string][]*goFile) []Problem {
	tags := collectCustomBuildTags(byDir)
	if len(tags) == 0 {
		return nil
	}
	sectionLine, sectionText := extractBuildTagsBlock(apiFactsLines)
	reportLine := sectionLine
	if reportLine == 0 {
		reportLine = 1
	}
	var probs []Problem
	for _, tag := range tags {
		if !strings.Contains(sectionText, "`"+tag+"`") {
			probs = append(probs, Problem{
				File: apiFactsRel,
				Line: reportLine,
				Msg:  fmt.Sprintf("missing custom build tag %q in Build tags section", tag),
			})
		}
	}
	return probs
}

func collectCustomBuildTags(byDir map[string][]*goFile) []string {
	seen := map[string]bool{}
	for _, files := range byDir {
		for _, f := range files {
			if f.ast == nil {
				continue
			}
			for _, cg := range f.ast.Comments {
				if cg.Pos() >= f.ast.Package {
					break
				}
				for _, c := range cg.List {
					if !constraint.IsGoBuild(c.Text) {
						continue
					}
					expr, err := constraint.Parse(c.Text)
					if err != nil {
						continue
					}
					collectConstraintTags(expr, seen)
				}
			}
		}
	}
	var out []string
	for tag := range seen {
		if !isStandardBuildTag(tag) {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}

func collectConstraintTags(expr constraint.Expr, dst map[string]bool) {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		dst[e.Tag] = true
	case *constraint.NotExpr:
		collectConstraintTags(e.X, dst)
	case *constraint.AndExpr:
		collectConstraintTags(e.X, dst)
		collectConstraintTags(e.Y, dst)
	case *constraint.OrExpr:
		collectConstraintTags(e.X, dst)
		collectConstraintTags(e.Y, dst)
	}
}

func extractBuildTagsBlock(lines []string) (int, string) {
	start := 0
	for i, line := range lines {
		if strings.HasPrefix(line, "Build tags") {
			start = i + 1
			break
		}
	}
	if start == 0 {
		return 0, ""
	}
	var b strings.Builder
	seenBullet := false
	for i := start; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			break
		}
		if trimmed == "" {
			if seenBullet {
				break
			}
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			seenBullet = true
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		if seenBullet {
			break
		}
	}
	return start, b.String()
}

func lintExamplesCatalog(root, apiFactsRel string, apiFactsLines []string) ([]Problem, error) {
	entries, err := os.ReadDir(filepath.Join(root, "examples"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "internal" || strings.HasPrefix(name, ".") {
			continue
		}
		dirs = append(dirs, name)
	}
	if len(dirs) == 0 {
		return nil, nil
	}
	sort.Strings(dirs)

	sectionLine, documented := extractExamplesSection(apiFactsLines)
	reportLine := sectionLine
	if reportLine == 0 {
		reportLine = 1
	}
	var probs []Problem
	for _, name := range dirs {
		if !documented[name] {
			probs = append(probs, Problem{
				File: apiFactsRel,
				Line: reportLine,
				Msg:  fmt.Sprintf("missing runnable example %q in ## Examples section", name),
			})
		}
	}
	return probs, nil
}

func extractExamplesSection(lines []string) (int, map[string]bool) {
	headingLine := 0
	found := map[string]bool{}
	inSection := false
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			if strings.HasPrefix(line, "## Examples") {
				inSection = true
				headingLine = i + 1
				continue
			}
			if inSection {
				break
			}
		}
		if !inSection {
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok {
			continue
		}
		colon := strings.IndexByte(rest, ':')
		if colon < 0 {
			continue
		}
		name := strings.TrimSpace(rest[:colon])
		name = strings.Trim(name, "`")
		if name != "" {
			found[name] = true
		}
	}
	return headingLine, found
}

func lintGoOnlyPackages(root, apiFactsRel string, apiFactsLines []string) ([]Problem, error) {
	agentData, err := os.ReadFile(filepath.Join(root, "AGENT.md"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pkgs := extractGoOnlyPackages(splitLines(string(agentData)))
	if len(pkgs) == 0 {
		return nil, nil
	}
	sectionLine, documented := extractGoOnlyPackagesSection(apiFactsLines)
	reportLine := sectionLine
	if reportLine == 0 {
		reportLine = 1
	}
	var probs []Problem
	for _, pkg := range pkgs {
		if !documented[pkg] {
			probs = append(probs, Problem{
				File: apiFactsRel,
				Line: reportLine,
				Msg:  fmt.Sprintf("missing Go-only package %q from AGENT.md", pkg),
			})
		}
	}
	return probs, nil
}

func extractGoOnlyPackages(lines []string) []string {
	_, set := extractGoOnlyPackagesSection(lines)
	var out []string
	for pkg := range set {
		out = append(out, pkg)
	}
	sort.Strings(out)
	return out
}

func extractGoOnlyPackagesSection(lines []string) (int, map[string]bool) {
	headingLine := 0
	found := map[string]bool{}
	inSection := false
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			if strings.TrimSpace(line) == "## Go-only packages" {
				inSection = true
				headingLine = i + 1
				continue
			}
			if inSection {
				break
			}
		}
		if !inSection {
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok {
			continue
		}
		head := rest
		if colon := strings.IndexByte(rest, ':'); colon >= 0 {
			head = rest[:colon]
		}
		for _, part := range strings.Split(head, ",") {
			token := strings.TrimSpace(part)
			token = strings.Trim(token, "`")
			if strings.HasSuffix(token, "/") && len(token) > 1 {
				found[token] = true
			}
		}
	}
	return headingLine, found
}
