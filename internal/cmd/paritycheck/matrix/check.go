package matrix

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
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
	checkFoldedDeviations(m, scope, &rep)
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

func checkCounts(m *Matrix, scope []*Area, opt Options, rep *Report) {
	if len(opt.Areas) == 0 {
		for name := range m.Expect {
			if m.Area(name) == nil {
				rep.failf("section 2 lists area %q but %s/%s.md does not exist", name, ParityDir, name)
			}
		}
	}
	for _, a := range scope {
		want, ok := m.Expect[a.Name]
		if !ok {
			rep.Problems = append(rep.Problems, Problem{
				File: a.File,
				Msg:  fmt.Sprintf("area %s is missing from %s section 2 (run paritycheck -sync)", a.Name, ParityFile),
			})
			continue
		}
		items, tests := areaCounts(m, a)
		if items != want.Items {
			rep.Problems = append(rep.Problems, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d item rows, PARITY.md section 2 lists %d", a.Name, items, want.Items),
			})
		}
		if tests != want.Tests {
			rep.Problems = append(rep.Problems, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d test rows, PARITY.md section 2 lists %d", a.Name, tests, want.Tests),
			})
		}
	}
}

func checkFoldedDeviations(m *Matrix, scope []*Area, rep *Report) {
	for _, a := range scope {
		ids := make([]string, 0, len(a.Deviations))
		for id := range a.Deviations {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			if _, ok := m.Registered[id]; !ok {
				rep.Problems = append(rep.Problems, Problem{
					File: a.File,
					Line: a.Deviations[id],
					Msg:  fmt.Sprintf("deviation id %q registered in %s is missing from %s section 5 (run paritycheck -sync)", id, a.File, ParityFile),
				})
			}
		}
	}
}

func checkFileMap(m *Matrix, rep *Report) {
	for _, row := range m.FileMap {
		paths := extractGoFilePaths(row.GoFile)
		for _, p := range paths {
			if _, err := os.Stat(filepath.Join(m.Root, filepath.FromSlash(p))); err != nil {
				rep.Problems = append(rep.Problems, Problem{
					File: ParityFile,
					Line: row.Line,
					Msg:  fmt.Sprintf("section 4 Go file %q does not exist", p),
				})
			}
		}
	}
}

func extractGoFilePaths(cell string) []string {
	var tokens []string
	s := cell
	for {
		i := strings.Index(s, "`")
		if i < 0 {
			break
		}
		rest := s[i+1:]
		j := strings.Index(rest, "`")
		if j < 0 {
			break
		}
		tokens = append(tokens, strings.TrimSpace(rest[:j]))
		s = rest[j+1:]
	}
	if len(tokens) == 0 {
		t := strings.TrimSpace(cell)
		if t != "" {
			tokens = []string{t}
		}
	}
	var out []string
	lastDir := ""
	for _, tok := range tokens {
		if tok == "" || tok == "-" || strings.Contains(tok, "(index)") {
			continue
		}
		if !strings.Contains(tok, "/") && lastDir != "" {
			tok = path.Join(lastDir, tok)
		} else if strings.Contains(tok, "/") {
			lastDir = path.Dir(tok)
		}
		out = append(out, tok)
	}
	return out
}

func checkExamples(m *Matrix, opt Options, rep *Report) {
	for _, row := range m.Examples {
		if row.GoPkg != "" && row.GoPkg != "-" {
			info, err := os.Stat(filepath.Join(m.Root, filepath.FromSlash(row.GoPkg)))
			if err != nil || !info.IsDir() {
				rep.Problems = append(rep.Problems, Problem{
					File: ParityFile,
					Line: row.Line,
					Msg:  fmt.Sprintf("section 6 example directory %q does not exist", row.GoPkg),
				})
			}
		}
		if opt.AllDone && row.Status == "todo" {
			rep.Problems = append(rep.Problems, Problem{
				File: ParityFile,
				Line: row.Line,
				Msg:  fmt.Sprintf("section 6 example %q is todo under -all-done", row.GoPkg),
			})
		}
	}
}
