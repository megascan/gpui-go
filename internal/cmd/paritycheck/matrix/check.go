package matrix

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// StyledArea is the area that owns the generated Styled methods listed in styled-methods.tsv.
const StyledArea = "core-style"

const styledUpstreamFile = "gpui/src/styled.rs"

type Options struct {
	Areas        []string
	Done         []string
	AllDone      bool
	AllowBlocked bool
	StrictMatrix bool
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

func (r *Report) strict(strict bool, p Problem) {
	if strict {
		r.Problems = append(r.Problems, p)
		return
	}
	r.Warnings = append(r.Warnings, p)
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
	checkFileMap(m, scope, opt, &rep)
	checkDeviations(m, scope, opt, &rep)
	checkExamples(m, idx, opt, &rep)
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
		expectNames := make([]string, 0, len(m.Expect))
		for name := range m.Expect {
			expectNames = append(expectNames, name)
		}
		sort.Strings(expectNames)
		for _, name := range expectNames {
			if m.Area(name) == nil {
				rep.Problems = append(rep.Problems, Problem{
					File: ParityFile,
					Line: m.Expect[name].Line,
					Msg:  fmt.Sprintf("section 2 lists area %q but %s/%s.md does not exist", name, ParityDir, name),
				})
			}
		}
		extNames := make([]string, 0, len(m.ExternalArea))
		for name := range m.ExternalArea {
			extNames = append(extNames, name)
		}
		sort.Strings(extNames)
		for _, name := range extNames {
			if m.Area(name) == nil {
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: m.ExternalArea[name],
					Msg:  fmt.Sprintf("section 7 lists area %q but %s/%s.md does not exist", name, ParityDir, name),
				})
			}
		}
	}
	for _, a := range scope {
		want, inSec2 := m.Expect[a.Name]
		_, inSec7 := m.ExternalArea[a.Name]
		if !inSec2 && !inSec7 {
			rep.strict(opt.StrictMatrix, Problem{
				File: a.File,
				Msg:  fmt.Sprintf("area %q is not listed in %s section 2 or section 7", a.Name, ParityFile),
			})
			continue
		}
		if !inSec2 {
			continue
		}
		var files int
		if fmRows, hasFM := m.FileMap[a.Name]; hasFM {
			files = len(fmRows)
		} else {
			files = len(areaFileHeadings(a))
		}
		if files != want.Files {
			rep.strict(opt.StrictMatrix, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d files, PARITY.md section 2 has %d", a.Name, files, want.Files),
			})
		}
		var items, tests int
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
		if items < want.Items {
			rep.Problems = append(rep.Problems, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d item rows, PARITY.md section 2 needs %d", a.Name, items, want.Items),
			})
		} else if items > want.Items {
			rep.strict(opt.StrictMatrix, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d item rows, PARITY.md section 2 has %d", a.Name, items, want.Items),
			})
		}
		if tests < want.Tests {
			rep.Problems = append(rep.Problems, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d test rows, PARITY.md section 2 needs %d", a.Name, tests, want.Tests),
			})
		} else if tests > want.Tests {
			rep.strict(opt.StrictMatrix, Problem{
				File: ParityFile,
				Line: want.Line,
				Msg:  fmt.Sprintf("area %s has %d test rows, PARITY.md section 2 has %d", a.Name, tests, want.Tests),
			})
		}
	}
}

func areaFileHeadings(a *Area) map[string]int {
	rowHeadings := map[string]bool{}
	for _, r := range a.Rows {
		rowHeadings[r.Heading] = true
	}
	out := map[string]int{}
	for _, h := range a.Headings {
		if rowHeadings[h.Name] || len(h.Targets) > 0 {
			if _, ok := out[h.Name]; !ok {
				out[h.Name] = h.Line
			}
		}
	}
	return out
}

