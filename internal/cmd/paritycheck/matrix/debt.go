package matrix

import (
	"errors"
	"fmt"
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

func lintDocs(root string) ([]Problem, error) {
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
