package matrix

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	ParityFile = "docs/port/PARITY.md"
	ParityDir  = "docs/port/parity"
	StyledTSV  = "docs/port/parity/styled-methods.tsv"
)

var idPattern = regexp.MustCompile(`^[LD]-[A-Z0-9][A-Z0-9-]*$`)

func Load(root string) (*Matrix, error) {
	m := &Matrix{
		Root:       root,
		Expect:     map[string]Expect{},
		Registered: map[string]int{},
		Styled:     map[string]bool{},
		External:   map[string]externalMeta{},
	}
	parity, err := readLines(filepath.Join(root, ParityFile))
	if err != nil {
		return nil, err
	}
	if err := parseParity(m, parity); err != nil {
		return nil, fmt.Errorf("%s: %w", ParityFile, err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ParityDir))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".md") || strings.HasPrefix(name, "_") {
			continue
		}
		a, err := loadArea(filepath.Join(root, ParityDir, name))
		if err != nil {
			return nil, err
		}
		m.Areas = append(m.Areas, a)
	}
	sort.Slice(m.Areas, func(i, j int) bool { return m.Areas[i].Name < m.Areas[j].Name })
	if err := loadStyled(m, filepath.Join(root, StyledTSV)); err != nil {
		return nil, err
	}
	return m, nil
}

func readLines(p string) ([]string, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines, sc.Err()
}