func checkFileMap(m *Matrix, scope []*Area, opt Options, rep *Report) {
	if len(m.FileMap) == 0 {
		return
	}
	if len(opt.Areas) == 0 {
		fmAreas := make([]string, 0, len(m.FileMap))
		for name := range m.FileMap {
			fmAreas = append(fmAreas, name)
		}
		sort.Strings(fmAreas)
		for _, name := range fmAreas {
			if m.Area(name) == nil {
				line := 0
				if len(m.FileMap[name]) > 0 {
					line = m.FileMap[name][0].Line
				}
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: line,
					Msg:  fmt.Sprintf("section 4 lists area %q but %s/%s.md does not exist", name, ParityDir, name),
				})
			}
		}
	}
	for _, a := range scope {
		fmRows, ok := m.FileMap[a.Name]
		if !ok {
			if want, inSec2 := m.Expect[a.Name]; inSec2 {
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: want.Line,
					Msg:  fmt.Sprintf("section 4 has no file map table for area %q", a.Name),
				})
			}
			continue
		}
		headingLines := areaFileHeadings(a)
		headingTargets := map[string][]string{}
		for _, h := range a.Headings {
			if len(h.Targets) > 0 {
				headingTargets[h.Name] = append(headingTargets[h.Name], h.Targets...)
			}
		}
		headingItems := map[string]int{}
		headingTests := map[string]int{}
		for _, r := range a.Rows {
			if r.Test {
				headingTests[r.Heading]++
			} else {
				headingItems[r.Heading]++
			}
		}
		if a.Name == StyledArea {
			headingItems[styledUpstreamFile] += len(m.Styled)
		}
		fmSet := map[string]bool{}
		for _, fm := range fmRows {
			fmSet[fm.Upstream] = true
			_, hasHeading := headingLines[fm.Upstream]
			if (fm.Items > 0 || fm.Tests > 0) && !hasHeading {
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: fm.Line,
					Msg:  fmt.Sprintf("section 4 file %s (%s) has no heading in %s", fm.Upstream, a.Name, a.File),
				})
			}
			gotItems := headingItems[fm.Upstream]
			if gotItems != fm.Items {
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: fm.Line,
					Msg:  fmt.Sprintf("section 4 file %s (%s) has %d item rows in %s, section 4 has %d", fm.Upstream, a.Name, gotItems, a.File, fm.Items),
				})
			}
			gotTests := headingTests[fm.Upstream]
			if gotTests != fm.Tests {
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: fm.Line,
					Msg:  fmt.Sprintf("section 4 file %s (%s) has %d test rows in %s, section 4 has %d", fm.Upstream, a.Name, gotTests, a.File, fm.Tests),
				})
			}
			if targets := headingTargets[fm.Upstream]; len(targets) > 0 {
				fmTarget := firstTicked(fm.GoFile)
				if fmTarget == "" {
					fmTarget = unticks(fm.GoFile)
				}
				if fmTarget != "" && !slices.Contains(targets, fmTarget) {
					rep.strict(opt.StrictMatrix, Problem{
						File: ParityFile,
						Line: fm.Line,
						Msg:  fmt.Sprintf("section 4 file %s (%s) Go file %q does not match %s Go target %v", fm.Upstream, a.Name, fmTarget, a.File, targets),
					})
				}
			}
		}
		extra := make([]string, 0)
		for h := range headingLines {
			if !fmSet[h] {
				extra = append(extra, h)
			}
		}
		sort.Strings(extra)
		for _, h := range extra {
			rep.strict(opt.StrictMatrix, Problem{
				File: a.File,
				Line: headingLines[h],
				Msg:  fmt.Sprintf("heading %q in %s is not listed in %s section 4 (%s)", h, a.File, ParityFile, a.Name),
			})
		}
	}
}

