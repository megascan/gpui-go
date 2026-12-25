package matrix

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	beginSection2Areas      = "<!-- paritycheck:begin section-2-areas -->"
	endSection2Areas        = "<!-- paritycheck:end section-2-areas -->"
	beginSection5Deviations = "<!-- paritycheck:begin section-5-area-deviations -->"
	endSection5Deviations   = "<!-- paritycheck:end section-5-area-deviations -->"
)

type section2Meta struct {
	name      string
	scope     string
	milestone string
	goPaths   string
	files     string
}

// Sync updates the generated Section 2 area summary table and Section 5 folded area deviations table in docs/port/PARITY.md.
func Sync(root string) error {
	out, err := RenderSyncedParity(root)
	if err != nil {
		return err
	}
	p := filepath.Join(root, ParityFile)
	cur, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if string(cur) == string(out) {
		return nil
	}
	return os.WriteFile(p, out, 0o644)
}

// RenderSyncedParity returns the updated contents of docs/port/PARITY.md with regenerated Section 2 and Section 5 blocks.
func RenderSyncedParity(root string) ([]byte, error) {
	p := filepath.Join(root, ParityFile)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	m, err := Load(root)
	if err != nil {
		return nil, err
	}
	text := string(raw)

	sec2Lines, err := extractBlock(text, beginSection2Areas, endSection2Areas)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ParityFile, err)
	}
	sec2Body := renderSection2(m, sec2Lines)
	text, err = replaceBlock(text, beginSection2Areas, endSection2Areas, sec2Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ParityFile, err)
	}

	coreIDs := parseCoreSection5IDs(strings.Split(text, "\n"))
	sec5Body := renderSection5Deviations(m, coreIDs)
	text, err = replaceBlock(text, beginSection5Deviations, endSection5Deviations, sec5Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ParityFile, err)
	}

	return []byte(text), nil
}

func extractBlock(text, beginMarker, endMarker string) ([]string, error) {
	bi := strings.Index(text, beginMarker)
	if bi < 0 {
		return nil, fmt.Errorf("missing marker %q", beginMarker)
	}
	afterBegin := bi + len(beginMarker)
	ei := strings.Index(text[afterBegin:], endMarker)
	if ei < 0 {
		return nil, fmt.Errorf("missing marker %q", endMarker)
	}
	body := strings.TrimSpace(text[afterBegin : afterBegin+ei])
	if body == "" {
		return nil, nil
	}
	return strings.Split(body, "\n"), nil
}

func replaceBlock(text, beginMarker, endMarker, replacement string) (string, error) {
	bi := strings.Index(text, beginMarker)
	if bi < 0 {
		return "", fmt.Errorf("missing marker %q", beginMarker)
	}
	afterBegin := bi + len(beginMarker)
	ei := strings.Index(text[afterBegin:], endMarker)
	if ei < 0 {
		return "", fmt.Errorf("missing marker %q", endMarker)
	}
	var b strings.Builder
	b.WriteString(text[:afterBegin])
	b.WriteString("\n")
	b.WriteString(replacement)
	if !strings.HasSuffix(replacement, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(text[afterBegin+ei:])
	return b.String(), nil
}

func areaCounts(m *Matrix, a *Area) (items, tests int) {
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
	return items, tests
}

func renderSection2(m *Matrix, existingLines []string) string {
	var order []string
	metaByArea := map[string]section2Meta{}
	var header []string
	for _, line := range existingLines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		cells := cellsOf(line)
		if header == nil {
			if len(cells) > 0 && cells[0] == "Area file" {
				header = cells
			}
			continue
		}
		if isSeparator(cells) || len(cells) != len(header) {
			continue
		}
		target := linkTarget(cells[0])
		if target == "" {
			continue
		}
		name := strings.TrimSuffix(path.Base(target), ".md")
		if _, seen := metaByArea[name]; seen {
			continue
		}
		scopeCol := indexOf(header, "Upstream scope")
		msCol := indexOf(header, "Milestone")
		goCol := indexOf(header, "Go paths owned")
		filesCol := indexOf(header, "Files")
		meta := section2Meta{name: name}
		if scopeCol >= 0 {
			meta.scope = cells[scopeCol]
		}
		if msCol >= 0 {
			meta.milestone = cells[msCol]
		}
		if goCol >= 0 {
			meta.goPaths = cells[goCol]
		}
		if filesCol >= 0 {
			meta.files = cells[filesCol]
		}
		metaByArea[name] = meta
		order = append(order, name)
	}

	present := map[string]bool{}
	for _, a := range m.Areas {
		present[a.Name] = true
	}

	var rows []section2Meta
	listed := map[string]bool{}
	for _, name := range order {
		if !present[name] {
			continue
		}
		rows = append(rows, metaByArea[name])
		listed[name] = true
	}
	for _, a := range m.Areas {
		if listed[a.Name] {
			continue
		}
		rows = append(rows, defaultSection2Meta(a))
	}

	var b strings.Builder
	b.WriteString("| Area file | Upstream scope | Milestone | Go paths owned | Files | Public items | Tests |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")
	for _, meta := range rows {
		a := m.Area(meta.name)
		items, tests := areaCounts(m, a)
		link := fmt.Sprintf("[parity/%s.md](parity/%s.md)", a.Name, a.Name)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %d |\n",
			link, meta.scope, meta.milestone, meta.goPaths, meta.files, items, tests)
	}
	return b.String()
}

