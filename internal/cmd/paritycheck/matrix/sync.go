package matrix

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const foldedDeviationsIntro = "Area-registered deviations (folded from `parity/*.md` by `paritycheck -sync`):"

// Sync rewrites derived tables in docs/port/PARITY.md (section 2 area counts
// and section 5 folded area deviations) deterministically from docs/port/parity/*.md.
func Sync(root string) error {
	m, err := Load(root)
	if err != nil {
		return err
	}
	areaDevs, err := collectAreaDeviations(m)
	if err != nil {
		return err
	}
	parityPath := filepath.Join(root, ParityFile)
	orig, err := os.ReadFile(parityPath)
	if err != nil {
		return err
	}
	lines := splitLines(string(orig))
	lines, err = syncSection2(lines, m)
	if err != nil {
		return err
	}
	lines, err = syncSection5(lines, areaDevs)
	if err != nil {
		return err
	}
	out := []byte(strings.Join(lines, "\n") + "\n")
	if bytes.Equal(orig, out) {
		return nil
	}
	return os.WriteFile(parityPath, out, 0o644)
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func collectAreaDeviations(m *Matrix) ([]Deviation, error) {
	seen := map[string]Deviation{}
	var out []Deviation
	for _, a := range m.Areas {
		for _, d := range a.DeviationList {
			if !idPattern.MatchString(d.ID) {
				return nil, fmt.Errorf("%s:%d: invalid deviation id %q: must match %s", d.File, d.Line, d.ID, idPattern.String())
			}
			if strings.HasPrefix(d.ID, "L-") {
				return nil, fmt.Errorf("%s:%d: limit id %q may not be registered in an area file; L-* limits require owner approval in PARITY.md section 5", d.File, d.Line, d.ID)
			}
			if prev, dup := seen[d.ID]; dup {
				return nil, fmt.Errorf("%s:%d: duplicate deviation id %q (already defined at %s:%d)", d.File, d.Line, d.ID, prev.File, prev.Line)
			}
			seen[d.ID] = d
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func syncSection2(lines []string, m *Matrix) ([]string, error) {
	secStart, secEnd := findSection(lines, "2. ")
	if secStart < 0 {
		return nil, fmt.Errorf("%s: section 2 not found", ParityFile)
	}
	headerIdx := -1
	var header []string
	for i := secStart + 1; i < secEnd; i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			continue
		}
		cells := cellsOf(lines[i])
		if len(cells) > 0 && cells[0] == "Area file" {
			headerIdx = i
			header = cells
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("%s: section 2 area table not found", ParityFile)
	}
	filesCol := indexOf(header, "Files")
	itemsCol := indexOf(header, "Public items")
	testsCol := indexOf(header, "Tests")
	if filesCol < 0 || itemsCol < 0 || testsCol < 0 {
		return nil, fmt.Errorf("%s:%d: section 2 header lacks Files, Public items or Tests", ParityFile, headerIdx+1)
	}

	tableEnd := headerIdx + 1
	for tableEnd < secEnd && strings.HasPrefix(strings.TrimSpace(lines[tableEnd]), "|") {
		tableEnd++
	}

	var rebuilt []string
	rebuilt = append(rebuilt, lines[headerIdx])
	seen := map[string]bool{}
	for i := headerIdx + 1; i < tableEnd; i++ {
		cells := cellsOf(lines[i])
		if isSeparator(cells) {
			rebuilt = append(rebuilt, lines[i])
			continue
		}
		file := linkTarget(cells[0])
		if file == "" {
			rebuilt = append(rebuilt, lines[i])
			continue
		}
		name := strings.TrimSuffix(path.Base(file), ".md")
		a := m.Area(name)
		if a == nil {
			continue
		}
		seen[name] = true
		files, items, tests := areaCounts(m, a)
		cells[filesCol] = strconv.Itoa(files)
		cells[itemsCol] = strconv.Itoa(items)
		cells[testsCol] = strconv.Itoa(tests)
		rebuilt = append(rebuilt, formatRow(cells))
	}

	for _, a := range m.Areas {
		if seen[a.Name] {
			continue
		}
		files, items, tests := areaCounts(m, a)
		scope, milestone, goPaths := areaSummaryMeta(m, a)
		cells := make([]string, len(header))
		cells[0] = fmt.Sprintf("[parity/%s.md](parity/%s.md)", a.Name, a.Name)
		if col := indexOf(header, "Upstream scope"); col >= 0 {
			cells[col] = scope
		}
		if col := indexOf(header, "Milestone"); col >= 0 {
			cells[col] = milestone
		}
		if col := indexOf(header, "Go paths owned"); col >= 0 {
			cells[col] = goPaths
		}
		cells[filesCol] = strconv.Itoa(files)
		cells[itemsCol] = strconv.Itoa(items)
		cells[testsCol] = strconv.Itoa(tests)
		rebuilt = append(rebuilt, formatRow(cells))
	}

	out := make([]string, 0, len(lines)-tableEnd+headerIdx+len(rebuilt))
	out = append(out, lines[:headerIdx]...)
	out = append(out, rebuilt...)
	out = append(out, lines[tableEnd:]...)
	return out, nil
}

func areaSummaryMeta(m *Matrix, a *Area) (scope, milestone, goPaths string) {
	if ext, ok := m.External[a.Name]; ok {
		scope = ext.Scope
		goPaths = ext.GoPaths
	}
	if scope == "" {
		scope = a.Scope
	}
	if scope == "" {
		scope = a.Name
	}
	milestone = a.Milestone
	if goPaths == "" {
		goPaths = inferAreaGoPaths(a)
	}
	return scope, milestone, goPaths
}

func inferAreaGoPaths(a *Area) string {
	set := map[string]bool{}
	var dirs []string
	for _, r := range a.Rows {
		if r.Target != "" && !set[r.Target] {
			set[r.Target] = true
			dirs = append(dirs, r.Target)
		}
	}
	sort.Strings(dirs)
	for i, d := range dirs {
		if d == "." {
			dirs[i] = "root"
		} else {
			dirs[i] = "`" + d + "`"
		}
	}
	return strings.Join(dirs, ", ")
}

func syncSection5(lines []string, areaDevs []Deviation) ([]string, error) {
	secStart, secEnd := findSection(lines, "5. ")
	if secStart < 0 {
		return nil, fmt.Errorf("%s: section 5 not found", ParityFile)
	}
	body := stripFoldedBlock(lines[secStart+1 : secEnd])

	handIDs := map[string]bool{}
	for _, line := range body {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		cells := cellsOf(line)
		if isSeparator(cells) || len(cells) == 0 {
			continue
		}
		id := unticks(cells[0])
		if idPattern.MatchString(id) {
			handIDs[id] = true
		}
	}
	for _, d := range areaDevs {
		if handIDs[d.ID] {
			return nil, fmt.Errorf("%s:%d: deviation id %q duplicates a hand-authored entry in PARITY.md section 5", d.File, d.Line, d.ID)
		}
	}

	var block []string
	if len(areaDevs) > 0 {
		block = append(block, foldedDeviationsIntro, "", "| Id | Area | Deviation | Upstream | Reason |", "|---|---|---|---|---|")
		for _, d := range areaDevs {
			block = append(block, formatRow([]string{
				d.ID,
				"`" + d.Area + "`",
				d.Description,
				d.Upstream,
				d.Reason,
			}))
		}
	}

	insertAt := len(body)
	for i, line := range body {
		if strings.HasPrefix(line, "Owner decisions") {
			insertAt = i
			break
		}
	}

	var newBody []string
	before := trimTrailingBlanks(body[:insertAt])
	after := trimLeadingBlanks(body[insertAt:])
	newBody = append(newBody, before...)
	if len(block) > 0 {
		if len(newBody) > 0 {
			newBody = append(newBody, "")
		}
		newBody = append(newBody, block...)
	}
	if len(after) > 0 {
		if len(newBody) > 0 {
			newBody = append(newBody, "")
		}
		newBody = append(newBody, after...)
	}
	if secEnd < len(lines) {
		newBody = trimTrailingBlanks(newBody)
		newBody = append(newBody, "")
	}

	out := make([]string, 0, len(lines))
	out = append(out, lines[:secStart+1]...)
	out = append(out, newBody...)
	out = append(out, lines[secEnd:]...)
	return out, nil
}

func stripFoldedBlock(body []string) []string {
	idx := -1
	for i, line := range body {
		if strings.TrimSpace(line) == foldedDeviationsIntro {
			idx = i
			break
		}
	}
	if idx < 0 {
		return body
	}
	end := idx + 1
	for end < len(body) && strings.TrimSpace(body[end]) == "" {
		end++
	}
	for end < len(body) && strings.HasPrefix(strings.TrimSpace(body[end]), "|") {
		end++
	}
	for end < len(body) && strings.TrimSpace(body[end]) == "" {
		end++
	}
	out := make([]string, 0, len(body)-(end-idx))
	out = append(out, body[:idx]...)
	out = append(out, body[end:]...)
	return out
}

func findSection(lines []string, prefix string) (start, end int) {
	start = -1
	for i, line := range lines {
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		if start < 0 {
			if strings.HasPrefix(strings.TrimPrefix(line, "## "), prefix) {
				start = i
			}
		} else {
			return start, i
		}
	}
	if start >= 0 {
		return start, len(lines)
	}
	return -1, -1
}

func formatRow(cells []string) string {
	return "| " + strings.Join(cells, " | ") + " |"
}

func trimLeadingBlanks(lines []string) []string {
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return lines[i:]
}

func trimTrailingBlanks(lines []string) []string {
	n := len(lines)
	for n > 0 && strings.TrimSpace(lines[n-1]) == "" {
		n--
	}
	return lines[:n]
}
