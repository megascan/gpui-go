package matrix

import (
	"fmt"
	"strings"
)

type Row struct {
	Area    string
	File    string
	Line    int
	Heading string
	Target  string
	Name    string
	Kind    string
	Test    bool
	Symbol  string
	Status  string
}

// Deviation records a deviation or limit entry from PARITY.md or an area file.
type Deviation struct {
	ID          string
	Area        string
	File        string
	Line        int
	Description string
	Upstream    string
	Reason      string
}

// FileMapRow records a row in PARITY.md section 4 with its listed Go paths.
type FileMapRow struct {
	Line  int
	Paths []string
}

// ExampleRow records a row in PARITY.md section 6.
type ExampleRow struct {
	Line    int
	Package string
	Status  string
}

type externalMeta struct {
	Scope   string
	GoPaths string
}

type Area struct {
	Name          string
	File          string
	Files         int
	Scope         string
	Milestone     string
	Rows          []Row
	Deviations    map[string]int
	DeviationList []Deviation
}

type Expect struct {
	Files int
	Items int
	Tests int
	Line  int
}

type Matrix struct {
	Root           string
	Areas          []*Area
	Expect         map[string]Expect
	Registered     map[string]int
	RegisteredList []Deviation
	FileMap        []FileMapRow
	Examples       []ExampleRow
	Styled         map[string]bool
	External       map[string]externalMeta
}

type Problem struct {
	File string
	Line int
	Msg  string
}

func (p Problem) String() string {
	switch {
	case p.File != "" && p.Line > 0:
		return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Msg)
	case p.File != "":
		return fmt.Sprintf("%s: %s", p.File, p.Msg)
	default:
		return p.Msg
	}
}

func (m *Matrix) Area(name string) *Area {
	for _, a := range m.Areas {
		if a.Name == name {
			return a
		}
	}
	return nil
}

func (m *Matrix) IsRegistered(id string) bool {
	_, ok := m.Registered[id]
	return ok
}

func allTicked(s string) []string {
	var out []string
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
		tok := strings.TrimSpace(rest[:j])
		if tok != "" {
			out = append(out, tok)
		}
		s = rest[j+1:]
	}
	return out
}

func cellsOf(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

func isSeparator(cells []string) bool {
	for _, c := range cells {
		if c == "" {
			return false
		}
		for _, r := range c {
			if r != '-' && r != ':' {
				return false
			}
		}
	}
	return true
}

func unticks(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "`", ""))
}

func firstTicked(s string) string {
	i := strings.Index(s, "`")
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i+1:], "`")
	if j < 0 {
		return ""
	}
	return s[i+1 : i+1+j]
}

func firstIndex(cells []string, names ...string) int {
	for _, n := range names {
		if i := indexOf(cells, n); i >= 0 {
			return i
		}
	}
	return -1
}

func indexOf(cells []string, want string) int {
	for i, c := range cells {
		if c == want {
			return i
		}
	}
	return -1
}

func validStatus(s string) bool {
	switch {
	case s == "todo" || s == "done":
		return true
	case strings.HasPrefix(s, "dev:"), strings.HasPrefix(s, "n/a:"):
		return len(s) > strings.Index(s, ":")+1
	case strings.HasPrefix(s, "blocked:"):
		return len(s) > len("blocked:")
	}
	return false
}
