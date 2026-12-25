package matrix

import (
	"errors"
	"fmt"
	"go/build/constraint"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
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

func lintDocs(root string) ([]Problem, error) {
	probs, err := lintAPIContracts(root)
	if err != nil {
		return nil, err
	}
	factProbs, err := lintAPIFacts(root)
	if err != nil {
		return nil, err
	}
	probs = append(probs, factProbs...)
	return probs, nil
}

func lintAPIContracts(root string) ([]Problem, error) {
	if _, err := os.Stat(filepath.Join(root, "stubs.go")); err == nil {
		return nil, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	contractsPath := filepath.Join(root, "docs", "api-contracts.md")
	data, err := os.ReadFile(contractsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var probs []Problem
	for i, raw := range strings.Split(string(data), "\n") {
		if strings.Contains(raw, "stubs.go") {
			probs = append(probs, Problem{
				File: "docs/api-contracts.md",
				Line: i + 1,
				Msg:  "references stubs.go, which does not exist",
			})
		}
	}
	return probs, nil
}

const apiFactsRel = "docs/port/api-facts.md"

func lintAPIFacts(root string) ([]Problem, error) {
	factsPath := filepath.Join(root, filepath.FromSlash(apiFactsRel))
	data, err := os.ReadFile(factsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var probs []Problem
	lines := strings.Split(string(data), "\n")

	if _, err := os.Stat(filepath.Join(root, "internal", "jsonschema")); errors.Is(err, os.ErrNotExist) {
		for i, raw := range lines {
			if strings.Contains(raw, "internal/jsonschema") {
				probs = append(probs, Problem{
					File: apiFactsRel,
					Line: i + 1,
					Msg:  "references internal/jsonschema, which does not exist",
				})
			}
		}
	} else if err != nil {
		return nil, err
	}

	tagProbs, err := lintAPIFactsBuildTags(root, lines)
	if err != nil {
		return nil, err
	}
	probs = append(probs, tagProbs...)

	exampleProbs, err := lintAPIFactsExamples(root, lines)
	if err != nil {
		return nil, err
	}
	probs = append(probs, exampleProbs...)

	return probs, nil
}

func lintAPIFactsBuildTags(root string, lines []string) ([]Problem, error) {
	customTags, err := scanCustomBuildTags(root)
	if err != nil {
		return nil, err
	}
	if len(customTags) == 0 {
		return nil, nil
	}

	buildTagsLine := 0
	inBuildTags := false
	documented := map[string]bool{}
	for i, raw := range lines {
		lineNum := i + 1
		line := strings.TrimRight(raw, "\r")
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
			Msg:  "missing Build tags section for custom //go:build tags",
		}}, nil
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
	return probs, nil
}

func scanCustomBuildTags(root string) (map[string]string, error) {
	found := map[string]string{}
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := e.Name()
		if e.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == "_ref" || name == "_ext" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for _, raw := range strings.Split(string(data), "\n") {
			line := strings.TrimRight(raw, "\r")
			if strings.HasPrefix(line, "package ") {
				break
			}
			if !constraint.IsGoBuild(line) {
				continue
			}
			expr, err := constraint.Parse(line)
			if err != nil {
				continue
			}
			collectCustomTags(expr, rel, found)
		}
		return nil
	})
	return found, err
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

var standardBuildTags = func() map[string]bool {
	m := map[string]bool{
		"386":          true,
		"amd64":        true,
		"amd64p32":     true,
		"arm":          true,
		"armbe":        true,
		"arm64":        true,
		"arm64be":      true,
		"loong64":      true,
		"mips":         true,
		"mipsle":       true,
		"mips64":       true,
		"mips64le":     true,
		"mips64p32":    true,
		"mips64p32le":  true,
		"ppc":          true,
		"ppc64":        true,
		"ppc64le":      true,
		"riscv":        true,
		"riscv64":      true,
		"s390":         true,
		"s390x":        true,
		"sparc":        true,
		"sparc64":      true,
		"wasm":         true,
		"unix":         true,
		"cgo":          true,
		"race":         true,
		"msan":         true,
		"asan":         true,
		"gc":           true,
		"gccgo":        true,
		"purego":       true,
		"boringcrypto": true,
		"timetzdata":   true,
		"netgo":        true,
		"osusergo":     true,
		"ignore":       true,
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
	if tag == "go1" || strings.HasPrefix(tag, "go1.") || strings.HasPrefix(tag, "goexperiment.") {
		return true
	}
	return false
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

	for i, raw := range lines {
		lineNum := i + 1
		line := strings.TrimRight(raw, "\r")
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