func checkDeviations(m *Matrix, scope []*Area, opt Options, rep *Report) {
	firstSeen := map[string]Deviation{}
	for _, d := range m.Section5Devs {
		if len(opt.Areas) == 0 && !idPattern.MatchString(d.ID) {
			rep.strict(opt.StrictMatrix, Problem{
				File: d.File,
				Line: d.Line,
				Msg:  fmt.Sprintf("malformed deviation id %q in %s section 5 (must match %s)", d.ID, ParityFile, idPattern.String()),
			})
		}
		if prev, dup := firstSeen[d.ID]; dup {
			if len(opt.Areas) == 0 {
				rep.strict(opt.StrictMatrix, Problem{
					File: d.File,
					Line: d.Line,
					Msg:  fmt.Sprintf("duplicate deviation id %q (already registered at %s:%d)", d.ID, prev.File, prev.Line),
				})
			}
			continue
		}
		firstSeen[d.ID] = d
	}
	for _, a := range scope {
		for _, d := range a.AllDevs {
			if !idPattern.MatchString(d.ID) {
				rep.strict(opt.StrictMatrix, Problem{
					File: d.File,
					Line: d.Line,
					Msg:  fmt.Sprintf("malformed deviation id %q in %s (must match %s)", d.ID, a.File, idPattern.String()),
				})
			}
			if prev, dup := firstSeen[d.ID]; dup {
				rep.strict(opt.StrictMatrix, Problem{
					File: d.File,
					Line: d.Line,
					Msg:  fmt.Sprintf("duplicate deviation id %q (already registered at %s:%d)", d.ID, prev.File, prev.Line),
				})
				continue
			}
			firstSeen[d.ID] = d
			if !m.IsFolded(d.ID) {
				rep.strict(opt.StrictMatrix, Problem{
					File: d.File,
					Line: d.Line,
					Msg:  fmt.Sprintf("unfolded area-level deviation %q in %s (fold into %s section 5)", d.ID, a.File, ParityFile),
				})
			}
		}
	}
}

func checkExamples(m *Matrix, idx *Index, opt Options, rep *Report) {
	if len(opt.Areas) > 0 {
		return
	}
	for _, ex := range m.Examples {
		if !validStatus(ex.Status) {
			rep.strict(opt.StrictMatrix, Problem{
				File: ParityFile,
				Line: ex.Line,
				Msg:  fmt.Sprintf("section 6 example %s has bad status %q", ex.Upstream, ex.Status),
			})
			continue
		}
		kind, arg, _ := strings.Cut(ex.Status, ":")
		if (kind == "dev" || kind == "n/a") && !m.IsRegistered(arg) {
			rep.strict(opt.StrictMatrix, Problem{
				File: ParityFile,
				Line: ex.Line,
				Msg:  fmt.Sprintf("section 6 example %s deviation id %q is not registered", ex.Upstream, arg),
			})
		}
		if ex.GoPkg == "" || ex.GoPkg == "-" {
			if ex.Status == "done" {
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: ex.Line,
					Msg:  fmt.Sprintf("section 6 example %s has no Go package directory", ex.Upstream),
				})
			}
		} else if !idx.Exists(ex.GoPkg) {
			rep.strict(opt.StrictMatrix, Problem{
				File: ParityFile,
				Line: ex.Line,
				Msg:  fmt.Sprintf("section 6 example %s Go package directory %s does not exist", ex.Upstream, ex.GoPkg),
			})
		}
		if opt.AllDone {
			switch {
			case ex.Status == "todo":
				rep.strict(opt.StrictMatrix, Problem{
					File: ParityFile,
					Line: ex.Line,
					Msg:  fmt.Sprintf("section 6 example %s (%s) is still todo under -all-done", ex.Upstream, ex.GoPkg),
				})
			case kind == "blocked":
				if arg == "owner" || !opt.AllowBlocked || stageDone(m.Root, arg) {
					rep.strict(opt.StrictMatrix, Problem{
						File: ParityFile,
						Line: ex.Line,
						Msg:  fmt.Sprintf("section 6 example %s (%s) is blocked (%s) under -all-done", ex.Upstream, ex.GoPkg, ex.Status),
					})
				}
			}
		}
	}
}
