package matrix

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StyledArea is the area that owns the generated Styled methods listed in styled-methods.tsv.
const StyledArea = "core-style"

type Options struct {
	Areas        []string
	Done         []string
	AllDone      bool
	AllowBlocked bool
}

type Report struct {
	Problems []Problem
	Warnings []Problem
	Rows     int
}

func (r *Report) fail(row Row, format string, args ...any) {
	r.Problems = append(r.Problems, Problem{File: row.File, Line: row.Line, Msg: fmt.Sprintf(format, args...)})
}

func (r *Report) failAt(file string, line int, format string, args ...any) {
	r.Problems = append(r.Problems, Problem{File: file, Line: line, Msg: fmt.Sprintf(format, args...)})
}

func (r *Report) failf(format string, args ...any) {
	r.Problems = append(r.Problems, Problem{Msg: fmt.Sprintf(format, args...)})
}

func stageDone(root, stage string) bool {
	_, err := os.Stat(filepath.Join(root, "docs", "port", "status", stage+".done"))
	return err == nil
}

func Check(m *Matrix, opt Options) (Report, error) {
	var rep Report
	scope, err := selectAreas(m, opt.Areas)
	if err != nil {
		return rep, err
	}
	idx := NewIndex(m.Root)
	for _, a := range scope {
		for _, r := range a.Rows {
			rep.Rows++
			checkRow(m, idx, opt, r, &rep)
		}
	}
	for _, prefix := range opt.Done {
		matched := false
		for _, a := range scope {
			for _, r := range a.Rows {
				if !strings.HasPrefix(r.Heading, prefix) {
					continue
				}
				matched = true
				if r.Status == "todo" {
					rep.fail(r, "todo row under -done %q: %s", prefix, r.Name)
				}
			}
		}
		if !matched {
			rep.failf("-done %q matches no upstream file in scope", prefix)
		}
	}
	checkCounts(m, scope, opt, &rep)
	checkDeviations(m, scope, opt, &rep)
	if len(opt.Areas) == 0 {
		checkFileMap(m, &rep)
		checkExamples(m, opt, &rep)
	}
	return rep, nil
}

func selectAreas(m *Matrix, names []string) ([]*Area, error) {
	if len(names) == 0 {
		return m.Areas, nil
	}
	var out []*Area
	for _, n := range names {
		a := m.Area(n)
		if a == nil {
			return nil, fmt.Errorf("unknown area %q", n)
		}
		out = append(out, a)
	}
	return out, nil
}

func checkRow(m *Matrix, idx *Index, opt Options, r Row, rep *Report) {
	kind, arg, _ := strings.Cut(r.Status, ":")
	switch kind {
	case "dev", "n/a":
		if !m.IsRegistered(arg) {
			rep.fail(r, "deviation id %q is not registered (PARITY.md section 5 or the area's Deviations table)", arg)
		}
	case "blocked":
		if arg == "owner" {
			if opt.AllDone {
				rep.fail(r, "blocked:owner is not allowed: %s", r.Name)
			} else {
				rep.Warnings = append(rep.Warnings, Problem{File: r.File, Line: r.Line, Msg: "blocked:owner row: " + r.Name})
			}
		}
	}
	if kind == "done" {
		checkDoneSymbol(idx, r, rep)
	}
	if opt.AllDone {
		switch {
		case r.Status == "todo":
			rep.fail(r, "todo row under -all-done: %s", r.Name)
		case kind == "blocked" && arg != "owner":
			if !opt.AllowBlocked {
				rep.fail(r, "blocked row under -all-done: %s (%s)", r.Name, r.Status)
			} else if stageDone(m.Root, arg) {
				rep.fail(r, "blocked:%s row remains after stage %s is done: %s", arg, arg, r.Name)
			}
		}
	}
}

func checkDoneSymbol(idx *Index, r Row, rep *Report) {
	if r.Target == "" {
		rep.fail(r, "done row has no Go target: %s", r.Name)
		return
	}
	if !idx.Exists(r.Target) {
		rep.fail(r, "done row's Go target directory %s does not exist", r.Target)
		return
	}
	if !idx.HasSymbol(r.Target, r.Symbol, r.Test) {
		rep.fail(r, "done row's Go symbol %q not found in %s", r.Symbol, r.Target)
	}
}

