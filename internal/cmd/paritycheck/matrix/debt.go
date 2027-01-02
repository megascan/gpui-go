package matrix

import (
	"errors"
	"fmt"
	"go/build/constraint"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var ciRunnerRe = regexp.MustCompile(`\b(?:ubuntu|macos|windows)-(?:latest|[0-9]+(?:\.[0-9]+)*(?:-[a-z0-9]+)*)\b`)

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
	indexLine := 0
	folded := map[string]int{}
	headings := map[string]int{}
	indexEntries := map[string]int{}
	topSections := map[string]int{}
	inStageDebt := false
	inIndex := false
	inFence := false

	for i, raw := range lines {
		lineNum := i + 1
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inStageDebt = false
			inIndex = false
			id := debtSectionID(line)
			if id == "Index" {
				inIndex = true
				indexLine = lineNum
				continue
			}
			if id != "" {
				if _, dup := topSections[id]; dup {
					probs = append(probs, Problem{File: "TECH_DEBT.md", Line: lineNum, Msg: fmt.Sprintf("duplicate ## %s heading in TECH_DEBT.md", id)})
				} else {
					topSections[id] = lineNum
				}
			}
			if id == "STAGE-DEBT" {
				inStageDebt = true
				stageDebtLine = lineNum
			}
			continue
		}
		if inIndex {
			if id, ok := parseDebtIndexRow(trimmed); ok {
				if _, dup := indexEntries[id]; dup {
					probs = append(probs, Problem{File: "TECH_DEBT.md", Line: lineNum, Msg: fmt.Sprintf("duplicate %s entry in ## Index", id)})
				} else {
					indexEntries[id] = lineNum
				}
			}
			continue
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

	if indexLine > 0 {
		for _, id := range sortedKeys(topSections) {
			if _, ok := indexEntries[id]; !ok {
				probs = append(probs, Problem{
					File: "TECH_DEBT.md",
					Line: topSections[id],
					Msg:  fmt.Sprintf("## %s heading is missing from ## Index", id),
				})
			}
		}
		for _, id := range sortedKeys(indexEntries) {
			if _, ok := topSections[id]; !ok {
				probs = append(probs, Problem{
					File: "TECH_DEBT.md",
					Line: indexEntries[id],
					Msg:  fmt.Sprintf("## Index entry %s has no matching ## %s heading", id, id),
				})
			}
		}
	}

	ciProbs, err := lintDebtCIRunners(root, lines)
	if err != nil {
		return nil, err
	}
	probs = append(probs, ciProbs...)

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

func debtSectionID(line string) string {
	heading := strings.TrimSpace(strings.TrimPrefix(line, "## "))
	if idx := strings.Index(heading, " ("); idx >= 0 {
		heading = strings.TrimSpace(heading[:idx])
	}
	return heading
}

func parseDebtIndexRow(trimmed string) (string, bool) {
	if !strings.HasPrefix(trimmed, "|") {
		return "", false
	}
	parts := strings.Split(trimmed, "|")
	if len(parts) < 3 {
		return "", false
	}
	id := strings.TrimSpace(parts[1])
	if id == "" || id == "Id" || strings.Trim(id, "-:") == "" {
		return "", false
	}
	return id, true
}

func lintDebtCIRunners(root string, debtLines []string) ([]Problem, error) {
	ciPath := filepath.Join(root, ".github", "workflows", "ci.yml")
	ciData, err := os.ReadFile(ciPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ciRunners := map[string]bool{}
	for _, m := range ciRunnerRe.FindAllString(string(ciData), -1) {
		ciRunners[m] = true
	}
	var probs []Problem
	for i, raw := range debtLines {
		matches := ciRunnerRe.FindAllString(raw, -1)
		if len(matches) == 0 {
			continue
		}
		seen := map[string]bool{}
		for _, r := range matches {
			if ciRunners[r] || seen[r] {
				continue
			}
			seen[r] = true
			probs = append(probs, Problem{
				File: "TECH_DEBT.md",
				Line: i + 1,
				Msg:  fmt.Sprintf("references CI runner %q not present in .github/workflows/ci.yml", r),
			})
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

const apiFactsRel = "docs/port/api-facts.md"

var docReferenceTargets = []string{
	"docs/api-contracts.md",
	"AGENT.md",
	apiFactsRel,
}

var absentPathChecks = []struct {
	relPath string
	needle  string
}{
	{relPath: "stubs.go", needle: "stubs.go"},
	{relPath: "internal/jsonschema", needle: "internal/jsonschema"},
}

var standardBuildTags = func() map[string]bool {
	m := map[string]bool{
		"386":                true,
		"amd64":              true,
		"amd64p32":           true,
		"arm":                true,
		"armbe":              true,
		"arm64":              true,
		"arm64be":            true,
		"loong64":            true,
		"mips":               true,
		"mipsle":             true,
		"mips64":             true,
		"mips64le":           true,
		"mips64p32":          true,
		"mips64p32le":        true,
		"ppc":                true,
		"ppc64":              true,
		"ppc64le":            true,
		"riscv":              true,
		"riscv64":            true,
		"s390":               true,
		"s390x":              true,
		"sparc":              true,
		"sparc64":            true,
		"wasm":               true,
		"tamago":             true,
		"unix":               true,
		"asan":               true,
		"boringcrypto":       true,
		"cgo":                true,
		"cmd_go_bootstrap":   true,
		"compiler_bootstrap": true,
		"fuzz":               true,
		"gc":                 true,
		"gccgo":              true,
		"ignore":             true,
		"msan":               true,
		"netgo":              true,
		"osusergo":           true,
		"purego":             true,
		"race":               true,
		"timetzdata":         true,
	}
	for _, g := range knownGOOS {
		m[g] = true
	}
	return m
}()

func isStandardBuildTag(tag string) bool {
	if standardBuildTags[tag] {
		return true
	}
	return tag == "go1" || strings.HasPrefix(tag, "go1.") || strings.HasPrefix(tag, "goexperiment.")
}

func lintDocs(root string, byDir map[string][]*goFile) ([]Problem, error) {
	probs, err := lintAPIContracts(root)
	if err != nil {
		return nil, err
	}
	iosProbs, err := lintIOSVetCommands(root)
	if err != nil {
		return nil, err
	}
	probs = append(probs, iosProbs...)
	factProbs, err := lintAPIFacts(root, byDir)
	if err != nil {
		return nil, err
	}
	probs = append(probs, factProbs...)
	return probs, nil
}

func lintAPIContracts(root string) ([]Problem, error) {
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
	return probs, nil
}

func lintAPIFacts(root string, byDir map[string][]*goFile) ([]Problem, error) {
	apiFactsData, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(apiFactsRel)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	apiFactsLines := splitLines(string(apiFactsData))

	var probs []Problem
	probs = append(probs, lintAPIFactsBuildTags(apiFactsLines, byDir)...)

	exProbs, err := lintAPIFactsExamples(root, apiFactsLines)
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

func lintIOSVetCommands(root string) ([]Problem, error) {
	var probs []Problem
	targets := []struct {
		rel       string
		fenceOnly bool
	}{
		{rel: "docs/port/verify.sh", fenceOnly: false},
		{rel: "docs/port/STAGES.md", fenceOnly: true},
	}
	for _, target := range targets {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(target.rel)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		inFence := false
		for i, raw := range strings.Split(string(data), "\n") {
			line := strings.TrimRight(raw, "\r")
			trimmed := strings.TrimSpace(line)
			if target.fenceOnly {
				if strings.HasPrefix(trimmed, "```") {
					inFence = !inFence
					continue
				}
				if !inFence {
					continue
				}
			}
			if strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.Contains(line, "GOOS=ios") && strings.Contains(line, "CGO_ENABLED=0") && strings.Contains(line, "go vet") {
				probs = append(probs, Problem{
					File: target.rel,
					Line: i + 1,
					Msg:  "runs GOOS=ios with CGO_ENABLED=0 and go vet directly; use docs/port/ios-vet.sh instead",
				})
			}
		}
	}
	return probs, nil
}

func lintAPIFactsBuildTags(lines []string, byDir map[string][]*goFile) []Problem {
	customTags := collectCustomBuildTags(byDir)
	if len(customTags) == 0 {
		return nil
	}

	buildTagsLine := 0
	inBuildTags := false
	documented := map[string]bool{}
	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if !inBuildTags {
			if strings.HasPrefix(trimmed, "Build tags") || strings.HasPrefix(trimmed, "## Build tags") || strings.HasPrefix(trimmed, "### Build tags") {
				inBuildTags = true
				buildTagsLine = lineNum
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "-") && !strings.HasPrefix(trimmed, "### ") && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			break
		}
		for _, tok := range extractBacktickTokens(line) {
			documented[tok] = true
		}
	}

	if buildTagsLine == 0 {
		return []Problem{{
			File: apiFactsRel,
			Line: 1,
			Msg:  "missing Build tags section for custom //go:build tags",
		}}
	}

	tags := make([]string, 0, len(customTags))
	for tag := range customTags {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	var probs []Problem
	for _, tag := range tags {
		if !documented[tag] {
			probs = append(probs, Problem{
				File: apiFactsRel,
				Line: buildTagsLine,
				Msg:  fmt.Sprintf("missing custom build tag %q (used in %s)", tag, customTags[tag]),
			})
		}
	}
	return probs
}

func collectCustomBuildTags(byDir map[string][]*goFile) map[string]string {
	found := map[string]string{}
	for _, files := range byDir {
		for _, f := range files {
			if f.ast == nil {
				continue
			}
			fileRel := f.name
			if f.rel != "" && f.rel != "." {
				fileRel = f.rel + "/" + f.name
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
					collectCustomTags(expr, fileRel, found)
				}
			}
		}
	}
	return found
}

func collectCustomTags(expr constraint.Expr, rel string, out map[string]string) {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		if !isStandardBuildTag(e.Tag) {
			if prev, ok := out[e.Tag]; !ok || rel < prev {
				out[e.Tag] = rel
			}
		}
	case *constraint.NotExpr:
		collectCustomTags(e.X, rel, out)
	case *constraint.AndExpr:
		collectCustomTags(e.X, rel, out)
		collectCustomTags(e.Y, rel, out)
	case *constraint.OrExpr:
		collectCustomTags(e.X, rel, out)
		collectCustomTags(e.Y, rel, out)
	}
}

func extractBacktickTokens(line string) []string {
	var out []string
	rest := line
	for {
		start := strings.IndexByte(rest, '`')
		if start < 0 {
			break
		}
		rest = rest[start+1:]
		end := strings.IndexByte(rest, '`')
		if end < 0 {
			break
		}
		tok := strings.TrimSpace(rest[:end])
		if tok != "" {
			out = append(out, tok)
		}
		rest = rest[end+1:]
	}
	return out
}

func lintAPIFactsExamples(root string, lines []string) ([]Problem, error) {
	exampleDirs, err := runnableExampleDirs(root)
	if err != nil {
		return nil, err
	}

	examplesLine := 0
	inExamples := false
	documented := map[string]int{}
	var probs []Problem

	for i, line := range lines {
		lineNum := i + 1
		if !inExamples {
			if strings.HasPrefix(line, "## Examples") {
				inExamples = true
				examplesLine = lineNum
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		body := strings.TrimPrefix(line, "- ")
		rawName, desc, ok := strings.Cut(body, ":")
		if !ok {
			continue
		}
		name := strings.Trim(strings.TrimSpace(rawName), "`")
		if name == "" {
			continue
		}
		if _, dup := documented[name]; dup {
			probs = append(probs, Problem{
				File: apiFactsRel,
				Line: lineNum,
				Msg:  fmt.Sprintf("duplicate example %q in Examples section", name),
			})
			continue
		}
		documented[name] = lineNum

		if exampleDirs[name] && containsWordCI(desc, "todo") {
			hasGo, err := dirHasGoFile(filepath.Join(root, "examples", name))
			if err != nil {
				return nil, err
			}
			if hasGo {
				probs = append(probs, Problem{
					File: apiFactsRel,
					Line: lineNum,
					Msg:  fmt.Sprintf("example %q is marked todo but examples/%s already has a Go implementation", name, name),
				})
			}
		}
	}

	if len(exampleDirs) > 0 && examplesLine == 0 {
		return append(probs, Problem{
			File: apiFactsRel,
			Line: 1,
			Msg:  "missing ## Examples section",
		}), nil
	}

	if examplesLine > 0 {
		dirNames := make([]string, 0, len(exampleDirs))
		for name := range exampleDirs {
			dirNames = append(dirNames, name)
		}
		sort.Strings(dirNames)
		for _, name := range dirNames {
			if _, ok := documented[name]; !ok {
				probs = append(probs, Problem{
					File: apiFactsRel,
					Line: examplesLine,
					Msg:  fmt.Sprintf("missing runnable example %q from Examples section", name),
				})
			}
		}

		for _, name := range sortedKeys(documented) {
			if !exampleDirs[name] {
				probs = append(probs, Problem{
					File: apiFactsRel,
					Line: documented[name],
					Msg:  fmt.Sprintf("stale example %q in Examples section (directory examples/%s does not exist)", name, name),
				})
			}
		}
	}

	return probs, nil
}

func runnableExampleDirs(root string) (map[string]bool, error) {
	entries, err := os.ReadDir(filepath.Join(root, "examples"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "internal" || strings.HasPrefix(name, ".") {
			continue
		}
		out[name] = true
	}
	return out, nil
}

func dirHasGoFile(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			return true, nil
		}
	}
	return false, nil
}

func containsWordCI(s, word string) bool {
	lower := strings.ToLower(s)
	target := strings.ToLower(word)
	for offset := 0; offset < len(lower); {
		idx := strings.Index(lower[offset:], target)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(target)
		leftOK := start == 0 || !isWordChar(rune(lower[start-1]))
		rightOK := end == len(lower) || !isWordChar(rune(lower[end]))
		if leftOK && rightOK {
			return true
		}
		offset = start + 1
	}
	return false
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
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
