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
		Root:         root,
		Expect:       map[string]Expect{},
		FileMap:      map[string][]FileMapRow{},
		ExternalArea: map[string]int{},
		Registered:   map[string]int{},
		Styled:       map[string]bool{},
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

func parseExternalArea(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "-" || strings.HasPrefix(trimmed, "rows in ") {
		return ""
	}
	target := linkTarget(trimmed)
	if target == "" {
		target = firstTicked(trimmed)
	}
	if !strings.HasPrefix(target, "parity/") || !strings.HasSuffix(target, ".md") {
		return ""
	}
	return strings.TrimSuffix(path.Base(target), ".md")
}

func parseParity(m *Matrix, lines []string) error {
	section := ""
	subsection := ""
	var header []string
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			subsection = ""
			header = nil
			continue
		}
		if strings.HasPrefix(line, "### ") {
			subsection = strings.TrimSpace(strings.TrimPrefix(line, "### "))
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
			if subsection == "" {
				continue
			}
			if header == nil {
				if len(cells) > 0 && cells[0] == "Upstream file" {
					if indexOf(cells, "Go file") < 0 || indexOf(cells, "Public items") < 0 || indexOf(cells, "Tests") < 0 {
						return fmt.Errorf("line %d: section 4 header lacks Go file, Public items or Tests", i+1)
					}
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			if len(cells) != len(header) {
				return fmt.Errorf("line %d: section 4 row has %d cells, want %d", i+1, len(cells), len(header))
			}
			items, err := atoiCell(cells[indexOf(header, "Public items")])
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			tests, err := atoiCell(cells[indexOf(header, "Tests")])
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			m.FileMap[subsection] = append(m.FileMap[subsection], FileMapRow{
				Area:     subsection,
				Line:     i + 1,
				Upstream: unticks(cells[0]),
				GoFile:   cells[indexOf(header, "Go file")],
				Items:    items,
				Tests:    tests,
			})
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
			m.Section5Devs = append(m.Section5Devs, Deviation{ID: id, File: ParityFile, Line: i + 1})
			if idPattern.MatchString(id) {
				if _, exists := m.Registered[id]; !exists {
					m.Registered[id] = i + 1
				}
			}
		case strings.HasPrefix(section, "6. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Upstream" {
					if indexOf(cells, "Go package") < 0 || indexOf(cells, "Status") < 0 {
						return fmt.Errorf("line %d: section 6 header lacks Go package or Status", i+1)
					}
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			if len(cells) != len(header) {
				return fmt.Errorf("line %d: section 6 row has %d cells, want %d", i+1, len(cells), len(header))
			}
			m.Examples = append(m.Examples, ExampleRow{
				Line:     i + 1,
				Upstream: unticks(cells[0]),
				GoPkg:    unticks(cells[indexOf(header, "Go package")]),
				Status:   unticks(cells[indexOf(header, "Status")]),
			})
		case strings.HasPrefix(section, "7. "):
			if header == nil {
				if len(cells) > 0 && cells[0] == "Dependency" {
					if indexOf(cells, "Go package") < 0 || indexOf(cells, "Area file to create") < 0 {
						return fmt.Errorf("line %d: section 7 header lacks Go package or Area file to create", i+1)
					}
					header = cells
				}
				continue
			}
			if isSeparator(cells) {
				continue
			}
			if len(cells) != len(header) {
				return fmt.Errorf("line %d: section 7 row has %d cells, want %d", i+1, len(cells), len(header))
			}
			rawArea := cells[indexOf(header, "Area file to create")]
			areaName := parseExternalArea(rawArea)
			m.External = append(m.External, ExternalRow{
				Line:       i + 1,
				Dependency: unticks(cells[0]),
				GoPkg:      unticks(cells[indexOf(header, "Go package")]),
				AreaFile:   areaName,
				RawArea:    rawArea,
			})
			if areaName != "" {
				m.ExternalArea[areaName] = i + 1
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

func loadArea(p string) (*Area, error) {
	name := strings.TrimSuffix(filepath.Base(p), ".md")
	lines, err := readLines(p)
	if err != nil {
		return nil, err
	}
	a := &Area{Name: name, File: filepath.ToSlash(filepath.Join(ParityDir, filepath.Base(p))), Deviations: map[string]int{}}
	var heading, target string
	headingIdx := -1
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
		if strings.HasPrefix(line, "## ") {
			title := strings.TrimPrefix(line, "## ")
			inDev = title == "Deviations registered here"
			heading, target = "", ""
			headingIdx = -1
			if !inDev {
				heading = title
				a.Headings = append(a.Headings, AreaHeading{Name: title, Line: lineNo})
				headingIdx = len(a.Headings) - 1
			}
			header, kind = nil, none
			continue
		}
		if strings.HasPrefix(line, "Go target:") {
			target = parseTarget(line)
			if headingIdx >= 0 {
				if tok := firstTicked(strings.TrimPrefix(line, "Go target:")); tok != "" {
					a.Headings[headingIdx].Targets = append(a.Headings[headingIdx].Targets, tok)
				}
			}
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
				a.AllDevs = append(a.AllDevs, Deviation{ID: id, File: a.File, Line: lineNo})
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