func areaCounts(m *Matrix, a *Area) (files, items, tests int) {
	files = a.Files
	for _, r := range a.Rows {
		if r.Test {
			tests++
		} else {
			items++
		}
	}
	if a.Name == StyledArea {
		items += len(m.Styled)
	}
	return files, items, tests
}

func checkCounts(m *Matrix, scope []*Area, opt Options, rep *Report) {
	if len(opt.Areas) == 0 {
		for name, want := range m.Expect {
			if m.Area(name) == nil {
				rep.failAt(ParityFile, want.Line, "section 2 lists area %q but %s/%s.md does not exist", name, ParityDir, name)
			}
		}
	}
	for _, a := range scope {
		want, ok := m.Expect[a.Name]
		if !ok {
			rep.failAt(a.File, 0, "area %s is missing from PARITY.md section 2 (run paritycheck -sync)", a.Name)
			continue
		}
		files, items, tests := areaCounts(m, a)
		if files != want.Files {
			rep.failAt(ParityFile, want.Line, "area %s has %d file headings, PARITY.md section 2 has %d", a.Name, files, want.Files)
		}
		if items != want.Items {
			rep.failAt(ParityFile, want.Line, "area %s has %d item rows, PARITY.md section 2 has %d", a.Name, items, want.Items)
		}
		if tests != want.Tests {
			rep.failAt(ParityFile, want.Line, "area %s has %d test rows, PARITY.md section 2 has %d", a.Name, tests, want.Tests)
		}
	}
}

func checkDeviations(m *Matrix, scope []*Area, opt Options, rep *Report) {
	seenSec5 := map[string]int{}
	for _, d := range m.RegisteredList {
		if !idPattern.MatchString(d.ID) {
			rep.failAt(d.File, d.Line, "invalid deviation id %q in PARITY.md section 5: must match %s", d.ID, idPattern.String())
			continue
		}
		if prev, dup := seenSec5[d.ID]; dup {
			rep.failAt(d.File, d.Line, "duplicate deviation id %q in PARITY.md section 5 (first at line %d)", d.ID, prev)
			continue
		}
		seenSec5[d.ID] = d.Line
	}
	seenArea := map[string]Deviation{}
	for _, a := range scope {
		for _, d := range a.DeviationList {
			if !idPattern.MatchString(d.ID) {
				rep.failAt(d.File, d.Line, "invalid deviation id %q: must match %s", d.ID, idPattern.String())
				continue
			}
			if strings.HasPrefix(d.ID, "L-") {
				rep.failAt(d.File, d.Line, "limit id %q may not be registered in an area file; L-* limits require owner approval in PARITY.md section 5", d.ID)
			}
			if prev, dup := seenArea[d.ID]; dup {
				rep.failAt(d.File, d.Line, "duplicate deviation id %q (already defined at %s:%d)", d.ID, prev.File, prev.Line)
			} else {
				seenArea[d.ID] = d
			}
			if _, folded := m.Registered[d.ID]; !folded {
				rep.failAt(d.File, d.Line, "deviation id %q is not folded into PARITY.md section 5 (run paritycheck -sync)", d.ID)
			}
		}
	}
}

func checkFileMap(m *Matrix, rep *Report) {
	for _, row := range m.FileMap {
		for _, p := range row.Paths {
			if _, err := os.Stat(filepath.Join(m.Root, filepath.FromSlash(p))); err != nil {
				rep.failAt(ParityFile, row.Line, "section 4 Go path %q does not exist", p)
			}
		}
	}
}

func dirHasGoFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			return true
		}
	}
	return false
}

func checkExamples(m *Matrix, opt Options, rep *Report) {
	for _, ex := range m.Examples {
		hasGo := dirHasGoFiles(filepath.Join(m.Root, filepath.FromSlash(ex.Package)))
		switch ex.Status {
		case "done":
			if !hasGo {
				rep.failAt(ParityFile, ex.Line, "section 6 example %q is marked done but has no .go files", ex.Package)
			}
		case "todo":
			if hasGo {
				rep.failAt(ParityFile, ex.Line, "section 6 example %q is marked todo but .go files exist", ex.Package)
			} else if opt.AllDone {
				rep.failAt(ParityFile, ex.Line, "section 6 example %q is todo under -all-done", ex.Package)
			}
		default:
			if !validStatus(ex.Status) {
				rep.failAt(ParityFile, ex.Line, "section 6 example %q has invalid status %q", ex.Package, ex.Status)
			}
		}
	}
}
