package matrix

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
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

func lintDocs(root string) ([]Problem, error) {
	var probs []Problem
	stubProbs, err := lintContractsStubs(root)
	if err != nil {
		return nil, err
	}
	probs = append(probs, stubProbs...)
	iosProbs, err := lintIOSVetCommands(root)
	if err != nil {
		return nil, err
	}
	probs = append(probs, iosProbs...)
	return probs, nil
}

func lintContractsStubs(root string) ([]Problem, error) {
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