func defaultSection2Meta(a *Area) section2Meta {
	headings := map[string]bool{}
	targets := map[string]bool{}
	for _, r := range a.Rows {
		if r.Heading != "" {
			headings[r.Heading] = true
		}
		if r.Target != "" {
			targets[r.Target] = true
		}
	}
	var sortedTargets []string
	for t := range targets {
		sortedTargets = append(sortedTargets, "`"+t+"`")
	}
	sort.Strings(sortedTargets)
	goPaths := "-"
	if len(sortedTargets) > 0 {
		goPaths = strings.Join(sortedTargets, ", ")
	}
	return section2Meta{
		name:      a.Name,
		scope:     a.Name,
		milestone: "-",
		goPaths:   goPaths,
		files:     strconv.Itoa(len(headings)),
	}
}

func parseCoreSection5IDs(lines []string) map[string]bool {
	core := map[string]bool{}
	section := ""
	inFolded := false
	var header []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == beginSection5Deviations {
			inFolded = true
			header = nil
			continue
		}
		if trimmed == endSection5Deviations {
			inFolded = false
			header = nil
			continue
		}
		if inFolded {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			header = nil
			continue
		}
		if !strings.HasPrefix(section, "5. ") {
			continue
		}
		if !strings.HasPrefix(trimmed, "|") {
			header = nil
			continue
		}
		cells := cellsOf(line)
		if header == nil {
			if len(cells) > 0 && cells[0] == "Id" {
				header = cells
			}
			continue
		}
		if isSeparator(cells) || len(cells) == 0 {
			continue
		}
		if id := unticks(cells[0]); id != "" {
			core[id] = true
		}
	}
	return core
}

func renderSection5Deviations(m *Matrix, coreIDs map[string]bool) string {
	var all []Deviation
	for _, a := range m.Areas {
		for _, d := range a.DeviationRows {
			if coreIDs[d.ID] {
				continue
			}
			all = append(all, d)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].ID != all[j].ID {
			return all[i].ID < all[j].ID
		}
		return all[i].Area < all[j].Area
	})

	var b strings.Builder
	b.WriteString("| Id | Area | Deviation | Upstream |\n")
	b.WriteString("|---|---|---|---|\n")
	for _, d := range all {
		upstream := d.Upstream
		if upstream == "" {
			upstream = "-"
		}
		areaLink := fmt.Sprintf("[parity/%s.md](parity/%s.md)", d.Area, d.Area)
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", d.ID, areaLink, d.Description, upstream)
	}
	return b.String()
}