func linkTarget(cell string) string {
	open := strings.LastIndex(cell, "](")
	if open < 0 {
		return ""
	}
	rest := cell[open+2:]
	end := strings.Index(rest, ")")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func parseParity(m *Matrix, lines []string) error {
	section := ""
	var header []string
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			header = nil
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			header = nil
			continue
		}
		cells := cellsOf(line)
		switch {
		case strings.HasPrefix(section, "2. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Area file" {
					if indexOf(cells, "Files") < 0 || indexOf(cells, "Public items") < 0 || indexOf(cells, "Tests") < 0 {
						return fmt.Errorf("line %d: section 2 header lacks Files, Public items or Tests", i+1)
					}
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			if len(cells) != len(header) {
				return fmt.Errorf("line %d: section 2 row has %d cells, want %d", i+1, len(cells), len(header))
			}
			file := linkTarget(cells[0])
			if file == "" {
				continue
			}
			files, err := atoiCell(cells[indexOf(header, "Files")])
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			items, err := atoiCell(cells[indexOf(header, "Public items")])
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			tests, err := atoiCell(cells[indexOf(header, "Tests")])
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			name := strings.TrimSuffix(path.Base(file), ".md")
			m.Expect[name] = Expect{Files: files, Items: items, Tests: tests, Line: i + 1}
		case strings.HasPrefix(section, "4. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Upstream file" && indexOf(cells, "Go file") >= 0 {
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			goCol := indexOf(header, "Go file")
			if goCol < 0 || goCol >= len(cells) {
				continue
			}
			var paths []string
			for _, tok := range allTicked(cells[goCol]) {
				if tok == "-" {
					continue
				}
				paths = append(paths, tok)
			}
			if len(paths) > 0 {
				m.FileMap = append(m.FileMap, FileMapRow{Line: i + 1, Paths: paths})
			}
		case strings.HasPrefix(section, "5. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Id" {
					header = cells
				}
				continue
			}
			if isSeparator(cells) || len(cells) == 0 {
				continue
			}
			id := unticks(cells[0])
			if id == "" {
				continue
			}
			m.RegisteredList = append(m.RegisteredList, Deviation{ID: id, File: ParityFile, Line: i + 1})
			if idPattern.MatchString(id) {
				if _, exists := m.Registered[id]; !exists {
					m.Registered[id] = i + 1
				}
			}
		case strings.HasPrefix(section, "6. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Upstream" && indexOf(cells, "Go package") >= 0 && indexOf(cells, "Status") >= 0 {
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			pkgCol := indexOf(header, "Go package")
			statusCol := indexOf(header, "Status")
			if pkgCol < 0 || statusCol < 0 || pkgCol >= len(cells) || statusCol >= len(cells) {
				continue
			}
			m.Examples = append(m.Examples, ExampleRow{
				Line:    i + 1,
				Package: unticks(cells[pkgCol]),
				Status:  unticks(cells[statusCol]),
			})
		case strings.HasPrefix(section, "7. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Dependency" && indexOf(cells, "Go package") >= 0 && indexOf(cells, "Area file to create") >= 0 {
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			pkgCol := indexOf(header, "Go package")
			areaCol := indexOf(header, "Area file to create")
			if pkgCol < 0 || areaCol < 0 || pkgCol >= len(cells) || areaCol >= len(cells) {
				continue
			}
			areaCell := unticks(cells[areaCol])
			if strings.HasPrefix(areaCell, "parity/") && strings.HasSuffix(areaCell, ".md") {
				name := strings.TrimSuffix(path.Base(areaCell), ".md")
				m.External[name] = externalMeta{
					Scope:   cells[0],
					GoPaths: cells[pkgCol],
				}
			}
		}
	}
	if len(m.Expect) == 0 {
		return errors.New("section 2 area table not found")
	}
	return nil
}

func atoiCell(s string) (int, error) {
	n, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
	if err != nil {
		return 0, fmt.Errorf("bad count %q", s)
	}
	return n, nil
}

func parseTarget(line string) string {
	tok := firstTicked(strings.TrimPrefix(line, "Go target:"))
	switch {
	case tok == "" || tok == "-":
		return ""
	case strings.HasSuffix(tok, "/"):
		return path.Clean(tok)
	case strings.HasSuffix(tok, ".go"):
		return path.Dir(tok)
	}
	return ""
}

func isFileHeading(title string) bool {
	if title == "Deviations registered here" || title == "Notes" {
		return false
	}
	return !strings.HasPrefix(title, "Notes ") && !strings.HasPrefix(title, "Notes(")
}

func parseAreaMeta(line string) (scope, milestone string) {
	rest, ok := strings.CutPrefix(line, "Scope:")
	if !ok {
		return "", ""
	}
	rest = strings.TrimSpace(rest)
	if before, after, found := strings.Cut(rest, "Milestone:"); found {
		scope = strings.TrimRight(strings.TrimSpace(before), ".")
		ms := strings.TrimSpace(after)
		if dot := strings.Index(ms, "."); dot >= 0 {
			ms = ms[:dot]
		}
		milestone = strings.TrimSpace(ms)
	} else {
		scope = strings.TrimRight(rest, ".")
	}
	return scope, milestone
}

func parseAreaDeviation(area, file string, lineNo int, header, cells []string) Deviation {
	d := Deviation{
		ID:   unticks(cells[0]),
		Area: area,
		File: file,
		Line: lineNo,
	}
	switch {
	case indexOf(header, "Deviation") >= 0:
		if i := indexOf(header, "Deviation"); i >= 0 && i < len(cells) {
			d.Description = cells[i]
		}
		if i := indexOf(header, "Upstream"); i >= 0 && i < len(cells) {
			d.Upstream = cells[i]
		}
		if i := firstIndex(header, "Reason", "Go"); i >= 0 && i < len(cells) {
			d.Reason = cells[i]
		}
	case indexOf(header, "Difference") >= 0:
		if i := indexOf(header, "Difference"); i >= 0 && i < len(cells) {
			d.Description = cells[i]
		}
		if i := indexOf(header, "Item"); i >= 0 && i < len(cells) {
			d.Upstream = cells[i]
		}
	case indexOf(header, "Meaning") >= 0:
		if i := indexOf(header, "Meaning"); i >= 0 && i < len(cells) {
			d.Description = cells[i]
		}
		if i := indexOf(header, "Owner"); i >= 0 && i < len(cells) {
			d.Reason = cells[i]
		}
	default:
		if len(cells) > 1 {
			d.Description = cells[1]
		}
		if len(cells) > 2 {
			d.Upstream = cells[2]
		}
		if len(cells) > 3 {
			d.Reason = cells[3]
		}
	}
	return d
}

func loadArea(p string) (*Area, error) {
	name := strings.TrimSuffix(filepath.Base(p), ".md")
	lines, err := readLines(p)
	if err != nil {
		return nil, err
	}
	a := &Area{Name: name, File: filepath.ToSlash(filepath.Join(ParityDir, filepath.Base(p))), Deviations: map[string]int{}}
	seenFiles := map[string]bool{}
	var heading, target string
	inDev := false
	var header []string
	kind := 0
	const (
		none = iota
		items
		tests
		devs
	)
	for i, line := range lines {
		lineNo := i + 1
		if a.Scope == "" && strings.HasPrefix(line, "Scope:") {
			a.Scope, a.Milestone = parseAreaMeta(line)
		}
		if strings.HasPrefix(line, "## ") {
			title := strings.TrimPrefix(line, "## ")
			inDev = title == "Deviations registered here"
			heading, target = "", ""
			if !inDev {
				heading = title
				if isFileHeading(title) && !seenFiles[title] {
					seenFiles[title] = true
					a.Files++
				}
			}
			header, kind = nil, none
			continue
		}
		if strings.HasPrefix(line, "Go target:") {
			target = parseTarget(line)
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			header, kind = nil, none
			continue
		}
		cells := cellsOf(line)
		if kind == none {
			switch {
			case len(cells) > 0 && (cells[0] == "Upstream item" || cells[0] == "Upstream test"):
				kind = items
				if cells[0] == "Upstream test" {
					kind = tests
				}
				header = cells
			case inDev && len(cells) > 0 && cells[0] == "Id":
				kind = devs
				header = cells
			}
			continue
		}
		if isSeparator(cells) {
			continue
		}
		if len(cells) != len(header) {
			return nil, fmt.Errorf("%s:%d: row has %d cells, want %d", a.File, lineNo, len(cells), len(header))
		}
		if kind == devs {
			if id := unticks(cells[0]); id != "" {
				d := parseAreaDeviation(name, a.File, lineNo, header, cells)
				a.DeviationList = append(a.DeviationList, d)
				if _, exists := a.Deviations[id]; !exists {
					a.Deviations[id] = lineNo
				}
			}
			continue
		}
		if heading == "" {
			return nil, fmt.Errorf("%s:%d: row outside an upstream heading", a.File, lineNo)
		}
		kindCol := firstIndex(header, "Kind", "Attr")
		symCol := firstIndex(header, "Go symbol", "Go test")
		statusCol := indexOf(header, "Status")
		if kindCol < 0 || symCol < 0 || statusCol < 0 {
			return nil, fmt.Errorf("%s:%d: table header lacks Kind/Attr, Go symbol/Go test or Status", a.File, lineNo)
		}
		r := Row{
			Area:    name,
			File:    a.File,
			Line:    lineNo,
			Heading: heading,
			Target:  target,
			Name:    unticks(cells[0]),
			Kind:    unticks(cells[kindCol]),
			Test:    kind == tests,
			Symbol:  unticks(cells[symCol]),
			Status:  unticks(cells[statusCol]),
		}
		if !validStatus(r.Status) {
			return nil, fmt.Errorf("%s:%d: bad status %q", a.File, lineNo, r.Status)
		}
		a.Rows = append(a.Rows, r)
	}
	return a, nil
}

func loadStyled(m *Matrix, p string) error {
	lines, err := readLines(p)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 2 {
			return fmt.Errorf("%s: want 2 tab-separated columns: %q", p, line)
		}
		m.Styled[strings.TrimSpace(cols[1])] = true
	}
	return nil
}
